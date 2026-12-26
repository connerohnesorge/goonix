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

func (e *Env) bindThunk(sym data.Symbol, t *Thunk) {
	e.set(sym, AttrBinding{Thunk: t})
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

func (ev *Evaluator) lookupEnv(env *Env, sym data.Symbol) (*AttrBinding, bool, error) {
	// Nix ExprVar: lexical scopes, then static builtins, then innermost-first `with`.
	for cur := env; cur != nil; cur = cur.Parent {
		if b, ok := cur.local(sym); ok {
			return b, true, nil
		}
	}
	if name := ev.Intern.Lookup(sym); name != "" {
		// true, false and null are base-environment variables: a let or
		// function argument can shadow them, a with cannot.
		switch name {
		case "true":
			return &AttrBinding{Value: Bool(true)}, true, nil
		case "false":
			return &AttrBinding{Value: Bool(false)}, true, nil
		case "null":
			return &AttrBinding{Value: Null()}, true, nil
		}
		if b, ok := ev.globalBuiltin(name); ok {
			// __nixPath, __storeDir, __currentSystem and the like are
			// values, not functions.
			if b.Nullary {
				v, err := b.Fn(ev, parser.Pos{}, nil)
				if err != nil {
					return nil, false, err
				}
				return &AttrBinding{Value: v}, true, nil
			}
			return &AttrBinding{Value: &Value{Kind: VKBuiltin, Builtin: b}}, true, nil
		}
	}
	for cur := env; cur != nil; cur = cur.Parent {
		if cur.With == nil {
			continue
		}
		w, err := ev.forceWHNF(cur.With, parser.Pos{})
		if err != nil {
			return nil, false, err
		}
		if w == nil || w.Kind != VKAttrs {
			continue
		}
		if v, ok := getAttr(w, sym); ok {
			return &AttrBinding{Value: v}, true, nil
		}
	}
	return nil, false, nil
}

func getAttr(v *Value, sym data.Symbol) (*Value, bool) {
	if v == nil || v.Kind != VKAttrs || v.Attrs == nil {
		return nil, false
	}
	b, ok := v.Attrs.Binds[sym]
	if !ok || b == nil {
		return nil, false
	}
	if b.Thunk != nil {
		return Deferred(b.Thunk), true
	}
	if b.Value != nil {
		return b.Value, true
	}
	return nil, false
}

// globalNames are the builtins Nix 2.24.9 puts in the base environment under
// their own name. Every other builtin x is global only as __x. builtins,
// true, false and null are bound elsewhere.
var globalNames = map[string]bool{
	"abort": true, "baseNameOf": true, "break": true, "derivation": true,
	"derivationStrict": true, "dirOf": true, "fetchGit": true,
	"fetchMercurial": true, "fetchTarball": true, "fetchTree": true,
	"fromTOML": true, "import": true, "isNull": true, "map": true,
	"placeholder": true, "removeAttrs": true, "scopedImport": true,
	"throw": true, "toString": true,
}

// globalBuiltin resolves a free variable against the base environment the
// way Nix does, so that `with pkgs; fetchurl` finds pkgs.fetchurl rather
// than builtins.fetchurl.
func (ev *Evaluator) globalBuiltin(name string) (*Builtin, bool) {
	if globalNames[name] {
		b, ok := ev.Builtins[name]
		return b, ok
	}
	if base, ok := strings.CutPrefix(name, "__"); ok && !globalNames[base] && base != "builtins" {
		b, ok := ev.Builtins[base]
		return b, ok
	}
	return nil, false
}

// isGlobal reports whether Nix's base environment defines name.
func (ev *Evaluator) isGlobal(name string) bool {
	switch name {
	case "builtins", "true", "false", "null":
		return true
	}
	_, ok := ev.globalBuiltin(name)
	return ok
}

// CheckVars gives the error for a variable of expr that nothing defines. Nix
// finds it before it evaluates anything, even in code that is never used. Like
// Nix's parser, it makes symbols of the names in expr.
func (ev *Evaluator) CheckVars(expr parser.Expr) error {
	ev.internNames(expr)
	return parser.CheckVars(expr, ev.isGlobal)
}
