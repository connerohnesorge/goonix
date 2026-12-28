// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

// testStore is a store that the tests can write to.
var testStore eval.Store

func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "goonix-eval-store-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testStore.Root = root
	code := m.Run()
	os.RemoveAll(root)
	os.Exit(code)
}

// evalValueErr evaluates src with flakes, <nixpkgs> and <nix>.
func evalValueErr(t *testing.T, src string) (*eval.Value, error) {
	t.Helper()
	ev := eval.NewEvaluator().WithStore(testStore).WithExperimental("flakes")
	ev.NixPath.PrependEntries("nixpkgs=" + testutil.NixpkgsPath(t))
	ev.NixPath.PrependEntries("nix=" + filepath.Join(testutil.ModuleRoot(t), "testdata", "nix"))
	expr, err := ev.ParseString(src)
	if err != nil {
		return nil, err
	}
	v, err := ev.Eval(expr)
	if err != nil {
		return nil, err
	}
	return ev.ForceValue(v)
}

// evalStringErr evaluates src, which must give a string or a path.
func evalStringErr(t *testing.T, src string) (string, error) {
	t.Helper()
	v, err := evalValueErr(t, src)
	if err != nil {
		return "", err
	}
	switch v.Kind {
	case eval.VKString:
		return v.Text(), nil
	case eval.VKPath:
		return v.Path(), nil
	default:
		return "", fmt.Errorf("want a string or a path, got %v", v.Kind)
	}
}

func evalString(t *testing.T, src string) string {
	t.Helper()
	s, err := evalStringErr(t, src)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// assertMatchesNix fails t unless goonix and Nix give the same string for src.
func assertMatchesNix(t *testing.T, src string) {
	t.Helper()
	if got, want := evalString(t, src), oracle.MustLayout(t).EvalRaw(t, src); got != want {
		t.Fatalf("%s\nnix    %q\ngoonix %q", src, want, got)
	}
}
