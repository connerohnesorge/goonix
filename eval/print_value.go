// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"fmt"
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
	return ev.printWith(v, valuePrinter{ambiguous: true, limit: math.MaxInt})
}

// traceText prints v like builtins.trace, which has other words for what is
// not data: «thunk», «lambda f @ file:1:2».
func (ev *Evaluator) traceText(v *Value) string {
	return ev.printWith(v, valuePrinter{limit: math.MaxInt})
}

// errorPrint prints v for an error message: like traceText, but at most 10
// attributes and 10 list items in all, nested 10 deep.
func (ev *Evaluator) errorPrint(v *Value) string {
	return ev.printWith(v, valuePrinter{limit: 10})
}

func (ev *Evaluator) printWith(v *Value, p valuePrinter) string {
	p.ev, p.seen = ev, map[any]bool{}
	p.print(v, 0)
	return p.out.String()
}

type valuePrinter struct {
	ev        *Evaluator
	out       strings.Builder
	ambiguous bool // write functions and unevaluated values as printAmbiguous does
	limit     int  // of attributes, of list items and of the depth

	seen         map[any]bool
	attrs, items int // printed so far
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

func (p *valuePrinter) print(v *Value, depth int) {
	t := v.Deferred
	v = p.ev.peekValue(v)
	if v == nil {
		switch {
		case t.locked:
			p.out.WriteString("«potential infinite recursion»")
		case p.ambiguous:
			p.out.WriteString("<CODE>")
		default:
			p.out.WriteString("«thunk»")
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
		p.string(v.String)
	case VKPath:
		p.out.WriteString(v.Path)
	case VKList:
		p.list(v, depth)
	case VKAttrs:
		p.set(v, depth)
	default:
		p.function(v)
	}
}

func (p *valuePrinter) string(s string) {
	const maxLen = 1024
	if p.limit < math.MaxInt && len(s) > maxLen {
		p.out.WriteString(parser.QuoteString(s[:maxLen]) + " ")
		p.elided(len(s)-maxLen, "byte")
		return
	}
	p.out.WriteString(parser.QuoteString(s))
}

func (p *valuePrinter) elided(n int, what string) {
	if n != 1 {
		what += "s"
	}
	fmt.Fprintf(&p.out, "«%d %s elided»", n, what)
}

func (p *valuePrinter) list(v *Value, depth int) {
	// Nix keeps the elements of a short list in the value itself, so that a
	// copy of the value is another list.
	var key any = v
	if p.ambiguous && len(v.List) > 2 {
		key = listKey{&v.List[0], len(v.List)}
	}
	if len(v.List) > 0 && p.repeated(key) {
		return
	}
	if depth >= p.limit {
		p.out.WriteString("[ ... ]")
		return
	}
	p.out.WriteString("[ ")
	for i, el := range v.List {
		if p.items >= p.limit {
			p.elided(len(v.List)-i, "item")
			p.out.WriteByte(' ')
			break
		}
		p.print(el, depth+1)
		p.out.WriteByte(' ')
		p.items++
	}
	p.out.WriteByte(']')
}

func (p *valuePrinter) set(v *Value, depth int) {
	switch {
	case len(v.Attrs.Binds) > 0:
		if p.repeated(v.Attrs) {
			return
		}
	case !p.ambiguous && p.repeated("the empty set"): // Nix has only one
		return
	}
	if depth >= p.limit {
		p.out.WriteString("{ ... }")
		return
	}
	names := p.ev.sortedNames(v.Attrs)
	if p.limit < math.MaxInt {
		slices.SortStableFunc(names, func(a, b string) int { return importance(b) - importance(a) })
	}
	p.out.WriteString("{ ")
	for i, name := range names {
		if p.attrs >= p.limit {
			p.elided(len(names)-i, "attribute")
			p.out.WriteByte(' ')
			break
		}
		p.out.WriteString(parser.QuoteAttrName(name) + " = ")
		p.print(v.Attrs.Binds[p.ev.Intern.Intern(name)].unforced(), depth+1)
		p.out.WriteString("; ")
		p.attrs++
	}
	p.out.WriteByte('}')
}

// importance orders attributes where only the first ones are printed.
func importance(name string) int {
	switch name {
	case "type":
		return 2
	case "_type":
		return 1
	}
	return 0
}

func (p *valuePrinter) function(v *Value) {
	switch {
	case p.ambiguous && v.Kind == VKLambda:
		p.out.WriteString("<LAMBDA>")
	case p.ambiguous && v.Kind == VKBuiltin:
		p.out.WriteString("<PRIMOP>")
	case p.ambiguous:
		p.out.WriteString("<PRIMOP-APP>")
	case v.Kind == VKLambda:
		fn := v.Lambda.Expr
		p.out.WriteString("«lambda")
		if fn.Name != "" {
			p.out.WriteString(" " + fn.Name)
		}
		fmt.Fprintf(&p.out, " @ %s»", fn.P)
	case v.Kind == VKBuiltin:
		p.out.WriteString("«primop " + v.Builtin.Name + "»")
	default:
		p.out.WriteString("«partially applied primop " + v.Partial.B.Name + "»")
	}
}

func (ev *Evaluator) sortedNames(set *AttrSet) []string {
	names := make([]string, 0, len(set.Binds))
	for sym := range set.Binds {
		names = append(names, ev.Intern.Lookup(sym))
	}
	sort.Strings(names)
	return names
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

// peekValue returns v's value without evaluating anything new: a forced
// thunk's result, a literal's value, or a variable already bound to a value.
// It returns nil for anything else, which prints as «thunk».
func (ev *Evaluator) peekValue(v *Value) *Value {
	var vars []*Thunk // x = y; y = x; has no value
	for v != nil && v.Kind == VKDeferred {
		t := v.Deferred
		if t.memo != nil {
			v = t.memo
			continue
		}
		if t.lazy != nil {
			return nil
		}
		switch e := t.expr.(type) {
		case *parser.Integer, *parser.Float, *parser.Path:
			lit, err := ev.evalExpr(e, t.env)
			if err != nil {
				return nil
			}
			v = lit
		case *parser.String:
			return Str(e.Text, e.P)
		case *parser.Var:
			if slices.Contains(vars, t) {
				return nil
			}
			vars = append(vars, t)
			if bind, ok := t.env.lookup(ev.Intern.Intern(e.Name)); ok {
				v = bind.unforced()
				continue
			}
			if bind := ev.global(e.Name); bind != nil {
				v = bind.unforced()
				continue
			}
			return nil
		case *parser.List:
			if len(e.Elems) == 0 {
				return List()
			}
			return nil
		default:
			return nil
		}
	}
	return v
}
