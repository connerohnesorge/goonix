// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import "testing"

func TestListToAttrsNames(t *testing.T) {
	assertExprMatchesNix(t, `builtins.toJSON (builtins.listToAttrs [ { name = "a"; value = 1; } { name = "a"; value = 2; } { name = "a"; } ])`)
	if v, err := evalPkgsExprStringAllowError(t, `toString (builtins.attrNames (builtins.listToAttrs [ { name = { }; value = 1; } ]))`); err == nil {
		t.Errorf("a name without a string form gives %q, want an error as in Nix", v)
	}
}
