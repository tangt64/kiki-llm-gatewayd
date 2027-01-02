#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
engine=${ENGINE:-podman}
format=()
if [[ ${engine##*/} == podman ]]; then format=(--format=docker); fi
ctx=$(mktemp -d)
trap 'rm -rf "$ctx"' EXIT
archive=${RUNTIME_ARCHIVE:-$ctx/runtime.tar.gz}
if [[ ! -f "$archive" ]]; then
 curl -fsSL --retry 3 https://github.com/ggml-org/llama.cpp/releases/download/b9400/llama-b9400-bin-ubuntu-x64.tar.gz -o "$archive"
fi
echo "48a6e10175d3152ee76dc8c7a9c591a72700addc8b833c118621227909541a89  $archive" | sha256sum -c -
mkdir "$ctx/runtime"
tar xzf "$archive" --strip-components=1 -C "$ctx/runtime"
cp LICENSE THIRD_PARTY_NOTICES.md "$ctx/"
license=$(bash deploy/go-license.sh)
cp "$license" "$ctx/LICENSE-Go.txt"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$ctx/" ./cmd/kiki-{gatewayd,coordinator,agent,worker,demo}
for component in gateway coordinator agent demo; do
 extra=()
 if [[ "$component" == agent && -n ${CUDA_RUNTIME_DIR:-} ]]; then
   test -x "$CUDA_RUNTIME_DIR/llama-server"
   test -x "$CUDA_RUNTIME_DIR/rpc-server"
   mv "$ctx/runtime" "$ctx/cpu-runtime"
   cp -a "$CUDA_RUNTIME_DIR" "$ctx/runtime"
   extra=(--build-arg "AGENT_BASE=${CUDA_BASE:?provide a compatible CUDA runtime image}")
 fi
 "$engine" build "${format[@]}" "${extra[@]}" --platform linux/amd64 -t "${PREFIX:-localhost}/kiki-$component:${TAG:-v0.20.0-beta.9}" -f "deploy/Containerfile.$component" "$ctx"
done
