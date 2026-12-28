// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/place"
	gonixnar "github.com/nix-community/go-nix/pkg/nar"
)

// tree makes a directory with one of everything that a store path can hold.
func tree(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "tree")
	if err := os.MkdirAll(filepath.Join(dir, "sub", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"a": "text", "sub/b": strings.Repeat("x", 9), "zero": ""} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "run"), []byte("#!"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := place.MarkExecutable(filepath.Join(dir, "run")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" { // which lets only some users make links
		if err := os.Symlink("sub/b", filepath.Join(dir, "link")); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func dump(t *testing.T, path string) []byte {
	t.Helper()
	var nar bytes.Buffer
	if err := store.DumpPath(&nar, path); err != nil {
		t.Fatal(err)
	}
	return nar.Bytes()
}

func TestPlaceTreeAndText(t *testing.T) {
	src := tree(t)
	dst := filepath.Join(t.TempDir(), "store", "copy")
	for range 2 { // the second copy takes the place of the first
		if err := place.Tree(src, dst); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(dump(t, dst), dump(t, src)) {
			t.Fatal("the copy is not the same")
		}
	}
	if err := place.Text(dst, "text"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "text" {
		t.Fatalf("%q, %v", got, err)
	}
	if err := place.Tree(filepath.Join(src, "nope"), dst); err == nil {
		t.Fatal("no error for a missing source")
	}
	if left, err := os.ReadDir(filepath.Dir(dst)); err != nil || len(left) != 1 {
		t.Fatalf("temporary files are left: %v, %v", left, err)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "text" {
		t.Fatalf("a copy that failed changed the store: %q, %v", got, err)
	}
}

// Writing what ReadNAR gives makes the same archive again, and no part of an
// archive passes for a whole one.
func TestReadNAR(t *testing.T) {
	nar := dump(t, tree(t))
	var again bytes.Buffer
	w, err := gonixnar.NewWriter(&again)
	if err != nil {
		t.Fatal(err)
	}
	err = store.ReadNAR(bytes.NewReader(nar), func(h *gonixnar.Header, contents io.Reader) error {
		if err := w.WriteHeader(h); err != nil || h.Type != gonixnar.TypeRegular {
			return err
		}
		_, err := io.Copy(w, contents)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again.Bytes(), nar) {
		t.Fatal("another archive came out")
	}

	skip := func(*gonixnar.Header, io.Reader) error { return nil }
	for n := range nar {
		if err := store.ReadNAR(bytes.NewReader(nar[:n]), skip); err == nil {
			t.Fatalf("the first %d of %d bytes are accepted", n, len(nar))
		}
	}
}
