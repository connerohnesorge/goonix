// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package nixconf

import (
	"strings"
	"testing"
)

func TestWrongSettings(t *testing.T) {
	for conf, want := range map[string]string{
		"sandbox-paths=/x":            "syntax error in configuration line 'sandbox-paths=/x' in 'NIX_CONFIG'",
		"include":                     "syntax error in configuration line",
		"include /does/not/exist":     "included from 'NIX_CONFIG'",
		"!include /does/not/exist":    "",
		"cores = 3 # as in Nix\n\n#x": "",
	} {
		t.Setenv("NIX_CONFIG", conf)
		_, err := Load()
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: %v", conf, err)
		}
	}
}
