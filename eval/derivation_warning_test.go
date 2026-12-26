// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"io"
	"os"
	"testing"
)

func TestStructuredAttrsWarningPrintsOnce(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	_, evalErr := evalStringErr(t, `(derivation { name = "sa"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true; allowedReferences = [ ]; }).drvPath`)
	os.Stderr = old
	w.Close()
	got, err := io.ReadAll(r)
	if err != nil || evalErr != nil {
		t.Fatal(err, evalErr)
	}
	want := "warning: In a derivation named 'sa', 'structuredAttrs' disables the effect of the derivation attribute 'allowedReferences'; use 'outputChecks.<output>.allowedReferences' instead\n"
	if string(got) != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}
