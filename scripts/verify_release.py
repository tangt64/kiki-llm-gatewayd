"""Verify a signed KIKI release using a separately trusted public key fingerprint."""
from pathlib import Path
import argparse
import hashlib
import re
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("directory", type=Path)
parser.add_argument("key_sha256")
args = parser.parse_args()
root = args.directory
key = root/"beta-public.pem"

def digest(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

def verify(name):
    subprocess.run(["openssl", "dgst", "-sha256", "-verify", str(key),
                    "-signature", str(root/(name+".sig")), str(root/name)], check=True)

if digest(key) != args.key_sha256.lower():
    raise SystemExit("Untrusted signing key")
verify("SHA256SUMS")
seen = set()
for line in (root/"SHA256SUMS").read_text("ascii").splitlines():
    checksum, name = line.split("  ")
    if not re.fullmatch(r"release\.json|kiki-v[0-9.]+-beta\.\d+-(windows-amd64\.zip|linux-amd64\.tar\.gz)", name):
        raise SystemExit("Unexpected filename")
    if name in seen or digest(root/name) != checksum:
        raise SystemExit("Duplicate or corrupt file: "+name)
    verify(name)
    seen.add(name)
if len(seen) != 3 or "release.json" not in seen:
    raise SystemExit("Incomplete release")
print("Verified checksums and four detached signatures")

