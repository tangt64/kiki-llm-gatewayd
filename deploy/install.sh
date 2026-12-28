#!/usr/bin/env bash
# Rootless Podman Quadlet for a local gateway. Run as the service user.
set -euo pipefail
umask 077
mode=${1:-cpu}
origin=${2:-http://127.0.0.1:8080}
host=${3:-$(hostname -s)}
[[ $origin =~ ^http://127\.0\.0\.1:[0-9]{1,5}$ && $host =~ ^[a-zA-Z0-9._-]+$ ]] || exit 2
device=
case "$mode" in
 cpu) ;;
 cuda) device="AddDevice=nvidia.com/gpu=all" ;;
 wsl)
   test -c /dev/dxg && test -e /usr/lib/wsl/lib/libcuda.so.1 || exit 3
   device='AddDevice=/dev/dxg
Volume=/usr/lib/wsl:/usr/lib/wsl:ro
Environment=LD_LIBRARY_PATH=/usr/lib/wsl/lib:/app:/usr/local/cuda/lib64:/usr/local/nvidia/lib64' ;;
 *) echo "choose cpu, cuda or wsl" >&2; exit 2 ;;
esac
image=localhost/kiki-agent:0.20.0-beta.1-$mode
podman image exists "$image"
base=${XDG_CONFIG_HOME:-$HOME/.config}
dir=$base/containers/systemd
mkdir -p "$dir" "$base/kiki"
key=$base/kiki/worker.env
if [[ -n ${KIKI_WORKER_TOKEN:-} ]]; then
 [[ $KIKI_WORKER_TOKEN != *$'\n'* && $KIKI_WORKER_TOKEN != *$'\r'* ]] || exit 2
 tmp=$(mktemp "$key.XXXXXX")
 printf 'KIKI_WORKER_TOKEN=%s\n' "$KIKI_WORKER_TOKEN" > "$tmp"
 mv "$tmp" "$key"
fi
test -s "$key" || { echo 'Export KIKI_WORKER_TOKEN first' >&2; exit 2; }
runtime=
if [[ ${KIKI_RUNTIME_SYNC:-0} == 1 ]]; then
 test -z "${KIKI_RUNTIME_CATALOG:-}" || exit 2
 runtime="Environment=KIKI_RUNTIME_SYNC=1"
elif [[ -n ${KIKI_RUNTIME_CATALOG:-} ]]; then
 test -f "$KIKI_RUNTIME_CATALOG"
 install -m 600 "$KIKI_RUNTIME_CATALOG" "$base/kiki/runtime.json"
 runtime="Volume=$base/kiki/runtime.json:/runtime.json:ro
Environment=KIKI_RUNTIME_CATALOG=/runtime.json"
fi
cat > "$dir/kiki-agent.container" <<EOF
[Unit]
Description=KIKI Node Agent
StartLimitIntervalSec=0
[Container]
Image=$image
Pull=never
ContainerName=kiki-node014
Network=host
UserNS=keep-id:uid=10001,gid=10001
Volume=kiki-node014-cache:/cache:U
EnvironmentFile=$key
DropCapability=ALL
NoNewPrivileges=true
$device
$runtime
Exec=-cache-dir /cache -gateway $origin -host-id $host -rpc-base 52100 -serve-base 52300
[Service]
Restart=always
RestartSec=3
TimeoutStartSec=180
[Install]
WantedBy=default.target
EOF
systemctl --user daemon-reload
systemctl --user restart kiki-agent.service
loginctl show-user "$(id -un)" -p Linger | grep -qx Linger=yes || echo "Enable linger for boot without login" >&2
