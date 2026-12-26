// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux && amd64

package builder_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/connerohnesorge/goonix/store/local"
)

// buildTogether builds a derivation that depends on one for each script. The
// scripts share the directory /shared, which is returned.
func buildTogether(t *testing.T, config string, scripts ...string) (string, builtPaths) {
	t.Helper()
	if !userMountNSAvailable() {
		t.Skip("no user namespaces")
	}
	shared := t.TempDir()
	t.Setenv("NIX_CONF_DIR", t.TempDir())
	t.Setenv("NIX_CONFIG", "extra-sandbox-paths = /shared="+shared+"\n"+config)
	var deps strings.Builder
	for i, script := range scripts {
		fmt.Fprintf(&deps, ` (builtins.derivationStrict { name = "part-%d"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" ''%s'' ]; }).out`, i, script)
	}
	done := make(chan builtPaths, 1)
	root := t.TempDir()
	go func() {
		done <- goonixBuiltPaths(t, root, `builtins.derivationStrict { name = "all"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo > $out" ]; parts = [`+deps.String()+` ]; }`, nil)
	}()
	select {
	case got := <-done:
		return shared, got
	case <-time.After(time.Minute):
		t.Fatal("the build does not end")
		return "", builtPaths{}
	}
}

// Each of these waits for the others.
func TestBuildsRunAtOnce(t *testing.T) {
	var scripts []string
	for i := range 3 {
		scripts = append(scripts, fmt.Sprintf("echo > /shared/%d; for n in 0 1 2; do until [ -e /shared/$n ]; do :; done; done; echo > $out", i))
	}
	if _, got := buildTogether(t, "max-jobs = 3", scripts...); got.err != "" {
		t.Error(got.err)
	}
}

// One build at a time is Nix's default.
func TestBuildsRunOneAtATime(t *testing.T) {
	const script = `echo begin >> /shared/log; n=0; while [ $n -lt 20000 ]; do n=$((n+1)); done; echo end >> /shared/log; echo %d > $out`
	shared, got := buildTogether(t, "", fmt.Sprintf(script, 0), fmt.Sprintf(script, 1), fmt.Sprintf(script, 2))
	if got.err != "" {
		t.Fatal(got.err)
	}
	log, err := os.ReadFile(filepath.Join(shared, "log"))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Repeat("begin\nend\n", 3); string(log) != want {
		t.Errorf("log\n%s", log)
	}
}

// The first failure stops the other builds, and is what is reported.
func TestFailureStopsOtherBuilds(t *testing.T) {
	_, got := buildTogether(t, "max-jobs = 2",
		"echo > /shared/started; while :; do :; done",
		"until [ -e /shared/started ]; do :; done; exit 7")
	if !strings.Contains(got.err, "exit code 7") {
		t.Errorf("error %q", got.err)
	}
}

// A build that waits for a path that another goonix builds does not hold up a
// failure.
func TestFailureStopsWaiting(t *testing.T) {
	if !userMountNSAvailable() {
		t.Skip("no user namespaces")
	}
	root := t.TempDir()
	st, err := local.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	t.Setenv("NIX_CONFIG", "max-jobs = 2")
	const base = `system = "x86_64-linux"; builder = "/bin/sh"; `
	const part = `(builtins.derivationStrict { name = "part"; ` + base + `args = [ "-c" "echo > $out" ]; }).out`
	probe := goonixBuiltPaths(t, t.TempDir(), `builtins.derivationStrict { name = "part"; `+base+`args = [ "-c" "echo > $out" ]; }`, nil)
	for out := range probe.info {
		unlock, err := st.LockPaths(out)
		if err != nil {
			t.Fatal(err)
		}
		defer unlock()
	}
	done := make(chan builtPaths, 1)
	go func() {
		done <- goonixBuiltPaths(t, root, `builtins.derivationStrict { name = "all"; `+base+`args = [ ]; a = `+part+`;
		  b = (builtins.derivationStrict { name = "bad"; `+base+`args = [ "-c" "exit 7" ]; }).out; }`, nil)
	}()
	select {
	case got := <-done:
		if !strings.Contains(got.err, "exit code 7") {
			t.Errorf("error %q", got.err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the failure waits for the lock")
	}
}

// A derivation with very many inputs does not run out of files.
func TestManyInputs(t *testing.T) {
	scripts := make([]string, 500)
	for i := range scripts {
		scripts[i] = "echo > $out"
	}
	var before unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &before); err != nil {
		t.Fatal(err)
	}
	small := unix.Rlimit{Cur: 200, Max: before.Max}
	if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &small); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unix.Setrlimit(unix.RLIMIT_NOFILE, &before) }()
	if _, got := buildTogether(t, "max-jobs = 4", scripts...); got.err != "" {
		t.Error(got.err)
	}
}
