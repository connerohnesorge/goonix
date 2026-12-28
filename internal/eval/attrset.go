// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"cmp"
	"slices"

	"github.com/connerohnesorge/goonix/internal/parser"
)

// AttrSet is the attributes of a set, the one with the oldest symbol first.
// That is the order in which Nix goes over them.
//
// Nixpkgs changes a few attributes of large sets all the time. So l // r with a
// small r does not copy l: it is the attributes of r with l as its base. A base
// has no base itself. All copies them after all, once.
type AttrSet struct {
	attrs []Attr
	base  *AttrSet // more attributes, except for those that attrs has too, or nil
	extra int      // how many of attrs the base does not have
}

// Attr is one attribute.
type Attr struct {
	Sym Symbol
	// Pos is where the attribute was defined (unsafeGetAttrPos), or 0.
	Pos   parser.Pos
	Value *Value
}

// search finds the place of a symbol in sorted attributes.
func search(attrs []Attr, sym Symbol) (int, bool) {
	// By hand, because this is the most frequent operation of all.
	lo, hi := 0, len(attrs)
	for lo < hi {
		mid := int(uint(lo+hi) / 2)
		if attrs[mid].Sym < sym {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo, lo < len(attrs) && attrs[lo].Sym == sym
}

// Get finds an attribute. It returns nil if there is none.
func (s *AttrSet) Get(sym Symbol) *Attr {
	if i, ok := search(s.attrs, sym); ok {
		return &s.attrs[i]
	}
	if s.base != nil {
		return s.base.Get(sym)
	}
	return nil
}

// Has reports whether there is an attribute.
func (s *AttrSet) Has(sym Symbol) bool { return s.Get(sym) != nil }

// Len is the number of attributes.
func (s *AttrSet) Len() int {
	if s.base != nil {
		return len(s.base.attrs) + s.extra
	}
	return len(s.attrs)
}

// All is the attributes, which the caller must not change.
func (s *AttrSet) All() []Attr {
	if s.base != nil {
		s.attrs = merge(s.base.attrs, s.attrs, s.Len())
		s.base = nil
	}
	return s.attrs
}

// put adds an attribute, or replaces the one with its symbol. It is for sets
// that are still being made, and slow for a large one unless the symbols come
// in order. See newAttrSet.
func (s *AttrSet) put(a Attr) {
	s.All()
	if n := len(s.attrs); n == 0 || s.attrs[n-1].Sym < a.Sym {
		s.attrs = append(s.attrs, a)
		return
	}
	i, found := search(s.attrs, a.Sym)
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
	return &AttrSet{attrs: slices.CompactFunc(attrs, func(a, b Attr) bool { return a.Sym == b.Sym })}
}

// A set is only a base if it has at least minBase attributes, and baseRatio times
// as many as there are on top of it.
const (
	minBase   = 16
	baseRatio = 4
)

// update is l // r. The result can refer to l and share the attributes of r, so
// neither may change after this.
func (l *AttrSet) update(r *AttrSet) *AttrSet {
	base, top := l, r.All()
	if l.base != nil {
		base = l.base
		if (len(l.attrs)+len(top))*baseRatio <= len(base.attrs) {
			top = merge(l.attrs, top, len(l.attrs)+len(top))
		} else {
			base = l
		}
	}
	under := base.All()
	if len(under) < minBase || len(top)*baseRatio > len(under) {
		return &AttrSet{attrs: merge(under, top, len(under)+len(top))}
	}
	extra := 0
	for i := range top {
		if _, ok := search(under, top[i].Sym); !ok {
			extra++
		}
	}
	return &AttrSet{attrs: top, base: base, extra: extra}
}

// merge is the attributes of a // b. It makes room for n.
func merge(a, b []Attr, n int) []Attr {
	out := make([]Attr, 0, n)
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
	return append(out, b...)
}
