// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

// Package oracle runs the Nix that goonix is compared with, on the pinned
// nixpkgs.
package oracle

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// HermeticEnv is a minimal environment without NIX_PATH or channel config.
func HermeticEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		switch key {
		case "HOME", "PATH", "USER", "LOGNAME", "TMPDIR", "TMP", "TEMP", "LANG", "LC_ALL":
			env = append(env, kv)
		default:
			if strings.HasPrefix(key, "XDG_") {
				env = append(env, kv)
			}
		}
	}
	return env
}

// InstantiateArgs are the options of nix-instantiate that every comparison has.
func (l Layout) InstantiateArgs() []string {
	return []string{
		"--option", "substituters", "",
		"--option", "restrict-eval", "false",
		// Explicit features so oracles do not depend on the machine nix.conf.
		// flakes implies fetch-tree on Nix 2.24.9.
		"--option", "experimental-features", "nix-command flakes",
		"-I", "nixpkgs=" + l.Nixpkgs,
		"-I", "nix=" + l.Nix,
	}
}

// eval runs nix-instantiate --eval --json. A string is returned as it is, and
// other values as JSON.
func (l Layout) eval(args ...string) (string, error) {
	cmd := exec.Command("nix-instantiate", append(append(l.InstantiateArgs(), "--eval", "--json"), args...)...)
	cmd.Env = HermeticEnv()
	out, err := cmd.Output()
	if err != nil {
		var stderr []byte
		if exit := new(exec.ExitError); errors.As(err, &exit) {
			stderr = exit.Stderr
		}
		return "", fmt.Errorf("nix-instantiate: %w\n%s", err, stderr)
	}
	var s string
	if json.Unmarshal(out, &s) == nil {
		return s, nil
	}
	return strings.TrimSpace(string(out)), nil
}

// EvalRaw evaluates an expression with Nix.
func (l Layout) EvalRaw(t *testing.T, expr string) string {
	t.Helper()
	s, err := l.eval("-E", expr)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// EvalExprAllowError is EvalRaw for an expression that may fail.
func (l Layout) EvalExprAllowError(expr string) (string, error) {
	return l.eval("-E", expr)
}

// LocalStoreURI is the --store argument for an isolated store under storeRoot (physical layout storeRoot/nix/store/…).
func LocalStoreURI(storeRoot string) string {
	return "local?root=" + storeRoot
}

// UnprivilegedBuildArgs are nix-build flags for an isolated local?root store on unprivileged hosts.
// Sandbox must be enabled so $out is mapped into the store mount; sandbox false writes to host /nix/store and fails on CI.
func UnprivilegedBuildArgs() []string {
	return []string{
		"--option", "sandbox", "true",
		"--option", "build-users-group", "",
	}
}

// BuildCmdEnv is the environment for Nix with a store under storeRoot.
func BuildCmdEnv(storeRoot string) []string {
	return append(HermeticEnv(), "NIX_STATE_DIR="+filepath.Join(storeRoot, "nix", "var", "nix"))
}

// NixBuildExpr builds an expression with nix-build in storeRoot and returns the
// path of its output.
func NixBuildExpr(t *testing.T, storeRoot, expr string) string {
	t.Helper()
	args := append(UnprivilegedBuildArgs(), "--store", LocalStoreURI(storeRoot), "--no-out-link", "-E", expr)
	cmd := exec.Command("nix-build", args...)
	cmd.Env = BuildCmdEnv(storeRoot)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("nix-build: %v\n%s", err, &stderr)
	}
	return strings.TrimSpace(string(out))
}
