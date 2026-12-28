// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/parser"
)

// The parser neither panics nor hangs. With GOONIX_FUZZ_NIX=1 it also has to
// agree with nix-instantiate --parse, both on what is an error and on what is
// printed, which takes a process for each input.
func FuzzParse(f *testing.F) {
	files, err := filepath.Glob("../../testdata/lang/*.nix")
	if err != nil {
		f.Fatal(err)
	}
	for _, p := range files {
		src, err := os.ReadFile(p)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(string(src))
	}
	for _, s := range []string{
		`{ a, b ? 1, ... }@x: with x; assert a != b; rec { inherit (a) c "d"; e.f.${b} = ./g + <h/i> + ~/j; }`,
		`let x = 1; in if x < 2 && !(x >= 3) -> x == -1 || a ? b.c or d then [ 1.5e3 .5 http://a.b/c ] else a // b ++ c`,
		"''\n  a ${b}\n    ''${c} ''\\n '''\n''",
		`"\${a} $${b} \n${"c"}"`,
		`let g = 1; b = c: c; h = { inherit (b) c; ${"d"} = -1.5; "e${b g}" = !b ? c.${"f"}; }; in assert g != b; [ ./g/${h}.x ~/${g}/y <h/i> ]`,
		`let { a = 1; body = a - 1 * 2 / 3 >= 4 || a <= 5 && a > 6; }`,
	} {
		f.Add(s)
	}
	againstNix := os.Getenv("GOONIX_FUZZ_NIX") != ""
	ev := eval.NewEvaluator().WithExperimental("flakes")
	f.Fuzz(func(t *testing.T, src string) {
		e, err := parser.ParseString(src)
		if err == nil {
			err = ev.CheckVars(e)
		}
		got := ""
		if err == nil {
			got = parser.Print(e)
		}
		if !againstNix {
			return
		}
		cmd := exec.Command("nix-instantiate", "--extra-experimental-features", "flakes", "--parse", "-")
		cmd.Stdin = strings.NewReader(src)
		out, nixErr := cmd.Output()
		want := strings.TrimSuffix(string(out), "\n")
		if (err == nil) != (nixErr == nil) || nixErr == nil && got != want {
			t.Fatalf("%q\nnix    %q (%v)\ngoonix %q (%v)", src, want, nixErr, got, err)
		}
	})
}
