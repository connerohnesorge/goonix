// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
)

// cliResult is what a run of a command shows its caller.
type cliResult struct {
	stdout, stderr string
	code           int
}

// runIn runs a program in dir with nothing from the machine's Nix settings.
func runIn(t *testing.T, dir, stdin, bin string, args ...string) cliResult {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = append(oracle.Layout{}.HermeticEnv(), "NIX_PATH=", "PWD="+dir, asCommand+"=1", "GOCOVERDIR="+os.Getenv("GOCOVERDIR"))
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return cliResult{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
}

// evalFixture is a directory with the files that the cases below name.
func evalFixture(t *testing.T) string {
	t.Helper()
	// Nix copies ./src to the store under its name, so only the path of the
	// fixture itself differs between runs.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"default.nix":     `{ x ? 1, ... }@args: { inherit x args; here = ./.; }`,
		"value.nix":       `{ a = 1; b = [ 2 (1 + 2) ]; f = { y, z ? 2, ... }@s: y; g = v: v; }`,
		"one/default.nix": `{ x }: x`,
		"one/which.nix":   `"one"`,
		"two/which.nix":   `"two"`,
		"src/file":        "contents\n",
		"sub/real/f.nix":  `{ here = ./.; }`,
		"bytes.nix":       "\"\\\\ \001\b\f\037\177\303\251\342\200\250<>&/\"",
		"latin1.nix":      "\"\377a\"",
		"syntax.nix":      "{ a = ; }",
		"scoped.nix":      "let zc = zb; zb = zy; zy = [ 1 ]; in builtins.seq zy [ zc zb zy given ]",
		"positions.nix":   positionsNix,
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{"link.nix": "sub/link2.nix", "sub/link2.nix": "../sub/real/f.nix", "linkdir": "one", "deep": "sub/real", "loop.nix": "loop.nix", "dangling": "nothing"} {
		if err := os.Symlink(filepath.FromSlash(target), filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// positionsNix defines attributes and functions in every way there is. --xml
// shows where.
const positionsNix = `let n = "n"; s = { q = 1; };
in {
  a = 1;
  b.c.d = 2;
  b.e = 3;
  ${n} = 4; ${null} = 5;
  ${n + "x"}.deep.${n} = 5;
  "s${n}" = 6;
  "s${n}y".z = 7;
  "lit" = 8;
  "lit2".x = 9;
  p.${n} = 10;
  inherit s;
  inherit (s) q;
  r = rec { a = 1; inherit n; ${n + "z"} = 2; b.c = 3; };
  u = s // { v = 1; };
  let_ = let k = 1; in { inherit k; };
  f1 = x: x; f2 = { a }: a; f3 = a@{ b, ... }: b; f4 = { a }@c: a; f5 = (x: x);
  f6 = x:
    y: x; f7 = (x: y: y) 1;
}
`

// evalCases are arguments that nix-instantiate --eval and goonix eval both
// take. Every one is run with each of them.
var evalCases = [][]string{
	// The names on the left of a pipe are the older ones.
	{"--extra-experimental-features", "pipe-operators", "-E", `rec { r = zz |> (yy: yy); yy = zz; zz = 1; }`},
	{"--extra-experimental-features", "pipe-operators", "-E", `let u = x: zz |> x yy; in rec { yy = zz; zz = 1; }`},
	{"--extra-experimental-features", "pipe-operators", "-E", `let u = x: x yy <| zz; in rec { yy = zz; zz = 1; }`},
	// Which expressions are evaluated.
	{},
	{"value.nix"},
	{"./one"},
	{"one/"},
	{"value.nix", "one", "value.nix"},
	{"-E", "1 + 1"},
	{"-E", "1", "2", "3"},
	{"1", "--expr", "2"},
	{"-"},
	{"-", "value.nix"},
	{"missing.nix"},
	{"syntax.nix"},
	{"value.nix", "syntax.nix", "value.nix"},
	{"-E", "1 +"},
	{"-E", "./src"},
	{"-E", "import ./one/which.nix"},

	// Lookup paths. The first -I wins, and a colon does not separate.
	{"-I", "one", "-I", "two", "-E", "import <which.nix>"},
	{"-I", "two", "-I", "one", "-E", "import <which.nix>"},
	{"-I", "n=two", "<n/which.nix>"},
	{"--include", "n=one", "-E", "<n>"},
	{"-I", "one:two", "-E", "<which.nix>"},
	{"<nothing/here.nix>"},
	{"-Ione", "-E", "import <which.nix>"}, // -I -o -n -e
	{"-I./one", "-E", "import <which.nix>"},
	{"-I", "here=", "-E", "<here>"},
	{"-I", "p=linkdir", "-E", "[ <p> <p/which.nix> (import <p/which.nix>) ]", "--strict"},
	{"-I", "p=linkdir/which.nix", "<p>"},
	{"-I", "p=one/which.nix/", "-E", "<p>"},
	{"-I", "p=missing/../one", "-E", "<p>"},
	{"-I", "p=deep/../one", "-E", "<p>"},
	{"-I", "p=deep", "-E", `__findFile __nixPath "p/../real"`},
	{"-I", "p=deep", "-E", `__findFile __nixPath "p/../one"`},
	{"-I", "p=one", "-E", `__findFile __nixPath "p/which.nix/"`},
	{"-I", "p=one", "-E", `__findFile __nixPath "p/"`},
	{"-I", "p=one", "-E", "<pq>"},
	{"-I", "p=dangling", "-E", "<p>"},
	{"-I", ".", "-E", "<dangling>"},
	{"-I", ".", "-E", "<loop.nix>"},

	// Symlinks. Relative paths start from where a file really is.
	{"link.nix", "-A", "here"},
	{"linkdir"},
	{"linkdir/"},
	{"-E", `import "${toString ./.}/linkdir/"`},
	{"-E", `import "${toString ./.}/linkdir/."`},
	{"-E", `import "${toString ./.}/one/which.nix/"`},
	{"-E", `import "${toString ./.}/deep/../one/which.nix"`},
	{"-E", "import ./loop.nix"},
	{"-E", "(import ./link.nix).here"},
	{"-E", "import ./linkdir/which.nix"},

	// Selecting.
	{"value.nix", "-A", "a", "-A", "b.1"},
	{"value.nix", "--attr", ""},
	{"value.nix", "-A", "a."},
	{"value.nix", "-A", "a..b"},
	{"value.nix", "-A", ".a"},
	{"value.nix", "-A", "nope"},
	{"value.nix", "-A", "a.b"},
	{"value.nix", "-A", "b.7"},
	{"value.nix", "-A", "b.x"},
	{"value.nix", "-A", "b.+1"},
	{"value.nix", "-A", "b.-1"},
	{"value.nix", "-A", "0"},
	{"value.nix", "-A", `"a`},
	{"-E", `{ "a.b".c = 5; }`, "-A", `"a.b".c`},
	{"-E", `{ "1" = 5; }`, "-A", `"1"`},
	{"-E", `{ x ? 2 }: { a = { y ? 3 }: { b = y; }; }`, "-A", "a.b"},
	{"-E", `{ x ? 2 }: { a = { y ? 3 }: y; }`, "-A", "a"},

	// Calling functions.
	{"--arg", "x", "5"},
	{"--arg", "x", "5", "--argstr", "other", "6", "--strict"},
	{"one", "--arg", "x", "./src"},
	{"one", "--arg", "x", "1", "--arg", "x", "2"},
	{"one", "--argstr", "x", "a${b}\"\n"},
	{"one", "--arg", "x", "1 +"},
	{"one", "--arg", "y", "1"},
	{"value.nix", "--arg", "unused", `throw "not evaluated"`},
	{"-E", "{ x }: 1", "--arg", "x", `throw "not evaluated"`},
	{"-E", "{ x, ... }@a: a", "--arg", "x", "1", "--arg", "y", "2", "--strict"},
	{"-E", "{ x }@a: a", "--arg", "x", "1", "--arg", "y", "2", "--strict"},
	{"-E", "{ __functor = self: { x }: x + self.n; n = 1; }", "--arg", "x", "5"},
	{"-E", "x: x", "--arg", "x", "5"},
	{"-E", "x", "--arg", "x", "5"},
	{"-E", "1", "--arg", "x", "undefined"},
	{"--arg", "yy", "1", "--arg", "zz", "1", "-E", "{ yy, zz }: rec { yy = zz; zz = 1; }"},
	{"--argstr", "yy", "a", "--argstr", "xx", "1", "-E", "{ yy, xx }: rec { yy = xx; xx = 1; }"},
	{"--arg", "p", "zz: 1", "--arg", "o", "yy: 1", "-E", "{ p, o }: rec { zz = yy; yy = 1; }"},
	{"--arg", "yy", "zz: 1", "--arg", "yy", "1", "-E", "{ yy }: rec { zz = yy; yy = 1; }"},
	{"--arg", "y", "1 +", "--arg", "y", "1", "-E", "{ y }: y"},
	{"-E", "let a = undefined; in 1"},

	// Flags.
	{"-A", "--arg", "-E", `{ "--arg" = 1; }`},
	{"--", "-E", "1"},
	{"--", "-E1"},
	{"-E", "1", "--", "-EA"},
	{"-E", "--", "-1"},
	{"value.nix", "--", "-A", "a"},
	{"value.nix", "--", "-I", "."},
	{"value.nix", "--", "--"},
	{"one", "--argstr", "x", "-O2"},
	{"one", "--argstr", "x", "-Iab"},
	{"one", "--argstr", "x", "--"},
	{"-A", "-E", "-E", `{ "-E" = 1; }`},
	{"-AE", "a", "{ a = 1; }"},
	{"-EA", "a", "{ a = 1; }"},
	{"-A=a", "-E", `{ "=a" = 1; }`},
	{"--attr=a", "-E", "{ a = 1; }"},
	{"--strict=false", "-E", "1"},
	{"-xml", "-E", "1"},
	{"--E", "1"},

	// Mistakes on the command line.
	{"--no-such-flag"},
	{"--arg", "x"},
	{"value.nix", "-A"},

	// Errors while evaluating.
	{"-E", `throw "message"`},
	{"-E", `abort "message"`},
	{"-E", "assert false; 1"},
	{"-E", "let x = x; in x"},
	{"-E", "1 + true"},
	{"-E", `{ a = throw "deep"; }`},
	{"-E", `{ a = throw "deep"; }`, "--strict"},

	// A set inside itself. With --xml Nix prints without end.
	{"-E", "let x = { a = x; }; in x"},
	{"-E", "let x = { a = x; }; in x", "--strict"},
	{"-E", "let x = [ x ]; in x", "--strict"},
	{"-E", "let x1 = c; c = [ x1 c ]; in [ x1 c c ]", "--strict"},
	{"-E", "rec { type = [ 1 2 3 ]; y1 = [ 0 map ]; map = y1; z1 = [ y1 ]; }", "--strict"},
	{"-E", "rec { x = [ x ]; }", "-A", "x", "--strict"},
	{"-E", "rec { x = [ x ]; }", "-A", "x.0", "--strict"},
	{"-E", "rec { x = [ x ]; }", "-A", "x"},
	{"-E", "let x = { a = [ y ]; }; y = { b = x; c = y; }; in { inherit x y; }", "--strict"},
	{"-E", "let x = { a = x; }; in x", "--json", "--strict"},
	{"-E", "let x = [ x ]; in x", "--json", "--strict"},
}

// printCases are expressions that are printed in every way.
var printCases = []string{
	"null",
	"true",
	"-5",
	"9223372036854775807",
	"0.1", "1.0", "123456789.0", "1.0e10 * 1.0", "1.0e-7", "100000.0", "1.0e15 * 1", "1.0e100 * 1",
	"-0.0", "1.0e308 * 10", "-1.0e308 * 10", "(1.0e308 * 10) - (1.0e308 * 10)",
	`""`,
	`"a\n\t\r\"\\ \${x} $ { $\${"`,
	`"ünïcode 🦆 <a href='x'>&amp;</a>"`,
	`"a${"b"}"`,
	"/nonexistent/path",
	"[ ]", "{ }",
	`[ 1 "a" (1 + 1) null true 1.5 [ ] { } [ 1 ] { a = 1; } ]`,
	`{ a = 1; b = "x"; c = 1 + 1; d = [ ]; e = { }; f = null; g = 1.5; h = [ 1 ]; }`,
	`let x = 1; y = 1 + 1; in { inherit x y; z = x; l = [ x y ]; }`,
	`let x = 1 + 1; in builtins.seq x { inherit x; }`,
	`{ "a b" = 1; "" = 2; "if" = 3; "1a" = 4; a' = 5; a-b = 6; "ü" = 7; B = 8; _c = 9; "\"q\"" = 10; or = 11; }`,
	`{ b.c.d = 1; b.e = 2; }`,
	"x: x",
	"{ }: 1",
	"{ a, b ? 1 }: 1",
	"{ b, a, ... }: 1",
	"args@{ b, a, ... }: 1",
	"{ a }@args: 1",
	"builtins.map",
	"builtins.map (x: x)",
	`{ f = x: x; m = map; p = map (x: x); }`,
	`let l = [ 1 ]; in builtins.seq l [ l { a = l; b = if true then l else l; } l ]`,
	`let l = [ 1 ]; s = { c = l; d = l; }; in builtins.seq s.c s`,
	`let l = map (x: x) [ 1 ]; in builtins.seq l [ l { a = l; } l ]`,
	`with { l = [ 1 ]; }; { a = l; b = l; }`,
	`rec { d = let e = [ 1 ]; in e; u = [ d ]; }`,
	`rec { d = with { e = [ 1 ]; }; e; u = [ d ]; }`,
	`rec { d = { e = [ 1 ]; }.e; u = [ d ]; }`,
	`let f = x: let e = [ x ]; in e; a = f 1; in { r = a; s = [ a ]; }`,
	`let h = [ { } ]; g = { a = 1; }; in rec { dq = (let e = h; in e); rq = g; uq = [ dq (h) h g ]; }`,
	`let s.l = [ 1 ]; in { a = s.l; b = s.l; }`,
	`let f = { l ? [ 1 ] }: { a = l; b = l; }; in f { }`,
	`let p = [ 1 ]; in { a = [ p ] ++ [ p ]; b = builtins.head [ p ]; }`,
	`let l = [ 1 ]; in [ (if true then l else l) l { inherit l; } ]`,
	`let l = [ 1 ]; f = x: x; g = x: [ x x ]; in [ (f l) (f l) (g l) l ]`,
	`let l = [ 1 2 3 ]; in builtins.seq l [ l { a = l; b = if true then l else l; } l ]`,
	`let s = { a = 1; }; l = [ 1 ]; in { a = s; b = s; c = l; d = l; e = [ ]; f = [ ]; g = { }; h = { }; }`,
	`let d = derivation { name = "n"; system = "s"; builder = "b"; }; in d`,
	`let d = derivation { name = "n"; system = "s"; builder = "b"; outputs = [ "lib" "dev" ]; }; in { inherit d; again = d; dev = d.dev; }`,
	`derivation { name = "n"; system = "s"; builder = "b"; __structuredAttrs = true; list = [ 1 ]; }`,
	`{ type = "derivation"; }`,
	`{ type = "derivation"; drvPath = "a"; outPath = "b"; x = 1; }`,
	`{ type = "deriv" + "ation"; drvPath = "a" + "b"; outPath = 5; }`,
	`{ type = 1; a = 2; }`,
	`{ type = throw "no"; a = 1; }`,
	`{ outPath = "o"; a = throw "not looked at"; }`,
	`{ outPath = "o" + "p"; }`,
	`{ __toString = self: "s" + self.x; x = "y"; }`,
	`{ __toString = self: 1; }`,
	`{ __toString = self: ./src; }`,
	`{ __toString = self: /nonexistent; }`,
	`{ __toString = self: { outPath = ./src; }; }`,
	`builtins.getContext (builtins.toJSON { a = { __toString = self: ./src; }; b = ./src; })`,
	`{ a = ""; b = (1); c = ("x"); d = https://example.org/x; e = (([ ])); f = let x = 1; in (x); }`,
	`[ "" (1) https://example.org/x ]`,
	`{ type = "derivation"; drvPath = ""; outPath = "x"; }`,
	`{ b = 1; c = import ./latin1.nix; d = [ 1 ]; }`,
	`{ c = import ./latin1.nix; d = throw "message"; }`,
	`builtins.functionArgs ({ a, b ? 1 }: 1)`,
	`builtins.unsafeGetAttrPos "a" (import ./value.nix)`,
	"derivation",
	"[ __storeDir __langVersion ]",
	"builtins.functionArgs derivation",
	"{ d = derivation; }",
	"builtins.foldl' (a: b: [ a ]) 1 (builtins.genList (x: x) 12000)",
	`{ a = 1; b = throw "message"; c = 2; }`,
	`[ 1 (throw "message") ]`,
	`builtins.listToAttrs [ { name = "a"; value = 1; } ]`,
	`builtins.mapAttrs (n: v: v) { a = 1; } // { b = 2; }`,
	`builtins.fromJSON "{\"a\": [1, 2.5, null, true, {}]}"`,
	`builtins.toFile "f" "x"`,
	`"${builtins.toFile "f" "x"}"`,
	`./src`,
	`{ p = ./src; s = "${./src}"; }`,
	`builtins.unsafeGetAttrPos "a" { a = 1; }`,
	`{ x = import ./value.nix; }`,
	`builtins.removeAttrs { a = 1; b = 2; } [ "b" ]`,
	`builtins.intersectAttrs { a = 1; } { a = 2; b = 3; }`,
	`builtins.tryEval (throw "x")`,
	`builtins.trace "to stderr" 1`,
}

// scopeCases have variables that refer to names around them. Nix binds names in
// the order in which it saw them first, its own names before all others, and
// that shows in what is printed.
var scopeCases = []string{
	`let a = b; b = [ 1 ]; in { inherit a b; }`,
	`let a = b; b = 1; in builtins.seq b { inherit a b; }`,
	`let a = b; b = 1; in builtins.seq b [ a b ]`,
	`let a = b; b = [ 1 ]; in builtins.seq b [ a b ]`,
	`rec { a = b; b = 1; }`,
	`let x = { a = 1; b = [ x.a ]; }; in builtins.seq x.a x`,
	`{ inherit ({ l = [ 1 ]; }) l; }`,
	`let f = l: { a = l; b = l; }; in f [ 1 ]`,
	`let x = 1; in { a = x; b = { c = x; }; }`,
	`rec { x = 1; name = x; }`,
	`rec { pname = name; name = "x"; }`,
	`let x = 1; name = x; in { inherit name; }`,
	`let f = { zz ? 1, name ? zz }: { inherit name; }; in f { }`,
	`let f = { zz ? 1, yy ? zz }: { inherit yy; }; in f { }`,
	`let f = { yy ? zz, zz ? 1 }: { inherit yy; }; in f { }`,
	`let f = { yy ? zz, zz }: { inherit yy zz; }; in f { zz = 1; }`,
	`let f = { yy ? all, ... }@all: { inherit yy all; }; in f { }`,
	`let f = all@{ yy ? all, ... }: { inherit yy all; }; in f { }`,
	`let c = 1; in rec { a = b; b = c; d = b; }`,
	`{ z = 1; r = rec { a = z; z = 2; }; }`,
	`rec { a.b = c; c = 1; }`,
	`rec { a = c; c.d = 1; }`,
	`let f = b: { }; in rec { a = b; b = 1; }`,
	`let q = rec { a = b; b = [ 1 ]; c = a; d = b; }; in q`,
	`[ (rec { a = b; b = 1; }) (rec { b = a; a = 1; }) ]`,
	`let a = b; b = c; c = [ 1 ]; in [ a b c a ]`,
	`rec { a = b; b = { q = 1; }; }`,
	`rec { a = b; b = [ 1 2 3 ]; }`,
	`rec { "a" = b; "b" = 1; }`,
	`rec { map = filter; filter = 1; }`,
	`rec { add = sub; sub = 1; }`,
	`rec { filter = map; map = 1; }`,
	`rec { typeOf = head; head = 1; }`,
	`rec { head = typeOf; typeOf = 1; }`,
	`rec { name = map; map = 1; }`,
	`rec { drv = derivation; derivation = 1; }`,
	`rec { a = b; b = 1; c = 1; d = 1; e = 1; f = 1; g = 1; h = 1; i = 1; j = a; k = b; }`,
	`rec { a.b = z; c = y; a.d = y; y = 1; z = 2; }`,
	`let f = zz > yy; zz = 1; yy = 1; in rec { yy = zz; zz = 1; }`,
	`let f = zz <= yy; zz = 1; yy = 1; in rec { yy = zz; zz = 1; }`,
	`rec { pkgs = x; x = 1; }`,
	`rec { stdenv = strict; strict = 1; }`,
	`rec { fetchurl = fetchTarball; fetchTarball = 1; }`,
	`rec { f = getFlake; getFlake = 1; }`,
	`let a = 0; c = 1; in rec { inherit c; a = c; }`,
	`builtins.scopedImport { given = 1; } ./scoped.nix`,
	`builtins.scopedImport { given = 1; zb = 1; } ./scoped.nix`,
	`let or' = h; h = 1; in (rec { inherit h; or' = h; })`,
}

// evalVariants are the ways to print a value.
var evalVariants = [][]string{
	{}, {"--strict"},
	{"--json"}, {"--json", "--strict"},
	{"--xml"}, {"--xml", "--strict"}, {"--xml", "--no-location"}, {"--xml", "--strict", "--no-location"},
}

func compareEval(t *testing.T, bin, dir string, args []string) {
	t.Helper()
	const stdin = "{ fromStdin = 1; }"
	want := runIn(t, dir, stdin, "nix-instantiate", append([]string{"--eval"}, args...)...)
	got := runIn(t, dir, stdin, bin, append([]string{"eval"}, args...)...)
	if got.stdout != want.stdout || got.code != want.code {
		t.Errorf("%q\ngoonix (exit %d):\n%s\nNix (exit %d):\n%s\ngoonix's stderr: %s\nNix's stderr: %s",
			args, got.code, got.stdout, want.code, want.stdout, got.stderr, want.stderr)
	}
	if (got.stderr == "") != (want.stderr == "") {
		t.Errorf("%q: goonix's stderr is %q, and Nix's %q", args, got.stderr, want.stderr)
	}
}

// goonix eval prints what nix-instantiate --eval prints, and exits with the
// same code.
func TestEvalCommandMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	bin := goonixBinary(t)
	dir := evalFixture(t)
	for _, args := range evalCases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			compareEval(t, bin, dir, args)
		})
	}
}

func TestEvalPrintingMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	bin := goonixBinary(t)
	dir := evalFixture(t)
	for _, variant := range evalVariants {
		for _, expr := range slices.Concat(printCases, scopeCases) {
			t.Run(strings.Join(append(variant[:len(variant):len(variant)], expr), " "), func(t *testing.T) {
				t.Parallel()
				compareEval(t, bin, dir, append([]string{"-E", expr}, variant...))
			})
		}
		// Positions in files have a path, and those in -E do not.
		for _, file := range []string{"value.nix", "default.nix", "bytes.nix", "latin1.nix", "positions.nix"} {
			t.Run(strings.Join(append(variant[:len(variant):len(variant)], file), " "), func(t *testing.T) {
				t.Parallel()
				compareEval(t, bin, dir, append([]string{file}, variant...))
			})
		}
	}
}

// --raw is not in Nix 2.24.9's nix-instantiate. nix eval has it.
func TestEvalRawMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	bin := goonixBinary(t)
	dir := evalFixture(t)
	for _, expr := range append([]string{
		`"no newline"`, `"one\n"`, `[ "a" ]`,
		`{ outPath = { outPath = "o"; }; }`,
	}, printCases...) {
		t.Run(expr, func(t *testing.T) {
			t.Parallel()
			want := runIn(t, dir, "", "nix", "--extra-experimental-features", "nix-command", "eval", "--impure", "--raw", "--expr", expr)
			got := runIn(t, dir, "", bin, "eval", "--raw", "-E", expr)
			if got.stdout != want.stdout || got.code != want.code {
				t.Errorf("goonix %+v, Nix %+v", got, want)
			}
		})
	}
}

// The working directory counts without symlinks, whatever $PWD says.
func TestEvalInLinkedDirectoryMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	dir := evalFixture(t)
	for _, args := range [][]string{
		{"-E", "toString ./."},
		{"f.nix", "-A", "here"},
		{"-I", "here=", "-E", "<here>"},
	} {
		compareEval(t, goonixBinary(t), filepath.Join(dir, "deep"), append([]string{"--xml"}, args...))
	}
}

// Without NIX_PATH the search path is in nix.conf. Channels are always at its end.
func TestDefaultSearchPathMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	bin := goonixBinary(t)
	dir := evalFixture(t)
	home, flake := t.TempDir(), t.TempDir()
	t.Cleanup(func() { _ = exec.Command("chmod", "-R", "u+w", home).Run() }) // the store in it
	for _, file := range []string{
		filepath.Join(home, ".nix-defexpr/channels/mine/default.nix"),
		filepath.Join(home, "xdg/nix/defexpr/channels/other/default.nix"),
		filepath.Join(home, "state/profiles/per-user/root/channels/nixpkgs/default.nix"),
		filepath.Join(flake, "flake.nix"),
	} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(`"a file"`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tarball := filepath.Join(home, "one.tar.gz")
	if out, err := exec.Command("tar", "-C", dir, "-czf", tarball, "one").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	replace := strings.NewReplacer("DIR", dir, "FLAKE", flake, "TARBALL", tarball)
	const list = "builtins.nixPath"
	const which = "import <nixpkgs/which.nix>"
	for _, c := range []struct{ conf, nixPath, expr string }{
		{"", "unset", list},
		{"", "", list},
		{"", "x=y", list},
		{"", "unset", "[ (import <mine>) (import <nixpkgs>) ]"},
		{"nix-path = a=b c", "unset", list},
		{"extra-nix-path = a=b", "unset", list},
		{"nix-path = a=b\nextra-nix-path = c=d", "unset", list},
		{"nix-path = a=b", "", list},
		{"nix-path = a=b", "x=y", list},
		{"use-xdg-base-directories = true", "unset", list},
		{"use-xdg-base-directories = yes", "unset", list},
		{"use-xdg-base-directories = on", "unset", list},
		{"restrict-eval = 1", "", list},
		{"restrict-eval = on\nrestrict-eval = false", "", list},
		{"", "nixpkgs=https://localhost:1/a:x=channel:b:y=flake:c:/d", list},
		{"", "https://localhost/a:b: c d :=e:f=g=h", list},
		{"", "nixpkgs=file://TARBALL", which},
		{"", "nixpkgs=file://TARBALL", "<nixpkgs>"},
		{"", "nixpkgs=file:///missing.tar.gz:nixpkgs=DIR/two", which},
		{"nix-path = nixpkgs=flake:path:FLAKE", "unset", "<nixpkgs>"},
		{"nix-path = nixpkgs=flake:path:FLAKE\nexperimental-features = flakes", "unset", "[ <nixpkgs> (import <nixpkgs/flake.nix>) ]"},
		{"nix-path = nixpkgs=flake:path:FLAKE", "nixpkgs=DIR/one", which},
		{"experimental-features = flakes", "", "builtins ? getFlake"},
	} {
		env := []string{
			"-u", "NIX_PATH", "HOME=" + home, "XDG_STATE_HOME=" + filepath.Join(home, "xdg"),
			"NIX_STATE_DIR=" + filepath.Join(home, "state") + "/", "NIX_CONF_DIR=" + home,
			"NIX_USER_CONF_FILES=", "NIX_REMOTE=" + filepath.Join(home, "root"), "NIX_CONFIG=" + replace.Replace(c.conf),
		}
		if c.nixPath != "unset" {
			env = append(env, "NIX_PATH="+replace.Replace(c.nixPath))
		}
		run := func(cmd ...string) cliResult {
			return runIn(t, dir, "", "env", slices.Concat(env, cmd, []string{"--strict", "-E", c.expr})...)
		}
		got, want := run(bin, "eval"), run("nix-instantiate", "--eval")
		// Nix names a fetched directory by where its store is.
		want.stdout = strings.ReplaceAll(want.stdout, filepath.Join(home, "root"), "")
		if got.stdout != want.stdout || got.code != want.code {
			t.Errorf("%q NIX_PATH=%q %s\n  nix    %q, %d %s\n  goonix %q, %d %s", c.conf, c.nixPath, c.expr,
				want.stdout, want.code, want.stderr, got.stdout, got.code, got.stderr)
		}
	}
}

// Channels in the working directory are not the user's.
func TestNoChannelsWithoutHome(t *testing.T) {
	oracle.RequireNix224(t)
	bin := goonixBinary(t)
	dir := t.TempDir()
	file := filepath.Join(dir, ".nix-defexpr/channels/planted/default.nix")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`"planted"`), 0o644); err != nil {
		t.Fatal(err)
	}
	homes := [][]string{{"-u", "HOME"}, {"HOME="}, {"HOME=/nonexistent"}}
	if os.Geteuid() != 0 {
		homes = append(homes, []string{"HOME=/"}) // root's
	}
	for _, home := range homes {
		for _, expr := range []string{"import <planted>", "builtins.nixPath", "~/x"} {
			run := func(cmd ...string) cliResult {
				return runIn(t, dir, "", "env", slices.Concat(home, cmd, []string{"--strict", "-E", expr})...)
			}
			got, want := run(bin, "eval"), run("nix-instantiate", "--eval")
			if got.stdout != want.stdout || got.code != want.code || strings.Contains(got.stdout, "planted") {
				t.Errorf("%q %s\n  nix    %q, %d %s\n  goonix %q, %d %s", home, expr,
					want.stdout, want.code, want.stderr, got.stdout, got.code, got.stderr)
			}
		}
	}
}

// NIX_PATH comes after -I, and <nix/...> after both.
func TestNixPathMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	bin := goonixBinary(t)
	dir := evalFixture(t)
	for _, c := range []struct {
		nixPath string
		args    []string
	}{
		{"nixpkgs=DIR/one", []string{"-E", "[ <nixpkgs> <nixpkgs/which.nix> (import <nixpkgs/which.nix>) ]"}},
		{"nixpkgs=DIR/one", []string{"-I", "nixpkgs=two", "-E", "import <nixpkgs/which.nix>"}},
		{"nixpkgs=DIR/one", []string{"<nixpkgs/which.nix>"}},
		{"DIR/one:DIR/two", []string{"-E", "import <which.nix>"}},
		{"DIR/missing:nixpkgs=DIR/missing:nixpkgs=DIR/two", []string{"-E", "import <nixpkgs/which.nix>"}},
		{"nixpkgs=DIR/one:DIR/two", []string{"-E", "builtins.nixPath"}},
		{"nixpkgs=DIR/one", []string{"-I", "two", "-I", "x=y", "-E", "builtins.nixPath"}},
		{"nixpkgs=DIR/missing", []string{"-E", "<nixpkgs>"}},
		{"", []string{"-E", "<nixpkgs>"}},
		{"", []string{"-E", "<nix/fetchurl.nix>"}},
		{"nixpkgs=DIR/one", []string{"-E", "<nix/fetchurl.nix>"}},
		{"nix=DIR/one", []string{"-E", "[ <nix/which.nix> <nix/fetchurl.nix> ]"}},
		{"", []string{"-I", "nix=one", "-E", "[ <nix/which.nix> <nix/fetchurl.nix> ]"}},
		{"DIR", []string{"-E", "<nix/fetchurl.nix>"}},
	} {
		args := append([]string{"--strict"}, c.args...)
		env := "NIX_PATH=" + strings.ReplaceAll(c.nixPath, "DIR", dir)
		got := runIn(t, dir, "", "env", append([]string{env, bin, "eval"}, args...)...)
		want := runIn(t, dir, "", "env", append([]string{env, "nix-instantiate", "--eval"}, args...)...)
		if got.stdout != want.stdout || got.code != want.code {
			t.Errorf("%s %v\n  nix    %q, %d\n  goonix %q, %d\n%s", env, c.args, want.stdout, want.code, got.stdout, got.code, got.stderr)
		}
	}
}
