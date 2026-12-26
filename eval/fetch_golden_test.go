// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

var updateNix = flag.Bool("update-nix", false, "write the results in testdata/fetch and testdata/store from the output of Nix 2.24.9")

// fetchCase is one fetcher call. In expr, @ROOT@ is the directory that holds
// the fixtures and @HTTP@ is the address of the test's server.
type fetchCase struct{ name, expr string }

// anyError marks the cases where only the failure counts: the message is the
// one of a library or prints a value.
var anyError = map[string]bool{"fetchTarball cut.tar.gz": true, "fetchTarball cut.tar": true, "fetchurl list": true,
	"fetchurl mislabelled": true, "fetchurl unknown Content-Encoding": true,
}

// fetchGolden is what Nix 2.24.9 returned for one case: the attributes of the
// result as JSON, or the message of its error.
type fetchGolden struct {
	Value string `json:"value,omitempty"`
	Error string `json:"error,omitempty"`
}

// storePathPrefix is what Nix says before the reason that a name is wrong.
// goonix finds that out before it fetches the tree that the path is made from.
var storePathPrefix = regexp.MustCompile(`^path '[^']*' is not a valid store path: `)

var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;]*m")

// nixErrorMessage is the message of the error that ended a Nix run, without
// the trace printed before it.
func nixErrorMessage(stderr string) string {
	stderr = ansiEscape.ReplaceAllString(stderr, "")
	if i := strings.LastIndex(stderr, "error: "); i >= 0 {
		stderr = stderr[i+len("error: "):]
	}
	return storePathPrefix.ReplaceAllString(trimLines(stderr), "")
}

// trimLines removes the indentation and empty lines, which say where in a
// trace a message was printed.
func trimLines(s string) string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "at «") {
			break // the place in the expression
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// runFetchCases is runNixCases for calls of the fetchers. It compares the
// attributes of their results.
func runFetchCases(t *testing.T, file string, names map[string]string, cases []fetchCase) {
	t.Helper()
	var shown []fetchCase
	for _, c := range cases {
		// A set with an outPath converts to JSON as that path alone, so the
		// path gets another name.
		c.expr = `let r = ` + c.expr + `; in builtins.toJSON (if builtins.isAttrs r then builtins.removeAttrs r [ "outPath" ] // { path = r.outPath; } else { path = r; })`
		shown = append(shown, c)
	}
	runNixCases(t, "fetch/"+file, names, shown)
}

// runNixCases evaluates every case, a string, with goonix and compares the
// result with the one in testdata/<file>. Where Nix 2.24.9 is installed, the file itself is
// compared with what Nix returns now, or written by it with -update-nix.
// names holds the values of the placeholders.
func runNixCases(t *testing.T, file string, names map[string]string, cases []fetchCase) {
	t.Helper()
	path := filepath.Join(testutil.ModuleRoot(t), "testdata", filepath.FromSlash(file))
	golden := map[string]fetchGolden{}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &golden); err != nil {
			t.Fatal(err)
		}
	} else if !*updateNix {
		t.Fatal(err)
	}
	fill := func(s string) string {
		for name, value := range names {
			s = strings.ReplaceAll(s, name, value)
		}
		return s
	}
	unfill := func(s string) string {
		for name, value := range names {
			s = strings.ReplaceAll(s, value, name)
		}
		return s
	}
	version, _ := exec.Command("nix-instantiate", "--version").CombinedOutput()
	haveNix := strings.Contains(string(version), oracle.NixVersion)
	if !haveNix && os.Getenv("GOONIX_REQUIRE_NIX_224") == "1" {
		t.Fatalf("Nix %s is required, found %q", oracle.NixVersion, version)
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if seen[c.name] {
			t.Fatalf("two cases are named %q", c.name)
		}
		seen[c.name] = true
		expr := fill(c.expr)
		t.Run(c.name, func(t *testing.T) {
			// What Nix returns can depend on what it fetched before.
			t.Setenv("XDG_CACHE_HOME", t.TempDir())
			if haveNix {
				var got fetchGolden
				if v, err := oracle.MustLayout(t).EvalExprAllowError(t, expr); err != nil {
					got.Error = unfill(nixErrorMessage(err.Error()))
				} else {
					got.Value = v
				}
				if *updateNix {
					golden[c.name] = got
				} else if got != golden[c.name] {
					t.Fatalf("%s is out of date\nfile %+v\nnix  %+v", file, golden[c.name], got)
				}
			}
			want, ok := golden[c.name]
			if !ok {
				t.Fatalf("no result of Nix in %s", file)
			}
			got, err := evalPkgsExprStringAllowError(t, expr)
			switch {
			case want.Error != "" && err == nil:
				t.Fatalf("nix failed: %s\ngot %s", want.Error, got)
			case want.Error != "":
				if !anyError[c.name] && !strings.Contains(trimLines(unfill(err.Error())), want.Error) {
					t.Fatalf("nix failed: %s\ngot %s", want.Error, unfill(err.Error()))
				}
			case err != nil:
				t.Fatalf("%s\nwant %s", err, want.Value)
			case got != want.Value:
				t.Fatalf("got  %s\nwant %s", got, want.Value)
			}
		})
	}
	if *updateNix {
		for name := range golden {
			if !seen[name] {
				delete(golden, name)
			}
		}
		data, err := json.MarshalIndent(golden, "", "\t")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
