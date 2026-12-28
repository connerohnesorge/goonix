// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"archive/tar"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/fetch"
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
		_, err := fetchGitHub(fetch.Attrs{"type": "github", "owner": "o", "repo": "r", "ref": "main"})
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
	if _, err := fetchGitHub(fetch.Attrs{"type": "github", "owner": "o", "repo": "r", "ref": "main"}); err == nil || !strings.Contains(err.Error(), "syntax error") {
		t.Errorf("wrong settings: %v", err)
	}
}

// The archive needs the token too, or a private repository stays unreadable.
func TestGitHubArchiveSendsToken(t *testing.T) {
	const rev = "0123456789012345678901234567890123456789"
	var archive bytes.Buffer
	tw := tar.NewWriter(&archive)
	if err := tw.WriteHeader(&tar.Header{Name: "r-0123456/a", Mode: 0o644, Size: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "token x" || r.URL.Path != "/repos/o/r/tarball/"+rev {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(archive.Bytes())
	}))
	defer srv.Close()
	old := githubAPI
	githubAPI = srv.URL
	t.Cleanup(func() { githubAPI = old })
	t.Setenv("NIX_CONF_DIR", t.TempDir())
	t.Setenv("NIX_USER_CONF_FILES", "")
	t.Setenv("NIX_CONFIG", "access-tokens = github.com=x")

	tree, err := fetchGitHub(fetch.Attrs{"type": "github", "owner": "o", "repo": "r", "rev": rev})
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	if data, err := os.ReadFile(filepath.Join(tree.Path, "a")); err != nil || string(data) != "a" {
		t.Errorf("the tree has %q, %v", data, err)
	}
}

func TestAccessTokenHeaders(t *testing.T) {
	for _, test := range []struct {
		header            func(string) (string, string)
		token, name, want string
	}{
		{githubHeader, "x", "Authorization", "token x"},
		{sourcehutHeader, "x", "Authorization", "Bearer x"},
		{gitlabHeader, "OAuth2:x", "Authorization", "Bearer x"},
		{gitlabHeader, "PAT:x:y", "Private-Token", "x:y"},
		{gitlabHeader, "secret", "", ""},
		{gitlabHeader, "Job-Token:x", "Job-Token", "x"},
	} {
		if name, value := test.header(test.token); name != test.name || value != test.want {
			t.Errorf("%s: %s: %s, want %s: %s", test.token, name, value, test.name, test.want)
		}
	}
}
