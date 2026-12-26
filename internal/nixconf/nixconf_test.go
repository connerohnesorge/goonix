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

func TestPasswdHome(t *testing.T) {
	const passwd = "root:x:0:0:root:/root:/bin/sh\nshort:x:7\nnone:x:8:8:::\nann:x:10:1:Ann:/home/ann:\n"
	for uid, want := range map[string]string{"0": "/root", "10": "/home/ann", "7": "", "8": "", "1": ""} {
		if got, err := passwdHome(passwd, uid); got != want || (err == nil) != (want != "") {
			t.Errorf("home of %s is %q, %v", uid, got, err)
		}
	}
}
