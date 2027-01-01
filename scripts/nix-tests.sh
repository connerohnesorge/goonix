#!/usr/bin/env bash
# Run every test next to Nix 2.24.9, as the ladder job does. It fails when a test
# fails or is skipped, or when a package's coverage is below its floor.
#
# usage: scripts/nix-tests.sh [log]
set -uo pipefail
cd "$(dirname "$0")/.."
log=${1:-$(mktemp)}
export CGO_ENABLED=0 GOONIX_REQUIRE_NIX_224=1
# One part of 200 of nixpkgs. The nightly run compares all of it.
export GOONIX_PACKAGES=${GOONIX_PACKAGES:-1/200}
go test -json -cover -count=1 -timeout 25m ./... > "$log"
status=$?
python3 scripts/check-tests.py "$log" || status=1
python3 scripts/check-coverage.py "$log" || status=1
exit $status
