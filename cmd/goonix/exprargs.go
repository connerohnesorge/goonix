// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/nixconf"
	"github.com/connerohnesorge/goonix/store"
)

// exprArgs holds the arguments that eval, instantiate and build share with
// nix-instantiate: which expressions to evaluate, what to select from them,
// and what to call functions with.
type exprArgs struct {
	files    []string // files, or with fromArgs the expressions themselves
	fromArgs bool     // -E
	stdin    bool     // -
	search   []string // -I
	attrs    []string // -A
	args     []autoArg
	features string
}

// autoArg is an --arg (an expression) or an --argstr (a string).
type autoArg struct {
	name, value string
	str         bool
}

// usageError is a mistake on the command line.
type usageError struct{ error }

func usagef(format string, args ...any) error {
	return usageError{fmt.Errorf(format, args...)}
}

// flagSpec is a flag: how many values follow it, and what it does with them.
type flagSpec struct {
	values int
	set    func(values []string) error
}

func boolFlag(p *bool) flagSpec {
	return flagSpec{0, func([]string) error { *p = true; return nil }}
}

func stringFlag(p *string) flagSpec {
	return flagSpec{1, func(v []string) error { *p = v[0]; return nil }}
}

func listFlag(p *[]string) flagSpec {
	return flagSpec{1, func(v []string) error { *p = append(*p, v[0]); return nil }}
}

// parseExprArgs parses args as Nix's old commands do, with the flags of
// exprArgs and those in flags. Files and flags may come in any order, and
// -Ipath is the same as -I path.
func parseExprArgs(flags map[string]flagSpec, args []string) (*exprArgs, error) {
	a := &exprArgs{}
	auto := func(str bool) flagSpec {
		return flagSpec{2, func(v []string) error {
			a.args = append(a.args, autoArg{v[0], v[1], str})
			return nil
		}}
	}
	all := map[string]flagSpec{
		"--expr":                        boolFlag(&a.fromArgs),
		"-E":                            boolFlag(&a.fromArgs),
		"--attr":                        listFlag(&a.attrs),
		"-A":                            listFlag(&a.attrs),
		"--include":                     listFlag(&a.search),
		"-I":                            listFlag(&a.search),
		"--arg":                         auto(false),
		"--argstr":                      auto(true),
		"--extra-experimental-features": stringFlag(&a.features),
		"--help":                        {0, func([]string) error { return flag.ErrHelp }},
	}
	maps.Copy(all, flags)
	// After -- Nix still takes flags, but none that have a value, and it does
	// not split -EA.
	afterDashes := false
	for len(args) > 0 {
		if !afterDashes && args[0] == "--" {
			afterDashes = true
			args = args[1:]
			continue
		}
		if !afterDashes {
			args = splitShortFlags(args)
		}
		arg := args[0]
		args = args[1:]
		spec, ok := all[arg]
		switch {
		case ok && (!afterDashes || spec.values == 0):
			if len(args) < spec.values {
				return nil, usagef("flag '%s' requires %d argument(s), but only %d were given", arg, spec.values, len(args))
			}
			if err := spec.set(args[:spec.values]); err != nil {
				return nil, err
			}
			args = args[spec.values:]
		case arg == "-":
			a.stdin = true
		case strings.HasPrefix(arg, "-"):
			return nil, usagef("unrecognised flag '%s'", arg)
		default:
			a.files = append(a.files, arg)
		}
	}
	if len(a.files) == 0 && !a.fromArgs && !a.stdin {
		a.files = []string{"./default.nix"}
	}
	if len(a.attrs) == 0 {
		a.attrs = []string{""}
	}
	return a, nil
}

// takeDrvFiles applies the two rules that only nix-build has. The files that are
// derivations in the store, or links to them, are not evaluated: it takes them
// out of a and returns their paths, which may end in !output. And with - no file
// counts.
func (a *exprArgs) takeDrvFiles() []string {
	if a.stdin {
		a.files = nil
	}
	if a.fromArgs {
		return nil
	}
	var drvs, others []string
	for _, file := range a.files {
		drvPath, output, hasOutput := strings.Cut(linkTarget(file), "!")
		_, err := store.Config{}.ParseAbsolute(drvPath)
		if err != nil || !strings.HasSuffix(drvPath, ".drv") {
			others = append(others, file)
			continue
		}
		if hasOutput {
			drvPath += "!" + output
		}
		drvs = append(drvs, drvPath)
	}
	a.files = others
	return drvs
}

// linkTarget makes a path absolute and follows its symlinks. A path in the store
// stays as it is: with --store it is somewhere else on the disk.
func linkTarget(file string) string {
	if clean := path.Clean(file); strings.HasPrefix(clean, store.DefaultStoreDir+"/") {
		return clean
	}
	abs, err := eval.AbsPath(file)
	if err != nil {
		return file
	}
	if target, err := filepath.EvalSymlinks(abs); err == nil {
		return target
	}
	return abs
}

// splitShortFlags splits the first of args if it is several flags in one: -EA
// is -E -A, and -I/path is -I /path. The others may be values of that flag.
func splitShortFlags(args []string) []string {
	arg := args[0]
	if len(arg) < 3 || arg[0] != '-' || !isLetter(arg[1]) {
		return args
	}
	var split []string
	for arg = arg[1:]; arg != "" && isLetter(arg[0]); arg = arg[1:] {
		split = append(split, "-"+arg[:1])
	}
	if arg != "" {
		split = append(split, arg)
	}
	return append(split, args[1:]...)
}

func isLetter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

// parseFlags is fs.Parse with errors that the caller prints.
func parseFlags(fs *flag.FlagSet, args []string) error {
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return err
	}
	return usageError{err}
}

// configure applies the arguments that change how ev evaluates.
func (a *exprArgs) configure(ev *eval.Evaluator) (*eval.Evaluator, error) {
	settings, err := nixconf.Load()
	if err != nil {
		return nil, err
	}
	if err := eval.CheckSettings(settings); err != nil {
		return nil, err
	}
	features := settings["experimental-features"] + " " + settings["extra-experimental-features"] + " " + a.features
	ev = ev.WithExperimental(strings.Fields(features)...)
	ev.NixPath.PrependPaths(a.search...)
	return ev, nil
}

// each evaluates every expression and calls f with every value that -A
// selects from it, in order. auto holds the --arg and --argstr values.
func (a *exprArgs) each(ev *eval.Evaluator, f func(auto, v *eval.Value) error) error {
	args := map[string]autoArg{} // the last one of a name counts
	for _, arg := range a.args {
		args[arg.name] = arg
	}
	values := map[string]*eval.Value{}
	for _, name := range slices.Sorted(maps.Keys(args)) {
		arg := args[name]
		if arg.str {
			values[name] = eval.Str(arg.value, 0)
		} else {
			e, err := ev.ParseString(arg.value)
			if err != nil {
				return err
			}
			if err := ev.CheckVars(e); err != nil {
				return err
			}
			values[name] = ev.LazyExpr(e)
		}
		ev.Intern.Intern(name) // before the names in the next one
	}
	auto := ev.AttrsOf(values)

	selectAll := func(root *eval.Value, err error) error {
		if err != nil {
			return err
		}
		for _, path := range a.attrs {
			v, err := ev.SelectPath(auto, root, path)
			if err != nil {
				return err
			}
			if err := f(auto, v); err != nil {
				return err
			}
		}
		return nil
	}
	if a.stdin {
		src, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		if err := selectAll(evalSource(ev, string(src))); err != nil {
			return err
		}
	}
	for _, file := range a.files {
		var root *eval.Value
		var err error
		if a.fromArgs {
			root, err = evalSource(ev, file)
		} else {
			root, err = evalFile(ev, file)
		}
		if err := selectAll(root, err); err != nil {
			return err
		}
	}
	return nil
}

func evalSource(ev *eval.Evaluator, src string) (*eval.Value, error) {
	e, err := ev.ParseString(src)
	if err != nil {
		return nil, err
	}
	return ev.EvalWithBuiltins(e)
}

// evalFile evaluates a file argument, which may be a <lookup/path>.
func evalFile(ev *eval.Evaluator, file string) (*eval.Value, error) {
	var path string
	var err error
	if name, ok := strings.CutPrefix(file, "<"); ok && len(file) > 2 && strings.HasSuffix(name, ">") {
		path, err = ev.FindFile(strings.TrimSuffix(name, ">"))
	} else {
		path, err = eval.AbsPath(file)
	}
	if err != nil {
		return nil, err
	}
	return ev.EvalFile(path)
}
