#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mode=${1:-cpu}
case "$mode" in
 cpu) base=ghcr.io/ggml-org/llama.cpp@sha256:d7ad82cd1f1be807ae88e35739457819cdaa67da90d60ac37b3cf548c632d86c ;;
 cuda|wsl) base=ghcr.io/ggml-org/llama.cpp@sha256:2cd6c37d55d7276e52bac450519d26490d0b074020cc1b9c56c4079bf292981a ;;
 *) exit 2 ;;
esac
ctx=${KIKI_CONTEXT:-bin/beta/context}
if [[ -z ${KIKI_CONTEXT:-} ]]; then
 mkdir -p "$ctx"
 GOOS=linux CGO_ENABLED=0 go build -o "$ctx/" ./cmd/kiki-worker ./cmd/kiki-agent
fi
cp LICENSE THIRD_PARTY_NOTICES.md "$ctx/"
license=$(bash deploy/go-license.sh)
cp "$license" "$ctx/LICENSE-Go.txt"
base=${KIKI_BASE:-$base}
podman build --pull=missing --build-arg BASE="$base" -t "localhost/kiki-agent:0.20.0-beta.2-$mode" -f deploy/Containerfile "$ctx"
podman image inspect "$base" --format '{{.Id}}'
