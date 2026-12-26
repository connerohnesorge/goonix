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
	"path/filepath"
	"strings"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/parser"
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
	args = splitShortFlags(args)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		spec, ok := all[arg]
		switch {
		case ok:
			values := args[i+1:]
			if len(values) < spec.values {
				return nil, usagef("flag '%s' requires %d argument(s), but only %d were given", arg, spec.values, len(values))
			}
			if err := spec.set(values[:spec.values]); err != nil {
				return nil, err
			}
			i += spec.values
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

// splitShortFlags turns -Ipath into -I path. That stops at the first --, which
// has no other meaning here, as in Nix.
func splitShortFlags(args []string) []string {
	var out []string
	for i, arg := range args {
		if arg == "--" {
			return append(out, args[i+1:]...)
		}
		if len(arg) < 3 || arg[0] != '-' || !isLetter(arg[1]) {
			out = append(out, arg)
			continue
		}
		for len(arg) > 1 && isLetter(arg[1]) {
			out = append(out, arg[:2])
			arg = "-" + arg[2:]
		}
		if len(arg) > 1 {
			out = append(out, arg[1:])
		}
	}
	return out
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
	ev = ev.WithExperimental(strings.Fields(a.features)...)
	ev.NixPath.PrependPaths(a.search...)
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	// Relative paths in -E, --arg and stdin are relative to the working
	// directory.
	ev.SetCurFile(filepath.Join(cwd, "(command line)"))
	return ev, nil
}

// each evaluates every expression and calls f with every value that -A
// selects from it, in order. auto holds the --arg and --argstr values.
func (a *exprArgs) each(ev *eval.Evaluator, f func(auto, v *eval.Value) error) error {
	values := map[string]*eval.Value{}
	for _, arg := range a.args {
		if arg.str {
			values[arg.name] = eval.Str(arg.value, parser.Pos{})
			continue
		}
		e, err := parser.ParseString(arg.value)
		if err != nil {
			return err
		}
		values[arg.name] = ev.LazyExpr(e)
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
	e, err := parser.ParseString(src)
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
		path, err = ev.NixPath.FindFile(strings.TrimSuffix(name, ">"))
	} else {
		path, err = filepath.Abs(file)
	}
	if err != nil {
		return nil, err
	}
	return ev.EvalFile(path)
}
