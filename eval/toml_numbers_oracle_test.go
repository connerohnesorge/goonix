// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
)

// fromTOML refuses the numbers that Nix refuses. The texts of the errors differ.
func TestTOMLNumbersMatchNix(t *testing.T) {
	oracle.RequireNix224(t)
	for _, n := range strings.Fields(`
		00 01 -01 +01 1_0 1__0 _1 1_ 0x_1 0x1_ 0x1_f 0xg 0X1 0b1_0 0b1__0 0b2 0o_7 0o8 +0x1 -0b1 0x 1-1 +-1 0_1
		1. .5 1.e5 1_.5 1._5 1.5_ 1e_5 1e5_ 1e05 1E-5 1.5e1_0 00.5 -0.0 1_000.0_1 1e 1e5.5
		inf +inf -inf nan -nan Inf infinity`) {
		src := fmt.Sprintf("(builtins.fromTOML \"v = %s\").v", n)
		got, want := goonixResult(src, eval.ReadOnlyEffects{Effects: eval.PureEffects{}}), nixResult(src)
		if strings.HasPrefix(got, "error") && strings.HasPrefix(want, "error") {
			continue
		}
		if got != want {
			t.Errorf("%s\n  nix    %s\n  goonix %s", n, want, got)
		}
	}
}
