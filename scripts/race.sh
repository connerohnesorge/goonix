#!/usr/bin/env bash
# Run the race detector on the commands, the parser, the store, the builder and the
# substituter, and on the evaluator with all expressions of internal/eval/testdata. It also
# checks the uses of unsafe. The detector needs cgo, and goonix does not. One package
# at a time, since the detector is slow and some tests of the builder have timeouts.
set -euo pipefail
cd "$(dirname "$0")/.."
export CGO_ENABLED=1
go test -race -short -p 1 -timeout 30m $(go list ./... | grep -E '/(cmd|parser|store|builder|substituter)(/|$)')
go test -race -short -timeout 30m -run '^(TestExpressionsMatchNix|TestSymbolsAreDeterministic|TestUpdateMatchesMaps)$' $(go list ./... | grep -E '/eval$')
