// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"slices"

	"github.com/connerohnesorge/goonix/internal/parser"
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
			f, err = ev.applyLambda(f.Lambda(), args[0], pos)
		case VKBuiltin, VKPartialBuiltin:
			b, all := f.Builtin(), args
			if f.Kind == VKPartialBuiltin {
				b, all = f.Partial().B, slices.Concat(f.Partial().Args, args)
			}
			if len(all) < b.Arity {
				return partialValue(&PartialBuiltin{B: b, Args: slices.Clone(all)}), nil
			}
			used = b.Arity - (len(all) - len(args))
			f, err = b.Fn(ev, pos, all[:b.Arity])
		case VKAttrs:
			functor := f.Attrs().Get(ev.Intern("__functor"))
			if functor == nil {
				return nil, ev.notFunction(pos, f)
			}
			f, err = ev.call(functor.Value, pos, f, args[0])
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

func (ev *Evaluator) evalCall(c *parser.Call, env *Env) (*Value, error) {
	f, err := ev.evalExpr(c.Fun, env)
	if err != nil {
		return nil, err
	}
	if f.Kind == VKDeferred && ev.callDepth <= ev.MaxCallDepth {
		if f, err = ev.forceValue(f); err != nil {
			return nil, err
		}
	}
	// Most calls are of functions that take one argument at a time, which need
	// no list of arguments.
	rest := c.Args
	for f.Kind == VKLambda && len(rest) > 0 {
		if f, err = ev.call1(f, ev.maybeThunk(rest[0], env), c.P); err != nil {
			return nil, err
		}
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return ownList(f), nil
	}
	args := make([]*Value, len(rest))
	for i, a := range rest {
		args[i] = ev.maybeThunk(a, env)
	}
	return ev.call(f, c.P, args...)
}

// call1 calls a function that is written in Nix.
func (ev *Evaluator) call1(f, arg *Value, pos parser.Pos) (*Value, error) {
	if ev.callDepth > ev.MaxCallDepth {
		return nil, evalErr(pos, "stack overflow; max-call-depth exceeded")
	}
	ev.callDepth++
	defer func() { ev.callDepth-- }()
	v, err := ev.applyLambda(f.Lambda(), arg, pos)
	if err != nil {
		return nil, err
	}
	return ev.forceValue(v)
}

func (ev *Evaluator) applyLambda(l *LambdaValue, arg *Value, pos parser.Pos) (*Value, error) {
	fn := l.Expr
	if fn.Formals == nil {
		env := newEnv(l.Env, 1)
		*env.slot(0) = arg
		return ev.evalExpr(fn.Body, env)
	}
	set, err := ev.forceAttrs(arg, fn.P)
	if err != nil {
		return nil, err
	}
	params := fn.Formals.Params
	first := 0 // the slot of the first one
	if fn.Arg != "" {
		first = 1
	}
	env := newEnv(l.Env, first+len(params))
	if fn.Arg != "" {
		*env.slot(0) = set
	}
	used := 0
	for i := range params {
		p := &params[i]
		switch b := set.Attrs().Get(Symbol(p.Sym)); {
		case b != nil:
			*env.slot(first + i) = b.Value
			used++
		case p.Default != nil:
			// As in bindStatic, the order of the names counts.
			*env.slot(first + i) = ev.maybeThunk(p.Default, env)
		default:
			return nil, evalErr(fn.P, "function '%s' called without required argument '%s'", lambdaName(fn), p.Name)
		}
	}
	if !fn.Formals.Ellipsis && used != set.Attrs().Len() {
		for _, a := range set.Attrs().All() {
			name := ev.symbolName(a.Sym)
			if !fn.Formals.Has(name) {
				return nil, evalErr(fn.P, "function '%s' called with unexpected argument '%s'", lambdaName(fn), parser.QuoteAttrName(name))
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
