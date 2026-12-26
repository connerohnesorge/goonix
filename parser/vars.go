// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser

import "fmt"

// CheckVars is the error that Nix gives, before it evaluates anything, for a
// variable that no scope defines. known reports the names that are defined
// outside the expression. Inside a with any name is accepted.
func CheckVars(e Expr, known func(name string) bool) error {
	c := varChecker{known: known, bound: map[string]int{}}
	c.expr(e)
	return c.err
}

type varChecker struct {
	known func(string) bool
	bound map[string]int // how many scopes around here define a name
	withs int
	err   error
}

func (c *varChecker) bind(names []string, d int) {
	for _, n := range names {
		c.bound[n] += d
	}
}

func (c *varChecker) use(name string, pos Pos) {
	if c.err == nil && c.withs == 0 && c.bound[name] == 0 && !c.known(name) {
		c.err = fmt.Errorf("%s:%d:%d: undefined variable '%s'", pos.File, pos.Line, pos.Col, name)
	}
}

func (c *varChecker) path(path []AttrName) {
	for _, n := range path {
		c.expr(n.Expr)
	}
}

func (c *varChecker) expr(e Expr) {
	if c.err != nil {
		return
	}
	switch e := e.(type) {
	case *Var:
		c.use(e.Name, e.P)
	case *Select:
		c.expr(e.Expr)
		c.path(e.Path)
	case *SelectOr:
		c.expr(e.Expr)
		c.expr(e.Default)
		c.path(e.Path)
	case *HasAttr:
		c.expr(e.Expr)
		c.path(e.Path)
	case *AttrSet:
		c.set(e, e.Recursive, nil)
	case *Let:
		c.set(e.Attrs, true, e.Body)
	case *List:
		for _, el := range e.Elems {
			c.expr(el)
		}
	case *Lambda:
		var names []string
		if e.Arg != "" {
			names = append(names, e.Arg)
		}
		if e.Formals != nil {
			for _, f := range e.Formals.Params {
				names = append(names, f.Name)
			}
		}
		c.bind(names, 1)
		if e.Formals != nil {
			for _, f := range e.Formals.Params {
				c.expr(f.Default)
			}
		}
		c.expr(e.Body)
		c.bind(names, -1)
	case *Call:
		c.expr(e.Fun)
		for _, a := range e.Args {
			c.expr(a)
		}
	case *With:
		c.expr(e.Attrs)
		c.withs++
		c.expr(e.Body)
		c.withs--
	case *If:
		c.expr(e.Cond)
		c.expr(e.Then)
		c.expr(e.Else)
	case *Assert:
		c.expr(e.Cond)
		c.expr(e.Body)
	case *Not:
		c.expr(e.Expr)
	case *BinaryOp:
		c.expr(e.Left)
		c.expr(e.Right)
	case *ConcatStrings:
		for _, part := range e.Parts {
			c.expr(part)
		}
	}
}

// set checks the members of a set, and then body in the scope of its names.
func (c *varChecker) set(a *AttrSet, recursive bool, body Expr) {
	var names []string
	if recursive {
		for _, inh := range a.Inherit {
			// A plain inherit takes the name from outside the set.
			if inh.From == nil {
				for _, n := range inh.Names {
					c.use(n.Name, n.Pos)
				}
			}
			for _, n := range inh.Names {
				names = append(names, n.Name)
			}
		}
		for _, b := range a.Binds {
			if b.Path[0].Expr == nil {
				names = append(names, b.Path[0].Name)
			}
		}
	}
	c.bind(names, 1)
	for _, inh := range a.Inherit {
		c.expr(inh.From)
		if inh.From == nil && !recursive {
			for _, n := range inh.Names {
				c.use(n.Name, n.Pos)
			}
		}
	}
	for _, b := range a.Binds {
		c.path(b.Path)
		c.expr(b.Value)
	}
	c.expr(body)
	c.bind(names, -1)
}
