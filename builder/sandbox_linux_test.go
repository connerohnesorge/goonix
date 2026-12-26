// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package builder

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"

	"github.com/connerohnesorge/goonix/store/local"
)

const (
	testOut = "/nix/store/00000000000000000000000000000000-out"
	testDrv = "/nix/store/11111111111111111111111111111111-out.drv"
)

// runScript builds testOut with a shell script.
func runScript(t *testing.T, script string) (*local.Store, error) {
	t.Helper()
	if exec.Command("unshare", "-rmp", "--fork", "--propagation", "private", "true").Run() != nil {
		t.Skip("user namespace unavailable")
	}
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		st.Close()
		_ = local.RemoveStoreTree(filepath.Join(st.Root, "store"))
	})
	d := &gonixdrv.Derivation{
		Outputs:   map[string]*gonixdrv.Output{"out": {Path: testOut}},
		Platform:  "x86_64-linux",
		Builder:   "/bin/sh",
		Arguments: []string{"-c", script},
		Env:       map[string]string{"out": testOut},
	}
	// Without the shell of Nix's release the host's is used, and that is enough
	// here.
	return st, (&Builder{Store: st}).runBuilder(context.Background(), testDrv, d, map[string]string{"out": testOut})
}

func TestBuilderWithoutOutput(t *testing.T) {
	coverSandbox(t)
	st, err := runScript(t, ":")
	if err == nil || !strings.Contains(err.Error(), "failed to produce output path for output 'out' at '"+testOut+"'") {
		t.Errorf("%v", err)
	}
	if left, err := os.ReadDir(st.Root + "/store"); err != nil || len(left) != 0 {
		t.Errorf("left in the store: %v %v", left, err)
	}
}

func TestBuilderEnd(t *testing.T) {
	for script, want := range map[string]string{
		"exit 3":               "builder failed with exit code 3",
		"umask 0; echo > $out": "suspicious ownership or permission on '" + testOut + "'",
		"echo > $out; echo > /proc/sys/kernel/domainname": "exit code",
	} {
		if _, err := runScript(t, script); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", script, err)
		}
	}
}

// The builder owns the root of its file system, and must not be able to pass
// off a file of the host as its output.
func TestBuilderCannotTakeHostFiles(t *testing.T) {
	victim := t.TempDir()
	file := filepath.Join(victim, filepath.Base(testOut))
	if err := os.WriteFile(file, []byte("host"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, script := range []string{
		"ln -s " + victim + " /nix/new && mv /nix/store /nix/old; mv /nix/new /nix/store",
		"mv /nix /old && mkdir /nix && ln -s " + victim + " /nix/store",
		"mv /nix /old && mkdir -p " + filepath.Dir(victim) + " && ln -s " + victim + " /nix",
	} {
		// The shell of Nix's release has no mv, so the host's tools are shown.
		t.Setenv("NIX_CONFIG", "extra-sandbox-paths = /usr /lib=/usr/lib /lib64=/usr/lib64")
		if _, err := runScript(t, "PATH=/usr/bin:/usr/sbin\n"+script); err == nil {
			t.Errorf("%s: the build succeeded", script)
		}
		if body, err := os.ReadFile(file); err != nil || string(body) != "host" {
			t.Fatalf("%s: the file of the host: %q %v", script, body, err)
		}
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// A log that cannot be written does not stop the build.
func TestBuilderOutlivesItsLog(t *testing.T) {
	if exec.Command("unshare", "-rmp", "--fork", "--propagation", "private", "true").Run() != nil {
		t.Skip("user namespace unavailable")
	}
	root := filepath.Join(t.TempDir(), "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = local.RemoveStoreTree(root) })
	if err := writeSandboxFiles(root, true, false); err != nil {
		t.Fatal(err)
	}
	shell, err := hostShellBinds()
	if err != nil {
		t.Fatal(err)
	}
	spec := &sandboxSpec{Root: root, PrivateNet: true, Builder: "/bin/sh", Args: []string{"sh", "-c",
		"i=0; while [ $i -lt 20000 ]; do echo a line that nobody can read; i=$((i+1)); done"}}
	for target, bind := range shell {
		bind.Target = target
		spec.Binds = append(spec.Binds, bind)
	}
	spec.Binds = append(spec.Binds, sandboxBind{Source: t.TempDir(), Target: sandboxBuildDir})
	done := make(chan error, 1)
	go func() { done <- startSandbox(context.Background(), spec, fullDisk{}) }()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Minute):
		t.Fatal("the build hangs")
	}
}

// Only a system without namespaces may fall back to a build without a sandbox.
func TestWrongSandboxPathIsNotAFallback(t *testing.T) {
	t.Setenv("NIX_CONFIG", "extra-sandbox-paths = /does/not/exist")
	_, err := runScript(t, "echo > $out")
	if err == nil || errors.Is(err, errMountFallback) || !strings.Contains(err.Error(), "getting attributes of path '/does/not/exist'") {
		t.Errorf("%v", err)
	}
}

func TestWrongSettings(t *testing.T) {
	for conf, want := range map[string]string{
		"sandbox-paths=/x":            "syntax error in configuration line 'sandbox-paths=/x' in 'NIX_CONFIG'",
		"include":                     "syntax error in configuration line",
		"include /does/not/exist":     "included from 'NIX_CONFIG'",
		"!include /does/not/exist":    "",
		"cores = 3 # as in Nix\n\n#x": "",
	} {
		t.Setenv("NIX_CONFIG", conf)
		_, err := loadNixSettings()
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %v", conf, err)
		}
	}
}
