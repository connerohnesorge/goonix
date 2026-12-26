// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
)

// PrintValue prints v like nix-instantiate --eval (Nix's printAmbiguous). It
// evaluates nothing: what is not evaluated yet is <CODE>. A set or list that
// was printed before is «repeated», so a cyclic value ends.
func (ev *Evaluator) PrintValue(v *Value) string {
	p := valuePrinter{ev: ev, seen: map[any]bool{}}
	p.print(v)
	return p.out.String()
}

type valuePrinter struct {
	ev   *Evaluator
	out  strings.Builder
	seen map[any]bool
}

// repeated reports whether key was printed before, and records it.
func (p *valuePrinter) repeated(key any) bool {
	if p.seen[key] {
		p.out.WriteString("«repeated»")
		return true
	}
	p.seen[key] = true
	return false
}

// listKey identifies a list by where its elements are.
type listKey struct {
	first **Value
	len   int
}

func (p *valuePrinter) print(v *Value) {
	cell := p.ev.cellOf(v)
	v = p.ev.peekValue(v)
	if v == nil {
		if t, ok := cell.(*Thunk); ok && t.locked {
			p.out.WriteString("«potential infinite recursion»")
		} else {
			p.out.WriteString("<CODE>")
		}
		return
	}
	switch v.Kind {
	case VKNull:
		p.out.WriteString("null")
	case VKBool:
		p.out.WriteString(strconv.FormatBool(v.Bool))
	case VKInt:
		p.out.WriteString(strconv.FormatInt(v.Int, 10))
	case VKFloat:
		p.out.WriteString(floatText(v.Float))
	case VKString:
		p.out.WriteString(parser.QuoteString(v.String))
	case VKPath:
		p.out.WriteString(v.Path)
	case VKList:
		key := cell
		if !v.isShortList() {
			key = listKey{&v.List[0], len(v.List)}
		}
		if len(v.List) > 0 && p.repeated(key) {
			return
		}
		p.out.WriteString("[ ")
		for _, el := range v.List {
			p.print(el)
			p.out.WriteByte(' ')
		}
		p.out.WriteByte(']')
	case VKAttrs:
		if len(v.Attrs.Binds) > 0 && p.repeated(v.Attrs) {
			return
		}
		p.out.WriteString("{ ")
		for _, name := range p.ev.sortedNames(v.Attrs) {
			p.out.WriteString(parser.QuoteAttrName(name) + " = ")
			p.print(v.Attrs.Binds[p.ev.Intern.Intern(name)].unforced())
			p.out.WriteString("; ")
		}
		p.out.WriteByte('}')
	case VKLambda:
		p.out.WriteString("<LAMBDA>")
	case VKBuiltin:
		// Nix writes derivation in Nix.
		if v.Builtin.Name == "derivation" {
			p.out.WriteString("<LAMBDA>")
		} else {
			p.out.WriteString("<PRIMOP>")
		}
	case VKPartialBuiltin:
		p.out.WriteString("<PRIMOP-APP>")
	}
}

// unforced is the value of a binding, evaluated or not. Unlike Deferred, it
// keeps an evaluated thunk, which cellOf tells values apart by.
func (b *AttrBinding) unforced() *Value {
	if b.Thunk != nil {
		return &Value{Kind: VKDeferred, Deferred: b.Thunk}
	}
	return b.Value
}

func (ev *Evaluator) sortedNames(set *AttrSet) []string {
	names := make([]string, 0, len(set.Binds))
	for sym := range set.Binds {
		names = append(names, ev.Intern.Lookup(sym))
	}
	sort.Strings(names)
	return names
}

// cellOf identifies what Nix has as one value in memory: the thunk or value
// that v stands for. A variable is the same cell as what it is bound to.
func (ev *Evaluator) cellOf(v *Value) any {
	var vars []*Thunk
	for v != nil && v.Kind == VKDeferred {
		t := v.Deferred
		e, ok := t.expr.(*parser.Var)
		if !ok {
			return t
		}
		b, ok := t.env.lookup(ev.Intern.Intern(e.Name))
		if !ok || slices.Contains(vars, t) || ev.refersAhead(t, e) {
			return t
		}
		vars = append(vars, t)
		v = b.unforced()
	}
	return v
}

// ForceDeep evaluates v and everything in it, like nix-instantiate --strict
// and builtins.deepSeq. A set or list that contains itself is no problem.
func (ev *Evaluator) ForceDeep(v *Value) error {
	return ev.forceDeep(v, map[any]bool{})
}

func (ev *Evaluator) forceDeep(v *Value, seen map[any]bool) error {
	v, err := ev.forceValue(v)
	if err != nil {
		return err
	}
	switch v.Kind {
	case VKList:
		if len(v.List) == 0 {
			return nil
		}
		key := listKey{&v.List[0], len(v.List)}
		if seen[key] {
			return nil
		}
		seen[key] = true
		for _, el := range v.List {
			if err := ev.forceDeep(el, seen); err != nil {
				return err
			}
		}
	case VKAttrs:
		if seen[v.Attrs] {
			return nil
		}
		seen[v.Attrs] = true
		for _, name := range ev.sortedNames(v.Attrs) {
			if err := ev.forceDeep(v.Attrs.Binds[ev.Intern.Intern(name)].unforced(), seen); err != nil {
				return err
			}
		}
	}
	return nil
}

// floatText prints f with 6 significant digits, as a C++ stream does.
func floatText(f float64) string {
	switch {
	case math.IsNaN(f) && math.Signbit(f):
		return "-nan"
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 0):
		return strings.TrimPrefix(strings.ToLower(strconv.FormatFloat(f, 'g', 6, 64)), "+")
	}
	return strconv.FormatFloat(f, 'g', 6, 64)
}
