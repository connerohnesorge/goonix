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

// coverSandbox makes the test save the coverage of the sandbox setup. No
// builder runs then.
func coverSandbox(t *testing.T) {
	t.Helper()
	if f := flag.Lookup("test.gocoverdir"); f != nil && f.Value.String() != "" {
		sandboxStage = coverStage + f.Value.String()
		t.Cleanup(func() { sandboxStage = sandboxEnter })
	}
}
