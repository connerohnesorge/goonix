// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Nix's settings hold the token for GitHub's API. Without it GitHub soon
// answers 403 to an address that others use too, such as a CI runner's.
func TestGitHubAccessToken(t *testing.T) {
	var auth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if want := "/repos/o/r/commits/main"; r.URL.Path != want {
			t.Errorf("asked for %s, want %s", r.URL.Path, want)
		}
		auth = r.Header.Values("Authorization")
		if len(auth) == 0 {
			http.Error(w, "API rate limit exceeded", http.StatusForbidden)
			return
		}
		http.Error(w, "Not Found", http.StatusNotFound)
	}))
	defer srv.Close()
	old := githubAPI
	githubAPI = srv.URL
	t.Cleanup(func() { githubAPI = old })

	confDir := t.TempDir()
	t.Setenv("NIX_CONF_DIR", confDir)
	t.Setenv("NIX_USER_CONF_FILES", "")
	for _, test := range []struct{ file, env, want string }{
		{"", "", ""},
		{"access-tokens = github.com=file", "", "token file"},
		{"access-tokens = github.com=file", "access-tokens = github.com=env", "token env"},
		{"access-tokens = gitlab.com=PAT:x github.com=a=b github.com=c", "", "token a=b"},
		{"extra-access-tokens = github.com=extra", "", "token extra"},
		{"access-tokens = github.com=first\nextra-access-tokens = github.com=second", "", "token first"},
		{"access-tokens = gitlab.com=PAT:x api.github.com=y github.com", "", ""},
	} {
		if err := os.WriteFile(filepath.Join(confDir, "nix.conf"), []byte(test.file), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("NIX_CONFIG", test.env)
		_, err := NewEvaluator().fetchTreeGitHub("o", "r", "main")
		status := "HTTP error 404"
		if test.want == "" {
			status = "HTTP error 403"
		}
		if err == nil || !strings.Contains(err.Error(), status) || strings.Contains(err.Error(), "token") {
			t.Errorf("%q, %q: %v", test.file, test.env, err)
		}
		if got := strings.Join(auth, ","); got != test.want {
			t.Errorf("%q, %q: sent %q, want %q", test.file, test.env, got, test.want)
		}
	}

	t.Setenv("NIX_CONFIG", "access-tokens")
	if _, err := NewEvaluator().fetchTreeGitHub("o", "r", "main"); err == nil || !strings.Contains(err.Error(), "syntax error") {
		t.Errorf("wrong settings: %v", err)
	}
}
