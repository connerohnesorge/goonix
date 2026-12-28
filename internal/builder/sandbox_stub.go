// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build !linux

package builder

import "context"

// sandboxBuildDir is unused where there is no sandbox.
const sandboxBuildDir = "/build"

func (b *Builder) runSandboxed(context.Context, *buildSpawn, string) error { return errMountFallback }

func (b *Builder) missingSandboxPaths() ([]string, error) { return nil, nil }
