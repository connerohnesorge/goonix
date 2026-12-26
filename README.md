# goonix

Nix in pure Go, without cgo. goonix computes the same `.drv` paths as **Nix 2.24.9** for the
x86_64-linux packages of nixpkgs **`50ab793786d9de88ee30ec4e4c24fb4236fc2674`** (nixos-24.11): more
than 187,000, with the sets for Python, Perl, Haskell and Node. 65 of them, and `stdenv` from its
seeds, were built from source with the hashes of Nix's builds. [STATUS.md](STATUS.md) says what is
checked and how, and lists the known gaps.

## Install

Requires Go **1.23+**.

```bash
CGO_ENABLED=0 go install github.com/connerohnesorge/goonix/cmd/goonix@latest
```

## Use

```bash
goonix eval -E '1 + 1'
goonix eval --json -E '(import <nixpkgs> { }).hello.meta.description' -I nixpkgs=/path/to/nixpkgs
goonix instantiate --store ./store /path/to/nixpkgs -A hello
goonix build --store ./store /path/to/nixpkgs -A hello
```

The options that choose an expression, `-E`, `-A`, `-I`, `--arg` and `--argstr`, are those of
`nix-instantiate`. Most of the others of Nix do not exist. `goonix --help` lists the options.

Builds run in a sandbox, on Linux. On Windows, goonix builds the `hello` in `pkgs/windows`, which
comes from NovaNix, without WSL.

## Build & test

```bash
export CGO_ENABLED=0
go build ./...
go test ./...
bash scripts/check-cgo.sh   # must print OK (no cgo packages in graph)
```

Most tests compare with Nix. Without Nix 2.24.9 on `PATH` and nixpkgs in `testdata/nixpkgs`, they use
stored results or are skipped.

Regenerate oracle goldens (needs `nix-instantiate` on PATH):

```bash
bash scripts/update-goldens.sh
```

The versions are in `internal/nixversion` and `internal/oracle/pins.go`. See [CONTRIBUTING.md](CONTRIBUTING.md).

## Layout

| Package | Phase | Role |
|---------|-------|------|
| `parser/` | 1 | Hand-written lexer/parser + `--parse` printer |
| `data/` | 3 | Symbols, and the prototype values (see [values.md](docs/decisions/values.md)) |
| `store/` | 4a | Store-path hashing, NAR, `.drv` (built on [go-nix](https://github.com/nix-community/go-nix) pure packages) |
| `store/place/` | 4a | Writing objects into a store directory |
| `store/local/` | 4b | On-disk store + `modernc.org/sqlite` metadata |
| `eval/` | 2 / 2b | Lazy evaluator, builtins and search path |
| `fetch/` | — | Git, Mercurial, tarball and file fetchers |
| `substituter/` | 6 | HTTP binary cache client |
| `builder/` | 5 | Linux sandbox, native Windows builds, `builtin:fetchurl` |
| `cmd/goonix` | — | `parse`, `eval`, `instantiate`, `build`, `derivation-show`, `drv-diff`, `hash-path`, `gc` |
| `pkgs/windows` | — | The packages for native Windows builds, from NovaNix |
| `ladder/` | 7 / 13 | Integration tests vs committed goldens |

## Oracle pair

- **Nix:** 2.24.9  
- **nixpkgs:** `50ab793786d9de88ee30ec4e4c24fb4236fc2674` (nixos-24.11)

CI downloads nixpkgs for ladder jobs; it is not vendored in git (see `.gitignore`).

## Prior art & license

Apache-2.0, apart from the files that [NOTICE](NOTICE) lists: two small Nix files inside goonix, and some
tests, come from Nix and are under the LGPL 2.1. Design references: NovaNix (Apache-2.0), nix-community/go-nix (Apache-2.0). **Do not copy** Profpatsch/gonix (LGPL-2.1) sources.
