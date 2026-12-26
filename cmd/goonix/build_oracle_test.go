// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/store/local"
)

// buildsNix has an attribute for each case of TestBuildCommandMatchesNix.
const buildsNix = `
let
  d = name: script: extra: derivation ({ inherit name; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" script ]; } // extra);
  wrong = { outputHash = "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="; };
in rec {
  ok = d "ok" "echo to-stdout; echo to-stderr >&2; echo hi > $out" { };
  multi = d "multi" "echo a > $out; echo b > $dev" { outputs = [ "out" "dev" ]; };
  list = [ ok multi multi.dev ok ];
  set = { a = multi; b = 1; c = { x = fail; }; "x.y" = fail; };
  function = { script ? "echo hi > $out" }: d "function" script { };
  empty = { };
  fail = d "fail" "echo to-stdout; exit 3" { };
  killed = d "killed" "kill -9 $$" { };
  noOutput = d "no-output" "true" { };
  noBuilder = d "no-builder" "x" { builder = "/nonexistent"; };
  fixedFail = d "fixed-fail" "exit 1" wrong;
  mismatch = d "mismatch" "echo x > $out" wrong;
  inputFails = d "input-fails" "echo ${fail} > $out" { };
  inputMismatch = d "input-mismatch" "echo ${mismatch} > $out" { };
  otherSystem = d "other-system" "x" { system = "riscv64-linux"; };
  disallowed = d "disallowed" "echo ${ok} > $out" { allowedReferences = [ ]; };
  someFail = [ ok fail ];
  number = 1;
  throws = throw "x";
  throwsLater = [ ok (throw "x") ];
  otherOutput = ok // { outputName = "nope"; };
}
`

// goonix build exits with the code of nix-build, builds the packages that it
// finds, and has nothing but their paths on stdout.
func TestBuildCommandMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	r := newBuildRig(t)
	dir := t.TempDir()
	nixRoot := filepath.Join(t.TempDir(), "nix")
	t.Cleanup(func() { _ = local.RemoveStoreTree(nixRoot) })
	if err := os.WriteFile(filepath.Join(dir, "default.nix"), []byte(buildsNix), 0o644); err != nil {
		t.Fatal(err)
	}
	nixArgs := append([]string{"--store", oracle.LocalStoreURI(nixRoot), "--no-out-link"}, oracle.UnprivilegedBuildArgs()...)
	goArgs := append([]string{"build", "--store", r.store}, r.args...)
	for _, args := range [][]string{
		{"-A", "ok"}, {"-A", "multi"}, {"-A", "multi.dev"}, {"-A", "list"}, {"-A", "set"},
		{"-A", "function"}, {"-A", "function", "--argstr", "script", "exit 1"},
		{"-A", "ok", "-A", "multi"}, {"-A", "empty"}, {"default.nix", "./.", "-A", "ok"},
		{"-A", "fail"}, {"-A", "killed"}, {"-A", "noOutput"}, {"-A", "noBuilder"}, {"-A", "fixedFail"},
		{"-A", "mismatch"}, {"-A", "inputFails"}, {"-A", "inputMismatch"}, {"-A", "otherSystem"},
		{"-A", "disallowed"}, {"-A", "someFail"}, {"-A", "ok", "-A", "mismatch"},
		{"-A", "number"}, {"-A", "throws"}, {"-A", "throwsLater"}, {"-A", "otherOutput"}, {"-A", "missing"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			want := runIn(t, dir, "", "nix-build", append(nixArgs[:len(nixArgs):len(nixArgs)], args...)...)
			got := runIn(t, dir, "", r.bin, append(goArgs[:len(goArgs):len(goArgs)], args...)...)
			if got.code != want.code {
				t.Errorf("goonix %+v, Nix %+v", got, want)
			}
			// Nix prints the output that a package stands for, and goonix all of
			// them, by name.
			var paths []string
			for _, line := range strings.Fields(got.stdout) {
				_, path, ok := strings.Cut(line, "=")
				if !ok || slices.Contains(paths, path) {
					t.Errorf("goonix prints %q", got.stdout)
				}
				paths = append(paths, path)
			}
			for _, path := range strings.Fields(want.stdout) {
				path = "/nix/store/" + filepath.Base(path)
				if !slices.Contains(paths, path) {
					t.Errorf("Nix prints %s, and goonix\n%s", path, got.stdout)
				}
			}
			if (len(paths) == 0) != (want.stdout == "") {
				t.Errorf("goonix prints %q, and Nix %q", got.stdout, want.stdout)
			}
		})
	}
}
