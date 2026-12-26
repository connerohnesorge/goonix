// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
)

// Values that never end give Nix's error. A Go program that runs out of stack
// would die, and the test with it.
func TestEndlessRecursionMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	for _, src := range []string{
		`let a = [ a ]; b = [ b ]; in a == b`,
		`let a = { x = a; }; b = { x = b; }; in a == b`,
		`builtins.tryEval (let a = [ a ]; b = [ b ]; in a == b)`,
		`let a = { x = a; }; in builtins.toJSON a`,
		`let a = [ a ]; in toString a`,
		`let a = { outPath = a; }; in "${a}"`,
		`let a = { __toString = _: a; }; in toString a`,
		`let f = x: { y = f x; }; in builtins.deepSeq (f 1) 1`,
		`let f = x: { y = f x; }; in f 1`,
		`let f = x: f x; in f 1`,
		"let f = x: f x" + strings.Repeat(" + 1", 100) + "; in f 1",
		"let f = x: " + strings.Repeat("(", 150) + "f x" + strings.Repeat(").a", 150) + "; in f 1",
	} {
		want := nixResult(src)
		if got := goonixResult(src, eval.ReadOnlyEffects{Effects: eval.PureEffects{}}); got != want {
			t.Errorf("%.300s\ngoonix %.300s\nNix    %.300s", src, got, want)
		}
	}
}

// toXML indents every level more than the one before. With its usual stack of
// 64 MB, Nix has 8 GB of spaces when the stack is full, so it gets less.
func TestEndlessXMLMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	const src = `let a = [ a ]; in builtins.toXML a`
	want := nixCommandResult(exec.Command("sh", "-c", `ulimit -s 8192 && exec nix-instantiate --eval --strict -E "$0"`, src))
	if got := goonixResult(src, eval.ReadOnlyEffects{Effects: eval.PureEffects{}}); got != want {
		t.Errorf("goonix %.300s\nNix    %.300s", got, want)
	}
}

// What Nix can evaluate with its stack of 64 MB, goonix can evaluate too.
func TestDeepValues(t *testing.T) {
	for src, want := range map[string]string{
		`(builtins.foldl' (a: _: { x = a.x + 1; }) { x = 0; } (builtins.genList (x: x) 80000)).x`:                     "80000",
		`let l = _: builtins.foldl' (a: _: [ a ]) [ ] (builtins.genList (x: x) 200000); in l 1 == l 2`:                "true",
		`let l = _: builtins.foldl' (a: _: { x = a; }) { } (builtins.genList (x: x) 200000); in l 1 == l 2`:           "true",
		`builtins.stringLength (toString (builtins.foldl' (a: _: [ a ]) [ ] (builtins.genList (x: x) 150000)))`:       "0",
		`builtins.deepSeq (builtins.foldl' (a: _: [ a ]) [ ] (builtins.genList (x: x) 80000)) 1`:                      "1",
		`builtins.stringLength (builtins.toJSON (builtins.foldl' (a: _: [ a ]) [ ] (builtins.genList (x: x) 75000)))`: "150002",
	} {
		if got := goonixResult(src, eval.ReadOnlyEffects{Effects: eval.PureEffects{}}); got != want {
			t.Errorf("%s: %.300s, want %s", src, got, want)
		}
	}

	// Nix gives the same, but not for an argument of this length.
	src := "1" + strings.Repeat(" + 1", 1000000)
	want := "error: stack overflow (possible infinite recursion)"
	if got := goonixResult(src, eval.ReadOnlyEffects{Effects: eval.PureEffects{}}); got != want {
		t.Errorf("1 + 1 + ...: %.300s, want %s", got, want)
	}
}
