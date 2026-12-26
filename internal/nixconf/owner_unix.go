// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build unix

package nixconf

import (
	"io/fs"
	"os"
	"syscall"
)

func ownedByUser(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}
