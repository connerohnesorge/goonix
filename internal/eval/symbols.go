// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"maps"
	"slices"
	"strings"
)

// Symbol is a number for the name of an attribute or a variable. The names of an
// evaluator have them in the order in which it first saw them.
type Symbol uint32

// symbolTable has the names by their symbols. The empty name is 0.
type symbolTable struct {
	names  []string
	values []*Value // of the names that symbolValue was called for
	byName map[string]Symbol
}

// Intern gives the symbol of name.
func (ev *Evaluator) Intern(name string) Symbol {
	t := &ev.symbols
	sym, ok := t.byName[name]
	if ok {
		return sym
	}
	if t.byName == nil {
		t.byName = map[string]Symbol{"": 0}
		t.names = []string{""}
		return ev.Intern(name)
	}
	sym = Symbol(len(t.names))
	t.names = append(t.names, name)
	t.byName[name] = sym
	return sym
}

func (ev *Evaluator) symbolName(sym Symbol) string { return ev.symbols.names[sym] }

// symbolValue is the name of sym as a string, which all uses share.
func (ev *Evaluator) symbolValue(sym Symbol) *Value {
	t := &ev.symbols
	if n := len(t.names); len(t.values) < n {
		t.values = append(t.values, make([]*Value, n-len(t.values))...)
	}
	if t.values[sym] == nil {
		t.values[sym] = Str(t.names[sym], 0)
	}
	return t.values[sym]
}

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
	"baseNameOf", "dirOf", "__readFile", "__findFile", "__hashFile", "__readFileType", "__readDir",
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
		ev.Intern(name)
	}
	for _, name := range slices.Concat(nixBuiltins, slices.Sorted(maps.Keys(ev.Builtins))) {
		ev.Intern(name)
		ev.Intern(strings.TrimPrefix(name, "__"))
	}
}
