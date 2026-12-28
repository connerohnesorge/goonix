// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// An access token is for the server that the URL names, and for no other one
// that this server redirects to, even on the same host.
func TestRedirectKeepsTokenFromOtherServers(t *testing.T) {
	var got http.Header
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Header }))
	defer other.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/other":
			http.Redirect(w, r, other.URL, http.StatusFound)
		case "/through":
			http.Redirect(w, r, "/other", http.StatusFound)
		case "/same":
			http.Redirect(w, r, "/end", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			got = r.Header
		}
	}))
	defer first.Close()
	header := http.Header{"Authorization": {"token x"}, "Private-Token": {"x"}}
	for path, sent := range map[string]bool{"/other": false, "/through": false, "/same": true} {
		got = nil
		if _, err := get(first.URL+path, t.TempDir(), header); err != nil {
			t.Fatal(err)
		}
		for name := range header {
			if (got.Get(name) != "") != sent {
				t.Errorf("%s: %s is %q", path, name, got.Get(name))
			}
		}
		if got.Get("User-Agent") != "goonix" {
			t.Errorf("%s: User-Agent is %q", path, got.Get("User-Agent"))
		}
	}
	if _, err := getOnce(first.URL+"/loop", t.TempDir(), nil); err == nil || !strings.Contains(err.Error(), "Maximum (10) redirects followed") {
		t.Errorf("a loop: %v", err)
	}
}
