// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package oracle

import "github.com/connerohnesorge/goonix/internal/nixversion"

// Pinned upstream pair for goldens and parity tests.
const (
	NixVersion     = nixversion.Version
	NixCommit      = "048cfe51c9a4ae0722440ab5337626370c82a787" // the tag 2.24.9
	NixpkgsRev     = "50ab793786d9de88ee30ec4e4c24fb4236fc2674"
	NixpkgsRelease = "24.11"
	NixpkgsTarball = "https://github.com/NixOS/nixpkgs/archive/" + NixpkgsRev + ".tar.gz"
)
