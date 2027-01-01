// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"bytes"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store"
)

func TestATermMatchesGoNix(t *testing.T) {
	d := &store.Derivation{
		Outputs: map[string]*store.Output{
			"out": {Path: "/nix/store/a-out"},
			"dev": {Path: "/nix/store/b-out-dev"},
		},
		InputDerivations: map[string][]string{"/nix/store/c.drv": {"dev", "out"}, "/nix/store/b.drv": {"out"}},
		InputSources:     []string{"/nix/store/s"},
		Platform:         "x86_64-linux",
		Builder:          "/bin/sh",
		Arguments:        []string{"-e", "a"}, // go-nix escapes nothing here
		Env:              map[string]string{"text": "a\\b\"\n\r\t'", "out": "/nix/store/a-out", "empty": ""},
	}
	var want bytes.Buffer
	if err := d.WriteDerivation(&want); err != nil {
		t.Fatal(err)
	}
	if got := store.ATerm(d); !bytes.Equal(got, want.Bytes()) {
		t.Fatalf("%q\ngo-nix writes\n%q", got, want.Bytes())
	}
}
