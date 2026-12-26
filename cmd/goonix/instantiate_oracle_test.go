// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
)

// packagesNix has an attribute for each case of TestInstantiateMatchesNix.
const packagesNix = `
let d = name: extra: derivation ({ inherit name; system = "x86_64-linux"; builder = "/bin/sh"; } // extra);
 a = d "a" {}; b = d "b" {}; m = d "m" { outputs = [ "dev" "out" ]; };
in {
  single = a;
  list = [ a b a [ m [ m.out ] ] { x = b; y = 1; } 1 ];
  list2 = [ a b a [ m [ m.out ] ] { x = b; y = 1; } ];
  set = { z = a; y = b; x = 1; "a.b" = m; "1a" = m; w = "s"; v = [ m ]; u = { q = m; }; t = x: m; };
  rset = { r = { recurseForDerivations = true; m = m; }; n = { recurseForDerivations = false; b = b; }; };
  rbad = { r = { recurseForDerivations = 1; m = m; }; };
  chan = { _combineChannels = [ ]; p = { q = { r = a; }; s = { t = { u = b; }; }; }; };
  chan2 = { _combineChannels = 1; p = { q = a; s = b; }; };
  fn = { z ? "z" }: d z {};
  fnlist = [ ({ z ? "z" }: d z {}) ({ z ? "z" }: [ (d "${z}2" {}) ]) ];
  fnset = { f = { }: a; };
  need = { z }: d z {};
  plainfn = x: a;
  num = 1;
  str = "s";
  none = null;
  empty = { };
  elist = [ ];
  path = ./packages.nix;
  strict = derivationStrict { name = "s"; system = "x"; builder = "b"; };
  fake = { type = "derivation"; name = "x"; };
  fake2 = { type = "derivation"; drvPath = a.drvPath; name = "x"; };
  fake3 = { type = "derivation"; drvPath = a.drvPath; name = "x"; outputName = "zz"; };
  noname = { type = "derivation"; drvPath = a.drvPath; outputName = "out"; };
  badname = { name = 1; type = "derivation"; drvPath = a.drvPath; outputName = "out"; };
  notstore = { name = "n"; type = "derivation"; drvPath = "/etc/x.drv"; outputName = "out"; };
  notdrv = { name = "n"; type = "derivation"; drvPath = a.outPath; outputName = "out"; };
  ctxname = { name = "${a}"; type = "derivation"; drvPath = a.drvPath; outputName = "out"; };
  handmade = { name = "n"; type = "derivation"; drvPath = "/nix/store/xgz1qdn7dj170lirzy32mzq0bp282i22-ok.drv"; outputName = "out"; };
  setdrv = { name = "n"; type = "derivation"; drvPath = a; outputName = "out"; };
  throwtype = { a = { type = throw "x"; }; b = a; };
  partial = { a = a; b = throw "x"; };
  partial2 = [ a { type = "derivation"; name = "q"; } b ];
  updated = [ a (a // { }) (a // { name = "other"; }) ];
  same = { x = a; y = a; };
  drvattrs = a.all;
  functor = { __functor = self: { z ? "z" }: a; };
  functor2 = [ { __functor = self: { z ? "z" }: a; } ];
  deep = [ [ [ [ [ a ] ] ] ] ];
  emptyout = { name = "n"; type = "derivation"; drvPath = a.drvPath; outputName = ""; };
  badhash = { name = "n"; type = "derivation"; drvPath = "/nix/store/eeee0000000000000000000000000000-ab.drv"; outputName = "out"; };
  nohash = { name = "n"; type = "derivation"; drvPath = "/nix/store/foo.drv"; outputName = "out"; };
  unclean = { name = "n"; type = "derivation"; drvPath = builtins.replaceStrings [ "/store/" ] [ "/store//./" ] a.drvPath + "/"; outputName = "out"; };
  intpath = { name = "n"; type = "derivation"; drvPath = 1; outputName = "out"; };
  nested = builtins.foldl' (x: _: [ x ]) a (builtins.genList (x: x) 20000);
}
`

var packageCases = []string{
	"single", "list", "list2", "set", "rset", "rbad", "chan", "chan2", "fn", "fnlist",
	"fnset", "need", "plainfn", "num", "str", "none", "empty", "elist", "path", "strict",
	"fake", "fake2", "fake3", "noname", "badname", "notstore", "notdrv", "ctxname", "handmade", "setdrv",
	"throwtype", "partial", "partial2", "updated", "same", "drvattrs", "functor", "functor2", "deep", "emptyout",
	"badhash", "nohash", "unclean", "intpath", "nested",
}

// goonix instantiate finds the derivations that nix-instantiate finds, prints
// them in its order, and exits with the same code.
func TestInstantiateMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	bin := goonixBinary(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "packages.nix"), []byte(packagesNix), 0o644); err != nil {
		t.Fatal(err)
	}
	// Stores of their own: the user may not write to /nix/store.
	nixArgs := []string{"--store", oracle.LocalStoreURI(filepath.Join(t.TempDir(), "nix"))}
	goArgs := []string{"instantiate", "--store", filepath.Join(t.TempDir(), "goonix")}
	// Two that run at once cannot both create Nix's store.
	if init := runIn(t, dir, "", "nix-store", append(nixArgs[:len(nixArgs):len(nixArgs)], "--init")...); init.code != 0 {
		t.Fatalf("nix-store --init: %+v", init)
	}
	compare := func(name string, args ...string) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := runIn(t, dir, "", "nix-instantiate", append(nixArgs[:len(nixArgs):len(nixArgs)], args...)...)
			got := runIn(t, dir, "", bin, append(goArgs[:len(goArgs):len(goArgs)], args...)...)
			if got.stdout != want.stdout || got.code != want.code {
				t.Errorf("goonix %+v, Nix %+v", got, want)
			}
			if (got.stderr == "") != (want.code == 0) {
				t.Errorf("goonix exits with %d and its stderr is %q", got.code, got.stderr)
			}
		})
	}
	for _, attr := range packageCases {
		compare(attr, "packages.nix", "-A", attr)
		// An argument for the functions on the way.
		compare(attr+" with z", "packages.nix", "-A", attr, "--argstr", "z", "q")
	}
	compare("several", "packages.nix", "-A", "set", "-A", "single", "-A", "partial2", "-A", "list2")
}
