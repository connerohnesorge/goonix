// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"maps"
	"math/rand/v2"
	"testing"
)

// Sets that are made of each other with // have what maps would have, whichever
// of them share attributes, and making one does not change another.
func TestUpdateMatchesMaps(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	type both struct {
		set  *AttrSet
		want map[Symbol]*Value
	}
	check := func(b both) {
		t.Helper()
		if b.set.Len() != len(b.want) {
			t.Fatalf("Len is %d, want %d", b.set.Len(), len(b.want))
		}
		for sym := range Symbol(100) {
			a, want := b.set.Get(sym), b.want[sym]
			if (a != nil) != (want != nil) || a != nil && a.Value != want || b.set.Has(sym) != (want != nil) {
				t.Fatalf("attribute %d is %v, want %v", sym, a, want)
			}
		}
	}
	for range 200 {
		sets := []both{{&AttrSet{}, map[Symbol]*Value{}}}
		for range 30 {
			var next both
			if rnd.IntN(3) == 0 {
				next = both{&AttrSet{}, map[Symbol]*Value{}}
				for range []int{1, 3, 20, 80}[rnd.IntN(4)] {
					sym, v := Symbol(rnd.IntN(100)), Int(rnd.Int64())
					next.set.put(Attr{Sym: sym, Value: v})
					next.want[sym] = v
				}
			} else {
				l, r := sets[rnd.IntN(len(sets))], sets[rnd.IntN(len(sets))]
				next = both{l.set.update(r.set), maps.Clone(l.want)}
				maps.Copy(next.want, r.want)
			}
			sets = append(sets, next)
			check(next)
			if b := sets[rnd.IntN(len(sets))]; rnd.IntN(4) == 0 {
				all := b.set.All()
				if len(all) != len(b.want) {
					t.Fatalf("All has %d attributes, want %d", len(all), len(b.want))
				}
				for i := range all {
					if i > 0 && all[i-1].Sym >= all[i].Sym {
						t.Fatal("All is not in order")
					}
				}
			}
			if b := sets[rnd.IntN(len(sets))]; rnd.IntN(4) == 0 {
				sym, v := Symbol(rnd.IntN(100)), Int(1)
				own := both{b.set.update(&AttrSet{}), maps.Clone(b.want)}
				own.set.put(Attr{Sym: sym, Value: v})
				own.want[sym] = v
				check(own)
			}
		}
		for _, b := range sets {
			check(b)
		}
	}
}
