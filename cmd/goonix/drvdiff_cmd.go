// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/internal/drvdiff"
	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/store"
)

func cmdDerivationShow(args []string) error {
	fs := flag.NewFlagSet("derivation-show", flag.ContinueOnError)
	goEval := fs.String("go-eval", "", "")
	nixDrv := fs.String("nix-drv", "", "")
	nixInst := fs.String("nix-instantiate", "", "")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if *nixDrv == "" && *nixInst == "" {
		if *goEval == "" {
			return usagef("derivation-show requires --nix-drv, --nix-instantiate or --go-eval")
		}
		ev, drvPath, err := evalDrvPath(*goEval)
		if err != nil {
			return err
		}
		return showDerivations(ev.DerivationClosure(drvPath, map[string]bool{}), ev.Derivation)
	}
	drvPath, err := nixDrvPath(*nixDrv, *nixInst)
	if err != nil {
		return err
	}
	// Only Nix's database knows what the files in its store refer to.
	closure, err := exec.Command("nix-store", "--query", "--requisites", drvPath).Output()
	if err != nil {
		return fmt.Errorf("nix-store --query --requisites %s: %w", drvPath, err)
	}
	drvPaths := slices.DeleteFunc(strings.Fields(string(closure)), func(p string) bool { return !strings.HasSuffix(p, ".drv") })
	return showDerivations(drvPaths, readDrv)
}

func showDerivations(drvPaths []string, load func(string) (*store.Derivation, error)) error {
	out, err := eval.ShowDerivations(drvPaths, load)
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func cmdDrvDiff(args []string) error {
	fs := flag.NewFlagSet("drv-diff", flag.ContinueOnError)
	goEval := fs.String("go-eval", "", "")
	nixDrv := fs.String("nix-drv", "", "")
	nixInst := fs.String("nix-instantiate", "", "")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if *goEval == "" || (*nixDrv == "" && *nixInst == "") {
		return usagef("drv-diff requires --go-eval and (--nix-drv or --nix-instantiate)")
	}
	nixPath, err := nixDrvPath(*nixDrv, *nixInst)
	if err != nil {
		return err
	}
	ev, goonixPath, err := evalDrvPath(*goEval)
	if err != nil {
		return err
	}
	diff, err := drvdiff.First(nixPath, goonixPath, readDrv, ev.Derivation)
	if err != nil {
		return err
	}
	if diff == "" {
		diff = "no difference\n"
	}
	fmt.Print(diff)
	return nil
}

// nixDrvPath is drvPath, or without one the derivation that Nix makes of file.
func nixDrvPath(drvPath, file string) (string, error) {
	if drvPath != "" {
		return drvPath, nil
	}
	out, err := exec.Command("nix-instantiate", file).Output()
	if err != nil {
		return "", fmt.Errorf("nix-instantiate %s: %w", file, err)
	}
	return strings.TrimSpace(string(out)), nil
}

func readDrv(drvPath string) (*store.Derivation, error) {
	f, err := os.Open(drvPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return store.ReadDerivation(f)
}

// evalDrvPath evaluates a file to a derivation, or to the path of one.
func evalDrvPath(file string) (*eval.Evaluator, string, error) {
	ev, err := (&exprArgs{}).configure(eval.NewEvaluator())
	if err != nil {
		return nil, "", err
	}
	v, err := evalFile(ev, file)
	if err == nil {
		v, err = ev.ForceValue(v)
	}
	if err != nil {
		return nil, "", err
	}
	switch v.Kind {
	case eval.VKPath:
		return ev, v.Path(), nil
	case eval.VKString:
		return ev, v.Text(), nil
	case eval.VKAttrs:
		drvPath, err := eval.ForceStrictDrvPath(ev, v)
		return ev, drvPath, err
	default:
		return nil, "", fmt.Errorf("%s does not evaluate to a derivation", file)
	}
}
