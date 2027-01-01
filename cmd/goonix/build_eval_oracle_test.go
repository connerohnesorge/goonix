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
	"github.com/connerohnesorge/goonix/internal/store"
)

// An expression that reads what a derivation makes has that derivation built
// first, and gives the store path that nix-build gives.
func TestBuildDuringEvaluationMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	const defs = `let
	  drv = name: text: derivation { name = "goonix-eval-" + name; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" text ]; };
	  a = drv "a" "echo a1 > $out";
	  b = drv "b" "read x < ${a}; echo \"{ v = \\\"$x\\\"; from = ./.; }\" > $out";
	  two = derivation { name = "goonix-eval-two"; system = "x86_64-linux"; builder = "/bin/sh"; outputs = [ "out" "txt" ];
	    args = [ "-c" "echo out > $out; echo txt > $txt" ]; };
	in `
	cases := []string{
		`drv "c" "echo ${builtins.substring 0 2 (builtins.readFile a)} > $out"`,
		`drv "c" "echo ${(import b).v} > $out"`,
		`drv "c" "echo ${builtins.hashFile "sha256" two.txt} > $out"`,
		`drv "c" "echo ${toString (builtins.pathExists "${b}")} > $out"`,
		`drv "c" "echo ${builtins.readFile (builtins.toFile "t" (builtins.unsafeDiscardStringContext (builtins.readFile a)))} > $out"`,
		`drv "c" "read x < ${builtins.path { path = "${a}"; name = "copy"; }}; echo $x > $out"`,
	}
	r, nixRoot := newBuildRig(t), t.TempDir()
	removeStoreAfter(t, filepath.Join(nixRoot, "nix"))
	for _, src := range cases {
		want := oracle.NixBuildExpr(t, nixRoot, defs+src)
		paths := r.mustBuild(defs + src)
		found := false
		for _, p := range paths {
			found = found || p == want
		}
		if !found {
			t.Errorf("%s\ngoonix %v\nNix    %s", src, paths, want)
		}
	}

	// What is left of an interrupted build is not an output.
	const half = `derivation { name = "goonix-eval-half"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo whole > $out" ]; }`
	src := `drv "c" "echo ${builtins.readFile (` + half + `)} > $out"`
	want := oracle.NixBuildExpr(t, nixRoot, defs+src)
	fresh := newBuildRig(t)
	leftover := fresh.phys(oracle.MustLayout(t).EvalRaw(t, `(`+half+`).outPath`))
	if err := os.MkdirAll(filepath.Dir(leftover), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(leftover, []byte("ha"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := fresh.mustBuild(defs + src)["out"]; got != want {
		t.Errorf("with a leftover output\ngoonix %s\nNix    %s", got, want)
	}

	// Nor is what is left of a source that was being copied.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash, err := store.RecursivePathHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	source := `builtins.path { path = ` + dir + `; name = "goonix-eval-src"; sha256 = "` + hash + `"; }`
	src = `drv "c" "read x < ${` + source + `}/f; echo $x > $out"`
	want = oracle.NixBuildExpr(t, nixRoot, defs+src)
	if err := os.Mkdir(fresh.phys(oracle.MustLayout(t).EvalRaw(t, source)), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := fresh.mustBuild(defs + src)["out"]; got != want {
		t.Errorf("with a leftover source\ngoonix %s\nNix    %s", got, want)
	}

	// A build that fails ends the evaluation.
	paths, out, err := r.build(defs + `drv "c" (builtins.readFile (drv "bad" "echo no; exit 3"))`)
	if err == nil || !strings.Contains(out, "goonix-eval-bad") {
		t.Errorf("reading the output of a failed build: %v %v\n%s", paths, err, out)
	}
}
