// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/connerohnesorge/goonix/internal/nixfiles"
)

// corepkgs is the directory of <nix/fetchurl.nix>. The files under it are part of
// goonix. No other path has a NUL byte, so none can be mistaken for it.
const corepkgs = string(filepath.Separator) + "\x00nix"

// corepkgsFile is the name in nixfiles.FS of a path under corepkgs.
func corepkgsFile(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, corepkgs)
	if !ok || rest != "" && !os.IsPathSeparator(rest[0]) {
		return "", false
	}
	if rest = strings.Trim(filepath.ToSlash(rest), "/"); rest == "" {
		rest = "."
	}
	return rest, true
}

// plainPath is a path as a string has it: /fetchurl.nix for <nix/fetchurl.nix>.
func plainPath(p string) string {
	name, ok := corepkgsFile(p)
	switch {
	case !ok:
		return p
	case name == ".":
		return "/"
	}
	return "/" + name
}

// showPath is a path as Nix prints it.
func showPath(p string) string {
	if _, ok := corepkgsFile(p); ok {
		return "<nix" + plainPath(p) + ">"
	}
	return p
}

// readCorepkgs reads a file under corepkgs.
func readCorepkgs(name string) (string, error) {
	b, err := fs.ReadFile(nixfiles.FS, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", fmt.Errorf("file '%s' does not exist", plainPath(filepath.Join(corepkgs, name)))
	case err != nil:
		return "", fmt.Errorf("file '%s' is not a regular file", plainPath(filepath.Join(corepkgs, name)))
	}
	return string(b), nil
}

// readCorepkgsDir lists a directory under corepkgs.
func readCorepkgsDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(nixfiles.FS, name)
	if err != nil {
		return nil, fmt.Errorf("file '%s' is not a directory", plainPath(filepath.Join(corepkgs, name)))
	}
	return entries, nil
}

// onDisk is hostPath for a path that is copied to the store. Files under
// corepkgs are written to a temporary directory, which done removes.
func (ev *Evaluator) onDisk(p string) (host string, done func(), err error) {
	name, ok := corepkgsFile(p)
	if !ok {
		return ev.hostPath(p), func() {}, nil
	}
	tmp, err := os.MkdirTemp("", "goonix-nix-")
	if err != nil {
		return "", nil, err
	}
	done = func() { os.RemoveAll(tmp) }
	if err := os.Mkdir(filepath.Join(tmp, "nix"), 0o755); err != nil {
		done()
		return "", nil, err
	}
	err = fs.WalkDir(nixfiles.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(nixfiles.FS, p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(tmp, "nix", p), b, 0o444)
	})
	if err != nil {
		done()
		return "", nil, err
	}
	return filepath.Join(tmp, "nix", filepath.FromSlash(name)), done, nil
}
