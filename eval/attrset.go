// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"cmp"
	"slices"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
)

// AttrSet is the attributes of a set, the one with the oldest symbol first.
// That is the order in which Nix goes over them.
type AttrSet struct {
	attrs []Attr
}

// Attr is one attribute.
type Attr struct {
	Sym data.Symbol
	// Pos is where the attribute was defined (unsafeGetAttrPos), or 0.
	Pos   parser.Pos
	Value *Value
}

func (s *AttrSet) find(sym data.Symbol) (int, bool) {
	// By hand, because this is the most frequent operation of all.
	lo, hi := 0, len(s.attrs)
	for lo < hi {
		mid := int(uint(lo+hi) / 2)
		if s.attrs[mid].Sym < sym {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, lo < len(s.attrs) && s.attrs[lo].Sym == sym
}

// Get finds an attribute. It returns nil if there is none.
func (s *AttrSet) Get(sym data.Symbol) *Attr {
	if i, ok := s.find(sym); ok {
		return &s.attrs[i]
	}
	return nil
}

// Has reports whether there is an attribute.
func (s *AttrSet) Has(sym data.Symbol) bool {
	_, ok := s.find(sym)
	return ok
}

// Len is the number of attributes.
func (s *AttrSet) Len() int { return len(s.attrs) }

// All is the attributes, which the caller must not change.
func (s *AttrSet) All() []Attr { return s.attrs }

// put adds an attribute, or replaces the one with its symbol. It is for sets
// that are still being made, and slow for a large one unless the symbols come
// in order. See newAttrSet.
func (s *AttrSet) put(a Attr) {
	if n := len(s.attrs); n == 0 || s.attrs[n-1].Sym < a.Sym {
		s.attrs = append(s.attrs, a)
		return
	}
	i, found := s.find(a.Sym)
	if found {
		s.attrs[i] = a
		return
	}
	s.attrs = slices.Insert(s.attrs, i, a)
}

// newAttrSet makes a set of attributes in any order. Of those with the same
// symbol it keeps the first.
func newAttrSet(attrs []Attr) *AttrSet {
	bySym := func(a, b Attr) int { return cmp.Compare(a.Sym, b.Sym) }
	if !slices.IsSortedFunc(attrs, bySym) {
		slices.SortStableFunc(attrs, bySym)
	}
	return &AttrSet{slices.CompactFunc(attrs, func(a, b Attr) bool { return a.Sym == b.Sym })}
}

// update is l // r.
func (l *AttrSet) update(r *AttrSet) *AttrSet {
	a, b := l.attrs, r.attrs
	out := make([]Attr, 0, len(a)+len(b))
	for len(a) > 0 && len(b) > 0 {
		switch {
		case a[0].Sym < b[0].Sym:
			out = append(out, a[0])
			a = a[1:]
		case a[0].Sym > b[0].Sym:
			out = append(out, b[0])
			b = b[1:]
		default:
			out = append(out, b[0])
			a, b = a[1:], b[1:]
		}
	}
	out = append(out, a...)
	return &AttrSet{append(out, b...)}
}
