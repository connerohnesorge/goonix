// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// maxLinkTarget is more than any system takes for the target of a symbolic
// link.
const maxLinkTarget = 64 << 10

// links are the symbolic links of a tree, by their path in it. A tree comes
// from others, who can name files so that one is written through a link to a
// place outside of the tree. So the links are made after all files.
type links map[string]string

// read adds a link with the target that r has.
func (l links) read(name string, r io.Reader) error {
	b, err := io.ReadAll(io.LimitReader(r, maxLinkTarget+1))
	if err != nil {
		return err
	}
	if len(b) > maxLinkTarget {
		return fmt.Errorf("the target of the symbolic link '%s' is too long", name)
	}
	l[name] = string(b)
	return nil
}

// make makes the links under dest.
func (l links) make(dest string) error {
	for _, name := range sortedKeys(l) {
		// A link must not be made through another one either. Two names that
		// differ can still be one on file systems that ignore case.
		if err := realParents(dest, name); err != nil {
			return err
		}
		if err := os.Symlink(l[name], filepath.Join(dest, filepath.FromSlash(name))); err != nil {
			return err
		}
	}
	return nil
}

// checkName refuses a name that can lead out of the tree it is in. No tool
// makes such names, but the files that they are read from come from others.
func checkName(name string) error {
	if !filepath.IsLocal(filepath.FromSlash(name)) || path.Clean(name) != name {
		return fmt.Errorf("a file has the bad name '%s'", name)
	}
	return nil
}

// realParents reports a directory of name in dest that is missing or is a
// link.
func realParents(dest, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	parts := strings.Split(name, "/")
	dir := dest
	for _, part := range parts[:len(parts)-1] {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("'%s' is in '%s', which is not a directory", name, part)
		}
	}
	return nil
}

// copy copies the file src to name in dest, or adds it if it is a symbolic
// link.
func (l links) copy(src, dest, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		l[name], err = os.Readlink(src)
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("file '%s' has an unsupported type", src)
	}
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return writeNew(filepath.Join(dest, filepath.FromSlash(name)), f, info.Mode()&0o100 != 0)
}

func writeNew(target string, r io.Reader, executable bool) error {
	perm := os.FileMode(0o644)
	if executable {
		perm = 0o755
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	return errors.Join(err, f.Close())
}
