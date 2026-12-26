// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package ladder_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

// asNixInstantiate runs goonix with the options of nix-instantiate --eval.
const asNixInstantiate = `#!/usr/bin/env bash
args=()
while [ $# -gt 0 ]; do
  case $1 in
    --eval|--eval-only|--show-trace|--read-write-mode) ;;
    --timeout) shift ;;
    --expr) args+=(-E) ;;
    *) args+=("$1") ;;
  esac
  shift
done
exec "$GOONIX" eval "${args[@]}"
`

// TestNixpkgsLibTests runs the tests that nixpkgs has for its lib, with goonix in
// place of nix-instantiate. The expected results and errors are in nixpkgs.
func TestNixpkgsLibTests(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("bash scripts for Linux")
	}
	oracle.MustLayout(t)
	nixpkgs := testutil.NixpkgsPath(t)
	bin := buildGoonix(t, testutil.ModuleRoot(t), t.TempDir())
	shims := t.TempDir()
	if err := os.WriteFile(filepath.Join(shims, "nix-instantiate"), []byte(asNixInstantiate), 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "GOONIX="+bin, "HOME="+t.TempDir(), "NIX_PATH=nixpkgs="+nixpkgs,
		"PATH="+shims+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := filepath.Join(nixpkgs, "lib", "tests")
	run := func(t *testing.T, name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	// These give a list of the tests that fail.
	for _, file := range []string{"misc.nix", "systems.nix"} {
		t.Run(file, func(t *testing.T) {
			if out := run(t, bin, "eval", "--strict", "--json", filepath.Join(dir, file)); out != "[]" {
				t.Errorf("failing tests: %s", out)
			}
		})
	}
	for _, script := range []string{"modules.sh", "filesystem.sh", "network.sh", "sources.sh"} {
		t.Run(script, func(t *testing.T) { t.Log(run(t, "bash", filepath.Join(dir, script))) })
	}
}
