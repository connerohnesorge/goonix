// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"github.com/connerohnesorge/goonix/parser"
)

// equalValues is Nix's ==.
func (ev *Evaluator) equalValues(a, b *Value) (bool, error) {
	a, err := ev.forceValue(a)
	if err != nil {
		return false, err
	}
	if b, err = ev.forceValue(b); err != nil {
		return false, err
	}
	switch {
	case a.Kind == VKInt && b.Kind == VKFloat:
		return float64(a.Int()) == b.Float(), nil
	case a.Kind == VKFloat && b.Kind == VKInt:
		return a.Float() == float64(b.Int()), nil
	case a.Kind != b.Kind:
		return false, nil
	}
	switch a.Kind {
	case VKNull:
		return true, nil
	case VKBool:
		return a.Bool() == b.Bool(), nil
	case VKInt:
		return a.Int() == b.Int(), nil
	case VKFloat:
		return a.Float() == b.Float(), nil
	case VKString:
		return a.Text() == b.Text(), nil
	case VKPath:
		return a.Path() == b.Path(), nil
	case VKList:
		if len(a.List()) != len(b.List()) {
			return false, nil
		}
		for i := range a.List() {
			if eq, err := ev.equalElems(a.List()[i], b.List()[i]); err != nil || !eq {
				return false, err
			}
		}
		return true, nil
	case VKAttrs:
		outA, outB, err := ev.derivationOutPaths(a, b)
		if err != nil {
			return false, err
		}
		if outA != nil {
			return ev.equalElems(outA, outB)
		}
		if a.Attrs().Len() != b.Attrs().Len() {
			return false, nil
		}
		// The first name that differs ends it, before the values after it.
		attrsB := b.Attrs().All()
		for i, x := range a.Attrs().All() {
			y := attrsB[i]
			if x.Sym != y.Sym {
				return false, nil
			}
			if eq, err := ev.equalElems(x.Value, y.Value); err != nil || !eq {
				return false, err
			}
		}
		return true, nil
	}
	return false, nil // functions
}

// equalElems compares two elements or attributes. If they are the same value in
// memory they are equal, even if it is a function or fails when looked into.
func (ev *Evaluator) equalElems(a, b *Value) (bool, error) {
	if err := ev.nest(); err != nil {
		return false, err
	}
	defer ev.unnest()
	a, err := ev.forceValue(a)
	if err != nil {
		return false, err
	}
	if b, err = ev.forceValue(b); err != nil {
		return false, err
	}
	if a == b {
		return true, nil
	}
	return ev.equalValues(a, b)
}

// derivationOutPaths gives the outPath of a and b if both are derivations that
// have one, which is all that Nix compares then.
func (ev *Evaluator) derivationOutPaths(a, b *Value) (outA, outB *Value, err error) {
	for _, v := range []*Value{a, b} {
		if isDrv, err := ev.isDerivationType(v); err != nil || !isDrv {
			return nil, nil, err
		}
	}
	out := ev.Intern.Intern("outPath")
	if x, y := a.Attrs().Get(out), b.Attrs().Get(out); x != nil && y != nil {
		return x.Value, y.Value, nil
	}
	return nil, nil, nil
}

// isDerivationType is Nix's isDerivation: the set has a type attribute that
// evaluates to the string "derivation".
func (ev *Evaluator) isDerivationType(v *Value) (bool, error) {
	t, ok, err := attrValue(ev, v, "type")
	return ok && err == nil && t.Kind == VKString && t.Text() == "derivation", err
}

// assertionError is the error of an assertion that failed. For a == b it says
// what differs.
func (ev *Evaluator) assertionError(a *parser.Assert, env *Env) error {
	if eq, ok := a.Cond.(*parser.BinaryOp); ok && eq.Op == "==" {
		l, r, err := ev.evalOperands(eq, env)
		if err == nil {
			err = ev.assertEqual(l, r, eq.P)
		}
		if err != nil {
			return err
		}
	}
	return thrownErr(a.P, "assertion '%s' failed", parser.Print(a.Cond))
}

// assertEqual fails if a == b is false, and says why.
func (ev *Evaluator) assertEqual(a, b *Value, pos parser.Pos) error {
	a, err := ev.forceValue(a)
	if err != nil {
		return err
	}
	if b, err = ev.forceValue(b); err != nil {
		return err
	}
	isNumber := func(v *Value) bool { return v.Kind == VKInt || v.Kind == VKFloat }
	differ := func(format string) error {
		return thrownErr(pos, format, ev.errorPrint(a), ev.errorPrint(b))
	}
	switch {
	case isNumber(a) && isNumber(b):
		if eq, err := ev.equalValues(a, b); err != nil || eq {
			return err
		}
		return thrownErr(pos, "%s with value '%s' is not equal to %s with value '%s'",
			nixShowType(a), ev.errorPrint(a), nixShowType(b), ev.errorPrint(b))
	case !sameType(a, b):
		return thrownErr(pos, "%s of value '%s' is not equal to %s of value '%s'",
			nixShowType(a), ev.errorPrint(a), nixShowType(b), ev.errorPrint(b))
	}
	switch a.Kind {
	case VKNull:
		return nil
	case VKBool:
		if a.Bool() != b.Bool() {
			return differ("boolean '%s' is not equal to boolean '%s'")
		}
		return nil
	case VKString:
		if a.Text() != b.Text() {
			return differ("string '%s' is not equal to string '%s'")
		}
		return nil
	case VKPath:
		if a.Path() != b.Path() {
			return differ("path '%s' is not equal to path '%s'")
		}
		return nil
	case VKList:
		if len(a.List()) != len(b.List()) {
			return thrownErr(pos, "list of size '%d' is not equal to list of size '%d', left hand side is '%s', right hand side is '%s'",
				len(a.List()), len(b.List()), ev.errorPrint(a), ev.errorPrint(b))
		}
		for i := range a.List() {
			if err := ev.assertEqualElems(a.List()[i], b.List()[i], pos); err != nil {
				return err
			}
		}
		return nil
	case VKAttrs:
		outA, outB, err := ev.derivationOutPaths(a, b)
		if err != nil {
			return err
		}
		if outA != nil {
			return ev.assertEqualElems(outA, outB, pos)
		}
		if a.Attrs().Len() != b.Attrs().Len() {
			return differ("attribute names of attribute set '%s' differs from attribute set '%s'")
		}
		attrsB := b.Attrs().All()
		for i, x := range a.Attrs().All() {
			y := attrsB[i]
			if x.Sym != y.Sym {
				if !b.Attrs().Has(x.Sym) {
					return thrownErr(pos, "attribute name '%s' is contained in '%s', but not in '%s'",
						parser.QuoteAttrName(ev.Intern.Lookup(x.Sym)), ev.errorPrint(a), ev.errorPrint(b))
				}
				return thrownErr(pos, "attribute name '%s' is missing in '%s', but is contained in '%s'",
					parser.QuoteAttrName(ev.Intern.Lookup(y.Sym)), ev.errorPrint(a), ev.errorPrint(b))
			}
			if err := ev.assertEqualElems(x.Value, y.Value, pos); err != nil {
				return err
			}
		}
		return nil
	}
	return thrownErr(pos, "distinct functions and immediate comparisons of identical functions compare as unequal")
}

// assertEqualElems is to assertEqual what equalElems is to equalValues.
func (ev *Evaluator) assertEqualElems(a, b *Value, pos parser.Pos) error {
	a, err := ev.forceValue(a)
	if err != nil {
		return err
	}
	if b, err = ev.forceValue(b); err != nil {
		return err
	}
	if a == b {
		return nil
	}
	return ev.assertEqual(a, b, pos)
}

// sameType reports whether typeOf gives the same for a and b.
func sameType(a, b *Value) bool { return typeName(a) == typeName(b) }

// compareValues is Nix's <, on evaluated values: numbers, strings and paths by
// their bytes, and lists by their first elements that differ.
func (ev *Evaluator) compareValues(a, b *Value, pos parser.Pos) (bool, error) {
	switch {
	case a.Kind == VKFloat && b.Kind == VKInt:
		return a.Float() < float64(b.Int()), nil
	case a.Kind == VKInt && b.Kind == VKFloat:
		return float64(a.Int()) < b.Float(), nil
	case !sameType(a, b):
		return false, evalErr(pos, "cannot compare %s with %s", nixShowType(a), nixShowType(b))
	}
	switch a.Kind {
	case VKInt:
		return a.Int() < b.Int(), nil
	case VKFloat:
		return a.Float() < b.Float(), nil
	case VKString:
		return a.Text() < b.Text(), nil
	case VKPath:
		return plainPath(a.Path()) < plainPath(b.Path()), nil
	case VKList:
		for i := 0; ; i++ {
			if i == len(b.List()) {
				return false, nil
			}
			if i == len(a.List()) {
				return true, nil
			}
			eq, err := ev.equalElems(a.List()[i], b.List()[i])
			if err != nil {
				return false, err
			}
			if eq {
				continue
			}
			x, err := ev.forceValue(a.List()[i])
			if err != nil {
				return false, err
			}
			y, err := ev.forceValue(b.List()[i])
			if err != nil {
				return false, err
			}
			return ev.compareValues(x, y, pos)
		}
	}
	return false, evalErr(pos, "cannot compare %s with %s; values of that type are incomparable", nixShowType(a), nixShowType(b))
}
