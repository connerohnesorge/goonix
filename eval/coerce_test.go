package eval

import (
	"testing"
)

func TestCoerceListIncludesEmptyElements(t *testing.T) {
	ev := NewEvaluator()
	list := List(Str("/nix/store/x", 0), Str("", 0))
	sv, err := ev.coerceToString(list, CoerceContext{Mode: CoerceString})
	if err != nil {
		t.Fatal(err)
	}
	if sv.Text() != "/nix/store/x " {
		t.Fatalf("got %q want trailing space from empty tail element", sv.Text())
	}
}

func TestCoerceAttrSetOutPath(t *testing.T) {
	ev := NewEvaluator()
	outPath := StrWithContext("/nix/store/abc-out", []StringContextElem{
		{DrvPath: "/nix/store/abc.drv", Output: "out"},
	}, 0)
	attrs := Attrs(&AttrSet{})
	attrs.Attrs().put(Attr{Sym: ev.Intern.Intern("outPath"), Value: outPath})
	sv, err := ev.coerceToString(attrs, CoerceContext{Mode: CoerceString})
	if err != nil {
		t.Fatal(err)
	}
	if sv.Text() != "/nix/store/abc-out" {
		t.Fatalf("got %q", sv.Text())
	}
	if len(sv.Ctx()) != 1 || sv.Ctx()[0].DrvPath == "" {
		t.Fatalf("ctx %v", sv.Ctx())
	}
}

func TestCoerceAttrSetWithoutOutPathErrors(t *testing.T) {
	ev := NewEvaluator()
	attrs := Attrs(&AttrSet{})
	attrs.Attrs().put(Attr{Sym: ev.Intern.Intern("x"), Value: Int(1)})
	_, err := ev.coerceToString(attrs, CoerceContext{Mode: CoerceString})
	if err == nil {
		t.Fatal("expected error")
	}
}
