// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package testutil

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A node is one entry of a fixture tree. The zero value is an empty file.
type node struct {
	path string // relative to the tree, "" for the tree itself
	data string
	link string
	dir  bool
	mode os.FileMode // 0 means 0644, or 0755 for a directory
}

// WriteTrees writes a fixed set of files, symlinks and directories under a new
// directory and returns their paths. Each base name is a valid store path
// name. They cover what a NAR and the store have to get right: padding, entry
// order, unusual names, modes, links and empty or deep directories.
func WriteTrees(t testing.TB) []string {
	t.Helper()
	trees := map[string][]node{
		"empty-file":     {{}},
		"executable":     {{data: "#!/bin/sh\n", mode: 0o755}},
		"owner-only-x":   {{data: "x", mode: 0o700}},
		"group-only-x":   {{data: "x", mode: 0o654}},
		"unreadable":     {{data: "x", mode: 0o600}},
		"link-dangling":  {{link: "nowhere"}},
		"link-absolute":  {{link: "/nix/store/does-not-exist"}},
		"link-long":      {{link: strings.Repeat("../", 300) + "x"}},
		"empty-dir":      {{dir: true}},
		"dir-mode":       {{dir: true, mode: 0o700}, {path: "sub", dir: true, mode: 0o711}},
		"big":            {{data: string(bytes.Repeat([]byte("0123456789abcdef"), 40000))}},
		"binary":         {{data: "\x00\xff\r\n\x00"}},
		"nested-empty":   {{path: "a/b/c/d/e/f", dir: true}},
		"deep":           {{path: strings.Repeat("d/", 20) + "f", data: "deep"}},
		"order":          {{path: "a", dir: true}, {path: "a.b"}, {path: "a-b"}, {path: "a b"}, {path: "A"}, {path: "aa"}, {path: "a0"}, {path: "_"}, {path: "a/z"}},
		"order-subdir":   {{path: "foo/x"}, {path: "foo.d/x"}, {path: "foo-bar"}, {path: "foo0"}},
		"spaces":         {{path: " leading"}, {path: "trailing "}, {path: "in side"}},
		"dots":           {{path: "..."}, {path: ".hidden"}, {path: "..x"}},
		"shell-chars":    {{path: "$x"}, {path: "`y`"}, {path: "*"}, {path: "?"}, {path: "a'b\"c"}, {path: "\\"}},
		"newline":        {{path: "a\nb"}, {path: "tab\t"}},
		"unicode":        {{path: "é"}, {path: "e\u0301"}, {path: "日本"}, {path: "z"}},
		"not-utf8":       {{path: "\xff\xfe"}, {path: "\x80"}, {path: "~"}},
		"long-name":      {{path: strings.Repeat("n", 255)}},
		"links":          {{path: "f", data: "f"}, {path: "to-file", link: "f"}, {path: "to-dir", link: "d"}, {path: "d/up", link: "../f"}, {path: "self", link: "self"}},
		"mixed-modes":    {{path: "r", mode: 0o444}, {path: "x", mode: 0o555}, {path: "w", mode: 0o666}, {path: "all", mode: 0o777}},
		"case":           {{path: "Makefile"}, {path: "makefile"}, {path: "MAKEFILE"}},
		"same-content":   {{path: "1", data: "same"}, {path: "2", data: "same"}},
		"name+with=all?": {{path: "f"}},
		"1.0_x-y":        {{path: "f"}},
	}
	var many []node
	for i := range 300 {
		many = append(many, node{path: fmt.Sprintf("dir%d/file%d", i%17, i), data: strings.Repeat("x", i)})
	}
	trees["many"] = many
	// Strings in a NAR are padded to 8 bytes, names and link targets too.
	for n := 1; n <= 9; n++ {
		s := strings.Repeat("p", n)
		trees[fmt.Sprintf("padding-%d", n)] = []node{{data: s}}
		trees[fmt.Sprintf("name-padding-%d", n)] = []node{{path: s, data: s}, {path: "l", link: s}}
	}
	// Around the size of a copy buffer.
	for _, n := range []int{4095, 4096, 4097, 32767, 32768, 32769, 65535, 65536, 65537} {
		trees[fmt.Sprintf("size-%d", n)] = []node{{data: strings.Repeat("s", n)}}
	}

	root := t.TempDir()
	var out []string
	for name, nodes := range trees {
		tree := filepath.Join(root, name)
		out = append(out, tree)
		for _, n := range nodes {
			writeNode(t, tree, n)
		}
	}
	return out
}

func writeNode(t testing.TB, tree string, n node) {
	t.Helper()
	p := tree
	if n.path != "" {
		// Not filepath.Join, which would clean the name.
		p += "/" + n.path
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	var err error
	mode := n.mode
	switch {
	case n.link != "":
		if err := os.Symlink(n.link, p); err != nil {
			t.Fatal(err)
		}
		return
	case n.dir:
		if mode == 0 {
			mode = 0o755
		}
		err = os.MkdirAll(p, 0o755)
	default:
		if mode == 0 {
			mode = 0o644
		}
		err = os.WriteFile(p, []byte(n.data), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	// The umask does not apply to chmod.
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}
