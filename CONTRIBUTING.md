# Contributing

- Pure Go only: `CGO_ENABLED=0 go build ./...` and `bash scripts/check-cgo.sh`.
- `scripts/lint.sh` reports nothing. It runs golangci-lint, which checks gofmt too, for
  Linux, Windows and macOS. `scripts/race.sh` runs the race detector, and
  `scripts/nix-tests.sh` all tests next to Nix 2.24.9, with their coverage.
- A test of Nix's behaviour gets its expectation from Nix 2.24.9, through
  `internal/oracle` or a file that `scripts/update-goldens.sh` wrote. Do not type
  the expected value in.
- `testdata/parity/known-mismatches.txt` only shrinks, and the numbers in
  `scripts/coverage-floor.txt` only rise.
- A change that makes evaluation more than 10% slower says why. Measure it on an
  idle machine with `GOONIX_SPEED=1 go test ./ladder -run SystemSpeed -v`. It may never
  take more than 1.5 times Nix's time or memory.
- Run one part of the package comparison with
  `GOONIX_PACKAGES=1/60 go test ./ladder -run PackageDrvPaths -v`.
- `GOONIX_PARSE=all go test ./ladder -run ParsePrint` parses every file of nixpkgs
  with goonix and Nix, in about 8 minutes.
- `GOONIX_FUZZ_NIX=1 go test ./internal/parser -run FuzzParse` compares the parser with
  `nix-instantiate --parse`. Add `-fuzz FuzzParse` to try random programs.
- `ladder.TestNixLanguageSuite` runs Nix's own language tests. It downloads
  them. A few are in `testdata/lang`, under their own license. `testdata/parity/lang-exceptions.txt`
  lists the cases that differ, and only shrinks.
- To move to another Nix or nixpkgs, edit `internal/oracle/pins.go`,
  `internal/nixversion/version.go` and `.github/actions/nix/action.yml`, run
  `scripts/update-goldens.sh` with that Nix, and say so in the pull request.
