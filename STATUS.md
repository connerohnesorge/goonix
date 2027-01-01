# Status

goonix is checked against **Nix 2.24.9** and nixpkgs
**`50ab793786d9de88ee30ec4e4c24fb4236fc2674`** (nixos-24.11). Expected results
come from running Nix, or from files that `scripts/update-goldens.sh` wrote with
Nix, and not from hand-written values.

## What 1.0 means

1. Every x86_64-linux derivation that Nix evaluates in the pinned nixpkgs, in
   the top level and the Python, Perl, Haskell and Node sets, has the same
   `.drv` path.
2. Nix's own language tests pass, apart from a short written list of exceptions.
3. 50 packages built from source, and stdenv from the bootstrap seeds, match the
   output hashes of a Nix build.
4. `goonix eval` prints what `nix-instantiate --eval` prints, `--json` included.
5. The native Windows build of `hello` (`pkgs/windows`) keeps matching its published hash.
6. Evaluating a NixOS system takes at most 1.5 times Nix's time and memory.
7. Every acceptance box in issues #2 to #14 is ticked with a test, or struck out
   with a reason. [docs/acceptance.md](docs/acceptance.md) lists the tests. GitHub
   runs all of them, on each pull request or each night.

Out of scope: a daemon, remote builders, content-addressed derivations, builds
on macOS, and newer versions of Nix or nixpkgs. The options that `goonix build` lacks
are known gaps, listed below. Only the `goonix` command is stable. Its Go packages are
in `internal/`, so other programs cannot import them.

## Where it stands

| Area | State | Evidence |
|------|-------|----------|
| Parsing | All 36,860 files of nixpkgs parse as with `nix-instantiate --parse`. Each pull request compares every 25th, and the nightly run all | `ladder.TestParsePrintMatchesNix` |
| Language | All of Nix's 204 language tests pass. About 6,500 expressions, which call every built-in function, give the same value as Nix or the same error | `ladder.TestNixLanguageSuite`, `eval.TestExpressionsMatchNix`, `eval.TestEveryBuiltinIsCompared` |
| nixpkgs' tests of `lib` | All pass, among them 265 of the module system | `ladder.TestNixpkgsLibTests` |
| `.drv` paths | No known differences: `testdata/parity/known-mismatches.txt` is empty. Compared are the top level and the sets in it, the systems of `nixos/release.nix`, and a sample with nixpkgs in the store | `ladder.TestPackageDrvPathsMatchNix`, nightly |
| Refused packages | goonix refuses the packages that Nix refuses. Unfree, broken, insecure and unsupported ones match once allowed | `ladder.TestPackageDrvPathsMatchNix`, `ladder.TestRefusedPackagesFailLikeNix` |
| Speed and memory | A NixOS system takes about as long as with Nix, and 1.2 times its memory (5.1 s and 990 MiB; Nix 5.0 s and 840 MiB). The drvPaths of `firefox`, `libreoffice`, `gimp` and `vlc` take 1.0 to 1.2 times Nix's time and 0.8 times its memory. goonix uses 1.4 times as much processor time as time on the clock, because Go collects garbage on other cores | `ladder.TestSystemSpeed` for the system. The time is checked each night, on a machine that does nothing else |
| `.drv` files | The closures of `hello`, `stdenv`, `bash` and `coreutils` match byte for byte | `ladder.TestInstantiateClosureMatchesGolden` |
| Builds | `runCommand`, `which`, `tree`, `zlib`, `hello`, `lua` and `jq` match Nix in output hash and references | `ladder.TestBuildOutputsMatchNix` |
| Printing | `goonix eval`, plain and with `--strict`, `--json`, `--xml` and `--raw`, matches Nix in output and exit code on about 200 expressions and command lines | `cmd/goonix.TestEval*MatchesNix` |
| Search path | `-I`, `NIX_PATH`, `nix-path` in `nix.conf`, channels, tarballs and `flake:` references resolve as in Nix | `cmd/goonix.TestNixPathMatchesNix`, `TestDefaultSearchPathMatchesNix` |
| Commands | `goonix instantiate` finds the packages of sets and lists as `nix-instantiate` does, and `goonix build` those of `nix-build`, with its exit codes. `derivation-show` prints what `nix derivation show` prints | `cmd/goonix.TestInstantiateMatchesNix`, `TestBuildCommandMatchesNix`, `TestDerivationShowMatchesNix` |
| Builds from source | 65 packages of the pinned nixpkgs, and all 135 derivations from the bootstrap seeds to `stdenv`, have the hash, size and references that Nix's builds have in cache.nixos.org | `builder.TestFiftyPackagesMatchNix`, `TestStdenvFromSeedsMatchesNix`, nightly |
| Build order | On random graphs builds run in Nix's order, and of several failures the same one is reported | `builder.TestBuildOrderMatchesNix`, `TestFirstFailureMatchesNix` |
| Sandbox | A builder that writes down its process, environment and files sees the same in goonix as in Nix | `builder.TestSandboxLooksLikeNix` |
| Output checks | Allowed and disallowed references, circles, fixed hashes, reference graphs, platforms and features give the same output, or the same error and exit status, as Nix | `builder.TestOutputChecksMatchNix` |
| Windows | The `hello` in `pkgs/windows`, which comes from NovaNix, builds natively and matches NovaNix's hash | `scripts/windows-e2e.sh`, CI job `windows` |
| Store, garbage collection | Reference closure from direct, indirect and profile roots | `internal/store/local`, `cmd/goonix` |
| Store paths | 171 texts, sources, derivations and `<nix/fetchurl.nix>` calls give Nix's path or its error | `eval.TestSourcePathsMatchNix` |
| Binary cache | Closures from cache.nixos.org, and from caches that Nix writes in five compression formats, give the store that Nix gets | `substituter.TestSubstituteHelloMatchesNix`, `TestSubstituteFromNixCache` |
| Fetchers | `fetchGit`, `fetchMercurial`, `fetchTarball`, `fetchurl` and the git, hg, path, tarball and file types of `fetchTree` give Nix's attributes, paths and errors in 260 cases, over local repositories and a local server | `eval.TestFetchGitMatchesNix`, `TestFetchMercurialMatchesNix`, `TestFetchURLMatchesNix`, `TestGetFlakeMatchesNix` |

## Known gaps

- Language: the attributes that `fromTOML` gives have another age than in Nix,
  which can show in which of two errors comes first. The texts of `fromTOML`
  errors differ, and it accepts `[b]` after `[[b.c]]`, as TOML does and Nix does not.
  When two parts of a set, as in `a = { … }; a = { … };`, have several names in common,
  the error can be about another one of them.
- `builtins.break x 1` evaluates `x` first. Nix says that it cannot call a thunk.
- `builtins.path` with `recursive = false` works for an empty file. Nix fails with
  "bad optional access".
- Only `goonix build` builds during evaluation. For the other commands, reading a
  file of a derivation that is not built yet is an error.
- The commands have few of Nix's options. There is no `--option`, `--dry-run`,
  `--keep-going`, `-j` or `--show-trace`, for example. `goonix build` prints
  `out=/nix/store/...`, and makes no `result` link.
- There is no setting that turns the sandbox off, apart from
  `--allow-relocated-store`, which is for tests: it builds without a sandbox where
  the system does not allow one. A derivation with `__noChroot`
  is an error.
- Native Windows builds ignore `exportReferencesGraph` outside of structured
  attributes.
- When a download or build has the wrong hash, Nix keeps the output under the path
  that fits its real hash. goonix deletes it.
- Builders run as the user who runs goonix. Nix has build users when root runs
  it. goonix makes the kernel's settings in `/proc` read-only instead, and then a
  builder cannot make a sandbox of its own.
- A cache has to sign every path. Nix takes a content-addressed path without a
  signature.
- Git fetches run `git`, and Mercurial fetches run `hg`. The options of the
  experimental feature `verified-fetches` are refused. goonix fetches a branch
  each time. Nix does so only once an hour.
- goonix unpacks tar archives compressed with gzip, bzip2, xz and zstd, and zip
  archives. Nix also knows rarer formats, such as lzip. Nix 2.24.9 loses files
  from archives in which the files of a directory are not next to each other;
  goonix keeps them, so such an archive has another hash. An xz file with the
  x86 filter, and a download that the server compressed with brotli, are errors.
- There is no pure evaluation and no `restrict-eval`.
- `goonix eval`, `instantiate` and `build` have `<nix/fetchurl.nix>`, but not
  `<nix/derivation-internal.nix>`.
- `getFlake` gives a flake no inputs but `self`, and does not read `flake.lock`.
  It does not refuse unknown attributes in `flake.nix`.
- `goonix eval` does not write to the store without `--read-write-mode`. What it fetches stays in goonix's
  cache, under `trees`, and nothing removes it from there.
- goonix does not read the configuration of a Mercurial repository that it
  fetches (`.hg/hgrc`), since that can name programs to run. Nix reads it.
- A `text` hash other than SHA-256 is an error. Nix 2.24.9 aborts there.

## How it is checked

Every pull request is checked with these:

| Job | Checks |
|-----|--------|
| `lint` | gofmt and golangci-lint, for Linux, Windows and macOS |
| `test` | Build, short tests and `go vet` on Linux and macOS, and no cgo |
| `race` | The race detector on store, builder, substituter, commands and parser, and on the evaluator with every expression of `internal/eval/testdata` |
| `windows` | The native `hello` build, and store, builder and substituter tests |
| `ladder` | All tests, next to Nix 2.24.9. A test that skips fails the job. No package's coverage may fall below `scripts/coverage-floor.txt`. Each run compares another 200th of nixpkgs |
| `nix-2-35` | A few comparisons with Nix 2.35.1. May fail |

And each night with these:

| Job | Checks |
|-----|--------|
| `packages` | Every package's `.drv` path, apart from the package sets for other platforms, the Python versions that nixpkgs does not recurse into, and the NixOS tests |
| `builds`, `stdenv` | The 65 packages, and `stdenv` from the bootstrap seeds, built from source |
| `speed` | A NixOS system in at most 1.5 times Nix's time and memory |
| `parse` | Every file of nixpkgs |
| `fuzz` | The parser, the `.drv` reader and the archive reader, for ten minutes each |

`scripts/lint.sh`, `scripts/race.sh` and `scripts/nix-tests.sh` run the same checks by hand.
