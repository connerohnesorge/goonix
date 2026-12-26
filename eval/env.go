// Copyright 2026 The goonix authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package eval

import (
	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
)

// Env is a lexical environment frame.
type Env struct {
	Parent *Env
	// Dynamic layer from `with` (attrs value, looked up after the vars).
	With *Value
	// Static bindings from let/rec/lambda. Most frames hold one or a few
	// names. The first is in the frame itself; a frame with more than envMapAt
	// names has them in big.
	vars []envVar
	big  map[data.Symbol]*Value
	one  [1]envVar
}

type envVar struct {
	sym data.Symbol
	v   *Value
}

const envMapAt = 8

// NewEnv returns an empty environment.
func NewEnv() *Env {
	return (*Env)(nil).extend()
}

func (e *Env) extend() *Env {
	inner := &Env{Parent: e}
	inner.vars = inner.one[:0]
	return inner
}

// reserve makes room for n names.
func (e *Env) reserve(n int) {
	switch {
	case n > envMapAt:
		e.toMap(n)
	case n > cap(e.vars):
		e.vars = append(make([]envVar, 0, n), e.vars...)
	}
}

// toMap moves the names to a map that has room for n.
func (e *Env) toMap(n int) {
	e.big = make(map[data.Symbol]*Value, n)
	for _, v := range e.vars {
		e.big[v.sym] = v.v
	}
	e.vars, e.one = nil, [1]envVar{}
}

func (e *Env) bind(sym data.Symbol, v *Value) {
	if e.big != nil {
		e.big[sym] = v
		return
	}
	for i := range e.vars {
		if e.vars[i].sym == sym {
			e.vars[i].v = v
			return
		}
	}
	if len(e.vars) == envMapAt {
		e.toMap(2 * envMapAt)
		e.big[sym] = v
		return
	}
	e.vars = append(e.vars, envVar{sym, v})
}

// local returns the value of sym in this frame only, or nil.
func (e *Env) local(sym data.Symbol) *Value {
	if e.big != nil {
		return e.big[sym]
	}
	for i := range e.vars {
		if e.vars[i].sym == sym {
			return e.vars[i].v
		}
	}
	return nil
}

func (e *Env) lookup(sym data.Symbol) *Value {
	for cur := e; cur != nil; cur = cur.Parent {
		if v := cur.local(sym); v != nil {
			return v
		}
	}
	return nil
}

// lookupEnv finds a variable: first in the scopes around it, then among the
// global names, and last in the sets of with, the innermost first. It returns
// nil if nothing defines it.
func (ev *Evaluator) lookupEnv(env *Env, sym data.Symbol) (*Value, error) {
	if v := env.lookup(sym); v != nil {
		return v, nil
	}
	if v := ev.global(sym); v != nil {
		return v, nil
	}
	for cur := env; cur != nil; cur = cur.Parent {
		if cur.With == nil {
			continue
		}
		w, err := ev.forceAttrs(cur.With, 0)
		if err != nil {
			return nil, err
		}
		if a := w.Attrs().Get(sym); a != nil {
			return a.Value, nil
		}
	}
	return nil, nil
}

// globalNames are the builtins that Nix also has under their own name outside
// of builtins. Any other builtin x is only global as __x.
var globalNames = map[string]bool{
	"abort": true, "baseNameOf": true, "break": true, "builtins": true,
	"derivation": true, "derivationStrict": true, "dirOf": true, "false": true,
	"fetchGit": true, "fetchMercurial": true, "fetchTarball": true,
	"fetchTree": true, "fromTOML": true, "import": true, "isNull": true,
	"map": true, "null": true, "placeholder": true, "removeAttrs": true,
	"scopedImport": true, "throw": true, "toString": true, "true": true,
}

// global finds a global name, which is a builtin. It returns nil if there is
// none, so that with pkgs; fetchurl is pkgs.fetchurl.
func (ev *Evaluator) global(sym data.Symbol) *Value {
	if ev.globals == nil {
		ev.findGlobals()
	}
	if int(sym) >= len(ev.globals) {
		return nil
	}
	return ev.globals[sym]
}

// findGlobals fills ev.globals. The symbols of all global names are among the
// first, see internNixSymbols.
func (ev *Evaluator) findGlobals() {
	ev.globals = []*Value{}
	for _, a := range ev.BuiltinAttrSet().Attrs().All() {
		name := ev.Intern.Lookup(a.Sym)
		if !globalNames[name] {
			name = "__" + name
		}
		sym := int(ev.Intern.Intern(name))
		for len(ev.globals) <= sym {
			ev.globals = append(ev.globals, nil)
		}
		ev.globals[sym] = a.Value
	}
}

// age is less for a name whose symbol is older.
func (ev *Evaluator) age(name string) int { return int(ev.Intern.Intern(name)) }

func (ev *Evaluator) isGlobal(name string) bool { return ev.global(ev.Intern.Intern(name)) != nil }

// CheckVars gives the error for a variable of expr that nothing defines. Nix
// finds it before it evaluates anything, even in code that is never used. Like
// Nix's parser, it makes symbols of the names in expr.
func (ev *Evaluator) CheckVars(expr parser.Expr) error {
	ev.internNames(expr)
	return parser.CheckVars(expr, ev.isGlobal, ev.age)
}
