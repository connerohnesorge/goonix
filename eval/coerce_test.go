package eval

import (
	"testing"

	"github.com/connerohnesorge/goonix/parser"
)

func TestCoerceListIncludesEmptyElements(t *testing.T) {
	ev := NewEvaluator()
	list := List(Str("/nix/store/x", parser.Pos{}), Str("", parser.Pos{}))
	sv, err := ev.coerceToString(list, CoerceContext{Mode: CoerceString})
	if err != nil {
		t.Fatal(err)
	}
	if sv.String != "/nix/store/x " {
		t.Fatalf("got %q want trailing space from empty tail element", sv.String)
	}
}

func TestCoerceAttrSetOutPath(t *testing.T) {
	ev := NewEvaluator()
	outPath := StrWithContext("/nix/store/abc-out", []StringContextElem{
		{DrvPath: "/nix/store/abc.drv", Output: "out"},
	}, parser.Pos{})
	attrs := Attrs(false)
	attrs.Attrs.Binds[ev.Intern.Intern("outPath")] = &AttrBinding{Value: outPath}
	sv, err := ev.coerceToString(attrs, CoerceContext{Mode: CoerceString})
	if err != nil {
		t.Fatal(err)
	}
	if sv.String != "/nix/store/abc-out" {
		t.Fatalf("got %q", sv.String)
	}
	if len(sv.Ctx) != 1 || sv.Ctx[0].DrvPath == "" {
		t.Fatalf("ctx %v", sv.Ctx)
	}
}

func TestCoerceAttrSetWithoutOutPathErrors(t *testing.T) {
	ev := NewEvaluator()
	attrs := Attrs(false)
	attrs.Attrs.Binds[ev.Intern.Intern("x")] = &AttrBinding{Value: Int(1)}
	_, err := ev.coerceToString(attrs, CoerceContext{Mode: CoerceString})
	if err == nil {
		t.Fatal("expected error")
	}
}
