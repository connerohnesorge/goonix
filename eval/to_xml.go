// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"bufio"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
)

func builtinToXML(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	var b strings.Builder
	ctx, err := ev.printXML(&b, args[0], true, false)
	if err != nil {
		return nil, err
	}
	return StrWithContext(b.String(), ctx, pos), nil
}

// PrintXML writes v as nix-instantiate --eval --xml does. Without strict, a
// value that is not evaluated yet is <unevaluated />. With location, functions
// and attributes say where they are defined. When evaluation fails, what has
// been written so far is closed and stays well-formed.
func (ev *Evaluator) PrintXML(w io.Writer, v *Value, strict, location bool) error {
	out := bufio.NewWriter(w)
	_, err := ev.printXML(out, v, strict, location)
	return errors.Join(err, out.Flush())
}

func (ev *Evaluator) printXML(w io.Writer, v *Value, strict, location bool) ([]StringContextElem, error) {
	p := &xmlPrinter{ev: ev, w: w, strict: strict, location: location, drvsSeen: map[string]bool{}, printing: map[any]bool{}}
	p.write("<?xml version='1.0' encoding='utf-8'?>\n")
	done := p.open("expr")
	err := p.value(v)
	done()
	return p.ctx.elems, err
}

type xmlPrinter struct {
	ev               *Evaluator
	w                io.Writer
	strict, location bool
	depth            int
	ctx              contextUnion
	drvsSeen         map[string]bool
	printing         map[any]bool // the sets and lists around the current value
}

// xmlAttr is one name="value" of an element.
type xmlAttr struct{ name, value string }

// write ignores errors: w is a strings.Builder, or a bufio.Writer that
// reports them when it is flushed.
func (p *xmlPrinter) write(s string) { _, _ = io.WriteString(p.w, s) }

func (p *xmlPrinter) tag(name, end string, attrs []xmlAttr) {
	p.write(strings.Repeat("  ", p.depth))
	p.write("<" + name)
	for _, a := range attrs {
		p.write(" " + a.name + `="` + xmlEscaper.Replace(a.value) + `"`)
	}
	p.write(end)
}

func (p *xmlPrinter) empty(name string, attrs ...xmlAttr) { p.tag(name, " />\n", attrs) }

// open starts an element and returns the function that ends it.
func (p *xmlPrinter) open(name string, attrs ...xmlAttr) func() {
	p.tag(name, ">\n", attrs)
	p.depth++
	return func() {
		p.depth--
		p.tag("/"+name, ">\n", nil)
	}
}

// position gives the attributes for a source position, in the order Nix sorts
// them around name. Text that is not from a file has no path.
func (p *xmlPrinter) position(pos *parser.Pos, name ...xmlAttr) []xmlAttr {
	if !p.location || pos == nil || pos.Line == 0 {
		return name
	}
	attrs := []xmlAttr{
		{"column", strconv.Itoa(int(pos.Col))},
		{"line", strconv.Itoa(int(pos.Line))},
	}
	attrs = append(attrs, name...)
	if pos.InFile() {
		attrs = append(attrs, xmlAttr{"path", pos.File})
	}
	return attrs
}

// evaluated returns v's value, or nil when it is not evaluated and need not be.
func (p *xmlPrinter) evaluated(v *Value) (*Value, error) {
	if p.strict {
		return p.ev.forceValue(v)
	}
	return p.ev.peekValue(v), nil
}

func (p *xmlPrinter) value(v *Value) error {
	fv, err := p.evaluated(v)
	if err != nil {
		return err
	}
	if fv == nil {
		p.empty("unevaluated")
		return nil
	}
	switch fv.Kind {
	case VKInt:
		p.empty("int", xmlAttr{"value", strconv.FormatInt(fv.Int, 10)})
	case VKBool:
		p.empty("bool", xmlAttr{"value", strconv.FormatBool(fv.Bool)})
	case VKFloat:
		p.empty("float", xmlAttr{"value", nixXMLFloat(fv.Float)})
	case VKString:
		p.ctx.add(fv.Ctx)
		p.empty("string", xmlAttr{"value", fv.String})
	case VKPath:
		p.empty("path", xmlAttr{"value", fv.Path})
	case VKNull:
		p.empty("null")
	case VKList:
		defer p.open("list")()
		if len(fv.List) == 0 {
			return nil
		}
		leave, err := enterNested(p.printing, &fv.List[0])
		if err != nil {
			return err
		}
		defer leave()
		for _, el := range fv.List {
			if err := p.value(el); err != nil {
				return err
			}
		}
	case VKAttrs:
		return p.set(fv)
	case VKLambda:
		p.function(fv.Lambda)
	case VKBuiltin:
		if fv.Builtin.Name != "derivation" {
			p.empty("unevaluated")
			return nil
		}
		// In Nix this one is a function in derivation.nix.
		defer p.open("function", p.position(derivationPos(30, 1))...)()
		defer p.open("attrspat", xmlAttr{"ellipsis", "1"}, xmlAttr{"name", "drvAttrs"})()
		p.empty("attr", xmlAttr{"name", "outputs"})
	default:
		p.empty("unevaluated")
	}
	return nil
}

func (p *xmlPrinter) set(set *Value) error {
	drv, err := p.ev.isDerivation(set)
	if err != nil {
		return err
	}
	if !drv {
		defer p.open("attrs")()
		return p.attrs(set)
	}
	var attrs []xmlAttr
	var drvPath string
	for _, name := range []string{"drvPath", "outPath"} {
		b, ok := set.Attrs.Binds[p.ev.Intern.Intern(name)]
		if !ok {
			continue
		}
		v, err := p.evaluated(bindingValue(b))
		if err != nil {
			return err
		}
		if v == nil || v.Kind != VKString {
			continue
		}
		attrs = append(attrs, xmlAttr{name, v.String})
		if name == "drvPath" {
			drvPath = v.String
		}
	}
	defer p.open("derivation", attrs...)()
	// Nix prints the attributes only the first time it sees a drvPath, so a
	// derivation that refers to itself ends.
	if drvPath == "" || p.drvsSeen[drvPath] {
		p.empty("repeated")
		return nil
	}
	p.drvsSeen[drvPath] = true
	return p.attrs(set)
}

func (p *xmlPrinter) attrs(set *Value) error {
	leave, err := enterNested(p.printing, set.Attrs)
	if err != nil {
		return err
	}
	defer leave()
	for _, name := range attrNames(p.ev, set) {
		b := set.Attrs.Binds[p.ev.Intern.Intern(name)]
		done := p.open("attr", p.position(b.Pos, xmlAttr{"name", name})...)
		err := p.value(bindingValue(b))
		done()
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *xmlPrinter) function(l *LambdaValue) {
	var pos *parser.Pos
	if l.Expr != nil {
		pos = &l.Expr.P
	}
	defer p.open("function", p.position(pos)...)()
	if l.Formals == nil {
		p.empty("varpat", xmlAttr{"name", l.SimpleArg})
		return
	}
	var attrs []xmlAttr
	if l.Formals.Ellipsis {
		attrs = append(attrs, xmlAttr{"ellipsis", "1"})
	}
	if l.SimpleArg != "" {
		attrs = append(attrs, xmlAttr{"name", l.SimpleArg})
	}
	defer p.open("attrspat", attrs...)()
	names := make([]string, 0, len(l.Formals.Params))
	for _, f := range l.Formals.Params {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	for _, name := range names {
		p.empty("attr", xmlAttr{"name", name})
	}
}

// maxPrintDepth is how deep sets and lists may nest in JSON and XML. Nix
// reports a stack overflow between 50,000 and 100,000.
const maxPrintDepth = 1 << 16

// enterNested notes that the set or list key is being printed and returns the
// function that ends it. Something inside itself has no end.
func enterNested(printing map[any]bool, key any) (func(), error) {
	if printing[key] || len(printing) >= maxPrintDepth {
		return nil, errors.New("stack overflow (possible infinite recursion)")
	}
	printing[key] = true
	return func() { delete(printing, key) }, nil
}

// bindingValue is the value of an attribute, which may not be evaluated yet.
func bindingValue(b *AttrBinding) *Value {
	if b.Thunk != nil {
		return Deferred(b.Thunk)
	}
	return b.Value
}

// isDerivation reports whether set.type is "derivation". It evaluates type.
func (ev *Evaluator) isDerivation(set *Value) (bool, error) {
	b, ok := set.Attrs.Binds[ev.Intern.Intern("type")]
	if !ok {
		return false, nil
	}
	v, err := ev.forceValue(bindingValue(b))
	if err != nil {
		return false, err
	}
	return v.Kind == VKString && v.String == "derivation", nil
}

func attrNames(ev *Evaluator, set *Value) []string {
	if set == nil || set.Attrs == nil {
		return nil
	}
	keys := make([]string, 0, len(set.Attrs.Binds))
	for sym := range set.Attrs.Binds {
		keys = append(keys, ev.Intern.Lookup(sym))
	}
	sort.Strings(keys)
	return keys
}

func nixXMLFloat(f float64) string {
	if nixFloatNonFinite(f) {
		return formatNixToStringFloat(f)
	}
	return strconv.FormatFloat(f, 'g', 6, 64)
}

// A newline is escaped because XML readers turn it into a space otherwise.
var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "\n", "&#xA;")
