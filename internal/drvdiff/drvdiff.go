// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

// Package drvdiff finds out why two derivations are not the same.
package drvdiff

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/internal/store"
)

// Loader finds the derivation at a store path.
type Loader func(drvPath string) (*store.Derivation, error)

// First describes the first derivation that differs although its inputs do not,
// in the closures of the derivations at nixPath and goonixPath. It is empty if
// the two are the same.
func First(nixPath, goonixPath string, nix, goonix Loader) (string, error) {
	d := differ{nix: nix, goonix: goonix, seen: map[[2]string]bool{}}
	return d.first(nixPath, goonixPath)
}

type differ struct {
	nix, goonix Loader
	seen        map[[2]string]bool
}

func (d *differ) first(nixPath, goonixPath string) (string, error) {
	pair := [2]string{nixPath, goonixPath}
	if nixPath == goonixPath || d.seen[pair] {
		return "", nil
	}
	d.seen[pair] = true
	n, err := d.nix(nixPath)
	if err != nil {
		return "", err
	}
	g, err := d.goonix(goonixPath)
	if err != nil {
		return "", err
	}
	nixInputs, goonixInputs := inputsByName(n, g), inputsByName(g, n)
	for _, name := range slices.Sorted(maps.Keys(nixInputs)) {
		for i, input := range nixInputs[name] {
			if i >= len(goonixInputs[name]) {
				break
			}
			if diff, err := d.first(input, goonixInputs[name][i]); err != nil || diff != "" {
				return diff, err
			}
		}
	}

	var out strings.Builder
	fmt.Fprintf(&out, "nix    %s\ngoonix %s\n", nixPath, goonixPath)
	nixFields, goonixFields := fields(n), fields(g)
	all := maps.Clone(nixFields)
	maps.Copy(all, goonixFields)
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if a, b := nixFields[name], goonixFields[name]; a != b {
			fmt.Fprintf(&out, "  %s\n    nix    %s\n    goonix %s\n", name, orNone(a), orNone(b))
		}
	}
	return out.String(), nil
}

// inputsByName are the input derivations of d that other does not have.
func inputsByName(d, other *store.Derivation) map[string][]string {
	byName := map[string][]string{}
	for _, p := range slices.Sorted(maps.Keys(d.InputDerivations)) {
		if _, ok := other.InputDerivations[p]; !ok {
			_, name, _ := strings.Cut(path.Base(p), "-")
			byName[name] = append(byName[name], p)
		}
	}
	return byName
}

func fields(d *store.Derivation) map[string]string {
	f := map[string]string{
		"system":  fmt.Sprintf("%q", d.Platform),
		"builder": fmt.Sprintf("%q", d.Builder),
		"args":    fmt.Sprintf("%q", d.Arguments),
	}
	for name, value := range d.Env {
		f["env."+name] = fmt.Sprintf("%q", value)
	}
	for name, o := range d.Outputs {
		f["output."+name] = strings.TrimSpace(o.Path + " " + o.HashAlgorithm + " " + o.Hash)
	}
	for p, outputs := range d.InputDerivations {
		f["input "+p] = strings.Join(outputs, " ")
	}
	for _, p := range d.InputSources {
		f["input "+p] = "a source"
	}
	return f
}

func orNone(s string) string {
	if s == "" {
		return "has none"
	}
	return s
}
