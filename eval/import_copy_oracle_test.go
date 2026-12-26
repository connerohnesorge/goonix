// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/parser"
)

// Importing nixpkgs compares some derivations, so it evaluates them. It must
// not evaluate more of them than Nix does.
func TestImportNixpkgsCopiesSameSourcesAsNix(t *testing.T) {
	oracle.RequireNix224(t)
	nixpkgs := filepath.Join(testModRoot(t), "testdata", "nixpkgs")
	src := `import ` + nixpkgs + `/default.nix { localSystem = { system = "x86_64-linux"; }; config = { }; overlays = [ ]; }`

	log, err := exec.Command("nix-instantiate", "--eval", "-vvvvv", "-E", "builtins.isAttrs ("+src+")").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, log)
	}
	var want []string
	for _, m := range regexp.MustCompile(`(?m)^copied source '(.*)' -> `).FindAllSubmatch(log, -1) {
		want = append(want, string(m[1]))
	}
	if len(want) == 0 {
		t.Fatal("Nix copied nothing")
	}

	ev := NewEvaluator().WithEffects(IOEffects{})
	expr, err := parser.ParseString(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ev.Eval(expr); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range ev.copyPathTrace {
		got = append(got, e.SourcePath)
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("copied\n%q\nNix copies\n%q", got, want)
	}
}
