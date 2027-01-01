// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package place

import (
	"os"

	"github.com/connerohnesorge/goonix/internal/store"
)

// MarkExecutable adds the executable stream to the regular file at path. A
// read-only file cannot gain a stream, so the attribute is cleared for the
// write and put back afterwards.
func MarkExecutable(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	readOnly := fi.Mode().Perm()&0o200 == 0
	if readOnly {
		if err := os.Chmod(path, 0o644); err != nil {
			return err
		}
	}
	werr := os.WriteFile(store.ExecStreamPath(path), []byte("1"), 0o644)
	if readOnly {
		if err := os.Chmod(path, 0o444); err != nil && werr == nil {
			werr = err
		}
	}
	return werr
}
