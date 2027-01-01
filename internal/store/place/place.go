// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

// Package place writes objects into a store directory. Package store, which
// computes their paths, writes nothing.
package place

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/connerohnesorge/goonix/internal/store"
)

// Text writes contents to storePath (must already be computed).
// The file appears there complete or not at all.
func Text(storePath, contents string) error {
	return place(storePath, func(tmp string) error {
		return os.WriteFile(tmp, []byte(contents), 0o444)
	})
}

// Tree copies a filesystem tree to storePath (caller must compute path first).
// The copy appears there complete or not at all.
func Tree(source, storePath string) error {
	return place(storePath, func(tmp string) error {
		return copyPathRecursive(source, tmp)
	})
}

// Source copies source to storePath, where the store path logical is. It fails,
// and leaves storePath alone, when the copy does not belong at logical: that
// was computed from an earlier read of source, which can have changed.
func Source(cfg store.Config, source, name, logical, storePath string) error {
	return place(storePath, func(tmp string) error {
		if err := copyPathRecursive(source, tmp); err != nil {
			return err
		}
		copied, err := cfg.StorePathForFilesystemPath(tmp, name)
		if err == nil && copied != logical {
			err = fmt.Errorf("'%s' changed while it was being added to the store", source)
		}
		return err
	})
}

// place has write create an object at a temporary path beside
// storePath, then moves it into place, replacing what was there. An
// interrupted run therefore never leaves half an object at a store path.
func place(storePath string, write func(tmp string) error) error {
	dir := filepath.Dir(storePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(dir, ".add-")
	if err != nil {
		return err
	}
	defer func() { _ = Remove(tmpDir) }()
	tmp := filepath.Join(tmpDir, "x")
	if err := write(tmp); err != nil {
		return err
	}
	// Moving what was there out of the way first, and not deleting it in
	// place, keeps it whole until it is gone. A directory has to be writable
	// for that.
	if fi, err := os.Lstat(storePath); err == nil {
		if fi.IsDir() {
			if err := os.Chmod(storePath, 0o755); err != nil {
				return err
			}
		}
		if err := os.Rename(storePath, filepath.Join(tmpDir, "old")); err != nil {
			return err
		}
	}
	return os.Rename(tmp, storePath)
}

// Remove is os.RemoveAll for trees with read-only directories.
func Remove(path string) error {
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o755)
		}
		return nil
	})
	return os.RemoveAll(path)
}

func copyPathRecursive(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.Symlink(target, dst)
	}
	if !info.IsDir() {
		data, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		// Whoever can read the source can read the copy.
		if err := os.WriteFile(dst, data, info.Mode()&0o777|0o400); err != nil {
			return err
		}
		// A Windows executable mark lives in a stream the copy does not carry.
		if store.IsExecutable(src, info) {
			if dfi, err := os.Lstat(dst); err == nil && !store.IsExecutable(dst, dfi) {
				return MarkExecutable(dst)
			}
		}
		return nil
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := copyPathRecursive(src+"/"+e.Name(), dst+"/"+e.Name()); err != nil {
			return err
		}
	}
	return nil
}
