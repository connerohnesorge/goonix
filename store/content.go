// Copyright 2026 The goonix authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/nix-community/go-nix/pkg/nixbase32"
	"github.com/nix-community/go-nix/pkg/nixhash"
	"github.com/nix-community/go-nix/pkg/storepath"
)

// StorePathForText builds the store path for a text file with the given name
// and contents. refs are the store paths the text refers to; they are part of
// the path's hash.
func (c Config) StorePathForText(name, contents string, refs ...string) (string, error) {
	contentHash := sha256.Sum256([]byte(contents))
	hexHash := hex.EncodeToString(contentHash[:])
	storeDir := c.storeDir()
	if storeDir == "" {
		storeDir = storepath.StoreDir
	}
	kind := "text"
	refs = slices.Compact(slices.Sorted(slices.Values(refs)))
	for _, ref := range refs {
		kind += ":" + ref
	}
	payload := kind + ":sha256:" + hexHash + ":" + storeDir + ":" + name
	digest := nixhash.CompressHash(sha256Sum([]byte(payload)), 20)
	return c.MakeAbsolute(name, digest)
}

func sha256Sum(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

// StorePathForFilesystemPath computes the store path for copying path into the store.
func (c Config) StorePathForFilesystemPath(sourcePath, name string) (string, error) {
	b32, err := RecursivePathHash(sourcePath)
	if err != nil {
		return "", err
	}
	raw, err := nixbase32.DecodeString(b32)
	if err != nil {
		return "", fmt.Errorf("decode path hash: %w", err)
	}
	base16 := hex.EncodeToString(raw)
	storeDir := c.storeDir()
	storeHash := hashStringsModulo("source", "sha256", base16, storeDir, name)
	digest := nixhash.CompressHash(storeHash, storepath.PathHashSize)
	return c.MakeAbsolute(name, digest)
}
