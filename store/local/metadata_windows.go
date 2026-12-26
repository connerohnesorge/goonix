// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import "os"

// setStoreMetadata does nothing on Windows, where stores follow NovaNix and
// not Nix.
func setStoreMetadata(string, os.FileInfo) error { return nil }
