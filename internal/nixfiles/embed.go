// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

// Package nixfiles has the files that Nix finds under <nix/...>.
package nixfiles

import (
	"bytes"
	"embed"
	"io/fs"
	"strings"
	"testing/fstest"
)

//go:embed all:data
var files embed.FS

// FS holds the files. In Nix each of them starts with an empty line, which counts
// for its hash and for positions in it.
var FS = func() fs.FS {
	out := fstest.MapFS{}
	entries, err := files.ReadDir("data")
	for _, e := range entries {
		var data []byte
		if data, err = files.ReadFile("data/" + e.Name()); err != nil {
			break
		}
		out[strings.TrimSpace(e.Name())] = &fstest.MapFile{Data: append([]byte("\n"), bytes.TrimPrefix(data, []byte("\n"))...), Mode: 0o444}
	}
	if err != nil {
		panic(err) // the files are part of the program
	}
	return out
}()
