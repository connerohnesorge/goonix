// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
)

// bindStatic binds the names of set that are known without evaluating
// anything. The scope inner is the one that a let or a rec makes, and outer the
// one around it; they are the same for any other set. It returns the attributes.
func (ev *Evaluator) bindStatic(set *parser.AttrSet, outer, inner *Env) *AttrSet {
	scope := scopeFiller{ev: ev, env: inner}
	if inner != outer {
		scope.defines = set.Defines
		// An override can take the place of what a variable refers to.
		scope.overrides = set.Recursive && scope.defines("__overrides")
	}
	n := len(set.Binds)
	for i := range set.Inherit {
		n += len(set.Inherit[i].Names)
	}
	attrs := make([]Attr, 0, n)
	if inner != outer {
		inner.reserve(n)
	}
	put := func(a Attr) {
		if inner != outer {
			inner.bind(a.Sym, a.Value)
		}
		attrs = append(attrs, a)
	}
	// The sets that names are inherited from come first, each evaluated once for
	// all of its names.
	froms := make([]*Value, len(set.Inherit))
	for i := range set.Inherit {
		if from := set.Inherit[i].From; from != nil {
			if v, ok := scope.sibling(from); ok {
				froms[i] = thunkOf(v, inner)
			} else {
				froms[i] = ev.maybeThunk(from, inner)
			}
		}
	}
	for i := range set.Binds {
		if b := &set.Binds[i]; b.Path[0].Expr == nil {
			scope.bind(ev.symbol(b.Path[0].Sym, b.Path[0].Name), b.Value, b.Pos, put)
		}
	}
	for i := range set.Inherit {
		inh := &set.Inherit[i]
		from := froms[i]
		for j := range inh.Names {
			name := &inh.Names[j]
			var v *Value
			if from == nil {
				v = ev.maybeThunk(&parser.Var{P: name.Pos, Name: name.Name, Sym: name.Sym}, outer)
			} else {
				v = lazy(name.Pos, func(ev *Evaluator) (*Value, error) {
					set, err := ev.forceValue(from)
					if err != nil {
						return nil, err
					}
					set, err = ev.forceAttrs(ownList(set), name.Pos)
					if err != nil {
						return nil, err
					}
					return ev.getAttr(set, ev.symbol(name.Sym, name.Name), name.Pos)
				})
			}
			put(Attr{ev.symbol(name.Sym, name.Name), name.Pos, v})
		}
	}
	scope.finish(put)
	return newAttrSet(attrs)
}

func (ev *Evaluator) evalAttrSet(set *parser.AttrSet, env *Env) (*Value, error) {
	inner := env
	if set.Recursive {
		inner = env.extend()
	}
	out := ev.bindStatic(set, env, inner)
	if set.Recursive {
		if err := ev.applyOverrides(out, inner); err != nil {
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
		sym := ev.Intern.Intern(text)
		if prev := out.Get(sym); prev != nil {
			return nil, evalErr(b.Pos, "dynamic attribute '%s' already defined at %s", parser.QuoteAttrName(text), prev.Pos)
		}
		parser.NameLambda(b.Value, text)
		out.put(Attr{sym, b.Pos, ev.maybeThunk(b.Value, inner)})
	}
	return Attrs(out), nil
}

// applyOverrides adds the attributes of __overrides to a rec, where they also
// replace what the other attributes see.
func (ev *Evaluator) applyOverrides(set *AttrSet, env *Env) error {
	b := set.Get(ev.Intern.Intern("__overrides"))
	if b == nil {
		return nil
	}
	overrides, err := ev.forceAttrs(b.Value, 0)
	if err != nil {
		return err
	}
	for _, o := range overrides.Attrs().All() {
		if set.Has(o.Sym) {
			env.bind(o.Sym, o.Value)
		}
	}
	*set = *set.update(overrides.Attrs())
	return nil
}

func (ev *Evaluator) evalLet(l *parser.Let, env *Env) (*Value, error) {
	inner := env.extend()
	ev.bindStatic(l.Attrs, env, inner)
	return ev.evalExpr(l.Body, inner)
}

// getAttr is set.name.
func (ev *Evaluator) getAttr(set *Value, sym data.Symbol, pos parser.Pos) (*Value, error) {
	b := set.Attrs().Get(sym)
	if b == nil {
		return nil, missingAttr(pos, ev.Intern.Lookup(sym))
	}
	return b.Value, nil
}

func missingAttr(pos parser.Pos, name string) error {
	return evalErr(pos, "attribute '%s' missing", parser.QuoteAttrName(name))
}

func (ev *Evaluator) attrName(n *parser.AttrName, env *Env) (data.Symbol, error) {
	if n.Expr == nil {
		return ev.symbol(n.Sym, n.Name), nil
	}
	v, err := ev.evalOperand(n.Expr, env)
	if err != nil {
		return 0, err
	}
	name, err := ev.forceString(v, n.Expr.Pos())
	return ev.Intern.Intern(name), err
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
