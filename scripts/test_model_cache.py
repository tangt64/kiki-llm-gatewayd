"""Windows integration test for cache APIs and optional public GGUF download."""

import argparse
import hashlib
import json
import os
import secrets
import socket
import subprocess
import tempfile
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

from test_model_recovery import free_port, stop


MODEL_URL = "https://huggingface.co/ggml-org/tiny-llamas/resolve/main/stories15M-q4_0.gguf"
MODEL_HASH = "6151b1929d7f5aa3385d9ddef3393e55587c0a55de661562322bc51dfda93a04"
MODEL_SIZE = 19077344


def run(public):
    admin, client = secrets.token_hex(20), secrets.token_hex(20)
    env = dict(os.environ,KIKI_WORKER_TOKEN=admin,KIKI_API_TOKEN=client)
    gateway,upstream,rpc=(free_port() for _ in range(3))
    processes=[]
    data=b"GGUF integration fixture"
    ranges=[]
    interrupted=False
    public_data=None

    class Source(BaseHTTPRequestHandler):
        def do_GET(self):
            nonlocal interrupted
            if self.path=="/public-prefix":
                assert public_data is not None
                self.send_response(200)
                self.send_header("Content-Length",str(len(public_data)))
                self.end_headers()
                self.wfile.write(public_data[:1024*1024])
                self.wfile.flush()
                self.close_connection=True
                return
            if self.path=="/resume":
                if not interrupted:
                    interrupted=True
                    self.send_response(200)
                    self.send_header("Content-Length",str(len(data)))
                    self.end_headers()
                    self.wfile.write(data[:9])
                    self.wfile.flush()
                    self.close_connection=True
                    return
                requested=self.headers.get("Range")
                ranges.append(requested)
                assert requested=="bytes=9-",requested
                self.send_response(206)
                self.send_header("Content-Range",f"bytes 9-{len(data)-1}/{len(data)}")
                self.send_header("Content-Length",str(len(data)-9))
                self.end_headers()
                self.wfile.write(data[9:])
                return
            self.send_response(200)
            self.send_header("Content-Length",str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        def log_message(self,*args):
            pass

    source=ThreadingHTTPServer(("127.0.0.1",0),Source)
    threading.Thread(target=source.serve_forever,daemon=True).start()

    def start(args):
        p=subprocess.Popen(args,env=env,creationflags=subprocess.CREATE_NEW_PROCESS_GROUP,
                           stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        processes.append(p)
        return p

    def call(path,body=None,method=None,token=admin):
        req=urllib.request.Request(f"http://127.0.0.1:{gateway}"+path,
            data=json.dumps(body).encode() if body is not None else None,
            headers={"Authorization":"Bearer "+token,"Content-Type":"application/json"},method=method)
        with urllib.request.urlopen(req,timeout=120) as r:
            return r.read()

    def fail(path,status,body=None,method=None,token=admin):
        try:
            call(path,body,method,token)
        except urllib.error.HTTPError as exc:
            assert exc.code==status,(exc.code,exc.read())
        else:
            raise AssertionError(f"expected {status} at {path}")

    def wait(path,pred=bool):
        until=time.monotonic()+30
        while time.monotonic()<until:
            try:
                v=call(path)
                if pred(v):return
            except OSError:
                pass
            time.sleep(.5)
        raise TimeoutError(path)

    def cache():
        return json.loads(call("/internal/cache"))

    with tempfile.TemporaryDirectory(prefix="kiki-cache-test-") as tmp:
        root=Path(tmp)
        models=root/"models";models.mkdir()
        directory=root/"cache"
        try:
            gateway_args=["bin/kiki-gatewayd.exe","-model-state-dir","","-chat-dir","","-listen",f"127.0.0.1:{gateway}",
                   "-upstream",f"http://127.0.0.1:{upstream}","-model-dir",str(models),
                   "-cache-dir",str(directory),"-cache-mib","32","-cache-local-http"]
            gateway_process=start(gateway_args)
            wait("/health")
            duplicate=start(["bin/kiki-gatewayd.exe","-model-state-dir","","-chat-dir","","-listen",f"127.0.0.1:{free_port()}",
                             "-cache-dir",str(directory),"-cache-mib","32"])
            assert duplicate.wait(timeout=10)!=0,"second cache owner accepted"
            fixture={"file":"fixture.gguf","url":f"http://127.0.0.1:{source.server_port}/fixture",
                     "sha256":hashlib.sha256(data).hexdigest(),"size_bytes":len(data)}
            fail("/internal/cache",401,token=client)
            fail("/internal/cache",422,dict(fixture,sha256="0"*64))
            assert cache()["used_bytes"]==0 and cache()["pending_bytes"]==0
            result=json.loads(call("/internal/cache",fixture))
            assert result["sha256"]==fixture["sha256"]
            call("/internal/cache/fixture.gguf/verify",{})
            assert cache()["used_bytes"]==len(data)
            stop(gateway_process)
            gateway_process=start(gateway_args)
            wait("/health")
            assert cache()["entries"][0]["sha256"]==fixture["sha256"]
            call("/internal/cache/fixture.gguf/verify",{})
            fail("/internal/cache",409,dict(fixture,sha256="0"*64))
            fail("/internal/cache",507,dict(fixture,file="oversize.gguf",size_bytes=40*1024**2))
            call("/internal/cache/prune",{"target_bytes":0})
            assert cache()["entries"]==[]
            resume=dict(fixture,file="resume.gguf",url=f"http://127.0.0.1:{source.server_port}/resume")
            fail("/internal/cache",502,resume)
            snapshot=cache()
            assert snapshot["used_bytes"]==0 and snapshot["pending_bytes"]==len(data)
            assert snapshot["partials"][0]["received_bytes"]==9
            stop(gateway_process)
            gateway_process=start(gateway_args)
            wait("/health")
            assert cache()["partials"][0]["received_bytes"]==9
            call("/internal/cache",resume)
            assert ranges==["bytes=9-"] and cache()["pending_bytes"]==0 and cache()["partials"]==[]
            call("/internal/cache/resume.gguf/verify",{})
            call("/internal/cache/resume.gguf",method="DELETE")
            print("PASS local HTTP, auth, hash rejection, size limit, prune",flush=True)
            report={"local_http":True,"hash_rejection":True,"quota":True,"prune":True,
                    "exclusive_cache_owner":True,"restart_persistence":True,
                    "interrupted_bytes":9,"range_resume":True,"resume_after_restart":True}
            if public:
                record={"file":"stories15M.gguf","url":MODEL_URL,"sha256":MODEL_HASH,"size_bytes":MODEL_SIZE}
                started=time.monotonic()
                try:
                    entry=json.loads(call("/internal/cache",record))
                except urllib.error.HTTPError as exc:
                    print("Public model error:",exc.code,exc.read().decode(errors="replace"),flush=True)
                    raise
                report["public_download_seconds"]=round(time.monotonic()-started,2)
                assert entry["size_bytes"]==MODEL_SIZE and entry["sha256"]==MODEL_HASH
                call("/internal/cache/stories15M.gguf/verify",{})
                report["public_sha256"]=entry["sha256"]
                report["public_bytes"]=entry["size_bytes"]
                print("Verified public GGUF:",MODEL_SIZE,flush=True)
                public_data=(directory/"stories15m.gguf.entry"/"model.gguf").read_bytes()
                call("/internal/cache/stories15M.gguf",method="DELETE")
                seeded=dict(record,url=f"http://127.0.0.1:{source.server_port}/public-prefix")
                fail("/internal/cache",502,seeded)
                assert cache()["partials"][0]["received_bytes"]==1024*1024
                resumed=json.loads(call("/internal/cache",record))
                assert resumed["sha256"]==MODEL_HASH and resumed["size_bytes"]==MODEL_SIZE
                call("/internal/cache/stories15M.gguf/verify",{})
                report["public_resume_seed_bytes"]=1024*1024
                report["public_resumed_from_bytes"]=resumed.get("resumed_from_bytes",0)
                print("Public resume verified:",report["public_resumed_from_bytes"],flush=True)
                worker_args=["bin/kiki-worker.exe","-id","cache-cpu","-device","CPU",
                             "-gateway",f"http://127.0.0.1:{gateway}","-rpc",f"127.0.0.1:{rpc}"]
                worker=start(worker_args)
                wait("/internal/workers",lambda b:bool(json.loads(b)))
                status=json.loads(call("/internal/models",{"id":"tiny","file":"stories15M.gguf","context":128,"allow_cpu":True}))
                assert status["state"]=="ready"
                assert cache()["entries"][0]["pinned"]
                fail("/internal/cache/stories15M.gguf",409,method="DELETE")
                fail("/internal/cache/prune",507,{"target_bytes":0})
                response=call("/v1/chat/completions",{"model":"tiny","messages":[{"role":"user","content":"Once upon a time"}],"max_tokens":8,"stream":True},token=client)
                assert b"[DONE]" in response and b"content" in response
                stop(worker)
                wait("/internal/models",lambda b:bool(json.loads(b)) and json.loads(b)[0]["state"]=="waiting")
                assert cache()["entries"][0]["pinned"] and json.loads(call("/internal/groups"))==[]
                fail("/internal/cache/stories15M.gguf",409,method="DELETE")
                start(worker_args)
                wait("/internal/models",lambda b:bool(json.loads(b)) and json.loads(b)[0]["state"]=="ready" and json.loads(b)[0]["recoveries"]==1)
                assert cache()["entries"][0]["pinned"]
                response=call("/v1/chat/completions",{"model":"tiny","messages":[{"role":"user","content":"Once upon a time"}],"max_tokens":8,"stream":True},token=client)
                assert b"[DONE]" in response and b"content" in response
                call("/internal/models/tiny",method="DELETE")
                assert not cache()["entries"][0]["pinned"]
                call("/internal/cache/stories15M.gguf",method="DELETE")
                assert cache()["entries"]==[]
                report.update(inference=True,pin_protection=True,pin_during_recovery=True,recovery_inference=True,release_and_delete=True)
                print("PASS actual cache model load and response, pin protection, deletion",flush=True)
            return report
        finally:
            for p in reversed(processes):
                stop(p)
            source.shutdown()
            source.server_close()


if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--public",action="store_true")
    parser.add_argument("--out",type=Path,required=True)
    args=parser.parse_args()
    if args.out.exists():parser.error("Output already exists")
    result=run(args.public)
    with args.out.open("x",encoding="utf-8") as f:
        json.dump(result,f,indent=2);f.write("\n")
    print(json.dumps(result),flush=True)
