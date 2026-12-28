// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	_ "embed"
	"strings"

	"github.com/connerohnesorge/goonix/internal/parser"
)

//go:embed derivation.nix
var derivationNix string

// builtinDerivation is the function derivation, which is written in Nix.
func builtinDerivation(ev *Evaluator, _ parser.Pos, _ []*Value) (*Value, error) {
	// builtins.unsafeGetAttrPos and --xml show positions in this file, so its
	// attributes are on the lines where Nix has them.
	const firstLine = 30
	return ev.evalSource("/derivation-internal.nix", strings.Repeat("\n", firstLine-1)+derivationNix)
}
