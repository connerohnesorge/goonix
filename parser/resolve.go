// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"cmp"
	"slices"
)

// Where a variable is that is not in a lexical scope, as its Slot.
const (
	SlotGlobal = -1 // a global name
	SlotWith   = -2 // in a set of a with. Level leads to the innermost one.
)

// Resolve finds out where each variable of e is defined, so that evaluating it
// does not search for its name. The names must have symbols, see Names. root has
// those of the scope that e is evaluated in, by slot, and global tells which
// others are defined.
//
// Each function, let and rec makes a scope with a slot for each name, and each
// with makes one too. For a variable that nothing defines, Resolve gives the
// error that Nix gives before it evaluates anything. Nix goes over the names in
// the order of their symbols, and reports the first one that is wrong.
func Resolve(e Expr, root []uint32, global func(sym uint32) bool) error {
	r := resolver{global: global, bound: map[uint32][]place{}}
	for i, sym := range root {
		r.bind(sym, i)
	}
	r.expr(e)
	return r.err
}

type resolver struct {
	global func(uint32) bool
	bound  map[uint32][]place // where a name is defined, the innermost last
	depth  int                // of the current scope
	withs  []int              // the depths of the scopes of with
	err    error
}

type place struct{ depth, slot int }

func (r *resolver) bind(sym uint32, slot int) {
	r.bound[sym] = append(r.bound[sym], place{r.depth, slot})
}

func (r *resolver) unbind(sym uint32) {
	r.bound[sym] = r.bound[sym][:len(r.bound[sym])-1]
}

// use resolves a variable for a scope at the given depth.
func (r *resolver) use(v *Var, places []place, depth int) {
	switch {
	case len(places) > 0:
		p := places[len(places)-1]
		v.Level, v.Slot = uint32(depth-p.depth), int32(p.slot)
	case r.global(v.Sym):
		v.Slot = SlotGlobal
	case len(r.withs) > 0:
		v.Level, v.Slot = uint32(depth-r.withs[len(r.withs)-1]), SlotWith
	default:
		r.err = errorAt(v.P, "undefined variable '%s'", v.Name)
	}
}

func (r *resolver) path(path []AttrName) {
	for _, n := range path {
		r.expr(n.Expr)
	}
}

func (r *resolver) expr(e Expr) {
	if r.err != nil {
		return
	}
	switch e := e.(type) {
	case *Var:
		r.use(e, r.bound[e.Sym], r.depth)
	case *Select:
		r.expr(e.Expr)
		r.path(e.Path)
	case *SelectOr:
		r.expr(e.Expr)
		r.expr(e.Default)
		r.path(e.Path)
	case *HasAttr:
		r.expr(e.Expr)
		r.path(e.Path)
	case *AttrSet:
		r.set(e, e.Recursive, nil)
	case *Let:
		r.set(e.Attrs, true, e.Body)
	case *List:
		for _, el := range e.Elems {
			r.expr(el)
		}
	case *Lambda:
		r.lambda(e)
	case *Call:
		r.expr(e.Fun)
		for _, a := range e.Args {
			r.expr(a)
		}
	case *With:
		r.expr(e.Attrs)
		e.Outer = 0
		if n := len(r.withs); n > 0 {
			e.Outer = uint32(r.depth-r.withs[n-1]) + 1
		}
		r.depth++
		r.withs = append(r.withs, r.depth)
		r.expr(e.Body)
		r.withs = r.withs[:len(r.withs)-1]
		r.depth--
	case *If:
		r.expr(e.Cond)
		r.expr(e.Then)
		r.expr(e.Else)
	case *Assert:
		r.expr(e.Cond)
		r.expr(e.Body)
	case *Not:
		r.expr(e.Expr)
	case *BinaryOp:
		r.expr(e.Left)
		r.expr(e.Right)
	case *ConcatStrings:
		for _, part := range e.Parts {
			r.expr(part)
		}
	}
}

func (r *resolver) lambda(e *Lambda) {
	r.depth++
	first := 0
	if e.Arg != "" {
		r.bind(e.ArgSym, 0)
		first = 1
	}
	if e.Formals != nil {
		params := e.Formals.Params
		slices.SortFunc(params, func(a, b Formal) int { return cmp.Compare(a.Sym, b.Sym) })
		for i := range params {
			r.bind(params[i].Sym, first+i)
		}
		for i := range params {
			r.expr(params[i].Default)
		}
	}
	r.expr(e.Body)
	if e.Arg != "" {
		r.unbind(e.ArgSym)
	}
	if e.Formals != nil {
		for i := range e.Formals.Params {
			r.unbind(e.Formals.Params[i].Sym)
		}
	}
	r.depth--
}

// set resolves a set and, for a let, its body.
func (r *resolver) set(a *AttrSet, recursive bool, body Expr) {
	a.Static = staticAttrs(a)
	// Nothing but these two reads them, and most sets are small.
	a.Members, a.static = nil, nil
	if recursive {
		r.depth++
		for i := range a.Static {
			r.bind(a.Static[i].Sym, i)
		}
	}
	for i := range a.Inherit {
		r.expr(a.Inherit[i].From)
	}
	for i := range a.Static {
		s := &a.Static[i]
		v, _ := s.Value.(*Var)
		switch {
		case r.err != nil:
		case s.From == FromOutside && recursive: // the name in the set does not count
			places := r.bound[s.Sym]
			r.use(v, places[:len(places)-1], r.depth-1)
		default:
			r.expr(s.Value)
		}
	}
	for i := range a.Binds {
		if b := &a.Binds[i]; b.Path[0].Expr != nil {
			r.path(b.Path)
			r.expr(b.Value)
		}
	}
	r.expr(body)
	if recursive {
		for i := range a.Static {
			r.unbind(a.Static[i].Sym)
		}
		r.depth--
	}
}

// staticAttrs gives the attributes whose names are known, the oldest symbol first.
func staticAttrs(a *AttrSet) []Static {
	n := 0
	for i := range a.Inherit {
		n += len(a.Inherit[i].Names)
	}
	for i := range a.Binds {
		if a.Binds[i].Path[0].Expr == nil {
			n++
		}
	}
	attrs := make([]Static, 0, n)
	for i := range a.Inherit {
		inh := &a.Inherit[i]
		for j := range inh.Names {
			n := &inh.Names[j]
			s := Static{Sym: n.Sym, Pos: n.Pos, From: int32(i)}
			if inh.From == nil {
				s.From, s.Value = FromOutside, &Var{P: n.Pos, Name: n.Name, Sym: n.Sym}
			}
			attrs = append(attrs, s)
		}
	}
	for i := range a.Binds {
		if b := &a.Binds[i]; b.Path[0].Expr == nil {
			attrs = append(attrs, Static{Sym: b.Path[0].Sym, Pos: b.Pos, From: FromHere, Value: b.Value})
		}
	}
	slices.SortFunc(attrs, func(a, b Static) int { return cmp.Compare(a.Sym, b.Sym) })
	return attrs
}
