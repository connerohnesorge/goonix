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
	"strings"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
)

// Env is a lexical environment frame.
type Env struct {
	Parent *Env
	// Static bindings from let/rec/lambda. Most frames hold a few names (a
	// function argument, a small let), kept inline in vars; a frame that
	// grows past envMapAt names moves them to big.
	vars []envVar
	big  map[data.Symbol]*AttrBinding
	// Dynamic layer from `with` (attrs value, looked up after the vars).
	With *Value
}

type envVar struct {
	sym data.Symbol
	b   AttrBinding
}

const envMapAt = 8

// NewEnv returns an empty environment.
func NewEnv() *Env {
	return &Env{}
}

func (e *Env) extend() *Env {
	return &Env{Parent: e}
}

func (e *Env) bind(sym data.Symbol, v *Value) {
	e.set(sym, AttrBinding{Value: v})
}

func (e *Env) set(sym data.Symbol, b AttrBinding) {
	if e.big != nil {
		e.big[sym] = &b
		return
	}
	for i := range e.vars {
		if e.vars[i].sym == sym {
			e.vars[i].b = b
			return
		}
	}
	if len(e.vars) < envMapAt {
		e.vars = append(e.vars, envVar{sym, b})
		return
	}
	e.big = make(map[data.Symbol]*AttrBinding, 2*envMapAt)
	for i := range e.vars {
		e.big[e.vars[i].sym] = &e.vars[i].b
	}
	e.vars = nil
	e.big[sym] = &b
}

// local returns the binding of sym in this frame only.
func (e *Env) local(sym data.Symbol) (*AttrBinding, bool) {
	if e.big != nil {
		b, ok := e.big[sym]
		return b, ok
	}
	for i := range e.vars {
		if e.vars[i].sym == sym {
			return &e.vars[i].b, true
		}
	}
	return nil, false
}

func (e *Env) lookup(sym data.Symbol) (*AttrBinding, bool) {
	for cur := e; cur != nil; cur = cur.Parent {
		if b, ok := cur.local(sym); ok {
			return b, true
		}
	}
	return nil, false
}

// lookupEnv finds a variable: first in the scopes around it, then among the
// global names, and last in the sets of with, the innermost first. It returns
// nil if nothing defines it.
func (ev *Evaluator) lookupEnv(env *Env, sym data.Symbol) (*AttrBinding, error) {
	if b, ok := env.lookup(sym); ok {
		return b, nil
	}
	if b := ev.global(ev.Intern.Lookup(sym)); b != nil {
		return b, nil
	}
	for cur := env; cur != nil; cur = cur.Parent {
		if cur.With == nil {
			continue
		}
		w, err := ev.forceAttrs(cur.With, parser.Pos{})
		if err != nil {
			return nil, err
		}
		if b := w.Attrs.Binds[sym]; b != nil {
			return b, nil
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
func (ev *Evaluator) global(name string) *AttrBinding {
	if !globalNames[name] {
		base, ok := strings.CutPrefix(name, "__")
		if !ok || globalNames[base] {
			return nil
		}
		name = base
	}
	return ev.BuiltinAttrSet().Attrs.Binds[ev.Intern.Intern(name)]
}

// age is less for a name whose symbol is older.
func (ev *Evaluator) age(name string) int { return int(ev.Intern.Intern(name)) }

func (ev *Evaluator) isGlobal(name string) bool { return ev.global(name) != nil }

// CheckVars gives the error for a variable of expr that nothing defines. Nix
// finds it before it evaluates anything, even in code that is never used. Like
// Nix's parser, it makes symbols of the names in expr.
func (ev *Evaluator) CheckVars(expr parser.Expr) error {
	ev.internNames(expr)
	return parser.CheckVars(expr, ev.isGlobal, ev.age)
}
