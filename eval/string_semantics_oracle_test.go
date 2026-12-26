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
	assertExprMatchesNix(t, `builtins.toJSON (map builtins.tryEval [ (throw "x") (assert false; 1) (1 + 1) (toString [ (throw "y") ]) <not-in-the-path> (builtins.findFile [ ] "gone") (builtins.addErrorContext "ctx" (throw "x")) (baseNameOf (throw "x")) (dirOf (throw "x")) (builtins.sort (a: b: throw "x") [ 2 1 ]) ])`)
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
		`{ outputHash = "sha256-ZE/HKzo3ejKpW/ih3sJwn2hzCtsBhAXeJWGezYd6Yc4= sha512-abc"; }`,
		`{ outputHash = "sha256-ZE/HKzo3ejKpW/ih3sJwn2hzCtsBhAXeJWGezYd6Yc4="; outputHashAlgo = "foo"; }`,
		`{ outputHash = ""; outputHashAlgo = "sha256"; }`,
		`{ outputHash = ""; outputHashAlgo = "sha512"; outputHashMode = "nar"; }`,
		`{ __structuredAttrs = true; outputHash = "sha256-ZE/HKzo3ejKpW/ih3sJwn2hzCtsBhAXeJWGezYd6Yc4"; outputHashMode = "recursive"; }`,
	} {
		assertExprMatchesNix(t, drv+attrs+`)).drvPath`)
	}
	lay := oracle.MustLayout(t)
	for _, attrs := range []string{`{ outputHash = ""; }`, `{ outputHash = "nonsense"; outputHashAlgo = "sha256"; }`, `{ outputHash = "sha256-AAAA"; }`,
		`{ outputHash = "sha256-ZE/HKzo3ejKpW/ih3sJwn2hzCtsBhAXeJWGezYd6Yc4="; outputHashAlgo = "sha512"; }`,
		`{ outputHash = ""; outputHashAlgo = "sha256"; outputs = [ "dev" ]; }`,
		`{ outputHash = ""; outputHashAlgo = "sha256"; outputs = [ "out" "dev" ]; }`,
	} {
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

func TestStringContextBuiltinsMatchNix(t *testing.T) {
	const pre = `let d = derivation { name = "d"; system = "x"; builder = "b"; outputs = [ "out" "dev" ]; };
	  s = "${d.out} ${d.dev} ${d.drvPath}"; ctx = builtins.getContext;
	  use = v: (derivation { name = "u"; system = "x"; builder = "b"; inherit v; }).drvPath; in `
	assertExprMatchesNix(t, pre+`builtins.toJSON (ctx s)`)
	assertExprMatchesNix(t, pre+`builtins.toJSON (ctx (builtins.appendContext "x" (ctx s)))`)
	assertExprMatchesNix(t, pre+`use (builtins.appendContext "x" (ctx "${d.out} ${d.dev}"))`)
	assertExprMatchesNix(t, pre+`toString [ (use (baseNameOf "${d}")) (use (dirOf "${d}/a/b")) ]`)
	assertExprMatchesNix(t, `builtins.toJSON (map (s: [ (baseNameOf s) (dirOf s) ]) [ "" "/" "a" "a/" "a//" "/a" "/a/b/" "a/b//c" "//" ])`)
}

func TestReplaceStringsMatchesNix(t *testing.T) {
	assertExprMatchesNix(t, `with builtins; toJSON [
	  (replaceStrings [ "+" "%" "/" ] [ "%2B" "%25" "%2F" ] "a+b%c/d")
	  (replaceStrings [ "a" "b" ] [ "b" "a" ] "abab")
	  (replaceStrings [ "ab" "a" ] [ "1" "2" ] "aab")
	  (replaceStrings [ "a" "ab" ] [ "1" "2" ] "aab")
	  (replaceStrings [ "" ] [ "-" ] "abc")
	  (replaceStrings [ "b" "" ] [ "X" "-" ] "abc")
	  (replaceStrings [ "" ] [ "-" ] "")
	  (replaceStrings [ "a" "z" ] [ "b" (throw "unused") ] "aaa")
	  (attrNames (getContext (replaceStrings [ "@" ] [ "${toFile "used" ""}" ] "x@")))
	  (attrNames (getContext (replaceStrings [ "@" ] [ "${toFile "unused" ""}" ] "x")))
	]`)
}

// A set can take the function for mapAttrs from itself, as idrisPackages does.
func TestUnusedFunctionsAreNotEvaluatedAsInNix(t *testing.T) {
	assertExprMatchesNix(t, `with builtins; let
	  unused = throw "evaluated";
	  self = { f = n: v: n + v; } // mapAttrs self.f { a = "b"; };
	in toJSON [
	  self.a
	  (attrNames (mapAttrs unused { a = 1; }))
	  (map unused [ ])
	  (filter unused [ ])
	  (sort unused [ ])
	  (elem unused [ ])
	  (tryEval (mapAttrs unused { a = 1; }).a)
	  (tryEval (length (map unused [ 1 ])))
	]`)
}

func TestValueBuiltinsMatchNix(t *testing.T) {
	assertExprMatchesNix(t, `with builtins; toJSON [
	  (replaceStrings [ "-" ] [ "_" ] currentSystem)
	  (replaceStrings [ storeDir ] [ "S" ] "/nix/store/x")
	  (elem currentSystem [ "x86_64-linux" "aarch64-linux" ])
	  (typeOf nixVersion) (typeOf nixPath) (typeOf builtins.langVersion)
	  (isString (getAttr "nixVersion" builtins))
	  (attrValues { inherit (builtins) storeDir; } == [ storeDir ])
	]`)
}

func TestStringContextIsASet(t *testing.T) {
	// Doubling the context at each step would need 2^40 elements.
	assertExprMatchesNix(t, `with builtins; let
	  c = substring 0 0 "${toFile "c" ""}";
	  steps = f: attrNames (getContext (foldl' (s: _: f s) c (genList (i: i) 40)));
	in toJSON [
	  (steps (s: "${s}${s}"))
	  (steps (s: s + s))
	  (steps (s: substring 0 0 (toString [ s s ])))
	  (steps (s: concatStringsSep "" [ s s ]))
	  (steps (s: substring 0 2 (replaceStrings [ "x" ] [ s ] "x${s}")))
	  (attrNames (getContext (concatStringsSep c [ "a" "b" ])))
	  (attrNames (getContext (concatStringsSep c [ ])))
	]`)
}
