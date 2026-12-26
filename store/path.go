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
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/nix-community/go-nix/pkg/nixbase32"
	"github.com/nix-community/go-nix/pkg/storepath"
)

// DefaultStoreDir is the conventional Nix store root.
const DefaultStoreDir = storepath.StoreDir

// Config selects the store directory prefix for computed paths.
type Config struct {
	StoreDir string
}

func (c Config) storeDir() string {
	if c.StoreDir == "" {
		return DefaultStoreDir
	}
	return c.StoreDir
}

// LogicalStoreDir returns the logical store path prefix (/nix/store by default).
func (c Config) LogicalStoreDir() string {
	return c.storeDir()
}

// ParseRelative parses the `hash-name` portion of a store path.
func ParseRelative(s string) (*storepath.StorePath, error) {
	return storepath.FromString(s)
}

// ParseAbsolute parses a full store path, validating the configured prefix.
func (c Config) ParseAbsolute(abs string) (*storepath.StorePath, error) {
	base, ok := strings.CutPrefix(abs, c.storeDir()+"/")
	if !ok {
		return nil, fmt.Errorf("store path %q does not start with %q", abs, c.storeDir()+"/")
	}
	const hashLen = 32
	if len(base) < hashLen+1 {
		return nil, fmt.Errorf("'%s' is too short to be a valid store path", base)
	}
	for _, r := range base[:hashLen] {
		if (r < '0' || r > '9') && (r < 'a' || r > 'z') || strings.ContainsRune("eotu", r) {
			return nil, fmt.Errorf("store path '%s' contains illegal base-32 character '%c'", base, r)
		}
	}
	if err := checkBaseName(base, base[hashLen+1:]); err != nil {
		return nil, err
	}
	return storepath.FromString(base)
}

// CheckName gives Nix's error for a name that a store path cannot have.
func CheckName(name string) error {
	const maxLen = 211
	switch {
	case name == "":
		return errors.New("name must not be empty")
	case len(name) > maxLen:
		return fmt.Errorf("name '%s' must be no longer than %d characters", name, maxLen)
	case name == "." || name == "..":
		return fmt.Errorf("name '%s' is not valid", name)
	}
	if first, _, dash := strings.Cut(name, "-"); dash && (first == "." || first == "..") {
		return fmt.Errorf("name '%s' is not valid: first dash-separated component must not be '%s'", name, first)
	}
	for i := range len(name) {
		switch c := name[i]; {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', strings.IndexByte("+-._?=", c) >= 0:
		default:
			return fmt.Errorf("name '%s' contains illegal character '%s'", name, name[i:i+1])
		}
	}
	return nil
}

func checkBaseName(base, name string) error {
	if err := CheckName(name); err != nil {
		return fmt.Errorf("path '%s' is not a valid store path: %w", base, err)
	}
	return nil
}

// Absolute renders sp under the configured store directory.
func (c Config) Absolute(sp *storepath.StorePath) string {
	return path.Join(c.storeDir(), sp.String())
}

// MakeAbsolute builds a store path from a compressed digest and name.
func (c Config) MakeAbsolute(name string, digest []byte) (string, error) {
	if err := checkBaseName(nixbase32.EncodeToString(digest)+"-"+name, name); err != nil {
		return "", err
	}
	return c.Absolute(&storepath.StorePath{Name: name, Digest: digest}), nil
}

// RewriteDefaultStoreDir replaces the go-nix default prefix with cfg's store dir.
func (c Config) RewriteDefaultStoreDir(p string) string {
	if c.storeDir() == DefaultStoreDir {
		return p
	}
	if strings.HasPrefix(p, DefaultStoreDir+"/") {
		return c.storeDir() + p[len(DefaultStoreDir):]
	}
	return p
}

// EncodeDigest renders digest as nixbase32 (used in store path file names).
func EncodeDigest(digest []byte) string {
	return nixbase32.EncodeToString(digest)
}
