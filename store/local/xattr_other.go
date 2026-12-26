// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !linux && !windows

package local

import (
	"os"

	"golang.org/x/sys/unix"
)

// There is no portable way to leave the access time alone.
var keepAccessTime = unix.Timespec{Sec: 1}

func removeXattrs(string, os.FileInfo) error { return nil }
