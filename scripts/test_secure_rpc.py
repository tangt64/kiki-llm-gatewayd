"""End-to-end test with built KIKI binaries, llama.cpp on PATH, OpenSSL and a small GGUF."""
import socket, hashlib, json, os, secrets, shutil, ssl, subprocess, sys, tempfile, time
from pathlib import Path
import urllib.request as http
from urllib.error import HTTPError

root = Path(sys.argv[1]).resolve()
model = Path(sys.argv[2]).resolve()
base = "https://127.0.0.1:24980"
admin, api = secrets.token_hex(32), secrets.token_hex(32)
children = []

def spawn(binary, *args, **env):
    exe = root/(binary+(".exe" if os.name=="nt" else ""))
    p = subprocess.Popen([exe,*args],env=dict(os.environ, **env),cwd=work)
    children.append(p)

def call(path, data=None, method=None, key=admin):
    r=http.Request(base+path,json.dumps(data).encode() if data else None,
        {"Authorization":"Bearer "+key,"Content-Type":"application/json"},method=method)
    with http.urlopen(r,context=ctx,timeout=100) as res:
        return json.loads(res.read() or "null")

def wait_for(fn):
    for _ in range(90):
        try:
            result=fn()
            if result:return result
        except OSError:pass
        if any(p.poll() is not None for p in children):raise RuntimeError("child exited")
        time.sleep(1)
    raise TimeoutError("registration")

with tempfile.TemporaryDirectory(prefix="kiki-sec-") as tmp:
    work=Path(tmp)
    auto="--auto" in sys.argv
    ca=work/"kiki-model-state/tls/ca.pem" if auto else work/"cert.pem"
    if not auto:
        subprocess.run(["openssl","req","-x509","-newkey","rsa:2048","-nodes","-keyout","key.pem","-out","cert.pem","-days","1","-subj","/CN=localhost","-addext","subjectAltName=IP:127.0.0.1"],cwd=work,check=True,stderr=subprocess.DEVNULL)
    (work/"models").mkdir()
    shutil.copyfile(model,work/"models/test.gguf")
    try:
        spawn("kiki-gatewayd","-local-ui","-listen","127.0.0.1:24980",*(["-tls-auto","-tls-lifetime","1m"] if auto else ["-tls-cert","cert.pem","-tls-key","key.pem"]),"-model-dir","models","-upstream","http://127.0.0.1:24981",KIKI_WORKER_TOKEN=admin,KIKI_API_TOKEN=api)
        path="/internal/enrollment"
        wait_for(lambda:ca.exists())
        ctx=ssl.create_default_context(cafile=str(ca))
        first=wait_for(lambda:call(path))["certificate"]
        assert first["auto"]==auto
        def fingerprint():
            with socket.create_connection(("127.0.0.1",24980),timeout=5) as sock:
                with ctx.wrap_socket(sock,server_hostname="127.0.0.1") as tls:
                    der=tls.getpeercert(binary_form=True)
                    (work/"peer.pem").write_text(ssl.DER_cert_to_PEM_cert(der))
                    return hashlib.sha256(der).hexdigest()
        assert fingerprint()==first["fingerprint"]
        grant=call(path,dict(host="beta2",minutes=5))
        if auto:
            spawn("kiki-agent","join","-supervise=false","-gpu-allow","none","-rpc-base","25120",APPDATA=str(work),XDG_CONFIG_HOME=str(work),KIKI_WORKER_TOKEN="",KIKI_JOIN_TOKEN=grant["token"],KIKI_CA_FILE="",KIKI_NODE_FILE="")
        else:
            spawn("kiki-agent","join","-supervise=false","-host-id","beta2","-gateway",base,"-gpu-allow","none","-rpc-base","25120",KIKI_WORKER_TOKEN="",KIKI_JOIN_TOKEN=grant["token"],KIKI_CA_FILE=str(work/"cert.pem"),KIKI_NODE_FILE=str(work/"identity.json"))
        # The agent advertises managed slots before launching their processes.
        wait_for(lambda:any(slot["running"] for n in call("/internal/nodes") for slot in n["managed"] if slot["id"]=="beta2-cpu"))
        workers=wait_for(lambda:call("/internal/workers"))
        print("TLS",call(path),workers[0]["rpc"],flush=True)
        assert workers[0]["rpc"]!="127.0.0.1:25120"
        if "--ui" in sys.argv:
            subprocess.run(["node",str(Path(__file__).with_name("test_security_ui.mjs")),base,str(work/"peer.pem"),str(auto)],check=True,timeout=70)
        result=call("/internal/models",dict(id="split",file="test.gguf",context=1024,overhead_mib=128,allow_cpu=True))
        print("placement",result["replicas"][0]["allocations"],flush=True)
        chat=call("/v1/chat/completions",dict(model="split",messages=[dict(role="user",content="Once upon a time")],max_tokens=8,temperature=0),key=api)
        state=next(item for item in call(path)["items"] if item["ID"]==grant["id"])
        print("inference",chat["usage"],state,flush=True)
        assert chat["usage"]["completion_tokens"] and state["Active"]>0
        if auto:
            wait_for(lambda:fingerprint()!=first["fingerprint"])
            current=call(path)["certificate"]
            assert current["fingerprint"]==fingerprint() and first["ca_fingerprint"]==current["ca_fingerprint"]
            assert current["expires"]>first["expires"]
            again=call("/v1/chat/completions",dict(model="split",messages=[dict(role="user",content="Tell me a story")],max_tokens=8,temperature=0),key=api)
            assert again["usage"]["completion_tokens"] and call("/internal/workers")
            print("renewed",first["expires"],current["expires"],again["usage"],flush=True)
        call(path,dict(id=grant["id"]),"DELETE")
        assert not call("/internal/nodes")
        call("/internal/models/split",method="DELETE")
        assert not call("/internal/workers")
        print("revocation OK",flush=True)
    finally:
        for p in reversed(children):
            if p.poll() is None:p.terminate()
            p.wait(timeout=10)
        time.sleep(2)
