// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"

	"github.com/connerohnesorge/goonix/internal/eval"
)

func cmdInstantiate(args []string) error {
	var storeRoot string
	a, err := parseExprArgs(map[string]flagSpec{"--store": stringFlag(&storeRoot)}, args)
	if err != nil {
		return err
	}
	// --store is the same physical root build uses. Logical paths stay /nix/store.
	ev, err := a.configure(eval.NewEvaluator().WithStore(eval.Store{Root: storeRoot}))
	if err != nil {
		return err
	}
	var paths []string
	failed := a.each(ev, func(auto, v *eval.Value) error {
		pkgs, err := ev.Packages(auto, v)
		if err != nil {
			return err
		}
		for _, p := range pkgs {
			drvPath, output, err := packagePath(ev, p)
			if err != nil {
				return err
			}
			if output != "out" {
				drvPath += "!" + output
			}
			paths = append(paths, drvPath)
		}
		return nil
	})
	// Those before one that fails are still written and printed.
	if err := ev.WriteDerivations(); err != nil {
		return err
	}
	for _, p := range paths {
		fmt.Println(p)
	}
	return failed
}

// packagePath is the derivation of p, and the output that p stands for.
func packagePath(ev *eval.Evaluator, p eval.Package) (drvPath, output string, err error) {
	if drvPath, err = p.DrvPath(ev); err != nil {
		return "", "", err
	}
	output, err = p.OutputName(ev, drvPath)
	return drvPath, output, err
}
