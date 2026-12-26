// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
)

// TestPathCopyMatchesNix compares what becomes of a path where a string is
// wanted, for a directory outside the store and for one inside. nixpkgs is
// often in the store, and its files are copied from there one by one.
func TestPathCopyMatchesNix(t *testing.T) {
	lay := oracle.MustLayout(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"f": "hi\n", "a.drv": "x", "sub/default.nix": "1"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range map[string]string{"link": "f", "sub/up": "../f", "dirlink": "sub", "dangling": "nowhere"} {
		if err := os.Symlink(target, filepath.Join(src, name)); err != nil {
			t.Fatal(err)
		}
	}
	out, err := exec.Command("nix-store", "--add", src).Output()
	if err != nil {
		t.Fatalf("nix-store --add: %v", err)
	}
	inStore := strings.TrimSpace(string(out))
	toStore := filepath.Join(dir, "to-store")
	if err := os.Symlink(inStore, toStore); err != nil {
		t.Fatal(err)
	}

	// Each has the directory as p. Both programs give the same value, or both fail.
	exprs := []string{
		`"${p}"`,
		`"${p + "/f"}"`,
		`"${p + "/link"}"`,
		`"${p + "/dirlink"}"`,
		`"${p + "/dirlink/up"}"`,
		`"${p + "/dangling"}"`,
		`"${p + "/missing"}"`,
		`"${p + "/a.drv"}"`,
		`"" + p + "/f"`,
		`toString p`,
		`toString (p + "/missing")`,
		`toString [ p (p + "/f") ]`,
		`builtins.toJSON { inherit p; f = p + "/f"; }`,
		`builtins.toJSON (p + "/missing")`,
		`"" + { outPath = p; }`,
		`"a" + { __toString = s: p + "/f"; }`,
		`{ outPath = p; } + p`,
		`(derivation { name = "x"; system = "x"; builder = "b"; c = "" + { outPath = p; }; }).drvPath`,
		`"${p + "/f/below-a-file"}"`,
		`{ __toString = s: p + "/f"; }`,
		`{ __toString = s: p + "/missing"; }`,
		`{ outPath = p + "/f"; }`,
		`(derivation { name = "x"; system = "x"; builder = "b"; __structuredAttrs = true; a = { outPath = p; }; b = { __toString = s: "${p + "/f"}"; }; c = { __toString = s: p + "/f"; }; d = { outPath = { outPath = [ 1 p ]; }; }; }).drvPath`,
		`builtins.getContext (builtins.storePath "${p}")`,
		`builtins.getContext (builtins.storePath "${derivation { name = "x"; system = "x"; builder = p; }}")`,
		`builtins.concatStringsSep "," [ (p + "/f") "x" ]`,
		`builtins.substring 0 1000 (p + "/f")`,
		`builtins.stringLength (p + "/f")`,
		`builtins.unsafeDiscardStringContext (p + "/f")`,
		`builtins.unsafeDiscardOutputDependency (p + "/f")`,
		`builtins.getContext "${p + "/f"}"`,
		`builtins.getContext (toString p)`,
		`builtins.getContext (toString (dirOf p))`,
		`builtins.getContext (toString { outPath = p; })`,
		`builtins.getContext "${{ outPath = p; }}"`,
		`builtins.toFile "a" "${p + "/f"}"`,
		`builtins.path { path = p; }`,
		`builtins.path { path = p + "/link"; }`,
		`builtins.filterSource (path: type: baseNameOf path != "f") (p + "/sub")`,
		`builtins.storePath p`,
		`builtins.getContext (builtins.storePath p)`,
		`builtins.getContext (builtins.storePath (p + "/f"))`,
		`builtins.storePath (toString p + "/sub/../f")`,
		`builtins.storePath (p + "/link")`,
		`(derivation { name = "x"; system = "x"; builder = p + "/f"; args = [ (p + "/link") ]; }).drvPath`,
		`(derivation { name = "x"; system = "x"; builder = "b"; s = toString (p + "/f"); }).drvPath`,
		`(derivation { name = "x"; system = "x"; builder = p + "/missing"; }).drvPath`,
		`(derivation { name = "x"; system = "x"; builder = "b"; __structuredAttrs = true; p = p; l = [ (p + "/f") ]; }).drvPath`,
	}
	for _, p := range []string{src, inStore, toStore} {
		for _, expr := range exprs {
			compareWithNix(t, lay, fmt.Sprintf("let p = %s; in %s", p, expr))
		}
	}
	for _, expr := range []string{
		`builtins.storePath "/nix/store"`,
		`builtins.storePath "/nix/store/zzz"`,
		`builtins.storePath "/nix/store/e0000000000000000000000000000000-x"`,
		`builtins.storePath "/nix/store/00000000000000000000000000000000-x"`,
	} {
		compareWithNix(t, lay, expr)
	}
}

// TestPathPlusIsCanonical: freebsd.localedef compares /. + "/." with other paths.
func TestPathPlusIsCanonical(t *testing.T) {
	lay := oracle.MustLayout(t)
	for _, expr := range []string{
		`toString (/. + "/.")`,
		`(/. + "/.") == /.`,
		`baseNameOf (/. + "/.")`,
		`toString (/tmp + "/./a//b/../c/")`,
		`toString (/tmp + "/..")`,
		`toString (/. + "/../../b")`,
		`toString (/tmp + "a")`,
		`toString (/tmp + /./x/../y)`,
	} {
		compareWithNix(t, lay, expr)
	}
}

// TestDeepSeqOfCyclicValue: NixOS systems force values that contain themselves.
func TestDeepSeqOfCyclicValue(t *testing.T) {
	lay := oracle.MustLayout(t)
	for _, expr := range []string{
		`let x = { a = x; b = [ x l ]; }; l = [ x l ]; in builtins.deepSeq x (builtins.deepSeq l "done")`,
		`let x = { a = x; b = throw "no"; }; in builtins.deepSeq x "done"`,
	} {
		compareWithNix(t, lay, expr)
	}
}

// TestCurPosMatchesNix: darwin.linux-builder has pos = __curPos.
func TestCurPosMatchesNix(t *testing.T) {
	lay := oracle.MustLayout(t)
	file := filepath.Join(t.TempDir(), "pos.nix")
	if err := os.WriteFile(file, []byte("let x = { pos = __curPos; }; in\n[ x.pos (with { __curPos = 1; }; __curPos) ]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	compareWithNix(t, lay, "import "+file)
	compareWithNix(t, lay, "__curPos")
}

// TestToXMLEscapesLikeNix: the grub configuration has lines in an attribute.
func TestToXMLEscapesLikeNix(t *testing.T) {
	lay := oracle.MustLayout(t)
	compareWithNix(t, lay, `builtins.toXML { a = "one\ntwo\r\t<&>\"'"; "b\nc" = [ "é" ]; }`)
}

// compareWithNix fails t unless both programs give the same value for expr, or
// both give an error. The value is compared as JSON.
func compareWithNix(t *testing.T, lay oracle.Layout, expr string) {
	t.Helper()
	expr = "builtins.toJSON (" + expr + ")"
	want, nixErr := lay.EvalExprAllowError(t, expr)
	got, err := goEvalStringWith(t, eval.ReadOnlyEffects{Effects: eval.PureEffects{}}, expr)
	switch {
	case (nixErr != nil) != (err != nil):
		t.Errorf("%s\n nix    %q, error %v\n goonix %q, error %v", expr, want, nixErr, got, err)
	case got != want:
		t.Errorf("%s\n nix    %s\n goonix %s", expr, want, got)
	}
}
