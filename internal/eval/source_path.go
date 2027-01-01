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
	"syscall"

	"github.com/connerohnesorge/goonix/internal/nixfiles"
	"github.com/connerohnesorge/goonix/internal/parser"
)

// symlinks says which symlinks of a path to follow.
type symlinks int

const (
	noSymlinks     symlinks = iota
	parentSymlinks          // all but the last component
	allSymlinks
)

// hostPath is where the file p is on this machine. A path in the store is
// looked up in the store being written, then in the host's own.
func (ev *Evaluator) hostPath(p string) string {
	if kept := ev.keptPath(p); kept != p {
		return kept
	}
	if phys := ev.store.physical(p); phys != p {
		if _, err := os.Lstat(phys); err == nil {
			return phys
		}
	}
	return p
}

// lstat gives nil for a file that does not exist.
func (ev *Evaluator) lstat(p string) (fs.FileInfo, error) {
	if info := ev.dirInfo[p]; info != nil {
		return info, nil
	}
	var info fs.FileInfo
	var err error
	if name, ok := corepkgsFile(p); ok {
		info, err = fs.Stat(nixfiles.FS, name)
	} else {
		info, err = os.Lstat(ev.hostPath(p))
	}
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, nil
	}
	if err != nil {
		return nil, fileError(err, "getting status of '%s'", p)
	}
	if info.IsDir() { // which other paths go through
		ev.dirInfo[p] = info
	}
	return info, nil
}

// resolveSymlinks is SourcePath::resolveSymlinks in Nix. Components that do not
// exist are no error.
func (ev *Evaluator) resolveSymlinks(p string, follow symlinks) (string, error) {
	if follow == noSymlinks {
		return p, nil
	}
	const maxLinks = 1024
	links := 0
	volume := filepath.VolumeName(p)
	root := volume + string(filepath.Separator)
	split := func(p string) []string {
		return strings.FieldsFunc(p, func(r rune) bool { return r < 0x80 && os.IsPathSeparator(uint8(r)) })
	}
	resolved := root
	for todo := split(p[len(volume):]); len(todo) > 0; {
		name := todo[0]
		todo = todo[1:]
		resolved = filepath.Join(resolved, name)
		if len(todo) == 0 && follow == parentSymlinks {
			break
		}
		info, err := ev.lstat(resolved)
		if err != nil {
			return "", err
		}
		if info == nil || info.Mode()&fs.ModeSymlink == 0 {
			continue
		}
		if links++; links > maxLinks {
			return "", fmt.Errorf("infinite symlink recursion in path '%s'", p)
		}
		target, err := os.Readlink(ev.hostPath(resolved))
		if err != nil {
			return "", fileError(err, "reading symbolic link '%s'", resolved)
		}
		resolved = filepath.Dir(resolved)
		if filepath.IsAbs(target) {
			root = filepath.VolumeName(target) + string(filepath.Separator)
			resolved = root
			target = target[len(filepath.VolumeName(target)):]
		}
		todo = append(split(target), todo...)
	}
	return resolved, nil
}

// realisePath is coerceToPath for a path that is read. The sources that it
// refers to have to be in the store.
func (ev *Evaluator) realisePath(v *Value, pos parser.Pos, follow symlinks) (string, error) {
	p, ctx, err := ev.coerceToPath(v, pos)
	if err != nil {
		return "", err
	}
	if err := ev.realiseContext(ctx); err != nil {
		return "", atPos(err, pos)
	}
	p, err = ev.resolveSymlinks(p, follow)
	return p, atPos(err, pos)
}

// resolveExprPath follows p while it is a symlink, so that relative paths in
// the file start from where the file really is, and adds default.nix to a
// directory.
func (ev *Evaluator) resolveExprPath(p string) (string, error) {
	const maxLinks = 1024
	for links := 1; ; links++ {
		if links >= maxLinks {
			return "", fmt.Errorf("too many symbolic links encountered while traversing the path '%s'", p)
		}
		at, err := ev.resolveSymlinks(filepath.Dir(p), allSymlinks)
		if err != nil {
			return "", err
		}
		at = filepath.Join(at, filepath.Base(p))
		info, err := ev.lstat(at)
		if err != nil {
			return "", err
		}
		if info == nil {
			return "", fmt.Errorf("path '%s' does not exist", showPath(at))
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			if info.IsDir() {
				return filepath.Join(p, "default.nix"), nil
			}
			return p, nil
		}
		target, err := os.Readlink(ev.hostPath(at))
		if err != nil {
			return "", fileError(err, "reading symbolic link '%s'", at)
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(p), target)
		}
		p = filepath.Clean(target)
	}
}

// fileError is the error of a system call, written as in Nix.
func fileError(err error, format string, args ...any) error {
	what := fmt.Sprintf(format, args...)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s: No such file or directory", what)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("%s: Permission denied", what)
	case errors.Is(err, syscall.EISDIR):
		return fmt.Errorf("%s: Is a directory", what)
	case errors.Is(err, syscall.ENOTDIR):
		return fmt.Errorf("%s: Not a directory", what)
	}
	return fmt.Errorf("%s: %w", what, err)
}
