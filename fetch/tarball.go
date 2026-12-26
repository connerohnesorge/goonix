// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

var errFormat = errors.New("Failed to open archive (Unrecognized archive format)")

// CurlURLAttrs are the attributes of an http, https or file URL, with
// tarball+ or file+ before it or not. Parameters with the name of an attribute
// are for Nix and not for the server.
func CurlURLAttrs(raw string) (Attrs, error) {
	u, err := parseURL(raw)
	if err != nil {
		return nil, err
	}
	out := Attrs{"type": "tarball"}
	if app, _, ok := strings.Cut(u.scheme, "+"); ok {
		out["type"] = app
	}
	u.scheme = u.transport()
	for _, name := range []string{"narHash", "rev"} {
		if v, ok := u.query[name]; ok {
			out[name] = v
		}
	}
	for _, name := range []string{"revCount", "lastModified"} {
		if n, err := strconv.ParseInt(u.query[name], 10, 64); err == nil {
			out[name] = n
		}
	}
	for _, name := range curlAttrs {
		delete(u.query, name)
	}
	out["url"] = u.String()
	return out, nil
}

func fetchTarball(in Attrs) (*Tree, error) {
	tmp, err := os.MkdirTemp("", "goonix-tarball-")
	if err != nil {
		return nil, err
	}
	tree := &Tree{Attrs: in, tmp: tmp}
	d, err := get(in["url"].(string), tmp)
	if err != nil {
		tree.Close()
		return nil, fmt.Errorf("Failed to open archive (Source threw exception: error: %s)", strings.TrimSpace(err.Error()))
	}
	var lastModified int64
	if tree.Path, lastModified, err = Unpack(d.path, filepath.Join(tmp, "tree")); err != nil {
		tree.Close()
		return nil, err
	}
	if d.immutable != "" {
		// The server named the URL of this version, which can say more
		// about it.
		if tree.Attrs, err = CurlURLAttrs(d.immutable); err == nil && tree.Attrs["type"] != "tarball" {
			err = errors.New("tarball 'Link' headers that redirect to non-tarball URLs are not supported")
		}
		if err != nil {
			tree.Close()
			return nil, err
		}
	}
	if _, ok := tree.Attrs["lastModified"]; !ok && lastModified != 0 {
		tree.Attrs["lastModified"] = lastModified
	}
	return tree, nil
}

// Unpack unpacks an archive into the directory dest, which it makes. The
// result is the directory with the contents, which is the one directory in
// dest if there is nothing else, and the time of the newest entry.
func Unpack(archive, dest string) (string, int64, error) {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return "", 0, err
	}
	f, err := os.Open(archive)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	u := unpacker{dest: dest, links: map[string]string{}}
	if err := u.archive(f); err != nil {
		return "", 0, err
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		return "", 0, err
	}
	if len(entries) == 1 && entries[0].IsDir() {
		dest = filepath.Join(dest, entries[0].Name())
	}
	return dest, u.newest, nil
}

// unpacker writes the entries of an archive under dest.
type unpacker struct {
	dest   string
	newest int64
	// links holds the symbolic links, which are made last: no entry is
	// written through one.
	links map[string]string
}

func (u *unpacker) archive(f *os.File) error {
	r := bufio.NewReaderSize(f, 64<<10)
	magic, err := r.Peek(6)
	if len(magic) == 0 {
		// Nix takes an empty file for an empty archive.
		if err == io.EOF {
			return nil
		}
		return err
	}
	if bytes.HasPrefix(magic, []byte("PK")) {
		if err := u.zip(f); err != nil {
			return err
		}
		return u.makeLinks()
	}
	var tarball io.Reader = r
	switch {
	case bytes.HasPrefix(magic, []byte{0x1f, 0x8b}):
		gz, err := gzip.NewReader(r)
		if err != nil {
			return errFormat
		}
		tarball = gz
	case bytes.HasPrefix(magic, []byte("BZh")):
		tarball = bzip2.NewReader(r)
	case bytes.Equal(magic, []byte{0xfd, '7', 'z', 'X', 'Z', 0}):
		if tarball, err = xz.NewReader(r); err != nil {
			return errFormat
		}
	case bytes.HasPrefix(magic, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		zr, err := zstd.NewReader(r)
		if err != nil {
			return errFormat
		}
		defer zr.Close()
		tarball = zr
	}
	if err := u.tar(tarball); err != nil {
		return err
	}
	return u.makeLinks()
}

func (u *unpacker) tar(r io.Reader) error {
	tr := tar.NewReader(r)
	for first := true; ; first = false {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			if first {
				return errFormat
			}
			return err
		}
		if hdr.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		u.newest = max(u.newest, hdr.ModTime.Unix())
		name := entryName(hdr.Name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = u.dir(name)
		case tar.TypeReg, tar.TypeRegA, tar.TypeCont, tar.TypeGNUSparse: //nolint:staticcheck // old archives have TypeRegA
			err = u.file(name, tr, hdr.Mode&0o100 != 0)
		case tar.TypeSymlink:
			err = u.symlink(name, hdr.Linkname)
		case tar.TypeLink:
			err = u.hardLink(name, entryName(hdr.Linkname))
		default:
			// The number is the file type of stat.
			kind := map[byte]int{tar.TypeFifo: 0o010000, tar.TypeChar: 0o020000, tar.TypeBlock: 0o060000}[hdr.Typeflag]
			err = fmt.Errorf("file '%s' in tarball has unsupported file type %d", hdr.Name, kind)
		}
		if err != nil {
			return err
		}
	}
}

func (u *unpacker) zip(f *os.File) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return errFormat
	}
	for _, e := range zr.File {
		u.newest = max(u.newest, e.Modified.Unix())
		name := entryName(e.Name)
		mode := e.Mode()
		if mode.IsDir() {
			if err := u.dir(name); err != nil {
				return err
			}
			continue
		}
		r, err := e.Open()
		if err != nil {
			return err
		}
		switch {
		case mode&os.ModeSymlink != 0:
			var target []byte
			if target, err = io.ReadAll(r); err == nil {
				err = u.symlink(name, string(target))
			}
		case mode.IsRegular():
			err = u.file(name, r, mode&0o100 != 0)
		default:
			err = fmt.Errorf("file '%s' in tarball has unsupported file type %v", e.Name, mode.Type())
		}
		if err := errors.Join(err, r.Close()); err != nil {
			return err
		}
	}
	return nil
}

// entryName is the place of an entry in the tree. Like in Nix, the tree is
// the root: ".." does not lead out of it.
func entryName(name string) string {
	return strings.TrimPrefix(path.Clean("/"+name), "/")
}

// place makes the directory for an entry and removes what the entry replaces.
func (u *unpacker) place(name string) (string, error) {
	target := filepath.Join(u.dest, filepath.FromSlash(name))
	if name == "" || !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", fmt.Errorf("file in tarball has the bad name '%s'", name)
	}
	if err := u.dir(path.Dir(name)); err != nil {
		return "", err
	}
	delete(u.links, name)
	return target, os.RemoveAll(target)
}

func (u *unpacker) dir(name string) error {
	if name == "" || name == "." {
		return nil
	}
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return fmt.Errorf("directory in tarball has the bad name '%s'", name)
	}
	return os.MkdirAll(filepath.Join(u.dest, filepath.FromSlash(name)), 0o755)
}

func (u *unpacker) file(name string, r io.Reader, executable bool) error {
	target, err := u.place(name)
	if err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if executable {
		perm = 0o755
	}
	return writeNew(target, r, perm)
}

func (u *unpacker) symlink(name, target string) error {
	if _, err := u.place(name); err != nil {
		return err
	}
	u.links[name] = target
	return nil
}

// hardLink makes name the same as target, an earlier entry.
func (u *unpacker) hardLink(name, target string) error {
	if link, ok := u.links[target]; ok {
		return u.symlink(name, link)
	}
	from := filepath.Join(u.dest, filepath.FromSlash(target))
	info, err := os.Lstat(from)
	if target == "" || err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("cannot find hard link target '/%s' for path '/%s'", target, name)
	}
	if name == target {
		return nil
	}
	to, err := u.place(name)
	if err != nil {
		return err
	}
	return copyFile(from, to)
}

func (u *unpacker) makeLinks() error {
	for _, name := range sortedKeys(u.links) {
		if err := os.Symlink(u.links[name], filepath.Join(u.dest, filepath.FromSlash(name))); err != nil {
			return err
		}
	}
	return nil
}
