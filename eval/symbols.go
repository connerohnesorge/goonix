// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"maps"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
)

// Nix fills the scope of a let, a rec or a function's defaults in the order of
// its symbols, which is the order in which they came up first. A variable that
// is bound to a name whose turn is still to come is a value of its own there.
// Bound to an earlier name, it is that name's value. Printing shows the
// difference, as <CODE> and «repeated».

// nixSymbols are the symbols that Nix makes before it parses anything.
var nixSymbols = []string{
	"outPath", "drvPath", "type", "meta", "name", "value", "system", "__overrides", "outputs", "outputName",
	"__ignoreNulls", "file", "line", "column", "__functor", "__toString", "right", "wrong", "__structuredAttrs",
	"allowedReferences", "allowedRequisites", "disallowedReferences", "disallowedRequisites", "maxSize",
	"maxClosureSize", "builder", "args", "__contentAddressed", "__impure", "outputHash", "outputHashAlgo",
	"outputHashMode", "recurseForDerivations", "description", "self", "", "startSet", "operator", "key", "path",
	"prefix", "outputSpecified", "__sub", "__lessThan", "__mul", "__div", "or", "__findFile", "__nixPath", "body",
}

// nixBuiltins are the builtins in the order in which Nix adds them, under their
// global names. Those that are not in its primops.cc come last.
var nixBuiltins = []string{
	"builtins", "true", "false", "null", "__currentTime", "__currentSystem", "__nixVersion", "__storeDir",
	"__langVersion", "__traceVerbose", "__nixPath", "scopedImport", "import", "__typeOf", "isNull",
	"__isFunction", "__isInt", "__isFloat", "__isString", "__isBool", "__isPath", "__genericClosure", "break",
	"abort", "throw", "__addErrorContext", "__ceil", "__floor", "__tryEval", "__getEnv", "__seq", "__deepSeq",
	"__trace", "__warn", "derivationStrict", "placeholder", "__toPath", "__storePath", "__pathExists",
	"baseNameOf", "dirOf", "__readFile", "__findFile", "__hashFile", "__readFileType", "__readDir", "__outputOf",
	"__toXML", "__toJSON", "__fromJSON", "__toFile", "__filterSource", "__path", "__attrNames", "__attrValues",
	"__getAttr", "__unsafeGetAttrPos", "__hasAttr", "__isAttrs", "removeAttrs", "__listToAttrs",
	"__intersectAttrs", "__catAttrs", "__functionArgs", "__mapAttrs", "__zipAttrsWith", "__isList", "__elemAt",
	"__head", "__tail", "map", "__filter", "__elem", "__concatLists", "__length", "__foldl'", "__any", "__all",
	"__genList", "__sort", "__partition", "__groupBy", "__concatMap", "__add", "__sub", "__mul", "__div",
	"__bitAnd", "__bitOr", "__bitXor", "__lessThan", "toString", "__substring", "__stringLength", "__hashString",
	"__convertHash", "__match", "__split", "__concatStringsSep", "__replaceStrings", "__parseDrvName",
	"__compareVersions", "__splitVersion",
}

// internNixSymbols makes the symbols that Nix has from the start.
func (ev *Evaluator) internNixSymbols() {
	for _, name := range nixSymbols {
		ev.Intern.Intern(name)
	}
	for _, name := range slices.Concat(nixBuiltins, slices.Sorted(maps.Keys(ev.Builtins))) {
		ev.Intern.Intern(name)
		ev.Intern.Intern(strings.TrimPrefix(name, "__"))
	}
}

// internNames makes symbols of the names in a file or expression, before
// anything in it is evaluated.
func (ev *Evaluator) internNames(expr parser.Expr) {
	parser.Names(expr, func(name string) { ev.Intern.Intern(name) })
}

// refersAhead reports whether t is a variable bound in the scope that it looks
// in, to a name whose turn is not before its own.
func (ev *Evaluator) refersAhead(t *Thunk, e *parser.Var) bool {
	ref := ev.Intern.Intern(e.Name)
	if t.env == nil {
		return false
	}
	if _, ok := t.env.local(ref); !ok {
		return false
	}
	own, ok := t.env.nameOf(t)
	return ok && ref >= own
}

// nameOf returns the name that t is bound to in this frame.
func (e *Env) nameOf(t *Thunk) (data.Symbol, bool) {
	for i := range e.vars {
		if e.vars[i].b.Thunk == t {
			return e.vars[i].sym, true
		}
	}
	for sym, b := range e.big {
		if b.Thunk == t {
			return sym, true
		}
	}
	return 0, false
}
