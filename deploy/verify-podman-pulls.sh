#!/usr/bin/env bash
# Verify that a signed release manifest can actually be pulled without credentials.
set -euo pipefail
umask 077
[[ $# -eq 2 ]] || { echo 'Usage: verify-podman-pulls.sh VERSION roles.txt' >&2; exit 2; }
version=$1
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+-beta\.[0-9]+$ ]]
declare -A tags digests
while read -r role tag ref extra; do
 case "$role" in gateway|coordinator|agent|agent-cuda|demo) ;; *) echo "Unexpected role: $role" >&2; exit 2 ;; esac
 [[ ! -v "tags[$role]" && -z $extra ]]
 repo="ghcr.io/tangt64/kiki-$role"
 expected="$repo:$version"
 if [[ $role == agent-cuda && $tag == "ghcr.io/tangt64/kiki-agent:$version-cuda" ]]; then
  repo=ghcr.io/tangt64/kiki-agent
  expected="$repo:$version-cuda"
 fi
 [[ $tag == "$expected" && $ref == "$repo"@sha256:* && ${ref##*@} =~ ^sha256:[0-9a-f]{64}$ ]]
 tags[$role]=$tag
 digests[$role]=$ref
done < "$2"
[[ ${#tags[@]} -eq 5 ]]
auth_dir=$(mktemp -d)
trap 'rm -f -- "$auth_dir/auth.json"; rmdir -- "$auth_dir"' EXIT
printf '{"auths":{}}\n' >"$auth_dir/auth.json"
export DOCKER_CONFIG=$auth_dir
for role in gateway coordinator agent agent-cuda demo; do
 tag=${tags[$role]}
 ref=${digests[$role]}
 podman pull --authfile "$auth_dir/auth.json" --platform linux/amd64 "$tag"
 inspection=$(podman image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$tag")
 if ! grep -Fxq -- "$ref" <<<"$inspection"; then
  printf 'Pulled image digest does not match verified release evidence for %s\n' "$tag" >&2
  exit 1
 fi
 printf '%s\t%s\t%s\n' "$role" "$tag" "$ref"
done
