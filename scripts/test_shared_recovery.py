"""Exercise a gateway against an existing loopback Qwen3-8B server.
The temporary relay can only forward health, models and the fixed test request.
No model process or control operation is created by this test.
"""
import argparse
import contextlib
import http.client
import http.server
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import threading
import time

MODEL = "Qwen3-8B"
SERVER = 19326
REQUEST = {"model": MODEL, "messages": [{"role": "user", "content": "Answer with exactly the two words KIKI OK"}],
           "temperature": 0, "max_tokens": 12}
TOKEN = os.getenv("KIKI_UPSTREAM_TOKEN", "")


def call(port, path, token="", data=None, timeout=8):
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=timeout)
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    try:
        conn.request("POST" if data is not None else "GET", path, data, headers)
        res = conn.getresponse()
        return res.status, res.read()
    finally:
        conn.close()


def check_shared():
    code, health = call(SERVER, "/health", TOKEN)
    if code != 200 or json.loads(health)["status"] != "ok":
        raise RuntimeError("Existing shared server unavailable")
    code, models = call(SERVER, "/v1/models", TOKEN)
    if code != 200 or MODEL not in [m["id"] for m in json.loads(models)["data"]]:
        raise RuntimeError("Existing shared model unavailable")


class Relay(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_GET(self):
        if self.path not in ("/health", "/v1/models"):
            return self.send_error(404)
        self.respond()

    def do_POST(self):
        if self.path != "/v1/chat/completions":
            return self.send_error(404)
        if self.headers.get("Authorization") != "Bearer " + self.server.key:
            return self.send_error(401)
        n = int(self.headers.get("Content-Length", 0))
        if n < 1 or n > 2048 or json.loads(self.rfile.read(n)) != REQUEST:
            return self.send_error(400)
        self.respond(json.dumps(REQUEST))

    def respond(self, data=None):
        code, body = call(SERVER, self.path, TOKEN, data, timeout=240)
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


@contextlib.contextmanager
def relay(port, key):
    with http.server.ThreadingHTTPServer(("127.0.0.1", port), Relay) as server:
        server.key = key
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            yield server.server_port
        finally:
            server.shutdown()
            thread.join()


def exercise(binary):
    check_shared()
    key, admin, user = (secrets.token_hex(24) for _ in range(3))
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        port = sock.getsockname()[1]

    def state():
        code, body = call(port, "/internal/ui/shared", admin)
        assert code == 200
        return json.loads(body)["ready"]

    def ask(label, expected):
        check_shared()
        start = time.monotonic()
        code, body = call(port, "/v1/chat/completions", user, json.dumps(REQUEST), timeout=245)
        elapsed = round(time.monotonic() - start, 3)
        result = json.loads(body)
        if code != expected:
            raise RuntimeError(f"{label} unexpected status {code}")
        answer = result["choices"][0]["message"]["content"] if code == 200 else result["error"]
        assert answer.strip()
        print(json.dumps(dict(trial=label, status=code, seconds=elapsed, answer=answer,
                              usage=result.get("usage"))), flush=True)

    process = None
    with tempfile.TemporaryDirectory(prefix="kiki-shared-") as tmp:
        try:
            with relay(0, key) as hop:
                args = [binary, "-listen", f"127.0.0.1:{port}", "-upstream", f"http://127.0.0.1:{hop}",
                        "-shared-model", MODEL]
                process = subprocess.Popen(args, cwd=tmp, env={**os.environ, "KIKI_UPSTREAM_TOKEN": key,
                                           "KIKI_WORKER_TOKEN": admin, "KIKI_API_TOKEN": user})
                for _ in range(60):
                    if process.poll() is not None:
                        raise RuntimeError("Test gateway exited")
                    try:
                        if state():
                            break
                    except OSError:
                        pass
                    time.sleep(0.25)
                else:
                    raise RuntimeError("Test gateway unavailable")
                ask("before", 200)
            assert not state()
            ask("relay_offline", 503)
            with relay(hop, key):
                start = time.monotonic()
                assert state()
                print("ready_ms", round((time.monotonic() - start)*1000), flush=True)
                ask("restored", 200)
                assert process.poll() is None
        finally:
            if process is not None and process.poll() is None:
                process.terminate()
                process.wait(timeout=10)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("gateway", type=Path)
    args = parser.parse_args()
    exercise(str(args.gateway.resolve(strict=True)))
