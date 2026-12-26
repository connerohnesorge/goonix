// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"slices"
	"strings"

	"github.com/nix-community/go-nix/pkg/nixhash"
)

// ContentAddressed reports whether storePath is the path that ca, a content
// address as the database and binary caches have it, gives to an object with
// these references. It says nothing about what the object holds.
func (c Config) ContentAddressed(storePath, ca string, refs []string) bool {
	_, name, ok := strings.Cut(path.Base(storePath), "-")
	if !ok {
		return false
	}
	method, digest, ok := cutLast(ca, ":")
	if !ok {
		return false
	}
	method, algo, _ := cutLast(method, ":")
	h, err := nixhash.ParseAny(algo+":"+digest, nil)
	if err != nil {
		return false
	}
	base16 := h.Format(nixhash.Base16, false)
	self := slices.Contains(refs, storePath)
	refs = slices.DeleteFunc(slices.Compact(slices.Sorted(slices.Values(refs))), func(r string) bool { return r == storePath })

	kind := "output:out"
	switch {
	case method == "text" && algo == "sha256" && !self:
		kind = strings.Join(append([]string{"text"}, refs...), ":")
	case method == "fixed:r" && algo == "sha256":
		kind = strings.Join(append([]string{"source"}, refs...), ":")
		if self {
			kind += ":self"
		}
	case len(refs) > 0 || self:
		return false
	case method == "fixed" || method == "fixed:r" || method == "fixed:git" && algo == "sha1":
		inner := sha256.Sum256([]byte("fixed:out:" + strings.TrimPrefix(ca[:len(ca)-len(digest)], "fixed:") + base16 + ":"))
		base16 = hex.EncodeToString(inner[:])
	default:
		return false
	}
	want, err := makeStorePathFromHash(c, name, hashStringsModulo(kind, "sha256", base16, c.storeDir(), name))
	return err == nil && want == storePath
}

func cutLast(s, sep string) (before, after string, ok bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return "", s, false
	}
	return s[:i], s[i+len(sep):], true
}
