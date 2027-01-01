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
	"unsafe"

	"github.com/connerohnesorge/goonix/internal/parser"
)

// Env is a scope: that of a function, a let, a rec or a with, or of
// scopedImport. After it in memory are its slots, for the values of its names.
// parser.Resolve decides which name has which slot, so there is no check here
// that a slot exists.
type Env struct {
	up *Env // the scope around it
}

// newEnv makes a scope with n slots inside of up.
func newEnv(up *Env, n int) *Env {
	words := make([]unsafe.Pointer, 1+n)
	e := (*Env)(unsafe.Pointer(unsafe.SliceData(words)))
	e.up = up
	return e
}

func (e *Env) slot(i int) **Value {
	return (**Value)(unsafe.Add(unsafe.Pointer(e), uintptr(1+i)*unsafe.Sizeof(e)))
}

// newWithEnv makes the scope of a with. It has two slots: the set, and the scope
// of the with around this one.
func newWithEnv(up *Env, attrs *Value, outer *Env) *Env {
	e := newEnv(up, 2)
	*e.slot(0) = attrs
	*e.outerWith() = outer
	return e
}

func (e *Env) outerWith() **Env { return (**Env)(unsafe.Pointer(e.slot(1))) }

// ancestor is the scope n scopes further out.
func (e *Env) ancestor(n uint32) *Env {
	for ; n > 0; n-- {
		e = e.up
	}
	return e
}

// lookup finds a variable without evaluating anything. It returns nil if that is
// not possible, because the variable comes from a with or its scope is still
// being made.
func (ev *Evaluator) lookup(v *parser.Var, env *Env) *Value {
	switch {
	case v.Slot >= 0:
		return *env.ancestor(v.Level).slot(int(v.Slot))
	case v.Slot == parser.SlotGlobal:
		return ev.global(Symbol(v.Sym))
	}
	return nil
}

func (ev *Evaluator) evalVar(v *parser.Var, env *Env) (*Value, error) {
	if v.Slot != parser.SlotWith {
		return ev.lookup(v, env), nil
	}
	for with := env.ancestor(v.Level); with != nil; with = *with.outerWith() {
		set, err := ev.forceAttrs(*with.slot(0), 0)
		if err != nil {
			return nil, err
		}
		if a := set.Attrs().Get(Symbol(v.Sym)); a != nil {
			return a.Value, nil
		}
	}
	return nil, evalErr(v.P, "undefined variable '%s'", v.Name)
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
func (ev *Evaluator) global(sym Symbol) *Value {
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
	builtins := ev.BuiltinAttrSet() // this needs the global names itself
	ev.globals = nil
	for _, a := range builtins.Attrs().All() {
		name := ev.symbolName(a.Sym)
		if !globalNames[name] {
			name = "__" + name
		}
		sym := int(ev.Intern(name))
		for len(ev.globals) <= sym {
			ev.globals = append(ev.globals, nil)
		}
		ev.globals[sym] = a.Value
	}
}

// CheckVars gives the error for a variable of expr that nothing defines. Nix
// finds it before it evaluates anything, even in code that is never used. Like
// Nix's parser, it makes symbols of the names in expr.
func (ev *Evaluator) CheckVars(expr parser.Expr) error { return ev.resolve(expr, nil) }

// resolve prepares expr for an evaluation in a scope with the names in root.
func (ev *Evaluator) resolve(expr parser.Expr, root []uint32) error {
	parser.Names(expr, func(name string) uint32 { return uint32(ev.Intern(name)) })
	return parser.Resolve(expr, root, func(sym uint32) bool { return ev.global(Symbol(sym)) != nil })
}

// evalSource evaluates an expression that is part of goonix.
func (ev *Evaluator) evalSource(name, src string) (*Value, error) {
	expr, err := parser.ParseSource(name, src)
	if err != nil {
		return nil, err
	}
	if err := ev.CheckVars(expr); err != nil {
		return nil, err
	}
	return ev.evalExpr(expr, nil)
}
