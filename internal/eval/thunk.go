// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"unsafe"

	"github.com/connerohnesorge/goonix/internal/parser"
)

// This file is about values that are not evaluated yet. They have the kind
// VKDeferred. The last bits of num say how to evaluate one, and the others are a
// number that this needs.
const (
	thunkExpr   = iota // the expression with the number in ev.exprs; ptr is its *Env
	thunkCall          // the call with the number of a *callThunk
	thunkSelect        // *selectThunk
	thunkGo            // *goThunk

	thunkBits = 2
)

func (v *Value) thunkKind() uint64 { return v.num & (1<<thunkBits - 1) }

func (v *Value) thunkNumber() int { return int(v.num >> thunkBits) }

func (ev *Evaluator) thunkOf(e parser.Expr, env *Env) *Value {
	id := e.ID()
	if *id == 0 {
		if ev.exprs == nil {
			ev.exprs = make([]parser.Expr, 1) // 0 is none
		}
		*id = uint32(len(ev.exprs))
		ev.exprs = append(ev.exprs, e)
	}
	// These are the bits of thunkExpr too, which is 0.
	return &Value{Kind: VKDeferred, num: uint64(*id) << thunkBits, ptr: unsafe.Pointer(env)}
}

// callThunk is the calls that map, mapAttrs, zipAttrsWith or genList makes: of f
// with each element of list, or with the name and the value of each of attrs, or
// else with each number.
type callThunk struct {
	f     *Value
	pos   parser.Pos
	list  []*Value
	attrs []Attr
}

// lazyCalls gives the results of n calls to put. They are allocated in groups.
// One that is still used keeps its whole group, so a group is small.
func lazyCalls(n int, t *callThunk, put func(i int, v *Value)) {
	var group []Value
	for i := range n {
		if len(group) == 0 {
			group = make([]Value, min(n-i, 32))
		}
		group[0] = Value{Kind: VKDeferred, num: uint64(i)<<thunkBits | thunkCall, ptr: unsafe.Pointer(t)}
		put(i, &group[0])
		group = group[1:]
	}
}

// lazyList is a list of the results of n calls.
func lazyList(n int, t *callThunk) *Value {
	out := make([]*Value, n)
	lazyCalls(n, t, func(i int, v *Value) { out[i] = v })
	return List(out...)
}

// lazyAttrs is the attributes of t with the results of its calls as their values.
func lazyAttrs(t *callThunk) *Value {
	out := make([]Attr, len(t.attrs))
	lazyCalls(len(out), t, func(i int, v *Value) { out[i] = Attr{Sym: t.attrs[i].Sym, Value: v} })
	return Attrs(&AttrSet{attrs: out})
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
		return evalErr(ev.thunkPos(v), "infinite recursion encountered")
	}
	if err := ev.nest(); err != nil {
		return err
	}
	// Nix does not notice that a call of map or the like needs itself. It goes on
	// until the calls are too deep.
	v.evaluating = v.thunkKind() != thunkCall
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
	switch i := v.thunkNumber(); v.thunkKind() {
	case thunkExpr:
		return ev.evalExpr(ev.exprs[i], (*Env)(v.ptr))
	case thunkCall:
		switch t := (*callThunk)(v.ptr); {
		case t.list != nil:
			return ev.call(t.f, t.pos, t.list[i])
		case t.attrs != nil:
			return ev.call(t.f, t.pos, ev.symbolValue(t.attrs[i].Sym), t.attrs[i].Value)
		default:
			return ev.call(t.f, t.pos, Int(int64(i)))
		}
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
func (ev *Evaluator) thunkPos(v *Value) parser.Pos {
	switch v.thunkKind() {
	case thunkExpr:
		return ev.exprs[v.thunkNumber()].Pos()
	case thunkCall:
		return (*callThunk)(v.ptr).pos
	case thunkSelect:
		return (*selectThunk)(v.ptr).attr.Pos
	default:
		return (*goThunk)(v.ptr).pos
	}
}
