// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
)

func TestTryEvalMatchesNix(t *testing.T) {
	assertExprMatchesNix(t, `builtins.toJSON (map builtins.tryEval [ (throw "x") (assert false; 1) (1 + 1) (toString [ (throw "y") ]) <not-in-the-path> (builtins.findFile [ ] "gone") ])`)
	lay := oracle.MustLayout(t)
	for _, e := range []string{`abort "x"`, `1 + "a"`, `{ }.a`, `builtins.head [ ]`, `import /does/not/exist`} {
		expr := `toString (builtins.tryEval (` + e + `)).success`
		if out, err := lay.EvalExprAllowError(t, expr); err == nil {
			t.Fatalf("Nix catches %s: %q", e, out)
		}
		if out, err := evalPkgsExprStringAllowError(t, expr); err == nil {
			t.Errorf("tryEval catches %s: %q, Nix does not", e, out)
		}
	}
}

func TestToStringListSpacesMatchNix(t *testing.T) {
	assertExprMatchesNix(t, `builtins.toJSON (map toString [ [ 1 [ ] 2 ] [ [ ] ] [ [ ] [ ] 1 ] [ 1 [ ] ] [ "" "" ] [ [ [ ] ] 1 ] [ null 1 ] [ [ 1 2 ] [ 3 ] ] ])`)
}

func TestFixedOutputHashFormsMatchNix(t *testing.T) {
	const drv = `(derivation ({ name = "f"; system = "x"; builder = "b"; } // `
	for _, attrs := range []string{
		`{ outputHash = "sha256-ZE/HKzo3ejKpW/ih3sJwn2hzCtsBhAXeJWGezYd6Yc4"; }`,
		`{ outputHash = "sha256-ZE/HKzo3ejKpW/ih3sJwn2hzCtsBhAXeJWGezYd6Yc4="; outputHashMode = "recursive"; }`,
		`{ outputHash = ""; outputHashAlgo = "sha256"; }`,
		`{ outputHash = ""; outputHashAlgo = "sha512"; outputHashMode = "nar"; }`,
		`{ __structuredAttrs = true; outputHash = "sha256-ZE/HKzo3ejKpW/ih3sJwn2hzCtsBhAXeJWGezYd6Yc4"; outputHashMode = "recursive"; }`,
	} {
		assertExprMatchesNix(t, drv+attrs+`)).drvPath`)
	}
	lay := oracle.MustLayout(t)
	for _, attrs := range []string{`{ outputHash = ""; }`, `{ outputHash = "nonsense"; outputHashAlgo = "sha256"; }`, `{ outputHash = "sha256-AAAA"; }`} {
		expr := drv + attrs + `)).drvPath`
		if _, err := lay.EvalExprAllowError(t, expr); err == nil {
			t.Fatalf("Nix accepts %s", attrs)
		}
		if out, err := evalPkgsExprStringAllowError(t, expr); err == nil {
			t.Errorf("%s gives %s, Nix refuses it", attrs, strings.TrimSpace(out))
		}
	}
}

// The context of a string counts, also when the path itself was cut out of it.
func TestDerivationKeepsContextOfCutStringsLikeNix(t *testing.T) {
	assertExprMatchesNix(t, `let d = n: a: derivation ({ name = n; system = "x"; builder = "b"; } // a);
	  cut = builtins.substring 0 3 "${d "dep" { }}";
	  in toString [ (d "plain" { inherit cut; }).drvPath (d "structured" { __structuredAttrs = true; inherit cut; }).drvPath ]`)
}
