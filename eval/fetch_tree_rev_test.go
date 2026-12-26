// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/parser"
)

type roundTripper func(*http.Request) *http.Response

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

// TestForgeURLs checks the addresses that the inputs from forges are fetched
// from, which are the ones in github.cc of Nix 2.24.9, but for the archives of
// github.com: there goonix uses the address that Nix's one redirects to.
func TestForgeURLs(t *testing.T) {
	const (
		rev     = "0123456789abcdef0123456789abcdef01234567"
		missing = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	)
	// With an access token the addresses are other ones.
	t.Setenv("NIX_CONF_DIR", t.TempDir())
	t.Setenv("NIX_USER_CONF_FILES", "")
	t.Setenv("NIX_CONFIG", "")
	ball := tinyGzipTar(t)
	var asked []string
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = roundTripper(func(r *http.Request) *http.Response {
		asked = append(asked, r.URL.String())
		body, status := string(ball), http.StatusOK
		switch p := r.URL.String(); {
		case strings.Contains(p, missing):
			body, status = "missing", http.StatusNotFound
		case strings.Contains(p, "/commits/"):
			body = `{"sha":"` + rev + `"}`
		case strings.Contains(p, "/commits?"):
			body = `[{"id":"` + rev + `"}]`
		case strings.HasSuffix(p, "/HEAD"):
			body = "ref: refs/heads/main\n"
		case strings.HasSuffix(p, "/info/refs"):
			body = missing + "\trefs/heads/other\n" + rev + "\trefs/heads/main\n"
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
	})
	for _, c := range []struct {
		ref  string
		urls []string
	}{
		{"github:o/r", []string{"https://api.github.com/repos/o/r/commits/HEAD", "https://codeload.github.com/o/r/tar.gz/" + rev}},
		{"github:o/r/a/b", []string{"https://api.github.com/repos/o/r/commits/a/b", "https://codeload.github.com/o/r/tar.gz/" + rev}},
		{"github:o/r/" + rev, []string{"https://codeload.github.com/o/r/tar.gz/" + rev}},
		{"github:o/r?host=git.example.org", []string{
			"https://git.example.org/api/v3/repos/o/r/commits/HEAD", "https://git.example.org/api/v3/repos/o/r/tarball/" + rev}},
		{"gitlab:o/r/v1", []string{
			"https://gitlab.com/api/v4/projects/o%2Fr/repository/commits?ref_name=v1",
			"https://gitlab.com/api/v4/projects/o%2Fr/repository/archive.tar.gz?sha=" + rev}},
		{"gitlab:o/r/" + rev + "?host=git.example.org", []string{
			"https://git.example.org/api/v4/projects/o%2Fr/repository/archive.tar.gz?sha=" + rev}},
		{"sourcehut:~o/r?host=git.example.org", []string{
			"https://git.example.org/~o/r/HEAD", "https://git.example.org/~o/r/info/refs", "https://git.example.org/~o/r/archive/" + rev + ".tar.gz"}},
	} {
		asked = nil
		ev := NewEvaluator().WithEffects(ChrootIOEffects{PhysRoot: t.TempDir()}).WithExperimental("flakes")
		got, err := builtinFetchTree(ev, parser.Pos{}, []*Value{Str(c.ref, parser.Pos{})})
		if err != nil {
			t.Fatalf("%s: %v", c.ref, err)
		}
		assertRev(t, ev, got, rev)
		if !slices.Equal(asked, c.urls) {
			t.Errorf("%s\ngot  %q\nwant %q", c.ref, asked, c.urls)
		}
	}
	ev := NewEvaluator().WithEffects(ChrootIOEffects{PhysRoot: t.TempDir()}).WithExperimental("flakes")
	_, err := builtinFetchTree(ev, parser.Pos{}, []*Value{Str("gitlab:o/r/"+missing, parser.Pos{})})
	if err == nil || !strings.Contains(err.Error(), "HTTP error 404") {
		t.Fatalf("missing gitlab rev: %v", err)
	}
}

func assertRev(t *testing.T, ev *Evaluator, v *Value, rev string) {
	t.Helper()
	fv, err := ev.ForceValue(v)
	if err != nil {
		t.Fatal(err)
	}
	revV := fv.Attrs.Binds[ev.Intern.Intern("rev")]
	shortV := fv.Attrs.Binds[ev.Intern.Intern("shortRev")]
	if revV == nil || shortV == nil {
		t.Fatalf("missing rev/shortRev in %#v", fv)
	}
	if revV.Value.String != rev || shortV.Value.String != rev[:7] {
		t.Fatalf("rev=%q short=%q", revV.Value.String, shortV.Value.String)
	}
}

func tinyGzipTar(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	body := []byte("hi\n")
	hdr := &tar.Header{
		Name:    "src/hello",
		Mode:    0o644,
		Size:    int64(len(body)),
		ModTime: time.Unix(0, 0),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
