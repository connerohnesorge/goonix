// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package substituter

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"time"
)

// How long an answer of the cache is reused. These are Nix's
// narinfo-cache-positive-ttl and narinfo-cache-negative-ttl.
const (
	positiveTTL = 30 * 24 * time.Hour
	negativeTTL = time.Hour
)

// narInfoCache keeps the narinfo files of one binary cache in a directory of
// the store. An empty file stands for a path that the cache does not have.
// What is read from it is checked like a new answer, signatures included.
type narInfoCache struct{ dir string }

func newNarInfoCache(storeRoot, cacheURL string) narInfoCache {
	sum := sha256.Sum256([]byte(cacheURL))
	return narInfoCache{filepath.Join(storeRoot, "narinfo", hex.EncodeToString(sum[:16]))}
}

// get returns the remembered answer for a file. text is empty when the cache
// did not have it.
func (n narInfoCache) get(file string) (text string, ok bool) {
	p := filepath.Join(n.dir, file)
	fi, err := os.Stat(p)
	if err != nil {
		return "", false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	ttl := positiveTTL
	if len(b) == 0 {
		ttl = negativeTTL
	}
	age := time.Since(fi.ModTime())
	return string(b), age >= 0 && age < ttl
}

// put remembers an answer. Failing to is not an error: the next run asks the
// cache again.
func (n narInfoCache) put(file, text string) {
	if err := os.MkdirAll(n.dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(n.dir, ".tmp-")
	if err != nil {
		return
	}
	_, err = tmp.WriteString(text)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(n.dir, file))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
}

func (n narInfoCache) forget(file string) { _ = os.Remove(filepath.Join(n.dir, file)) }
