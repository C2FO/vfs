#!/usr/bin/env bash
set -euo pipefail

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
validator="$script_dir/validate-release-version.sh"

assert_success() {
  if ! "$validator" "$1" "$2" >/dev/null 2>&1; then
    echo "expected success for branch=$1 version=$2" >&2
    exit 1
  fi
}

assert_failure() {
  if "$validator" "$1" "$2" >/dev/null 2>&1; then
    echo "expected failure for branch=$1 version=$2" >&2
    exit 1
  fi
}

assert_success main ""
assert_success v6 ""
assert_success v8 v8.0.0-rc.1
assert_success v8 v8.0.0-beta
assert_failure v8 v8.0.0
assert_failure v8 v8.1.0

echo "release version guard tests passed"
