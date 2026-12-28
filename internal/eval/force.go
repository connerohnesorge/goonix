// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"github.com/connerohnesorge/goonix/internal/parser"
)

// The force functions evaluate a value and check its type, as the functions of
// the same name in Nix do.

// typeError is Nix's error for a value that is not of the wanted type.
func (ev *Evaluator) typeError(pos parser.Pos, want string, v *Value) error {
	return evalErr(pos, "expected %s but found %s: %s", want, nixShowType(v), ev.errorPrint(v))
}

func (ev *Evaluator) forceKind(v *Value, pos parser.Pos, kind ValueKind, want string) (*Value, error) {
	v, err := ev.forceValue(v)
	if err != nil {
		return nil, err
	}
	if v.Kind != kind {
		return nil, ev.typeError(pos, want, v)
	}
	return v, nil
}

func (ev *Evaluator) forceInt(v *Value, pos parser.Pos) (int64, error) {
	v, err := ev.forceKind(v, pos, VKInt, "an integer")
	if err != nil {
		return 0, err
	}
	return v.Int(), nil
}

// forceFloat accepts an integer too.
func (ev *Evaluator) forceFloat(v *Value, pos parser.Pos) (float64, error) {
	v, err := ev.forceValue(v)
	if err != nil {
		return 0, err
	}
	switch v.Kind {
	case VKInt:
		return float64(v.Int()), nil
	case VKFloat:
		return v.Float(), nil
	}
	return 0, ev.typeError(pos, "a float", v)
}

func (ev *Evaluator) forceBool(v *Value, pos parser.Pos) (bool, error) {
	v, err := ev.forceKind(v, pos, VKBool, "a Boolean")
	if err != nil {
		return false, err
	}
	return v.Bool(), nil
}

func (ev *Evaluator) forceList(v *Value, pos parser.Pos) ([]*Value, error) {
	v, err := ev.forceKind(v, pos, VKList, "a list")
	if err != nil {
		return nil, err
	}
	return v.List(), nil
}

func (ev *Evaluator) forceAttrs(v *Value, pos parser.Pos) (*Value, error) {
	return ev.forceKind(v, pos, VKAttrs, "a set")
}

// forceFunction accepts a set with a __functor too, without looking at what
// the __functor is.
func (ev *Evaluator) forceFunction(v *Value, pos parser.Pos) (*Value, error) {
	v, err := ev.forceValue(v)
	if err != nil {
		return nil, err
	}
	switch v.Kind {
	case VKLambda, VKBuiltin, VKPartialBuiltin:
		return v, nil
	case VKAttrs:
		if v.Attrs().Get(ev.Intern("__functor")) != nil {
			return v, nil
		}
	}
	return nil, ev.typeError(pos, "a function", v)
}

// forceStringValue gives a string with its context.
func (ev *Evaluator) forceStringValue(v *Value, pos parser.Pos) (*Value, error) {
	return ev.forceKind(v, pos, VKString, "a string")
}

// forceString gives a string that must not have a context.
func (ev *Evaluator) forceString(v *Value, pos parser.Pos) (string, error) {
	v, err := ev.forceStringValue(v, pos)
	if err != nil {
		return "", err
	}
	if hasNixStringContext(v.Ctx()) {
		return "", evalErr(pos, "the string '%s' is not allowed to refer to a store path (such as '%s')", v.Text(), v.Ctx()[0])
	}
	return v.Text(), nil
}
