#!/usr/bin/env bash
# Podman entry point for users of the container images.
set -euo pipefail
umask 077
root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
if [[ -r $root/podman-release.version ]]; then
 read -r default_tag < "$root/podman-release.version"
 default_prefix=ghcr.io/tangt64
else
 default_tag=$(sed -n 's/^const Version = "\([^"]*\)".*/\1/p' "$root/internal/buildinfo/version.go")
 default_prefix=localhost
fi
export TAG=${TAG:-$default_tag}
export PREFIX=${PREFIX:-$default_prefix}
export ENGINE=podman
shared_name=${KIKI_SHARED_CONTAINER:-kiki-shared-gateway}
shared_bind=${KIKI_SHARED_PORT:-19328}
shared_upstream=${KIKI_LLAMA_PORT:-19326}
shared_model=${KIKI_SHARED_MODEL:-Qwen3-8B}

fail(){ printf '%s\n' "$*" >&2; exit 1; }

usage(){
 cat <<'HELP'
Podman deployment (Linux amd64)
  deploy/podman.sh build                    Build all five images from source
  deploy/podman.sh shared-up                Gateway for an existing loopback llama.cpp
  deploy/podman.sh shared-status            Show the shared Gateway
  deploy/podman.sh shared-down              Stop/remove the shared Gateway; keep chat data
  deploy/podman.sh demo-init DIR MODEL.gguf  Create a private, managed CPU demo
  deploy/podman.sh demo-up DIR               Start or resume the managed demo
  deploy/podman.sh demo-status DIR           Show managed demo services
  deploy/podman.sh demo-down DIR             Stop managed services; keep data and tokens

Source builds use localhost by default. Release archives use ghcr.io/tangt64 and their bundled version.
Shared mode uses the Podman host's network. Set KIKI_LLAMA_PORT, KIKI_SHARED_PORT and KIKI_SHARED_MODEL as needed.
HELP
}

demo_compose(){
 local workspace=$1
 shift
 [[ -d $workspace ]] || fail "Demo not initialized: $workspace"
 (
  cd -- "$workspace"
  [[ -f compose.yaml && -f models/demo.gguf ]] || fail 'Run demo-init first'
  if command -v podman-compose >/dev/null; then podman-compose "$@"; else podman compose "$@"; fi
 )
}

case "${1:-help}" in
 help|-h|--help) usage; exit ;;
esac
command -v podman >/dev/null || fail 'Podman is required'
[[ $TAG =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]] || fail 'Invalid image tag'
[[ $PREFIX =~ ^[A-Za-z0-9][A-Za-z0-9.:_/-]*$ ]] || fail 'Invalid image prefix'
case "$1" in
 shared-*) [[ $shared_name =~ ^[A-Za-z0-9][A-Za-z0-9_.-]*$ ]] || fail 'Invalid container name' ;;
esac

case "$1" in
 build)
  [[ $# -eq 1 ]] || fail 'Usage: deploy/podman.sh build'
  [[ -f $root/go.mod ]] || fail 'Building images requires the source checkout. Use the published images from a release archive.'
  bash "$root/deploy/images.sh"
  bash "$root/deploy/build-cuda-agent.sh"
  for role in gateway coordinator agent agent-cuda demo; do
   podman image inspect "$PREFIX/kiki-$role:$TAG" --format '{{index .RepoTags 0}} {{.Id}}'
  done
  ;;
 shared-up)
  [[ $# -eq 1 ]] || fail 'Usage: deploy/podman.sh shared-up'
  for tool in curl openssl python3; do command -v "$tool" >/dev/null || fail "$tool is required"; done
  for port in "$shared_bind" "$shared_upstream"; do
   [[ $port =~ ^[1-9][0-9]{0,4}$ ]] && (( port <= 65535 )) || fail "Invalid port: $port"
  done
  [[ $shared_bind != "$shared_upstream" ]] || fail 'Gateway and llama.cpp must use different ports'
  [[ -n $shared_model ]] || fail 'Model name is empty'
  if podman container exists "$shared_name"; then fail "Container $shared_name already exists. Use shared-status or shared-down."; fi
  case "${KIKI_UPSTREAM_TOKEN:-}" in *$'\n'*|*$'\r'*) fail 'Invalid upstream token';; esac
  upstream="http://127.0.0.1:$shared_upstream"
  upstream_request(){
   if [[ -n ${KIKI_UPSTREAM_TOKEN:-} ]]; then
    printf 'Authorization: Bearer %s\n' "$KIKI_UPSTREAM_TOKEN" |
     curl --noproxy '*' -fsS --max-time 5 -H @- "$upstream/$1"
   else
    curl --noproxy '*' -fsS --max-time 5 "$upstream/$1"
   fi
  }
  upstream_request health | python3 -c 'import json,sys; sys.exit(json.load(sys.stdin).get("status")!="ok")' ||
   fail 'The existing llama.cpp must be ready on the Podman host loopback'
  upstream_request v1/models | python3 -c 'import json,sys; sys.exit(not any(m.get("id")==sys.argv[1] for m in json.load(sys.stdin).get("data",[])))' "$shared_model" ||
   fail "The existing server did not list $shared_model"
  KIKI_WORKER_TOKEN=$(openssl rand -hex 32)
  KIKI_API_TOKEN=$(openssl rand -hex 32)
  export KIKI_WORKER_TOKEN KIKI_API_TOKEN
  export KIKI_UPSTREAM_TOKEN=${KIKI_UPSTREAM_TOKEN:-}
  address="127.0.0.1:$shared_bind"
  podman run -d --pull=missing --name "$shared_name" --label io.kiki.mode=shared \
   --network=host --read-only --cap-drop=all --security-opt=no-new-privileges --no-healthcheck \
   -v "$shared_name-data:/data:U" \
   --env KIKI_WORKER_TOKEN --env KIKI_API_TOKEN --env KIKI_UPSTREAM_TOKEN \
   "$PREFIX/kiki-gateway:$TAG" -listen "$address" -local-ui -upstream "$upstream" -shared-model "$shared_model"
  for _ in {1..30}; do
   if printf 'Authorization: Bearer %s\n' "$KIKI_WORKER_TOKEN" |
       curl --noproxy '*' -fsS --max-time 2 -H @- \
       "http://$address/internal/ui/shared" 2>/dev/null |
       python3 -c 'import json,sys; sys.exit(not json.load(sys.stdin).get("ready"))' 2>/dev/null; then
    printf 'Gateway Web UI  http://%s/\n' "$address"
    exit
   fi
   sleep 1
  done
  fail "Gateway did not become ready. Inspect with podman logs $shared_name"
  ;;
 shared-status)
  podman ps -a --filter "name=^$shared_name$" --format 'table {{.Names}}\t{{.Status}}\t{{.Image}}'
  ;;
 shared-down)
  if podman container exists "$shared_name"; then
   [[ $(podman inspect --format '{{index .Config.Labels "io.kiki.mode"}}' "$shared_name") == shared ]] ||
    fail "Refusing to stop unmanaged container $shared_name"
   podman stop "$shared_name"
   podman rm "$shared_name"
  fi
  ;;
 demo-init)
  [[ $# -eq 3 && -s $3 ]] || fail 'Usage: deploy/podman.sh demo-init DIR /path/to/model.gguf'
  [[ $(head -c4 "$3") == GGUF ]] || fail 'Supply a GGUF file you can use'
  [[ ! -e $2 ]] || fail 'Choose a new private directory'
  mkdir -m 700 -- "$2"
  mkdir -m 755 -- "$2/models"
  cp -- "$root/deploy/compose.yaml" "$root/deploy/bootstrap.sh" "$2/"
  cp --reflink=auto -- "$3" "$2/models/demo.gguf"
  chmod 644 "$2/models/demo.gguf"
  printf 'PREFIX=%s\nTAG=%s\n' "$PREFIX" "$TAG" >"$2/images.env"
  printf 'Prepared %s. Start it with demo-up.\n' "$2"
  ;;
 demo-up|demo-status|demo-down)
  [[ $# -eq 2 && -f $2/images.env ]] || fail "Usage: deploy/podman.sh $1 DIR"
  # Read only the values written by demo-init; never source a user-owned file.
  IFS= read -r image_prefix < "$2/images.env"
  image_tag=$(sed -n '2p' "$2/images.env")
  export PREFIX=${image_prefix#PREFIX=}
  export TAG=${image_tag#TAG=}
  case "$1" in
   demo-up)
    if [[ ! -e $2/demo.env ]]; then (cd -- "$2" && bash bootstrap.sh && touch .initialized)
    elif [[ -f $2/.initialized ]]; then demo_compose "$2" up -d
    else fail 'The previous bootstrap stopped before completing. Inspect the workspace and its container logs.'
    fi
    ;;
   demo-status) demo_compose "$2" ps ;;
   demo-down) demo_compose "$2" down ;;
  esac
  ;;
 *) usage >&2; exit 2 ;;
esac
