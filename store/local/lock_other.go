// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !unix && !windows

package local

// lockFile is a no-op where flock is unavailable.
func lockFile(string, bool) (func(), error) { return func() {}, nil }
