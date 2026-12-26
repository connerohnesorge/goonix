// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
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

// parseExprArgs parses args with the flags of fs and those of exprArgs. Files
// and flags may come in any order.
func parseExprArgs(fs *flag.FlagSet, args []string) (*exprArgs, error) {
	a := &exprArgs{}
	fs.BoolVar(&a.fromArgs, "E", false, "")
	fs.BoolVar(&a.fromArgs, "expr", false, "")
	fs.StringVar(&a.features, "extra-experimental-features", "", "")
	for _, name := range []string{"I", "include"} {
		fs.Var((*stringList)(&a.search), name, "")
	}
	for _, name := range []string{"A", "attr"} {
		fs.Var((*stringList)(&a.attrs), name, "")
	}
	args, err := a.takeAutoArgs(args)
	if err != nil {
		return nil, err
	}
	for {
		if err := parseFlags(fs, args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			break
		}
		if file := fs.Arg(0); file == "-" {
			a.stdin = true
		} else {
			a.files = append(a.files, file)
		}
		args = fs.Args()[1:]
	}
	if len(a.files) == 0 && !a.fromArgs && !a.stdin {
		a.files = []string{"./default.nix"}
	}
	if len(a.attrs) == 0 {
		a.attrs = []string{""}
	}
	return a, nil
}

// parseFlags is fs.Parse with errors that the caller prints.
func parseFlags(fs *flag.FlagSet, args []string) error {
	fs.SetOutput(io.Discard)
	err := fs.Parse(args)
	if err == nil || errors.Is(err, flag.ErrHelp) {
		return err
	}
	return usageError{err}
}

// takeAutoArgs removes --arg NAME EXPR and --argstr NAME VALUE, which the flag
// package cannot express.
func (a *exprArgs) takeAutoArgs(args []string) ([]string, error) {
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg != "--arg" && arg != "--argstr" {
			rest = append(rest, arg)
			continue
		}
		if len(args)-i < 3 {
			return nil, usagef("flag '%s' requires 2 argument(s), but only %d were given", arg, len(args)-i-1)
		}
		a.args = append(a.args, autoArg{args[i+1], args[i+2], arg == "--argstr"})
		i += 2
	}
	return rest, nil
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

// stringList is a repeatable string flag.
type stringList []string

func (l *stringList) String() string { return strings.Join(*l, " ") }

func (l *stringList) Set(v string) error {
	*l = append(*l, v)
	return nil
}
