package eval_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/parser"
)

// TestPrintValueMatchesNix compares how values are printed, with everything in
// them evaluated and without.
func TestPrintValueMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	for _, src := range []string{
		`[ ]`, `{ }`, `[ 1 1.0 (-0.5) 1.5e300 0.1 100000000.0 true null "a\n\${b}$c\"" /a/b ]`,
		`{ a = 1; "b c" = 2; "" = 3; "if" = 4; or = 5; a-b' = 6; "1a" = 7; "\${" = 8; }`,
		`[ (1 + 1) (x: x) map (map 1) derivation ({ a }: a) builtins.true ]`,
		`{ a = 1 + 1; b = [ (1 + 1) ]; c = { d = 1 + 1; }; e = x: x; }`,
		`rec { a = b; b = { c = 1; }; d = a; }`,
		`let x = { a = x; }; in x`,
		`let x = [ x 1 ]; in x`,
		`let x = { a = 1; }; in [ x x { inherit x; } ]`,
		`let x = [ 1 ]; in [ x x ]`,
		`let x = { a = [ y ]; }; y = { b = x; c = y; }; in { inherit x y; }`,
		`builtins.deepSeq (let x = { a = x; b = [ x ]; }; in x) 1`,
		`derivation { name = "a"; system = "b"; builder = "c"; }`,
		`{ type = "derivation"; drvPath = "/a"; }`,
		`map (x: x + 1) [ 1 2 ]`,
		`{ __functor = self: x: x; }`,
		`let x = x; in { a = x; }`,
		`let x = y; y = x; in [ x ]`,
		`rec { a = b; b = a; }`,
		`let x = [ 1 2 3 ]; in [ x (x ++ [ ]) ([ ] ++ x) (builtins.concatLists [ x [ ] ]) (builtins.filter (y: true) x) ]`,
		`let x = [ 1 2 3 ]; in [ x (builtins.concatLists [ [ ] x [ ] x ]) (x ++ x) ]`,
		`let x = [ 1 2 ]; in [ x (x ++ [ ]) ]`,
		`{ m = __nixVersion; }`,
		`(derivation { name = "a"; system = "b"; builder = "c"; }).all`,
		`[ "" (1) https://example.org/x ]`,
		`{ a = ""; b = (1); c = ("x"); d = https://example.org/x; e = (([ ])); f = let x = 1; in (x); }`,
		`[ (throw "a") ]`,
		`{ b = throw "b"; }`,
		`let a = b; b = c; c = 1; in [ a b c ]`,
		`let a = 1; b = a; in [ a b ]`,
		`rec { a = b; b = 1; }`,
		`let inherit (s) a; s = { a = 1; }; in [ a ]`,
		`({ a ? 1, b ? a, c ? null }: [ a b c ]) { }`,
		`with { a = 1; }; [ a ]`,
	} {
		for _, strict := range []bool{false, true} {
			args := []string{"--eval", "-E", src}
			if strict {
				args = append(args, "--strict")
			}
			out, nixErr := exec.Command("nix-instantiate", args...).Output()
			got, err := printValue(src, strict)
			if (err == nil) != (nixErr == nil) || got != strings.TrimSuffix(string(out), "\n") {
				t.Errorf("%s (strict %v)\nnix    %s (%v)\ngoonix %s (%v)", src, strict, out, nixErr, got, err)
			}
		}
	}
}

func printValue(src string, strict bool) (string, error) {
	expr, err := parser.ParseString(src)
	if err != nil {
		return "", err
	}
	ev := eval.NewEvaluator()
	v, err := ev.Eval(expr)
	if err == nil && strict {
		err = ev.ForceDeep(v)
	}
	if err != nil {
		return "", err
	}
	return ev.PrintValue(v)
}
