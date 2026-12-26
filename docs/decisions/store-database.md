# The store database

## Context

[Issue #10](https://github.com/connerohnesorge/goonix/issues/10) asks whether goonix's SQLite database has the schema of
Nix's `db.sqlite`. Nix numbers paths and lets `Refs` hold only the numbers of valid paths, so every output of a
derivation has to be registered in one transaction, and removing a path has to follow the order of the references.

## Decision

goonix has its own schema, in `<root>/db.sqlite`. It has Nix's tables (`ValidPaths`, `Refs`, `DerivationOutputs`)
with the same facts in them: NAR hash and size, registration time, deriver, signatures, content address and references.
Paths are written out where Nix uses numbers, and hashes are in Nix's base 32. `GcRoots` and `GcPending` are goonix's own.

- A goonix store and a Nix store are separate directories. Nix cannot open goonix's database, and goonix does not
  open Nix's.
- What the tables say is compared with what Nix says about the same objects, through `nix-store -q`
  (`TestAddToStoreMatchesNix`, `TestScanReferencesMatchesNix`).
- An older goonix database gets the columns it lacks when it is opened (`TestOpenStoreAddsMissingColumns`).

## Reconsider when

Someone needs to run Nix's own tools on a goonix store, or goonix on an existing `/nix`.
