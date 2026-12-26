// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package local

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/connerohnesorge/goonix/internal/oracle"
)

// writeMetadataTree writes a tree whose modes and times are not a store
// object's.
func writeMetadataTree(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "sealed"), 0o500); err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{
		"plain": 0o600, "owner-x": 0o700, "group-x": 0o654, "dir/read": 0o400, "dir/all": 0o777,
	} {
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(root, "plain"), filepath.Join(root, "hard")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
}

func listMetadata(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s %s %d\n", rel, fi.Mode(), fi.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// Builders see the modes and times of their inputs, so a store object has the
// ones that Nix gives it.
func TestMakeReadOnlyMatchesNix(t *testing.T) {
	if _, err := exec.LookPath("nix-store"); err != nil {
		t.Skip("no nix-store")
	}
	src := filepath.Join(t.TempDir(), "tree")
	writeMetadataTree(t, src)
	t.Cleanup(func() { _ = RemoveStoreTree(src) })

	nixRoot := t.TempDir()
	t.Cleanup(func() { _ = RemoveStoreTree(filepath.Join(nixRoot, "nix")) })
	cmd := exec.Command("nix-store", "--store", oracle.LocalStoreURI(nixRoot), "--add", src)
	cmd.Env = oracle.BuildCmdEnv(nixRoot)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("nix-store --add: %v", err)
	}
	want := listMetadata(t, filepath.Join(nixRoot, strings.TrimSpace(string(out))))

	// A user attribute is not possible on every file system.
	attr := unix.Setxattr(filepath.Join(src, "plain"), "user.goonix", []byte("x"), 0) == nil
	if err := MakeReadOnly(src); err != nil {
		t.Fatal(err)
	}
	if got := listMetadata(t, src); got != want {
		t.Errorf("goonix:\n%s\nnix:\n%s", got, want)
	}
	if attr {
		if n, err := unix.Llistxattr(filepath.Join(src, "plain"), nil); err != nil || n != 0 {
			t.Errorf("%d bytes of extended attributes left (%v)", n, err)
		}
	}
}

// A builder may leave directories that not even their owner can list.
func TestMakeReadOnlyOpensDirectories(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "dir")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveStoreTree(dir) })
	if err := MakeReadOnly(dir); err != nil {
		t.Fatal(err)
	}
	const entry = "%s dr-xr-xr-x 1000000000\n"
	if got, want := listMetadata(t, dir), fmt.Sprintf(entry+entry, ".", "sub"); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestMakeReadOnlyRefusesOtherFiles(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := MakeReadOnly(fifo); err == nil || !strings.Contains(err.Error(), "has an unsupported type") {
		t.Errorf("a fifo: %v", err)
	}
}
