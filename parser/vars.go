// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"cmp"
	"slices"
)

// CheckVars is the error that Nix gives, before it evaluates anything, for a
// variable that no scope defines. known reports the names that are defined
// outside the expression. Inside a with any name is accepted. Of several such
// variables the error names the one that Nix comes to first, which goes through
// the names of a set or function by age: age is less for an older name.
func CheckVars(e Expr, known func(name string) bool, age func(name string) int) error {
	c := varChecker{known: known, age: age, bound: map[string]int{}}
	c.expr(e)
	return c.err
}

type varChecker struct {
	known func(string) bool
	age   func(string) int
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
		c.err = errorAt(pos, "undefined variable '%s'", name)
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
			var defaults []checked
			for _, f := range e.Formals.Params {
				if f.Default != nil {
					defaults = append(defaults, checked{age: c.age(f.Name), value: f.Default})
				}
			}
			c.byAge(defaults)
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

// checked is the value of a name in a set, or the default of a parameter.
type checked struct {
	age   int
	name  string // of a plain inherit from outside a recursive set, or empty
	value Expr
}

func (c *varChecker) byAge(values []checked) {
	slices.SortStableFunc(values, func(a, b checked) int { return cmp.Compare(a.age, b.age) })
	for _, v := range values {
		if v.name != "" { // the name in the set does not count
			c.bound[v.name]--
		}
		c.expr(v.value)
		if v.name != "" {
			c.bound[v.name]++
		}
	}
}

// set checks the members of a set, and then body in the scope of its names.
func (c *varChecker) set(a *AttrSet, recursive bool, body Expr) {
	var names []string
	values := make([]checked, 0, len(a.Binds))
	for _, inh := range a.Inherit {
		for i := range inh.Names {
			n := &inh.Names[i]
			outer := ""
			if recursive {
				names = append(names, n.Name)
				outer = n.Name
			}
			if inh.From == nil {
				values = append(values, checked{c.age(n.Name), outer, &Var{P: n.Pos, Name: n.Name}})
			}
		}
	}
	for _, b := range a.Binds {
		if b.Path[0].Expr == nil {
			if recursive {
				names = append(names, b.Path[0].Name)
			}
			values = append(values, checked{age: c.age(b.Path[0].Name), value: b.Value})
		}
	}
	c.bind(names, 1)
	for _, inh := range a.Inherit {
		c.expr(inh.From)
	}
	c.byAge(values)
	for _, b := range a.Binds {
		if b.Path[0].Expr != nil {
			c.path(b.Path)
			c.expr(b.Value)
		}
	}
	c.expr(body)
	c.bind(names, -1)
}
