// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package local

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// setStoreMetadata sets the modification time of store objects on path, and
// removes its extended attributes on Linux. A symlink is not followed.
func setStoreMetadata(path string, fi os.FileInfo) error {
	if err := removeXattrs(path, fi); err != nil {
		return err
	}
	if fi.ModTime().Unix() == 1 {
		return nil
	}
	when := []unix.Timespec{keepAccessTime, {Sec: 1}}
	if err := unix.UtimesNanoAt(unix.AT_FDCWD, path, when, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return fmt.Errorf("changing modification time of '%s': %w", path, err)
	}
	return nil
}
