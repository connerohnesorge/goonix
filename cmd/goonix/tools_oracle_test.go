// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
)

// toolsRig runs goonix where it finds the repository.
type toolsRig struct {
	t   *testing.T
	dir string
	bin string
}

func newToolsRig(t *testing.T) toolsRig {
	t.Helper()
	oracle.RequireNix224(t)
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return toolsRig{t, dir, goonixBinary(t)}
}

func (r toolsRig) run(bin string, args ...string) string {
	r.t.Helper()
	res := runIn(r.t, r.dir, "", bin, args...)
	if res.code != 0 {
		r.t.Fatalf("%s %q exits with %d: %s", bin, args, res.code, res.stderr)
	}
	return res.stdout
}

const twoDrvsNix = `
let d = name: extra: derivation ({ inherit name; system = "x86_64-linux"; builder = "/bin/sh"; } // extra); in
d "top" { outputs = [ "out" "dev" ]; dep = d "dep" { text = "é\n\""; }; src = builtins.toFile "src" "s"; }
`

// showNix has a derivation of every kind.
const showNix = `
let
  d = name: extra: derivation ({ inherit name; system = "x86_64-linux"; builder = "/bin/sh"; } // extra);
  flat = d "flat" { outputHash = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="; outputHashAlgo = "sha256"; };
in d "top" {
  outputs = [ "out" "dev" ];
  args = [ "-c" "é <&> \t \\ / \\u2028 ${flat}" ];
  strange = "\n\"\r` + "\x01\x7f\u2028" + `𝄞";
  structured = d "structured" { __structuredAttrs = true; a = { b = [ 1 2.5 ]; }; };
  src = builtins.toFile "src" "s";
  # Derivations that are only sources, one of them behind another file.
  drvSource = builtins.unsafeDiscardOutputDependency (d "source" { dep = d "source-dep" { }; }).drvPath;
  drvInFile = builtins.toFile "names" (builtins.unsafeDiscardOutputDependency (d "in-file" { }).drvPath);
  recursive = d "recursive" { outputHashMode = "recursive"; outputHashAlgo = "sha1"; outputHash = "da39a3ee5e6b4b0d3255bfef95601890afd80709"; };
  drv = (d "as-drv" { }).drvPath;
  one = (d "several" { outputs = [ "x" "out" "b" ]; }).b;
  two = (d "several" { outputs = [ "x" "out" "b" ]; }).x;
}
`

func TestDerivationShowMatchesNix(t *testing.T) {
	r := newToolsRig(t)
	for _, expr := range []string{twoDrvsNix, showNix, `derivation { name = "x"; system = "y"; builder = "` + "\xff" + `"; }`} {
		file := writeNix(t, expr)
		drvPath := strings.TrimSpace(r.run("nix-instantiate", file))
		want := runIn(t, r.dir, "", "nix", "--extra-experimental-features", "nix-command", "derivation", "show", "--recursive", drvPath)
		if invalid := strings.Contains(expr, "\xff"); (want.code != 0) != invalid {
			t.Fatalf("Nix fails: %+v", want)
		}
		for _, args := range [][]string{{"--go-eval", file}, {"--nix-drv", drvPath}, {"--nix-instantiate", file}} {
			got := runIn(t, r.dir, "", r.bin, append([]string{"derivation-show"}, args...)...)
			if got.stdout != want.stdout || got.code != want.code {
				t.Errorf("%q:\ngoonix %+v\nNix %+v", args, got, want)
			}
		}
	}
}

func TestDrvDiffFindsTheDifference(t *testing.T) {
	r := newToolsRig(t)
	file := writeNix(t, twoDrvsNix)
	other := writeNix(t, strings.Replace(twoDrvsNix, "text", "changed", 1))
	drvPath := strings.TrimSpace(r.run("nix-instantiate", file))
	same := r.run(r.bin, "drv-diff", "--go-eval", file, "--nix-drv", drvPath)
	if !strings.HasPrefix(same, "no field mismatch") || strings.Contains(same, "first byte mismatch") {
		t.Errorf("the same derivations give\n%s", same)
	}
	diff := r.run(r.bin, "drv-diff", "--go-eval", other, "--nix-instantiate", file)
	// The input differs, and the top only because of it.
	for _, s := range []string{`logical="dep"`, "env.changed", "env.text", "first byte mismatch"} {
		if !strings.Contains(diff, s) {
			t.Errorf("no %q in\n%s", s, diff)
		}
	}
	if n := strings.Count(diff, "first byte mismatch"); n != 1 {
		t.Errorf("the mismatch is there %d times:\n%s", n, diff)
	}
}

func TestHashPathMatchesNix(t *testing.T) {
	r := newToolsRig(t)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "dir", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"dir/plain": 0o644, "dir/run": 0o755, "file": 0o600} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../nowhere", filepath.Join(root, "dir", "link")); err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Join(root, "dir"), filepath.Join(root, "file"), filepath.Join(root, "dir", "link")}
	var want strings.Builder
	for _, p := range paths {
		want.WriteString("sha256:" + r.run("nix-hash", "--type", "sha256", "--base32", p))
	}
	if got := r.run(r.bin, append([]string{"hash-path"}, paths...)...); got != want.String() {
		t.Errorf("goonix prints\n%s\nand Nix\n%s", got, &want)
	}
}

func TestParseMatchesNix(t *testing.T) {
	r := newToolsRig(t)
	for _, expr := range []string{
		twoDrvsNix,
		`{ a, b ? 1, ... }@c: with a; rec { x = b.y or c; "d e" = ./f; } // { inherit (a) z; }`,
		`undefined`, `{ a = ; }`, `let a = 1; a = 2; in a`,
	} {
		file := writeNix(t, expr)
		want := runIn(t, r.dir, "", "nix-instantiate", "--parse", file)
		got := runIn(t, r.dir, "", r.bin, "parse", file)
		if got.stdout != want.stdout || got.code != want.code || (got.stderr == "") != (want.stderr == "") {
			t.Errorf("%s\ngoonix %+v\nNix %+v", expr, got, want)
		}
	}
}

// Wrong arguments are errors of the command line.
func TestCommandUsageErrors(t *testing.T) {
	bin := goonixBinary(t)
	for _, args := range [][]string{
		{}, {"nothing"}, {"parse"}, {"parse", "a", "b"}, {"hash-path"}, {"derivation-show"},
		{"drv-diff"}, {"drv-diff", "--go-eval", "x"}, {"gc"}, {"parse", "--nothing"},
	} {
		res := runIn(t, t.TempDir(), "", bin, args...)
		if res.code != 1 || res.stdout != "" || !strings.HasPrefix(res.stderr, "error: ") || !strings.Contains(res.stderr, "Try 'goonix --help'") {
			t.Errorf("goonix %q: %+v", args, res)
		}
	}
	for _, args := range [][]string{{"parse", "missing.nix"}, {"hash-path", "missing"}} {
		if res := runIn(t, t.TempDir(), "", bin, args...); res.code != 1 || res.stdout != "" || !strings.HasPrefix(res.stderr, "error: ") {
			t.Errorf("goonix %q: %+v", args, res)
		}
	}
	if res := runIn(t, t.TempDir(), "", bin, "--version"); res.code != 0 || !strings.HasPrefix(res.stdout, "goonix ") || !strings.HasSuffix(res.stdout, " Nix 2.24.9\n") {
		t.Errorf("goonix --version: %+v", res)
	}
	for _, arg := range []string{"help", "-h", "--help"} {
		if res := runIn(t, t.TempDir(), "", bin, arg); res.code != 0 || res.stdout != usage || res.stderr != "" {
			t.Errorf("goonix %s: %+v", arg, res)
		}
	}
}
