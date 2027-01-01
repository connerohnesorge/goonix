// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"strconv"
	"testing"
)

// The same names in the same order get the same symbols in every run.
func TestSymbolsAreDeterministic(t *testing.T) {
	a, b := NewEvaluator(), NewEvaluator()
	for i := range 5000 {
		name := strconv.Itoa(i * i % 1000)
		x, y := a.Intern(name), b.Intern(name)
		if x != y || a.symbolName(x) != name {
			t.Fatalf("name %d, %q, is %d, for %q, and %d", i, name, x, a.symbolName(x), y)
		}
	}
	if sym := a.Intern(""); sym != 0 || a.symbolName(0) != "" {
		t.Fatalf("the empty name is %d", sym)
	}
}
