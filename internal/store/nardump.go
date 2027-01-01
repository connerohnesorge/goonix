// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// dumpNAR writes the NAR of the filesystem object at p to w. It follows Nix's
// dump: entries sorted by name, symlinks not followed. The executable flag,
// link-target spelling and entry names come from the platform layer, so a
// Windows store reads the exec stream, '/' link targets and case-hack names.
func dumpNAR(w io.Writer, p string) error {
	bw := bufio.NewWriterSize(w, 1<<16)
	nw := &narWriter{w: bw}
	nw.strings("nix-archive-1")
	if err := nw.node(p); err != nil {
		return err
	}
	return bw.Flush()
}

// narWriter remembers the first error of w, so that only slow paths need to
// check for it.
type narWriter struct {
	w   io.Writer
	err error
}

func (nw *narWriter) write(b []byte) {
	if nw.err == nil {
		_, nw.err = nw.w.Write(b)
	}
}

func (nw *narWriter) uint64(n uint64) {
	nw.write(binary.LittleEndian.AppendUint64(nil, n))
}

func (nw *narWriter) pad(size uint64) {
	nw.write(make([]byte, (8-size%8)%8))
}

func (nw *narWriter) strings(list ...string) {
	for _, s := range list {
		nw.uint64(uint64(len(s)))
		nw.write([]byte(s))
		nw.pad(uint64(len(s)))
	}
}

func (nw *narWriter) node(p string) error {
	fi, err := os.Lstat(p)
	if err != nil {
		return err
	}
	nw.strings("(", "type")
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		target, err := ReadLinkTarget(p)
		if err != nil {
			return err
		}
		nw.strings("symlink", "target", target)
	case fi.IsDir():
		nw.strings("directory")
		if err := nw.entries(p); err != nil {
			return err
		}
	case fi.Mode().IsRegular():
		nw.strings("regular")
		if IsExecutable(p, fi) {
			nw.strings("executable", "")
		}
		nw.strings("contents")
		if err := nw.contents(p, fi.Size()); err != nil {
			return err
		}
	default:
		return fmt.Errorf("file '%s' has an unsupported type", p) // stub-scan: exempt (Nix's dump message)
	}
	nw.strings(")")
	return nw.err
}

func (nw *narWriter) entries(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type child struct{ nar, disk string }
	children := make([]child, 0, len(entries))
	for _, e := range entries {
		children = append(children, child{nar: narEntryName(e.Name()), disk: e.Name()})
	}
	slices.SortFunc(children, func(a, b child) int { return strings.Compare(a.nar, b.nar) })
	for _, c := range children {
		nw.strings("entry", "(", "name", c.nar, "node")
		if err := nw.node(filepath.Join(dir, c.disk)); err != nil {
			return err
		}
		nw.strings(")")
	}
	return nil
}

func (nw *narWriter) contents(p string, size int64) error {
	nw.uint64(uint64(size))
	if nw.err != nil {
		return nw.err
	}
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	// One byte more than expected shows that the file has grown.
	n, err := io.Copy(nw.w, io.LimitReader(f, size+1))
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("file '%s' changed size while it was being read", p)
	}
	nw.pad(uint64(size))
	return nil
}
