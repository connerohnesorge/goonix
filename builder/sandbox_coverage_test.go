// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package builder

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"

	"github.com/connerohnesorge/goonix/store/local"
)

// coverStage is a sandbox stage. The directory for the counters follows it.
const coverStage = "cover:"

// The process that sets the sandbox up turns into the builder, and its
// coverage counters are lost. In coverStage it ends instead of running the
// builder, and then the runtime saves the counters. That works only from main
// on, and not in the init function that otherwise enters the sandbox.
func TestMain(m *testing.M) {
	dir, ok := strings.CutPrefix(os.Getenv(sandboxStageEnv), coverStage)
	if !ok {
		os.Exit(m.Run())
	}
	// The path does not exist in the sandbox.
	open, err := os.Open(dir)
	if err != nil {
		panic(err)
	}
	beforeBuilder = func() {
		if err := os.Setenv("GOCOVERDIR", fmt.Sprintf("/proc/self/fd/%d", open.Fd())); err != nil {
			panic(err)
		}
		os.Exit(0)
	}
	becomeBuilder()
}

func TestBuilderWithoutOutput(t *testing.T) {
	if f := flag.Lookup("test.gocoverdir"); f != nil && f.Value.String() != "" {
		defer func(old string) { sandboxStage = old }(sandboxStage)
		sandboxStage = coverStage + f.Value.String()
	}
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const out = "/nix/store/00000000000000000000000000000000-nothing"
	d := &gonixdrv.Derivation{
		Outputs:   map[string]*gonixdrv.Output{"out": {Path: out}},
		Platform:  "x86_64-linux",
		Builder:   "/bin/sh",
		Arguments: []string{"-c", ":"},
		Env:       map[string]string{"out": out},
	}
	err = (&Builder{Store: st}).runBuilder("/nix/store/11111111111111111111111111111111-nothing.drv", d, map[string]string{"out": out})
	if err == nil || !strings.Contains(err.Error(), "failed to produce output path for output 'out' at '"+out+"'") {
		t.Errorf("%v", err)
	}
	if left, err := os.ReadDir(st.Root + "/store"); err != nil || len(left) != 0 {
		t.Errorf("left in the store: %v %v", left, err)
	}
}
