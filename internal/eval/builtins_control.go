// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"fmt"
	"os"

	"github.com/connerohnesorge/goonix/internal/parser"
)

func builtinTypeOf(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	v, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	return Str(typeName(v), pos), nil
}

// isType is builtins.isInt and the like. A set with a __functor is no function.
func isType(name string) BuiltinFunc {
	return func(ev *Evaluator, _ parser.Pos, args []*Value) (*Value, error) {
		v, err := ev.forceValue(args[0])
		if err != nil {
			return nil, err
		}
		return Bool(typeName(v) == name), nil
	}
}

func builtinSeq(ev *Evaluator, _ parser.Pos, args []*Value) (*Value, error) {
	if _, err := ev.forceValue(args[0]); err != nil {
		return nil, err
	}
	return args[1], nil
}

func builtinDeepSeq(ev *Evaluator, _ parser.Pos, args []*Value) (*Value, error) {
	if err := ev.ForceDeep(args[0]); err != nil {
		return nil, err
	}
	return args[1], nil
}

// builtinTryEval catches what throw and assert raise, and no other error.
func builtinTryEval(ev *Evaluator, _ parser.Pos, args []*Value) (*Value, error) {
	v := args[0]
	_, err := ev.forceValue(v)
	if err != nil {
		if !isThrown(err) {
			return nil, err
		}
		v = Bool(false)
	}
	return ev.AttrsOf(map[string]*Value{"success": Bool(err == nil), "value": v}), nil
}

func builtinThrow(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	msg, err := ev.copiedString(args[0], pos)
	if err != nil {
		return nil, err
	}
	return nil, thrownErr(pos, "%s", msg.Text())
}

func builtinAbort(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	msg, err := ev.copiedString(args[0], pos)
	if err != nil {
		return nil, err
	}
	return nil, evalErr(pos, "evaluation aborted with the following error message: '%s'", msg.Text())
}

// builtinAddErrorContext evaluates the message only if the value fails: the
// module system passes one for every definition of an option.
func builtinAddErrorContext(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	v, err := ev.forceValue(args[1])
	if err == nil {
		return v, nil
	}
	msg, msgErr := ev.coerceToString(args[0], CoerceContext{Pos: pos})
	if msgErr != nil {
		return nil, msgErr
	}
	if e, ok := err.(*EvalError); ok {
		withContext := *e
		withContext.Context = append([]string{msg.Text()}, e.Context...)
		return nil, &withContext
	}
	return nil, err
}

func builtinTrace(ev *Evaluator, _ parser.Pos, args []*Value) (*Value, error) {
	v, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	text := v.Text()
	if v.Kind != VKString {
		if text, err = ev.traceText(v); err != nil {
			return nil, err
		}
	}
	fmt.Fprintln(os.Stderr, "trace: "+text)
	return args[1], nil
}

// second is a builtin that ignores its first argument, as traceVerbose does if
// --trace-verbose is not given.
func second(_ *Evaluator, _ parser.Pos, args []*Value) (*Value, error) { return args[1], nil }

func builtinWarn(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	msg, err := ev.forceStringValue(args[0], pos)
	if err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stderr, "evaluation warning: "+msg.Text())
	return args[1], nil
}

func (ev *Evaluator) warn(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "warning: "+format+"\n", args...)
}

func builtinBreak(_ *Evaluator, _ parser.Pos, args []*Value) (*Value, error) { return args[0], nil }
