// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestDownloadRetries has a server that is overloaded, breaks off a transfer
// and stalls before it answers.
func TestDownloadRetries(t *testing.T) {
	oldDelay, oldStall := retryDelay, stallTimeout
	retryDelay, stallTimeout = time.Millisecond, 200*time.Millisecond
	t.Cleanup(func() { retryDelay, stallTimeout = oldDelay, oldStall })
	hits := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits[r.URL.Path]++
		switch hits[r.URL.Path] {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 2:
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("cut"))
		case 3:
			_, _ = w.Write([]byte("stalled"))
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			if r.URL.Path == "/down" {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte("whole"))
		}
	}))
	defer srv.Close()
	path, err := Download(srv.URL+"/file", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "whole" {
		t.Fatalf("%q, %v", b, err)
	}
	if _, err := Download(srv.URL+"/down", t.TempDir()); err == nil || !strings.Contains(err.Error(), "HTTP error 502") || hits["/down"] != attempts {
		t.Fatalf("%v after %d requests", err, hits["/down"])
	}
}

// TestGitCache checks that a commit that was fetched once is not fetched
// again, and that a branch is.
func TestGitCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	// As in a Git hook. The fetch must not use this repository.
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "elsewhere"))
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = gitEnv()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(body string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "f"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", "f")
		git("commit", "-q", "-m", body)
		git("push", "-q", "--force", "bare.git", "HEAD:refs/heads/main")
		return git("rev-parse", "HEAD")
	}
	git("init", "-q")
	git("init", "-q", "--bare", "bare.git")
	bare := filepath.Join(root, "bare.git")
	read := func(in Attrs) (string, error) {
		t.Helper()
		in["type"], in["url"] = "git", FileURL(bare)
		tree, err := Fetch(in)
		if err != nil {
			return "", err
		}
		defer tree.Close()
		b, err := os.ReadFile(filepath.Join(tree.Path, "f"))
		return string(b), err
	}
	first := commit("one")
	if got, err := read(Attrs{"ref": "main"}); err != nil || got != "one" {
		t.Fatalf("%q, %v", got, err)
	}
	commit("two")
	if got, err := read(Attrs{"ref": "main"}); err != nil || got != "two" {
		t.Fatalf("after a push: %q, %v", got, err)
	}
	if err := os.Rename(bare, bare+".gone"); err != nil {
		t.Fatal(err)
	}
	if got, err := read(Attrs{"rev": first}); err != nil || got != "one" {
		t.Fatalf("a commit that is in the cache: %q, %v", got, err)
	}
	if got, err := read(Attrs{"ref": "main"}); err != nil || got != "two" {
		t.Fatalf("a branch without a connection: %q, %v", got, err)
	}
	if _, err := read(Attrs{"ref": "other"}); err == nil {
		t.Fatal("a branch that was never fetched was found")
	}
}

// TestGitRefusesBadNames has a tree that no git command makes.
func TestGitRefusesBadNames(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := t.TempDir()
	repo := gitRepo{dir: root}
	if _, err := (gitRepo{}).run(nil, "init", "-q", "--bare", "--", root); err != nil {
		t.Fatal(err)
	}
	blob, err := repo.run(strings.NewReader("x"), "hash-object", "-w", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	blob = strings.TrimSpace(blob)
	raw := make([]byte, 0, 20)
	for i := 0; i < len(blob); i += 2 {
		var b byte
		for _, c := range blob[i : i+2] {
			b = b<<4 | byte(strings.IndexRune("0123456789abcdef", c))
		}
		raw = append(raw, b)
	}
	tree, err := repo.run(strings.NewReader("100644 ../up\x00"+string(raw)), "hash-object", "-w", "-t", "tree", "--literally", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "tree")
	if err := os.Mkdir(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.export(strings.TrimSpace(tree), false, "", dest, t.TempDir()); err == nil || !strings.Contains(err.Error(), "bad name") {
		t.Fatal(err)
	}
}

func TestResolveSubmoduleURL(t *testing.T) {
	for _, c := range [][3]string{
		{"https://h/a/b.git", "../c.git", "https://h/a/c.git"},
		{"https://h/a/b.git/", "./c", "https://h/a/b.git/c"},
		{"https://h/a/b", "../../c/d", "https://h/c/d"},
		{"git@h:a", "../c", "git@h:c"},
		{"https://h/a", "https://x/y", "https://x/y"},
	} {
		if got := resolveSubmoduleURL(c[0], c[1]); got != c[2] {
			t.Errorf("%s from %s: %s, want %s", c[1], c[0], got, c[2])
		}
	}
}

// testGit runs git for the setup of a test.
func testGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = gitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", args, err, out)
	}
}

// TestGitCacheAfterInterruption has what a git init that was stopped leaves.
func TestGitCacheAfterInterruption(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "repo")
	stopped := errors.New("stopped")
	err := makeRepository(dir, func(dir string) error {
		return errors.Join(os.MkdirAll(filepath.Join(dir, "refs"), 0o755), os.WriteFile(filepath.Join(dir, "HEAD"), nil, 0o644), stopped)
	})
	if !errors.Is(err, stopped) {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("a repository that was not finished is in the cache")
	}
	// A kill leaves this directory.
	if err := os.MkdirAll(filepath.Join(dir+".part", "refs"), 0o755); err != nil {
		t.Fatal(err)
	}
	calls := 0
	for range 2 {
		if err := makeRepository(dir, func(dir string) error { calls++; return os.Mkdir(dir, 0o755) }); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("the repository was made %d times", calls)
	}
}

// TestGitRunsNothingForPartialClone has a clone without some objects, whose
// configuration names a program to get them with.
func TestGitRunsNothingForPartialClone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the program is a shell script")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "f"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	testGit(t, root, "init", "-q")
	testGit(t, root, "add", "f")
	testGit(t, root, "commit", "-q", "-m", "one")
	testGit(t, root, "rm", "-q", "f")
	testGit(t, root, "commit", "-q", "--allow-empty", "-m", "two")
	testGit(t, root, "config", "uploadpack.allowFilter", "true")
	clone := filepath.Join(t.TempDir(), "clone")
	testGit(t, root, "clone", "-q", "--filter=blob:none", FileURL(root), clone)
	ran := filepath.Join(t.TempDir(), "ran")
	testGit(t, clone, "config", "remote.origin.uploadpack", "touch "+ran+"; false")
	testGit(t, clone, "tag", "old", "HEAD~1")
	if _, err := Fetch(Attrs{"type": "git", "url": FileURL(clone), "ref": "old"}); err == nil {
		t.Fatal("a commit without its files was fetched")
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("a program of the repository's configuration was run")
	}
	tree, err := Fetch(Attrs{"type": "git", "url": FileURL(clone)})
	if err != nil {
		t.Fatal(err)
	}
	tree.Close()
}

func TestCacheDirWithoutHome(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("LocalAppData", "")
	if dir, err := cacheDir(); err != nil || !filepath.IsAbs(dir) {
		t.Fatalf("%q, %v", dir, err)
	}
}
