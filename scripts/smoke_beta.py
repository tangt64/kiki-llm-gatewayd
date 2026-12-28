"""Exercise a fresh local beta archive. Optional GGUF inference uses disposable storage."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import time
import urllib.error
import urllib.request
import zipfile

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("archive",type=Path)
parser.add_argument("--model", type=Path)
parser.add_argument("--runtime-file", type=Path)
parser.add_argument("--port",type=int,default=22880)
args = parser.parse_args()
sums = (args.archive.parent/"SHA256SUMS").read_text().splitlines()
expected = hashlib.sha256(args.archive.read_bytes()).hexdigest()+"  "+args.archive.name
if expected not in sums:
    raise SystemExit("archive checksum mismatch")
base = f"http://127.0.0.1:{args.port}"
client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
def call(path, payload=None,method=None):
    request = urllib.request.Request(base+path,method=method,
        data=None if payload is None else json.dumps(payload).encode(),
        headers={"X-Kiki-UI":"local","Origin":base,"Sec-Fetch-Site":"same-origin","Content-Type":"application/json"})
    with client.open(request, timeout=90) as res:
        return json.loads(res.read() or b"null")
with tempfile.TemporaryDirectory(prefix="kiki beta ") as tmp:
    root = Path(tmp)
    if args.archive.suffix == ".zip":
        with zipfile.ZipFile(args.archive) as z:
            z.extractall(root)
    else:
        with tarfile.open(args.archive) as t:
            t.extractall(root, filter="data")
    folder, = root.iterdir()
    exe = folder / ("kiki.exe" if os.name=="nt" else "kiki")
    version = subprocess.check_output([exe,"version"],text=True).strip()
    if version not in folder.name:
        raise SystemExit("version mismatch")
    data = root/"user data"
    (data/"models").mkdir(parents=True)
    if args.model:
        shutil.copyfile(args.model,data/"models"/"test.gguf")
    cmd = [exe,"start","-cpu","-data",data,"-port",str(args.port)]
    if args.runtime_file:
        cmd.extend(["-runtime-file",args.runtime_file.resolve()])
    proc = subprocess.Popen(cmd,cwd=root)
    try:
        for _ in range(360):
            if proc.poll() is not None:
                raise SystemExit(f"launcher exited {proc.returncode}")
            try:
                with client.open(base+"/internal/workers",timeout=3) as r:
                    raise SystemExit("anonymous worker list unexpectedly allowed")
            except urllib.error.HTTPError as e:
                if e.code != 401:
                    raise
            except (OSError, urllib.error.URLError):
                time.sleep(1)
                continue
            workers=call("/internal/workers")
            if workers:
                break
            time.sleep(1)
        else:
            raise SystemExit("worker startup timeout")
        if not any(w["devices"][0]["name"]=="CPU" for w in workers):
            raise SystemExit("missing CPU worker")
        with client.open(base+"/",timeout=5) as res:
            if version not in res.read().decode():
                raise SystemExit("Web UI version mismatch")
        print(version,"UI, auth and CPU worker ready",flush=True)
        if args.model:
            time.sleep(4)
            call("/internal/models",dict(id="smoke",file="test.gguf",context=1024,overhead_mib=128,allow_cpu=True))
            chat=call("/v1/chat/completions",dict(model="smoke",messages=[dict(role="user",content="Once upon a time")],max_tokens=8,temperature=0))
            if not chat["usage"]["completion_tokens"]:
                raise SystemExit("empty model response")
            print(chat["system_fingerprint"],chat["usage"],flush=True)
            call("/internal/models/smoke",method="DELETE")
    finally:
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=30)
        time.sleep(2)

