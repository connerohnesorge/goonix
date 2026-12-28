// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"io"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

// maxFilters is how many times a file can be compressed.
const maxFilters = 25

// decompressor undoes all compressions of a file, which it knows by their
// first bytes.
type decompressor struct {
	*bufio.Reader
	// layers is how many there were.
	layers int
	close  func()
}

func decompress(r io.Reader) (*decompressor, error) {
	d := &decompressor{Reader: bufio.NewReaderSize(r, 64<<10), close: func() {}}
	for ; d.layers < maxFilters; d.layers++ {
		magic, _ := d.Peek(6)
		var next io.Reader
		var err error
		switch {
		case bytes.HasPrefix(magic, []byte{0x1f, 0x8b}):
			next, err = gzip.NewReader(d.Reader)
		case bytes.HasPrefix(magic, []byte("BZh")):
			next = bzip2.NewReader(d.Reader)
		case bytes.Equal(magic, []byte{0xfd, '7', 'z', 'X', 'Z', 0}):
			next, err = xz.NewReader(d.Reader)
		case bytes.HasPrefix(magic, []byte{0x28, 0xb5, 0x2f, 0xfd}):
			var zr *zstd.Decoder
			if zr, err = zstd.NewReader(d.Reader); err == nil {
				next = zr
				inner := d.close
				d.close = func() { zr.Close(); inner() }
			}
		default:
			return d, nil
		}
		if err != nil {
			d.close()
			return nil, err
		}
		d.Reader = bufio.NewReaderSize(next, 64<<10)
	}
	d.close()
	return nil, errors.New("too many compressions")
}
