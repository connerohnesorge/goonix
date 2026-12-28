// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/testutil"
)

// needMercurial puts hg in PATH, which Nix runs too. Where there is a Nix, that
// is the one of nixpkgs if there is no other.
func needMercurial(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("hg"); err == nil {
		return
	}
	if _, err := exec.LookPath("nix-build"); err != nil {
		t.Skip("Mercurial is not installed")
	}
	out, err := exec.Command("nix-build", "--no-out-link", testutil.NixpkgsPath(t), "-A", "mercurial").Output()
	if err != nil {
		t.Fatalf("nix-build of Mercurial: %v", err)
	}
	t.Setenv("PATH", filepath.Join(strings.TrimSpace(string(out)), "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestFetchMercurialMatchesNix compares fetchMercurial with Nix 2.24.9 over
// commits, branches, tags, working trees and wrong arguments.
func TestFetchMercurialMatchesNix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixtures have symbolic links and executable files")
	}
	needMercurial(t)
	root := t.TempDir()
	hg := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("hg", args...)
		cmd.Dir = filepath.Join(root, dir)
		cmd.Env = append(os.Environ(), "HGPLAIN=", "HGRCPATH="+os.DevNull, "HGUSER=t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("hg %s: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	files := gitFixture{t: t, root: root}
	id := func(dir string) string { return hg(dir, "log", "-r", ".", "--template", "{node}") }

	names := map[string]string{"@ROOT@": root}
	hg("", "init", "repo")
	files.write("repo/a", "one\n")
	files.write("repo/run", "#!/bin/sh\n")
	files.write("repo/dir/b c", "b\n")
	files.write("repo/.hgignore", "ignored\n")
	if err := os.Symlink("a", filepath.Join(root, "repo", "link")); err != nil {
		t.Fatal(err)
	}
	hg("repo", "add")
	hg("repo", "commit", "-m", "one", "-d", "1700000000 0")
	names["@FIRST@"] = id("repo")
	hg("repo", "tag", "v1", "-d", "1700000001 0")
	hg("repo", "branch", "side")
	files.write("repo/side", "side\n")
	hg("repo", "add", "side")
	hg("repo", "commit", "-m", "side", "-d", "1700000002 0")
	names["@SIDE@"] = id("repo")
	hg("repo", "update", "default")
	files.write("repo/a", "two\n")
	hg("repo", "commit", "-m", "two", "-d", "1700000003 0")
	hg("repo", "bookmark", "mark")

	for _, dir := range []string{"modified", "added", "removed", "deleted", "untracked", "onside"} {
		hg("", "clone", "-q", "repo", dir)
	}
	files.write("modified/a", "changed\n")
	files.write("added/new/file", "new\n")
	hg("added", "add", "new/file")
	hg("removed", "remove", "dir/b c")
	if err := os.Remove(filepath.Join(root, "deleted", "a")); err != nil {
		t.Fatal(err)
	}
	files.write("untracked/new", "new\n")
	hg("onside", "update", "-q", "side")
	files.write("onside/a", "changed\n")
	hg("", "init", "empty")
	if err := os.Mkdir(filepath.Join(root, "nothg"), 0o755); err != nil {
		t.Fatal(err)
	}

	runFetchCases(t, "hg.json", names, []fetchCase{
		{"string", `builtins.fetchMercurial "file://@ROOT@/repo"`},
		{"string without a scheme", `builtins.fetchMercurial "@ROOT@/repo"`},
		{"path", `builtins.fetchMercurial @ROOT@/repo`},
		{"url", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; }`},
		{"path as url", `builtins.fetchMercurial { url = @ROOT@/repo; }`},
		{"name", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; name = "hello"; }`},
		{"bad name", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; name = "a b"; }`},
		{"rev", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "@FIRST@"; }`},
		{"rev of a branch", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "@SIDE@"; }`},
		{"branch", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "side"; }`},
		{"tag", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "v1"; }`},
		{"bookmark", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "mark"; }`},
		{"tip", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "tip"; }`},
		{"short rev", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = builtins.substring 0 12 "@FIRST@"; }`},
		{"number of a commit", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "0"; }`},
		{"rev of a changed tree", `builtins.fetchMercurial { url = "file://@ROOT@/modified"; rev = "default"; }`},
		{"modified", `builtins.fetchMercurial "file://@ROOT@/modified"`},
		{"added", `builtins.fetchMercurial "file://@ROOT@/added"`},
		{"removed", `builtins.fetchMercurial "file://@ROOT@/removed"`},
		{"deleted", `builtins.fetchMercurial "file://@ROOT@/deleted"`},
		{"untracked", `builtins.fetchMercurial "file://@ROOT@/untracked"`},
		{"modified on a branch", `builtins.fetchMercurial "file://@ROOT@/onside"`},

		{"fetchTree", `builtins.fetchTree { type = "hg"; url = "file://@ROOT@/repo"; }`},
		{"fetchTree rev", `builtins.fetchTree { type = "hg"; url = "file://@ROOT@/repo"; rev = "@SIDE@"; }`},
		{"fetchTree ref", `builtins.fetchTree { type = "hg"; url = "file://@ROOT@/repo"; ref = "side"; }`},
		{"fetchTree modified", `builtins.fetchTree { type = "hg"; url = "file://@ROOT@/modified"; }`},
		{"fetchTree URL", `builtins.fetchTree "hg+file://@ROOT@/repo?ref=side"`},
		{"fetchTree wrong revCount", `builtins.fetchTree { type = "hg"; url = "file://@ROOT@/repo"; revCount = 9; }`},
		{"fetchTree submodules", `builtins.fetchTree { type = "hg"; url = "file://@ROOT@/repo"; submodules = true; }`},

		{"no url", `builtins.fetchMercurial { rev = "tip"; }`},
		{"unknown attribute", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; ref = "side"; }`},
		{"bad ref", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "--config=x"; }`},
		{"no such ref", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "nope"; }`},
		{"no such rev", `builtins.fetchMercurial { url = "file://@ROOT@/repo"; rev = "0123456789012345678901234567890123456789"; }`},
		{"empty repository", `builtins.fetchMercurial "file://@ROOT@/empty"`},
		{"not a repository", `builtins.fetchMercurial "file://@ROOT@/nothg"`},
		{"no such directory", `builtins.fetchMercurial "file://@ROOT@/missing"`},
	})
}
