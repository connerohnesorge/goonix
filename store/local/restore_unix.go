// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package local

import (
	"fmt"
	"io/fs"

	"golang.org/x/sys/unix"
)

// setStoreTime sets the modification time of path, not of what a symlink
// points at.
func setStoreTime(path string, _ fs.FileInfo) error {
	t := unix.Timespec{Sec: 1}
	if err := unix.UtimesNanoAt(unix.AT_FDCWD, path, []unix.Timespec{t, t}, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return fmt.Errorf("changing modification time of '%s': %w", path, err)
	}
	return nil
}

// checkEntryName refuses the names that would leave the parent directory. The
// NAR reader already refuses '/', NUL and the empty name.
func checkEntryName(name string) error {
	if name == "." || name == ".." {
		return fmt.Errorf("NAR contains invalid file name '%s'", name)
	}
	return nil
}

func symlinkError(l pendingLink, err error) error {
	return fmt.Errorf("creating symlink '%s' -> '%s': %w", l.path, l.target, err)
}
