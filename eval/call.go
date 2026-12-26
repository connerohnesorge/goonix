// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"slices"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
)

// PartialBuiltin is a builtin that waits for more arguments.
type PartialBuiltin struct {
	B    *Builtin
	Args []*Value
}

// call applies f to args and evaluates the result. It is Nix's callFunction.
func (ev *Evaluator) call(f *Value, pos parser.Pos, args ...*Value) (*Value, error) {
	if ev.callDepth > ev.MaxCallDepth {
		return nil, evalErr(pos, "stack overflow; max-call-depth exceeded")
	}
	ev.callDepth++
	defer func() { ev.callDepth-- }()
	f, err := ev.forceValue(f)
	if err != nil {
		return nil, err
	}
	for len(args) > 0 {
		used := 1
		switch f.Kind {
		case VKLambda:
			f, err = ev.applyLambda(f.Lambda, args[0], pos)
		case VKBuiltin, VKPartialBuiltin:
			b, all := f.Builtin, args
			if f.Kind == VKPartialBuiltin {
				b, all = f.Partial.B, slices.Concat(f.Partial.Args, args)
			}
			if len(all) < b.Arity {
				return &Value{Kind: VKPartialBuiltin, Partial: &PartialBuiltin{B: b, Args: slices.Clone(all)}}, nil
			}
			used = b.Arity - (len(all) - len(args))
			f, err = b.Fn(ev, pos, all[:b.Arity])
		case VKAttrs:
			functor := f.Attrs.Binds[ev.Intern.Intern("__functor")]
			if functor == nil {
				return nil, ev.notFunction(pos, f)
			}
			f, err = ev.call(functor.unforced(), pos, f, args[0])
		default:
			return nil, ev.notFunction(pos, f)
		}
		if err != nil {
			return nil, err
		}
		if f, err = ev.forceValue(f); err != nil {
			return nil, err
		}
		args = args[used:]
	}
	return ownList(f), nil
}

func (ev *Evaluator) notFunction(pos parser.Pos, v *Value) error {
	return evalErr(pos, "attempt to call something which is not a function but %s: %s", nixShowType(v), ev.errorPrint(ownList(v)))
}

// lazyCall is f applied to args, evaluated when it is used.
func lazyCall(f *Value, pos parser.Pos, args ...*Value) *Value {
	return Deferred(&Thunk{pos: pos, lazy: func(ev *Evaluator) (*Value, error) {
		return ev.call(f, pos, args...)
	}})
}

func (ev *Evaluator) evalCall(c *parser.Call, env *Env) (*Value, error) {
	f, err := ev.evalExpr(c.Fun, env)
	if err != nil {
		return nil, err
	}
	args := make([]*Value, len(c.Args))
	for i, a := range c.Args {
		args[i] = ev.maybeThunk(a, env)
	}
	return ev.call(f, c.P, args...)
}

func (ev *Evaluator) applyLambda(l *LambdaValue, arg *Value, pos parser.Pos) (*Value, error) {
	fn := l.Expr
	if statsOn {
		countLambda(fn.Body.Pos())
	}
	env := l.Env.extend()
	if fn.Formals == nil {
		env.bind(ev.Intern.Intern(fn.Arg), arg)
		return ev.evalExpr(fn.Body, env)
	}
	set, err := ev.forceAttrs(arg, fn.P)
	if err != nil {
		return nil, err
	}
	if fn.Arg != "" {
		env.bind(ev.Intern.Intern(fn.Arg), set)
	}
	used := 0
	scope := scopeFiller{ev: ev, env: env, defines: fn.Formals.Has}
	var missing *data.Symbol // the oldest one
	for i := range fn.Formals.Params {
		p := &fn.Formals.Params[i]
		sym := ev.Intern.Intern(p.Name)
		switch b := set.Attrs.Binds[sym]; {
		case b != nil:
			env.set(sym, *b)
			used++
		case p.Default != nil:
			scope.bind(sym, p.Default, nil, env.set)
		case missing == nil || sym < *missing:
			missing = &sym
		}
	}
	if missing != nil {
		return nil, evalErr(fn.P, "function '%s' called without required argument '%s'", lambdaName(fn), ev.Intern.Lookup(*missing))
	}
	scope.finish(env.set)
	if !fn.Formals.Ellipsis && used != len(set.Attrs.Binds) {
		for _, sym := range sortedSyms(set.Attrs) {
			name := ev.Intern.Lookup(sym)
			if !fn.Formals.Has(name) {
				return nil, evalErr(fn.P, "function '%s' called with unexpected argument '%s'", lambdaName(fn), name)
			}
		}
	}
	return ev.evalExpr(fn.Body, env)
}

// lambdaName is the name of the attribute or variable that fn is bound to.
func lambdaName(fn *parser.Lambda) string {
	if fn.Name == "" {
		return "anonymous lambda"
	}
	return fn.Name
}

// sortedSyms gives the attributes of a set in Nix's order, oldest name first, for
// when the order decides which error comes first.
func sortedSyms(set *AttrSet) []data.Symbol {
	syms := make([]data.Symbol, 0, len(set.Binds))
	for sym := range set.Binds {
		syms = append(syms, sym)
	}
	slices.Sort(syms)
	return syms
}
