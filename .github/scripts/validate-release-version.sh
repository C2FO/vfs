#!/usr/bin/env bash
# Enforce the prerelease-only policy for releases made from the v8 branch.
#
# Usage: validate-release-version.sh <branch> <version>
# Releases from other branches are left to ReleaseGen's normal validation.
set -euo pipefail

if [ "$#" -ne 2 ]; then
  echo "usage: $0 <branch> <version>" >&2
  exit 2
fi

branch=$1
version=$2

if [ "$branch" = "v8" ] && [[ "$version" != *-* ]]; then
  echo "error: releases from v8 must use a prerelease version (for example, v8.0.0-rc.1)" >&2
  exit 1
fi
