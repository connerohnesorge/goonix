// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
)

// goDrvPath gives the path of the derivation with the attributes attrs.
func goDrvPath(t *testing.T, attrs string) string {
	t.Helper()
	ev := eval.NewEvaluator()
	expr, err := ev.ParseString(drvPathExpr(attrs))
	if err != nil {
		t.Fatal(err)
	}
	v, err := ev.Eval(expr)
	if err != nil {
		t.Fatal(err)
	}
	return v.Text()
}

func nixDrvPathStrict(t *testing.T, attrs string) string {
	t.Helper()
	return oracle.MustLayout(t).EvalRaw(t, drvPathExpr(attrs))
}

func drvPathExpr(attrs string) string {
	return "(builtins.derivationStrict (" + attrs + ")).drvPath"
}

// Two-level chain: top depends on dep.out (rung 9 shape).
func TestHashModuloOracleTwoLevel(t *testing.T) {
	attrs := `let dep = builtins.derivationStrict { name = "mod09-dep"; system = "x86_64-linux"; builder = "/bin/sh"; }; in {
	  name = "mod09-top";
	  system = "x86_64-linux";
	  builder = "/bin/sh";
	  depOut = dep.out;
	}`
	nix := nixDrvPathStrict(t, attrs)
	goPath := goDrvPath(t, attrs)
	if nix != goPath {
		t.Fatalf("drvPath mismatch\nnix=%q\ngo=%q", nix, goPath)
	}
}

// Three-level chain with fixed-output middle (FOD leaf, regular top).
func TestHashModuloOracleThreeLevelWithFOD(t *testing.T) {
	attrs := `let
	  leaf = builtins.derivationStrict { name = "mod-chain-leaf"; system = "x86_64-linux"; builder = "/bin/sh"; };
	  fod = builtins.derivationStrict {
	    name = "mod-chain-fod";
	    system = "x86_64-linux";
	    builder = "builtin:fetchurl";
	    outputHashAlgo = "sha256";
	    outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=";
	    outputHashMode = "flat";
	  };
	in {
	  name = "mod-chain-top";
	  system = "x86_64-linux";
	  builder = "/bin/sh";
	  x = fod.out;
	  y = leaf.out;
	}`
	nix := nixDrvPathStrict(t, attrs)
	goPath := goDrvPath(t, attrs)
	if nix != goPath {
		t.Fatalf("drvPath mismatch\nnix=%q\ngo=%q", nix, goPath)
	}
}

func TestHashModuloOraclePremiseInputUsesUnmaskedDep(t *testing.T) {
	oracle.MustLayout(t)
	// Changing a non-output env var on dep must affect top drvPath (dep hashed unmasked).
	base := `let dep = builtins.derivationStrict { name = "premise-dep"; system = "x86_64-linux"; builder = "/bin/sh"; TAG = "a"; }; in {
	  name = "premise-top";
	  system = "x86_64-linux";
	  builder = "/bin/sh";
	  depOut = dep.out;
	}`
	alt := strings.Replace(base, `TAG = "a"`, `TAG = "b"`, 1)
	nixBase := nixDrvPathStrict(t, base)
	nixAlt := nixDrvPathStrict(t, alt)
	if nixBase == nixAlt {
		t.Fatalf("oracle premise: expected top hash to depend on dep env (unmasked pathDerivationModulo)")
	}
	goBase := goDrvPath(t, base)
	goAlt := goDrvPath(t, alt)
	if goBase == goAlt {
		t.Fatalf("goonix: top drvPath should depend on dep env under unmasked dep modulo")
	}
}

// Two inputs that differ only in how a fixed output is made count as one, with
// the outputs that are used of either.
func TestHashModuloOracleEqualInputs(t *testing.T) {
	attrs := `let
	  fixed = builder: builtins.derivationStrict {
	    name = "equal-src"; system = "x86_64-linux"; inherit builder;
	    outputHashAlgo = "sha256"; outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=";
	  };
	  dep = builder: builtins.derivationStrict {
	    name = "equal-dep"; system = "x86_64-linux"; builder = "/bin/sh"; outputs = [ "out" "dev" "lib" ];
	    src = (fixed builder).out;
	  };
	in {
	  name = "equal-top"; system = "x86_64-linux"; builder = "/bin/sh";
	  a = (dep "a").out; b = (dep "b").dev; c = (dep "c").lib; d = (dep "d").dev;
	}`
	if nix, got := nixDrvPathStrict(t, attrs), goDrvPath(t, attrs); got != nix {
		t.Fatalf("goonix gives %s, Nix %s", got, nix)
	}
}
