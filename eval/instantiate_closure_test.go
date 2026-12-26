// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/connerohnesorge/goonix/eval"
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
	for _, p := range written {
		if _, err := os.Stat(filepath.Join(root, "store", filepath.Base(p))); err != nil {
			t.Error(err)
		}
	}
}
