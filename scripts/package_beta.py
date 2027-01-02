"""Build unsigned beta candidates without publishing or collecting local data."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile
import zipfile

root = Path(__file__).resolve().parents[1]
os.chdir(root)
version = re.search(r'const Version = "([^"]+)"', Path("internal/buildinfo/version.go").read_text()).group(1)
if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+-beta\.[0-9]+", version):
    raise SystemExit("expected a beta version")
out = root / "bin" / "releases" / version
out.mkdir(parents=True, exist_ok=True)
tools = ["kiki", "kiki-agent", "kiki-gatewayd", "kiki-worker"]
files = []
for target in ("windows", "linux"):
    name = f"kiki-{version}-{target}-amd64"
    dst = out / name
    dst.mkdir(exist_ok=True)
    env = dict(os.environ, GOOS=target, GOARCH="amd64", CGO_ENABLED="0", GOAMD64="v1")
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w", "-o", str(dst) + os.sep,
                    *("./cmd/" + t for t in tools)], env=env, check=True)
    payload = [dst / (t + (".exe" if target == "windows" else "")) for t in tools]
    for doc in ("LICENSE", "BETA.md", "BETA.en.md", "THIRD_PARTY_NOTICES.md"):
        p = dst / doc
        p.write_bytes(Path(doc).read_bytes())
        payload.append(p)
    if target == "windows":
        launcher = dst / "start_shared.ps1"
        launcher.write_bytes(Path("scripts/start_shared.ps1").read_bytes())
        payload.append(launcher)
    else:
        version_file = dst / "podman-release.version"
        version_file.write_text(version + "\n", encoding="ascii", newline="\n")
        payload.append(version_file)
        deployment = [
            Path("deploy/podman.sh"),
            Path("deploy/verify-podman-pulls.sh"),
            Path("deploy/bootstrap.sh"),
            Path("deploy/compose.yaml"),
            Path("deploy/compose.cuda-agent.yaml"),
            *sorted(Path("deploy/quadlet").glob("*")),
        ]
        for source in deployment:
            if not source.is_file():
                continue
            bundled = dst / source
            bundled.parent.mkdir(parents=True, exist_ok=True)
            bundled.write_bytes(source.read_bytes())
            payload.append(bundled)
    go_root = Path(subprocess.check_output(["go","env","GOROOT"], text=True).strip())
    go_license = dst / "LICENSE-Go.txt"
    go_license.write_bytes((go_root / "LICENSE").read_bytes())
    payload.append(go_license)
    if target == "windows":
        archive = out / (name + ".zip")
        with zipfile.ZipFile(archive, "w") as z:
            for p in payload:
                info = zipfile.ZipInfo(name + "/" + p.name)
                info.create_system = 3
                info.external_attr = 0o100644 << 16
                z.writestr(info,p.read_bytes(),compress_type=zipfile.ZIP_DEFLATED)
        with zipfile.ZipFile(archive) as z:
            if z.testzip() is not None: raise RuntimeError("bad zip")
    else:
        import gzip
        archive = out / (name + ".tar.gz")
        with archive.open("wb") as raw, gzip.GzipFile(filename="",mode="wb",fileobj=raw,mtime=0) as gz, tarfile.open(fileobj=gz, mode="w") as tar:
            for p in payload:
                info = tarfile.TarInfo(name + "/" + p.relative_to(dst).as_posix())
                info.size = p.stat().st_size
                info.mode = 0o755 if p.name in tools or p.suffix == ".sh" else 0o644
                with p.open("rb") as src:
                    tar.addfile(info,src)
        with tarfile.open(archive) as tar:
            if len(tar.getmembers()) != len(payload): raise RuntimeError("bad tar")
    files.append(archive)
manifest = out / "release.json"
manifest.write_text(json.dumps({"version":version,"channel":os.environ.get("KIKI_RELEASE_CHANNEL","local-preview"),"license":"Apache-2.0",
    "go":subprocess.check_output(["go","version"],text=True).strip(),
    "archives":[p.name for p in files]},indent=2)+"\n", encoding="utf8")
files.append(manifest)
(out/"SHA256SUMS").write_bytes("".join(f"{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}\n" for p in files).encode())
print(out)

