// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import (
	"path/filepath"
	"sort"
	"strings"
)

// refHashLen is the length of the hash part of a store path name.
const refHashLen = 32

// nixBase32Char marks the characters of Nix's base-32 alphabet, which leaves
// out e, o, u and t.
var nixBase32Char = func() (t [256]bool) {
	for _, c := range "0123456789abcdfghijklmnpqrsvwxyz" {
		t[c] = true
	}
	return t
}()

// referenceScanner is an io.Writer that finds the hash parts of candidate
// store paths in what is written to it. Like Nix's RefScanSink it looks at
// every offset, so a hash directly after another base-32 character counts.
type referenceScanner struct {
	candidates map[string][]string // hash part -> store paths
	found      map[string]bool
	tail       []byte // the last refHashLen-1 bytes written
}

func newScanner(paths []string) *referenceScanner {
	s := &referenceScanner{candidates: map[string][]string{}, found: map[string]bool{}}
	for _, p := range paths {
		hash, _, ok := strings.Cut(filepath.Base(p), "-")
		if !ok || len(hash) != refHashLen {
			continue
		}
		s.candidates[hash] = append(s.candidates[hash], p)
	}
	return s
}

func (s *referenceScanner) Write(p []byte) (int, error) {
	// A hash can start in an earlier write and end in this one.
	joined := append(s.tail, p[:min(len(p), refHashLen-1)]...)
	s.scan(joined)
	s.scan(p)
	if len(p) >= refHashLen-1 {
		joined = p
	}
	s.tail = append([]byte(nil), joined[max(0, len(joined)-(refHashLen-1)):]...)
	return len(p), nil
}

func (s *referenceScanner) scan(b []byte) {
	for i := 0; i+refHashLen <= len(b); {
		// Checking backwards skips past the last character that rules a
		// hash out, so most data is read at a fraction of its bytes.
		j := refHashLen - 1
		for j >= 0 && nixBase32Char[b[i+j]] {
			j--
		}
		if j >= 0 {
			i += j + 1
			continue
		}
		if _, ok := s.candidates[string(b[i:i+refHashLen])]; ok {
			s.found[string(b[i:i+refHashLen])] = true
		}
		i++
	}
}

// References returns the store paths found so far, sorted.
func (s *referenceScanner) References() []string {
	var out []string
	for hash := range s.found {
		out = append(out, s.candidates[hash]...)
	}
	sort.Strings(out)
	return out
}
