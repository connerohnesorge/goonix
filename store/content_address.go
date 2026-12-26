// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/nix-community/go-nix/pkg/nixhash"
	"github.com/nix-community/go-nix/pkg/storepath"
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
		base16 = hexSHA256([]byte("fixed:out:" + strings.TrimPrefix(ca[:len(ca)-len(digest)], "fixed:") + base16 + ":"))
	default:
		return false
	}
	want, err := makeStorePath(c, kind, base16, name)
	return err == nil && want == storePath
}

func cutLast(s, sep string) (before, after string, ok bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return "", s, false
	}
	return s[:i], s[i+len(sep):], true
}

// StorePathForText is the store path of a text file that refers to refs, as
// builtins.toFile computes it.
func (c Config) StorePathForText(name, contents string, refs ...string) (string, error) {
	return textPath(c, name, []byte(contents), slices.Clone(refs))
}

// StorePathForFilesystemPath is the store path of a copy of sourcePath.
func (c Config) StorePathForFilesystemPath(sourcePath, name string) (string, error) {
	h := sha256.New()
	if err := dumpNAR(h, sourcePath); err != nil {
		return "", err
	}
	return FixedOutputPath(c, name, "r:sha256", hex.EncodeToString(h.Sum(nil)))
}

// textPath is the store path of a file that refers to refs.
func textPath(cfg Config, name string, text []byte, refs []string) (string, error) {
	kind := "text"
	slices.Sort(refs)
	for _, ref := range slices.Compact(refs) {
		kind += ":" + ref
	}
	return makeStorePath(cfg, kind, hexSHA256(text), name)
}

// FixedOutputPath is the store path of what a hash is known of: of a file, or,
// if algo starts with r:, of its NAR.
func FixedOutputPath(cfg Config, name, algo, base16 string) (string, error) {
	switch {
	case algo == "text:sha256":
		return makeStorePath(cfg, "text", base16, name)
	case strings.HasPrefix(algo, "text:"):
		return "", fmt.Errorf("text output hash must be sha256")
	case strings.HasPrefix(algo, "git:") && algo != "git:sha1":
		return "", fmt.Errorf("Git file ingestion must use SHA-1 hash")
	case algo == "r:sha256":
		return makeStorePath(cfg, "source", base16, name)
	}
	return makeStorePath(cfg, "output:out", hexSHA256([]byte("fixed:out:"+algo+":"+base16+":")), name)
}

// makeStorePath is Nix's function of that name.
func makeStorePath(cfg Config, kind, sha256Hash, name string) (string, error) {
	sum := sha256.Sum256([]byte(kind + ":sha256:" + sha256Hash + ":" + cfg.storeDir() + ":" + name))
	return cfg.MakeAbsolute(name, nixhash.CompressHash(sum[:], storepath.PathHashSize))
}

func hexSHA256(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
