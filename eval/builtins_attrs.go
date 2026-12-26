// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"maps"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
)

func builtinAttrNames(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	names := ev.sortedNames(set.Attrs())
	out := make([]*Value, len(names))
	for i, name := range names {
		out[i] = Str(name, pos)
	}
	return List(out...), nil
}

func builtinAttrValues(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	names := ev.sortedNames(set.Attrs())
	out := make([]*Value, len(names))
	for i, name := range names {
		out[i] = set.Attrs().Get(ev.Intern(name)).Value
	}
	return List(out...), nil
}

// nameAndSet evaluates the arguments of a builtin that takes the name of an
// attribute and a set.
func (ev *Evaluator) nameAndSet(args []*Value, pos parser.Pos) (string, *Value, error) {
	name, err := ev.forceString(args[0], pos)
	if err != nil {
		return "", nil, err
	}
	set, err := ev.forceAttrs(args[1], pos)
	return name, set, err
}

func builtinGetAttr(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	name, set, err := ev.nameAndSet(args, pos)
	if err != nil {
		return nil, err
	}
	return ev.getAttr(set, ev.Intern(name), pos)
}

func builtinHasAttr(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	name, set, err := ev.nameAndSet(args, pos)
	if err != nil {
		return nil, err
	}
	return Bool(set.Attrs().Get(ev.Intern(name)) != nil), nil
}

func builtinUnsafeGetAttrPos(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	name, set, err := ev.nameAndSet(args, pos)
	if err != nil {
		return nil, err
	}
	b := set.Attrs().Get(ev.Intern(name))
	if b == nil {
		return Null(), nil
	}
	return ev.position(b.Pos), nil
}

// position is a source position as __curPos and unsafeGetAttrPos give it: null
// if it is not in a file. Its numbers count as not evaluated yet.
func (ev *Evaluator) position(p parser.Pos) *Value {
	at := p.Place()
	if !at.InFile() {
		return Null()
	}
	number := func(n int) *Value {
		return lazy(p, func(*Evaluator) (*Value, error) { return Int(int64(n)), nil })
	}
	file := at.File
	if name, ok := strings.CutPrefix(file, "<nix/"); ok {
		file = "/" + strings.TrimSuffix(name, ">")
	}
	return ev.AttrsOf(map[string]*Value{
		"file":   Str(file, p),
		"line":   number(at.Line),
		"column": number(at.Col),
	})
}

func builtinRemoveAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	names, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	removed := make(map[Symbol]bool, len(names))
	for _, el := range names {
		name, err := ev.forceString(el, pos)
		if err != nil {
			return nil, err
		}
		removed[ev.Intern(name)] = true
	}
	out := make([]Attr, 0, set.Attrs().Len())
	for _, a := range set.Attrs().All() {
		if !removed[a.Sym] {
			out = append(out, a)
		}
	}
	return Attrs(&AttrSet{attrs: out}), nil
}

// builtinListToAttrs keeps the first of two equal names. Nix does not look for
// a value in the second one.
func builtinListToAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	list, err := ev.forceList(args[0], pos)
	if err != nil {
		return nil, err
	}
	nameSym, valueSym := ev.Intern("name"), ev.Intern("value")
	out := make([]Attr, 0, len(list))
	seen := make(map[Symbol]bool, len(list))
	for _, el := range list {
		item, err := ev.forceAttrs(el, pos)
		if err != nil {
			return nil, err
		}
		nameBind := item.Attrs().Get(nameSym)
		if nameBind == nil {
			return nil, missingAttr(pos, "name")
		}
		name, err := ev.forceString(nameBind.Value, pos)
		if err != nil {
			return nil, err
		}
		sym := ev.Intern(name)
		if seen[sym] {
			continue
		}
		seen[sym] = true
		value := item.Attrs().Get(valueSym)
		if value == nil {
			return nil, missingAttr(pos, "value")
		}
		out = append(out, Attr{sym, value.Pos, value.Value})
	}
	return Attrs(newAttrSet(out)), nil
}

func builtinIntersectAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	left, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	right, err := ev.forceAttrs(args[1], pos)
	if err != nil {
		return nil, err
	}
	small, large := left.Attrs(), right.Attrs()
	if large.Len() < small.Len() {
		small, large = large, small
	}
	var out []Attr
	for _, a := range small.All() {
		if large.Has(a.Sym) {
			out = append(out, *right.Attrs().Get(a.Sym))
		}
	}
	return Attrs(&AttrSet{attrs: out}), nil
}

func builtinCatAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	name, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	sym := ev.Intern(name)
	var out []*Value
	for _, el := range list {
		set, err := ev.forceAttrs(el, pos)
		if err != nil {
			return nil, err
		}
		if b := set.Attrs().Get(sym); b != nil {
			out = append(out, b.Value)
		}
	}
	return List(out...), nil
}

// builtinMapAttrs evaluates the function only when an attribute is used: a set
// can take the function from itself, as idrisPackages does.
func builtinMapAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	set, err := ev.forceAttrs(args[1], pos)
	if err != nil {
		return nil, err
	}
	attrs := set.Attrs().All()
	values := lazyCalls(len(attrs), &callThunk{f: args[0], pos: pos, attrs: attrs})
	out := make([]Attr, len(attrs))
	for i, a := range attrs {
		out[i] = Attr{Sym: a.Sym, Value: &values[i]}
	}
	return Attrs(&AttrSet{attrs: out}), nil
}

func builtinZipAttrsWith(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if _, err := ev.forceFunction(args[0], pos); err != nil {
		return nil, err
	}
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	values := map[Symbol][]*Value{}
	for _, el := range list {
		set, err := ev.forceAttrs(el, pos)
		if err != nil {
			return nil, err
		}
		for _, a := range set.Attrs().All() {
			values[a.Sym] = append(values[a.Sym], a.Value)
		}
	}
	lists := make([]Attr, 0, len(values))
	for _, sym := range slices.Sorted(maps.Keys(values)) {
		lists = append(lists, Attr{Sym: sym, Value: List(values[sym]...)})
	}
	calls := lazyCalls(len(lists), &callThunk{f: args[0], pos: pos, attrs: lists})
	out := make([]Attr, len(lists))
	for i, a := range lists {
		out[i] = Attr{Sym: a.Sym, Value: &calls[i]}
	}
	return Attrs(&AttrSet{attrs: out}), nil
}

// builtinFunctionArgs gives the names that a function takes from a set, and
// whether each has a default.
func builtinFunctionArgs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	f, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	out := Attrs(&AttrSet{})
	switch f.Kind {
	case VKLambda:
		if formals := f.Lambda().Expr.Formals; formals != nil {
			for i := range formals.Params {
				p := &formals.Params[i]
				out.Attrs().put(Attr{Sym: Symbol(p.Sym), Value: Bool(p.Default != nil), Pos: p.P})
			}
		}
	case VKBuiltin, VKPartialBuiltin:
	default:
		return nil, evalErr(pos, "'functionArgs' requires a function")
	}
	return out, nil
}

// builtinParseDrvName splits a name before the first dash that no letter
// follows.
func builtinParseDrvName(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	name, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, err
	}
	version := ""
	for i := 0; i+1 < len(name); i++ {
		if c := name[i+1] | 0x20; name[i] == '-' && (c < 'a' || c > 'z') {
			name, version = name[:i], name[i+1:]
			break
		}
	}
	return ev.AttrsOf(map[string]*Value{"name": Str(name, pos), "version": Str(version, pos)}), nil
}

func builtinGroupBy(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	f, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	groups := map[Symbol][]*Value{}
	for _, el := range list {
		key, err := ev.call(f, pos, el)
		if err != nil {
			return nil, err
		}
		name, err := ev.forceString(key, pos)
		if err != nil {
			return nil, err
		}
		sym := ev.Intern(name)
		groups[sym] = append(groups[sym], el)
	}
	out := make([]Attr, 0, len(groups))
	for sym, elems := range groups {
		out = append(out, Attr{Sym: sym, Value: List(elems...)})
	}
	return Attrs(newAttrSet(out)), nil
}
