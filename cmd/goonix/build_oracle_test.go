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
	"github.com/connerohnesorge/goonix/internal/store/local"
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
  noOutput = d "no-output" "true" { };
  noBuilder = d "no-builder" "x" { builder = "/nonexistent"; };
  fixedFail = d "fixed-fail" "exit 1" wrong;
  mismatch = d "mismatch" "echo x > $out" wrong;
  inputFails = d "input-fails" "echo ${fail} > $out" { };
  inputMismatch = d "input-mismatch" "echo ${mismatch} > $out" { };
  otherSystem = d "other-system" "x" { system = "riscv64-linux"; };
  disallowed = d "disallowed" "echo ${ok} > $out" { allowedReferences = [ ]; };
  readsFailed = import (d "read-fails" "exit 1" { });
  readsMismatch = import (d "read-mismatch" "echo y > $out" wrong);
  noOut = d "no-out" "echo x > $lib" { outputs = [ "lib" ]; };
  namesOutput = d "names-output" "echo x > $dev; echo y > $out" { outputs = [ "out" "dev" ]; outputName = "zz"; };
  someFail = [ ok fail ];
  needsDrvs = d "needs-drvs" "read x < $drv; echo $x > $out" {
    drv = builtins.unsafeDiscardOutputDependency (d "source" "" { dep = ok; }).drvPath;
    file = builtins.toFile "names" (builtins.unsafeDiscardOutputDependency (d "in-file" "" { }).drvPath);
  };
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
	// A link to a derivation, and those below, are in both stores after the
	// first cases have built them.
	drvOf := func(attr string) string {
		drv, _, _ := strings.Cut(strings.TrimSpace(runIn(t, dir, "", "nix-instantiate", "-A", attr).stdout), "!")
		return drv
	}
	okDrv, multiDrv, noOutDrv, namesOutputDrv := drvOf("ok"), drvOf("multi"), drvOf("noOut"), drvOf("namesOutput")
	if err := os.Symlink(okDrv, filepath.Join(dir, "link.drv")); err != nil {
		t.Fatal(err)
	}
	stored := `{ type = "derivation"; name = "x"; outputName = "out"; drvPath = "` + okDrv + `"; }`
	const stdin = `(import ./.).ok`
	for _, args := range [][]string{
		{"-A", "ok"}, {"-A", "multi"}, {"-A", "multi.dev"}, {"-A", "list"}, {"-A", "set"},
		{"-A", "function"}, {"-A", "function", "--argstr", "script", "exit 1"},
		{"-A", "ok", "-A", "multi"}, {"-A", "empty"}, {"default.nix", "./.", "-A", "ok"}, {"-A", "needsDrvs"},
		{"-A", "noOut"}, {"-A", "namesOutput"},
		{"-", "default.nix"}, {okDrv}, {okDrv + "!out", "-A", "multi", "default.nix"}, {multiDrv + "!dev"}, {okDrv + "!nope"}, {okDrv + "!"},
		{"link.drv"}, {"link.drv!out"}, {noOutDrv}, {noOutDrv + "!lib"}, {namesOutputDrv},
		{"-E", stored}, {"/nix/store/xgz1qdn7dj170lirzy32mzq0bp282i22-missing.drv"},
		{"-A", "fail"}, {"-A", "noOutput"}, {"-A", "noBuilder"}, {"-A", "fixedFail"},
		{"-A", "mismatch"}, {"-A", "inputFails"}, {"-A", "inputMismatch"}, {"-A", "otherSystem"},
		{"-A", "disallowed"}, {"-A", "someFail"}, {"-A", "readsFailed"}, {"-A", "readsMismatch"}, {"-A", "ok", "-A", "mismatch"},
		{"-A", "number"}, {"-A", "throws"}, {"-A", "throwsLater"}, {"-A", "otherOutput"}, {"-A", "missing"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			want := runIn(t, dir, stdin, "nix-build", append(nixArgs[:len(nixArgs):len(nixArgs)], args...)...)
			got := runIn(t, dir, stdin, r.bin, append(goArgs[:len(goArgs):len(goArgs)], args...)...)
			if got.code != want.code {
				t.Errorf("goonix %+v, Nix %+v", got, want)
			}
			// Nix prints the output that a package stands for, and goonix all of
			// them, by name. Both print them package by package.
			var paths, pkgs, wantPkgs []string
			for _, line := range strings.Fields(got.stdout) {
				_, path, ok := strings.Cut(line, "=")
				if !ok || slices.Contains(paths, path) {
					t.Errorf("goonix prints %q", got.stdout)
				}
				paths = append(paths, path)
				pkgs = append(pkgs, packageOf(path))
			}
			for _, path := range strings.Fields(want.stdout) {
				path = "/nix/store/" + filepath.Base(path)
				if !slices.Contains(paths, path) {
					t.Errorf("Nix prints %s, and goonix\n%s", path, got.stdout)
				}
				if pkg := packageOf(path); !slices.Contains(wantPkgs, pkg) {
					wantPkgs = append(wantPkgs, pkg)
				}
			}
			if pkgs = slices.Compact(pkgs); !slices.Equal(pkgs, wantPkgs) {
				t.Errorf("goonix builds %q, and Nix %q", pkgs, wantPkgs)
			}
		})
	}
}

// packageOf is the name of the package that an output of buildsNix is from.
func packageOf(path string) string {
	_, name, _ := strings.Cut(filepath.Base(path), "-")
	return strings.TrimSuffix(name, "-dev")
}
