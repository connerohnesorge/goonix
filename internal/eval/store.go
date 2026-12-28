// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"os"
	"strings"

	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/local"
)

// Store is the store that an evaluation reads, and adds files to.
type Store struct {
	// Dir is the start of its paths, or empty for /nix/store.
	Dir string
	// Root is where the store is on this machine, laid out as local.OpenStore
	// does. What is not there is read from /nix/store: the files being evaluated
	// can be there, as nixpkgs is on NixOS. If Root is empty, the store is at Dir.
	Root string
	// ReadOnly is Nix's --readonly-mode: store paths are computed, but nothing is
	// written.
	ReadOnly bool
	// Place, when set, decides whether storePath has to be written, and calls
	// produce to do so. When nil, a path that exists is taken as complete.
	Place func(storePath string, produce func() error) error
	// Valid, when set, knows what is in the store. When nil, a path that exists is
	// taken as valid, and nothing is built.
	Valid ValidPaths
}

// ValidPaths is a store that knows which of its paths are valid.
type ValidPaths interface {
	IsValid(storePath string) (bool, error)
	// WriteDerivation writes a derivation, and those that it depends on.
	WriteDerivation(drvPath string) error
	// Build makes the outputs of a derivation valid.
	Build(drvPath string) error
}

func (s *Store) dir() string {
	if s.Dir == "" {
		return store.DefaultStoreDir
	}
	return s.Dir
}

func (s *Store) config() store.Config { return store.Config{StoreDir: s.Dir} }

// contains tells if p is something in the store, or in a store object.
func (s *Store) contains(p string) bool { return strings.HasPrefix(p, s.dir()+"/") }

// object cuts a path inside a store object down to the object itself.
func (s *Store) object(p string) string {
	if !s.contains(p) {
		return p
	}
	n := len(s.dir()) + 1
	base, _, _ := strings.Cut(p[n:], "/")
	return p[:n+len(base)]
}

// physical is where the store path p, or a file in it, is on this machine.
func (s *Store) physical(p string) string {
	if s.Root == "" || !s.contains(p) {
		return p
	}
	object := s.object(p)
	return local.PhysicalPath(s.Root, object) + p[len(object):]
}

// add has produce write storePath, unless it is there or the store is not
// written.
func (s *Store) add(storePath string, produce func() error) error {
	switch {
	case s.ReadOnly:
		return nil
	case s.Place != nil:
		return s.Place(storePath, produce)
	case notEmpty(s.physical(storePath)):
		return nil
	}
	return produce()
}

// notEmpty reports whether path is a file, or a directory with something in it.
func notEmpty(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		return err == nil && len(entries) > 0
	}
	return true
}
