# Tests from Nix

Most files here are copies from `tests/functional/lang` of
[Nix 2.24.9](https://github.com/NixOS/nix/tree/2.24.9/tests/functional/lang).
They are under Nix's license, the LGPL 2.1 or later, whose text is in
`LICENSES/LGPL-2.1.txt`,
and not under the license of goonix. Only the tests read them, and no program
contains them. goonix's own additions are the files with `abs-dot` and
`uri-query` in the name.

`ladder.TestNixLanguageSuite` runs all of Nix's language tests. It downloads them.
