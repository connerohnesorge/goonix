// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"unsafe"

	"github.com/connerohnesorge/goonix/parser"
)

// This file is about values that are not evaluated yet. They have the kind
// VKDeferred. The num says how to evaluate one, and so what ptr is.
const (
	thunkExpr   = iota // *exprThunk
	thunkCall          // *callThunk
	thunkSelect        // *selectThunk
	thunkGo            // *goThunk
)

// exprThunk is an expression in a scope.
type exprThunk struct {
	expr parser.Expr
	env  *Env
}

func thunkOf(e parser.Expr, env *Env) *Value {
	return &Value{Kind: VKDeferred, num: thunkExpr, ptr: unsafe.Pointer(&exprThunk{e, env})}
}

// callThunk is a call that a builtin such as map makes. b is nil if f only gets
// one argument.
type callThunk struct {
	f, a, b *Value
	pos     parser.Pos
}

func lazyCall(pos parser.Pos, f, a, b *Value) *Value {
	return &Value{Kind: VKDeferred, num: thunkCall, ptr: unsafe.Pointer(&callThunk{f, a, b, pos})}
}

// selectThunk is an attribute of inherit (from) name.
type selectThunk struct {
	from *Value
	attr *parser.Static
}

func lazySelect(from *Value, attr *parser.Static) *Value {
	return &Value{Kind: VKDeferred, num: thunkSelect, ptr: unsafe.Pointer(&selectThunk{from, attr})}
}

// goThunk is a value that Go code computes.
type goThunk struct {
	pos parser.Pos
	fn  func(*Evaluator) (*Value, error)
}

func lazy(pos parser.Pos, fn func(*Evaluator) (*Value, error)) *Value {
	return &Value{Kind: VKDeferred, num: thunkGo, ptr: unsafe.Pointer(&goThunk{pos, fn})}
}

// evalThunk evaluates v, which is not evaluated yet, and overwrites it with the
// result. After an error v is as before, so that trying again gives the error
// again.
func (ev *Evaluator) evalThunk(v *Value) error {
	if v.evaluating {
		return evalErr(v.thunkPos(), "infinite recursion encountered")
	}
	if err := ev.nest(); err != nil {
		return err
	}
	v.evaluating = true
	r, err := ev.runThunk(v)
	if err == nil {
		r, err = ev.forceValue(r)
	}
	ev.unnest()
	if err != nil {
		v.evaluating = false
		return err
	}
	*v = *r
	return nil
}

func (ev *Evaluator) runThunk(v *Value) (*Value, error) {
	switch v.num {
	case thunkExpr:
		t := (*exprThunk)(v.ptr)
		return ev.evalExpr(t.expr, t.env)
	case thunkCall:
		t := (*callThunk)(v.ptr)
		if t.b == nil {
			return ev.call(t.f, t.pos, t.a)
		}
		return ev.call(t.f, t.pos, t.a, t.b)
	case thunkSelect:
		t := (*selectThunk)(v.ptr)
		set, err := ev.forceValue(t.from)
		if err != nil {
			return nil, err
		}
		if set, err = ev.forceAttrs(ownList(set), t.attr.Pos); err != nil {
			return nil, err
		}
		return ev.getAttr(set, Symbol(t.attr.Sym), t.attr.Pos)
	default:
		return (*goThunk)(v.ptr).fn(ev)
	}
}

// thunkPos is where the code of a deferred value is.
func (v *Value) thunkPos() parser.Pos {
	switch v.num {
	case thunkExpr:
		return (*exprThunk)(v.ptr).expr.Pos()
	case thunkCall:
		return (*callThunk)(v.ptr).pos
	case thunkSelect:
		return (*selectThunk)(v.ptr).attr.Pos
	default:
		return (*goThunk)(v.ptr).pos
	}
}
