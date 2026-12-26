// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"flag"
	"fmt"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/store"
)

func cmdInstantiate(args []string) error {
	fs := flag.NewFlagSet("instantiate", flag.ContinueOnError)
	storeFlag := fs.String("store", "", "")
	a, err := parseExprArgs(fs, args)
	if err != nil {
		return err
	}
	// --store is the same physical root build uses. Logical paths stay /nix/store.
	var eff eval.Effects = eval.IOEffects{}
	if *storeFlag != "" {
		eff = eval.ChrootIOEffects{PhysRoot: *storeFlag}
	}
	ev, err := a.configure(eval.NewEvaluator().WithEffects(eff))
	if err != nil {
		return err
	}
	return a.each(ev, func(auto, v *eval.Value) error {
		called, err := ev.AutoCall(auto, v)
		if err != nil {
			return err
		}
		return instantiate(ev, called)
	})
}

// instantiate writes the .drv closure of the derivation v and prints its path.
func instantiate(ev *eval.Evaluator, v *eval.Value) error {
	if v.Kind != eval.VKAttrs {
		return errors.New("expression does not evaluate to a derivation (or a set or list of those)")
	}
	// nix-instantiate prints drvPath!output when the default output is not out.
	suffix := ""
	if out, ok, err := ev.AttrString(v, "outputName"); err != nil {
		return err
	} else if ok && out != "out" {
		suffix = "!" + out
	}
	var drv *eval.DerivationValue
	if drvPath, err := eval.ForceStrictDrvPath(ev, v); err == nil {
		var ok bool
		if drv, ok = ev.LookupStrictDerivation(drvPath); !ok {
			return fmt.Errorf("derivation '%s' was not registered during evaluation", drvPath)
		}
	} else if drv, err = ev.AttrsToDerivation(v); err != nil {
		return err
	}
	if err := ev.WriteDerivationClosure(store.Config{}, drv); err != nil {
		return err
	}
	fmt.Println(drv.DrvPath + suffix)
	return nil
}
