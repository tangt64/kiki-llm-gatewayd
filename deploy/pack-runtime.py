"""Build a flat, hash-pinned runtime from a trusted llama.cpp installation."""
import argparse, hashlib, json, pathlib, zipfile
p = argparse.ArgumentParser(description=__doc__)
p.add_argument("source", type=pathlib.Path)
p.add_argument("output", type=pathlib.Path)
p.add_argument("origin")
p.add_argument("version")
p.add_argument("backend", choices=["cuda", "vulkan", "cpu"])
p.add_argument("--arch", default="amd64")
a = p.parse_args()
windows = (a.source / "llama-server.exe").exists()
suffix = ".exe" if windows else ""
platform = "windows" if windows else "linux"
name = f"{platform}-{a.arch}-{a.backend}"
a.output.mkdir(parents=True, exist_ok=True)
path = a.output / (name + ".zip")
with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED, compresslevel=1) as z:
    for exe in ("llama-server", "rpc-server"):
        src = a.source / (exe + suffix)
        if exe == "rpc-server" and not src.exists():
            src = a.source / ("ggml-rpc-server" + suffix)
        z.write(src, exe + suffix)
    for src in sorted(a.source.iterdir()):
        if src.is_file() and (src.suffix.lower() == ".dll" or ".so" in src.name):
            z.write(src, src.name)
h = hashlib.sha256()
with path.open("rb") as f:
    for b in iter(lambda: f.read(1048576), b""):
        h.update(b)
print(json.dumps(dict(os=platform, arch=a.arch, backend=a.backend, version=a.version,
                      url=a.origin.rstrip("/") + "/" + path.name, sha256=h.hexdigest())))
