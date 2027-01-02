#!/usr/bin/env bash
# Print the Go distribution license, including split-package Linux layouts.
set -euo pipefail
if [[ -n ${GO_LICENSE:-} ]]; then
 [[ -r $GO_LICENSE ]] || { echo 'GO_LICENSE is not readable' >&2; exit 1; }
 printf '%s\n' "$GO_LICENSE"
 exit
fi
for candidate in "$(go env GOROOT)/LICENSE" /usr/share/licenses/golang{,-src,-bin}/LICENSE /usr/share/doc/golang/LICENSE; do
 if [[ -r $candidate ]]; then
  printf '%s\n' "$candidate"
  exit
 fi
done
echo 'Go license not found; set GO_LICENSE to the Go distribution LICENSE file' >&2
exit 1
