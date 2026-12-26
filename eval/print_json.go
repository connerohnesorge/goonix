// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
)

// PrintJSON returns v as nix-instantiate --eval --json prints it. Without
// strict, a value inside v that is not evaluated yet is an error, as in Nix.
// With the error for text that is not UTF-8 it returns what Nix prints first.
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
	if err := p.value(v); err != nil {
		return "", nil, err
	}
	return p.out.String(), p.ctx.elems, p.invalid
}

// jsonPrinter writes values as JSON. It does not use encoding/json for sets
// and lists, which stops at a depth of 10,000.
type jsonPrinter struct {
	ev       *Evaluator
	out      strings.Builder
	strict   bool
	ctx      contextUnion
	printing map[any]bool // the sets and lists around the current value

	// invalid is the first string that is not UTF-8. Nix evaluates everything
	// before it writes, so an evaluation error counts more. out then ends
	// where the string starts. Nix also prints the start of a string that is
	// longer than 500 bytes.
	invalid error
}

func (p *jsonPrinter) write(s string) {
	if p.invalid == nil {
		p.out.WriteString(s)
	}
}

func (p *jsonPrinter) value(v *Value) error {
	fv := v
	if p.strict {
		var err error
		if fv, err = p.ev.forceValue(v); err != nil {
			return err
		}
	} else if fv = p.ev.peekValue(v); fv == nil {
		return errors.New("cannot convert a thunk to JSON")
	}
	switch fv.Kind {
	case VKNull:
		p.write("null")
	case VKBool:
		p.write(strconv.FormatBool(fv.Bool))
	case VKInt:
		p.write(strconv.FormatInt(fv.Int, 10))
	case VKFloat:
		if nixFloatNonFinite(fv.Float) {
			p.write("null")
		} else {
			p.write(formatNixJSONFloat(fv.Float))
		}
	case VKString:
		p.ctx.add(fv.Ctx)
		return p.string(fv.String)
	case VKPath:
		s, ctx, err := p.ev.jsonCopiedPath(fv.Path)
		if err != nil {
			return err
		}
		p.ctx.add(ctx)
		return p.string(s)
	case VKList:
		return p.list(fv.List)
	case VKAttrs:
		return p.set(fv)
	default:
		return fmt.Errorf("cannot convert %s to JSON", nixShowType(fv))
	}
	return nil
}

func (p *jsonPrinter) string(s string) error {
	if i := invalidUTF8(s); i >= 0 {
		p.write(`"`)
		if p.invalid == nil {
			p.invalid = fmt.Errorf("[json.exception.type_error.316] invalid UTF-8 byte at index %d: 0x%02X", i, s[i])
		}
		return nil
	}
	b, err := marshalNixJSON(s)
	if err != nil {
		return err
	}
	p.write(string(b))
	return nil
}

func (p *jsonPrinter) list(elems []*Value) error {
	if len(elems) == 0 {
		p.write("[]")
		return nil
	}
	leave, err := enterNested(p.printing, &elems[0])
	if err != nil {
		return err
	}
	defer leave()
	for i, el := range elems {
		if i == 0 {
			p.write("[")
		} else {
			p.write(",")
		}
		if err := p.value(el); err != nil {
			return err
		}
	}
	p.write("]")
	return nil
}

// set prints a set as Nix's printValueAsJSON does. A set with __toString is
// the string that gives, and one with outPath is its outPath alone, so a
// derivation does not lead back into itself through its out attribute.
func (p *jsonPrinter) set(set *Value) error {
	ev := p.ev
	leave, err := enterNested(p.printing, set.Attrs)
	if err != nil {
		return err
	}
	defer leave()
	if b := set.Attrs.Binds[ev.Intern.Intern("__toString")]; b != nil {
		f, err := ev.attrBindingValue(b)
		if err != nil {
			return err
		}
		result, err := ev.applyCallable(f, set, parser.Pos{})
		if err != nil {
			return err
		}
		// Unlike a path elsewhere in the value, one from here is not copied
		// to the store.
		s, err := ev.coerceToString(result, CoerceContext{Mode: CoerceStrict})
		if err != nil {
			return err
		}
		p.ctx.add(s.Ctx)
		return p.string(s.String)
	}
	if b := set.Attrs.Binds[ev.Intern.Intern("outPath")]; b != nil {
		return p.value(bindingValue(b))
	}
	p.write("{")
	for i, name := range attrNames(ev, set) {
		if i > 0 {
			p.write(",")
		}
		if err := p.string(name); err != nil {
			return err
		}
		p.write(":")
		if err := p.value(bindingValue(set.Attrs.Binds[ev.Intern.Intern(name)])); err != nil {
			return err
		}
	}
	p.write("}")
	return nil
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
