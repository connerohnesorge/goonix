// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package place

import "os"

// MarkExecutable makes the regular file at path executable.
func MarkExecutable(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	return os.Chmod(path, fi.Mode().Perm()|0o111)
}
