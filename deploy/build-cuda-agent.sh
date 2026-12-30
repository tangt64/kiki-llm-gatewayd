#!/usr/bin/env bash
# This build has no dependency on a llama.cpp checkout, image or archive.
set -euo pipefail
cd "$(dirname "$0")/.."
test "$(uname -sm)" = "Linux x86_64"
ctx=$(mktemp -d)
trap 'rm -rf "$ctx"' EXIT
cp LICENSE THIRD_PARTY_NOTICES.md "$ctx/"
license=${GO_LICENSE:-$(go env GOROOT)/LICENSE}
if [[ ! -f "$license" && -z ${GO_LICENSE:-} ]]; then
 for candidate in /usr/share/licenses/golang{,-src,-bin}/LICENSE; do
  if [[ -f "$candidate" ]]; then license=$candidate; break; fi
 done
fi
cp "$license" "$ctx/LICENSE-Go.txt"
cc -Wall -Wextra -Werror -O2 -o "$ctx/cuda-probe" deploy/cuda-probe.c -ldl
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$ctx/kiki-agent" ./cmd/kiki-agent
"${ENGINE:-podman}" build --platform linux/amd64 -t "${PREFIX:-localhost}/kiki-agent-cuda:${TAG:-v0.20.0-beta.8}" -f deploy/Containerfile.agent-cuda "$ctx"
