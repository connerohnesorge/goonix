// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"fmt"
	"math"
	"runtime"
	"time"

	"github.com/connerohnesorge/goonix/internal/nixversion"
	"github.com/connerohnesorge/goonix/internal/parser"
)

// BuiltinFunc is the code of a builtin. It gets as many arguments as the
// builtin takes, none of them evaluated.
type BuiltinFunc func(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error)

// Builtin is an attribute of builtins: a function, or a value if Arity is 0.
// builtins itself is not one.
type Builtin struct {
	Name  string
	Arity int
	Fn    BuiltinFunc

	feature string // the experimental feature that it needs, or empty
}

// constant is a builtin that is the same value everywhere.
func constant(v *Value) BuiltinFunc {
	return func(*Evaluator, parser.Pos, []*Value) (*Value, error) { return v, nil }
}

func allBuiltins() []*Builtin {
	return []*Builtin{
		{Name: "currentSystem", Fn: constant(Str(currentSystemString(), 0))},
		{Name: "currentTime", Fn: func(*Evaluator, parser.Pos, []*Value) (*Value, error) { return Int(time.Now().Unix()), nil }},
		{Name: "derivation", Fn: builtinDerivation},
		{Name: "false", Fn: constant(Bool(false))},
		{Name: "langVersion", Fn: constant(Int(6))},
		{Name: "nixPath", Fn: builtinNixPath},
		{Name: "nixVersion", Fn: constant(Str(nixversion.Version, 0))},
		{Name: "null", Fn: constant(Null())},
		{Name: "storeDir", Fn: func(ev *Evaluator, pos parser.Pos, _ []*Value) (*Value, error) {
			return Str(ev.store.dir(), pos), nil
		}},
		{Name: "true", Fn: constant(Bool(true))},

		{Name: "abort", Arity: 1, Fn: builtinAbort},
		{Name: "add", Arity: 2, Fn: arithmetic(
			func(a, b int64) int64 { return a + b }, func(a, b float64) float64 { return a + b })},
		{Name: "addDrvOutputDependencies", Arity: 1, Fn: builtinAddDrvOutputDependencies},
		{Name: "addErrorContext", Arity: 2, Fn: builtinAddErrorContext},
		{Name: "all", Arity: 2, Fn: builtinAll},
		{Name: "any", Arity: 2, Fn: builtinAny},
		{Name: "appendContext", Arity: 2, Fn: builtinAppendContext},
		{Name: "attrNames", Arity: 1, Fn: builtinAttrNames},
		{Name: "attrValues", Arity: 1, Fn: builtinAttrValues},
		{Name: "baseNameOf", Arity: 1, Fn: builtinBaseNameOf},
		{Name: "bitAnd", Arity: 2, Fn: integerOp(func(a, b int64) int64 { return a & b })},
		{Name: "bitOr", Arity: 2, Fn: integerOp(func(a, b int64) int64 { return a | b })},
		{Name: "bitXor", Arity: 2, Fn: integerOp(func(a, b int64) int64 { return a ^ b })},
		{Name: "break", Arity: 1, Fn: builtinBreak},
		{Name: "catAttrs", Arity: 2, Fn: builtinCatAttrs},
		{Name: "ceil", Arity: 1, Fn: rounding(math.Ceil)},
		{Name: "compareVersions", Arity: 2, Fn: builtinCompareVersions},
		{Name: "concatLists", Arity: 1, Fn: builtinConcatLists},
		{Name: "concatMap", Arity: 2, Fn: builtinConcatMap},
		{Name: "concatStringsSep", Arity: 2, Fn: builtinConcatStringsSep},
		{Name: "convertHash", Arity: 1, Fn: builtinConvertHash},
		{Name: "deepSeq", Arity: 2, Fn: builtinDeepSeq},
		{Name: "derivationStrict", Arity: 1, Fn: builtinDerivationStrict},
		{Name: "dirOf", Arity: 1, Fn: builtinDirOf},
		{Name: "div", Arity: 2, Fn: builtinDiv},
		{Name: "elem", Arity: 2, Fn: builtinElem},
		{Name: "elemAt", Arity: 2, Fn: builtinElemAt},
		{Name: "fetchGit", Arity: 1, Fn: builtinFetchGit},
		{Name: "fetchMercurial", Arity: 1, Fn: builtinFetchMercurial},
		{Name: "fetchTarball", Arity: 1, Fn: builtinFetchTarball},
		{Name: "fetchTree", Arity: 1, Fn: builtinFetchTree, feature: "fetch-tree"},
		{Name: "fetchurl", Arity: 1, Fn: builtinFetchurl},
		{Name: "filter", Arity: 2, Fn: builtinFilter},
		{Name: "filterSource", Arity: 2, Fn: builtinFilterSource},
		{Name: "findFile", Arity: 2, Fn: builtinFindFile},
		{Name: "flakeRefToString", Arity: 1, Fn: builtinFlakeRefToString, feature: "flakes"},
		{Name: "floor", Arity: 1, Fn: rounding(math.Floor)},
		{Name: "foldl'", Arity: 3, Fn: builtinFoldlPrime},
		{Name: "fromJSON", Arity: 1, Fn: builtinFromJSON},
		{Name: "fromTOML", Arity: 1, Fn: builtinFromTOML},
		{Name: "functionArgs", Arity: 1, Fn: builtinFunctionArgs},
		{Name: "genList", Arity: 2, Fn: builtinGenList},
		{Name: "genericClosure", Arity: 1, Fn: builtinGenericClosure},
		{Name: "getAttr", Arity: 2, Fn: builtinGetAttr},
		{Name: "getContext", Arity: 1, Fn: builtinGetContext},
		{Name: "getEnv", Arity: 1, Fn: builtinGetEnv},
		{Name: "getFlake", Arity: 1, Fn: builtinGetFlake, feature: "flakes"},
		{Name: "groupBy", Arity: 2, Fn: builtinGroupBy},
		{Name: "hasAttr", Arity: 2, Fn: builtinHasAttr},
		{Name: "hasContext", Arity: 1, Fn: builtinHasContext},
		{Name: "hashFile", Arity: 2, Fn: builtinHashFile},
		{Name: "hashString", Arity: 2, Fn: builtinHashString},
		{Name: "head", Arity: 1, Fn: builtinHead},
		{Name: "import", Arity: 1, Fn: builtinImport},
		{Name: "intersectAttrs", Arity: 2, Fn: builtinIntersectAttrs},
		{Name: "isAttrs", Arity: 1, Fn: isType("set")},
		{Name: "isBool", Arity: 1, Fn: isType("bool")},
		{Name: "isFloat", Arity: 1, Fn: isType("float")},
		{Name: "isFunction", Arity: 1, Fn: isType("lambda")},
		{Name: "isInt", Arity: 1, Fn: isType("int")},
		{Name: "isList", Arity: 1, Fn: isType("list")},
		{Name: "isNull", Arity: 1, Fn: isType("null")},
		{Name: "isPath", Arity: 1, Fn: isType("path")},
		{Name: "isString", Arity: 1, Fn: isType("string")},
		{Name: "length", Arity: 1, Fn: builtinLength},
		{Name: "lessThan", Arity: 2, Fn: builtinLessThan},
		{Name: "listToAttrs", Arity: 1, Fn: builtinListToAttrs},
		{Name: "map", Arity: 2, Fn: builtinMap},
		{Name: "mapAttrs", Arity: 2, Fn: builtinMapAttrs},
		{Name: "match", Arity: 2, Fn: builtinMatch},
		{Name: "mul", Arity: 2, Fn: arithmetic(
			func(a, b int64) int64 { return a * b }, func(a, b float64) float64 { return a * b })},
		{Name: "parseDrvName", Arity: 1, Fn: builtinParseDrvName},
		{Name: "parseFlakeRef", Arity: 1, Fn: builtinParseFlakeRef, feature: "flakes"},
		{Name: "partition", Arity: 2, Fn: builtinPartition},
		{Name: "path", Arity: 1, Fn: builtinPath},
		{Name: "pathExists", Arity: 1, Fn: builtinPathExists},
		{Name: "placeholder", Arity: 1, Fn: builtinPlaceholder},
		{Name: "readDir", Arity: 1, Fn: builtinReadDir},
		{Name: "readFile", Arity: 1, Fn: builtinReadFile},
		{Name: "readFileType", Arity: 1, Fn: builtinReadFileType},
		{Name: "removeAttrs", Arity: 2, Fn: builtinRemoveAttrs},
		{Name: "replaceStrings", Arity: 3, Fn: builtinReplaceStrings},
		{Name: "scopedImport", Arity: 2, Fn: builtinScopedImport},
		{Name: "seq", Arity: 2, Fn: builtinSeq},
		{Name: "sort", Arity: 2, Fn: builtinSort},
		{Name: "split", Arity: 2, Fn: builtinSplit},
		{Name: "splitVersion", Arity: 1, Fn: builtinSplitVersion},
		{Name: "storePath", Arity: 1, Fn: builtinStorePath},
		{Name: "stringLength", Arity: 1, Fn: builtinStringLength},
		{Name: "sub", Arity: 2, Fn: arithmetic(
			func(a, b int64) int64 { return a - b }, func(a, b float64) float64 { return a - b })},
		{Name: "substring", Arity: 3, Fn: builtinSubstring},
		{Name: "tail", Arity: 1, Fn: builtinTail},
		{Name: "throw", Arity: 1, Fn: builtinThrow},
		{Name: "toFile", Arity: 2, Fn: builtinToFile},
		{Name: "toJSON", Arity: 1, Fn: builtinToJSON},
		{Name: "toPath", Arity: 1, Fn: builtinToPath},
		{Name: "toString", Arity: 1, Fn: builtinToString},
		{Name: "toXML", Arity: 1, Fn: builtinToXML},
		{Name: "trace", Arity: 2, Fn: builtinTrace},
		{Name: "traceVerbose", Arity: 2, Fn: second},
		{Name: "tryEval", Arity: 1, Fn: builtinTryEval},
		{Name: "typeOf", Arity: 1, Fn: builtinTypeOf},
		{Name: "unsafeDiscardOutputDependency", Arity: 1, Fn: builtinUnsafeDiscardOutputDependency},
		{Name: "unsafeDiscardStringContext", Arity: 1, Fn: builtinUnsafeDiscardStringContext},
		{Name: "unsafeGetAttrPos", Arity: 2, Fn: builtinUnsafeGetAttrPos},
		{Name: "warn", Arity: 2, Fn: builtinWarn},
		{Name: "zipAttrsWith", Arity: 2, Fn: builtinZipAttrsWith},
	}
}

// registerBuiltins sets the builtins that the enabled experimental features
// allow. As in Nix, builtins does not have the others.
func (ev *Evaluator) registerBuiltins() {
	ev.Builtins = make(map[string]*Builtin)
	for _, b := range allBuiltins() {
		if b.feature == "" || ev.xp[b.feature] {
			ev.Builtins[b.Name] = b
		}
	}
	ev.builtinsSet, ev.globals = nil, nil
}

// BuiltinAttrSet is the value of builtins.
func (ev *Evaluator) BuiltinAttrSet() *Value {
	if ev.builtinsSet != nil {
		return ev.builtinsSet
	}
	set := Attrs(&AttrSet{})
	put := func(name string, v *Value) {
		set.Attrs().put(Attr{Sym: ev.Intern(name), Value: v})
	}
	put("builtins", set)
	var values []*Value
	for name, b := range ev.Builtins {
		v := builtinValue(b)
		if b.Arity == 0 {
			v = lazy(0, func(ev *Evaluator) (*Value, error) { return b.Fn(ev, 0, nil) })
			values = append(values, v)
		}
		put(name, v)
	}
	// They have a value from the start, but derivation.nix uses other builtins.
	ev.builtinsSet = set
	for _, v := range values {
		if _, err := ev.forceValue(v); err != nil {
			panic(fmt.Sprintf("builtins: %v", err)) // derivation.nix is broken
		}
	}
	return set
}

func currentSystemString() string {
	return hostSystem(runtime.GOARCH, runtime.GOOS)
}

// hostSystem is Nix's system string for a Go arch and OS: the CPU as
// nixpkgs' systems.parse names it, then the kernel. Windows is
// x86_64-windows / aarch64-windows, as NovaNix and nixpkgs spell it.
func hostSystem(goarch, goos string) string {
	cpu := goarch
	switch goarch {
	case "amd64":
		cpu = "x86_64"
	case "arm64":
		cpu = "aarch64"
	case "386":
		cpu = "i686"
	case "arm":
		cpu = "armv7l"
	case "riscv64":
		cpu = "riscv64"
	case "ppc64le":
		cpu = "powerpc64le"
	}
	return cpu + "-" + goos
}
