// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

type archiveEntry struct {
	name, body, link string
	typ              byte
	mode             int64
	time             int64
}

func tarOf(t *testing.T, entries ...archiveEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Typeflag: e.typ, Linkname: e.link, Mode: e.mode, ModTime: time.Unix(e.time, 0)}
		if hdr.Typeflag == 0 {
			hdr.Typeflag = tar.TypeReg
		}
		if hdr.Mode == 0 {
			hdr.Mode = 0o644
		}
		if hdr.Typeflag == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		if hdr.Typeflag == tar.TypeXGlobalHeader {
			hdr = &tar.Header{Typeflag: tar.TypeXGlobalHeader, PAXRecords: map[string]string{"comment": e.body}}
		}
		if err := w.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := w.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// bzip2Tar is a tar with the one file src/a, compressed with bzip2, which the
// standard library cannot write. It was made with
//
//	tar --sort=name --mtime=@1700000000 --owner=0 --group=0 --numeric-owner -cj src
const bzip2Tar = "QlpoOTFBWSZTWXpv+8EAAJH7gMmQAAFAAP+AAAxoAB4ABAggAHUJURsoxMgPQgJKE00xDIaDJi0ZUmPSAlBJCNa1hMIm1GmghDBbN1PBpYzQcSHgHjKAxAfkd1dohvwVJqokWlEhkMc8YFsXODkufPwOMERIPxdyRThQkHpv+8E="

// TestFetchURLMatchesNix compares fetchurl, fetchTarball and the file and
// tarball types of fetchTree with Nix 2.24.9.
func TestFetchURLMatchesNix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixtures have symbolic links and executable files")
	}
	root := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	src := tarOf(t,
		archiveEntry{typ: tar.TypeXGlobalHeader, body: "0123456789012345678901234567890123456789"},
		archiveEntry{name: "src/", typ: tar.TypeDir, mode: 0o755, time: 1600000000},
		archiveEntry{name: "src/a", body: "a\n", time: 1600000005},
		archiveEntry{name: "src/run", body: "#!/bin/sh\n", mode: 0o755, time: 1600000001},
		archiveEntry{name: "src/group", body: "g\n", mode: 0o654},
		archiveEntry{name: "src/empty/", typ: tar.TypeDir, mode: 0o500},
		archiveEntry{name: "src/link", typ: tar.TypeSymlink, link: "a", mode: 0o777},
		archiveEntry{name: "src/hard", typ: tar.TypeLink, link: "src/run"},
		archiveEntry{name: "src/deep/er/file", body: "no entries for its directories\n"},
	)
	write("src.tar", src)
	write("src.dat", src)
	compress := func(name string, open func(*bytes.Buffer) (interface {
		Write([]byte) (int, error)
		Close() error
	}, error)) {
		t.Helper()
		var buf bytes.Buffer
		w, err := open(&buf)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(src); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		write(name, buf.Bytes())
	}
	type writer = interface {
		Write([]byte) (int, error)
		Close() error
	}
	compress("src.tar.gz", func(b *bytes.Buffer) (writer, error) { return gzip.NewWriter(b), nil })
	compress("src.tar.xz", func(b *bytes.Buffer) (writer, error) { return xz.NewWriter(b) })
	compress("src.tar.zst", func(b *bytes.Buffer) (writer, error) { return zstd.NewWriter(b) })
	bz, err := base64.StdEncoding.DecodeString(bzip2Tar)
	if err != nil {
		t.Fatal(err)
	}
	write("src.tar.bz2", bz)

	write("flat.tar", tarOf(t, archiveEntry{name: "a", body: "a\n"}, archiveEntry{name: "b", body: "b\n"}))
	write("onefile.tar", tarOf(t, archiveEntry{name: "a", body: "a\n"}))
	write("dot.tar", tarOf(t, archiveEntry{name: "./", typ: tar.TypeDir}, archiveEntry{name: "./src/a", body: "a\n"}))
	write("nested.tar", tarOf(t, archiveEntry{name: "x/y/a", body: "a\n"}))
	write("up.tar", tarOf(t, archiveEntry{name: "src/a", body: "a\n"}, archiveEntry{name: "../../up", body: "up\n"}, archiveEntry{name: "/abs", body: "abs\n"}))
	write("twice.tar", tarOf(t, archiveEntry{name: "s/a", body: "first\n"}, archiveEntry{name: "s/a", body: "second\n"}))
	write("fifo.tar", tarOf(t, archiveEntry{name: "s/a", body: "a\n"}, archiveEntry{name: "s/fifo", typ: tar.TypeFifo}))
	write("nolink.tar", tarOf(t, archiveEntry{name: "s/a", body: "a\n"}, archiveEntry{name: "s/h", typ: tar.TypeLink, link: "s/none"}))
	write("hardsym.tar", tarOf(t, archiveEntry{name: "s/l", typ: tar.TypeSymlink, link: "x"}, archiveEntry{name: "s/h", typ: tar.TypeLink, link: "s/l"}))
	write("replaced.tar", tarOf(t, archiveEntry{name: "s/a", body: "a\n"}, archiveEntry{name: "s/a", typ: tar.TypeSymlink, link: "b"}, archiveEntry{name: "s/b", body: "b\n"}))
	write("empty.tar", tarOf(t))
	write("nothing.tar", nil)
	write("cut.tar.gz", func() []byte {
		b, _ := os.ReadFile(filepath.Join(root, "src.tar.gz"))
		return b[:len(b)/2]
	}())
	write("cut.tar", src[:3000])
	write("text.tar", []byte(strings.Repeat("this is not an archive\n", 100)))
	write("file.txt", []byte("hello\n"))
	write("sp ace", []byte("space\n"))

	var zipped bytes.Buffer
	zw := zip.NewWriter(&zipped)
	for _, e := range []struct {
		name, body string
		mode       os.FileMode
	}{
		{"src/a", "a\n", 0o644}, {"src/run", "#!/bin/sh\n", 0o755}, {"src/link", "a", os.ModeSymlink | 0o777}, {"src/dir/", "", os.ModeDir | 0o755},
	} {
		hdr := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: time.Unix(1600000002, 0).UTC()}
		hdr.SetMode(e.mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	write("src.zip", zipped.Bytes())

	files := http.FileServer(http.Dir(root))
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/src.tar.gz", http.StatusFound)
		case "/query":
			_, _ = w.Write([]byte(r.URL.RawQuery))
		case "/forbidden":
			w.WriteHeader(http.StatusForbidden)
		case "/latest.tar.gz":
			w.Header().Set("Link", "<"+srv.URL+"/src.tar.gz?rev=0123456789012345678901234567890123456789&revCount=42&lastModified=1500000000>; rel=\"immutable\"")
			http.ServeFile(w, r, filepath.Join(root, "src.tar.gz"))
		case "/badlink.tar.gz":
			w.Header().Set("Link", "<git+"+srv.URL+"/repo>; rel=\"immutable\"")
			http.ServeFile(w, r, filepath.Join(root, "src.tar.gz"))
		default:
			files.ServeHTTP(w, r)
		}
	}))
	defer srv.Close()

	const (
		wrong = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="
		hello = "sha256-WJG1tSLV3whtD/CxEPvZ0hu0/HFjrzTQgoai6Eb2vgM="
	)
	var cases []fetchCase
	for _, name := range []string{
		"src.tar", "src.dat", "src.tar.gz", "src.tar.xz", "src.tar.zst", "src.tar.bz2", "src.zip", "flat.tar", "onefile.tar", "dot.tar",
		"nested.tar", "up.tar", "twice.tar", "fifo.tar", "nolink.tar", "hardsym.tar", "replaced.tar", "empty.tar", "nothing.tar",
		"cut.tar.gz", "cut.tar", "text.tar", "missing.tar",
	} {
		cases = append(cases, fetchCase{"fetchTarball " + name, `builtins.fetchTarball "file://@ROOT@/` + name + `"`})
	}
	cases = append(cases, []fetchCase{
		{"fetchTarball HTTP", `builtins.fetchTarball "@HTTP@/src.tar.gz"`},
		{"fetchTarball redirect", `builtins.fetchTarball "@HTTP@/redirect"`},
		{"fetchTarball name", `builtins.fetchTarball { url = "file://@ROOT@/src.tar"; name = "other"; }`},
		{"fetchTarball empty name", `builtins.fetchTarball { url = "file://@ROOT@/src.tar"; name = ""; }`},
		{"fetchTarball bad name", `builtins.fetchTarball { url = "file://@ROOT@/src.tar"; name = "a/b"; }`},
		{"fetchTarball wrong hash", `builtins.fetchTarball { url = "file://@ROOT@/src.tar"; sha256 = "` + wrong + `"; }`},
		{"fetchTarball empty hash", `builtins.fetchTarball { url = "file://@ROOT@/src.tar"; sha256 = ""; }`},
		{"fetchTarball bad hash", `builtins.fetchTarball { url = "file://@ROOT@/src.tar"; sha256 = "abc"; }`},
		{"fetchTarball no url", `builtins.fetchTarball { name = "x"; }`},
		{"fetchTarball unknown attribute", `builtins.fetchTarball { url = "file://@ROOT@/src.tar"; hash = ""; }`},
		{"fetchTarball 404", `builtins.fetchTarball "@HTTP@/missing.tar.gz"`},
		// The file is gone, so this only works if the hash is looked up first.
		{"fetchTarball known hash", `let have = builtins.fetchTarball { url = "file://@ROOT@/src.tar"; name = "have"; };
			narHash = (builtins.fetchTree { type = "tarball"; url = "file://@ROOT@/src.tar"; }).narHash;
			in builtins.seq have (builtins.fetchTarball { url = "file://@ROOT@/missing.tar"; name = "have"; sha256 = narHash; })`},

		{"fetchurl", `builtins.fetchurl "file://@ROOT@/file.txt"`},
		{"fetchurl HTTP", `builtins.fetchurl "@HTTP@/file.txt"`},
		{"fetchurl compressed file", `builtins.fetchurl "@HTTP@/src.tar.gz"`},
		{"fetchurl hash", `builtins.fetchurl { url = "file://@ROOT@/file.txt"; sha256 = "` + hello + `"; }`},
		{"fetchurl known hash", `builtins.seq (builtins.fetchurl { url = "file://@ROOT@/file.txt"; name = "known"; }) (builtins.fetchurl { url = "file://@ROOT@/missing"; name = "known"; sha256 = "` + hello + `"; })`},
		{"fetchurl wrong hash", `builtins.fetchurl { url = "file://@ROOT@/file.txt"; sha256 = "` + wrong + `"; }`},
		{"fetchurl empty hash", `builtins.fetchurl { url = "file://@ROOT@/file.txt"; sha256 = ""; }`},
		{"fetchurl query", `builtins.fetchurl "@HTTP@/query?a=b&c=d"`},
		{"fetchurl query and name", `builtins.fetchurl { url = "@HTTP@/query?a=b&c=%20d"; name = "query"; }`},
		{"fetchurl bad name", `builtins.fetchurl { url = "file://@ROOT@/file.txt"; name = "a/b"; }`},
		{"fetchurl escaped", `builtins.fetchurl "file://@ROOT@/sp%20ace"`},
		{"fetchurl escaped and name", `builtins.fetchurl { url = "file://@ROOT@/sp%20ace"; name = "space"; }`},
		{"fetchurl missing", `builtins.fetchurl "file://@ROOT@/missing"`},
		{"fetchurl 404", `builtins.fetchurl "@HTTP@/missing"`},
		{"fetchurl 403", `builtins.fetchurl "@HTTP@/forbidden"`},
		{"fetchurl scheme", `builtins.fetchurl "nope://x/y"`},
		{"fetchurl path", `builtins.fetchurl @ROOT@/file.txt`},
		{"fetchurl unknown attribute", `builtins.fetchurl { url = "file://@ROOT@/file.txt"; hash = ""; }`},
		{"fetchurl no url", `builtins.fetchurl { }`},
		{"fetchurl list", `builtins.fetchurl [ ]`},

		{"fetchTree tarball", `builtins.fetchTree { type = "tarball"; url = "file://@ROOT@/src.tar"; }`},
		{"fetchTree zip", `builtins.fetchTree { type = "tarball"; url = "file://@ROOT@/src.zip"; }`},
		{"fetchTree tarball URL", `builtins.fetchTree "@HTTP@/src.tar.gz"`},
		{"fetchTree tarball+ URL", `builtins.fetchTree "tarball+file://@ROOT@/src.tar.xz"`},
		{"fetchTree URL without an extension", `builtins.fetchTree "@HTTP@/redirect"`},
		{"fetchTree URL parameters", `builtins.fetchTree "@HTTP@/src.tar.gz?rev=0123456789012345678901234567890123456789&revCount=7&lastModified=5"`},
		{"fetchTree given metadata", `builtins.fetchTree { type = "tarball"; url = "file://@ROOT@/src.tar"; rev = "0123456789012345678901234567890123456789"; revCount = 7; lastModified = 5; }`},
		{"fetchTree immutable link", `builtins.fetchTree "@HTTP@/latest.tar.gz"`},
		{"fetchTree immutable link to a repository", `builtins.fetchTree "@HTTP@/badlink.tar.gz"`},
		{"fetchTarball immutable link", `builtins.fetchTarball "@HTTP@/latest.tar.gz"`},
		{"fetchTree tarball narHash", `let r = builtins.fetchTree { type = "tarball"; url = "file://@ROOT@/src.tar"; }; in builtins.fetchTree { type = "tarball"; url = "file://@ROOT@/missing.tar"; inherit (r) narHash; }`},
		{"fetchTree tarball wrong narHash", `builtins.fetchTree { type = "tarball"; url = "file://@ROOT@/src.tar"; narHash = "` + wrong + `"; }`},
		{"fetchTree tarball URL wrong narHash", `builtins.fetchTree "@HTTP@/src.tar.gz?narHash=` + wrong + `"`},
		{"fetchTree tarball bad narHash", `builtins.fetchTree { type = "tarball"; url = "file://@ROOT@/src.tar"; narHash = "abc"; }`},
		{"fetchTree tarball unknown attribute", `builtins.fetchTree { type = "tarball"; url = "file://@ROOT@/src.tar"; ref = "x"; }`},
		{"fetchTree tarball no url", `builtins.fetchTree { type = "tarball"; }`},
		{"fetchTree file", `builtins.fetchTree { type = "file"; url = "file://@ROOT@/file.txt"; }`},
		{"fetchTree file HTTP", `builtins.fetchTree "file+@HTTP@/file.txt"`},
		{"fetchTree file of an archive", `builtins.fetchTree { type = "file"; url = "@HTTP@/src.tar.gz"; }`},
		{"fetchTree file wrong narHash", `builtins.fetchTree { type = "file"; url = "file://@ROOT@/file.txt"; narHash = "` + wrong + `"; }`},
		{"fetchTree file missing", `builtins.fetchTree { type = "file"; url = "file://@ROOT@/missing"; }`},
		{"fetchTree unknown type", `builtins.fetchTree { type = "nope"; url = "x"; }`},
	}...)
	runFetchCases(t, "url.json", map[string]string{"@ROOT@": root, "@HTTP@": srv.URL}, cases)
}
