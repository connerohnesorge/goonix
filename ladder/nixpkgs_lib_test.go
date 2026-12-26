// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package ladder_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

// asNixInstantiate runs goonix with the options of nix-instantiate --eval. It
// writes to a store of its own, so where a script asks for a store path to look
// at the files, the path says where they really are, and back.
const asNixInstantiate = `#!/usr/bin/env bash
set -o pipefail
args=() write= json=
while [ $# -gt 0 ]; do
  case $1 in
    --eval|--eval-only|--show-trace) ;;
    --timeout) shift ;;
    --expr) args+=(-E) ;;
    --read-write-mode) write=1; args+=("$1") ;;
    --json) json=1; args+=("$1") ;;
    *) args+=("$1") ;;
  esac
  shift
done
store=$STORE/store/
args=("${args[@]//"$store"//nix/store/}")
if [ "$write" ] && [ "$json" ]; then
  "$GOONIX" eval --store "$STORE" "${args[@]}" | sed "s|^\"/nix/store/|\"$store|"
else
  exec "$GOONIX" eval --store "$STORE" "${args[@]}"
fi
`

// plainMkdir is mkdir without slashes at the end of names, which changes nothing
// for GNU's. The one in Ubuntu 26.04 fails on "a/.//", a name that prop.sh makes.
const plainMkdir = `#!/usr/bin/env bash
args=()
for a; do
  while [[ $a == ?*/ ]]; do a=${a%%/}; done
  args+=("$a")
done
exec %s "${args[@]}"
`

// TestNixpkgsLibTests runs the tests that nixpkgs has for its lib, those of
// lib/tests/test-with-nix.nix, with goonix in place of nix-instantiate. The
// expected results and errors are in nixpkgs.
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
	mkdir, err := exec.LookPath("mkdir")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shims, "mkdir"), []byte(fmt.Sprintf(plainMkdir, mkdir)), 0o755); err != nil {
		t.Fatal(err)
	}
	lib := filepath.Join(nixpkgs, "lib")
	run := func(t *testing.T, name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(),
			"PATH="+shims+string(os.PathListSeparator)+os.Getenv("PATH"),
			"GOONIX="+bin,
			"STORE="+t.TempDir(), // an empty store
			"HOME="+t.TempDir(),
			"NIX_PATH=nixpkgs="+nixpkgs,
			"TEST_LIB="+lib,
			// A new Git refuses submodules in a local directory, as the tests have them.
			"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=protocol.file.allow", "GIT_CONFIG_VALUE_0=always",
		)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	for _, c := range []struct{ name, want, expr string }{
		{"misc", "[]", "import <nixpkgs/lib/tests/misc.nix>"}, // the tests that fail
		{"systems", "[]", "import <nixpkgs/lib/tests/systems.nix>"},
		{"fetchers", "[]", "import <nixpkgs/lib/tests/fetchers.nix>"},
		{"check-eval", "null", "import <nixpkgs/lib/tests/check-eval.nix>"},
		{"path", `"Unit tests successful"`, "import <nixpkgs/lib/path/tests/unit.nix> { libpath = <nixpkgs/lib>; }"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if out := run(t, bin, "eval", "--store", t.TempDir(), "--strict", "--json", "-E", c.expr); out != c.want {
				t.Errorf("%s gives %s, want %s", c.expr, out, c.want)
			}
		})
	}
	for _, script := range []string{
		"tests/modules.sh", "tests/filesystem.sh", "tests/network.sh", "tests/sources.sh",
		"fileset/tests.sh", "path/tests/prop.sh",
	} {
		t.Run(script, func(t *testing.T) {
			t.Parallel()
			t.Log(run(t, "bash", filepath.Join(lib, script)))
		})
	}
}
