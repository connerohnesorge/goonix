// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
)

func TestPipeOperatorsMatchNix(t *testing.T) {
	oracle.RequireNix224(t)
	text, err := os.ReadFile("testdata/pipe-operators.nix")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "pipe.nix"), []byte("1 |> (x: x + 1)"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, src := range strings.Split(strings.TrimSpace(string(text)), "\n")[1:] {
		src = strings.ReplaceAll(src, "DIR", dir)
		ev := eval.NewEvaluator().WithEffects(eval.ReadOnlyEffects{Effects: eval.PureEffects{}}).WithExperimental("pipe-operators")
		if got, want := evalResult(ev, src), nixResult(src, "--extra-experimental-features", "pipe-operators"); got != want {
			t.Errorf("%s\ngoonix %s\nNix    %s", src, got, want)
		}
	}
}
