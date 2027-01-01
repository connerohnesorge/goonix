// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"math"

	"github.com/connerohnesorge/goonix/internal/parser"
)

// arithmetic is a builtin on two numbers, on floats if one of them is a float.
func arithmetic(ints func(a, b int64) int64, floats func(a, b float64) float64) BuiltinFunc {
	return func(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
		a, b, err := ev.forceTwo(args)
		if err != nil {
			return nil, err
		}
		if a.Kind == VKFloat || b.Kind == VKFloat {
			x, err := ev.forceFloat(a, pos)
			if err != nil {
				return nil, err
			}
			y, err := ev.forceFloat(b, pos)
			if err != nil {
				return nil, err
			}
			return Float(floats(x, y)), nil
		}
		return integerOp(ints)(ev, pos, []*Value{a, b})
	}
}

// integerOp is a builtin on two integers.
func integerOp(op func(a, b int64) int64) BuiltinFunc {
	return func(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
		a, err := ev.forceInt(args[0], pos)
		if err != nil {
			return nil, err
		}
		b, err := ev.forceInt(args[1], pos)
		if err != nil {
			return nil, err
		}
		return Int(op(a, b)), nil
	}
}

func (ev *Evaluator) forceTwo(args []*Value) (a, b *Value, err error) {
	if a, err = ev.forceValue(args[0]); err != nil {
		return nil, nil, err
	}
	b, err = ev.forceValue(args[1])
	return a, b, err
}

func builtinDiv(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	a, b, err := ev.forceTwo(args)
	if err != nil {
		return nil, err
	}
	divisor, err := ev.forceFloat(b, pos)
	if err != nil {
		return nil, err
	}
	if divisor == 0 {
		return nil, evalErr(pos, "division by zero")
	}
	if a.Kind == VKFloat || b.Kind == VKFloat {
		x, err := ev.forceFloat(a, pos)
		if err != nil {
			return nil, err
		}
		return Float(x / divisor), nil
	}
	x, err := ev.forceInt(a, pos)
	if err != nil {
		return nil, err
	}
	if x == math.MinInt64 && b.Int() == -1 {
		return nil, evalErr(pos, "overflow in integer division")
	}
	return Int(x / b.Int()), nil
}

// rounding is builtins.ceil or builtins.floor.
func rounding(round func(float64) float64) BuiltinFunc {
	return func(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
		f, err := ev.forceFloat(args[0], pos)
		if err != nil {
			return nil, err
		}
		return Int(int64(round(f))), nil
	}
}

func builtinLessThan(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	a, b, err := ev.forceTwo(args)
	if err != nil {
		return nil, err
	}
	less, err := ev.compareValues(a, b, pos)
	if err != nil {
		return nil, err
	}
	return Bool(less), nil
}
