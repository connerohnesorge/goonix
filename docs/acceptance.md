# Acceptance boxes and their tests

Every acceptance box of an issue that is listed here has the tests that show it. `TestAcceptanceTestsExist` checks
that these tests are still there. The issues that are not listed are not done yet.

## [#6](https://github.com/connerohnesorge/goonix/issues/6) Store computation

| Box | Tests |
|-----|-------|
| No database, no writes to the file system | `store.TestStoreIsPure` |
| 100 store and output paths as Nix computes them | `eval.TestSourcePathsMatchNix` (171 cases, 133 of them with a value) |
| `.drv` files read and written again without a change | `ladder.TestInstantiateClosureMatchesGolden`, for the closures of `hello`, `stdenv`, `bash` and `coreutils` |
| 50 archives equal to `nix-store --dump` | `store.TestNARMatchesNixDump` |
| Hashes of derivations with fixed-output and multi-output inputs | `eval.TestSourcePathsMatchNix`, `store.TestHashModuloOracleThreeLevelWithFOD` |

## [#8](https://github.com/connerohnesorge/goonix/issues/8) Substituter

| Box | Tests |
|-----|-------|
| 50 real narinfo files, printed as they were | `substituter.TestRealNarInfoRoundTrip` (64 files) |
| Signatures, and a changed byte in each signed field | `substituter.TestRealNarInfoSignatures` |
| A real path has the right hash and the store entry of Nix | `substituter.TestSubstituteHelloMatchesNix` |
| No path without a trusted signature | `substituter.TestSubstituteRefusals` |
| None, zstd, xz and bzip2, without cgo (gzip too) | `substituter.TestDecompressReader`, `substituter.TestSubstituteFromNixCache`, `scripts/check-cgo.sh` |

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

## [#12](https://github.com/connerohnesorge/goonix/issues/12) Builtins, the boxes about store paths

| Box | Tests |
|-----|-------|
| `<nix/fetchurl.nix>`, also with `executable` | `eval.TestSourcePathsMatchNix` |
| `derivation` with only the required attributes | `eval.TestSourcePathsMatchNix` |
| Copied paths, `builtins.path`, `filterSource` and `toFile` | `eval.TestSourcePathsMatchNix`, `eval.TestSourceInsideTheStore` |
