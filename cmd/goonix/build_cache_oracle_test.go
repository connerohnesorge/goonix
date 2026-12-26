// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
)

// Nix builds a derivation whose output is random and copies it to a cache.
// goonix build then fetches it and does not build it, and does neither once it is
// valid.
func TestBuildPrefersValidThenCached(t *testing.T) {
	oracle.RequireNix224(t)
	r := newBuildRig(t)
	const expr = `derivation {
	  name = "random"; system = "x86_64-linux"; builder = "/bin/sh";
	  args = [ "-c" "read x < /proc/sys/kernel/random/uuid; echo $x > $out" ];
	}`
	dir := t.TempDir()
	nixStore, cache := filepath.Join(dir, "nix"), "file://"+filepath.Join(dir, "cache")
	nix := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Env = oracle.BuildCmdEnv(nixStore)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, stderr.String())
		}
		return strings.TrimSpace(string(out))
	}
	secret, public := filepath.Join(dir, "secret"), filepath.Join(dir, "public")
	nix("nix-store", "--generate-binary-cache-key", "test-1", secret, public)
	key, err := os.ReadFile(public)
	if err != nil {
		t.Fatal(err)
	}
	uri := oracle.LocalStoreURI(nixStore)
	out := nix("nix-build", append(oracle.UnprivilegedBuildArgs(), "--store", uri, "--no-out-link", "-E", expr)...)
	nix("nix", "--extra-experimental-features", "nix-command", "--store", uri, "copy", "--to", cache+"?secret-key="+secret, out)
	want, err := os.ReadFile(filepath.Join(nixStore, out))
	if err != nil {
		t.Fatal(err)
	}

	noCache := r.args
	r.args = []string{"--substituter", cache, "--trusted-key", strings.TrimSpace(string(key))}
	if got := r.read(r.mustBuild(expr)["out"]); got != string(want) {
		t.Fatalf("goonix has %q, the cache %q", got, want)
	}
	r.args = noCache
	if got := r.read(r.mustBuild(expr)["out"]); got != string(want) {
		t.Fatalf("a valid output was built again: %q, and it was %q", got, want)
	}

	// Without either it is built, and random.
	other := newBuildRig(t)
	if got := other.read(other.mustBuild(expr)["out"]); got == string(want) {
		t.Fatalf("the output is not random: %q", got)
	}
}
