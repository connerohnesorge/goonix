// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"archive/tar"
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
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

func fetchTarball(in Attrs) (*Tree, error) { return fetchTarballWith(in, nil) }

// Tarball fetches the archive at a URL, and sends the given header to its
// server.
func Tarball(url string, header http.Header) (*Tree, error) {
	in := Attrs{"type": "tarball", "url": url}
	if err := checkCurl(in); err != nil {
		return nil, err
	}
	return fetchTarballWith(in, header)
}

func fetchTarballWith(in Attrs, header http.Header) (*Tree, error) {
	tmp, err := os.MkdirTemp("", "goonix-tarball-")
	if err != nil {
		return nil, err
	}
	tree := &Tree{Attrs: in, tmp: tmp}
	d, err := get(in["url"].(string), tmp, header)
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
	u := unpacker{dest: dest, dirs: map[string]bool{}, links: links{}}
	if err := u.archive(f); err != nil {
		return "", 0, err
	}
	if err := u.links.make(dest); err != nil {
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

// unpacker writes the entries of an archive under dest. An entry replaces an
// earlier one with the same name, and one that is in its way: a file is no
// longer there when a later entry uses it as a directory.
type unpacker struct {
	dest   string
	newest int64
	// dirs holds the directories that were made. None of them is a link.
	dirs map[string]bool
	// links holds the symbolic links. None of them has an entry under it.
	links links
}

func (u *unpacker) archive(f *os.File) error {
	magic := make([]byte, 4)
	n, err := io.ReadFull(f, magic)
	if n == 0 && err == io.EOF {
		return nil // Nix takes an empty file for an empty archive.
	}
	if err != nil && err != io.ErrUnexpectedEOF {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	switch string(magic) {
	case "PK\x03\x04", "PK\x05\x06", "PK\x07\x08":
		return u.zip(f)
	}
	r, err := decompress(f)
	if err != nil {
		return errFormat
	}
	defer r.close()
	return u.tar(r)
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
			if _, err = u.place(name); err == nil {
				err = u.links.read(name, r)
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
	if name == "" || !filepath.IsLocal(filepath.FromSlash(name)) {
		return "", fmt.Errorf("file in tarball has the bad name '%s'", name)
	}
	if err := u.dir(path.Dir(name)); err != nil {
		return "", err
	}
	delete(u.links, name)
	if u.dirs[name] {
		for dir := range u.dirs {
			if dir == name || strings.HasPrefix(dir, name+"/") {
				delete(u.dirs, dir)
			}
		}
		for link := range u.links {
			if strings.HasPrefix(link, name+"/") {
				delete(u.links, link)
			}
		}
	}
	target := filepath.Join(u.dest, filepath.FromSlash(name))
	return target, os.RemoveAll(target)
}

func (u *unpacker) dir(name string) error {
	if name == "" || name == "." || u.dirs[name] {
		return nil
	}
	target, err := u.place(name)
	if err != nil {
		return err
	}
	u.dirs[name] = true
	return os.Mkdir(target, 0o755)
}

func (u *unpacker) file(name string, r io.Reader, executable bool) error {
	target, err := u.place(name)
	if err != nil {
		return err
	}
	return writeNew(target, r, executable)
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
	if strings.HasPrefix(target, name+"/") || strings.HasPrefix(name, target+"/") {
		return fmt.Errorf("invalid hard link target '/%s' for path '/%s'", target, name)
	}
	if _, err := u.place(name); err != nil {
		return err
	}
	return u.links.copy(from, u.dest, name)
}
