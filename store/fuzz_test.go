// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"bytes"
	"testing"
)

// A .drv that is accepted writes back in a form that reads as the same .drv.
func FuzzReadDerivation(f *testing.F) {
	f.Add([]byte(`Derive([("out","/nix/store/00000000000000000000000000000000-x","","")],[("/nix/store/11111111111111111111111111111111-y.drv",["out"])],["/nix/store/22222222222222222222222222222222-z"],"x86_64-linux","/bin/sh",["-c","echo \"a\\b\"\n\t> $out"],[("name","x"),("out","/nix/store/00000000000000000000000000000000-x")])`))
	f.Add([]byte(`Derive([("out","/nix/store/00000000000000000000000000000000-x","r:sha256","e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")],[],[],"builtin","builtin:fetchurl",[],[("name","x"),("out","/nix/store/00000000000000000000000000000000-x"),("url","http://x")])`))
	f.Fuzz(func(t *testing.T, in []byte) {
		d, err := ReadDerivation(bytes.NewReader(in))
		if err != nil {
			return
		}
		var one, two bytes.Buffer
		if err := WriteDerivationForHash(&one, d, false, nil); err != nil {
			return
		}
		again, err := ReadDerivation(bytes.NewReader(one.Bytes()))
		if err != nil {
			t.Fatalf("%q writes as %q, which does not read: %v", in, one.Bytes(), err)
		}
		if err := WriteDerivationForHash(&two, again, false, nil); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(one.Bytes(), two.Bytes()) {
			t.Fatalf("%q writes as %q and then as %q", in, one.Bytes(), two.Bytes())
		}
	})
}
