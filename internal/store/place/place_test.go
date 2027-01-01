// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package place

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store"
)

// An object replaces what was there, also a read-only directory, and leaves
// nothing beside it.
func TestTreeReplaces(t *testing.T) {
	src, dir := t.TempDir(), filepath.Join(t.TempDir(), "store")
	tool := filepath.Join(src, "bin", "tool")
	if err := os.MkdirAll(filepath.Dir(tool), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tool, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := MarkExecutable(tool); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("bin/tool", filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "x")
	if err := Text(target, "an earlier file"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Tree(src, target); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(target, "bin"), 0o555); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(target, 0o555); err != nil {
			t.Fatal(err)
		}
	}
	want, err := store.RecursivePathHash(src)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := store.RecursivePathHash(target); err != nil || got != want {
		t.Errorf("the copy has the hash %s (%v), want %s", got, err, want)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("%d entries in the store (%v), want 1", len(entries), err)
	}
	if err := Text(target, "a file again"); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(target); err != nil || string(body) != "a file again" {
		t.Errorf("%q, %v", body, err)
	}
	if err := Tree(src, target); err != nil {
		t.Fatal(err)
	}
	if err := Remove(target); err != nil {
		t.Error(err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Errorf("the object is still there: %v", err)
	}
}

// When writing fails, what was there stays.
func TestFailedWriteKeepsObject(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "x")
	if err := Text(target, "old"); err != nil {
		t.Fatal(err)
	}
	broken := errors.New("broken")
	err := place(target, func(tmp string) error {
		return errors.Join(os.WriteFile(tmp, []byte("ne"), 0o644), broken)
	})
	if !errors.Is(err, broken) {
		t.Errorf("%v", err)
	}
	if err := Tree(filepath.Join(dir, "missing"), target); err == nil {
		t.Error("copied a source that does not exist")
	}
	if body, err := os.ReadFile(target); err != nil || string(body) != "old" {
		t.Errorf("%q, %v", body, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Errorf("%d entries (%v), want 1", len(entries), err)
	}
}

// A source that changes after its path was computed does not end up there, and
// what is there already stays.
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
	write("one")
	logical, err := store.Config{}.StorePathForFilesystemPath(src, "src")
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "x")
	refused := func() {
		t.Helper()
		if err := Source(store.Config{}, src, "src", logical, target); err == nil || !strings.Contains(err.Error(), "'"+src+"' changed while") {
			t.Errorf("%v", err)
		}
	}
	write("two")
	refused()
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Errorf("there is a copy: %v", err)
	}
	write("one")
	if err := Source(store.Config{}, src, "src", logical, target); err != nil {
		t.Fatal(err)
	}
	write("two")
	refused()
	if body, err := os.ReadFile(filepath.Join(target, "f")); err != nil || string(body) != "one" {
		t.Errorf("%q, %v", body, err)
	}
}
