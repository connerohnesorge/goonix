#!/usr/bin/env bash
set -euo pipefail
# goonix needs no package with cgo files. Only with CGO_ENABLED=1 does go list name
# them. The standard library has some, with pure Go versions of them.
export CGO_ENABLED=1
pkgs=$(go list -deps -f '{{if and .CgoFiles (not .Standard)}}{{.ImportPath}}{{end}}' ./...)
if [[ -n "$pkgs" ]]; then
  echo "CGO packages found (forbidden):" >&2
  echo "$pkgs" >&2
  exit 1
fi
echo "OK: no CGO packages in module graph"
