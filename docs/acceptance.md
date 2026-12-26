# Acceptance boxes and their tests

Every acceptance box of issues #2 to #14 has the tests that show it, or the reason why it does not apply.
`TestAcceptanceTestsExist` checks that these tests are still there.

## [#2](https://github.com/connerohnesorge/goonix/issues/2) Scaffolding

| Box | Tests |
|-----|-------|
| Builds and tests without cgo on Linux and macOS | CI job `test` |
| No package with cgo files | `scripts/check-cgo.sh`, in CI |
| Lint | `golangci-lint run ./...` reports nothing, for Linux, Windows and macOS. It is run by hand until CI has the job for it |
| A script regenerates the expected files, and the versions are in one place | `scripts/update-goldens.sh`, `internal/oracle/pins.go` |
| Nix's language tests are kept here | Struck out: they are LGPL. `testdata/lang` has 28 of the files, with their license (LGPL). `ladder.TestNixLanguageSuite` runs all of them, and downloads them pinned by hash |
| A test with an expected file runs without Nix | `ladder.TestInstantiateClosureMatchesGolden`, `ladder.TestParityCasesMatchGolden` |
| License | `LICENSE` |

## [#3](https://github.com/connerohnesorge/goonix/issues/3) Parser

| Box | Tests |
|-----|-------|
| Nix's parse-okay and parse-fail tests | `ladder.TestNixLanguageSuite` |
| Every file of nixpkgs gives the same verdict and the same text | `ladder.TestParsePrintMatchesNix`. All 36,860 match with `GOONIX_PARSE=all`; CI compares every 25th |
| Line and column of syntax errors | `parser.TestErrorPositionsMatchNix`, `ladder.TestNixLanguageSuite` |
| Fuzzing for 10 minutes without a panic | `FuzzParse` in `parser`: 3.6 million programs in 10 minutes on 2 cores |
| Speed is measured | All 36,860 files, 99 MB, in 2.8 s on 4 cores: 36 MB/s |

## [#4](https://github.com/connerohnesorge/goonix/issues/4) Evaluator

| Box | Tests |
|-----|-------|
| Nix's language tests | `ladder.TestNixLanguageSuite`. All 204 pass, and `testdata/parity/lang-exceptions.txt` is empty |
| 300 expressions, and nixpkgs' tests of `lib` | `eval.TestExpressionsMatchNix` (about 6,500), `ladder.TestNixpkgsLibTests` |
| Infinite recursion | `eval.TestInfiniteRecursionBlackhole`, `eval.TestEndlessRecursionMatchesNix` |
| `derivationStrict` with the required attributes | `eval.TestExpressionsMatchNix`, in `derivations.nix` |
| Pure mode | Struck out, since it was not built: goonix has no `--pure-eval`. `nix-instantiate`, which it is compared with, is not pure either unless asked |
| No Go pointers with handles | Struck out: the evaluator uses pointers, see [values.md](decisions/values.md) |

## [#5](https://github.com/connerohnesorge/goonix/issues/5) Representation of values

| Box | Tests |
|-----|-------|
| Two prototypes and a small benchmark | Struck out, since only a part was done: `data/bench_test.go` builds and reads small sets in both. There is no run with 10 million entries and none like an evaluation. Instead, the evaluator itself was rewritten and measured on a NixOS system. See [values.md](decisions/values.md) and `ladder.TestSystemSpeed` |
| Decision written down | [values.md](decisions/values.md) |
| Symbols are the same in each run, and no data races | `data.TestInternerIsDeterministic`, and `go test -race`, by hand until CI has the job for it |

## [#6](https://github.com/connerohnesorge/goonix/issues/6) Store computation

| Box | Tests |
|-----|-------|
| No database, no writes to the file system | `store.TestStoreIsPure` |
| 100 store and output paths as Nix computes them | `eval.TestSourcePathsMatchNix` (171 cases, 133 of them with a value) |
| `.drv` files read and written again without a change | `ladder.TestInstantiateClosureMatchesGolden`, for the closures of `hello`, `stdenv`, `bash` and `coreutils` |
| 50 archives equal to `nix-store --dump` | `store.TestNARMatchesNixDump` |
| Hashes of derivations with fixed-output and multi-output inputs | `eval.TestSourcePathsMatchNix`, `store.TestHashModuloOracleThreeLevelWithFOD` |

## [#7](https://github.com/connerohnesorge/goonix/issues/7) Builder

| Box | Tests |
|-----|-------|
| A simple derivation builds as in Nix | `builder.TestBuildEchoHiMatchesNixBuild`, `builder.TestOutputChecksMatchNix` |
| Dependencies first, and no cycles | `builder.TestBuildOrderMatchesNix`, `builder.TestTopoSortRefusesCycle`. Outputs that refer to each other in a circle are in `builder.TestOutputChecksMatchNix` |
| Valid outputs are kept, and others are downloaded if possible | `cmd/goonix.TestBuildPrefersValidThenCached`, `cmd/goonix.TestBuildKeepsValidOutputs`, `builder.TestRealiseSubstitutableRootSkipsInputs` |
| A wrong hash | `builder.TestBuildHashMismatchMatchesNix` |
| The environment of a builder | `builder.TestSandboxLooksLikeNix` |

## [#8](https://github.com/connerohnesorge/goonix/issues/8) Substituter

| Box | Tests |
|-----|-------|
| 50 real narinfo files, printed as they were | `substituter.TestRealNarInfoRoundTrip` (64 files) |
| Signatures, and a changed byte in each signed field | `substituter.TestRealNarInfoSignatures` |
| A real path has the right hash and the store entry of Nix | `substituter.TestSubstituteHelloMatchesNix` |
| No path without a trusted signature | `substituter.TestSubstituteRefusals` |
| None, zstd, xz and bzip2, without cgo (gzip too) | `substituter.TestDecompressReader`, `substituter.TestSubstituteFromNixCache`, `scripts/check-cgo.sh` |

## [#9](https://github.com/connerohnesorge/goonix/issues/9) nixpkgs

| Box | Tests |
|-----|-------|
| `hello` and its closure, byte for byte | `ladder.TestInstantiateClosureMatchesGolden` |
| The other attributes | `ladder.TestPackageDrvPathsMatchNix`, for all of nixpkgs |
| In CI without cgo and without Nix | `ladder.TestInstantiateClosureMatchesGolden`, `ladder.TestParityCasesMatchGolden`. CI downloads nixpkgs each time until `ci.yml` has the cache for it |
| Time and memory | `ladder.TestSystemSpeed`, and [STATUS.md](../STATUS.md) |
| Every builtin has tests | `eval.TestEveryBuiltinIsCompared` |

## [#10](https://github.com/connerohnesorge/goonix/issues/10) On-disk store

| Box | Tests |
|-----|-------|
| The database works without cgo | `store/local.TestOpenStoreAddsMissingColumns`, `scripts/check-cgo.sh`. CI builds with `CGO_ENABLED=0` |
| Schema decided and tested | [store-database.md](decisions/store-database.md), `store/local.TestAddToStoreMatchesNix` |
| 20 trees added with Nix's path, hash, permissions and time | `store/local.TestAddToStoreMatchesNix` |
| The references that Nix finds | `store/local.TestScanReferencesMatchesNix` |
| An interrupted write leaves no valid part | `store/local.TestKilledWriterLeavesNoPartialPath` |

## [#11](https://github.com/connerohnesorge/goonix/issues/11) Use of go-nix

| Box | Tests |
|-----|-------|
| Comparison of each package | [go-nix.md](decisions/go-nix.md), `ladder.TestGoNixAgainstGoldens`, `eval.TestSourcePathsMatchNix` |
| No cgo in the packages that are used | `ladder.TestGoNixPackages` |
| Decision written down | [go-nix.md](decisions/go-nix.md) |

## [#12](https://github.com/connerohnesorge/goonix/issues/12) Builtins

| Box | Tests |
|-----|-------|
| `<nix/fetchurl.nix>`, also with `executable` | `eval.TestSourcePathsMatchNix` |
| `derivation` with only the required attributes | `eval.TestSourcePathsMatchNix` |
| Copied paths, `builtins.path`, `filterSource` and `toFile` | `eval.TestSourcePathsMatchNix`, `eval.TestSourceInsideTheStore` |
| `<nixpkgs>` and `<nix/fetchurl.nix>` with `-I` and `NIX_PATH` | `cmd/goonix.TestNixPathMatchesNix`, `cmd/goonix.TestDefaultSearchPathMatchesNix` |
| A list of the builtins that packages use | Struck out: goonix has every builtin of Nix. `eval.TestBuiltinNamesMatchNix224` compares the names, and `eval.TestEveryBuiltinIsCompared` checks that a test calls each of them |

## [#13](https://github.com/connerohnesorge/goonix/issues/13) Test ladder

| Box | Tests |
|-----|-------|
| Expected results of the five steps | `ladder.TestHelloDrvPathMatchesGolden`, `ladder.TestInputDrvLadderMatchesGolden`, `ladder.TestToFileLadderMatchesGolden`, `ladder.TestStdenvNoCCLadderMatchesGolden`, `ladder.TestCurlLadderMatchesGolden` |
| In CI without cgo | CI jobs `test` and `ladder` |
| The state of each step, and the first `.drv` that differs | One test for each step, which shows that `.drv` when it fails. `goonix drv-diff` does the same: `cmd/goonix.TestDrvDiffFindsTheDifference` |
| Compared with NovaNix's list | `ladder.TestParityCasesMatchGolden` has NovaNix's list, `testdata/parity/cases.txt`, with results from Nix. Its cases `dependent` and `tofile` are the steps `input_drv` and `tofile` |

## [#14](https://github.com/connerohnesorge/goonix/issues/14) `__structuredAttrs`

| Box | Tests |
|-----|-------|
| 20 derivations | `eval.TestExpressionsMatchNix` (more than 20 in `derivations.nix`), `eval.TestStructuredAttrsStrictATermMatchesNix` |
| A package of nixpkgs | `ladder.TestParityCasesMatchGolden` has `neovim` |
| `.attrs.json` and `.attrs.sh` | `builder.TestStructuredAttrsBuildMatchesNix` |
