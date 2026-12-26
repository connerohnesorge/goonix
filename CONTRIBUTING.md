# Contributing

- Pure Go only: `CGO_ENABLED=0 go build ./...` and `bash scripts/check-cgo.sh`.
- `golangci-lint run ./...` (v2.14.0) reports nothing. It checks gofmt too.
- A test of Nix's behaviour gets its expectation from Nix 2.24.9, through
  `internal/oracle` or a file that `scripts/update-goldens.sh` wrote. Do not type
  the expected value in.
- `testdata/parity/known-mismatches.txt` only shrinks, and the numbers in
  `scripts/coverage-floor.txt` only rise.
- A change that makes evaluation more than 10% slower says why. Measure it on an
  idle machine with `GOONIX_SPEED=1 go test ./ladder -run SystemSpeed -v`.
- Run one part of the package comparison with
  `GOONIX_PACKAGES=1/60 go test ./ladder -run PackageDrvPaths -v`.
- `GOONIX_PARSE=all go test ./ladder -run ParsePrint` parses every file of nixpkgs
  with goonix and Nix, in about 8 minutes.
- `GOONIX_FUZZ_NIX=1 go test ./parser -run FuzzParse` compares the parser with
  `nix-instantiate --parse`. Add `-fuzz FuzzParse` to try random programs.
- `ladder.TestNixLanguageSuite` runs Nix's own language tests. It downloads
  them. A few are in `testdata/lang`, under their own license. `testdata/parity/lang-exceptions.txt`
  lists the cases that differ, and only shrinks.
- To move to another Nix or nixpkgs, edit `internal/oracle/pins.go`,
  `internal/nixversion/version.go` and the workflows, run
  `scripts/update-goldens.sh` with that Nix, and say so in the pull request.
