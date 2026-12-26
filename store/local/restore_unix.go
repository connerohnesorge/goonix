// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package local

import "fmt"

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
