// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux && amd64

package builder_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/connerohnesorge/goonix/builder"
	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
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

// Build takes several derivations, and only the outputs that are wanted.
func TestBuildTargets(t *testing.T) {
	if !userMountNSAvailable() {
		t.Skip("no user namespaces")
	}
	t.Setenv("NIX_CONF_DIR", t.TempDir())
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const script = `args = [ "-c" "for o in $outputs; do eval echo built '>' \\$$o; done" ]`
	ev := eval.NewEvaluator().WithEffects(storeEffects(st))
	instantiate := func(name, attrs string) (string, map[string]string) {
		t.Helper()
		expr, err := parser.ParseString(`builtins.derivationStrict { name = "` + name + `"; system = "x86_64-linux"; builder = "/bin/sh"; ` + attrs + `; }`)
		if err != nil {
			t.Fatal(err)
		}
		val, err := ev.EvalWithBuiltins(expr)
		if err != nil {
			t.Fatal(err)
		}
		drvPath, err := eval.ForceStrictDrvPath(ev, val)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeRegisteredClosure(st, ev, drvPath, map[string]bool{}); err != nil {
			t.Fatal(err)
		}
		d, _ := ev.RegisteredDerivation(drvPath)
		outs, err := store.LogicalOutputPaths(d)
		if err != nil {
			t.Fatal(err)
		}
		return drvPath, outs
	}
	one, oneOuts := instantiate("one", `outputs = [ "out" ]; `+script)
	two, twoOuts := instantiate("two", `outputs = [ "out" "dev" ]; `+script)
	bad, _ := instantiate("bad", `args = [ "-c" "exit 1" ]`)
	content := func(p string) string {
		t.Helper()
		if ok, err := st.HasPath(p); err != nil {
			t.Fatal(err)
		} else if !ok {
			return "not valid"
		}
		text, err := os.ReadFile(local.PhysicalPath(st.Root, p))
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(text))
	}

	b := &builder.Builder{Store: st, Config: builder.Config{Substituter: &fakeSubstituter{have: map[string]string{twoOuts["dev"]: "cached"}}}}
	if err := b.Build(builder.Target{DrvPath: one}, builder.Target{DrvPath: two, Outputs: []string{"dev"}}); err != nil {
		t.Fatal(err)
	}
	if got := []string{content(oneOuts["out"]), content(twoOuts["dev"]), content(twoOuts["out"])}; !slices.Equal(got, []string{"built", "cached", "not valid"}) {
		t.Errorf("one.out, two.dev and two.out are %q", got)
	}
	// Both ask for the same derivation.
	if err := b.Build(builder.Target{DrvPath: two}, builder.Target{DrvPath: two, Outputs: []string{"out"}}); err != nil {
		t.Fatal(err)
	}
	if got := content(twoOuts["out"]); got != "built" {
		t.Errorf("two.out is %q", got)
	}
	if got := builder.ExitStatus(b.Build(builder.Target{DrvPath: one}, builder.Target{DrvPath: bad})); got != 100 {
		t.Errorf("a failed target gives exit status %d", got)
	}
	// Those that waited for the failed one do not hide why it failed.
	if err := b.Build(slices.Repeat([]builder.Target{{DrvPath: bad}}, 8)...); builder.ExitStatus(err) != 100 {
		t.Errorf("a target that fails and is there eight times: %v", err)
	}
	if got := builder.ExitStatus(b.Build(builder.Target{DrvPath: one, Outputs: []string{"doc"}})); got != 1 {
		t.Errorf("an output that is not there gives exit status %d", got)
	}
	if got := builder.ExitStatus(b.Build()); got != 0 {
		t.Errorf("no targets give exit status %d", got)
	}
}

// waitingSubstituter has nothing. It answers for a path whose name ends in
// "-part-N" once wait has returned.
type waitingSubstituter struct {
	wait func(ctx context.Context) error
}

func (w waitingSubstituter) TrySubstitute(ctx context.Context, _ *local.Store, p string) (bool, error) {
	if !strings.Contains(p, "-part-") {
		return false, nil
	}
	return false, w.wait(ctx)
}

// buildWith builds a derivation whose inputs are called part-N, for N below
// parts, and bad, which fails when it is there.
func buildWith(t *testing.T, sub builder.Substituter, parts int, bad bool) builtPaths {
	t.Helper()
	if !userMountNSAvailable() {
		t.Skip("no user namespaces")
	}
	t.Setenv("NIX_CONF_DIR", t.TempDir())
	t.Setenv("NIX_CONFIG", "")
	root := t.TempDir()
	done := make(chan builtPaths, 1)
	go func() {
		done <- goonixBuiltPaths(t, root, fmt.Sprintf(`let
		  drv = name: script: (builtins.derivationStrict { inherit name; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" script ]; }).out;
		in builtins.derivationStrict { name = "all"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo > $out" ];
		  parts = builtins.genList (n: drv "part-${toString n}" "echo > $out") %d;
		  bad = if %t then drv "bad" "exit 7" else null; }`, parts, bad), sub)
	}()
	select {
	case got := <-done:
		return got
	case <-time.After(time.Minute):
		t.Fatal("the build does not end")
		return builtPaths{}
	}
}

// The substituter is asked for several paths at once.
func TestSubstitutionsRunAtOnce(t *testing.T) {
	const parts = 3
	var asked atomic.Int32
	all := make(chan struct{})
	got := buildWith(t, waitingSubstituter{func(ctx context.Context) error {
		if asked.Add(1) == parts {
			close(all)
		}
		select {
		case <-all:
		case <-ctx.Done():
		}
		return ctx.Err()
	}}, parts, false)
	if got.err != "" {
		t.Error(got.err)
	}
}

// A failed build ends the downloads for the other ones, and is what is reported.
func TestFailureStopsSubstitution(t *testing.T) {
	got := buildWith(t, waitingSubstituter{func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}, 2, true)
	if !strings.Contains(got.err, "exit code 7") || got.status != 100 {
		t.Errorf("status %d, error %q", got.status, got.err)
	}
}

// lockingSubstituter takes the lock of each path, like the real one, and then has
// nothing.
type lockingSubstituter struct{ asked chan string }

func (l lockingSubstituter) TrySubstitute(ctx context.Context, st *local.Store, p string) (bool, error) {
	unlock, err := st.LockPathsContext(ctx, nil, p)
	if err != nil {
		return false, err
	}
	unlock()
	l.asked <- p
	return false, nil
}

// A build does not wait for the lock of its own output when the sandbox paths
// name that.
func TestSandboxPathIsOutput(t *testing.T) {
	if !userMountNSAvailable() {
		t.Skip("no user namespaces")
	}
	t.Setenv("NIX_CONF_DIR", t.TempDir())
	const expr = `builtins.derivationStrict { name = "own"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo > $out" ]; }`
	probe := goonixBuiltPaths(t, t.TempDir(), expr, nil)
	for out := range probe.info {
		t.Setenv("NIX_CONFIG", "extra-sandbox-paths = /own="+out+"?")
		asked := make(chan string, 10)
		root := t.TempDir()
		done := make(chan builtPaths, 1)
		go func() { done <- goonixBuiltPaths(t, root, expr, lockingSubstituter{asked}) }()
		select {
		case got := <-done:
			if got.err != "" {
				t.Error(got.err)
			}
		case <-time.After(time.Minute):
			t.Fatal("the build waits for itself")
		}
		// Once as an output, and once as a sandbox path.
		count := 0
		for close(asked); len(asked) > 0; {
			if <-asked == out {
				count++
			}
		}
		if count != 2 {
			t.Errorf("the substituter was asked %d times for the output", count)
		}
	}
}

// The comparison with nixpkgs runs once a week, so without this a change that
// breaks its code would be noticed late.
func TestNixpkgsParityCompiles(t *testing.T) {
	cmd := exec.Command("go", "vet", "-tags", "nixpkgsparity", ".")
	cmd.Env = append(os.Environ(), "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
