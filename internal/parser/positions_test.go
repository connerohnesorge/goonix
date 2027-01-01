// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/parser"
)

// Errors name the line and column that Nix names, wherever they are in the
// file: around the end of the tokens that the lexer makes at a time, and after
// each kind of line ending.
func TestErrorPositionsMatchNix(t *testing.T) {
	oracle.RequireNix224(t)
	dir := t.TempDir()
	// Nix shows the source after the place of the error.
	place := regexp.MustCompile(`(?s)error: (.*?)\n +at ([^\n]*):\n`)
	bad := []string{
		"{ a = 1;NL  a = 2; }",
		"{ a.b = 1;NL a.b.c = 2; }",
		"{ a = { b = 1; };NL a = { c = 1;NL b = 2; }; }",
		"{ inherit a;NL inherit (x) a; }",
		"{ a, b,NL a }: a",
		"[ 1NL ; ]",
		`"aNLb${NL;}"`,
		"''aNL  b${;}''",
		"/* cNL */ ./aNL/",
		"{ a = 1;NL",
	}
	// Each padding element is three tokens, and 170 of them nearly a chunk.
	for i, n := range []int{0, 168, 169, 170, 171, 340, 341, 342} {
		for j, nl := range []string{"\n", "\r\n", "\r"} {
			for k, src := range bad {
				file := filepath.Join(dir, fmt.Sprintf("%d-%d-%d.nix", i, j, k))
				src = "[" + strings.Repeat(" (x)NL", n) + strings.Repeat(" y", k%3) + " (" + src + ") ]"
				if err := os.WriteFile(file, []byte(strings.ReplaceAll(src, "NL", nl)), 0o644); err != nil {
					t.Fatal(err)
				}
				out, err := exec.Command("nix-instantiate", "--parse", file).CombinedOutput()
				m := place.FindSubmatch(out)
				if err == nil || m == nil {
					t.Fatalf("nix-instantiate --parse %s: %v\n%s", file, err, out)
				}
				want := fmt.Sprintf("%s: %s", m[2], m[1])
				_, err = parser.ParseFile(file)
				if err == nil || err.Error() != want {
					t.Errorf("%q after %d elements\n  nix    %s\n  goonix %v", bad[k], n, want, err)
				}
			}
		}
	}
}
