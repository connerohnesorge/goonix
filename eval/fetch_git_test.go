// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// gitFixture runs git in a directory under root with a fixed identity and
// date, so that every run makes the same commits.
type gitFixture struct {
	t    *testing.T
	root string
}

func (g gitFixture) git(dir string, args ...string) string {
	g.t.Helper()
	cmd := exec.Command("git", append([]string{
		"-c", "protocol.file.allow=always", "-c", "init.defaultBranch=master",
		"-c", "commit.gpgsign=false", "-c", "core.autocrlf=false", "-c", "advice.detachedHead=false",
	}, args...)...)
	cmd.Dir = filepath.Join(g.root, dir)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_AUTHOR_DATE=1700000000 +0100",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t", "GIT_COMMITTER_DATE=1700000001 +0100")
	out, err := cmd.CombinedOutput()
	if err != nil {
		g.t.Fatalf("git %s: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (g gitFixture) write(path, body string) {
	g.t.Helper()
	path = filepath.Join(g.root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		g.t.Fatal(err)
	}
	mode := os.FileMode(0o644)
	if strings.HasPrefix(body, "#!") {
		mode = 0o755
	}
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		g.t.Fatal(err)
	}
}

// makeRepos makes the repositories the cases fetch and returns the revisions
// the cases name.
func (g gitFixture) makeRepos() map[string]string {
	g.t.Helper()
	revs := map[string]string{}
	symlink := func(target, path string) {
		g.t.Helper()
		if err := os.Symlink(target, filepath.Join(g.root, path)); err != nil {
			g.t.Fatal(err)
		}
	}
	mkdir := func(path string) {
		g.t.Helper()
		if err := os.MkdirAll(filepath.Join(g.root, path), 0o755); err != nil {
			g.t.Fatal(err)
		}
	}

	// A tree that git checks out changed (line ends, $Id$), archives changed
	// ($Format$) and archives in part (export-ignore).
	mkdir("repo")
	g.git("repo", "init", "-q")
	g.write("repo/.gitattributes", strings.Join([]string{
		"*.crlf text eol=crlf", "*.id ident", "*.subst export-subst",
		"ignored export-ignore", "docs export-ignore", "*.valued export-ignore=yes",
		"/deep/x/** export-ignore", "onlydir/ export-ignore", "un* export-ignore", "unset -export-ignore", "",
	}, "\n"))
	g.write("repo/a", "one\n")
	g.write("repo/run", "#!/bin/sh\n")
	symlink("a", "repo/link")
	symlink("/no/such/file", "repo/dangling")
	g.write("repo/lines.crlf", "one\ntwo\n")
	g.write("repo/my.id", "$Id$\n")
	g.write("repo/my.subst", "$Format:%H$\n")
	g.write("repo/ignored", "ignored\n")
	g.write("repo/sub/ignored", "ignored too\n")
	g.write("repo/docs/manual", "manual\n")
	g.write("repo/v.valued", "kept\n")
	g.write("repo/deep/x/y/z", "gone\n")
	g.write("repo/onlydir/f", "f\n")
	g.write("repo/unwanted", "gone\n")
	g.write("repo/unset", "kept\n")
	g.write("repo/with space/ünï\tcode", "name\n")
	g.git("repo", "add", ".")
	g.git("repo", "commit", "-q", "-m", "one")
	revs["@FIRST@"] = g.git("repo", "rev-parse", "HEAD")
	g.git("repo", "tag", "v1")
	g.write("repo/a", "two\n")
	g.git("repo", "commit", "-q", "-am", "two")
	g.git("repo", "tag", "-a", "-m", "annotated", "v2")
	revs["@TAGOBJ@"] = g.git("repo", "rev-parse", "v2")
	revs["@HEAD@"] = g.git("repo", "rev-parse", "HEAD")
	g.git("repo", "checkout", "-q", "-b", "feature/x", "v1")
	g.write("repo/feature", "feature\n")
	g.git("repo", "add", "feature")
	g.git("repo", "commit", "-q", "-m", "feature")
	revs["@FEATURE@"] = g.git("repo", "rev-parse", "HEAD")
	g.git("repo", "checkout", "-q", "master")
	revs["@TREE@"] = g.git("repo", "rev-parse", "HEAD^{tree}")
	g.git("", "clone", "-q", "--bare", "repo", "bare.git")
	g.git("", "clone", "-q", "--bare", "repo", "sp ace#%.git")
	g.git("", "clone", "-q", "--bare", "--depth", "1", "file://"+g.root+"/repo", "shallow.git")
	g.git("", "clone", "-q", "--depth", "1", "file://"+g.root+"/repo", "shallow")
	g.git("", "clone", "-q", "--bare", "repo", "detached.git")
	g.git("detached.git", "update-ref", "--no-deref", "HEAD", "v1")
	g.git("", "clone", "-q", "repo", "detached")
	g.git("detached", "checkout", "-q", "v1")

	// Working trees with changes.
	for _, dir := range []string{"modified", "added", "intent", "deleted", "untracked", "staged", "mode"} {
		g.git("", "clone", "-q", "repo", dir)
	}
	g.write("modified/a", "changed\n")
	g.write("added/new/file", "new\n")
	g.git("added", "add", "new")
	g.write("intent/new", "new\n")
	g.git("intent", "add", "--intent-to-add", "new")
	if err := os.Remove(filepath.Join(g.root, "deleted", "run")); err != nil {
		g.t.Fatal(err)
	}
	g.write("untracked/new", "new\n")
	g.git("staged", "rm", "-q", "-r", "docs", "sub")
	g.write("staged/a", "staged\n")
	g.git("staged", "add", "a")
	if err := os.Chmod(filepath.Join(g.root, "mode", "a"), 0o755); err != nil {
		g.t.Fatal(err)
	}

	// Other attributes in the working tree, in the index and in the commit.
	mkdir("attributes")
	g.git("attributes", "init", "-q")
	for _, name := range []string{"commit", "index", "tree", "undone", "d/sub"} {
		g.write("attributes/"+name, name+"\n")
	}
	g.write("attributes/.gitattributes", "commit export-ignore\nundone export-ignore\n")
	g.git("attributes", "add", ".")
	g.git("attributes", "commit", "-q", "-m", "one")
	g.write("attributes/.gitattributes", "index export-ignore\n")
	g.git("attributes", "add", ".")
	g.write("attributes/.gitattributes", "tree export-ignore\nundone -export-ignore\n")
	g.write("attributes/d/.gitattributes", "sub export-ignore\n")

	// Things in a repository that change what Git does.
	g.git("", "clone", "-q", "repo", "filtered")
	g.write("filtered/.git/info/attributes", "a filter=evil\n")
	for _, kind := range []string{"clean", "smudge", "process"} {
		g.git("filtered", "config", "filter.evil."+kind, "touch "+filepath.Join(g.root, "filter-ran"))
	}
	g.git("filtered", "config", "filter.evil.required", "true")
	g.write("filtered/a", "TWO\n")
	g.git("", "clone", "-q", "repo", "replaced")
	g.git("replaced", "replace", "HEAD", "v1")
	g.git("", "clone", "-q", "repo", "info")
	g.write("info/.git/info/attributes", "a export-ignore\n")
	g.git("", "clone", "-q", "repo", "sparse")
	g.git("sparse", "sparse-checkout", "set", "deep")
	g.git("", "clone", "-q", "repo", "linkdir")
	if err := os.RemoveAll(filepath.Join(g.root, "linkdir", "docs")); err != nil {
		g.t.Fatal(err)
	}
	g.write("elsewhere/manual", "secret\n")
	symlink("../elsewhere", "linkdir/docs")

	mkdir("empty")
	g.git("empty", "init", "-q")
	mkdir("unborn")
	g.git("unborn", "init", "-q")
	g.write("unborn/a", "a\n")
	g.git("unborn", "add", "a")
	mkdir("notgit")

	// Submodules: one with a relative URL that has a submodule of its own.
	mkdir("inner")
	g.git("inner", "init", "-q")
	g.write("inner/i", "inner\n")
	g.git("inner", "add", ".")
	g.git("inner", "commit", "-q", "-m", "inner")
	mkdir("mod")
	g.git("mod", "init", "-q")
	g.write("mod/m", "mod\n")
	g.git("mod", "submodule", "add", "-q", "../inner", "nested")
	g.git("mod", "add", ".")
	g.git("mod", "commit", "-q", "-m", "mod")
	mkdir("super")
	g.git("super", "init", "-q")
	g.write("super/s", "super\n")
	g.git("super", "submodule", "add", "-q", "../mod", "libs/mod")
	g.git("super", "submodule", "update", "-q", "--init", "--recursive")
	g.git("super", "add", ".")
	g.git("super", "commit", "-q", "-m", "super")
	g.git("", "clone", "-q", "--bare", "super", "super.git")
	g.git("", "clone", "-q", "--recurse-submodules", "super", "superdirty")
	g.git("", "clone", "-q", "super", "samepath")
	g.git("samepath", "config", "-f", ".gitmodules", "submodule.a.path", "libs/mod")
	g.git("samepath", "config", "-f", ".gitmodules", "submodule.a.url", "../mod")
	g.git("samepath", "commit", "-q", "-am", "same path")
	g.git("", "clone", "-q", "--bare", "samepath", "samepath.git")
	g.write("superdirty/libs/mod/m", "changed\n")
	return revs
}

// TestFetchGitMatchesNix compares fetchGit and the git type of fetchTree with
// Nix 2.24.9 over local, bare, shallow and HTTP repositories, clean and
// changed working trees, submodules and wrong arguments.
func TestFetchGitMatchesNix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixtures have symbolic links and executable files")
	}
	g := gitFixture{t: t, root: t.TempDir()}
	names := g.makeRepos()
	names["@ROOT@"] = g.root

	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(&cgi.Handler{Path: gitPath, Args: []string{"http-backend"}, Env: []string{
		"GIT_PROJECT_ROOT=" + g.root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1",
	}})
	defer srv.Close()
	names["@HTTP@"] = srv.URL

	cases := []fetchCase{
		// The URL alone.
		{"string", `builtins.fetchGit "file://@ROOT@/bare.git"`},
		{"string without a scheme", `builtins.fetchGit "@ROOT@/bare.git"`},
		{"path", `builtins.fetchGit @ROOT@/bare.git`},
		{"HEAD over HTTP", `builtins.fetchGit "@HTTP@/bare.git"`},
		{"escaped URL", `builtins.fetchGit "file://@ROOT@/sp%20ace%23%25.git"`},

		// Which commit.
		{"branch", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = "feature/x"; }`},
		{"full branch name", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = "refs/heads/feature/x"; }`},
		{"tag", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = "refs/tags/v1"; }`},
		{"annotated tag", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = "refs/tags/v2"; }`},
		{"ref HEAD", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = "HEAD"; }`},
		{"short tag name", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = "v1"; }`},
		{"rev", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; rev = "@FIRST@"; }`},
		{"rev over HTTP", `builtins.fetchGit { url = "@HTTP@/bare.git"; rev = "@FEATURE@"; }`},
		{"rev of another branch", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; rev = "@FEATURE@"; ref = "master"; }`},
		{"rev and allRefs", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; rev = "@FEATURE@"; allRefs = true; }`},
		{"allRefs", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; allRefs = true; }`},
		{"rev in upper case", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; rev = builtins.replaceStrings [ "a" "b" "c" "d" "e" "f" ] [ "A" "B" "C" "D" "E" "F" ] "@FIRST@"; }`},
		{"no such rev", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; rev = "0123456789012345678901234567890123456789"; }`},
		{"no such ref", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = "nope"; }`},
		{"bad rev", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; rev = "abc"; }`},
		{"bad ref", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = "a..b"; }`},
		{"empty ref", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = ""; }`},
		{"option as a ref", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = "--upload-pack=touch"; }`},
		{"option as a URL", `builtins.fetchGit "--upload-pack=touch"`},

		// Options.
		{"name", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; name = "my-source"; }`},
		{"bad name", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; name = "a/b"; }`},
		{"no exportIgnore", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; exportIgnore = false; }`},
		{"shallow", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; shallow = true; }`},
		{"shallow rev", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; shallow = true; rev = "@HEAD@"; }`},
		{"shallow repository", `builtins.fetchGit { url = "file://@ROOT@/shallow"; ref = "master"; }`},
		{"shallow repository allowed", `builtins.fetchGit { url = "file://@ROOT@/shallow"; ref = "master"; shallow = true; }`},
		{"shallow working tree", `builtins.fetchGit "file://@ROOT@/shallow"`},
		{"shallow bare repository", `builtins.fetchGit { url = "file://@ROOT@/shallow.git"; }`},
		{"narHash", `let r = builtins.fetchGit "file://@ROOT@/bare.git"; in builtins.fetchGit { url = "file://@ROOT@/bare.git"; inherit (r) narHash rev; }`},
		{"wrong narHash", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; narHash = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="; }`},
		{"wrong lastModified", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; lastModified = 1; }`},
		{"wrong revCount", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; revCount = 7; }`},

		// Working trees.
		{"working tree", `builtins.fetchGit "file://@ROOT@/repo"`},
		{"working tree as a path", `builtins.fetchGit @ROOT@/repo`},
		{"working tree and ref", `builtins.fetchGit { url = "file://@ROOT@/modified"; ref = "master"; }`},
		{"working tree and rev", `builtins.fetchGit { url = "file://@ROOT@/modified"; rev = "@FIRST@"; }`},
		{"working tree and HEAD", `builtins.fetchGit { url = "file://@ROOT@/modified"; ref = "HEAD"; }`},
		{"working tree, ref of a tag", `builtins.fetchGit { url = "file://@ROOT@/repo"; ref = "v2"; }`},
		{"working tree, rev of a tag", `builtins.fetchGit { url = "file://@ROOT@/repo"; rev = "@TAGOBJ@"; }`},
		{"working tree, rev of a tree", `builtins.fetchGit { url = "file://@ROOT@/repo"; rev = "@TREE@"; }`},
		{"working tree, no such rev", `builtins.fetchGit { url = "file://@ROOT@/repo"; rev = "0123456789012345678901234567890123456789"; }`},
		{"working tree, no such ref", `builtins.fetchGit { url = "file://@ROOT@/repo"; ref = "nope"; }`},
		{"attributes of a working tree", `builtins.fetchGit "file://@ROOT@/attributes"`},
		{"attributes and HEAD", `builtins.fetchGit { url = "file://@ROOT@/attributes"; ref = "HEAD"; }`},
		{"detached", `builtins.fetchGit "file://@ROOT@/detached"`},
		{"modified", `builtins.fetchGit "file://@ROOT@/modified"`},
		{"added", `builtins.fetchGit "file://@ROOT@/added"`},
		{"intent to add", `builtins.fetchGit "file://@ROOT@/intent"`},
		{"deleted", `builtins.fetchGit "file://@ROOT@/deleted"`},
		{"untracked", `builtins.fetchGit "file://@ROOT@/untracked"`},
		{"staged", `builtins.fetchGit "file://@ROOT@/staged"`},
		{"mode", `builtins.fetchGit "file://@ROOT@/mode"`},
		{"modified without exportIgnore", `builtins.fetchGit { url = "file://@ROOT@/modified"; exportIgnore = false; }`},
		{"filter program", `builtins.fetchGit "file://@ROOT@/filtered"`},
		{"replaced commit", `builtins.fetchGit { url = "file://@ROOT@/replaced"; rev = "@HEAD@"; }`},
		{"replaced commit and ref", `builtins.fetchGit { url = "file://@ROOT@/replaced"; ref = "HEAD"; }`},
		{"info/attributes", `builtins.fetchGit "file://@ROOT@/info"`},
		{"info/attributes and ref", `builtins.fetchGit { url = "file://@ROOT@/info"; ref = "HEAD"; }`},
		{"sparse checkout", `builtins.fetchGit "file://@ROOT@/sparse"`},
		{"directory replaced by a link", `builtins.fetchGit { url = "file://@ROOT@/linkdir"; exportIgnore = false; }`},
		{"detached bare repository", `builtins.fetchGit "file://@ROOT@/detached.git"`},
		{"empty repository", `builtins.fetchGit "file://@ROOT@/empty"`},
		{"no commits yet", `builtins.fetchGit "file://@ROOT@/unborn"`},
		{"not a repository", `builtins.fetchGit "file://@ROOT@/notgit"`},
		{"no such directory", `builtins.fetchGit "file://@ROOT@/missing"`},

		// Submodules.
		{"without submodules", `builtins.fetchGit "file://@ROOT@/super.git"`},
		{"submodules", `builtins.fetchGit { url = "@HTTP@/super.git"; submodules = true; }`},
		{"two submodules with one path", `builtins.fetchGit { url = "@HTTP@/samepath.git"; submodules = true; }`},
		{"working tree without submodules", `builtins.fetchGit "file://@ROOT@/super"`},
		{"working tree and submodules", `builtins.fetchGit { url = "file://@ROOT@/super"; submodules = true; }`},
		{"changed submodule", `builtins.fetchGit { url = "file://@ROOT@/superdirty"; submodules = true; }`},
		{"changed submodule left out", `builtins.fetchGit { url = "file://@ROOT@/superdirty"; }`},
		{"submodules and exportIgnore", `builtins.fetchGit { url = "file://@ROOT@/super.git"; submodules = true; exportIgnore = true; }`},

		// fetchTree.
		{"fetchTree", `builtins.fetchTree { type = "git"; url = "file://@ROOT@/bare.git"; }`},
		{"fetchTree not shallow", `builtins.fetchTree { type = "git"; url = "file://@ROOT@/bare.git"; shallow = false; ref = "feature/x"; }`},
		{"fetchTree rev", `builtins.fetchTree { type = "git"; url = "file://@ROOT@/bare.git"; rev = "@FIRST@"; }`},
		{"fetchTree working tree", `builtins.fetchTree { type = "git"; url = "file://@ROOT@/repo"; }`},
		{"fetchTree modified", `builtins.fetchTree { type = "git"; url = "file://@ROOT@/modified"; }`},
		{"fetchTree submodules", `builtins.fetchTree { type = "git"; url = "@HTTP@/super.git"; submodules = true; }`},
		{"fetchTree URL with submodules", `builtins.fetchTree "git+@HTTP@/super.git?submodules=1"`},
		{"working tree, submodules of a rev", `builtins.fetchGit { url = "file://@ROOT@/super"; ref = "HEAD"; submodules = true; }`},
		{"fetchTree exportIgnore", `builtins.fetchTree { type = "git"; url = "file://@ROOT@/bare.git"; exportIgnore = true; }`},
		{"fetchTree name", `builtins.fetchTree { type = "git"; url = "file://@ROOT@/bare.git"; name = "x"; }`},
		{"fetchTree wrong narHash", `builtins.fetchTree { type = "git"; url = "file://@ROOT@/bare.git"; rev = "@FIRST@"; narHash = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="; }`},
		{"fetchTree URL", `builtins.fetchTree "git+file://@ROOT@/bare.git"`},
		{"fetchTree URL wrong narHash", `builtins.fetchTree "git+file://@ROOT@/bare.git?narHash=sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="`},
		{"fetchTree URL with a ref", `builtins.fetchTree "git+file://@ROOT@/bare.git?ref=feature/x"`},
		{"fetchTree URL shallow", `builtins.fetchTree "git+file://@ROOT@/bare.git?shallow=1"`},
		{"fetchTree URL over HTTP", `builtins.fetchTree "git+@HTTP@/bare.git?rev=@FIRST@"`},

		// Wrong arguments.
		{"no url", `builtins.fetchGit { }`},
		{"type given", `builtins.fetchGit { type = "git"; url = "file://@ROOT@/bare.git"; }`},
		{"unknown attribute", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; leaveDotGit = true; }`},
		{"attribute of a wrong type", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = [ ]; }`},
		{"string for a Boolean", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; submodules = "yes"; }`},
		{"number for a string", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; ref = 1; }`},
		{"list", `builtins.fetchGit [ ]`},
		{"verifyCommit", `builtins.fetchGit { url = "file://@ROOT@/bare.git"; verifyCommit = true; }`},
		{"bad URL", `builtins.fetchGit "http://a b"`},
		{"fetchTree no type", `builtins.fetchTree { url = "file://@ROOT@/bare.git"; }`},
	}
	runFetchCases(t, "git.json", names, cases)
	if _, err := os.Stat(filepath.Join(g.root, "filter-ran")); err == nil {
		t.Error("fetchGit ran a program that the configuration of a repository names")
	}
}
