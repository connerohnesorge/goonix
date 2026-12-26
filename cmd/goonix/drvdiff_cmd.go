// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/drvdiff"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store/drvshow"
)

func cmdDerivationShow(args []string) error {
	fs := flag.NewFlagSet("derivation-show", flag.ContinueOnError)
	goEval := fs.String("go-eval", "", "evaluate FILE and treat result as a .drv path or derivation")
	nixDrv := fs.String("nix-drv", "", "materialised nix .drv path")
	nixInst := fs.String("nix-instantiate", "", "nix-instantiate FILE to get nix top .drv")
	if err := parseFlags(fs, args); err != nil {
		return err
	}

	if *nixDrv == "" && *nixInst == "" && *goEval == "" {
		return usagef("derivation-show: pass --nix-drv, --nix-instantiate, or --go-eval")
	}
	if *nixDrv == "" {
		lay, err := oracle.FindLayout()
		if err != nil {
			return err
		}
		if *nixInst == "" {
			ev, drvPath, err := evalFileDrvPath(lay, *goEval)
			if err != nil {
				return err
			}
			return showDerivations(ev.DerivationClosure(drvPath, map[string]bool{}), func(p string) (*gonixdrv.Derivation, error) {
				if d, ok := ev.RegisteredDerivation(p); ok {
					return d, nil
				}
				return nil, fmt.Errorf("derivation '%s' was not registered during evaluation", p)
			})
		}
		if *nixDrv, err = drvshow.MaterializeNixDrv(lay, *nixInst); err != nil {
			return err
		}
	}
	// Only Nix's database knows what the files in its store refer to.
	closure, err := exec.Command("nix-store", "--query", "--requisites", *nixDrv).Output()
	if err != nil {
		return fmt.Errorf("nix-store --query --requisites %s: %w", *nixDrv, err)
	}
	drvPaths := slices.DeleteFunc(strings.Fields(string(closure)), func(p string) bool { return !strings.HasSuffix(p, ".drv") })
	return showDerivations(drvPaths, drvshow.LoadFromFile)
}

func showDerivations(drvPaths []string, load drvshow.Loader) error {
	out, err := eval.ShowDerivations(drvPaths, load)
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func cmdDrvDiff(args []string) error {
	fs := flag.NewFlagSet("drv-diff", flag.ContinueOnError)
	goEval := fs.String("go-eval", "", "goonix eval file returning .drvPath")
	nixDrv := fs.String("nix-drv", "", "nix top .drv path")
	nixInst := fs.String("nix-instantiate", "", "nix-instantiate derivation file")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if *goEval == "" || (*nixDrv == "" && *nixInst == "") {
		return usagef("drv-diff requires --go-eval and (--nix-drv or --nix-instantiate)")
	}
	lay, err := oracle.FindLayout()
	if err != nil {
		return err
	}
	var nixPath string
	if *nixInst != "" {
		nixPath, err = drvshow.MaterializeNixDrv(lay, *nixInst)
	} else {
		nixPath = *nixDrv
	}
	if err != nil {
		return err
	}
	nixDoc, err := drvshow.NixClosure(nixPath)
	if err != nil {
		return err
	}
	ev, goPath, err := evalFileDrvPath(lay, *goEval)
	if err != nil {
		return err
	}
	goDoc, err := ev.DerivationShowClosure(goPath)
	if err != nil {
		return err
	}
	report, err := drvdiff.AnalyseWithATerm(nixDoc, goDoc, drvshow.DrvKey(nixPath), drvshow.DrvKey(goPath), drvdiff.StoreATermSource{
		Go: func(goDrvKey string) []byte {
			gd, ok := ev.RegisteredDerivation("/nix/store/" + goDrvKey)
			if !ok {
				return nil
			}
			b, _ := eval.SerializeGoNixDerivation(gd)
			return b
		},
	})
	if err != nil {
		return err
	}
	fmt.Print(drvdiff.FormatReport(report))
	if report.ByteFirst == nil && report.Deepest != nil {
		nixEntry := nixDoc.Derivations[report.Deepest.NixKey]
		goEntry := goDoc.Derivations[report.Deepest.GoonixKey]
		nixATerm := drvdiff.ReadNixStoreATerm(report.Deepest.NixKey)
		goFull := "/nix/store/" + report.Deepest.GoonixKey
		var goATerm []byte
		if gd, ok := ev.RegisteredDerivation(goFull); ok {
			goATerm, _ = eval.SerializeGoNixDerivation(gd)
		}
		fmt.Print(drvdiff.FormatMismatchDetail(report.Deepest, nixEntry, goEntry, nixATerm, goATerm))
	}
	return nil
}

func evalFileDrvPath(lay oracle.Layout, path string) (*eval.Evaluator, string, error) {
	ev := eval.NewEvaluator().WithEffects(eval.IOEffects{})
	ev.NixPath.PrependEntries("nixpkgs=" + lay.Nixpkgs)
	ev.NixPath.PrependEntries("nix=" + lay.Nix)
	ev.SetCurFile(path)
	expr, err := parser.ParseFile(path)
	if err != nil {
		return nil, "", err
	}
	val, err := ev.EvalWithBuiltins(expr)
	if err != nil {
		return nil, "", err
	}
	fv, err := ev.ForceValue(val)
	if err != nil {
		return nil, "", err
	}
	switch fv.Kind {
	case eval.VKPath:
		return ev, fv.Path, nil
	case eval.VKString:
		return ev, strings.TrimSpace(fv.String), nil
	case eval.VKAttrs:
		p, err := eval.ForceStrictDrvPath(ev, fv)
		return ev, p, err
	default:
		return nil, "", fmt.Errorf("eval result is not a drv path")
	}
}
