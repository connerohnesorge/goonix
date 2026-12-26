// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"flag"
	"fmt"
	"os"
	"testing"
)

// asCommand makes the test binary behave as goonix.
const asCommand = "GOONIX_TEST_AS_COMMAND"

// The tests run the command line in a process of its own, as a user does. That
// process is this test binary again, so its coverage counts: go test -cover
// adds up everything that is in its coverage directory.
func TestMain(m *testing.M) {
	if os.Getenv(asCommand) != "" {
		main()
	}
	flag.Parse()
	env := map[string]string{asCommand: "1"}
	if dir := flag.Lookup("test.gocoverdir"); dir != nil && dir.Value.String() != "" {
		env["GOCOVERDIR"] = dir.Value.String()
	}
	for name, value := range env {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

// goonixBinary is the program to run as goonix.
func goonixBinary(t *testing.T) string {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return bin
}
