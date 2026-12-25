// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"encoding/binary"
	"fmt"
	"io"
	"strings"

	gonixnar "github.com/nix-community/go-nix/pkg/nar"
)

// maxNARString limits file names and link targets, which are read into memory.
const maxNARString = 1 << 16

// ReadNAR reads one NAR from r and calls visit for each file system object in
// it, parents first. The path is "/" for the root. contents holds the bytes of
// a regular file; what visit leaves unread is skipped. Only the form that Nix
// writes is accepted, down to zero padding, so that an accepted archive is the
// one that dumping the result gives. Reading stops at the end of the archive.
func ReadNAR(r io.Reader, visit func(h *gonixnar.Header, contents io.Reader) error) error {
	n := &narReader{r: r, visit: visit}
	if err := n.expect("nix-archive-1"); err != nil {
		return err
	}
	return n.node("/")
}

type narReader struct {
	r     io.Reader
	visit func(*gonixnar.Header, io.Reader) error
	buf   [8]byte
}

func badNAR(format string, args ...any) error {
	return fmt.Errorf("bad archive: "+format, args...)
}

func (n *narReader) uint64() (uint64, error) {
	if _, err := io.ReadFull(n.r, n.buf[:]); err != nil {
		return 0, unexpectedEOF(err)
	}
	return binary.LittleEndian.Uint64(n.buf[:]), nil
}

func (n *narReader) padding(size uint64) error {
	pad := n.buf[:(8-size%8)%8]
	if _, err := io.ReadFull(n.r, pad); err != nil {
		return unexpectedEOF(err)
	}
	for _, b := range pad {
		if b != 0 {
			return badNAR("non-zero padding")
		}
	}
	return nil
}

func (n *narReader) string() (string, error) {
	size, err := n.uint64()
	if err != nil {
		return "", err
	}
	if size > maxNARString {
		return "", badNAR("string is too long")
	}
	b := make([]byte, size)
	if _, err := io.ReadFull(n.r, b); err != nil {
		return "", unexpectedEOF(err)
	}
	return string(b), n.padding(size)
}

func (n *narReader) expect(want ...string) error {
	for _, w := range want {
		got, err := n.string()
		if err != nil {
			return err
		}
		if got != w {
			return badNAR("expected '%s', got '%.40q'", w, got)
		}
	}
	return nil
}

func (n *narReader) node(path string) error {
	if err := n.expect("(", "type"); err != nil {
		return err
	}
	kind, err := n.string()
	if err != nil {
		return err
	}
	switch kind {
	case "regular":
		return n.regular(path)
	case "symlink":
		if err := n.expect("target"); err != nil {
			return err
		}
		target, err := n.string()
		if err != nil {
			return err
		}
		// No file system can hold either.
		if target == "" || strings.ContainsRune(target, 0) {
			return badNAR("invalid link target %q", target)
		}
		if err := n.visit(&gonixnar.Header{Path: path, Type: gonixnar.TypeSymlink, LinkTarget: target}, nil); err != nil {
			return err
		}
		return n.expect(")")
	case "directory":
		if err := n.visit(&gonixnar.Header{Path: path, Type: gonixnar.TypeDirectory}, nil); err != nil {
			return err
		}
		return n.entries(path)
	}
	return badNAR("unknown file type %.40q", kind)
}

func (n *narReader) regular(path string) error {
	h := &gonixnar.Header{Path: path, Type: gonixnar.TypeRegular}
	tag, err := n.string()
	if err != nil {
		return err
	}
	if tag == "executable" {
		h.Executable = true
		if err := n.expect(""); err != nil {
			return err
		}
		if tag, err = n.string(); err != nil {
			return err
		}
	}
	if tag != "contents" {
		return badNAR("expected 'contents', got %.40q", tag)
	}
	size, err := n.uint64()
	if err != nil {
		return err
	}
	if h.Size = int64(size); h.Size < 0 {
		return badNAR("file is too long")
	}
	contents := &io.LimitedReader{R: n.r, N: h.Size}
	if err := n.visit(h, contents); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, contents); err != nil {
		return err
	}
	if contents.N > 0 {
		return io.ErrUnexpectedEOF
	}
	if err := n.padding(size); err != nil {
		return err
	}
	return n.expect(")")
}

func (n *narReader) entries(dir string) error {
	if dir != "/" {
		dir += "/"
	}
	prev := ""
	for {
		tag, err := n.string()
		if err != nil {
			return err
		}
		if tag == ")" {
			return nil
		}
		if tag != "entry" {
			return badNAR("expected 'entry', got %.40q", tag)
		}
		if err := n.expect("(", "name"); err != nil {
			return err
		}
		name, err := n.string()
		if err != nil {
			return err
		}
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
			return fmt.Errorf("NAR contains invalid file name '%s'", name)
		}
		if name <= prev {
			return fmt.Errorf("NAR directory is not sorted")
		}
		prev = name
		if err := n.expect("node"); err != nil {
			return err
		}
		if err := n.node(dir + name); err != nil {
			return err
		}
		if err := n.expect(")"); err != nil {
			return err
		}
	}
}

func unexpectedEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
