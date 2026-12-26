package eval_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
)

func TestBuiltinNamesMatchNix224(t *testing.T) {
	oracle.RequireNix224(t)
	lay := oracle.MustLayout(t)
	expr := `builtins.concatStringsSep "," (builtins.sort (a: b: a < b) (builtins.attrNames builtins))`
	wantRaw := lay.EvalRaw(t, expr)
	gotRaw := evalPkgsExprString(t, expr)
	if wantRaw != gotRaw {
		t.Fatalf("builtins attrNames mismatch\nnix=%q\ngo=%q", wantRaw, gotRaw)
	}
}

// Every builtin of Nix is called in testdata/expressions, or in the test that is
// named here.
func TestEveryBuiltinIsCompared(t *testing.T) {
	elsewhere := map[string]string{
		"derivation":       "testdata/expressions/derivations.nix",
		"fetchGit":         "fetch_git_test.go",
		"fetchMercurial":   "fetch_hg_test.go",
		"fetchTarball":     "fetch_url_test.go",
		"fetchurl":         "fetch_url_test.go",
		"flakeRefToString": "flake_feature_oracle_test.go",
		"getFlake":         "get_flake_oracle_test.go",
		"parseFlakeRef":    "flake_feature_oracle_test.go",
	}
	files, err := filepath.Glob("testdata/expressions/*.nix")
	if err != nil || len(files) == 0 {
		t.Fatal("no expressions", err)
	}
	read := func(file string) string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var all strings.Builder
	for _, f := range files {
		all.WriteString(read(f))
	}
	names := strings.Split(evalPkgsExprString(t, `builtins.concatStringsSep "," (builtins.attrNames builtins)`), ",")
	if len(names) < 100 {
		t.Fatalf("only %d builtins", len(names))
	}
	for _, name := range names {
		text, called := all.String(), regexp.MustCompile(`(builtins\.|\b__)`+regexp.QuoteMeta(name)+`([^a-zA-Z0-9']|$)`)
		if file, ok := elsewhere[name]; ok {
			text, called = read(file), regexp.MustCompile(`\b`+name+`\b`)
		}
		if !called.MatchString(text) {
			t.Errorf("no test compares %s with Nix", name)
		}
	}
}
