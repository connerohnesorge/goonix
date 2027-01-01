// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package ladder_test

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/parser"
	"github.com/connerohnesorge/goonix/internal/store"
)

// nixLangHash is the hash of tests/functional/lang at oracle.NixCommit.
const nixLangHash = "sha256:1fp9adma8nf80pzbphmdz4kxdggbzy7asmkikpa7ykdbzgkdsjnj"

// TestNixLanguageSuite runs the language tests of the pinned Nix the way its
// tests/functional/lang.sh does, and compares what is printed and why an
// expression is refused. testdata/parity/lang-exceptions.txt lists the cases
// that differ, each with its reason, and only shrinks.
func TestNixLanguageSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("downloads the language tests of Nix")
	}
	root := ladderRoot(t)
	exceptions := readLangExceptions(t, filepath.Join(root, "testdata", "parity", "lang-exceptions.txt"))
	suite := fetchNixLangTests(t, root)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(suite); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("TEST_VAR", "foo")
	t.Setenv("HOME", "/fake-home")

	files, err := filepath.Glob("lang/*.nix")
	if err != nil {
		t.Fatal(err)
	}
	ran := map[string]bool{}
	for _, file := range files {
		c := langCase{t: t, name: strings.TrimSuffix(filepath.Base(file), ".nix"), pwd: suite}
		var diff string
		switch {
		case strings.HasPrefix(c.name, "parse-okay-"):
			diff = c.parseOkay()
		case strings.HasPrefix(c.name, "parse-fail-"):
			diff = c.parseFail()
		case strings.HasPrefix(c.name, "eval-okay-"):
			if c.has("exp-disabled") {
				continue
			}
			diff = c.evalOkay()
		case strings.HasPrefix(c.name, "eval-fail-"):
			diff = c.evalFail()
		default:
			continue // a file that a test imports
		}
		ran[c.name] = true
		reason, listed := exceptions[c.name]
		switch {
		case diff != "" && !listed:
			t.Errorf("%s: %s", c.name, diff)
		case diff == "" && listed:
			t.Errorf("%s passes now: remove it from lang-exceptions.txt (%s)", c.name, reason)
		}
	}
	for name := range exceptions {
		if !ran[name] {
			t.Errorf("lang-exceptions.txt lists %s, which is not a test", name)
		}
	}
	if !t.Failed() {
		t.Logf("%d of %d cases match, %d are listed as exceptions", len(ran)-len(exceptions), len(ran), len(exceptions))
	}
}

func readLangExceptions(t *testing.T, path string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, reason, ok := strings.Cut(line, " ")
		if !ok {
			t.Fatalf("lang-exceptions.txt: %q has no reason", line)
		}
		out[name] = strings.TrimSpace(reason)
	}
	return out
}

// langCase is one test of the suite. Its methods return what differs.
type langCase struct {
	t    *testing.T
	name string
	pwd  string
}

func (c langCase) file(ext string) string { return "lang/" + c.name + "." + ext }

func (c langCase) has(ext string) bool {
	_, err := os.Stat(c.file(ext))
	return err == nil
}

// want reads an expected output. As in lang.sh, a missing file stands for no
// output.
func (c langCase) want(ext string) string {
	b, err := os.ReadFile(c.file(ext))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		c.t.Fatal(err)
	}
	return string(b)
}

func (c langCase) parse() (string, error) {
	src, err := os.ReadFile(c.file("nix"))
	if err != nil {
		c.t.Fatal(err)
	}
	expr, err := parser.ParseString(string(src))
	if err != nil {
		return "", err
	}
	if err := eval.NewEvaluator().CheckVars(expr); err != nil {
		return "", err
	}
	return parser.Print(expr) + "\n", nil
}

func (c langCase) parseOkay() string {
	got, err := c.parse()
	if err != nil {
		return err.Error()
	}
	return c.diff("output", c.want("exp"), got)
}

func (c langCase) parseFail() string {
	got, err := c.parse()
	if err == nil {
		return "accepted: " + got
	}
	// The position comes last, before the lines of the source.
	places := regexp.MustCompile(`(?m)^ +at «stdin»:(\d+:\d+):$`).FindAllStringSubmatch(c.want("err.exp"), -1)
	if places == nil {
		c.t.Fatalf("%s has no position", c.file("err.exp"))
	}
	if want := "«string»:" + places[len(places)-1][1] + ": "; !strings.HasPrefix(err.Error(), want) {
		return fmt.Sprintf("position\nnix    %s\ngoonix %s", want, err)
	}
	return c.diffError(err)
}

func (c langCase) evalOkay() string {
	var got string
	stderr := c.captureStderr(func() {
		var err error
		if got, err = c.eval(c.has("exp.xml")); err != nil {
			got = "error: " + err.Error()
		}
	})
	if c.has("exp.xml") {
		return c.diff("output", c.want("exp.xml"), got)
	}
	if d := c.diff("output", c.want("exp"), got); d != "" {
		return d
	}
	return c.diff("stderr", c.want("err.exp"), stderr)
}

func (c langCase) evalFail() string {
	var got string
	var err error
	c.captureStderr(func() { got, err = c.eval(false) })
	if err == nil {
		return "accepted: " + got
	}
	return c.diffError(err)
}

func (c langCase) diff(what, want, got string) string {
	// The tests give Nix their expressions on its standard input.
	got = strings.NewReplacer(c.pwd, "/pwd", "«string»", "«stdin»").Replace(got)
	if got != want {
		return fmt.Sprintf("%s\nnix    %q\ngoonix %q", what, want, got)
	}
	return ""
}

var (
	errorHead = regexp.MustCompile(`(?m)^ *error: `)
	// A position with the lines of the source, a further trace, or a hint ends
	// the message.
	errorTail = regexp.MustCompile(`(?m)\n +(at (/pwd/|«)|… )|\n\n|\n +Did you mean `)
	errorPos  = regexp.MustCompile(`^[^ ]*:\d+:\d+: `)
)

// diffError compares the message of an error. The trace that Nix prints
// around it is not compared, as goonix prints only what comes from
// builtins.addErrorContext.
func (c langCase) diffError(err error) string {
	want := c.want("err.exp")
	heads := errorHead.FindAllStringIndex(want, -1)
	if heads == nil {
		c.t.Fatalf("%s has no error message", c.file("err.exp"))
	}
	want = want[heads[len(heads)-1][1]:]
	if tail := errorTail.FindStringIndex(want); tail != nil {
		want = want[:tail[0]]
	}
	got, _, _ := strings.Cut(errorPos.ReplaceAllString(err.Error(), ""), "\n… ")
	return c.diff("error", strings.TrimSpace(want), strings.TrimSpace(got))
}

// eval evaluates the test's file with its flags and prints the result.
func (c langCase) eval(xml bool) (string, error) {
	ev := eval.NewEvaluator().WithExperimental("flakes")
	flags := strings.Fields(strings.SplitN(c.want("flags"), "#", 2)[0])
	abs, err := filepath.Abs(c.file("nix"))
	if err != nil {
		c.t.Fatal(err)
	}
	src, args, attr := "import "+parser.QuoteString(abs), "", ""
	var search []string
	for i := 0; i < len(flags); i++ {
		next := func(n int) string {
			i += n
			return flags[i]
		}
		switch flags[i] {
		case "--eval", "--strict", "--no-show-trace":
		case "--max-call-depth":
			n, err := strconv.Atoi(next(1))
			if err != nil {
				c.t.Fatal(err)
			}
			ev.MaxCallDepth = n
		case "-I":
			search = append(search, next(1))
		case "--extra-experimental-features":
			ev = ev.WithExperimental(next(1))
		case "--arg":
			name := next(1)
			args += name + " = " + next(1) + "; "
		case "--argstr":
			name := next(1)
			args += name + " = " + parser.QuoteString(next(1)) + "; "
		case "-A":
			attr = next(1)
		default:
			c.t.Fatalf("%s: unknown flag %s", c.file("flags"), flags[i])
		}
	}
	ev.NixPath = eval.ParseNixPath(strings.Join(append(search, "lang/dir3", "lang/dir4"), ":"))
	if args != "" {
		src = "(" + src + ") { " + args + "}"
	}
	if attr != "" {
		src = "(" + src + ")." + attr
	}
	if xml {
		src = "builtins.toXML (" + src + ")"
	}
	expr, err := parser.ParseString(src)
	if err != nil {
		c.t.Fatal(err)
	}
	v, err := ev.Eval(expr)
	if err != nil {
		return "", err
	}
	if xml {
		return v.Text(), nil
	}
	if err := ev.ForceDeep(v); err != nil {
		return "", err
	}
	s, err := ev.PrintValue(v)
	return s + "\n", err
}

// captureStderr returns what f writes to standard error, where builtins.trace
// and warnings go.
func (c langCase) captureStderr(f func()) string {
	tmp, err := os.CreateTemp(c.t.TempDir(), "stderr")
	if err != nil {
		c.t.Fatal(err)
	}
	defer tmp.Close()
	old := os.Stderr
	os.Stderr = tmp
	defer func() { os.Stderr = old }()
	f()
	b, err := os.ReadFile(tmp.Name())
	if err != nil {
		c.t.Fatal(err)
	}
	return string(b)
}

// fetchNixLangTests downloads the language tests once, to a directory that Git
// ignores: they are under the LGPL and goonix is not. It returns the directory
// that holds lang.
func fetchNixLangTests(t *testing.T, root string) string {
	t.Helper()
	dir := filepath.Join(root, "testdata", "nix-lang", oracle.NixCommit)
	lang := filepath.Join(dir, "lang")
	if _, err := os.Stat(lang); err != nil {
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			t.Fatal(err)
		}
		tmp, err := os.MkdirTemp(filepath.Dir(dir), "tmp-")
		if err != nil {
			t.Fatal(err)
		}
		defer os.RemoveAll(tmp)
		for try := 1; ; try++ {
			err := downloadNixLangTests(filepath.Join(tmp, "lang"))
			if err == nil {
				break
			}
			if try == 3 {
				t.Fatal(err)
			}
			t.Logf("trying again: %v", err)
			if err := os.RemoveAll(filepath.Join(tmp, "lang")); err != nil {
				t.Fatal(err)
			}
		}
		checkNixLangHash(t, filepath.Join(tmp, "lang"))
		if err := os.Rename(tmp, dir); err != nil {
			t.Fatal(err)
		}
	}
	checkNixLangHash(t, lang)
	return dir
}

func checkNixLangHash(t *testing.T, lang string) {
	t.Helper()
	got, err := store.RecursivePathHash(lang)
	if err != nil {
		t.Fatal(err)
	}
	if "sha256:"+got != nixLangHash {
		t.Fatalf("%s has the hash sha256:%s, want %s", lang, got, nixLangHash)
	}
}

func downloadNixLangTests(dest string) error {
	client := http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get("https://github.com/NixOS/nix/archive/" + oracle.NixCommit + ".tar.gz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading Nix %s: %s", oracle.NixCommit, resp.Status)
	}
	gz, err := gzip.NewReader(bufio.NewReader(resp.Body))
	if err != nil {
		return err
	}
	const prefix = "nix-" + oracle.NixCommit + "/tests/functional/lang/"
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name, ok := strings.CutPrefix(hdr.Name, prefix)
		if !ok {
			continue
		}
		if name != "" && !filepath.IsLocal(name) {
			return fmt.Errorf("unexpected file %q", hdr.Name)
		}
		target := filepath.Join(dest, name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o755)
		case tar.TypeSymlink:
			err = os.Symlink(hdr.Linkname, target)
		case tar.TypeReg:
			var b []byte
			if b, err = io.ReadAll(tr); err == nil {
				err = os.WriteFile(target, b, os.FileMode(hdr.Mode)&0o755)
			}
		}
		if err != nil {
			return err
		}
	}
}
