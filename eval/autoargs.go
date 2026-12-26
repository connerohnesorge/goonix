// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
)

// This file holds what nix-instantiate does around an expression: --arg and
// --argstr values, calling a function with them, and -A selection paths.

// LazyExpr returns the value of e, evaluated at the top level when needed.
// An --arg that nothing uses is never evaluated.
func (ev *Evaluator) LazyExpr(e parser.Expr) *Value {
	return Deferred(&Thunk{pos: e.Pos(), lazy: func(ev *Evaluator) (*Value, error) {
		return ev.EvalWithBuiltins(e)
	}})
}

// EvalFile evaluates a file, or the default.nix of a directory.
func (ev *Evaluator) EvalFile(path string) (*Value, error) {
	path = resolveImportPath(path)
	if _, err := ev.Effects.Stat(path); err != nil {
		return nil, fmt.Errorf("path '%s' does not exist", path)
	}
	v, err := ev.importModule(path)
	if err != nil {
		return nil, err
	}
	return ev.forceValue(v)
}

// AttrsOf returns an attribute set of values.
func (ev *Evaluator) AttrsOf(values map[string]*Value) *Value {
	av := Attrs(false)
	for name, v := range values {
		av.Attrs.Binds[ev.Intern.Intern(name)] = &AttrBinding{Value: v}
	}
	return av
}

// AutoCall is Nix's autoCallFunction. A function that takes a set is called
// with the members of args it accepts, or with all of args when it has an
// ellipsis. Any other value is returned as it is.
func (ev *Evaluator) AutoCall(args, v *Value) (*Value, error) {
	fv, err := ev.forceValue(v)
	if err != nil {
		return nil, err
	}
	for calls := 0; fv.Kind == VKAttrs; calls++ {
		b, ok := fv.Attrs.Binds[ev.Intern.Intern("__functor")]
		if !ok {
			return fv, nil
		}
		functor, err := ev.attrBindingValue(b)
		if err != nil {
			return nil, err
		}
		if calls == maxPackageDepth {
			return nil, errors.New("stack overflow (possible infinite recursion)")
		}
		if fv, err = ev.applyCallable(functor, fv, parser.Pos{}); err != nil {
			return nil, err
		}
		if fv, err = ev.forceValue(fv); err != nil {
			return nil, err
		}
	}
	if fv.Kind != VKLambda || fv.Lambda.Formals == nil {
		return fv, nil
	}
	passed := args
	if !fv.Lambda.Formals.Ellipsis {
		passed = Attrs(false)
		for _, f := range fv.Lambda.Formals.Params {
			sym := ev.Intern.Intern(f.Name)
			if b, ok := args.Attrs.Binds[sym]; ok {
				passed.Attrs.Binds[sym] = b
			} else if f.Default == nil {
				return nil, evalErr(f.P, "cannot evaluate a function that has an argument without a value ('%s'); pass it with --arg or --argstr", f.Name)
			}
		}
	}
	called, err := ev.applyCallable(fv, passed, parser.Pos{})
	if err != nil {
		return nil, err
	}
	return ev.forceValue(called)
}

// SelectPath is Nix's findAlongAttrPath: it follows a selection path such as
// python3Packages.numpy or tests.0 from v, and calls the functions on the way
// with args. The value it returns is evaluated but not called.
func (ev *Evaluator) SelectPath(args, v *Value, path string) (*Value, error) {
	tokens, err := splitSelectionPath(path)
	if err != nil {
		return nil, err
	}
	for _, name := range tokens {
		fv, err := ev.AutoCall(args, v)
		if err != nil {
			return nil, err
		}
		// A number is always a list index, even in quotes.
		if i, err := strconv.ParseUint(strings.TrimPrefix(name, "+"), 10, 32); err == nil {
			if fv.Kind != VKList {
				return nil, fmt.Errorf("the expression selected by the selection path '%s' should be a list but is %s", path, nixShowType(fv))
			}
			if i >= uint64(len(fv.List)) {
				return nil, fmt.Errorf("list index %d in selection path '%s' is out of range", i, path)
			}
			v = fv.List[i]
			continue
		}
		if fv.Kind != VKAttrs {
			return nil, fmt.Errorf("the expression selected by the selection path '%s' should be a set but is %s", path, nixShowType(fv))
		}
		if name == "" {
			return nil, fmt.Errorf("empty attribute name in selection path '%s'", path)
		}
		b, ok := fv.Attrs.Binds[ev.Intern.Intern(name)]
		if !ok {
			return nil, fmt.Errorf("attribute '%s' in selection path '%s' not found", name, path)
		}
		if v, err = ev.attrBindingValue(b); err != nil {
			return nil, err
		}
	}
	return ev.forceValue(v)
}

// splitSelectionPath splits at dots outside double quotes. As in Nix, an
// empty last part is dropped, so "" selects the value itself.
func splitSelectionPath(path string) ([]string, error) {
	var parts []string
	var cur strings.Builder
	quoted := false
	for i := 0; i < len(path); i++ {
		switch c := path[i]; {
		case c == '"':
			quoted = !quoted
		case c == '.' && !quoted:
			parts = append(parts, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	if quoted {
		return nil, fmt.Errorf("missing closing quote in selection path '%s'", path)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts, nil
}
