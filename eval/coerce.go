// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
)

// CoerceMode selects Nix coerceToString rules for non-string types.
type CoerceMode int

const (
	// CoerceStrict rejects null, bool, int, float, and list (attrsets use __toString / outPath).
	CoerceStrict CoerceMode = iota
	// CoerceString is Nix string/derivation-env/toString coercion: null→"", bool→1/"", numbers, lists joined with spaces.
	CoerceString
)

// CoerceContext configures coerceToString.
type CoerceContext struct {
	Mode CoerceMode
	Pos  parser.Pos
	// CopyPaths copies non-store filesystem paths into the store (derivation env / realised strings).
	CopyPaths bool
}

func copyStringContext(ctx []StringContextElem) []StringContextElem {
	if len(ctx) == 0 {
		return nil
	}
	out := make([]StringContextElem, len(ctx))
	copy(out, ctx)
	return out
}

func mergeStringContexts(a, b []StringContextElem) []StringContextElem {
	var u contextUnion
	u.add(a)
	u.add(b)
	return u.elems
}

// contextUnion collects contexts, each element once. Without that, a context
// can double in size with every string that is built from another one twice.
type contextUnion struct {
	elems []StringContextElem
	seen  map[StringContextElem]struct{} // set once elems is long
}

func (u *contextUnion) add(ctx []StringContextElem) {
	for _, e := range ctx {
		if u.seen == nil {
			if slices.Contains(u.elems, e) {
				continue
			}
			if len(u.elems) == 16 {
				u.seen = make(map[StringContextElem]struct{}, 32)
				for _, have := range u.elems {
					u.seen[have] = struct{}{}
				}
			}
		} else if _, ok := u.seen[e]; ok {
			continue
		}
		if u.seen != nil {
			u.seen[e] = struct{}{}
		}
		u.elems = append(u.elems, e)
	}
}

// forceStringValue forces v, which must be a string, and keeps its context.
func (ev *Evaluator) forceStringValue(v *Value, pos parser.Pos) (*Value, error) {
	fv, err := ev.mustWHNF(v, pos)
	if err != nil {
		return nil, err
	}
	if fv.Kind != VKString {
		return nil, evalErr(pos, "expected a string but found %s", nixShowType(fv))
	}
	return fv, nil
}

// coerceToString implements Nix EvalState::coerceToString for string contexts.
func (ev *Evaluator) coerceToString(v *Value, cc CoerceContext) (*Value, error) {
	pos := cc.Pos
	fv, err := ev.mustWHNF(v, pos)
	if err != nil {
		return nil, err
	}

	switch fv.Kind {
	case VKString:
		return StrWithContext(fv.String, copyStringContext(fv.Ctx), pos), nil
	case VKPath:
		return ev.coercePathToString(fv, pos, cc.CopyPaths)
	case VKAttrs:
		return ev.coerceAttrSetToString(fv, cc)
	case VKNull, VKBool, VKInt, VKFloat, VKList:
		if cc.Mode != CoerceString {
			return nil, ev.strictCoerceError(pos, fv)
		}
		return ev.coerceToStringScalarList(fv, cc)
	default:
		return nil, ev.coerceTypeError(pos, fv)
	}
}

func (ev *Evaluator) strictCoerceError(pos parser.Pos, fv *Value) error {
	switch fv.Kind {
	case VKNull:
		return evalErr(pos, "cannot coerce null to a string: null")
	case VKBool:
		shown := "false"
		if fv.Bool {
			shown = "true"
		}
		return evalErr(pos, "cannot coerce a Boolean to a string: %s", shown)
	case VKInt:
		return evalErr(pos, "cannot coerce an integer to a string: %d", fv.Int)
	case VKFloat:
		return evalErr(pos, "cannot coerce a float to a string: %s", nixXMLFloat(fv.Float))
	default:
		return ev.coerceTypeError(pos, fv)
	}
}

func (ev *Evaluator) coerceToStringScalarList(fv *Value, cc CoerceContext) (*Value, error) {
	pos := cc.Pos
	switch fv.Kind {
	case VKNull:
		return Str("", pos), nil
	case VKBool:
		if fv.Bool {
			return Str("1", pos), nil
		}
		return Str("", pos), nil
	case VKInt:
		return Str(strconv.FormatInt(fv.Int, 10), pos), nil
	case VKFloat:
		return Str(formatNixToStringFloat(fv.Float), pos), nil
	case VKList:
		var out strings.Builder
		var ctx contextUnion
		for i, el := range fv.List {
			sv, err := ev.coerceToString(el, cc)
			if err != nil {
				return nil, err
			}
			out.WriteString(sv.String)
			ctx.add(sv.Ctx)
			if i == len(fv.List)-1 {
				break
			}
			// As in Nix, no space follows an empty list.
			if el, err = ev.forceValue(el); err != nil {
				return nil, err
			}
			if el.Kind != VKList || len(el.List) != 0 {
				out.WriteByte(' ')
			}
		}
		return StrWithContext(out.String(), ctx.elems, pos), nil
	default:
		return nil, evalErr(pos, "cannot coerce %s to string", valueKindName(fv.Kind))
	}
}

func (ev *Evaluator) coerceAttrSetToString(fv *Value, cc CoerceContext) (*Value, error) {
	if fv == nil || fv.Kind != VKAttrs {
		return nil, evalErr(cc.Pos, "cannot coerce %s to string", valueKindName(VKAttrs))
	}
	intern := ev.Intern
	if b := fv.Attrs.Binds[intern.Intern("__toString")]; b != nil {
		tv, err := ev.attrsBindingForce(b)
		if err != nil {
			return nil, err
		}
		result, err := ev.applyCallable(tv, fv, cc.Pos)
		if err != nil {
			return nil, err
		}
		return ev.coerceToString(result, cc)
	}
	if b := fv.Attrs.Binds[intern.Intern("outPath")]; b != nil {
		tv, err := ev.attrsBindingForce(b)
		if err != nil {
			return nil, err
		}
		return ev.coerceToString(tv, cc)
	}
	return nil, ev.coerceTypeError(cc.Pos, fv)
}

func (ev *Evaluator) coercePathToString(fv *Value, pos parser.Pos, copyPaths bool) (*Value, error) {
	p := fv.Path
	storeDir := ev.Effects.StoreDir()
	if storeDir == "" {
		storeDir = store.DefaultStoreDir
	}
	ctx := pathStringContext(p, storeDir)
	if strings.HasPrefix(p, storeDir+"/") || p == storeDir {
		return StrWithContext(p, ctx, pos), nil
	}
	if !copyPaths {
		return StrWithContext(p, ctx, pos), nil
	}
	cfg := store.Config{StoreDir: storeDir}
	name := filepath.Base(p)
	if name == "" || name == "." || name == "/" {
		name = "source"
	}
	storePath, err := cfg.StorePathForFilesystemPath(p, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, evalErr(pos, "path '%s' does not exist", p)
	}
	if err != nil {
		return nil, evalErr(pos, "%s", err.Error())
	}
	ctx = []StringContextElem{{StorePath: storePath}}
	// As in Nix, copyToStore alone decides: every caller that asks for
	// CopyPaths gets the path added to the store.
	ev.copyPathTrace = append(ev.copyPathTrace, CopyPathTraceEvent{SourcePath: p, Pos: pos})
	err = ev.Effects.RealiseStorePath(storePath, func() error {
		return store.CopyPathToStore(p, ev.physicalStorePath(storePath))
	})
	if err != nil {
		return nil, err
	}
	return StrWithContext(storePath, ctx, pos), nil
}

func pathStringContext(p, storeDir string) []StringContextElem {
	if storeDir == "" {
		storeDir = store.DefaultStoreDir
	}
	if strings.HasPrefix(p, storeDir+"/") || p == storeDir {
		return []StringContextElem{{StorePath: p}}
	}
	return nil
}

func hasNixStringContext(ctx []StringContextElem) bool {
	for _, elem := range ctx {
		if elem.DrvPath != "" || elem.StorePath != "" {
			return true
		}
	}
	return false
}

// concatCoercedStrings is one step of a string or path +. Like Nix's
// ExprConcatStrings (coerceMore = false), only strings, paths and sets with
// __toString or outPath coerce; integers, null and lists are errors.
func (ev *Evaluator) concatCoercedStrings(a, b *Value, pos parser.Pos) (*Value, error) {
	fa, err := ev.forceValue(a)
	if err != nil {
		return nil, err
	}
	fb, err := ev.forceValue(b)
	if err != nil {
		return nil, err
	}
	if fa.Kind == VKPath && fb.Kind == VKPath {
		return Path(fa.Path + fb.Path), nil
	}
	if fa.Kind == VKPath {
		cc := CoerceContext{Mode: CoerceStrict, Pos: pos, CopyPaths: false}
		bs, err := ev.coerceToString(fb, cc)
		if err != nil {
			return nil, err
		}
		if hasNixStringContext(bs.Ctx) {
			return nil, evalErr(pos, "a string that refers to a store path cannot be appended to a path")
		}
		return Path(fa.Path + bs.String), nil
	}
	if fb.Kind == VKPath {
		cc := CoerceContext{Mode: CoerceStrict, Pos: pos, CopyPaths: true}
		as, err := ev.coerceToString(fa, cc)
		if err != nil {
			return nil, err
		}
		bs, err := ev.coerceToString(fb, cc)
		if err != nil {
			return nil, err
		}
		return StrWithContext(as.String+bs.String, mergeStringContexts(as.Ctx, bs.Ctx), pos), nil
	}
	cc := CoerceContext{Mode: CoerceStrict, Pos: pos, CopyPaths: false}
	as, err := ev.coerceToString(fa, cc)
	if err != nil {
		return nil, err
	}
	bs, err := ev.coerceToString(fb, cc)
	if err != nil {
		return nil, err
	}
	return StrWithContext(as.String+bs.String, mergeStringContexts(as.Ctx, bs.Ctx), pos), nil
}
