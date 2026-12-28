// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

// Package fetch gets source trees the way the fetchers of Nix 2.24.9 do: Git
// and Mercurial repositories, tarballs and single files.
package fetch

import (
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/nix-community/go-nix/pkg/nixhash"

	"github.com/connerohnesorge/goonix/internal/store"
)

// Attrs are the attributes that describe an input, such as its type, url and
// rev. A value is a string, an int64 or a bool.
type Attrs map[string]any

// Str is the string attribute name. The result is false if it is not set.
func (a Attrs) Str(name string) (string, bool, error) {
	switch v := a[name].(type) {
	case nil:
		return "", false, nil
	case string:
		return v, true, nil
	default:
		return "", false, fmt.Errorf("input attribute '%s' is not a string %s", name, a.json())
	}
}

// NeedStr is the string attribute name, which must be set.
func (a Attrs) NeedStr(name string) (string, error) {
	s, ok, err := a.Str(name)
	if err == nil && !ok {
		err = fmt.Errorf("input attribute '%s' is missing", name)
	}
	return s, err
}

// Int is the integer attribute name. The result is false if it is not set.
func (a Attrs) Int(name string) (int64, bool, error) {
	switch v := a[name].(type) {
	case nil:
		return 0, false, nil
	case int64:
		return v, true, nil
	default:
		return 0, false, fmt.Errorf("input attribute '%s' is not an integer", name)
	}
}

// Bool is the Boolean attribute name, false if it is not set.
func (a Attrs) Bool(name string) (bool, error) {
	switch v := a[name].(type) {
	case nil:
		return false, nil
	case bool:
		return v, nil
	default:
		return false, fmt.Errorf("input attribute '%s' is not a Boolean", name)
	}
}

// Rev is the attribute rev in base 16, or "" if it is not set. A hash that
// does not name its algorithm is a SHA-1 hash.
func (a Attrs) Rev() (string, error) {
	s, ok, err := a.Str("rev")
	if err != nil || !ok {
		return "", err
	}
	h, err := store.ParseHash(s)
	if err != nil {
		sha1 := nixhash.SHA1
		if h, err = store.ParseHashAlgo(s, &sha1); err != nil {
			return "", fmt.Errorf("hash '%s' has wrong length for hash algorithm 'sha1'", s)
		}
	}
	return h.Format(nixhash.Base16, false), nil
}

// NarHash is the attribute narHash as an SRI hash, or "" if it is not set. An
// empty hash stands for one that never matches.
func (a Attrs) NarHash() (string, error) {
	s, ok, err := a.Str("narHash")
	if err != nil || !ok {
		return "", err
	}
	if s == "" {
		zero, err := nixhash.NewHash(nixhash.SHA256, make([]byte, 32))
		if err != nil {
			return "", err
		}
		return zero.Format(nixhash.SRI, true), nil
	}
	if !strings.Contains(s, "-") {
		return "", fmt.Errorf("hash '%s' is not SRI", s)
	}
	h, err := store.ParseHash(s)
	if err != nil {
		return "", err
	}
	if h.Algo() != nixhash.SHA256 {
		return "", fmt.Errorf("narHash must use SHA-256")
	}
	return h.Format(nixhash.SRI, true), nil
}

// Name is the name that the tree gets in the store.
func (a Attrs) Name() string {
	if name, ok, err := a.Str("name"); ok && err == nil {
		return name
	}
	return "source"
}

func (a Attrs) json() string {
	b, err := json.Marshal(a)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func (a Attrs) clone() Attrs {
	out := make(Attrs, len(a))
	for k, v := range a {
		out[k] = v
	}
	return out
}

// Tree is a fetched source tree.
type Tree struct {
	// Path is the directory or file with the contents. It is only valid until
	// Close.
	Path string
	// Attrs are the attributes of the input, with those that the fetch found
	// out, such as rev and lastModified.
	Attrs Attrs

	tmp string
}

// Close removes the files of the tree.
func (t *Tree) Close() {
	if t.tmp != "" {
		os.RemoveAll(t.tmp)
	}
}

// scheme is one type of input.
type scheme struct {
	allowed []string
	// check reports a wrong attribute.
	check func(Attrs) error
	fetch func(Attrs) (*Tree, error)
	// url shows the input in messages.
	url func(Attrs) string
}

var schemes map[string]scheme

func init() {
	schemes = map[string]scheme{
		"git": {
			allowed: []string{
				"url", "ref", "rev", "shallow", "submodules", "exportIgnore", "lastModified", "revCount", "narHash",
				"allRefs", "name", "dirtyRev", "dirtyShortRev", "verifyCommit", "keytype", "publicKey", "publicKeys",
			},
			check: checkGit, fetch: fetchGit, url: gitInputURL,
		},
		"hg": {
			allowed: []string{"url", "ref", "rev", "revCount", "narHash", "name"},
			check:   checkHg, fetch: fetchHg, url: hgInputURL,
		},
		"tarball": {allowed: curlAttrs, check: checkCurl, fetch: fetchTarball, url: curlInputURL},
		"file":    {allowed: curlAttrs, check: checkCurl, fetch: fetchFile, url: curlInputURL},
	}
}

// Check reports the first thing that is wrong with the attributes of an input.
func Check(in Attrs) error {
	typ, err := in.NeedStr("type")
	if err != nil {
		return err
	}
	s, ok := schemes[typ]
	if !ok {
		return fmt.Errorf("cannot show unsupported input '%s'", in.json())
	}
	if err := CheckNames(in, typ, s.allowed); err != nil {
		return err
	}
	if err := s.check(in); err != nil {
		return err
	}
	if _, _, err := in.Str("ref"); err != nil {
		return err
	}
	for _, name := range []string{"revCount", "lastModified"} {
		if _, _, err := in.Int(name); err != nil {
			return err
		}
	}
	return nil
}

// CheckNames reports an attribute that is not one of allowed.
func CheckNames(in Attrs, typ string, allowed []string) error {
	known := map[string]bool{"type": true}
	for _, name := range allowed {
		known[name] = true
	}
	for _, name := range sortedKeys(in) {
		if !known[name] {
			return fmt.Errorf("input attribute '%s' not supported by scheme '%s'", name, typ)
		}
	}
	return nil
}

// Fetch gets the tree of an input that passes Check. The caller must close the
// tree. The locks of the input are not compared with the tree: see CheckLocks.
func Fetch(in Attrs) (*Tree, error) {
	if err := Check(in); err != nil {
		return nil, err
	}
	return schemes[in["type"].(string)].fetch(in.clone())
}

// URL shows an input the way Nix's messages do.
func URL(in Attrs) string {
	typ, _ := in["type"].(string)
	if s, ok := schemes[typ]; ok {
		return s.url(in)
	}
	return in.json()
}

// CheckLocks compares what the caller said about an input with what the fetch
// found, narHash included. show is URL or its like, for messages.
func CheckLocks(specified, final Attrs, show func(Attrs) string) error {
	want, err := specified.NarHash()
	if err != nil {
		return err
	}
	if got, _ := final.NarHash(); want != "" && got != want {
		return fmt.Errorf("NAR hash mismatch in input '%s', expected '%s' but got '%s'", show(specified), want, got)
	}
	mismatch := func(name string, want any) error {
		return fmt.Errorf("'%s' attribute mismatch in input '%s', expected %v", name, show(final), want)
	}
	for _, name := range []string{"lastModified", "rev", "revCount"} {
		if name == "rev" {
			want, err := specified.Rev()
			if err != nil {
				return err
			}
			if got, _ := final.Rev(); want != "" && got != want {
				return mismatch(name, want)
			}
			continue
		}
		want, ok, err := specified.Int(name)
		if err != nil {
			return err
		}
		if got, has, _ := final.Int(name); ok && (!has || got != want) {
			return mismatch(name, want)
		}
	}
	return nil
}

// cacheDir is the directory where goonix keeps repositories between runs.
func cacheDir() (string, error) {
	dir := os.Getenv("XDG_CACHE_HOME")
	if dir == "" {
		var err error
		if dir, err = os.UserCacheDir(); err != nil {
			// HOME is not set, as in some services.
			u, uerr := user.Current()
			if uerr != nil || u.HomeDir == "" {
				return "", err
			}
			dir = filepath.Join(u.HomeDir, ".cache")
		}
	}
	return filepath.Join(dir, "goonix"), nil
}

func warn(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "warning: "+format+"\n", args...)
}
