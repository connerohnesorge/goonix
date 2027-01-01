// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"testing"

	"github.com/connerohnesorge/goonix/internal/store"
)

func TestFixedOutputPathFetchurlBisonMatchesNixATerm(t *testing.T) {
	// From Nix 2.24.9 hermetic oracle (bison fetchurl flat sha256 SRI).
	want := "/nix/store/9vm1ihdg1ysmrjdbb80g834iizzxb4yk-bison-3.8.2.tar.gz"
	const base16 = "06c9e13bdf7eb24d4ceb6b59205a4f67c2c7e7213119644430fe82fbd14a0abb"
	got, err := store.FixedOutputPath(store.Config{}, "bison-3.8.2.tar.gz", "sha256", base16)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("outPath go=%q want=%q", got, want)
	}
}
