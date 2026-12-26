// Copyright 2026 The goonix authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"runtime/pprof"
	"strconv"
	"time"

	"github.com/connerohnesorge/goonix/builder"
	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/nixversion"
	"github.com/connerohnesorge/goonix/parser"
)

// startProfile writes a CPU profile to $GOONIX_CPUPROFILE. With
// $GOONIX_PROFILE_SECONDS it stops after that many seconds, writes a heap
// profile to $GOONIX_HEAPPROFILE if set, and exits, so a run that never
// finishes still leaves profiles.
func startProfile() func() {
	path := os.Getenv("GOONIX_CPUPROFILE")
	if path == "" {
		return func() {}
	}
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	stop := func() { pprof.StopCPUProfile(); f.Close() }
	if secs, err := strconv.Atoi(os.Getenv("GOONIX_PROFILE_SECONDS")); err == nil && secs > 0 {
		go func() {
			time.Sleep(time.Duration(secs) * time.Second)
			stop()
			eval.RequestStatsDump()
			if hp := os.Getenv("GOONIX_HEAPPROFILE"); hp != "" {
				if hf, err := os.Create(hp); err == nil {
					_ = pprof.WriteHeapProfile(hf)
					hf.Close()
				}
			}
			if os.Getenv("GOONIX_EVAL_STATS") != "" {
				// Give the evaluator time to print its counters and exit.
				time.Sleep(10 * time.Second)
			}
			fmt.Fprintln(os.Stderr, "goonix: profile time limit reached")
			os.Exit(3)
		}()
	}
	return stop
}

// commands maps each subcommand to its function.
var commands = map[string]func([]string) error{
	"parse":           cmdParse,
	"eval":            cmdEval,
	"instantiate":     cmdInstantiate,
	"derivation-show": cmdDerivationShow,
	"build":           cmdBuild,
	"drv-diff":        cmdDrvDiff,
	"gc":              cmdGC,
	"hash-path":       cmdHashPath,
}

func main() {
	stop := startProfile()
	err := run(os.Args[1:])
	stop()
	os.Exit(report(err))
}

func run(args []string) error {
	if len(args) == 0 {
		return usagef("no command given")
	}
	if args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		return flag.ErrHelp
	}
	if args[0] == "--version" {
		fmt.Printf("goonix %s, like Nix %s\n", version(), nixversion.Version)
		return nil
	}
	cmd, ok := commands[args[0]]
	if !ok {
		return usagef("unknown command '%s'", args[0])
	}
	return cmd(args[1:])
}

// version is the release that go install built, or (devel).
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// report prints err to stderr and returns the exit code. It is 1, as in
// nix-instantiate, except for the failed builds that have their own in
// nix-build. Help is not an error, and goes to stdout.
func report(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, flag.ErrHelp):
		fmt.Print(usage)
		return 0
	}
	fmt.Fprintf(os.Stderr, "error: %s\n", err)
	if errors.As(err, new(usageError)) {
		fmt.Fprintln(os.Stderr, "Try 'goonix --help' for more information.")
	}
	return builder.ExitStatus(err)
}

const usage = `goonix — Nix in pure Go

Usage:
  goonix parse FILE
  goonix eval [--strict] [--json | --xml [--no-location] | --raw] [--read-write-mode] [EXPR OPTIONS] [FILE...]
  goonix instantiate [--store DIR] [EXPR OPTIONS] [FILE...]
  goonix build [--store DIR] [--substituter URL] [--trusted-key KEY]... [EXPR OPTIONS] [FILE...]
  goonix derivation-show [--go-eval FILE | --nix-drv PATH | --nix-instantiate FILE]
  goonix drv-diff --go-eval FILE (--nix-drv PATH | --nix-instantiate FILE)
  goonix gc --store DIR
  goonix hash-path PATH...
  goonix --version

FILE is a .nix file, a directory with a default.nix, <a/lookup/path>, or - for
standard input. It is ./default.nix when none is given.

EXPR OPTIONS mean what they mean for nix-instantiate:
  -E, --expr             every FILE is an expression
  -A, --attr PATH        select an attribute, such as python3Packages.numpy (repeatable)
  -I, --include PATH     add PATH or NAME=PATH to the search path (repeatable)
  --arg NAME EXPR        call functions with this argument (repeatable)
  --argstr NAME STRING   the same, with a string
  --extra-experimental-features FEATURES
`

func cmdParse(args []string) error {
	fs := flag.NewFlagSet("parse", flag.ContinueOnError)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return usagef("parse expects one file")
	}
	expr, err := parser.ParseFile(fs.Arg(0))
	if err != nil {
		return err
	}
	if err := eval.NewEvaluator().CheckVars(expr); err != nil {
		return err
	}
	fmt.Println(parser.Print(expr))
	return nil
}
