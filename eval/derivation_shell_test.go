package eval_test

import (
	"testing"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/parser"
)

func TestDerivationExposesEnvAttrsAtTopLevel(t *testing.T) {
	src := `let d = builtins.derivation {
	  name = "foo";
	  system = "x86_64-linux";
	  builder = "/bin/bash";
	  shell = "/bin/bash";
	}; in {
	  hasShell = d ? shell;
	  shell = d.shell or "missing";
	  envShell = d.env.shell or "missing";
	}`
	ev := eval.NewEvaluator().WithEffects(eval.IOEffects{})
	expr, err := parser.ParseString(src)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ev.EvalWithBuiltins(expr)
	if err != nil {
		t.Fatal(err)
	}
	fv, err := ev.ForceValue(v)
	if err != nil {
		t.Fatal(err)
	}
	hasShell := fv.Attrs().Get(ev.Intern.Intern("hasShell"))
	shell := fv.Attrs().Get(ev.Intern.Intern("shell"))
	envShell := fv.Attrs().Get(ev.Intern.Intern("envShell"))
	forceBind := func(label string, b *eval.Attr) *eval.Value {
		t.Helper()
		raw := b.Value
		val, err := ev.ForceValue(raw)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		return val
	}
	hs := forceBind("hasShell", hasShell)
	sh := forceBind("shell", shell)
	es := forceBind("envShell", envShell)
	t.Logf("hasShell=%v shell=%q envShell=%q", hs.Bool(), sh.Text(), es.Text())
	if sh.Text() == "missing" || !hs.Bool() {
		t.Fatal("derivation should expose shell at top level like Nix")
	}
}
