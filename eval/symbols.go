// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
)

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
// global names, and then the names in its derivation.nix.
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
	"__unsafeDiscardStringContext", "__hasContext", "__unsafeDiscardOutputDependency",
	"__addDrvOutputDependencies", "__getContext", "__appendContext", "fetchMercurial", "fetchTree", "__fetchurl",
	"fetchTarball", "fetchGit", "fromTOML", "__parseFlakeRef", "__flakeRefToString", "__getFlake", "derivation",
	"strict", "drvAttrs", "commonAttrs", "outputsList", "x", "outputToAttrListElement",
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

// scopeFiller binds the names of a scope as Nix does, which fills it in the order
// of its symbols, the oldest first. The order only counts for a name that is
// bound to another one of the same scope: y in let x = f 1; y = x; in y. If x is
// the older one, y is the value of x. If not, y is a value of its own that is
// not evaluated yet. Printing shows the difference, as «repeated» and <CODE>,
// and so does == on functions.
type scopeFiller struct {
	ev        *Evaluator
	env       *Env
	defines   func(name string) bool // the names of the scope, or nil if it makes none
	overrides bool                   // no name is the value of another one
	aliases   []alias
}

// alias is a name that stands for the value of an older one.
type alias struct {
	sym, of data.Symbol
	pos     *parser.Pos
}

// sibling reports whether e is a variable that the scope itself defines.
func (s *scopeFiller) sibling(e parser.Expr) (*parser.Var, bool) {
	v, ok := e.(*parser.Var)
	return v, ok && s.defines != nil && s.defines(v.Name)
}

// bind calls put with the binding of sym to e, now or in finish.
func (s *scopeFiller) bind(sym data.Symbol, e parser.Expr, pos *parser.Pos, put func(data.Symbol, AttrBinding)) {
	if s.overrides {
		put(sym, binding(thunkOf(e, s.env), pos))
		return
	}
	v, ok := s.sibling(e)
	if !ok {
		put(sym, binding(s.ev.maybeThunk(e, s.env), pos))
		return
	}
	if of := s.ev.Intern.Intern(v.Name); of < sym {
		s.aliases = append(s.aliases, alias{sym, of, pos})
		return
	}
	put(sym, binding(thunkOf(e, s.env), pos))
}

// finish binds the aliases, once all other names are there. An alias of an alias
// comes after it.
func (s *scopeFiller) finish(put func(data.Symbol, AttrBinding)) {
	slices.SortFunc(s.aliases, func(a, b alias) int { return cmp.Compare(a.sym, b.sym) })
	for _, a := range s.aliases {
		b, _ := s.env.local(a.of)
		put(a.sym, binding(b.unforced(), a.pos))
	}
}
