// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/parser"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

// TestExpressionsMatchNix evaluates every line of testdata/expressions/*.nix
// with goonix and with Nix. Both must give the same value, or fail with the
// same words. DIR stands for a directory with some files, NIXPKGS for nixpkgs.
func TestExpressionsMatchNix(t *testing.T) {
	oracle.RequireNix224(t)
	paths := strings.NewReplacer("DIR", expressionFiles(t), "NIXPKGS", testutil.NixpkgsPath(t))
	files, err := filepath.Glob("testdata/expressions/*.nix")
	if err != nil || len(files) == 0 {
		t.Fatal("no expressions", err)
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".nix"), func(t *testing.T) {
			f, err := os.Open(file)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			var wg sync.WaitGroup
			slots := make(chan struct{}, runtime.NumCPU())
			in := bufio.NewScanner(f)
			for in.Scan() {
				src := paths.Replace(in.Text())
				if src == "" || strings.HasPrefix(src, "#") {
					continue
				}
				wg.Add(1)
				slots <- struct{}{}
				go func() {
					defer func() { <-slots; wg.Done() }()
					if got, want := goonixResult(src, eval.Store{ReadOnly: true}), nixResult(src); got != want {
						t.Errorf("%s\ngoonix %s\nNix    %s", src, got, want)
					}
				}()
			}
			wg.Wait()
			if err := in.Err(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// expressionFiles makes the files that the expressions read.
func expressionFiles(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"file":            "text\n",
		"empty":           "",
		"nul":             "a\x00b",
		"one.nix":         "1",
		"bad.nix":         "1 +",
		"undefined.nix":   "nope",
		"rel.nix":         "./file",
		"sub/default.nix": "./.",
		"sub/real/x.nix":  "../y.nix",
		"a.drv":           "",
		"interp.nix":      `let s = "a ${./file}"; in { inherit s; context = builtins.getContext s; }`,
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range map[string]string{
		"link":    "file",
		"abs":     dir + "/file",
		"dangle":  "nowhere",
		"loop":    "loop",
		"loop2":   "loop3",
		"loop3":   "loop2",
		"deep":    "sub/real",
		"linknix": "deep/x.nix",
	} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func goonixResult(src string, st eval.Store) string {
	return evalResult(eval.NewEvaluator().WithStore(st), src)
}

func evalResult(ev *eval.Evaluator, src string) string {
	expr, err := ev.ParseString(src)
	var v *eval.Value
	if err == nil {
		v, err = ev.Eval(expr)
	}
	if err == nil {
		err = ev.ForceDeep(v)
	}
	if err == nil {
		var s string
		if s, err = ev.PrintValue(v); err == nil {
			return s
		}
	}
	msg := err.Error()
	if e := (*eval.EvalError)(nil); errors.As(err, &e) {
		msg = e.Msg
	}
	if e := (*parser.Error)(nil); errors.As(err, &e) {
		msg = e.Msg
	}
	msg, _, _ = strings.Cut(msg, "\n")
	return "error: " + msg
}

func nixResult(src string, args ...string) string {
	return nixCommandResult(exec.Command("nix-instantiate", append(args, "--eval", "--strict", "-E", src)...))
}

func nixCommandResult(cmd *exec.Cmd) string {
	cmd.Env = append(os.Environ(), "NIX_CONFIG=experimental-features =")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return strings.TrimSuffix(string(out), "\n")
	}
	result := ""
	for _, line := range strings.Split(stderr.String(), "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "error: ") {
			result = line
		}
	}
	return result
}
