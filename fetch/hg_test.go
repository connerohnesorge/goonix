// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// TestHgHostileRepository has a repository that names a file outside of itself
// and an extension to run.
func TestHgHostileRepository(t *testing.T) {
	if _, err := exec.LookPath("hg"); err != nil || runtime.GOOS == "windows" {
		t.Skip("hg is not here")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HGRCPATH", "")
	root := t.TempDir()
	// The tree goes to TMPDIR/goonix-hg-X/tree, so this name is TMPDIR/evil
	// from there, and base/evil from the repository.
	tmp, repo := filepath.Join(root, "tmp"), filepath.Join(root, "base", "a", "repo")
	for _, dir := range []string{tmp, repo} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TMPDIR", tmp)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) {
		t.Helper()
		if _, err := hg(append([]string{"-R", repo, "--config", "ui.username=t", "--config", "format.use-dirstate-v2=no"}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(repo, "f"), "one")
	run("init", repo)
	run("add", filepath.Join(repo, "f"))
	run("commit", "-m", "one")
	write(filepath.Join(repo, "f"), "changed")
	in := func() Attrs { return Attrs{"type": "hg", "url": FileURL(repo)} }

	ran := filepath.Join(root, "ran")
	extension := filepath.Join(root, "ext.py")
	write(extension, "open('"+ran+"', 'w').close()\n")
	write(filepath.Join(repo, ".hg", "hgrc"), "[extensions]\nx="+extension+"\n")
	tree, err := Fetch(in())
	if err != nil {
		t.Fatal(err)
	}
	tree.Close()
	if _, err := os.Stat(ran); err == nil {
		t.Error("an extension that the repository names was run")
	}

	// An entry of the dirstate: state, mode, size, time and length of the name.
	const name = "../../evil"
	write(filepath.Join(root, "base", "evil"), "evil")
	entry := []byte{'n'}
	for _, n := range []uint32{0o100644, 4, 1, uint32(len(name))} {
		entry = binary.BigEndian.AppendUint32(entry, n)
	}
	f, err := os.OpenFile(filepath.Join(repo, ".hg", "dirstate"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(append(entry, name...)); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if tree, err := Fetch(in()); err == nil {
		tree.Close()
		t.Error("a file outside of the repository was taken as a part of it")
	} else if !strings.Contains(err.Error(), "bad name") {
		t.Errorf("not the error for the name: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "evil")); err == nil {
		t.Error("a file was written outside of the tree")
	}
}

// TestKeepTogether keeps one tree from many places at a time, of which each
// reads it afterwards.
func TestKeepTogether(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	src := t.TempDir()
	for _, name := range strings.Split("abcdefghijklmnopqrstuvwxyz", "") {
		if err := os.WriteFile(filepath.Join(src, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dir, err := (&Tree{Path: src}).Keep("x-source")
			if err != nil {
				t.Error(err)
				return
			}
			for range 20 {
				if b, err := os.ReadFile(filepath.Join(dir, "z")); err != nil || string(b) != "z" {
					t.Errorf("%q, %v", b, err)
				}
			}
		}()
	}
	wg.Wait()
}

// TestGitCacheAfterStoppedFetch has the lock files that a git fetch leaves when
// it is killed.
func TestGitCacheAfterStoppedFetch(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	work := t.TempDir()
	bare := filepath.Join(t.TempDir(), "bare.git")
	testGit(t, work, "init", "-q")
	testGit(t, work, "commit", "-q", "--allow-empty", "-m", "one")
	testGit(t, work, "clone", "-q", "--bare", work, bare)
	fetchRev := func() string {
		t.Helper()
		tree, err := Fetch(Attrs{"type": "git", "url": FileURL(bare)})
		if err != nil {
			t.Fatal(err)
		}
		defer tree.Close()
		return tree.Attrs["rev"].(string)
	}
	first := fetchRev()
	refs, err := filepath.Glob(filepath.Join(os.Getenv("XDG_CACHE_HOME"), "goonix", "git", "*", "refs", "goonix", "*"))
	if err != nil || len(refs) != 1 {
		t.Fatal(refs, err)
	}
	if err := os.WriteFile(refs[0]+".lock", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	testGit(t, work, "commit", "-q", "--allow-empty", "-m", "two")
	testGit(t, work, "push", "-q", bare, "HEAD")
	if fetchRev() == first {
		t.Fatal("the lock file of a fetch that was stopped keeps the repository as it was")
	}
}
