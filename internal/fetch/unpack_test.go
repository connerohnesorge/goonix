package fetch

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

type tarEntry struct {
	name, body, link string
	typ              byte
}

func makeTar(t *testing.T, gz bool, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: 0o644, Linkname: e.link, Size: int64(len(e.body))}
		if e.typ != tar.TypeReg {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if !gz {
		return buf.Bytes()
	}
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	if _, err := zw.Write(buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// unpackTar unpacks an archive with the entries under a new directory.
func unpackTar(t *testing.T, gz bool, entries ...tarEntry) (dir string, err error) {
	t.Helper()
	tmp := t.TempDir()
	archive := filepath.Join(tmp, "archive")
	if err := os.WriteFile(archive, makeTar(t, gz, entries...), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, _, err = Unpack(archive, filepath.Join(tmp, "a", "b", "tree"))
	return dir, err
}

// TestUnpackStaysInside has the names that lead out of the tree, which Nix
// puts in its root.
func TestUnpackStaysInside(t *testing.T) {
	for _, name := range []string{"../../escaped", "/escaped", "x/../../escaped"} {
		dir, err := unpackTar(t, true, tarEntry{name: name, body: "x", typ: tar.TypeReg})
		if err != nil {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(filepath.Join(dir, "escaped")); err != nil || string(b) != "x" {
			t.Fatalf("%s: %q, %v", name, b, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "..", "..", "escaped")); err == nil {
			t.Fatalf("%s was written outside of the tree", name)
		}
	}
	_, err := unpackTar(t, true, tarEntry{name: "h", link: "../../archive", typ: tar.TypeLink})
	if err == nil {
		t.Fatal("a hard link to a file outside of the tree was followed")
	}
}

func TestUnpackDoesNotWriteThroughSymlink(t *testing.T) {
	outside := t.TempDir()
	_, _ = unpackTar(t, true,
		tarEntry{name: "a", link: outside, typ: tar.TypeSymlink},
		tarEntry{name: "a/pwned", body: "x", typ: tar.TypeReg},
		tarEntry{name: "b", link: outside + "/pwned", typ: tar.TypeSymlink},
		tarEntry{name: "b", body: "x", typ: tar.TypeReg},
	)
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("a file was written through a link of the archive: %v, %v", entries, err)
	}
}

// TestUnpackKeepsSplitDirectories has a directory whose entries are not next to
// each other. Nix 2.24.9 loses the first ones. goonix keeps them, so the hash
// of such an archive is not the one of Nix 2.24.9.
func TestUnpackKeepsSplitDirectories(t *testing.T) {
	dir, err := unpackTar(t, false,
		tarEntry{name: "s/a/x", body: "x", typ: tar.TypeReg},
		tarEntry{name: "s/b", body: "b", typ: tar.TypeReg},
		tarEntry{name: "s/a/y", body: "y", typ: tar.TypeReg},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a/x", "a/y", "b"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
			t.Error(err)
		}
	}
}

// TestUnpackMakesNoLinkThroughLink has links under a link that the archive
// has too, in each order.
func TestUnpackMakesNoLinkThroughLink(t *testing.T) {
	outside := t.TempDir()
	under := tarEntry{name: "r/a/b", link: "x", typ: tar.TypeSymlink}
	over := tarEntry{name: "r/a", link: outside, typ: tar.TypeSymlink}
	for _, entries := range [][]tarEntry{{under, over}, {over, under}, {over, under, over}, {under, over, {name: "r/a/c/", typ: tar.TypeDir}}} {
		if _, err := unpackTar(t, false, entries...); err != nil {
			t.Fatal(err)
		}
		if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
			t.Fatalf("a link was made outside of the tree: %v, %v", entries, err)
		}
	}
	// A file system that ignores case, where the links have different names
	// and are one file.
	dest := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dest, "a")); err != nil {
		t.Skip(err)
	}
	if err := (links{"a/b": "x"}).make(dest); err == nil {
		t.Fatal("a link was made through another one")
	}
}

func TestUnpackLimitsLinkTargets(t *testing.T) {
	l := links{}
	if err := l.read("a", bytes.NewReader(make([]byte, maxLinkTarget))); err != nil {
		t.Fatal(err)
	}
	if err := l.read("a", bytes.NewReader(make([]byte, maxLinkTarget+1))); err == nil {
		t.Fatal("a link with a target of any size was read")
	}
}
