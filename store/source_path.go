// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
)

// RecursiveSHA256OutputPath is the store path of a file or directory whose NAR
// has the hash sha256Base16 and that refers to no other path, such as a
// fetched source.
func RecursiveSHA256OutputPath(cfg Config, name, sha256Base16 string) (string, error) {
	out := &gonixdrv.Output{Hash: sha256Base16, HashAlgorithm: "r:sha256"}
	return MakeFixedOutputPath(cfg, &gonixdrv.Derivation{Env: map[string]string{"name": name}}, "out", out)
}
