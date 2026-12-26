// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package local

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// setStoreMetadata sets the modification time of store objects on path, and
// removes its extended attributes on Linux. A symlink is not followed.
func setStoreMetadata(path string) error {
	if err := removeXattrs(path); err != nil {
		return err
	}
	when := []unix.Timespec{{Sec: 1}, {Sec: 1}}
	if err := unix.UtimesNanoAt(unix.AT_FDCWD, path, when, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return fmt.Errorf("changing modification time of '%s': %w", path, err)
	}
	return nil
}
