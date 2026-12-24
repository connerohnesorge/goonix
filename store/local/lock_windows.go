// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package local

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockFile takes a LockFileEx lock on path, creating the file. It blocks until
// the lock is free, like the flock taken on Unix.
func lockFile(path string, exclusive bool) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	var flags uint32
	if exclusive {
		flags = windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	h := windows.Handle(f.Fd())
	ol := new(windows.Overlapped)
	if err := windows.LockFileEx(h, flags, 0, 1, 0, ol); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		_ = windows.UnlockFileEx(h, 0, 1, 0, ol)
		f.Close()
	}, nil
}
