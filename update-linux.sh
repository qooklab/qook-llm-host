#!/usr/bin/env bash
# Updates this folder from a downloaded bundle. Models, runtime and config are not
# touched. The bundle must match SHA256SUMS beside it; on failure the old files
# come back.
set -euo pipefail
# All of it is read before it runs, since this file is replaced too.
main() {
 local root zip name want got version f
 root=$(cd "$(dirname "$0")" && pwd)
 [[ $# == 1 && -f $1 ]] || { echo 'Usage: ./update-linux.sh bundle.zip'; exit 1; }
 zip=$(cd "$(dirname "$1")" && pwd)/$(basename "$1")
 name=$(basename "$zip")
 command -v unzip >/dev/null || { echo 'Install unzip first.'; exit 1; }
 if command -v pgrep >/dev/null && pgrep -x qook-llm-host >/dev/null; then echo 'Exit QOOK before updating.'; exit 1; fi
 want=$(awk -v n="$name" '$2==n{print $1; exit}' "$(dirname "$zip")/SHA256SUMS" 2>/dev/null || true)
 got=$(sha256sum "$zip" | cut -c1-64)
 [[ -n $want && $want == "$got" ]] || { echo "Hash mismatch or no SHA256SUMS: $name"; exit 1; }
 rm -rf "$root/.update"
 mkdir -p "$root/.update/new" "$root/.update/previous"
 unzip -q "$zip" -d "$root/.update/new"
 chmod +x "$root/.update/new/qook-llm-host"
 # The new program has to start before anything is replaced.
 version=$("$root/.update/new/qook-llm-host" --version) || { echo 'The new program does not run. Nothing was changed.'; exit 1; }
 local added=()
 for f in "$root/.update/new"/*; do
  if [[ -e $root/$(basename "$f") ]]; then cp -p "$root/$(basename "$f")" "$root/.update/previous/"; else added+=("$root/$(basename "$f")"); fi
 done
 if ! cp -p --remove-destination "$root/.update/new"/* "$root/"; then
  cp -p --remove-destination "$root/.update/previous"/* "$root/" || true
  for f in "${added[@]:-}"; do [[ -n $f ]] && rm -f "$f"; done
  echo 'Update failed, the previous files were put back.'; exit 1
 fi
 echo "Updated to $version. Previous files are in .update/previous"
}
main "$@"; exit
