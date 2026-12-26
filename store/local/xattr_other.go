// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !linux && !windows

package local

func removeXattrs(string) error { return nil }
