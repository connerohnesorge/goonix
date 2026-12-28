// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"fmt"
	"os"

	"github.com/connerohnesorge/goonix/internal/eval"
)

// cmdEval is nix-instantiate --eval.
func cmdEval(args []string) error {
	var strict, noLocation, readWrite bool
	var output, storeRoot string
	kind := func(name string) flagSpec {
		return flagSpec{0, func([]string) error { output = name; return nil }}
	}
	a, err := parseExprArgs(map[string]flagSpec{
		"--strict":          boolFlag(&strict),
		"--no-location":     boolFlag(&noLocation),
		"--read-write-mode": boolFlag(&readWrite),
		"--store":           stringFlag(&storeRoot),
		// The last one counts, as in Nix.
		"--json": kind("json"),
		"--xml":  kind("xml"),
		"--raw":  kind("raw"),
	}, args)
	if err != nil {
		return err
	}
	ev, err := a.configure(eval.NewEvaluator().WithStore(eval.Store{Root: storeRoot, ReadOnly: !readWrite}))
	if err != nil {
		return err
	}
	return a.each(ev, func(auto, v *eval.Value) error {
		// Without arguments a function is printed and not called.
		if len(a.args) > 0 {
			var err error
			if v, err = ev.AutoCall(auto, v); err != nil {
				return err
			}
		}
		switch output {
		case "xml":
			return ev.PrintXML(os.Stdout, v, strict, !noLocation)
		case "json":
			s, err := ev.PrintJSON(v, strict)
			if err != nil {
				fmt.Print(s)
				return err
			}
			fmt.Println(s)
		case "raw":
			s, err := ev.PrintRaw(v)
			if err != nil {
				return err
			}
			fmt.Print(s)
		default:
			if strict {
				if err := ev.ForceDeep(v); err != nil {
					return err
				}
			}
			s, err := ev.PrintValue(v)
			if err != nil {
				return err
			}
			fmt.Println(s)
		}
		return nil
	})
}
