#!/usr/bin/env bash
# Run golangci-lint, which checks gofmt too, for each system that goonix has code for.
set -euo pipefail
cd "$(dirname "$0")/.."
export CGO_ENABLED=0
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
GOBIN=$bin go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0
for system in linux windows darwin; do
  echo "$system:"
  GOOS=$system "$bin/golangci-lint" run ./...
done
