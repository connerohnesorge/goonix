# go-nix as a computation library

## Context

Phase 4a needs pure functions for Nix store paths, content hashes, NAR serialization, and derivation parsing. The [go-nix](https://github.com/nix-community/go-nix) module already implements these concerns in Go.

## Decision

goonix imports the packages of go-nix that give Nix's results, and has code of its own in `internal/store/` and `internal/substituter/`
where go-nix does not, or where goonix needs more than it offers. There is no fork.

`TestGoNixAgainstGoldens` runs go-nix on results of Nix 2.24.9: the 253 `.drv` files in the closure of `hello`, 57
file trees, and 64 narinfo files from cache.nixos.org. `TestGoNixPackages` allows no other imports than those below.

| Package | Used as | Result |
|---------|---------|--------|
| `nixbase32`, `nixhash` | library | Right in the 171 cases of `TestSourcePathsMatchNix` |
| `storepath` | library, for the digest and name of a path | The same cases. Nix's rules for names are in `internal/store/path.go` |
| `derivation` | library, for its types | Reads and writes all 253 files as they are. It writes a quote or backslash in a builder's argument without its escape, so goonix reads and writes `.drv` files itself |
| `nar` | library, for the header type | 56 of 57 trees are right: it refuses a file named `..x`. Its reader takes padding after a word that is not zero, and an archive that stops early. goonix reads and writes archives itself |
| `narinfo` | not used | Reads all 64 files and adds an empty `References` line to 12 of them when it prints them. goonix has its own parser, which also checks what a cache could forge |
| `narinfo/signature` | library | Verifies all 64 files |
| `sqlite` | never | Needs cgo |

None of the imported packages, nor what they depend on, uses cgo.

## Consequences

- go-nix has `/nix/store` built in. goonix takes the store directory from `store.Config`.
- go-nix has had no commit since January 2025. If a package turns out wrong, it is replaced as the others were. The
  parts still in use are small.

## Alternatives considered

- **Write everything from scratch.** The hashes and signatures of go-nix are right, so that would gain nothing.
- **Fork go-nix.** The parts that are wrong are small enough to have in goonix.
- **Use go-nix's SQLite store.** It needs cgo. See [store-database.md](store-database.md).
