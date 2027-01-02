"""Outbound, fixed-operation bridge. Keep the Gateway and llama.cpp on loopback."""
import os, shutil
import base64, concurrent.futures, http.client, json, pathlib, subprocess, sys, threading, time

if __package__:
    from .health_history import MODEL, HealthHistory, ModelMonitor
else:
    from health_history import MODEL, HealthHistory, ModelMonitor
ORIGIN = "http://127.0.0.1:19328"

def local(path, payload=None, emit=None):
    conn = http.client.HTTPConnection("127.0.0.1", 19328, timeout=80 if payload else 5)
    deadline = time.monotonic() + 75
    try:
        headers = {"Origin": ORIGIN, "X-Kiki-UI": "local", "Sec-Fetch-Site": "same-origin",
                   "Content-Type": "application/json"}
        conn.request("POST" if payload else "GET", path, json.dumps(payload) if payload else None, headers)
        res = conn.getresponse()
        if res.status != 200:
            raise RuntimeError(res.status)
        if emit is None:
            return json.loads(res.read(524288))
        metrics = {}
        has_text = False
        for line in res:
            if time.monotonic() > deadline:
                raise TimeoutError()
            if not line.startswith(b"data: "):
                continue
            if line.strip() == b"data: [DONE]":
                if not has_text:
                    raise RuntimeError("empty response")
                return metrics
            chunk = json.loads(line[6:])
            timings = chunk.get("timings") or {}
            usage = chunk.get("usage") or {}
            if timings and (timings.get("predicted_n") or 0) >= 2:
                metrics.update(tokens=timings.get("predicted_n"), tokens_per_second=timings.get("predicted_per_second"))
                emit({"type":"metrics", **metrics})
            if usage.get("completion_tokens") is not None:
                metrics["tokens"] = usage["completion_tokens"]
            choices = chunk.get("choices") or []
            text = choices[0].get("delta", {}).get("content") if choices else None
            if text:
                has_text = True
                emit({"type":"delta","text":text})
        raise RuntimeError("incomplete response")
    finally:
        conn.close()

def read_vram():
    # This is the host GPU measurement. It is separate from the model process allocation.
    smi = shutil.which("nvidia-smi.exe")
    if not smi:
        return []
    try:
        rows = subprocess.check_output([smi, "--query-gpu=name,memory.used,memory.free,memory.total",
                                        "--format=csv,noheader,nounits"], text=True, timeout=2,
                                       creationflags=subprocess.CREATE_NO_WINDOW if os.name == "nt" else 0)
        return [dict(name=name, used_mib=int(used), free_mib=int(free), total_mib=int(total))
                for name, used, free, total in (map(str.strip, row.split(",")) for row in rows.splitlines())]
    except (OSError, ValueError, subprocess.SubprocessError):
        return []


def dispatch(req, emit, monitor=None, history=None):
    if req["op"] == "status":
        try:
            shared = local("/internal/ui/shared")
            workers = len(local("/internal/workers") or [])
        except (OSError, ValueError, RuntimeError, http.client.HTTPException):
            shared = {"model": MODEL, "ready": False}
            workers = None
        if shared["model"] != MODEL:
            raise ValueError()
        placement = shared.get("placement") or {}
        devices = read_vram()
        fields = ("device", "backend", "layers", "gpu_layers", "output", "dedicated_mib", "at")
        return 200, dict(model=MODEL, ready=shared["ready"] and (monitor is None or monitor.ready), workers=workers,
                         model_ready=monitor.ready if monitor else shared["ready"],
                         history=history.recent() if history else [],
                         placement={k: placement[k] for k in fields if k in placement},
                         vram=devices)
    if req["op"] != "chat":
        return 403, {}
    if monitor is not None and not monitor.ready:
        return 503, {}
    messages = req["messages"]
    if not isinstance(messages, list) or not 1 <= len(messages) <= 7 or len(messages) % 2 != 1:
        return 400, {}
    if any(type(t) != str or not t.strip() for t in messages) or sum(map(len, messages)) > 2400 or len(messages[-1]) > 500:
        return 400, {}
    turns = [dict(role="assistant" if i % 2 else "user", content=t) for i, t in enumerate(messages)]
    turns[-1]["content"] += "\n/no_think"
    timings = local("/v1/chat/completions", dict(model=MODEL, messages=turns, max_tokens=192, stream=True,
                    stream_options={"include_usage": True}, timings_per_token=True,
                    chat_template_kwargs={"enable_thinking": False}), emit=emit)
    return 200, timings


def connect(history, monitor):
    code = base64.b64encode(pathlib.Path(__file__).with_name("relay.cjs").read_bytes()).decode()
    cmd = "podman run --rm -i --pull=never --name gateway-guest --pod 55110b43319c --cgroups=disabled --no-healthcheck --read-only --user 1000 --cap-drop=ALL --security-opt=no-new-privileges --entrypoint=node localhost/dustbox-backend:latest --max-old-space-size=48 -e \"eval(Buffer.from('"+code+"','base64').toString())\""
    with subprocess.Popen(["ssh.exe",*sys.argv[1:],cmd],stdin=subprocess.PIPE,stdout=subprocess.PIPE) as proc:
        lock = threading.Lock()
        done = threading.Event()
        def heartbeat():
            while not done.is_set():
                try:
                    with lock:
                        proc.stdin.write(b"ping\n")
                        proc.stdin.flush()
                except OSError:
                    proc.kill()
                    return
                done.wait(5)
        threading.Thread(target=heartbeat, daemon=True).start()
        def reply(line):
            req = json.loads(line)
            def send(status, data):
                with lock:
                    proc.stdin.write((json.dumps([req["id"], status, data]) + "\n").encode())
                    proc.stdin.flush()
            try:
                status, data = dispatch(req, lambda data: send(206, data), monitor, history)
            except Exception:
                status, data = 503, {}
            send(status, data)
        with concurrent.futures.ThreadPoolExecutor(2) as pool:
            try:
                for line in proc.stdout:
                    if line.strip() == b"pong":
                        history.record("relay", True)
                    else:
                        pool.submit(reply,line)
            finally:
                done.set()
                history.record("relay", False)

if __name__ == "__main__":
    history = HealthHistory(pathlib.Path(__file__).resolve().parents[2] / "bin" / "dustbox-health.sqlite3")
    history.record("relay", False)
    monitor = ModelMonitor(history)
    threading.Thread(target=monitor.run, daemon=True).start()
    while True:
        try:
            connect(history, monitor)
        except OSError:
            pass
        time.sleep(12)
