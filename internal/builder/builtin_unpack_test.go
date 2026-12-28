// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/connerohnesorge/goonix/internal/store/local"
)

func writeArchive(t *testing.T, file string, entries ...tar.Header) string {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range entries {
		body := "content of " + h.Name
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(body))
		}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := io.WriteString(tw, body); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), file)
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	var w io.WriteCloser = f
	switch filepath.Ext(file) {
	case ".gz":
		w = gzip.NewWriter(f)
	case ".zst":
		if w, err = zstd.NewWriter(f); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.Write(buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if w != f {
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func unpackExpr(archives ...string) string {
	return `builtins.derivationStrict { name = "root"; system = "builtin"; builder = "builtin:unpack"; srcs = "${` +
		strings.Join(archives, "} ${") + `}"; }`
}

// TestUnpackMatchesTar compares builtin:unpack with tar, and links with what
// they point at.
func TestUnpackMatchesTar(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the expressions have the paths of the archives")
	}
	first := writeArchive(t, "first.tar.zst",
		tar.Header{Name: ".PKGINFO", Typeflag: tar.TypeReg},
		tar.Header{Name: "usr/", Typeflag: tar.TypeDir, Mode: 0o755},
		tar.Header{Name: "usr/bin/tool", Typeflag: tar.TypeReg, Mode: 0o755},
		tar.Header{Name: "usr/bin/same", Typeflag: tar.TypeLink, Linkname: "usr/bin/tool"},
		tar.Header{Name: "usr/bin/alias", Typeflag: tar.TypeSymlink, Linkname: "./tool"},
		tar.Header{Name: "usr/share/doc/.hidden", Typeflag: tar.TypeReg},
		tar.Header{Name: "usr/share/empty/", Typeflag: tar.TypeDir, Mode: 0o755},
		tar.Header{Name: "usr/lib", Typeflag: tar.TypeSymlink, Linkname: "../usr/share"},
	)
	second := writeArchive(t, "second.tar.gz",
		tar.Header{Name: "./usr/bin/other", Typeflag: tar.TypeReg, Mode: 0o700},
	)
	third := writeArchive(t, "third.tar", tar.Header{Name: "top", Typeflag: tar.TypeReg})

	want := t.TempDir()
	for _, a := range []string{first, second, third} {
		if out, err := exec.Command("tar", "-xf", a, "-C", want).CombinedOutput(); err != nil {
			t.Skipf("tar cannot unpack %s: %v\n%s", filepath.Base(a), err, out)
		}
	}
	if err := os.Remove(filepath.Join(want, ".PKGINFO")); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(t.TempDir(), "plain")
	if out, err := exec.Command("cp", "-RL", want, plain).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v\n%s", err, out)
	}
	wantHash, _, err := local.NarHashAndSize(plain)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	got := goonixBuiltPaths(t, root, unpackExpr(first, second, third), nil)
	if got.err != "" {
		t.Fatal(got.err)
	}
	for out := range got.info {
		hash, _, err := local.NarHashAndSize(local.PhysicalPath(root, out))
		if err != nil {
			t.Fatal(err)
		}
		if hash != wantHash {
			listed, _ := exec.Command("find", local.PhysicalPath(root, out), plain, "-ls").Output()
			t.Errorf("unpacked %s, want %s\n%s", hash, wantHash, listed)
		}
	}
}

func TestUnpackRefuses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the expressions have the paths of the archives")
	}
	file := tar.Header{Name: "f", Typeflag: tar.TypeReg}
	for want, entries := range map[string][]tar.Header{
		"absolute entry path":                  {{Name: "/f", Typeflag: tar.TypeReg}},
		"entry path escapes archive root":      {{Name: "a/../../f", Typeflag: tar.TypeReg}},
		"entry path contains ':'":              {{Name: "f:stream", Typeflag: tar.TypeReg}},
		"file collision":                       {file, file},
		"absolute symlink target":              {{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}},
		"symlink target escapes archive root":  {{Name: "a/l", Typeflag: tar.TypeSymlink, Linkname: "../../f"}},
		"symlink target contains ':'":          {{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "c:f"}},
		"symlink target not present":           {{Name: "l", Typeflag: tar.TypeSymlink, Linkname: "f"}, file},
		"hard link target not present":         {{Name: "l", Typeflag: tar.TypeLink, Linkname: "f"}},
		"unsupported character device entry":   {{Name: "d", Typeflag: tar.TypeChar}},
		"unsupported block device entry":       {{Name: "d", Typeflag: tar.TypeBlock}},
		"unsupported FIFO entry":               {{Name: "d", Typeflag: tar.TypeFifo}},
		"unsupported tar entry type":           {{Name: "d", Typeflag: 'V'}},
		"points at a directory that contains ": {{Name: "a/l", Typeflag: tar.TypeSymlink, Linkname: "../a"}},
	} {
		t.Run(want, func(t *testing.T) {
			if want[:3] == "poi" {
				entries = append([]tar.Header{{Name: "a/", Typeflag: tar.TypeDir, Mode: 0o755}}, entries...)
			}
			root := t.TempDir()
			got := goonixBuiltPaths(t, root, unpackExpr(writeArchive(t, "bad.tar", entries...)), nil)
			if !strings.Contains(got.err, want) {
				t.Errorf("error %q", got.err)
			}
			if left, _ := filepath.Glob(filepath.Join(root, "nix/store/*-root")); len(left) != 0 {
				t.Errorf("left behind: %v", left)
			}
		})
	}
	for name, body := range map[string]string{"text.tar": "this is no archive", "a.zip": "PK", "a.tar.gz": "x", "a.tar.zst": "x"} {
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := goonixBuiltPaths(t, t.TempDir(), unpackExpr(p), nil); !strings.Contains(got.err, name) {
			t.Errorf("%s: error %q", name, got.err)
		}
	}
	for want, attrs := range map[string]string{
		"has no 'srcs'":      ``,
		"'srcs' is empty":    `srcs = " ";`,
		"not a store path":   `srcs = "/etc/passwd";`,
		"only the output 'o": `srcs = "x"; outputs = [ "out" "dev" ];`,
		"no 'out' output":    `srcs = "x"; outputs = [ "dev" ];`,
	} {
		expr := `builtins.derivationStrict { name = "root"; system = "builtin"; builder = "builtin:unpack"; ` + attrs + ` }`
		if got := goonixBuiltPaths(t, t.TempDir(), expr, nil); !strings.Contains(got.err, want) {
			t.Errorf("%s: error %q", want, got.err)
		}
	}
}
