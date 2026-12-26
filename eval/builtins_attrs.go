// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
	"maps"
	"slices"
)

func builtinAttrNames(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	names := ev.sortedNames(set.Attrs)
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
	names := ev.sortedNames(set.Attrs)
	out := make([]*Value, len(names))
	for i, name := range names {
		out[i] = set.Attrs.Binds[ev.Intern.Intern(name)].unforced()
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
	return ev.getAttr(set, name, pos)
}

func builtinHasAttr(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	name, set, err := ev.nameAndSet(args, pos)
	if err != nil {
		return nil, err
	}
	return Bool(set.Attrs.Binds[ev.Intern.Intern(name)] != nil), nil
}

func builtinUnsafeGetAttrPos(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	name, set, err := ev.nameAndSet(args, pos)
	if err != nil {
		return nil, err
	}
	b := set.Attrs.Binds[ev.Intern.Intern(name)]
	if b == nil {
		return Null(), nil
	}
	return ev.position(b.Pos), nil
}

// position is a source position as __curPos and unsafeGetAttrPos give it: null
// if it is not in a file. Its numbers count as not evaluated yet.
func (ev *Evaluator) position(p *parser.Pos) *Value {
	if p == nil || !p.InFile() {
		return Null()
	}
	number := func(n int32) *Value {
		return Deferred(&Thunk{lazy: func(*Evaluator) (*Value, error) { return Int(int64(n)), nil }})
	}
	return ev.set(map[string]*Value{
		"file":   Str(p.File, *p),
		"line":   number(p.Line),
		"column": number(p.Col),
	})
}

// set makes an attribute set. Names that are new get their age in the order of
// the alphabet.
func (ev *Evaluator) set(attrs map[string]*Value) *Value {
	out := Attrs(false)
	for _, name := range slices.Sorted(maps.Keys(attrs)) {
		b := binding(attrs[name], nil)
		out.Attrs.Binds[ev.Intern.Intern(name)] = &b
	}
	return out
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
	removed := make(map[data.Symbol]bool, len(names))
	for _, el := range names {
		name, err := ev.forceString(el, pos)
		if err != nil {
			return nil, err
		}
		removed[ev.Intern.Intern(name)] = true
	}
	out := Attrs(false)
	for sym, b := range set.Attrs.Binds {
		if !removed[sym] {
			out.Attrs.Binds[sym] = b
		}
	}
	return out, nil
}

// builtinListToAttrs keeps the first of two equal names. Nix does not look for
// a value in the second one.
func builtinListToAttrs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	list, err := ev.forceList(args[0], pos)
	if err != nil {
		return nil, err
	}
	nameSym, valueSym := ev.Intern.Intern("name"), ev.Intern.Intern("value")
	out := Attrs(false)
	for _, el := range list {
		item, err := ev.forceAttrs(el, pos)
		if err != nil {
			return nil, err
		}
		nameBind := item.Attrs.Binds[nameSym]
		if nameBind == nil {
			return nil, missingAttr(pos, "name")
		}
		name, err := ev.forceString(nameBind.unforced(), pos)
		if err != nil {
			return nil, err
		}
		sym := ev.Intern.Intern(name)
		if out.Attrs.Binds[sym] != nil {
			continue
		}
		value := item.Attrs.Binds[valueSym]
		if value == nil {
			return nil, missingAttr(pos, "value")
		}
		out.Attrs.Binds[sym] = value
	}
	return out, nil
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
	small := left.Attrs.Binds
	if len(right.Attrs.Binds) < len(small) {
		small = right.Attrs.Binds
	}
	out := Attrs(false)
	for sym := range small {
		if b := right.Attrs.Binds[sym]; b != nil && left.Attrs.Binds[sym] != nil {
			out.Attrs.Binds[sym] = b
		}
	}
	return out, nil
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
	sym := ev.Intern.Intern(name)
	var out []*Value
	for _, el := range list {
		set, err := ev.forceAttrs(el, pos)
		if err != nil {
			return nil, err
		}
		if b := set.Attrs.Binds[sym]; b != nil {
			out = append(out, b.unforced())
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
	out := Attrs(false)
	for sym, b := range set.Attrs.Binds {
		name := Str(ev.Intern.Lookup(sym), pos)
		mapped := binding(lazyCall(args[0], pos, name, b.unforced()), nil)
		out.Attrs.Binds[sym] = &mapped
	}
	return out, nil
}

func builtinZipAttrsWith(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if _, err := ev.forceFunction(args[0], pos); err != nil {
		return nil, err
	}
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	values := map[data.Symbol][]*Value{}
	for _, el := range list {
		set, err := ev.forceAttrs(el, pos)
		if err != nil {
			return nil, err
		}
		for sym, b := range set.Attrs.Binds {
			values[sym] = append(values[sym], b.unforced())
		}
	}
	out := Attrs(false)
	for sym, vs := range values {
		name := Str(ev.Intern.Lookup(sym), pos)
		zipped := binding(lazyCall(args[0], pos, name, List(vs...)), nil)
		out.Attrs.Binds[sym] = &zipped
	}
	return out, nil
}

// builtinFunctionArgs gives the names that a function takes from a set, and
// whether each has a default.
func builtinFunctionArgs(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	f, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	out := Attrs(false)
	switch f.Kind {
	case VKLambda:
		if formals := f.Lambda.Expr.Formals; formals != nil {
			for i := range formals.Params {
				p := &formals.Params[i]
				out.Attrs.Binds[ev.Intern.Intern(p.Name)] = &AttrBinding{Value: Bool(p.Default != nil), Pos: &p.P}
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
	return ev.set(map[string]*Value{"name": Str(name, pos), "version": Str(version, pos)}), nil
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
	groups := map[data.Symbol][]*Value{}
	for _, el := range list {
		key, err := ev.call(f, pos, el)
		if err != nil {
			return nil, err
		}
		name, err := ev.forceString(key, pos)
		if err != nil {
			return nil, err
		}
		sym := ev.Intern.Intern(name)
		groups[sym] = append(groups[sym], el)
	}
	out := Attrs(false)
	for sym, elems := range groups {
		out.Attrs.Binds[sym] = &AttrBinding{Value: List(elems...)}
	}
	return out, nil
}
