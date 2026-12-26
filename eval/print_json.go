// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
)

// PrintJSON returns v as nix-instantiate --eval --json prints it. Without
// strict, a value inside v that is not evaluated yet is an error, as in Nix.
func (ev *Evaluator) PrintJSON(v *Value, strict bool) (string, error) {
	// The value itself is always evaluated.
	fv, err := ev.forceValue(v)
	if err != nil {
		return "", err
	}
	s, _, err := ev.printJSON(fv, strict)
	return s, err
}

// PrintRaw returns the string that nix eval --raw prints for v: a string, a
// path copied to the store, or a set that converts to one of those.
func (ev *Evaluator) PrintRaw(v *Value) (string, error) {
	s, err := ev.coerceToString(v, CoerceContext{Mode: CoerceStrict, CopyPaths: true})
	if err != nil {
		return "", err
	}
	return s.String, nil
}

func (ev *Evaluator) printJSON(v *Value, strict bool) (string, []StringContextElem, error) {
	p := &jsonPrinter{ev: ev, strict: strict, printing: map[any]bool{}}
	x, err := p.value(v)
	if err != nil {
		return "", nil, err
	}
	b, err := marshalNixJSON(x)
	if err != nil {
		return "", nil, err
	}
	return string(b), p.ctx.elems, nil
}

// jsonPrinter turns values into what encoding/json can write.
type jsonPrinter struct {
	ev       *Evaluator
	strict   bool
	ctx      contextUnion
	printing map[any]bool // the sets and lists around the current value
}

func (p *jsonPrinter) value(v *Value) (any, error) {
	fv := v
	if p.strict {
		var err error
		if fv, err = p.ev.forceValue(v); err != nil {
			return nil, err
		}
	} else if fv = p.ev.peekValue(v); fv == nil {
		return nil, fmt.Errorf("cannot convert a thunk to JSON")
	}
	switch fv.Kind {
	case VKNull:
		return nil, nil
	case VKBool:
		return fv.Bool, nil
	case VKInt:
		return fv.Int, nil
	case VKFloat:
		if nixFloatNonFinite(fv.Float) {
			return nil, nil
		}
		return json.Number(formatNixJSONFloat(fv.Float)), nil
	case VKString:
		return p.string(fv.String, fv.Ctx)
	case VKPath:
		return p.path(fv.Path)
	case VKList:
		return p.list(fv.List)
	case VKAttrs:
		return p.set(fv)
	default:
		return nil, fmt.Errorf("cannot convert %s to JSON", nixShowType(fv))
	}
}

func (p *jsonPrinter) string(s string, ctx []StringContextElem) (any, error) {
	if i := invalidUTF8(s); i >= 0 {
		return nil, fmt.Errorf("[json.exception.type_error.316] invalid UTF-8 byte at index %d: 0x%02X", i, s[i])
	}
	p.ctx.add(ctx)
	return s, nil
}

// path copies a path to the store, or finds out where it would be, and
// returns its store path.
func (p *jsonPrinter) path(path string) (any, error) {
	s, ctx, err := p.ev.jsonCopiedPath(path)
	if err != nil {
		return nil, err
	}
	return p.string(s, ctx)
}

func (p *jsonPrinter) list(elems []*Value) (any, error) {
	out := make([]any, len(elems))
	if len(elems) == 0 {
		return out, nil
	}
	leave, err := enterNested(p.printing, &elems[0])
	if err != nil {
		return nil, err
	}
	defer leave()
	for i, el := range elems {
		if out[i], err = p.value(el); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// set prints a set as Nix's printValueAsJSON does. A set with __toString is
// the string that gives, and one with outPath is its outPath alone, so a
// derivation does not lead back into itself through its out attribute.
func (p *jsonPrinter) set(set *Value) (any, error) {
	ev := p.ev
	leave, err := enterNested(p.printing, set.Attrs)
	if err != nil {
		return nil, err
	}
	defer leave()
	if b := set.Attrs.Binds[ev.Intern.Intern("__toString")]; b != nil {
		f, err := ev.attrBindingValue(b)
		if err != nil {
			return nil, err
		}
		result, err := ev.applyCallable(f, set, parser.Pos{})
		if err != nil {
			return nil, err
		}
		if result, err = ev.forceValue(result); err != nil {
			return nil, err
		}
		if result.Kind == VKPath {
			return p.path(result.Path)
		}
		s, err := ev.coerceToString(result, CoerceContext{Mode: CoerceStrict, CopyPaths: true})
		if err != nil {
			return nil, err
		}
		return p.string(s.String, s.Ctx)
	}
	if b := set.Attrs.Binds[ev.Intern.Intern("outPath")]; b != nil {
		return p.value(bindingValue(b))
	}
	out := make(map[string]any, len(set.Attrs.Binds))
	// In order of name, so that the first error is the same every time.
	for _, name := range attrNames(ev, set) {
		if _, err := p.string(name, nil); err != nil {
			return nil, err
		}
		v, err := p.value(bindingValue(set.Attrs.Binds[ev.Intern.Intern(name)]))
		if err != nil {
			return nil, err
		}
		out[name] = v
	}
	return out, nil
}

func (ev *Evaluator) jsonCopiedPath(p string) (string, []StringContextElem, error) {
	storeDir := ev.Effects.StoreDir()
	if storeDir == "" {
		storeDir = store.DefaultStoreDir
	}
	if p == storeDir || strings.HasPrefix(p, storeDir+"/") {
		return p, []StringContextElem{{StorePath: p}}, nil
	}
	name := filepath.Base(p)
	if name == "" || name == "." || name == "/" {
		name = "source"
	}
	v, err := ev.materializeTreeSource(p, name)
	if err != nil {
		return "", nil, err
	}
	return v.String, copyStringContext(v.Ctx), nil
}
