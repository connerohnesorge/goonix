#!/usr/bin/env bash
# Run one test of a package, and fail also when it was skipped or is not there.
#
# usage: scripts/one-test.sh PACKAGE TEST [go test flag]...
set -euo pipefail
cd "$(dirname "$0")/.."
package=$(go list ./... | grep -E "/$1\$")
test=$2
shift 2
log=$(mktemp)
go test "$@" "$package" -run "^$test\$" -count=1 -v -timeout 0 | tee "$log"
grep -q -- "^--- PASS: $test " "$log" || { echo "$test did not run" >&2; exit 1; }
