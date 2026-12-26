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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	stdsort "sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/internal/nixversion"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/nix-community/go-nix/pkg/nixhash"
	"github.com/nix-community/go-nix/pkg/storepath"
)

// Builtin is a primitive function registered on the global builtin attrset.
type Builtin struct {
	Name    string
	Nullary bool // auto-apply when selected as an attribute (e.g. nixVersion)
	Fn      func(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error)
}

func (ev *Evaluator) registerBuiltins() {
	register := func(name string, fn func(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error)) {
		ev.Builtins[name] = &Builtin{Name: name, Fn: fn}
	}
	registerNullary := func(name string, fn func(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error)) {
		ev.Builtins[name] = &Builtin{Name: name, Nullary: true, Fn: fn}
	}

	register("import", builtinImport)
	register("toString", builtinToString)
	register("map", builtinMap)
	register("concatMap", builtinConcatMap)
	register("filter", builtinFilter)
	register("sort", builtinSort)
	register("foldl'", builtinFoldlPrime)
	register("attrNames", builtinAttrNames)
	register("catAttrs", builtinCatAttrs)
	register("getAttr", builtinGetAttr)
	register("hasAttr", builtinHasAttr)
	register("removeAttrs", builtinRemoveAttrs)
	register("intersectAttrs", builtinIntersectAttrs)
	register("listToAttrs", builtinListToAttrs)
	register("seq", builtinSeq)
	register("deepSeq", builtinDeepSeq)
	register("tryEval", builtinTryEval)
	register("throw", builtinThrow)
	register("abort", builtinAbort)
	register("trace", builtinTrace)
	register("getEnv", builtinGetEnv)
	register("pathExists", builtinPathExists)
	register("readFile", builtinReadFile)
	register("readDir", builtinReadDir)
	register("hashString", builtinHashString)
	register("match", builtinMatch)
	register("split", builtinSplit)
	register("replaceStrings", builtinReplaceStrings)
	register("fromJSON", builtinFromJSON)
	register("toJSON", builtinToJSON)
	register("storePath", builtinStorePath)
	register("placeholder", builtinPlaceholder)
	register("derivationStrict", builtinDerivationStrict)
	register("derivation", builtinDerivation)
	register("getContext", builtinGetContext)
	register("appendContext", builtinAppendContext)
	register("toFile", builtinToFile)
	register("path", builtinPath)
	register("filterSource", builtinFilterSource)
	registerNullary("nixPath", builtinNixPath)
	register("findFile", builtinFindFile)
	registerNullary("storeDir", builtinStoreDir)
	registerNullary("nixVersion", builtinNixVersion)
	register("compareVersions", builtinCompareVersions)
	register("splitVersion", builtinSplitVersion)
	register("lessThan", builtinLessThan)
	register("add", builtinAdd)
	register("sub", builtinSub)
	registerNullary("currentSystem", builtinCurrentSystem)
	register("fetchurl", builtinFetchurl)
	register("length", builtinLength)
	register("isList", builtinIsList)
	register("isInt", builtinIsInt)
	register("isFloat", builtinIsFloat)
	register("isString", builtinIsString)
	register("isAttrs", builtinIsAttrs)
	register("isFunction", builtinIsFunction)
	register("isPath", builtinIsPath)
	register("typeOf", builtinTypeOf)
	register("substring", builtinSubstring)
	register("stringLength", builtinStringLength)
	register("concatStringsSep", builtinConcatStringsSep)
	register("parseDrvName", builtinParseDrvName)
	register("unsafeDiscardStringContext", builtinUnsafeDiscardStringContext)
	register("head", builtinHead)
	register("tail", builtinTail)
	register("elemAt", builtinElemAt)
	register("concatLists", builtinConcatLists)
	register("elem", builtinElem)
	register("all", builtinAll)
	register("any", builtinAny)
	register("genList", builtinGenList)
	register("mapAttrs", builtinMapAttrs)
	register("attrValues", builtinAttrValues)
	register("zipAttrsWith", builtinZipAttrsWith)
	register("genericClosure", builtinGenericClosure)
	register("isBool", builtinIsBool)
	register("bitAnd", builtinBitAnd)
	register("bitOr", builtinBitOr)
	register("bitXor", builtinBitXor)
	register("baseNameOf", builtinBaseNameOf)
	register("dirOf", builtinDirOf)
	register("mul", builtinMul)
	register("div", builtinDiv)
	register("unsafeGetAttrPos", builtinUnsafeGetAttrPos)
	register("functionArgs", builtinFunctionArgs)
	register("addErrorContext", builtinAddErrorContext)
	ev.registerExtendedBuiltins()
}

// BuiltinAttrSet returns an attribute set of all registered builtins.
func (ev *Evaluator) BuiltinAttrSet() *Value {
	// One set per evaluator: every import binds builtins, and the set
	// never changes after it is built.
	if ev.builtinsSet != nil {
		return ev.builtinsSet
	}
	av := Attrs(false)
	for name, b := range ev.Builtins {
		bind := &AttrBinding{Value: &Value{Kind: VKBuiltin, Builtin: b}}
		if b.Nullary {
			// nixVersion, storeDir and the like are values, not functions.
			bind = &AttrBinding{Thunk: &Thunk{lazy: func(ev *Evaluator) (*Value, error) {
				return b.Fn(ev, parser.Pos{}, nil)
			}}}
		}
		av.Attrs.Binds[ev.Intern.Intern(name)] = bind
	}
	ev.builtinsSet = av
	return av
}

func arity(pos parser.Pos, args []*Value, n int) error {
	if len(args) != n {
		return evalErr(pos, "expected %d arguments, got %d", n, len(args))
	}
	return nil
}

func builtinImport(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return nil, evalErr(pos, "expected 1 or 2 arguments, got %d", len(args))
	}
	path, err := ev.importPathArg(args[0], pos)
	if err != nil {
		return nil, err
	}
	moduleVal, err := ev.importModule(path)
	if err != nil {
		return nil, err
	}
	if len(args) == 1 {
		return moduleVal, nil
	}
	return ev.applyCall(moduleVal, args[1], pos)
}

func (ev *Evaluator) importModule(path string) (*Value, error) {
	if cached, ok := ev.importCache[path]; ok {
		return cached, nil
	}
	expr, err := parser.ParseFile(path)
	if err != nil {
		return nil, err
	}
	prev := ev.curFile
	ev.curFile = path
	defer func() { ev.curFile = prev }()
	env := NewEnv()
	env.bind(ev.Intern.Intern("builtins"), ev.BuiltinAttrSet())
	ev.bindCorepkgsEnv(env)
	moduleVal, err := ev.evalExpr(expr, env)
	if err != nil {
		return nil, err
	}
	ev.importCache[path] = moduleVal
	return moduleVal, nil
}

func (ev *Evaluator) bindCorepkgsEnv(env *Env) {
	for _, name := range []string{"derivation", "baseNameOf", "toString", "dirOf"} {
		if b, ok := ev.Builtins[name]; ok {
			env.bind(ev.Intern.Intern(name), &Value{Kind: VKBuiltin, Builtin: b})
		}
	}
}

// importPathArg forces the argument of import or scopedImport. Like Nix's
// coerceToPath, a string must already be an absolute path: a relative path
// literal was made absolute when it was evaluated, but a string such as
// "./b.nix" is an error rather than a guess about the current file.
func (ev *Evaluator) importPathArg(v *Value, pos parser.Pos) (string, error) {
	fv, err := ev.forceValue(v)
	if err != nil {
		return "", err
	}
	path, err := ev.forceString(fv)
	if err != nil {
		return "", err
	}
	if fv.Kind == VKString && !filepath.IsAbs(path) {
		return "", evalErr(pos, "string '%s' doesn't represent an absolute path", path)
	}
	return resolveImportPath(path), nil
}

func resolveImportPath(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return path
	}
	if st.IsDir() {
		return filepath.Join(path, "default.nix")
	}
	return path
}

func builtinToString(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	sv, err := ev.coerceToString(args[0], CoerceContext{Mode: CoerceString, Pos: pos, CopyPaths: false})
	if err != nil {
		return nil, err
	}
	return StrWithContext(sv.String, copyStringContext(sv.Ctx), pos), nil
}

func builtinMap(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return List(), nil // the function is not evaluated
	}
	f, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	out := make([]*Value, len(list))
	for i, el := range list {
		out[i] = ev.deferredApplyCall(f, el, pos)
	}
	return List(out...), nil
}

func builtinConcatMap(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	f, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	var out []*Value
	for _, el := range list {
		r := ev.deferredApplyCall(f, el, pos)
		sub, err := forceList(ev, pos, r)
		if err != nil {
			return nil, err
		}
		out = append(out, sub...)
	}
	return List(out...), nil
}

func (ev *Evaluator) applyCall(f, arg *Value, pos parser.Pos) (*Value, error) {
	return ev.applyCallable(f, arg, pos)
}

func builtinFilter(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	elems, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	if len(elems) == 0 {
		return List(), nil // the function is not evaluated
	}
	pred, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	var out []*Value
	for _, el := range elems {
		r, err := ev.applyCall(pred, el, pos)
		if err != nil {
			return nil, err
		}
		b, err := ev.forceBool(ev, r, nil)
		if err != nil {
			return nil, err
		}
		if b {
			out = append(out, el)
		}
	}
	return List(out...), nil
}

func builtinSort(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return List(), nil // the function is not evaluated
	}
	comp, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	items := append([]*Value{}, list...)
	var failed error
	stdsort.SliceStable(items, func(i, j int) bool {
		if failed != nil {
			return false
		}
		r, err := ev.applyCall2(comp, items[i], items[j], pos)
		if err != nil {
			failed = err
			return false
		}
		b, err := ev.forceBool(ev, r, nil)
		if err != nil {
			failed = err
			return false
		}
		return b
	})
	if failed != nil {
		return nil, failed
	}
	return List(items...), nil
}

func builtinFoldlPrime(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 3); err != nil {
		return nil, err
	}
	op, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	acc := args[1]
	list, err := forceList(ev, pos, args[2])
	if err != nil {
		return nil, err
	}
	for _, el := range list {
		r, err := ev.applyCall2(op, acc, el, pos)
		if err != nil {
			return nil, err
		}
		acc, err = ev.forceValue(r)
		if err != nil {
			return nil, err
		}
	}
	return acc, nil
}

func (ev *Evaluator) applyCall2(f, a, b *Value, pos parser.Pos) (*Value, error) {
	r, err := ev.applyCallable(f, a, pos)
	if err != nil {
		return nil, err
	}
	return ev.applyCallable(r, b, pos)
}

func builtinAttrNames(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	var names []string
	for sym := range set.Attrs.Binds {
		names = append(names, ev.Intern.Lookup(sym))
	}
	// sort for stability
	stdsort.Strings(names)
	elems := make([]*Value, len(names))
	for i, n := range names {
		elems[i] = Str(n, pos)
	}
	return List(elems...), nil
}

func builtinCatAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	name, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	sym := ev.Intern.Intern(name)
	var out []*Value
	for _, el := range list {
		set, err := ev.forceAttrs(el, pos)
		if err != nil {
			continue
		}
		if b := set.Attrs.Binds[sym]; b != nil {
			if b.Thunk != nil {
				out = append(out, Deferred(b.Thunk))
			} else {
				out = append(out, b.Value)
			}
		}
	}
	return List(out...), nil
}

func builtinGetAttr(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	name, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	set, err := ev.forceAttrs(args[1], pos)
	if err != nil {
		return nil, err
	}
	sym := ev.Intern.Intern(name)
	b, ok := set.Attrs.Binds[sym]
	if !ok {
		return nil, evalErr(pos, "attribute %q missing", name)
	}
	if b.Thunk != nil {
		return Deferred(b.Thunk), nil
	}
	return b.Value, nil
}

func builtinHasAttr(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	name, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	set, err := ev.forceAttrs(args[1], pos)
	if err != nil {
		return nil, err
	}
	sym := ev.Intern.Intern(name)
	_, ok := set.Attrs.Binds[sym]
	return Bool(ok), nil
}

func builtinRemoveAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	names, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	out := Attrs(false)
removeLoop:
	for sym, bind := range set.Attrs.Binds {
		name := ev.Intern.Lookup(sym)
		for _, el := range names {
			s, err := ev.forceString(el)
			if err != nil {
				return nil, err
			}
			if s == name {
				continue removeLoop
			}
		}
		out.Attrs.Binds[sym] = bind
	}
	return out, nil
}

func builtinIntersectAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	lbinds, err := ev.attrsBindingMap(args[0], pos)
	if err != nil {
		return nil, err
	}
	rbinds, err := ev.attrsBindingMap(args[1], pos)
	if err != nil {
		return nil, err
	}
	out := Attrs(false)
	for sym := range lbinds {
		if bind, ok := rbinds[sym]; ok {
			out.Attrs.Binds[sym] = bind
		}
	}
	return out, nil
}

// attrsBindingMap returns attr bindings without forcing every attribute value.
func (ev *Evaluator) attrsBindingMap(v *Value, pos parser.Pos) (map[data.Symbol]*AttrBinding, error) {
	av, err := ev.forceAttrs(v, pos)
	if err != nil {
		return nil, err
	}
	if av.Attrs == nil {
		return make(map[data.Symbol]*AttrBinding), nil
	}
	return av.Attrs.Binds, nil
}

func builtinListToAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[0])
	if err != nil {
		return nil, err
	}
	out := Attrs(false)
	for _, el := range list {
		item, err := ev.forceAttrs(el, pos)
		if err != nil {
			return nil, err
		}
		nameSym := ev.Intern.Intern("name")
		valSym := ev.Intern.Intern("value")
		nb, ok := item.Attrs.Binds[nameSym]
		if !ok {
			return nil, evalErr(pos, "missing name attribute")
		}
		nv := nb.Value
		if nb.Thunk != nil {
			if nv, err = ev.forceThunk(nb.Thunk); err != nil {
				return nil, err
			}
		}
		ns, err := ev.forceString(nv)
		if err != nil {
			return nil, err
		}
		// The first of two equal names wins, and Nix does not look for a value
		// in the second.
		sym := ev.Intern.Intern(ns)
		if _, dup := out.Attrs.Binds[sym]; dup {
			continue
		}
		vb, ok := item.Attrs.Binds[valSym]
		if !ok {
			return nil, evalErr(pos, "missing value attribute")
		}
		// Nix reports the position of the `value` attribute.
		if vb.Thunk != nil {
			out.Attrs.Binds[sym] = &AttrBinding{Thunk: vb.Thunk, Pos: vb.Pos}
		} else {
			out.Attrs.Binds[sym] = &AttrBinding{Value: vb.Value, Pos: vb.Pos}
		}
	}
	return out, nil
}

func builtinSeq(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	if _, err := ev.forceValue(args[0]); err != nil {
		return nil, err
	}
	return args[1], nil
}

func builtinDeepSeq(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	if err := ev.deepForce(args[0], make(map[any]bool)); err != nil {
		return nil, err
	}
	return args[1], nil
}

// listID identifies a list by its elements' memory.
type listID struct {
	first **Value
	n     int
}

// deepForce forces v and all it contains. As in Nix, seen holds the sets and
// lists already reached, so that a value containing itself ends. Attributes are
// forced in symbol order, so that a set with two bad attributes always gives the
// same error.
func (ev *Evaluator) deepForce(v *Value, seen map[any]bool) error {
	fv, err := ev.forceValue(v)
	if err != nil {
		return err
	}
	switch fv.Kind {
	case VKList:
		if len(fv.List) == 0 {
			return nil
		}
		id := listID{&fv.List[0], len(fv.List)}
		if seen[id] {
			return nil
		}
		seen[id] = true
		for _, el := range fv.List {
			if err := ev.deepForce(el, seen); err != nil {
				return err
			}
		}
	case VKAttrs:
		if seen[fv.Attrs] {
			return nil
		}
		seen[fv.Attrs] = true
		for _, sym := range slices.Sorted(maps.Keys(fv.Attrs.Binds)) {
			val, err := ev.attrsBindingForce(fv.Attrs.Binds[sym])
			if err != nil {
				return err
			}
			if err := ev.deepForce(val, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

func builtinTryEval(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	v, err := ev.forceValue(args[0])
	out := Attrs(false)
	successSym := ev.Intern.Intern("success")
	valueSym := ev.Intern.Intern("value")
	if err != nil {
		if !isThrown(err) {
			return nil, err
		}
		out.Attrs.Binds[successSym] = &AttrBinding{Value: Bool(false)}
		out.Attrs.Binds[valueSym] = &AttrBinding{Value: Bool(false)}
		return out, nil
	}
	out.Attrs.Binds[successSym] = &AttrBinding{Value: Bool(true)}
	out.Attrs.Binds[valueSym] = &AttrBinding{Value: v}
	return out, nil
}

func builtinThrow(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	msg, err := ev.forceStringCopied(args[0], pos)
	if err != nil {
		return nil, err
	}
	return nil, thrownErr(pos, msg)
}

func builtinAbort(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	msg, err := ev.forceStringCopied(args[0], pos)
	if err != nil {
		return nil, err
	}
	return nil, evalErr(pos, "evaluation aborted with the following error message: '%s'", msg)
}

func builtinTrace(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	msg, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stderr, "trace:", msg)
	return args[1], nil
}

func builtinGetEnv(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	name, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	return Str(os.Getenv(name), pos), nil
}

func builtinPathExists(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	p, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	_, err = ev.Effects.Stat(p)
	return Bool(err == nil), nil
}

func builtinReadFile(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	p, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	b, err := ev.Effects.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, evalErr(pos, "opening file '%s': No such file or directory", p)
		}
		return nil, err
	}
	return Str(string(b), pos), nil
}

func builtinReadDir(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	// nix-instantiate does not register filterSource/path results, so
	// realising their store context fails before the directory is read.
	if fv.Kind == VKString {
		for _, c := range fv.Ctx {
			sp := c.StorePath
			if sp == "" {
				sp = c.DrvPath
			}
			if sp != "" {
				return nil, evalErr(pos, "path '%s' is not valid", sp)
			}
		}
	}
	p, err := ev.forceString(fv)
	if err != nil {
		return nil, err
	}
	entries, err := ev.Effects.ReadDir(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, evalErr(pos, "reading directory %s: No such file or directory", p)
		}
		if errors.Is(err, syscall.ENOTDIR) {
			// Nix resolves symlinks before reading, so it names the target.
			if real, rerr := filepath.EvalSymlinks(p); rerr == nil {
				p = real
			}
			return nil, evalErr(pos, "reading directory %s: Not a directory", p)
		}
		return nil, err
	}
	out := Attrs(false)
	for _, e := range entries {
		typ := readDirEntryType(e)
		sym := ev.Intern.Intern(e.Name())
		out.Attrs.Binds[sym] = &AttrBinding{Value: Str(typ, pos)}
	}
	return out, nil
}

func readDirEntryType(e fs.DirEntry) string {
	switch {
	case e.IsDir():
		return "directory"
	case e.Type()&fs.ModeSymlink != 0:
		return "symlink"
	case e.Type().IsRegular():
		return "regular"
	default:
		return "unknown"
	}
}

func builtinHashString(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	algo, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	s, err := ev.forceString(args[1])
	if err != nil {
		return nil, err
	}
	h, err := store.HashStringDigest(algo, s)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	return Str(h, pos), nil
}

func builtinMatch(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	re, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	s, err := ev.forceString(args[1])
	if err != nil {
		return nil, err
	}
	groups, ok, err := nixRegexMatch(re, s)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	if !ok {
		return Null(), nil
	}
	return matchGroupsToValues(ev, groups, pos)
}

func builtinSplit(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	sep, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	s, err := ev.forceString(args[1])
	if err != nil {
		return nil, err
	}
	parts, err := nixRegexSplit(sep, s)
	if err != nil {
		return nil, evalErr(pos, "invalid regex: %v", err)
	}
	return nixSplitToValues(ev, parts, pos)
}

func builtinReplaceStrings(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 3); err != nil {
		return nil, err
	}
	fromList, err := forceList(ev, pos, args[0])
	if err != nil {
		return nil, err
	}
	toList, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	if len(fromList) != len(toList) {
		return nil, evalErr(pos, "'from' and 'to' arguments passed to builtins.replaceStrings have different lengths")
	}
	from := make([]string, len(fromList))
	var first [256]bool // the bytes that a match can start with
	empty := false
	for i, el := range fromList {
		fv, err := ev.forceStringValue(el, pos)
		if err != nil {
			return nil, err
		}
		if from[i] = fv.String; from[i] == "" {
			empty = true
		} else {
			first[from[i][0]] = true
		}
	}
	sv, err := ev.forceStringValue(args[2], pos)
	if err != nil {
		return nil, err
	}
	// At each position the first pattern that matches wins, and what it puts in
	// is not searched again. A replacement is evaluated when it is used. An
	// empty pattern matches at every position, the end included.
	s := sv.String
	var ctx contextUnion
	ctx.add(sv.Ctx)
	to := make([]*Value, len(toList))
	var out strings.Builder
	for p := 0; p <= len(s); {
		match := -1
		if empty || p < len(s) && first[s[p]] {
			match = slices.IndexFunc(from, func(f string) bool { return strings.HasPrefix(s[p:], f) })
		}
		if match >= 0 {
			if to[match] == nil {
				if to[match], err = ev.forceStringValue(toList[match], pos); err != nil {
					return nil, err
				}
				ctx.add(to[match].Ctx)
			}
			out.WriteString(to[match].String)
			if from[match] != "" {
				p += len(from[match])
				continue
			}
		}
		if p < len(s) {
			out.WriteByte(s[p])
		}
		p++
	}
	return StrWithContext(out.String(), ctx.elems, pos), nil
}

func builtinFromJSON(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	s, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, evalErr(pos, "invalid JSON: %v", err)
	}
	return jsonToValue(ev, raw, pos), nil
}

func jsonNumberValue(n json.Number) *Value {
	s := string(n)
	if strings.ContainsAny(s, ".eE") {
		f, err := n.Float64()
		if err != nil {
			return Float(math.Inf(1))
		}
		return Float(f)
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return Int(i)
	}
	mag := new(big.Int)
	if _, ok := mag.SetString(s, 10); !ok {
		return Int(0)
	}
	mod := new(big.Int).Mod(mag, new(big.Int).Lsh(big.NewInt(1), 64))
	return Int(int64(mod.Uint64()))
}

func jsonToValue(ev *Evaluator, raw any, pos parser.Pos) *Value {
	switch t := raw.(type) {
	case nil:
		return Null()
	case bool:
		return Bool(t)
	case float64:
		return Float(t)
	case json.Number:
		return jsonNumberValue(t)
	case string:
		return Str(t, pos)
	case []any:
		elems := make([]*Value, len(t))
		for i, el := range t {
			elems[i] = jsonToValue(ev, el, pos)
		}
		return List(elems...)
	case map[string]any:
		av := Attrs(false)
		for k, v := range t {
			av.Attrs.Binds[ev.Intern.Intern(k)] = &AttrBinding{Value: jsonToValue(ev, v, pos)}
		}
		return av
	default:
		return Null()
	}
}

func builtinToJSON(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	v, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	raw, ctx, err := valueToJSON(ev, v)
	if err != nil {
		return nil, err
	}
	b, err := marshalNixJSON(raw)
	if err != nil {
		return nil, err
	}
	return StrWithContext(string(b), ctx, pos), nil
}

func valueToJSON(ev *Evaluator, v *Value) (any, []StringContextElem, error) {
	fv, err := ev.forceValue(v)
	if err != nil {
		return nil, nil, err
	}
	switch fv.Kind {
	case VKNull:
		return nil, nil, nil
	case VKBool:
		return fv.Bool, nil, nil
	case VKInt:
		return fv.Int, nil, nil
	case VKFloat:
		if math.IsNaN(fv.Float) || math.IsInf(fv.Float, 0) {
			return nil, nil, nil
		}
		return json.Number(formatNixJSONFloat(fv.Float)), nil, nil
	case VKString:
		return fv.String, copyStringContext(fv.Ctx), nil
	case VKPath:
		return ev.jsonCopiedPath(fv.Path)
	case VKList:
		out := make([]any, len(fv.List))
		var ctx contextUnion
		for i, el := range fv.List {
			x, c, err := valueToJSON(ev, el)
			if err != nil {
				return nil, nil, err
			}
			out[i] = x
			ctx.add(c)
		}
		return out, ctx.elems, nil
	case VKAttrs:
		if s, c, ok, err := ev.jsonAttrsCoerce(fv); err != nil || ok {
			return s, c, err
		}
		m := make(map[string]any)
		var ctx contextUnion
		for sym, bind := range fv.Attrs.Binds {
			name := ev.Intern.Lookup(sym)
			var el *Value
			if bind.Thunk != nil {
				el, err = ev.forceValue(Deferred(bind.Thunk))
			} else {
				el = bind.Value
			}
			if err != nil {
				return nil, nil, err
			}
			x, c, err := valueToJSON(ev, el)
			if err != nil {
				return nil, nil, err
			}
			m[name] = x
			ctx.add(c)
		}
		return m, ctx.elems, nil
	case VKLambda, VKBuiltin, VKPartialBuiltin:
		return nil, nil, fmt.Errorf("cannot convert a function to JSON")
	default:
		return nil, nil, fmt.Errorf("cannot convert a %s to JSON", valueKindName(fv.Kind))
	}
}

// jsonAttrsCoerce applies Nix printValueAsJSON's attrset rules.
// __toString is called and the result is coerced to a string. Otherwise an
// outPath attribute is printed on its own, which is why a derivation does
// not walk the `out` attribute back into itself.
func (ev *Evaluator) jsonAttrsCoerce(fv *Value) (any, []StringContextElem, bool, error) {
	if b := fv.Attrs.Binds[ev.Intern.Intern("__toString")]; b != nil {
		tv, err := ev.attrsBindingForce(b)
		if err != nil {
			return nil, nil, true, err
		}
		result, err := ev.applyCallable(tv, fv, parser.Pos{})
		if err != nil {
			return nil, nil, true, err
		}
		result, err = ev.forceValue(result)
		if err != nil {
			return nil, nil, true, err
		}
		if result.Kind == VKPath {
			s, ctx, err := ev.jsonCopiedPath(result.Path)
			return s, ctx, true, err
		}
		sv, err := ev.coerceToString(result, CoerceContext{Mode: CoerceStrict, Pos: parser.Pos{}, CopyPaths: true})
		if err != nil {
			return nil, nil, true, err
		}
		return sv.String, copyStringContext(sv.Ctx), true, nil
	}
	if b := fv.Attrs.Binds[ev.Intern.Intern("outPath")]; b != nil {
		tv, err := ev.attrsBindingForce(b)
		if err != nil {
			return nil, nil, true, err
		}
		s, ctx, err := valueToJSON(ev, tv)
		return s, ctx, true, err
	}
	return nil, nil, false, nil
}

func (ev *Evaluator) jsonCopiedPath(p string) (string, []StringContextElem, error) {
	v, err := ev.copyPathToStore(p, parser.Pos{})
	if err != nil {
		return "", nil, err
	}
	return v.String, v.Ctx, nil
}

func builtinStorePath(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	p, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	p = path.Clean(filepath.ToSlash(p))
	storeDir := ev.Effects.StoreDir()
	// As in Nix, symlinks are followed unless p is a store object itself.
	if path.Dir(p) != storeDir {
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			p = filepath.ToSlash(resolved)
		}
	}
	if !strings.HasPrefix(p, storeDir+"/") {
		return nil, evalErr(pos, "path '%s' is not in the Nix store", p)
	}
	object := topStorePath(storeDir, p)
	if _, err := (store.Config{StoreDir: storeDir}).ParseAbsolute(object); err != nil {
		return nil, evalErr(pos, "path '%s' is not a valid store path: %s", object, err.Error())
	}
	return StrWithContext(p, []StringContextElem{{StorePath: object}}, pos), nil
}

func builtinPlaceholder(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	out, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	return Str(store.OutputPlaceholder(out), pos), nil
}

func builtinDerivationStrict(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	attrs, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if attrs.Kind != VKAttrs {
		return nil, evalErr(pos, "derivationStrict expects attribute set")
	}
	drv, err := ev.attrsToDerivation(attrs)
	if err != nil {
		return nil, err
	}
	names, err := ev.derivationOutputNames(attrs, pos)
	if err != nil {
		return nil, err
	}
	return ev.strictDerivationResultAttrs(drv, names, pos), nil
}

func (ev *Evaluator) strictDerivationResultAttrs(drv *DerivationValue, outputNames []string, pos parser.Pos) *Value {
	av := Attrs(false)
	set := func(name string, v *Value) {
		av.Attrs.Binds[ev.Intern.Intern(name)] = &AttrBinding{Value: v}
	}
	set("drvPath", drvPathString(drv.DrvPath, pos))
	for _, outName := range outputNames {
		p := drv.OutPaths[outName]
		ctx := []StringContextElem{{DrvPath: drv.DrvPath, Output: outName}}
		set(outName, StrWithContext(p, ctx, pos))
	}
	return av
}

func builtinDerivation(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	drvAttrs, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if drvAttrs.Kind != VKAttrs {
		return nil, evalErr(pos, "derivation expects attribute set")
	}
	return ev.buildNixDerivation(drvAttrs, pos)
}

func (ev *Evaluator) attrsToDerivation(attrs *Value) (*DerivationValue, error) {
	if ev.forceTrace {
		ev.forceFrames = append(ev.forceFrames, "derivationStrict")
		defer func() { ev.forceFrames = ev.forceFrames[:len(ev.forceFrames)-1] }()
	}
	if attrs != nil && attrs.Kind == VKAttrs && attrs.Attrs != nil {
		if ev.drvStrictByAttrs == nil {
			ev.drvStrictByAttrs = make(map[*AttrSet]*DerivationValue)
		}
		if cached, ok := ev.drvStrictByAttrs[attrs.Attrs]; ok && cached != nil {
			if ev.verifyStrictMemo {
				if err := ev.verifyStrictMemoMatch(attrs, cached); err != nil {
					return nil, err
				}
			}
			return cached, nil
		}
	}
	return ev.computeAttrsToDerivation(attrs)
}

func (ev *Evaluator) computeAttrsToDerivation(attrs *Value) (*DerivationValue, error) {
	pos := parser.Pos{}
	getS := func(name string) (string, error) {
		sym := ev.Intern.Intern(name)
		b, ok := attrs.Attrs.Binds[sym]
		if !ok {
			return "", fmt.Errorf("missing attribute %q", name)
		}
		v, err := ev.attrsBindingForce(b)
		if err != nil {
			return "", err
		}
		col := newDerivationInputCollector()
		s, _, err := ev.coerceDerivationEnvString(v, pos, col)
		return s, err
	}
	name, err := getS("name")
	if err != nil {
		return nil, err
	}
	if err := store.ValidateDerivationName(name); err != nil {
		return nil, err
	}
	drv := &DerivationValue{Name: name}
	if err := ev.fillDerivationFromAttrs(attrs, drv, pos); err != nil {
		return nil, err
	}
	cfg := store.Config{StoreDir: ev.Effects.StoreDir()}
	drvPath, outPaths, err := computeDerivationPaths(ev, cfg, drv)
	if err != nil {
		return nil, err
	}
	drv.DrvPath = drvPath
	drv.OutPaths = outPaths
	ev.rememberStrictDerivation(drv)
	if attrs != nil && attrs.Kind == VKAttrs && attrs.Attrs != nil && ev.drvStrictByAttrs != nil {
		ev.drvStrictByAttrs[attrs.Attrs] = drv
	}
	return drv, nil
}

func builtinGetContext(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	if fv.Kind == VKPath {
		return nil, evalErr(pos, "expected a string but found a path: %s", fv.Path)
	}
	sv, err := ev.coerceToString(args[0], CoerceContext{Mode: CoerceString, Pos: pos})
	if err != nil {
		return nil, err
	}
	type entry struct {
		path, allOutputs bool
		outputs          map[string]bool
	}
	entries := map[string]*entry{}
	for _, elem := range sv.Ctx {
		key := elem.DrvPath
		if key == "" {
			key = elem.StorePath
		}
		if key == "" {
			continue
		}
		e := entries[key]
		if e == nil {
			e = &entry{outputs: map[string]bool{}}
			entries[key] = e
		}
		switch {
		case elem.DrvPath == "":
			e.path = true
		case elem.AllOutputs:
			e.allOutputs = true
		case elem.Output == "":
			e.outputs["out"] = true
		default:
			e.outputs[elem.Output] = true
		}
	}
	av := Attrs(false)
	for key, e := range entries {
		v := Attrs(false)
		if e.path {
			v.Attrs.Binds[ev.Intern.Intern("path")] = &AttrBinding{Value: Bool(true)}
		}
		if e.allOutputs {
			v.Attrs.Binds[ev.Intern.Intern("allOutputs")] = &AttrBinding{Value: Bool(true)}
		}
		if len(e.outputs) > 0 {
			var outs []*Value
			for _, name := range slices.Sorted(maps.Keys(e.outputs)) {
				outs = append(outs, Str(name, pos))
			}
			v.Attrs.Binds[ev.Intern.Intern("outputs")] = &AttrBinding{Value: List(outs...)}
		}
		av.Attrs.Binds[ev.Intern.Intern(key)] = &AttrBinding{Value: v}
	}
	return av, nil
}

func builtinAppendContext(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	str, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	if str.Kind != VKString {
		return nil, evalErr(pos, "expected a string but found %s", nixShowType(str))
	}
	set, err := ev.forceAttrs(args[1], pos)
	if err != nil {
		return nil, err
	}
	ctx := copyStringContext(str.Ctx)
	names := make([]string, 0, len(set.Attrs.Binds))
	for sym := range set.Attrs.Binds {
		names = append(names, ev.Intern.Lookup(sym))
	}
	slices.Sort(names)
	for _, name := range names {
		if err := storepath.Validate(name); err != nil {
			return nil, evalErr(pos, "context key '%s' is not a store path", name)
		}
		isDrv := strings.HasSuffix(name, ".drv")
		ev1, err := ev.attrsBindingForce(set.Attrs.Binds[ev.Intern.Intern(name)])
		if err != nil {
			return nil, err
		}
		info, err := ev.forceAttrs(ev1, pos)
		if err != nil {
			return nil, err
		}
		flag := func(attr string) (bool, error) {
			b := info.Attrs.Binds[ev.Intern.Intern(attr)]
			if b == nil {
				return false, nil
			}
			v, err := ev.attrsBindingForce(b)
			if err != nil {
				return false, err
			}
			return ev.forceBool(ev, v, nil)
		}
		if ok, err := flag("path"); err != nil {
			return nil, err
		} else if ok {
			ctx = append(ctx, StringContextElem{StorePath: name})
		}
		if ok, err := flag("allOutputs"); err != nil {
			return nil, err
		} else if ok {
			if !isDrv {
				return nil, evalErr(pos, "tried to add all-outputs context of %s, which is not a derivation, to a string", name)
			}
			ctx = append(ctx, StringContextElem{DrvPath: name, AllOutputs: true})
		}
		if b := info.Attrs.Binds[ev.Intern.Intern("outputs")]; b != nil {
			v, err := ev.attrsBindingForce(b)
			if err != nil {
				return nil, err
			}
			outs, err := forceList(ev, pos, v)
			if err != nil {
				return nil, err
			}
			if len(outs) > 0 && !isDrv {
				return nil, evalErr(pos, "tried to add derivation output context of %s, which is not a derivation, to a string", name)
			}
			for _, o := range outs {
				out, err := ev.forceString(o)
				if err != nil {
					return nil, err
				}
				ctx = append(ctx, StringContextElem{DrvPath: name, Output: out})
			}
		}
	}
	return StrWithContext(str.String, ctx, pos), nil
}

func builtinToFile(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	name, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	contentV, err := ev.coerceToString(args[1], CoerceContext{Mode: CoerceString, Pos: pos, CopyPaths: true})
	if err != nil {
		return nil, err
	}
	for _, elem := range contentV.Ctx {
		if elem.DrvPath == "" {
			continue
		}
		return nil, evalErr(pos, "files created by builtins.toFile may not reference derivations, but %s references %s", name, nixContextElemString(elem))
	}
	content := contentV.String
	cfg := store.Config{StoreDir: ev.Effects.StoreDir()}
	var refs []string
	for _, elem := range contentV.Ctx {
		if elem.StorePath != "" {
			refs = append(refs, topStorePath(cfg.LogicalStoreDir(), elem.StorePath))
		}
	}
	storePath, err := cfg.StorePathForText(name, content, refs...)
	if err != nil {
		return nil, err
	}
	if len(refs) > 0 {
		if ev.textRefs == nil {
			ev.textRefs = map[string][]string{}
		}
		ev.textRefs[storePath] = refs
	}
	err = ev.Effects.RealiseStorePath(storePath, func() error {
		return store.WriteTextToStore(ev.physicalStorePath(storePath), content)
	})
	if err != nil {
		return nil, err
	}
	return StrWithContext(storePath, []StringContextElem{{StorePath: storePath}}, pos), nil
}

// TextReferences returns the store paths that a file written by
// builtins.toFile refers to. Other files evaluation adds have no references.
func (ev *Evaluator) TextReferences(storePath string) []string { return ev.textRefs[storePath] }

// topStorePath cuts a path inside a store object down to the object itself.
func topStorePath(storeDir, p string) string {
	rest, ok := strings.CutPrefix(p, storeDir+"/")
	if !ok {
		return p
	}
	base, _, _ := strings.Cut(rest, "/")
	return storeDir + "/" + base
}

// nixContextElemString is Nix's NixStringContextElem::to_string for a derivation reference.
// StorePath::to_string is the basename, so a built output is "!out!<hash>-name.drv".
func drvPathString(drvPath string, pos parser.Pos) *Value {
	return StrWithContext(drvPath, []StringContextElem{{
		DrvPath:    drvPath,
		AllOutputs: true,
	}}, pos)
}

func nixContextElemString(elem StringContextElem) string {
	base := filepath.Base(elem.DrvPath)
	if elem.AllOutputs {
		return "=" + base
	}
	out := elem.Output
	if out == "" {
		out = "out"
	}
	return "!" + out + "!" + base
}

func builtinPath(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	set, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if set.Kind != VKAttrs {
		return nil, evalErr(pos, "expected a set but found a %s", valueKindName(set.Kind))
	}
	p, err := getAttrString(ev, set, "path")
	if err != nil {
		return nil, err
	}
	addedFrom := p
	name, err := getAttrString(ev, set, "name")
	if err != nil || name == "" {
		name = filepath.Base(p)
	}
	// Nix follows a top-level symlink and stores the target under the
	// symlink's name. A dangling link is "path '…' does not exist".
	resolved, err := followTopSymlink(p)
	if err != nil {
		return nil, evalErr(pos, "%s", err.Error())
	}
	p = resolved
	recursive := true
	if rec, ok, err := getAttrBool(ev, set, "recursive"); err != nil {
		return nil, err
	} else if ok {
		recursive = rec
	}
	if !recursive {
		info, serr := os.Lstat(p)
		if serr != nil {
			return nil, serr
		}
		if !info.Mode().IsRegular() {
			// Nix 2.24.9: addToStore on a directory with a flat method.
			return nil, evalErr(pos, "reading from file '%s': Is a directory", p)
		}
		return ev.materializeFlatFile(pos, p, name, optionalAttrString(ev, set, "sha256"), addedFrom)
	}
	if filter, ok, err := attrValue(ev, set, "filter"); err != nil {
		return nil, err
	} else if ok {
		return ev.filterSourceToStore(pos, filter, p, name)
	}
	if sha, err := getAttrString(ev, set, "sha256"); err == nil && sha != "" {
		if err := verifyTreeHash(p, sha); err != nil {
			return nil, evalErr(pos, "store path mismatch in (possibly filtered) path added from '%s'", addedFrom)
		}
	}
	return ev.materializeTreeSource(p, name)
}

func followTopSymlink(p string) (string, error) {
	cur := p
	for i := 0; i < 64; i++ {
		info, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return "", fmt.Errorf("path '%s' does not exist", cur)
			}
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return cur, nil
		}
		target, err := os.Readlink(cur)
		if err != nil {
			return "", err
		}
		if filepath.IsAbs(target) {
			cur = target
		} else {
			cur = filepath.Join(filepath.Dir(cur), target)
		}
	}
	return "", fmt.Errorf("too many levels of symbolic links")
}

func builtinFilterSource(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	src, err := ev.forceString(args[1])
	if err != nil {
		return nil, err
	}
	name := filepath.Base(src)
	return ev.filterSourceToStore(pos, args[0], src, name)
}

// builtinNixPath is builtins.nixPath: the search path as a list of
// { prefix; path; } sets, the form builtins.findFile takes.
func builtinNixPath(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if len(args) != 0 {
		return nil, evalErr(pos, "nixPath expects no arguments")
	}
	entries := ev.NixPath.Entries()
	elems := make([]*Value, len(entries))
	for i, e := range entries {
		set := Attrs(false)
		set.Attrs.Binds[ev.Intern.Intern("prefix")] = &AttrBinding{Value: Str(e[0], pos)}
		set.Attrs.Binds[ev.Intern.Intern("path")] = &AttrBinding{Value: Str(e[1], pos)}
		elems[i] = set
	}
	return List(elems...), nil
}

// builtinFindFile is builtins.findFile searchPath name, which <name>
// desugars to. searchPath is a list of { prefix ? ""; path; } sets.
func builtinFindFile(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	list, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if list.Kind != VKList {
		return nil, evalErr(pos, "expected a list but found %s", nixShowType(list))
	}
	entries := make([]nixPathEntry, 0, len(list.List))
	for _, el := range list.List {
		set, err := ev.forceAttrs(el, pos)
		if err != nil {
			return nil, err
		}
		var e nixPathEntry
		if b := set.Attrs.Binds[ev.Intern.Intern("prefix")]; b != nil {
			v, err := ev.attrBindingValue(b)
			if err != nil {
				return nil, err
			}
			if e.prefix, err = ev.forceString(v); err != nil {
				return nil, err
			}
		}
		b := set.Attrs.Binds[ev.Intern.Intern("path")]
		if b == nil {
			return nil, evalErr(pos, "attribute 'path' missing")
		}
		v, err := ev.attrBindingValue(b)
		if err != nil {
			return nil, err
		}
		pv, err := ev.coerceToString(v, CoerceContext{Mode: CoerceStrict, Pos: pos})
		if err != nil {
			return nil, err
		}
		e.path = pv.String
		entries = append(entries, e)
	}
	name, err := ev.forceString(args[1])
	if err != nil {
		return nil, err
	}
	p, err := findInSearchPath(entries, name)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	return Path(p), nil
}

func builtinStoreDir(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if len(args) != 0 {
		return nil, evalErr(pos, "storeDir expects no arguments")
	}
	return Str(ev.Effects.StoreDir(), pos), nil
}

func builtinCompareVersions(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	v1, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	v2, err := ev.forceString(args[1])
	if err != nil {
		return nil, err
	}
	return Int(int64(compareVersions(v1, v2))), nil
}

func builtinSplitVersion(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	v, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	return List(splitVersion(v)...), nil
}

func builtinNixVersion(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return Str(nixversion.Version, pos), nil
}

func builtinCurrentSystem(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return Str(currentSystemString(), pos), nil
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

func builtinFetchurl(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	params, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	var rawURL, name, wantHash string
	switch params.Kind {
	case VKString:
		rawURL = params.String
		name = filepath.Base(rawURL)
	case VKPath:
		rawURL = params.Path
		name = filepath.Base(rawURL)
	case VKAttrs:
		rawURL, err = getAttrString(ev, params, "url")
		if err != nil {
			return nil, err
		}
		name = filepath.Base(rawURL)
		if n, nerr := getAttrString(ev, params, "name"); nerr == nil && n != "" {
			name = n
		}
		wantHash = optionalAttrString(ev, params, "sha256")
	default:
		return nil, evalErr(pos, "expected a set but found a %s", valueKindName(params.Kind))
	}
	data, err := fetchURLBytes(rawURL)
	if err != nil {
		return nil, err
	}
	if want := wantHash; want != "" {
		sum := sha256.Sum256(data)
		got, gerr := nixhash.NewHash(nixhash.SHA256, sum[:])
		if gerr != nil {
			return nil, gerr
		}
		hashText := want
		if !strings.Contains(want, ":") && !strings.HasPrefix(want, "sha256-") && len(want) == 64 {
			hashText = "sha256:" + want
		}
		specified, serr := store.ParseHash(hashText)
		if serr != nil {
			return nil, serr
		}
		if specified.Format(nixhash.Base16, false) != got.Format(nixhash.Base16, false) {
			return nil, evalErr(pos, "hash mismatch in file downloaded from '%s':\n  specified: %s\n  got:       %s", rawURL, specified.Format(nixhash.NixBase32, true), got.Format(nixhash.NixBase32, true))
		}
	}
	sum := sha256.Sum256(data)
	cfg := store.Config{StoreDir: ev.Effects.StoreDir()}
	logical, err := store.FlatSHA256OutputPath(cfg, name, hex.EncodeToString(sum[:]))
	if err != nil {
		return nil, err
	}
	phys := ev.physicalStorePath(logical)
	if err := ev.Effects.RealiseStorePath(logical, func() error {
		return store.WriteTextToStore(phys, string(data))
	}); err != nil {
		return nil, err
	}
	return StrWithContext(logical, []StringContextElem{{StorePath: logical}}, pos), nil
}

func optionalAttrString(ev *Evaluator, set *Value, name string) string {
	s, err := getAttrString(ev, set, name)
	if err != nil {
		return ""
	}
	return s
}

func getAttrBool(ev *Evaluator, set *Value, name string) (bool, bool, error) {
	v, ok, err := attrValue(ev, set, name)
	if err != nil || !ok {
		return false, ok, err
	}
	b, err := ev.forceBool(ev, v, nil)
	return b, true, err
}

func (ev *Evaluator) materializeFlatFile(pos parser.Pos, path, name, sha, addedFrom string) (*Value, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if sha != "" {
		hashText := sha
		if !strings.Contains(sha, ":") && !strings.HasPrefix(sha, "sha256-") && len(sha) == 64 {
			hashText = "sha256:" + sha
		}
		specified, serr := store.ParseHash(hashText)
		if serr != nil {
			return nil, serr
		}
		got, gerr := nixhash.NewHash(nixhash.SHA256, sum[:])
		if gerr != nil {
			return nil, gerr
		}
		if specified.Format(nixhash.Base16, false) != got.Format(nixhash.Base16, false) {
			from := addedFrom
			if from == "" {
				from = path
			}
			return nil, evalErr(pos, "store path mismatch in (possibly filtered) path added from '%s'", from)
		}
	}
	cfg := store.Config{StoreDir: ev.Effects.StoreDir()}
	logical, err := store.FlatSHA256OutputPath(cfg, name, hex.EncodeToString(sum[:]))
	if err != nil {
		return nil, err
	}
	phys := ev.physicalStorePath(logical)
	if err := ev.Effects.RealiseStorePath(logical, func() error {
		return store.WriteTextToStore(phys, string(data))
	}); err != nil {
		return nil, err
	}
	return StrWithContext(logical, []StringContextElem{{StorePath: logical}}, pos), nil
}

func getAttrString(ev *Evaluator, set *Value, name string) (string, error) {
	sym := ev.Intern.Intern(name)
	b, ok := set.Attrs.Binds[sym]
	if !ok {
		return "", fmt.Errorf("missing attribute %q", name)
	}
	var v *Value
	var err error
	if b.Thunk != nil {
		v, err = ev.forceThunk(b.Thunk)
	} else {
		v = b.Value
	}
	if err != nil {
		return "", err
	}
	return ev.forceString(v)
}

func forceList(ev *Evaluator, pos parser.Pos, v *Value) ([]*Value, error) {
	fv, err := ev.mustWHNF(v, pos)
	if err != nil {
		return nil, err
	}
	if fv.Kind != VKList {
		return nil, evalErr(pos, "expected a list")
	}
	return fv.List, nil
}

func builtinLength(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[0])
	if err != nil {
		return nil, err
	}
	return Int(int64(len(list))), nil
}

func builtinIsList(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Bool(fv.Kind == VKList), nil
}

func builtinHead(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[0])
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, evalErr(pos, "head called on empty list")
	}
	return list[0], nil
}

func builtinTail(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[0])
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, evalErr(pos, "tail called on empty list")
	}
	return List(list[1:]...), nil
}

func builtinElemAt(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[0])
	if err != nil {
		return nil, err
	}
	idx, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	if idx.Kind != VKInt {
		return nil, evalErr(pos, "elemAt index must be integer")
	}
	i := idx.Int
	if i < 0 {
		i += int64(len(list))
	}
	if i < 0 || int(i) >= len(list) {
		return nil, evalErr(pos, "elemAt: index out of bounds")
	}
	return list[i], nil
}

func builtinConcatLists(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	lists, err := forceList(ev, pos, args[0])
	if err != nil {
		return nil, err
	}
	var out []*Value
	for _, el := range lists {
		sub, err := forceList(ev, pos, el)
		if err != nil {
			return nil, err
		}
		out = append(out, sub...)
	}
	return List(out...), nil
}

func builtinElem(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return Bool(false), nil // the element is not evaluated
	}
	needle, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	for _, el := range list {
		eq, err := ev.equalValues(needle, el)
		if err != nil {
			return nil, err
		}
		if eq {
			return Bool(true), nil
		}
	}
	return Bool(false), nil
}

func builtinAll(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	pred, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	for _, el := range list {
		r, err := ev.applyCall(pred, el, pos)
		if err != nil {
			return nil, err
		}
		b, err := ev.forceBool(ev, r, nil)
		if err != nil {
			return nil, err
		}
		if !b {
			return Bool(false), nil
		}
	}
	return Bool(true), nil
}

func builtinAny(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	pred, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	for _, el := range list {
		r, err := ev.applyCall(pred, el, pos)
		if err != nil {
			return nil, err
		}
		b, err := ev.forceBool(ev, r, nil)
		if err != nil {
			return nil, err
		}
		if b {
			return Bool(true), nil
		}
	}
	return Bool(false), nil
}

func builtinGenList(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	f, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	n, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	if n.Kind != VKInt {
		return nil, evalErr(pos, "genList length must be integer")
	}
	out := make([]*Value, n.Int)
	for i := int64(0); i < n.Int; i++ {
		out[i] = ev.deferredApplyCall(f, Int(i), pos)
	}
	return List(out...), nil
}

func builtinMapAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	set, err := ev.forceAttrs(args[1], pos)
	if err != nil {
		return nil, err
	}
	if set.Kind != VKAttrs {
		return nil, evalErr(pos, "mapAttrs expects attribute set")
	}
	out := Attrs(false)
	for sym, bind := range set.Attrs.Binds {
		name := ev.Intern.Lookup(sym)
		inBind := bind
		t := &Thunk{
			pos: pos,
			lazy: func(ev *Evaluator) (*Value, error) {
				// Nix passes the attribute's value to f unevaluated.
				val := inBind.Value
				if inBind.Thunk != nil {
					val = Deferred(inBind.Thunk)
				}
				// f is evaluated only when an attribute is used: a set can
				// take f from itself, as idrisPackages does.
				f, err := ev.mustWHNF(args[0], pos)
				if err != nil {
					return nil, err
				}
				return ev.applyCall2(f, Str(name, pos), val, pos)
			},
		}
		out.Attrs.Binds[sym] = &AttrBinding{Thunk: t}
	}
	return out, nil
}

func builtinAttrValues(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	var names []string
	for sym := range set.Attrs.Binds {
		names = append(names, ev.Intern.Lookup(sym))
	}
	stdsort.Strings(names)
	out := make([]*Value, 0, len(names))
	for _, name := range names {
		sym := ev.Intern.Intern(name)
		b := set.Attrs.Binds[sym]
		if b == nil {
			continue
		}
		if b.Thunk != nil {
			out = append(out, Deferred(b.Thunk))
		} else {
			out = append(out, b.Value)
		}
	}
	return List(out...), nil
}

func builtinIsInt(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Bool(fv.Kind == VKInt), nil
}

func builtinIsFloat(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Bool(fv.Kind == VKFloat), nil
}

func builtinLessThan(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	lt, err := ev.compareValues(args[0], args[1], pos)
	if err != nil {
		return nil, err
	}
	return Bool(lt), nil
}

// compareValues is Nix's CompareValues, behind builtins.lessThan and so
// behind < > <= >=: numbers (int and float mixed), strings and paths by
// bytes, lists lexicographically. Anything else cannot be compared.
func (ev *Evaluator) compareValues(a, b *Value, pos parser.Pos) (bool, error) {
	fa, err := ev.forceValue(a)
	if err != nil {
		return false, err
	}
	fb, err := ev.forceValue(b)
	if err != nil {
		return false, err
	}
	switch {
	case fa.Kind == VKFloat && fb.Kind == VKInt:
		return fa.Float < float64(fb.Int), nil
	case fa.Kind == VKInt && fb.Kind == VKFloat:
		return float64(fa.Int) < fb.Float, nil
	case fa.Kind != fb.Kind:
		return false, evalErr(pos, "cannot compare %s with %s", nixShowType(fa), nixShowType(fb))
	}
	switch fa.Kind {
	case VKInt:
		return fa.Int < fb.Int, nil
	case VKFloat:
		return fa.Float < fb.Float, nil
	case VKString:
		return fa.String < fb.String, nil
	case VKPath:
		return fa.Path < fb.Path, nil
	case VKList:
		for i := 0; ; i++ {
			if i == len(fb.List) {
				return false, nil
			}
			if i == len(fa.List) {
				return true, nil
			}
			eq, err := ev.equalValues(fa.List[i], fb.List[i])
			if err != nil {
				return false, err
			}
			if !eq {
				return ev.compareValues(fa.List[i], fb.List[i], pos)
			}
		}
	}
	return false, evalErr(pos, "cannot compare %s with %s; values of that type are incomparable", nixShowType(fa), nixShowType(fb))
}

func builtinAdd(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	a, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	b, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	if a.Kind == VKInt && b.Kind == VKInt {
		return Int(a.Int + b.Int), nil
	}
	if af, bf, ok := asFloatPair(a, b); ok {
		return Float(af + bf), nil
	}
	return nil, evalErr(pos, "add expects integers")
}

func builtinSub(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	a, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	b, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	if a.Kind == VKInt && b.Kind == VKInt {
		return Int(a.Int - b.Int), nil
	}
	if af, bf, ok := asFloatPair(a, b); ok {
		return Float(af - bf), nil
	}
	return nil, evalErr(pos, "sub expects integers")
}

func builtinIsString(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Bool(fv.Kind == VKString), nil
}

func builtinIsAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Bool(fv.Kind == VKAttrs), nil
}

func builtinIsFunction(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Bool(ev.isFunctionValue(fv, pos)), nil
}

func (ev *Evaluator) isFunctionValue(fv *Value, pos parser.Pos) bool {
	switch fv.Kind {
	case VKLambda, VKBuiltin, VKPartialBuiltin:
		return true
	case VKAttrs:
		if !ev.hasFunctor(fv) {
			return false
		}
		sym := ev.Intern.Intern("__functor")
		b := fv.Attrs.Binds[sym]
		var functor *Value
		if b.Thunk != nil {
			v, err := ev.forceThunk(b.Thunk)
			if err != nil {
				return false
			}
			functor = v
		} else {
			functor = b.Value
		}
		fn, err := ev.applyCallable(functor, fv, pos)
		if err != nil {
			return false
		}
		fn, err = ev.forceValue(fn)
		if err != nil {
			return false
		}
		return ev.isFunctionValue(fn, pos)
	default:
		return false
	}
}

func builtinIsPath(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Bool(fv.Kind == VKPath), nil
}

func builtinTypeOf(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	var t string
	switch fv.Kind {
	case VKNull:
		t = "null"
	case VKBool:
		t = "bool"
	case VKInt:
		t = "int"
	case VKFloat:
		t = "float"
	case VKString:
		t = "string"
	case VKPath:
		t = "path"
	case VKList:
		t = "list"
	case VKAttrs:
		t = "set"
	case VKLambda:
		t = "lambda"
	case VKBuiltin, VKPartialBuiltin:
		t = "function"
	default:
		t = "string"
	}
	return Str(t, pos), nil
}

func builtinSubstring(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 3); err != nil {
		return nil, err
	}
	startV, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	lenV, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	sv, err := ev.coerceToString(args[2], CoerceContext{Mode: CoerceString, Pos: pos, CopyPaths: true})
	if err != nil {
		return nil, err
	}
	if startV.Kind != VKInt || lenV.Kind != VKInt {
		return nil, evalErr(pos, "substring start and length must be integers")
	}
	start := int(startV.Int)
	length := int(lenV.Int)
	runes := []rune(sv.String)
	if start < 0 {
		start = len(runes) + start
	}
	if start < 0 {
		start = 0
	}
	if start > len(runes) {
		start = len(runes)
	}
	var end int
	if length < 0 {
		// Nix: negative length means "until end of string" (removePrefix uses substring preLen (-1) str).
		end = len(runes)
	} else {
		end = start + length
		if end > len(runes) {
			end = len(runes)
		}
	}
	if end < start {
		end = start
	}
	return StrWithContext(string(runes[start:end]), copyStringContext(sv.Ctx), pos), nil
}

func builtinStringLength(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	s, err := ev.forceStringCopied(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Int(int64(len([]byte(s)))), nil
}

func builtinConcatStringsSep(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	sep, err := ev.forceStringValue(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	var ctx contextUnion
	ctx.add(sep.Ctx)
	cc := CoerceContext{Mode: CoerceString, Pos: pos, CopyPaths: true}
	for i, el := range list {
		if i > 0 {
			b.WriteString(sep.String)
		}
		sv, err := ev.coerceToString(el, cc)
		if err != nil {
			return nil, err
		}
		b.WriteString(sv.String)
		ctx.add(sv.Ctx)
	}
	return StrWithContext(b.String(), ctx.elems, pos), nil
}

func builtinParseDrvName(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	s, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	// The version starts after the first dash that no letter follows.
	name, version := s, ""
	for i := 0; i+1 < len(s); i++ {
		if c := s[i+1] | 0x20; s[i] == '-' && (c < 'a' || c > 'z') {
			name, version = s[:i], s[i+1:]
			break
		}
	}
	out := Attrs(false)
	out.Attrs.Binds[ev.Intern.Intern("name")] = &AttrBinding{Value: Str(name, pos)}
	out.Attrs.Binds[ev.Intern.Intern("version")] = &AttrBinding{Value: Str(version, pos)}
	return out, nil
}

func builtinUnsafeDiscardStringContext(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	s, err := ev.forceStringCopied(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Str(s, pos), nil
}

func builtinIsBool(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Bool(fv.Kind == VKBool), nil
}

func builtinBitAnd(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return builtinBitOp(ev, pos, args, func(a, b int64) int64 { return a & b })
}

func builtinBitOr(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return builtinBitOp(ev, pos, args, func(a, b int64) int64 { return a | b })
}

func builtinBitXor(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return builtinBitOp(ev, pos, args, func(a, b int64) int64 { return a ^ b })
}

func builtinBitOp(ev *Evaluator, pos parser.Pos, args []*Value, op func(int64, int64) int64) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	a, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	b, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	if a.Kind != VKInt || b.Kind != VKInt {
		return nil, evalErr(pos, "bitwise operation expects integers")
	}
	return Int(op(a.Int, b.Int)), nil
}

func builtinMul(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	a, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	b, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	if a.Kind == VKInt && b.Kind == VKInt {
		return Int(a.Int * b.Int), nil
	}
	if af, bf, ok := asFloatPair(a, b); ok {
		return Float(af * bf), nil
	}
	return nil, evalErr(pos, "mul expects integers")
}

func asFloatPair(a, b *Value) (float64, float64, bool) {
	af, aok := asFloat(a)
	bf, bok := asFloat(b)
	return af, bf, aok && bok
}

func asFloat(v *Value) (float64, bool) {
	switch v.Kind {
	case VKInt:
		return float64(v.Int), true
	case VKFloat:
		return v.Float, true
	default:
		return 0, false
	}
}

func builtinDiv(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	a, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	b, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	// Nix's prim_div: either operand a float makes a float division.
	bf, ok := asFloat(b)
	if !ok {
		return nil, evalErr(pos, "expected a float but found %s: %s", nixShowType(b), b.DisplayString(ev, ev.Intern))
	}
	if bf == 0 {
		return nil, evalErr(pos, "division by zero")
	}
	if a.Kind == VKFloat || b.Kind == VKFloat {
		af, ok := asFloat(a)
		if !ok {
			return nil, evalErr(pos, "expected a float but found %s: %s", nixShowType(a), a.DisplayString(ev, ev.Intern))
		}
		return Float(af / bf), nil
	}
	if a.Kind != VKInt {
		return nil, evalErr(pos, "expected an integer but found %s: %s", nixShowType(a), a.DisplayString(ev, ev.Intern))
	}
	if a.Int == math.MinInt64 && b.Int == -1 {
		return nil, evalErr(pos, "overflow in integer division")
	}
	return Int(a.Int / b.Int), nil
}

func builtinBaseNameOf(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	sv, err := ev.coerceToString(args[0], CoerceContext{Pos: pos})
	if err != nil {
		return nil, err
	}
	// Nix drops one slash at the end, not all of them.
	s := sv.String
	if len(s) > 1 {
		s = strings.TrimSuffix(s, "/")
	}
	return StrWithContext(s[strings.LastIndex(s, "/")+1:], sv.Ctx, pos), nil
}

func builtinDirOf(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	fv, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if fv.Kind == VKPath {
		return Path(filepath.Dir(fv.Path)), nil
	}
	sv, err := ev.coerceToString(fv, CoerceContext{Pos: pos})
	if err != nil {
		return nil, err
	}
	dir := "."
	if i := strings.LastIndex(sv.String, "/"); i >= 0 {
		// Like std::filesystem's parent_path: what is before the slashes that
		// end the directory, or the root. The root is its own parent.
		if dir = strings.TrimRight(sv.String[:i], "/"); dir == "" {
			dir = "/"
			if strings.Trim(sv.String, "/") == "" {
				dir = sv.String
			}
		}
	}
	return StrWithContext(dir, sv.Ctx, pos), nil
}

func builtinUnsafeGetAttrPos(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	name, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	set, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	if set.Kind != VKAttrs {
		return nil, evalErr(pos, "unsafeGetAttrPos expects an attribute set")
	}
	sym := ev.Intern.Intern(name)
	b, ok := set.Attrs.Binds[sym]
	if !ok || b == nil {
		return Null(), nil
	}
	if b.Pos == nil || (b.Pos.File == "" && b.Pos.Line == 0 && b.Pos.Col == 0) {
		return Null(), nil
	}
	out := Attrs(false)
	out.Attrs.Binds[ev.Intern.Intern("file")] = &AttrBinding{Value: Str(b.Pos.File, pos)}
	out.Attrs.Binds[ev.Intern.Intern("line")] = &AttrBinding{Value: Int(int64(b.Pos.Line))}
	out.Attrs.Binds[ev.Intern.Intern("column")] = &AttrBinding{Value: Int(int64(b.Pos.Col))}
	return out, nil
}

func builtinGenericClosure(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	cfg, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	if cfg.Kind != VKAttrs {
		return nil, evalErr(pos, "genericClosure expects an attribute set")
	}
	startSym := ev.Intern.Intern("startSet")
	opSym := ev.Intern.Intern("operator")
	keySym := ev.Intern.Intern("key")
	startBind := cfg.Attrs.Binds[startSym]
	if startBind == nil {
		return nil, evalErr(pos, "attribute 'startSet' required")
	}
	startSet, err := ev.attrBindingValue(startBind)
	if err != nil {
		return nil, err
	}
	startList, err := forceList(ev, pos, startSet)
	if err != nil {
		return nil, err
	}
	if len(startList) == 0 {
		return List(), nil
	}
	opBind := cfg.Attrs.Binds[opSym]
	if opBind == nil {
		return nil, evalErr(pos, "attribute 'operator' required")
	}
	op, err := ev.attrBindingValue(opBind)
	if err != nil {
		return nil, err
	}
	opFn, err := ev.forceValue(op)
	if err != nil {
		return nil, err
	}
	if opFn.Kind != VKLambda && opFn.Kind != VKBuiltin && opFn.Kind != VKPartialBuiltin {
		return nil, evalErr(pos, "operator must be a function")
	}

	var doneKeys []*Value
	keyDone := func(k *Value) (bool, error) {
		for _, dk := range doneKeys {
			eq, err := ev.equalValues(dk, k)
			if err != nil {
				return false, err
			}
			if eq {
				return true, nil
			}
		}
		return false, nil
	}

	workSet := append([]*Value{}, startList...)
	var res []*Value

	for len(workSet) > 0 {
		e := workSet[0]
		workSet = workSet[1:]

		eAttrs, err := ev.forceValue(e)
		if err != nil {
			return nil, err
		}
		if eAttrs.Kind != VKAttrs {
			return nil, evalErr(pos, "genericClosure element must be an attribute set")
		}
		keyBind := eAttrs.Attrs.Binds[keySym]
		if keyBind == nil {
			return nil, evalErr(pos, "attribute 'key' required")
		}
		keyVal, err := ev.attrBindingValue(keyBind)
		if err != nil {
			return nil, err
		}
		keyVal, err = ev.forceValue(keyVal)
		if err != nil {
			return nil, err
		}
		seen, err := keyDone(keyVal)
		if err != nil {
			return nil, err
		}
		if seen {
			continue
		}
		doneKeys = append(doneKeys, keyVal)
		res = append(res, e)

		newElems, err := ev.applyCall(opFn, e, pos)
		if err != nil {
			return nil, err
		}
		childList, err := forceList(ev, pos, newElems)
		if err != nil {
			return nil, err
		}
		for _, el := range childList {
			if _, err := ev.forceValue(el); err != nil {
				return nil, err
			}
			workSet = append(workSet, el)
		}
	}
	return List(res...), nil
}

// builtinFunctionArgs is Nix's prim_functionArgs: the formals of a lambda
// (name -> has default), {} for a plain x: lambda or a builtin, and an error
// for anything else. Functors are lib.functionArgs's job, not the builtin's.
func builtinFunctionArgs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	f, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	out := Attrs(false)
	switch f.Kind {
	case VKLambda:
		if f.Lambda.Formals != nil {
			for _, p := range f.Lambda.Formals.Params {
				out.Attrs.Binds[ev.Intern.Intern(p.Name)] = &AttrBinding{Value: Bool(p.Default != nil)}
			}
		}
	case VKBuiltin, VKPartialBuiltin:
	default:
		return nil, evalErr(pos, "'functionArgs' requires a function")
	}
	return out, nil
}

// builtinAddErrorContext is Nix's prim_addErrorContext: force the value, and
// only if that fails evaluate the message and prepend it to the error.
// Forcing the message up front would build every context string the module
// system passes (one per option definition) even when nothing fails.
func builtinAddErrorContext(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	v, err := ev.forceValue(args[1])
	if err == nil {
		return v, nil
	}
	msg, merr := ev.coerceToString(args[0], CoerceContext{Mode: CoerceString, Pos: pos})
	if merr != nil || msg.String == "" {
		return nil, err
	}
	if ee, ok := err.(*EvalError); ok {
		return nil, &EvalError{Pos: ee.Pos, Msg: msg.String + " " + ee.Msg, Thrown: ee.Thrown}
	}
	return nil, fmt.Errorf("%s: %w", msg.String, err)
}
