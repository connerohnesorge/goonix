// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import (
	"crypto/sha256"
	"io"

	"github.com/nix-community/go-nix/pkg/nixbase32"

	"github.com/connerohnesorge/goonix/internal/store"
)

// NarHashAndSize computes the nixbase32 SHA-256 and byte length of path's NAR encoding.
func NarHashAndSize(path string) (hash string, size int64, err error) {
	h := sha256.New()
	n := &countingWriter{w: h}
	if err := store.DumpPath(n, path); err != nil {
		return "", 0, err
	}
	return nixbase32.EncodeToString(h.Sum(nil)), n.n, nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
