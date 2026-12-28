"""Windows loopback integration test with two real CPU RPC worker processes."""

import argparse
import ctypes
from ctypes import wintypes
import http.client
import json
import os
import secrets
import signal
import socket
import subprocess
import time
import urllib.error
import urllib.request
from pathlib import Path


def free_port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


def stop(process):
    if process.poll() is None:
        try:
            process.send_signal(signal.CTRL_BREAK_EVENT)
            process.wait(timeout=10)
        except (OSError, subprocess.TimeoutExpired):
            process.terminate()
            process.wait(timeout=10)


def crash_rpc(process):
    """Terminate the known worker's RPC child, leaving the worker to observe its exit."""
    class Entry(ctypes.Structure):
        _fields_=[("dwSize",wintypes.DWORD),("cntUsage",wintypes.DWORD),
                  ("th32ProcessID",wintypes.DWORD),("th32DefaultHeapID",ctypes.c_size_t),
                  ("th32ModuleID",wintypes.DWORD),("cntThreads",wintypes.DWORD),
                  ("th32ParentProcessID",wintypes.DWORD),("pcPriClassBase",wintypes.LONG),
                  ("dwFlags",wintypes.DWORD),("szExeFile",wintypes.WCHAR*260)]
    kernel=ctypes.WinDLL("kernel32",use_last_error=True)
    kernel.CreateToolhelp32Snapshot.argtypes=[wintypes.DWORD,wintypes.DWORD]
    kernel.CreateToolhelp32Snapshot.restype=wintypes.HANDLE
    kernel.Process32FirstW.argtypes=[wintypes.HANDLE,ctypes.POINTER(Entry)]
    kernel.Process32NextW.argtypes=kernel.Process32FirstW.argtypes
    kernel.OpenProcess.argtypes=[wintypes.DWORD,wintypes.BOOL,wintypes.DWORD]
    kernel.OpenProcess.restype=wintypes.HANDLE
    kernel.TerminateProcess.argtypes=[wintypes.HANDLE,wintypes.UINT]
    kernel.CloseHandle.argtypes=[wintypes.HANDLE]
    snapshot=kernel.CreateToolhelp32Snapshot(2,0)
    if snapshot in (None,ctypes.c_void_p(-1).value):
        raise ctypes.WinError(ctypes.get_last_error())
    targets=[]
    try:
        entry=Entry();entry.dwSize=ctypes.sizeof(Entry)
        found=kernel.Process32FirstW(snapshot,ctypes.byref(entry))
        while found:
            if entry.th32ParentProcessID==process.pid and entry.szExeFile.lower() in ("rpc-server.exe","ggml-rpc-server.exe"):
                targets.append(entry.th32ProcessID)
            found=kernel.Process32NextW(snapshot,ctypes.byref(entry))
    finally:
        kernel.CloseHandle(snapshot)
    if len(targets)!=1 or process.poll() is not None:
        raise RuntimeError("Expected exactly one live RPC child")
    handle=kernel.OpenProcess(1,False,targets[0])
    if not handle:
        raise ctypes.WinError(ctypes.get_last_error())
    try:
        if not kernel.TerminateProcess(handle,1):
            raise ctypes.WinError(ctypes.get_last_error())
    finally:
        kernel.CloseHandle(handle)
    process.wait(timeout=10)


def run(model, stream_fault=False):
    gateway, upstream, rpc_a, rpc_b = (free_port() for _ in range(4))
    env = dict(os.environ, KIKI_WORKER_TOKEN=secrets.token_hex(20),
               KIKI_API_TOKEN=secrets.token_hex(20))
    admin, client = env["KIKI_WORKER_TOKEN"], env["KIKI_API_TOKEN"]
    processes = []

    def start(args):
        process = subprocess.Popen(args, env=env,
                                   creationflags=subprocess.CREATE_NEW_PROCESS_GROUP,
                                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        processes.append(process)
        return process

    def request(path, data=None, method=None, token=admin):
        req = urllib.request.Request(
            f"http://127.0.0.1:{gateway}" + path,
            data=json.dumps(data).encode() if data is not None else None,
            headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"},
            method=method)
        with urllib.request.urlopen(req, timeout=110) as response:
            return response.read()

    def wait(predicate, timeout=150):
        until = time.monotonic() + timeout
        while time.monotonic() < until:
            try:
                result = predicate()
                if result:
                    return result
            except OSError:
                pass
            time.sleep(1)
        raise TimeoutError("condition not reached")

    def worker(name, rpc):
        return start(["bin/kiki-worker.exe", "-id", name, "-device", "CPU",
                      "-gateway", f"http://127.0.0.1:{gateway}", "-rpc", f"127.0.0.1:{rpc}"])

    def model_status():
        rows = json.loads(request("/internal/models"))
        return rows[0] if rows else {}

    def answer():
        data = request("/v1/chat/completions", {
            "model": "recovery-test", "stream": True, "temperature": 0, "max_tokens": 16,
            "messages": [{"role": "user", "content": "17 + 25의 답을 숫자로만 출력하세요."}]
        }, token=client)
        text = ""
        for line in data.splitlines():
            if line.startswith(b"data:") and line[5:].strip() != b"[DONE]":
                text += "".join(c["delta"].get("content") or ""
                                for c in json.loads(line[5:]).get("choices", []))
        assert text.strip() == "42" and b"[DONE]" in data, data
        return text.strip()

    def ready_after(count):
        status = model_status()
        return status if status.get("state") == "ready" and status["recoveries"] >= count else None

    def unavailable():
        try:
            request("/v1/models", token=client)
        except urllib.error.HTTPError as exc:
            assert exc.code == 503, exc.code
            return True
        return False

    def interrupt_stream(process):
        req = urllib.request.Request(
            f"http://127.0.0.1:{gateway}/v1/chat/completions",
            data=json.dumps({"model":"recovery-test","stream":True,"temperature":0,
                             "max_tokens":512,"messages":[{"role":"user","content":
                             "Write the integers from 1 to 1000 separated by spaces. Output only the numbers."}]}).encode(),
            headers={"Authorization":"Bearer "+client,"Content-Type":"application/json"})
        start_at=time.monotonic()
        killed_at=None
        chunks=0
        terminal=False
        final_reason=None
        error=None
        with urllib.request.urlopen(req,timeout=110) as response:
            assert response.status==200
            try:
                for line in response:
                    if not line.startswith(b"data:"):
                        continue
                    data=line[5:].strip()
                    if data==b"[DONE]":
                        terminal=True
                        break
                    event=json.loads(data)
                    for choice in event.get("choices",[]):
                        if choice.get("finish_reason") is not None:
                            final_reason=choice["finish_reason"]
                        if choice.get("delta",{}).get("content"):
                            chunks+=1
                    if chunks>=3 and killed_at is None:
                        killed_at=time.monotonic()
                        try:
                            crash_rpc(process)
                            fault_mode="abrupt RPC child termination"
                        except (OSError,RuntimeError,subprocess.TimeoutExpired) as exc:
                            print("RPC child termination unavailable:",exc,flush=True)
                            stop(process)
                            fault_mode="worker interrupt"
            except (OSError,http.client.HTTPException) as exc:
                error=type(exc).__name__
        assert killed_at is not None and not terminal and final_reason is None, (chunks,terminal,final_reason)
        return killed_at,{"content_chunks":chunks,"fault_mode":fault_mode,"first_to_failure_seconds":round(killed_at-start_at,2),
                          "stream_end_seconds":round(time.monotonic()-killed_at,2),
                          "done_received":terminal,"finish_reason":final_reason,"transport_end":error or "EOF"}

    try:
        start(["bin/kiki-gatewayd.exe", "-model-state-dir", "", "-chat-dir", "", "-listen", f"127.0.0.1:{gateway}",
               "-upstream", f"http://127.0.0.1:{upstream}", "-model-dir", str(model.parent),
               "-llama-bin", "llama-server.exe"])
        wait(lambda: request("/health"))
        workers = {"a": worker("a", rpc_a), "b": worker("b", rpc_b)}
        wait(lambda: len(json.loads(request("/internal/workers"))) == 2)
        try:
            initial = json.loads(request("/internal/models", {
                "id": "recovery-test", "file": model.name, "context": 4096, "allow_cpu": True}))
        except urllib.error.HTTPError as exc:
            print("Model start failed:",exc.read().decode(errors="replace"),flush=True)
            print("Registered devices:",request("/internal/workers").decode(),flush=True)
            raise
        first = initial["group"]["allocations"][0]["worker_id"]
        other = "b" if first == "a" else "a"
        assert answer() == "42"
        print("Initial worker:", first, flush=True)

        stream_result=None
        if stream_fault:
            begin,stream_result=interrupt_stream(workers[first])
            print("Interrupted stream:",json.dumps(stream_result),flush=True)
        else:
            begin = time.monotonic()
            stop(workers[first])
        wait(unavailable)
        unavailable_seconds=round(time.monotonic()-begin,2)
        recovered = wait(lambda: ready_after(1))
        seconds = round(time.monotonic() - begin, 2)
        assert recovered["group"]["allocations"][0]["worker_id"] == other
        assert len(json.loads(request("/internal/groups"))) == 1
        assert answer() == "42"
        print("Failover worker:", other, "seconds:", seconds, flush=True)

        stop(workers[other])
        wait(lambda: model_status().get("state") == "waiting")
        assert unavailable() and json.loads(request("/internal/groups")) == []
        return_begin = time.monotonic()
        workers[first] = worker(first, rpc_a if first == "a" else rpc_b)
        restored = wait(lambda: ready_after(2))
        return_seconds = round(time.monotonic() - return_begin, 2)
        assert restored["group"]["allocations"][0]["worker_id"] == first
        assert answer() == "42"
        print("Worker returned:", first, "seconds:", return_seconds, flush=True)

        request("/internal/models/recovery-test", method="DELETE")
        assert json.loads(request("/internal/groups")) == []
        assert json.loads(request("/internal/models")) == []
        assert unavailable()
        with socket.socket() as sock:
            sock.settimeout(1)
            assert sock.connect_ex(("127.0.0.1", upstream)) != 0
        return {"initial_worker": first, "failover_worker": other, "failover_seconds": seconds,
                "return_seconds": return_seconds, "recoveries": restored["recoveries"],
                "attempts": restored["recovery_attempts"], "answer": "42",
                "capacity_wait": True, "released": True, "upstream_closed": True,
                "unavailable_seconds":unavailable_seconds,"stream_fault":stream_result}
    finally:
        for process in reversed(processes):
            stop(process)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("model", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--stream-fault",action="store_true")
    args = parser.parse_args()
    if not args.model.is_file() or args.out.exists():
        parser.error("Specify an existing model and a new output file")
    result = run(args.model.resolve(),args.stream_fault)
    with args.out.open("x", encoding="utf-8") as out:
        json.dump(result, out, indent=2)
        out.write("\n")
    print(json.dumps(result), flush=True)
