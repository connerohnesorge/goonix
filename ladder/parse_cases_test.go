package ladder_test

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/parser"
)

var ansiColor = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// TestParseCasesMatchNix gives small and broken expressions to
// nix-instantiate --parse. The output has to be the same, and so does the
// error message.
func TestParseCasesMatchNix(t *testing.T) {
	oracle.RequireNix224(t)
	ev := eval.NewEvaluator()
	for _, src := range []string{
		// Paths and URLs.
		`a: [ ./a/${a}.x ./a/${a}b/${a} ~/${a}/y a/b${a} /${a} <h/i> /a/../b ./. http://a.b/c?d=e x:x ]`,
		`a: a/b//c`, `./a/`, `~/`, `<a/>`, `a/b${"c"}//`, `a:b/${1}`,
		// Strings.
		`a: "$ $$ $${a} \${a} $a ${a}$" + ''$ $$ $${a} ''${a} ''\${a} '''${a}''`,
		"''\n  a\r\n    b\r  c\n ''", "\"a\r\nb\rc\"", "''\n\t a\n  b''", `"${"a"}"`, `''${"a"}''`, `''''`,
		`"a`, `''a`, `"${a"`, "\"a\x00b\"", "1 \x00 2",
		// Numbers.
		`[ 007 1.5 .5 1. 1.e5 1.5e-3 00.5 1e3 ]`, `9223372036854775808`, `1.0e400`, `-9223372036854775808`,
		// Operators.
		`a: a ? b ? c.d`, `a: -a ? b + !a`, `a: a -> a -> a || a && a == a`, `1 < 2 < 3`, `1 == 2 != 3`,
		`a: a ++ a ++ a // a // a`, `a: a - a - -a * a / a`, `a: !a.b or a a`, `a: a or`, `a: a.b or a.c or a`,
		// Sets and let.
		`let { a = 1; body = a; }`, `rec { a.b = 1; a.c = 2; "a".d = 3; }`, `{ a = { b = 1; }; a.c = 2; }`,
		`{ a.b = 1; a.b = 2; }`, `{ a = 1; a.b = 2; }`, `{ "a b"."${1}".c = 1; "a b" = 2; }`, `{ inherit ({ }) a "b c" "b c"; }`,
		`let ${"a"} = 1; in a`, `let ${a} = 1; in 1`, `let a = 1; ${a}.b = 2; in ]`, `{ inherit ${"a"}; }`, `{ inherit ({ }) ${1}; }`,
		`a: { ${"b"} = 1; ${a} = 2; ${null} = 3; "${a}" = 4; "x${a}" = 5; "" = 6; }`,
		`{ or = 1; inherit ({ }) or; }`, `{ or = 1; }.or`,
		// Functions.
		`{ a, b ? a, ... }@c: c`, `c@{ a, }: a`, `{ a, a }: 1`, `{ a }@a: 1`, `{ ..., a }: 1`, `{ }: { }`, `{ a ? 1 b }: a`,
		// Variables are checked while parsing.
		`a`, `with a; b`, `with { }; b`, `rec { a = b; }`, `{ a = 1; b = a; }`, `{ a ? b, b }: c`, `builtins.a __add map foo`,
		`__curPos`, `let a = 1; in { inherit a b; }`,
		// Tokens out of place, and which error comes first.
		`{ a = 1 }`, `[ 1`, `(1`, `if 1 then 2`, `assert 1`, `let a = 1;`, `a: b: @`, `1 1 |> 2`, `/* a`, `1 # a`, `%`, `)`, ``,
		`{ a, a }: ./b/`, `a ./b/`,
	} {
		cmd := exec.Command("nix-instantiate", "--parse", "-")
		cmd.Stdin = strings.NewReader(src)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		want := strings.TrimSuffix(string(out), "\n")
		if err != nil {
			first, _, _ := strings.Cut(ansiColor.ReplaceAllString(stderr.String(), ""), "\n")
			want = strings.TrimSpace(first)
		}
		expr, err := parser.ParseString(src)
		if err == nil {
			err = ev.CheckVars(expr)
		}
		var got string
		if err != nil {
			got = "error: " + errorPos.ReplaceAllString(err.Error(), "")
			got = strings.ReplaceAll(got, "«string»", "«stdin»")
		} else {
			got = parser.Print(expr)
		}
		if got != want {
			t.Errorf("%q\nnix    %q\ngoonix %q", src, want, got)
		}
	}
}

// TestParseDepthMatchesNix nests expressions well within what Nix allows, and
// well past it.
func TestParseDepthMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	for _, c := range []struct{ open, middle, end string }{
		{"(", "1", ")"}, {"[", "", "]"}, {"{a=", "1", ";}"}, {`"${`, "1", `}"`}, {"a:", "1", ""}, {"!", "1", ""},
		{`./a/${"b"}c${`, "1", "}"}, {"1+(", "1", ")"}, {"if 1 then 1 else ", "1", ""}, {"let a=", "1", ";in 1"},
	} {
		for _, n := range []int{1000, 20000} {
			src := strings.Repeat(c.open, n) + c.middle + strings.Repeat(c.end, n)
			cmd := exec.Command("nix-instantiate", "--parse", "-")
			cmd.Stdin = strings.NewReader(src)
			out, nixErr := cmd.Output()
			got := ""
			expr, err := parser.ParseString(src)
			if err == nil {
				got = parser.Print(expr) + "\n"
			}
			if (err == nil) != (nixErr == nil) || got != string(out) {
				t.Errorf("%d times %s: nix %v, goonix %v, same output: %v", n, c.open, nixErr, err, got == string(out))
			}
		}
	}
}
