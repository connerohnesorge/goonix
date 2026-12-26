// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/store"
)

// A source that changes after its path was computed must not end up there.
func TestSourceThatChanges(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	write := func(body string) {
		t.Helper()
		if err := os.MkdirAll(src, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(src, "f"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	phys := filepath.Join(t.TempDir(), "store", "x")
	write("one")
	logical, err := store.Config{}.StorePathForFilesystemPath(src, "src")
	if err != nil {
		t.Fatal(err)
	}
	copyTo := func(phys string) error { return copyTree(store.Config{}, src, phys, logical, "src") }
	write("two")
	if err := copyTo(phys); err == nil || !strings.Contains(err.Error(), "'"+src+"' changed while") {
		t.Errorf("%v", err)
	}
	if _, err := os.Lstat(phys); !os.IsNotExist(err) {
		t.Errorf("the copy is still there: %v", err)
	}
	write("one")
	if err := copyTo(phys); err != nil {
		t.Error(err)
	}
}
