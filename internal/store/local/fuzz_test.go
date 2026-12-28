// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store"
)

// A NAR that is accepted dumps to the bytes it was read from: an archive has
// one valid form, and the hash depends on it. A bad one is refused, and
// nothing is written outside the destination either way.
func FuzzRestoreNAR(f *testing.F) {
	tree := filepath.Join(f.TempDir(), "tree")
	if err := os.MkdirAll(filepath.Join(tree, "d", "e"), 0o755); err != nil {
		f.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"a": 0o644, "d/b": 0o755} {
		if err := os.WriteFile(filepath.Join(tree, name), []byte("hello "+name), mode); err != nil {
			f.Fatal(err)
		}
	}
	if err := os.Symlink("d/b", filepath.Join(tree, "link")); err != nil {
		f.Fatal(err)
	}
	for _, p := range []string{".", "a", "d/b", "link", "d"} {
		var b bytes.Buffer
		if err := store.DumpPath(&b, filepath.Join(tree, p)); err != nil {
			f.Fatal(err)
		}
		f.Add(b.Bytes())
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		dir := t.TempDir()
		dest := filepath.Join(dir, "out")
		err := RestoreNAR(bytes.NewReader(in), dest)
		// The tree is read-only, which would stop the test's own cleanup.
		defer func() { _ = RemoveStoreTree(dest) }()
		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			t.Fatal(readErr)
		}
		for _, e := range entries {
			if e.Name() != "out" {
				t.Fatalf("wrote %q next to the destination", e.Name())
			}
		}
		if err != nil {
			return
		}
		var out bytes.Buffer
		if err := store.DumpPath(&out, dest); err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(in, out.Bytes()) {
			t.Fatalf("accepted %q, which dumps as %q", in, out.Bytes())
		}
	})
}
