"""Local Qwen3-8B streaming smoke test. Requires llama.cpp b9354 on PATH."""

import argparse
import json
import os
import re
import secrets
import shutil
import socket
import subprocess
import tempfile
import time
from contextlib import ExitStack, contextmanager
from datetime import datetime, timezone
from http.client import HTTPConnection
from pathlib import Path


HOST = "127.0.0.1"
CHECK = "17 + 25의 답을 숫자로만 출력하세요."
COUNT = "Write the integers from 1 to 100 separated by spaces. Output only the numbers."
LONG = ("This is a line of background information.\n" * 32) + COUNT


def free_port():
    with socket.socket() as sock:
        sock.bind((HOST, 0))
        return sock.getsockname()[1]


@contextmanager
def child(command, log):
    kwargs = {"stdout": log, "stderr": subprocess.STDOUT}
    if os.name == "nt":
        kwargs["creationflags"] = subprocess.CREATE_NO_WINDOW
    with subprocess.Popen(command, **kwargs) as proc:
        try:
            yield proc
        finally:
            if proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    proc.kill()


def wait_ready(proc, port, timeout=120):
    deadline = time.monotonic() + timeout
    while time.monotonic() < deadline:
        if proc.poll() is not None:
            raise RuntimeError(f"llama-server exited with code {proc.returncode}")
        conn = HTTPConnection(HOST, port, timeout=2)
        try:
            conn.request("GET", "/health")
            if conn.getresponse().status == 200:
                return
        except OSError:
            pass
        finally:
            conn.close()
        time.sleep(0.2)
    raise TimeoutError("llama-server did not become ready")


def stream(port, key, prompt):
    payload = {"model": "test", "messages": [{"role": "user", "content": prompt}],
               "max_tokens": 24, "temperature": 0, "seed": 42, "stream": True,
               "stream_options": {"include_usage": True}}
    headers = {"Authorization": "Bearer " + key, "Content-Type": "application/json"}
    conn = HTTPConnection(HOST, port, timeout=120)
    parts, usage, timing = [], {}, {}
    start = time.perf_counter()
    try:
        conn.request("POST", "/v1/chat/completions", json.dumps(payload), headers)
        response = conn.getresponse()
        if response.status != 200:
            raise RuntimeError(response.read(512).decode(errors="replace"))
        for line in response:
            if not line.startswith(b"data:"):
                continue
            data = line[5:].strip()
            if data == b"[DONE]":
                break
            event = json.loads(data)
            if "error" in event:
                raise RuntimeError(str(event["error"]))
            usage.update(event.get("usage") or {})
            timing.update(event.get("timings") or {})
            for choice in event.get("choices", []):
                chunk = choice["delta"].get("content")
                if chunk:
                    if not parts:
                        first = time.perf_counter()
                    parts.append(chunk)
        else:
            raise RuntimeError("Incomplete stream")
    finally:
        conn.close()
    if not parts:
        raise RuntimeError("No visible text")
    return {"text": "".join(parts), "ttft_s": round(first - start, 4),
            "total_s": round(time.perf_counter() - start, 4),
            "input_tokens": usage.get("prompt_tokens"), "output_tokens": usage.get("completion_tokens"),
            "prompt_tps": timing.get("prompt_per_second"), "decode_tps": timing.get("predicted_per_second")}


def run(args, log):
    exe = shutil.which("llama-server")
    if not exe:
        raise FileNotFoundError("llama-server is missing from PATH")
    key = secrets.token_hex(20)
    threads = str(args.threads)
    cmd = [exe, "--model", str(args.model), "--alias", "test", "--host", HOST,
           "--api-key", key, "--offline", "--no-ui", "--no-cache-prompt", "--cache-ram", "0",
           "-c", "4096", "-np", "1", "-t", threads, "-tb", threads, "-b", "128", "-ub", "64",
           "-ctk", "f16", "-ctv", "f16", "-fa", "off", "--reasoning", "off", "--fit", "off",
           "--no-op-offload", "-lv", "5"]
    report = {"started_utc": datetime.now(timezone.utc).isoformat(), "mode": args.mode,
              "model": args.model.name, "threads": args.threads, "samples": []}
    with ExitStack() as stack:
        if args.mode.startswith("rpc"):
            rpc = next((p for name in ("rpc-server", "ggml-rpc-server")
                        if (p := Path(exe).with_name(name + Path(exe).suffix)).is_file()), None)
            if not rpc:
                raise FileNotFoundError("RPC executable missing next to llama-server")
            rpc_port = free_port()
            worker = stack.enter_context(child([str(rpc), "--device", "CPU", "--threads", threads,
                                                "--host", HOST, "--port", str(rpc_port)], log))
            time.sleep(2)
            if worker.poll() is not None:
                raise RuntimeError("CPU RPC worker failed to start")
            cmd += ["--rpc", f"{HOST}:{rpc_port}"]
        # Qwen3-8B has 36 repeating blocks. In partial offload tests keep
        # the large output matrix in host RAM for comparable allocations.
        output_cpu = ["-ot", "^output[.]weight$=CPU"]
        placement = {
            "cpu": ["-dev", "none", "-ngl", "0"],
            "hybrid": ["-dev", "Vulkan0", "-ngl", str(args.gpu_layers + 1)] + output_cpu,
            "gpu": ["-dev", "Vulkan0", "-ngl", "all"],
            "rpc-cpu": ["-dev", "RPC0", "-ngl", "all"],
            "rpc-one": ["-dev", "RPC0", "-ngl", "2"] + output_cpu,
            "rpc-hybrid": ["-dev", "RPC0,Vulkan0", "-ngl", "all", "-sm", "layer", "-ts", "35,2"] + output_cpu,
        }[args.mode]
        port = free_port()
        start = time.perf_counter()
        proc = stack.enter_context(child(cmd + ["--port", str(port)] + placement, log))
        wait_ready(proc, port)
        report["ready_s"] = round(time.perf_counter() - start, 4)
        report["placement"] = placement
        report["check"] = stream(port, key, CHECK)
        if report["check"]["text"].strip() != "42":
            raise RuntimeError(f"Arithmetic check failed: {report['check']['text']!r}")
        print(f"{args.mode}: ready in {report['ready_s']:.2f}s, arithmetic OK", flush=True)
        for i in range(args.repeats):
            for label, prompt in (("short", COUNT), ("long", LONG)):
                sample = stream(port, key, prompt)
                if not sample["text"].strip().startswith("1 2 3 4 5"):
                    raise RuntimeError(f"Counting check failed: {sample['text']!r}")
                report["samples"].append({"run": i + 1, "prompt": label, **sample})
                print(report["samples"][-1], flush=True)
    log.seek(0)
    lines = log.read().decode(errors="replace").splitlines()
    evidence = (r"offload(ed|ing) .*layers|model buffer size|KV buffer size|compute buffer size"
                r"|Starting RPC server|assigned to device|^  CPU:|overrid.*output\.weight|output\.weight.*overrid")
    report["allocation"] = [
        re.sub(r"127\.0\.0\.1:\d+", "loopback", s.replace(key, "***"))
        for s in lines if re.search(evidence, s)
    ]
    return report


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("model", type=Path)
    parser.add_argument("mode", choices=("cpu", "hybrid", "gpu", "rpc-cpu", "rpc-one", "rpc-hybrid"))
    parser.add_argument("--threads", type=int, default=8)
    parser.add_argument("--gpu-layers", type=int, choices=range(1, 37), default=1,
                        metavar="1-36", help="Repeating blocks to offload in hybrid mode")
    parser.add_argument("--repeats", type=int, default=3)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    if not args.model.is_file() or args.threads < 1 or args.repeats < 1 or args.out.exists():
        parser.error("Specify a local GGUF file, positive counts and a new output file")
    with tempfile.TemporaryFile() as log:
        try:
            result = run(args, log)
        except Exception:
            log.seek(0)
            tail = log.read().decode(errors="replace").splitlines()[-25:]
            for line in tail:
                if not re.search("key|token|argv|command", line, re.I):
                    print(line)
            raise
    with args.out.open("x", encoding="utf-8") as output:
        json.dump(result, output, indent=2)
        output.write("\n")
