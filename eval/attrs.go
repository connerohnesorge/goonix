// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
)

// binding binds a name to v, which may not be evaluated yet.
func binding(v *Value, pos *parser.Pos) AttrBinding {
	if v.Kind == VKDeferred {
		return AttrBinding{Thunk: v.Deferred, Pos: pos}
	}
	return AttrBinding{Value: v, Pos: pos}
}

// unforced is the value of a binding, evaluated or not.
func (b *AttrBinding) unforced() *Value {
	if b.Thunk != nil {
		return Deferred(b.Thunk)
	}
	return b.Value
}

// attrBindingValue is the value of a binding, evaluated.
func (ev *Evaluator) attrBindingValue(b *AttrBinding) (*Value, error) {
	return ev.forceValue(b.unforced())
}

// bindStatic binds the names of set that are known without evaluating
// anything. The scope inner is the one that a let or a rec makes, and outer the
// one around it; they are the same for any other set. binds is nil for a let.
func (ev *Evaluator) bindStatic(set *parser.AttrSet, outer, inner *Env, binds map[data.Symbol]*AttrBinding) {
	scope := scopeFiller{ev: ev, env: inner}
	if inner != outer {
		scope.defines = staticNames(set)
		// An override can take the place of what a variable refers to.
		scope.overrides = set.Recursive && scope.defines("__overrides")
	}
	put := func(sym data.Symbol, b AttrBinding) {
		if inner != outer {
			inner.set(sym, b)
		}
		if binds != nil {
			binds[sym] = &b
		}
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
			scope.bind(ev.Intern.Intern(b.Path[0].Name), b.Value, &b.Pos, put)
		}
	}
	for i := range set.Inherit {
		inh := &set.Inherit[i]
		from := froms[i]
		for j := range inh.Names {
			name := &inh.Names[j]
			var v *Value
			if from == nil {
				v = ev.maybeThunk(&parser.Var{P: name.Pos, Name: name.Name}, outer)
			} else {
				v = Deferred(&Thunk{pos: name.Pos, lazy: func(ev *Evaluator) (*Value, error) {
					set, err := ev.forceValue(from)
					if err != nil {
						return nil, err
					}
					set, err = ev.forceAttrs(ownList(set), name.Pos)
					if err != nil {
						return nil, err
					}
					return ev.getAttr(set, name.Name, name.Pos)
				}})
			}
			put(ev.Intern.Intern(name.Name), binding(v, &name.Pos))
		}
	}
	scope.finish(put)
}

// staticNames tells if set defines a name without evaluating anything.
func staticNames(set *parser.AttrSet) func(string) bool {
	var names map[string]bool // built when it is first needed
	return func(name string) bool {
		if names == nil {
			names = make(map[string]bool, len(set.Binds))
			for i := range set.Binds {
				if n := set.Binds[i].Path[0]; n.Expr == nil {
					names[n.Name] = true
				}
			}
			for i := range set.Inherit {
				for _, n := range set.Inherit[i].Names {
					names[n.Name] = true
				}
			}
		}
		return names[name]
	}
}

func (ev *Evaluator) evalAttrSet(set *parser.AttrSet, env *Env) (*Value, error) {
	out := &Value{Kind: VKAttrs, Attrs: &AttrSet{
		Recursive: set.Recursive,
		Binds:     make(map[data.Symbol]*AttrBinding, len(set.Binds)),
	}}
	inner := env
	if set.Recursive {
		inner = env.extend()
	}
	ev.bindStatic(set, env, inner, out.Attrs.Binds)
	if set.Recursive {
		if err := ev.applyOverrides(out.Attrs, inner); err != nil {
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
		if prev := out.Attrs.Binds[sym]; prev != nil {
			return nil, evalErr(b.Pos, "dynamic attribute '%s' already defined at %s", parser.QuoteAttrName(text), prev.Pos)
		}
		parser.NameLambda(b.Value, text)
		bound := binding(ev.maybeThunk(b.Value, inner), &b.Pos)
		out.Attrs.Binds[sym] = &bound
	}
	return out, nil
}

// applyOverrides adds the attributes of __overrides to a rec, where they also
// replace what the other attributes see.
func (ev *Evaluator) applyOverrides(set *AttrSet, env *Env) error {
	b := set.Binds[ev.Intern.Intern("__overrides")]
	if b == nil {
		return nil
	}
	overrides, err := ev.forceAttrs(b.unforced(), parser.Pos{})
	if err != nil {
		return err
	}
	for sym, o := range overrides.Attrs.Binds {
		if set.Binds[sym] != nil {
			env.set(sym, *o)
		}
		set.Binds[sym] = o
	}
	return nil
}

func (ev *Evaluator) evalLet(l *parser.Let, env *Env) (*Value, error) {
	inner := env.extend()
	ev.bindStatic(l.Attrs, env, inner, nil)
	return ev.evalExpr(l.Body, inner)
}

// getAttr is set.name.
func (ev *Evaluator) getAttr(set *Value, name string, pos parser.Pos) (*Value, error) {
	b := set.Attrs.Binds[ev.Intern.Intern(name)]
	if b == nil {
		return nil, missingAttr(pos, name)
	}
	return b.unforced(), nil
}

func missingAttr(pos parser.Pos, name string) error {
	return evalErr(pos, "attribute '%s' missing", parser.QuoteAttrName(name))
}

func (ev *Evaluator) attrName(n parser.AttrName, env *Env) (string, error) {
	if n.Expr == nil {
		return n.Name, nil
	}
	v, err := ev.evalOperand(n.Expr, env)
	if err != nil {
		return "", err
	}
	return ev.forceString(v, n.Expr.Pos())
}

// evalSelect evaluates e.a.b, and e.a.b or def if def is not nil.
func (ev *Evaluator) evalSelect(pos parser.Pos, e parser.Expr, path []parser.AttrName, def parser.Expr, env *Env) (*Value, error) {
	v, err := ev.evalOperand(e, env)
	if err != nil {
		return nil, err
	}
	for _, n := range path {
		name, err := ev.attrName(n, env)
		if err != nil {
			return nil, err
		}
		if v, err = ev.forceValue(v); err != nil {
			return nil, err
		}
		if def != nil && (v.Kind != VKAttrs || v.Attrs.Binds[ev.Intern.Intern(name)] == nil) {
			return ev.evalExpr(def, env)
		}
		if v.Kind != VKAttrs {
			return nil, ev.typeError(pos, "a set", v)
		}
		if v, err = ev.getAttr(v, name, pos); err != nil {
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
	for _, n := range h.Path {
		if v, err = ev.forceValue(v); err != nil {
			return nil, err
		}
		name, err := ev.attrName(n, env)
		if err != nil {
			return nil, err
		}
		if v.Kind != VKAttrs {
			return Bool(false), nil
		}
		b := v.Attrs.Binds[ev.Intern.Intern(name)]
		if b == nil {
			return Bool(false), nil
		}
		v = b.unforced()
	}
	return Bool(true), nil
}
