// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !unix && !windows

package local

// LockFile is a no-op where flock is unavailable.
func LockFile(string, bool) (func(), error) { return func() {}, nil }

func lockFile(string, bool, bool) (func(), error) { return func() {}, nil }
