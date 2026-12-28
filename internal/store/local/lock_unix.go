// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build unix

package local

import (
	"os"

	"golang.org/x/sys/unix"
)

// LockFile takes a flock on path, creating the file. It blocks until the lock
// is free. The lock belongs to this call: taking it twice deadlocks, also
// within one process.
func LockFile(path string, exclusive bool) (func(), error) {
	return lockFile(path, exclusive, true)
}

// lockFile is LockFile, but without wait it returns nil and no error when the
// lock is not free.
func lockFile(path string, exclusive, wait bool) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	how := unix.LOCK_SH
	if exclusive {
		how = unix.LOCK_EX
	}
	if !wait {
		how |= unix.LOCK_NB
	}
	if err := unix.Flock(int(f.Fd()), how); err != nil {
		f.Close()
		if err == unix.EWOULDBLOCK {
			return nil, nil
		}
		return nil, err
	}
	return func() {
		_ = unix.Flock(int(f.Fd()), unix.LOCK_UN)
		f.Close()
	}, nil
}
