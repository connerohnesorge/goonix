// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"math"
	"slices"
	"sort"

	"github.com/connerohnesorge/goonix/parser"
)

func builtinLength(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	list, err := ev.forceList(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Int(int64(len(list))), nil
}

func (ev *Evaluator) elemAt(v *Value, i int, pos parser.Pos) (*Value, error) {
	list, err := ev.forceList(v, pos)
	if err != nil {
		return nil, err
	}
	if i < 0 || i >= len(list) {
		return nil, evalErr(pos, "list index %d is out of bounds", i)
	}
	return list[i], nil
}

func builtinHead(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return ev.elemAt(args[0], 0, pos)
}

func builtinElemAt(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	i, err := ev.forceInt(args[1], pos)
	if err != nil {
		return nil, err
	}
	return ev.elemAt(args[0], int(int32(i)), pos) // Nix keeps 32 bits
}

func builtinTail(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	list, err := ev.forceList(args[0], pos)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, evalErr(pos, "'tail' called on an empty list")
	}
	return List(slices.Clone(list[1:])...), nil
}

func builtinMap(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return List(), nil // the function is not evaluated
	}
	f, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	out := make([]*Value, len(list))
	for i, el := range list {
		out[i] = lazyCall(f, pos, el)
	}
	return List(out...), nil
}

// callBool calls a function that has to return a Boolean.
func (ev *Evaluator) callBool(f *Value, pos parser.Pos, args ...*Value) (bool, error) {
	v, err := ev.call(f, pos, args...)
	if err != nil {
		return false, err
	}
	return ev.forceBool(v, pos)
}

func builtinFilter(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	listValue, err := ev.forceValue(args[1])
	if err != nil {
		return nil, err
	}
	list, err := ev.forceList(listValue, pos)
	if err != nil || len(list) == 0 {
		return listValue, err // the function is not evaluated
	}
	f, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	var out []*Value
	for _, el := range list {
		keep, err := ev.callBool(f, pos, el)
		if err != nil {
			return nil, err
		}
		if keep {
			out = append(out, el)
		}
	}
	if len(out) == len(list) {
		return List(list...), nil // the list itself, as in Nix
	}
	return List(out...), nil
}

func builtinPartition(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	f, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	var right, wrong []*Value
	for _, el := range list {
		if _, err := ev.forceValue(el); err != nil {
			return nil, err
		}
		ok, err := ev.callBool(f, pos, el)
		if err != nil {
			return nil, err
		}
		if ok {
			right = append(right, el)
		} else {
			wrong = append(wrong, el)
		}
	}
	return ev.set(map[string]*Value{"right": List(right...), "wrong": List(wrong...)}), nil
}

func builtinElem(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	for _, el := range list {
		if eq, err := ev.equalElems(args[0], el); err != nil || eq {
			return Bool(eq), err
		}
	}
	return Bool(false), nil
}

func builtinConcatLists(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	lists, err := ev.forceList(args[0], pos)
	if err != nil {
		return nil, err
	}
	return ev.concatLists(lists, pos)
}

func builtinConcatMap(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	f, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	var out []*Value
	for _, el := range list {
		v, err := ev.call(f, pos, el)
		if err != nil {
			return nil, err
		}
		elems, err := ev.forceList(v, pos)
		if err != nil {
			return nil, err
		}
		out = append(out, elems...)
	}
	return List(out...), nil
}

func builtinFoldlPrime(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	f, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := ev.forceList(args[2], pos)
	if err != nil {
		return nil, err
	}
	acc := args[1]
	for _, el := range list {
		if acc, err = ev.call(f, pos, acc, el); err != nil {
			return nil, err
		}
	}
	return acc, nil
}

func builtinAny(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return ev.anyOrAll(true, args, pos)
}

func builtinAll(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return ev.anyOrAll(false, args, pos)
}

// anyOrAll stops at the first element for which the function returns stop.
func (ev *Evaluator) anyOrAll(stop bool, args []*Value, pos parser.Pos) (*Value, error) {
	f, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	for _, el := range list {
		b, err := ev.callBool(f, pos, el)
		if err != nil {
			return nil, err
		}
		if b == stop {
			return Bool(stop), nil
		}
	}
	return Bool(!stop), nil
}

func builtinGenList(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	n, err := ev.forceInt(args[1], pos)
	if err != nil {
		return nil, err
	}
	if n < 0 {
		return nil, evalErr(pos, "cannot create list of size %d", n)
	}
	f, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	if n > math.MaxInt32 {
		return nil, evalErr(pos, "out of memory") // or Go would crash
	}
	out := make([]*Value, n)
	for i := range out {
		out[i] = lazyCall(f, pos, Int(int64(i)))
	}
	return List(out...), nil
}

func builtinSort(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return List(), nil // the function is not evaluated
	}
	f, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	sorted := make([]*Value, len(list))
	for i, el := range list {
		if sorted[i], err = ev.forceValue(el); err != nil {
			return nil, err
		}
	}
	var failed error
	stableSort(sorted, func(a, b *Value) bool {
		if failed != nil {
			return false
		}
		var less bool
		if f.Kind == VKBuiltin && f.Builtin().Name == "lessThan" {
			less, failed = ev.compareValues(a, b, pos)
		} else {
			less, failed = ev.callBool(f, pos, a, b)
		}
		return less
	})
	if failed != nil {
		return nil, failed
	}
	return List(sorted...), nil
}

// builtinGenericClosure collects the elements that can be reached from
// startSet with operator, one for each key.
func builtinGenericClosure(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	start, err := ev.getAttr(set, ev.Intern.Intern("startSet"), pos)
	if err != nil {
		return nil, err
	}
	work, err := ev.forceList(start, pos)
	if err != nil {
		return nil, err
	}
	if len(work) == 0 {
		return List(), nil
	}
	operator, err := ev.getAttr(set, ev.Intern.Intern("operator"), pos)
	if err != nil {
		return nil, err
	}
	f, err := ev.forceFunction(operator, pos)
	if err != nil {
		return nil, err
	}
	work = slices.Clone(work)
	var out []*Value
	seen := valueSet{ev: ev, pos: pos}
	for ; len(work) > 0; work = work[1:] {
		el, err := ev.forceAttrs(work[0], pos)
		if err != nil {
			return nil, err
		}
		key, err := ev.getAttr(el, ev.Intern.Intern("key"), pos)
		if err != nil {
			return nil, err
		}
		if key, err = ev.forceValue(key); err != nil {
			return nil, err
		}
		if added, err := seen.add(key); err != nil {
			return nil, err
		} else if !added {
			continue
		}
		out = append(out, el)
		found, err := ev.call(f, pos, el)
		if err != nil {
			return nil, err
		}
		elems, err := ev.forceList(found, pos)
		if err != nil {
			return nil, err
		}
		for _, el := range elems {
			if _, err := ev.forceValue(el); err != nil {
				return nil, err
			}
		}
		work = append(work, elems...)
	}
	return List(out...), nil
}

// valueSet holds evaluated values in the order of <, in blocks so that adding
// one does not move all of them.
type valueSet struct {
	ev     *Evaluator
	pos    parser.Pos
	blocks [][]*Value // none of them is empty
}

const maxValueBlock = 512

// add adds v, unless the set has it. It fails if v cannot be compared.
func (s *valueSet) add(v *Value) (bool, error) {
	if len(s.blocks) == 0 {
		s.blocks = [][]*Value{{v}}
		return true, nil
	}
	var err error
	after := func(other *Value) bool { // tells if other is after v
		if err != nil {
			return false
		}
		var less bool
		less, err = s.ev.compareValues(v, other, s.pos)
		return less
	}
	b := sort.Search(len(s.blocks), func(i int) bool { return after(s.blocks[i][0]) })
	b = max(b-1, 0)
	block := s.blocks[b]
	i := sort.Search(len(block), func(i int) bool { return after(block[i]) })
	if err != nil {
		return false, err
	}
	if i > 0 {
		if less, err := s.ev.compareValues(block[i-1], v, s.pos); err != nil || !less {
			return false, err
		}
	}
	block = slices.Insert(block, i, v)
	s.blocks[b] = block
	if len(block) > maxValueBlock {
		half := len(block) / 2
		s.blocks[b] = block[:half:half]
		s.blocks = slices.Insert(s.blocks, b+1, slices.Clone(block[half:]))
	}
	return true, nil
}
