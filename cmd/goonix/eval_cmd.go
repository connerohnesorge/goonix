// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/connerohnesorge/goonix/eval"
)

// cmdEval is nix-instantiate --eval.
func cmdEval(args []string) error {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	strict := fs.Bool("strict", false, "")
	output := ""
	for _, kind := range []string{"json", "xml", "raw"} {
		fs.BoolFunc(kind, "", func(string) error {
			output = kind // the last one counts, as in Nix
			return nil
		})
	}
	noLocation := fs.Bool("no-location", false, "")
	readWrite := fs.Bool("read-write-mode", false, "")
	a, err := parseExprArgs(fs, args)
	if err != nil {
		return err
	}
	var eff eval.Effects = eval.IOEffects{}
	if !*readWrite {
		eff = eval.ReadOnlyEffects{Effects: eff}
	}
	ev, err := a.configure(eval.NewEvaluator().WithEffects(eff))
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
			return ev.PrintXML(os.Stdout, v, *strict, !*noLocation)
		case "json":
			s, err := ev.PrintJSON(v, *strict)
			if err != nil {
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
			if *strict {
				return usagef("--strict needs --json or --xml")
			}
			fmt.Println(v.DisplayString(ev, ev.Intern))
		}
		return nil
	})
}
