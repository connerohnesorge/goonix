// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package builder

// sandboxBuildDir is unused where there is no sandbox.
const sandboxBuildDir = "/build"

func (b *Builder) runSandboxed(*buildSpawn, string) error { return errMountFallback }
