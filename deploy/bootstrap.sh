#!/usr/bin/env bash
# Run from a private directory containing compose.yaml and models/demo.gguf.
set -euo pipefail
umask 077
export PREFIX=${PREFIX:-ghcr.io/tangt64}
engine=${ENGINE:-podman}
compose=("$engine" compose)
if [[ "$engine" == podman ]] && command -v podman-compose >/dev/null; then compose=(podman-compose); fi
[[ -f models/demo.gguf && ! -e gateway.env && ! -e agent.env && ! -e demo.env && ! -e certs ]] || { echo "Need models/demo.gguf and fresh directory" >&2; exit 1; }
[[ $(stat -c %a .) == 700 ]] || { echo "Use a dedicated mode 700 directory"; exit 1; }
mkdir -m 755 certs
admin=$(openssl rand -hex 32)
api=$(openssl rand -hex 32)
printf 'KIKI_WORKER_TOKEN=%s\nKIKI_API_TOKEN=%s\n' "$admin" "$api" >gateway.env
printf 'KIKI_API_TOKEN=%s\nKIKI_DEMO_TOKEN=%s\n' "$api" "$(openssl rand -hex 32)" >demo.env
touch agent.env
openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj /CN=localhost -addext subjectAltName=IP:127.0.0.1,DNS:localhost -keyout certs/demo.key -out certs/demo.pem 2>/dev/null
"${compose[@]}" up -d gateway
gw=$("${compose[@]}" ps -q | tail -1)
for i in {1..60}; do
 if "$engine" exec "$gw" cat /data/kiki-model-state/tls/ca.pem >certs/ca.pem 2>/dev/null && test -s certs/ca.pem; then break; fi
 sleep 1
done
test -s certs/ca.pem
chmod 444 certs/{ca.pem,demo.key,demo.pem}
call(){
 printf 'Authorization: Bearer %s\n' "$admin" | curl --noproxy '*' -fsS --max-time 300 --cacert certs/ca.pem --resolve gateway:28443:127.0.0.1 -H @- -H 'Content-Type: application/json' "https://gateway:28443/internal/$1" "${@:2}"
}
call enrollment -d '{"host":"pod-cpu","minutes":15}' | python3 -c 'import json,sys;print("KIKI_JOIN_TOKEN="+json.load(sys.stdin)["token"])' >agent.env
"${compose[@]}" up -d agent
for i in {1..90}; do
 if call workers | python3 -c 'import sys,json;sys.exit(not json.load(sys.stdin))'; then break; fi
 sleep 1
done
call workers | python3 -c 'import sys,json;assert json.load(sys.stdin)'
: >agent.env
for attempt in {1..12}; do
 if call models -d '{"id":"stories","file":"demo.gguf","context":1024,"overhead_mib":128,"allow_cpu":true}' >/dev/null; then break; fi
 if call models | grep -q '"state":"ready"'; then break; fi
 [[ $attempt != 12 ]] || exit 1
 sleep 3
done
"${compose[@]}" up -d demo

