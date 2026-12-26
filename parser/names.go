// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"cmp"
	"slices"
)

// Names calls create with the names in e, in the order in which Nix's parser
// makes symbols of them, and keeps the symbols that it returns in e. A name
// comes up as often as it is there. An evaluator that did not make the symbols
// in e cannot evaluate it, and Resolve drops what is needed to do this again for
// another evaluator.
func Names(e Expr, create func(name string) uint32) {
	namer{create}.expr(e)
}

type namer struct{ create func(string) uint32 }

func (n namer) path(path []AttrName) {
	for i := range path {
		if name := &path[i]; name.Expr != nil {
			n.expr(name.Expr)
		} else {
			name.Sym = n.create(name.Name)
		}
	}
}

func (n namer) exprs(exprs ...Expr) {
	for _, e := range exprs {
		n.expr(e)
	}
}

func (n namer) expr(e Expr) {
	switch e := e.(type) {
	case *Var:
		e.Sym = n.create(e.Name)
	case *Select:
		n.expr(e.Expr)
		n.path(e.Path)
	case *SelectOr:
		n.expr(e.Expr)
		n.path(e.Path)
		n.expr(e.Default)
	case *HasAttr:
		n.expr(e.Expr)
		n.path(e.Path)
	case *AttrSet:
		n.set(e)
	case *Let:
		n.set(e.Attrs)
		n.expr(e.Body)
	case *List:
		n.exprs(e.Elems...)
	case *Lambda:
		// Nix makes a formal when its default is parsed, and a function
		// when its body is.
		if e.Formals != nil {
			for i := range e.Formals.Params {
				f := &e.Formals.Params[i]
				n.expr(f.Default)
				f.Sym = n.create(f.Name)
			}
		}
		n.expr(e.Body)
		if e.Arg != "" {
			e.ArgSym = n.create(e.Arg)
		}
	case *Call:
		// Mostly the function comes first, but not in x |> f. And a > b is
		// __lessThan b a.
		order := append([]Expr{e.Fun}, e.Args...)
		slices.SortStableFunc(order, func(x, y Expr) int { return cmp.Compare(x.Pos(), y.Pos()) })
		n.exprs(order...)
	case *With:
		n.exprs(e.Attrs, e.Body)
	case *If:
		n.exprs(e.Cond, e.Then, e.Else)
	case *Assert:
		n.exprs(e.Cond, e.Body)
	case *Not:
		n.expr(e.Expr)
	case *BinaryOp:
		n.exprs(e.Left, e.Right)
	case *ConcatStrings:
		n.exprs(e.Parts...)
	}
}

// member is a name that a set defines with its value, or an inherit.
type member struct {
	pos     Pos
	path    []AttrName
	value   Expr
	inherit *Inherit
}

func (n namer) set(a *AttrSet) {
	members := membersOf(a, nil)
	// The members of a in a.b = 1; c = 2; a.d = 3 are not next to each other.
	byPos := func(x, y member) int { return cmp.Compare(x.pos, y.pos) }
	if !slices.IsSortedFunc(members, byPos) {
		slices.SortStableFunc(members, byPos)
	}
	for _, m := range members {
		if m.inherit != nil {
			n.expr(m.inherit.From)
			n.path(m.inherit.Names)
		}
		n.path(m.path)
		n.expr(m.value)
	}
}

// membersOf appends the members of a, and of the sets in it, to members.
func membersOf(a *AttrSet, members []member) []member {
	for _, m := range a.Members {
		if m.Inherit != nil {
			members = append(members, member{pos: m.Inherit.Pos, inherit: m.Inherit})
		}
		if b := m.Binding; b != nil {
			if set, ok := b.Value.(*AttrSet); ok {
				members = membersOf(set, append(members, member{pos: b.Path[0].Pos, path: b.Path}))
			} else {
				members = append(members, member{pos: b.Path[0].Pos, path: b.Path, value: b.Value})
			}
		}
	}
	return members
}
