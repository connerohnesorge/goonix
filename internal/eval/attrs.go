// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"cmp"
	"slices"

	"github.com/connerohnesorge/goonix/internal/parser"
)

// bindStatic gives the attributes of set whose names are known to put, by their
// slots. The scope inner is the one that a let or a rec makes, and outer the one
// around it; they are the same for any other set.
//
// Like Nix it goes over them in the order of their symbols, the oldest first.
// That only counts for a name that is bound to another one of the same scope: y
// in let x = f 1; y = x; in y. If x is the older one, y is the value of x. If
// not, x has none yet, and y is a value of its own that is not evaluated.
// Printing shows the difference, as «repeated» and <CODE>, and so does == on
// functions.
func (ev *Evaluator) bindStatic(set *parser.AttrSet, outer, inner *Env, put func(slot int, v *Value)) {
	// The sets that names are inherited from come first, each evaluated once for
	// all of its names.
	var froms []*Value
	for i := range set.Inherit {
		if from := set.Inherit[i].From; from != nil {
			if froms == nil {
				froms = make([]*Value, len(set.Inherit))
			}
			froms[i] = ev.maybeThunk(from, inner)
		}
	}
	// An override can take the place of what a variable refers to.
	overrides := set.Recursive && ev.hasStatic(set, "__overrides")
	for i := range set.Static {
		s := &set.Static[i]
		switch {
		case s.From >= 0:
			put(i, lazySelect(froms[s.From], s))
		case s.From == parser.FromOutside:
			put(i, ev.maybeThunk(s.Value, outer))
		case overrides:
			put(i, ev.thunkOf(s.Value, inner))
		default:
			put(i, ev.maybeThunk(s.Value, inner))
		}
	}
}

func (ev *Evaluator) hasStatic(set *parser.AttrSet, name string) bool {
	_, ok := slices.BinarySearchFunc(set.Static, uint32(ev.Intern(name)), func(s parser.Static, sym uint32) int {
		return cmp.Compare(s.Sym, sym)
	})
	return ok
}

func (ev *Evaluator) evalAttrSet(set *parser.AttrSet, env *Env) (*Value, error) {
	inner := env
	if set.Recursive {
		inner = newEnv(env, len(set.Static))
	}
	attrs := make([]Attr, len(set.Static))
	ev.bindStatic(set, env, inner, func(slot int, v *Value) {
		s := &set.Static[slot]
		attrs[slot] = Attr{Symbol(s.Sym), s.Pos, v}
		if set.Recursive {
			*inner.slot(slot) = v
		}
	})
	out := &AttrSet{attrs: attrs}
	if set.Recursive {
		var err error
		if out, err = ev.applyOverrides(out, inner); err != nil {
			return nil, err
		}
	}
	for i := range set.Binds {
		b := &set.Binds[i]
		if b.Path[0].Expr == nil {
			continue
		}
		name, err := ev.evalOperand(b.Path[0].Expr, inner)
		if err != nil {
			return nil, err
		}
		if name.Kind == VKNull {
			continue // ${null} = ...; is not there
		}
		text, err := ev.forceString(name, b.Pos)
		if err != nil {
			return nil, err
		}
		sym := ev.Intern(text)
		if prev := out.Get(sym); prev != nil {
			return nil, evalErr(b.Pos, "dynamic attribute '%s' already defined at %s", parser.QuoteAttrName(text), prev.Pos)
		}
		parser.NameLambda(b.Value, text)
		out.put(Attr{sym, b.Pos, ev.maybeThunk(b.Value, inner)})
	}
	return Attrs(out), nil
}

// applyOverrides gives set, a rec, with the attributes of its __overrides, which
// also replace what the other attributes see. set has only the attributes with a
// slot in env.
func (ev *Evaluator) applyOverrides(set *AttrSet, env *Env) (*AttrSet, error) {
	b := set.Get(ev.Intern("__overrides"))
	if b == nil {
		return set, nil
	}
	overrides, err := ev.forceAttrs(b.Value, 0)
	if err != nil {
		return nil, err
	}
	for _, o := range overrides.Attrs().All() {
		if slot, ok := search(set.All(), o.Sym); ok {
			*env.slot(slot) = o.Value
		}
	}
	return set.update(overrides.Attrs()), nil
}

func (ev *Evaluator) evalLet(l *parser.Let, env *Env) (*Value, error) {
	inner := newEnv(env, len(l.Attrs.Static))
	ev.bindStatic(l.Attrs, env, inner, func(slot int, v *Value) { *inner.slot(slot) = v })
	return ev.evalExpr(l.Body, inner)
}

// getAttr is set.name.
func (ev *Evaluator) getAttr(set *Value, sym Symbol, pos parser.Pos) (*Value, error) {
	b := set.Attrs().Get(sym)
	if b == nil {
		return nil, missingAttr(pos, ev.symbolName(sym))
	}
	return b.Value, nil
}

func missingAttr(pos parser.Pos, name string) error {
	return evalErr(pos, "attribute '%s' missing", parser.QuoteAttrName(name))
}

func (ev *Evaluator) attrName(n *parser.AttrName, env *Env) (Symbol, error) {
	if n.Expr == nil {
		return Symbol(n.Sym), nil
	}
	v, err := ev.evalOperand(n.Expr, env)
	if err != nil {
		return 0, err
	}
	name, err := ev.forceString(v, n.Expr.Pos())
	return ev.Intern(name), err
}

// evalSelect evaluates e.a.b, and e.a.b or def if def is not nil.
func (ev *Evaluator) evalSelect(pos parser.Pos, e parser.Expr, path []parser.AttrName, def parser.Expr, env *Env) (*Value, error) {
	v, err := ev.evalOperand(e, env)
	if err != nil {
		return nil, err
	}
	for i := range path {
		sym, err := ev.attrName(&path[i], env)
		if err != nil {
			return nil, err
		}
		if v, err = ev.forceValue(v); err != nil {
			return nil, err
		}
		if def != nil && (v.Kind != VKAttrs || v.Attrs().Get(sym) == nil) {
			return ev.evalExpr(def, env)
		}
		if v.Kind != VKAttrs {
			return nil, ev.typeError(pos, "a set", v)
		}
		if v, err = ev.getAttr(v, sym, pos); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func (ev *Evaluator) evalHasAttr(h *parser.HasAttr, env *Env) (*Value, error) {
	v, err := ev.evalExpr(h.Expr, env)
	if err != nil {
		return nil, err
	}
	for i := range h.Path {
		if v, err = ev.forceValue(v); err != nil {
			return nil, err
		}
		sym, err := ev.attrName(&h.Path[i], env)
		if err != nil {
			return nil, err
		}
		if v.Kind != VKAttrs {
			return Bool(false), nil
		}
		b := v.Attrs().Get(sym)
		if b == nil {
			return Bool(false), nil
		}
		v = b.Value
	}
	return Bool(true), nil
}
