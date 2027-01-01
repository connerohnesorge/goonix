// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/connerohnesorge/goonix/internal/eval"
)

func TestWriteDerivationsWritesInputs(t *testing.T) {
	root := t.TempDir()
	ev := eval.NewEvaluator().WithStore(eval.Store{Root: root})
	expr, err := ev.ParseString(`let
	  drv = name: builder: derivation { inherit name builder; system = "s"; };
	in (drv "top" (drv "dep" "b").outPath).drvPath`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ev.Eval(expr)
	if err != nil {
		t.Fatal(err)
	}
	if err := ev.WriteDerivations(); err != nil {
		t.Fatal(err)
	}
	top, err := ev.Derivation(v.Text())
	if err != nil {
		t.Fatal(err)
	}
	if len(top.InputDerivations) != 1 {
		t.Fatalf("the inputs are %v, want one derivation", top.InputDerivations)
	}
	written := []string{v.Text()}
	for dep := range top.InputDerivations {
		written = append(written, dep)
	}
	files := map[string]string{}
	for _, p := range written {
		file := filepath.Join(root, "store", filepath.Base(p))
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		files[file] = string(text)
		// As after a crash of the machine.
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0o444); err != nil {
			t.Fatal(err)
		}
	}
	if err := ev.WriteDerivations(); err != nil {
		t.Fatal(err)
	}
	for file, want := range files {
		if got, err := os.ReadFile(file); err != nil || string(got) != want {
			t.Errorf("%s was damaged and is now %q, %v", file, got, err)
		}
	}
}
