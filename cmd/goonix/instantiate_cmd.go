// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/store"
)

func cmdInstantiate(args []string) error {
	var storeRoot string
	a, err := parseExprArgs(map[string]flagSpec{"--store": stringFlag(&storeRoot)}, args)
	if err != nil {
		return err
	}
	// --store is the same physical root build uses. Logical paths stay /nix/store.
	var eff eval.Effects = eval.IOEffects{}
	if storeRoot != "" {
		eff = eval.ChrootIOEffects{PhysRoot: storeRoot}
	}
	ev, err := a.configure(eval.NewEvaluator().WithEffects(eff))
	if err != nil {
		return err
	}
	return a.each(ev, func(auto, v *eval.Value) error {
		pkgs, err := ev.Packages(auto, v)
		if err != nil {
			return err
		}
		// Those before one that fails are still written and printed.
		paths, failed := drvPaths(ev, pkgs)
		if err := ev.WriteDerivationClosure(store.Config{}, nil); err != nil {
			return err
		}
		for _, p := range paths {
			fmt.Println(p)
		}
		return failed
	})
}

// drvPaths are the paths that nix-instantiate prints for pkgs, up to the first
// that has none. The output follows a path unless it is out.
func drvPaths(ev *eval.Evaluator, pkgs []eval.Package) ([]string, error) {
	var paths []string
	for _, p := range pkgs {
		drvPath, err := p.DrvPath(ev)
		if err != nil {
			return paths, err
		}
		output, err := p.OutputName(ev, drvPath)
		if err != nil {
			return paths, err
		}
		if output != "out" {
			drvPath += "!" + output
		}
		paths = append(paths, drvPath)
	}
	return paths, nil
}
