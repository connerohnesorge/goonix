package local

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/place"
)

// A NAR round-trips through restore and dump byte for byte, including an
// executable file, a nested directory, a relative link, a link to another
// link, and an absolute link whose target does not exist on this host.
func TestNARRestoreRoundTrip(t *testing.T) {
	src := t.TempDir()
	tree := filepath.Join(src, "tree")
	for _, d := range []string{"bin", "share/doc"} {
		if err := os.MkdirAll(filepath.Join(tree, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(tree, "bin", "tool"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Windows has no mode bit for this; the platform layer's mark is the bit.
	if err := place.MarkExecutable(filepath.Join(tree, "bin", "tool")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "share", "doc", "README"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	links := map[string]string{
		"share/tool":   "../bin/tool",
		"share/again":  "tool",
		"share/docdir": "doc",
		"dangling":     "/nix/store/00000000000000000000000000000000-absent/bin/x",
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(tree, name)); err != nil {
			t.Fatal(err)
		}
	}
	var want bytes.Buffer
	if err := store.DumpPath(&want, tree); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "restored")
	if err := unpackNAR(bytes.NewReader(want.Bytes()), out); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = RemoveStoreTree(out) }()
	var got bytes.Buffer
	if err := store.DumpPath(&got, out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Fatal("restored tree dumps to a different NAR")
	}
	fi, err := os.Lstat(filepath.Join(out, "bin", "tool"))
	if err != nil {
		t.Fatal(err)
	}
	if !store.IsExecutable(filepath.Join(out, "bin", "tool"), fi) {
		t.Fatal("executable bit lost")
	}
	if fi.Mode().Perm()&0o200 != 0 {
		t.Fatal("restored file is writable")
	}
}

// A single executable file at the NAR root restores as a file.
func TestNARRestoreFlatExecutable(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "f")
	if err := os.WriteFile(f, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := place.MarkExecutable(f); err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	if err := store.DumpPath(&want, f); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "g")
	if err := unpackNAR(bytes.NewReader(want.Bytes()), out); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := store.DumpPath(&got, out); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Fatal("flat executable did not round-trip")
	}
}

// Restoring links takes time proportional to their number, also when each one
// points at the next, and a link is made after the link it goes through.
func TestNARRestoreManyLinks(t *testing.T) {
	const n = 5000
	u := &narRestorer{root: t.TempDir()}
	for i := range n {
		u.links = append(u.links, pendingLink{
			target: fmt.Sprintf("l%05d", i+1),
			path:   filepath.Join(u.root, fmt.Sprintf("l%05d", i)),
		})
	}
	// The end of the chain points back at the start.
	u.links[n-1].target = "l00000"
	start := time.Now()
	if err := u.createLinks(); err != nil {
		t.Fatal(err)
	}
	// The quadratic version needed minutes for less than half of this.
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("%d links took %s", n, d)
	}
	entries, err := os.ReadDir(u.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != n {
		t.Fatalf("created %d links, want %d", len(entries), n)
	}
}
