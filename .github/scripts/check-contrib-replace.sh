#!/usr/bin/env bash
# Fails if a contrib module's go.mod replaces a dependency with a local directory.
#
# Usage: check-contrib-replace.sh
#
# Consumers ignore `replace` directives in their dependencies, so a contrib module released with
# one would require a core version that may not exist. Contrib modules on the v8 branch use a local
# replace until a v8 core version is published; it must be gone before they reach main.
#
# Kept compatible with bash 3.2 so it can also be run on macOS.
set -euo pipefail

status=0
while IFS= read -r mod; do
  # Assigned separately so a go or jq failure stops the script instead of looking like "no replaces".
  json=$(go mod edit -json "$mod")
  found=$(jq --raw-output '.Replace // [] | .[] | select(.New.Version == null) | "\(.Old.Path) => \(.New.Path)"' <<< "$json")
  if [ -n "$found" ]; then
    echo "error: $mod has a local replace: $found" >&2
    status=1
  fi
done < <(find contrib -name go.mod | sort)

if [ "$status" -ne 0 ]; then
  echo "Require a published version instead, then remove the replace directive." >&2
fi
exit "$status"
