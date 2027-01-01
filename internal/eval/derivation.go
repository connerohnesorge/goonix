// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"bytes"
	"maps"
	"os"
	"slices"

	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/place"
)

// WriteDerivations writes every derivation that the evaluation has made, and
// those that they depend on, to the store.
func (ev *Evaluator) WriteDerivations() error {
	seen := map[string]bool{}
	for _, p := range slices.Sorted(maps.Keys(ev.made)) {
		if err := ev.writeDerivation(p, seen); err != nil {
			return err
		}
	}
	return nil
}

// writeDerivation writes a derivation and those it depends on, unless they are
// there or in seen. A file that is not what this evaluation made of it is
// written again. A derivation that it did not make may have been read from the
// store of this machine.
func (ev *Evaluator) writeDerivation(drvPath string, seen map[string]bool) error {
	if seen[drvPath] {
		return nil
	}
	seen[drvPath] = true
	phys := ev.store.physical(drvPath)
	if _, err := os.Lstat(phys); err == nil && !ev.made[drvPath] {
		return nil
	}
	drv, err := ev.Derivation(drvPath)
	if err != nil {
		return err
	}
	for _, input := range slices.Sorted(maps.Keys(drv.InputDerivations)) {
		if err := ev.writeDerivation(input, seen); err != nil {
			return err
		}
	}
	text := store.ATerm(drv)
	if old, err := os.ReadFile(phys); err == nil && bytes.Equal(old, text) {
		return nil
	}
	return place.Text(phys, string(text))
}

// ForceStrictDrvPath returns the drvPath of the derivation v.
func ForceStrictDrvPath(ev *Evaluator, v *Value) (string, error) {
	set, err := ev.forceAttrs(v, 0)
	if err != nil {
		return "", err
	}
	return getAttrString(ev, set, "drvPath")
}
