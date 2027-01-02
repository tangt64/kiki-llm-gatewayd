#!/usr/bin/env bash
# This build has no dependency on a llama.cpp checkout, image or archive.
set -euo pipefail
cd "$(dirname "$0")/.."
test "$(uname -sm)" = "Linux x86_64"
ctx=$(mktemp -d)
trap 'rm -rf "$ctx"' EXIT
cp LICENSE THIRD_PARTY_NOTICES.md "$ctx/"
license=$(bash deploy/go-license.sh)
cp "$license" "$ctx/LICENSE-Go.txt"
cc -Wall -Wextra -Werror -O2 -o "$ctx/cuda-probe" deploy/cuda-probe.c -ldl
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$ctx/kiki-agent" ./cmd/kiki-agent
engine=${ENGINE:-podman}
format=()
if [[ ${engine##*/} == podman ]]; then format=(--format=docker); fi
"$engine" build "${format[@]}" --platform linux/amd64 -t "${PREFIX:-localhost}/kiki-agent-cuda:${TAG:-v0.20.0-beta.9}" -f deploy/Containerfile.agent-cuda "$ctx"
