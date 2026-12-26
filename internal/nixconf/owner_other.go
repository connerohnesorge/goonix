// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package nixconf

import "io/fs"

func ownedByUser(fs.FileInfo) bool { return true }
