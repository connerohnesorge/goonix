// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
)

// Pos is a source position, or 0 for none. It is only a number, because an
// evaluation has millions of them: every source text of the process has a
// range of its own, with one number for each byte.
type Pos uint32

// Place is a position as people read it.
type Place struct {
	File      string // «string» for source text that is not from a file
	Line, Col int
}

func (p Place) String() string { return fmt.Sprintf("%s:%d:%d", p.File, p.Line, p.Col) }

// InFile reports whether the place is in a file, and not in source text such
// as an -E argument.
func (p Place) InFile() bool { return p.File != "" && p.File != stringFile }

// stringFile is the File of places in source text that is not from a file.
const stringFile = "«string»"

// sourceLines is what is left of a source text after it is parsed.
type sourceLines struct {
	base  Pos // of the first byte
	file  string
	lines []uint32 // where each line starts
}

// sources holds the source texts by base.
var sources struct {
	sync.RWMutex
	all  []*sourceLines
	next uint64
}

// addSource gives a source text its range of positions. After 4 GiB of source
// text there are none left, and the rest of it has no positions.
func addSource(file, src string) *sourceLines {
	s := &sourceLines{file: file, lines: lineStarts(src)}
	sources.Lock()
	defer sources.Unlock()
	base := sources.next + 1
	// The end of the text has a position too.
	if last := base + uint64(len(src)); last <= math.MaxUint32 {
		s.base = Pos(base)
		sources.next = last
		sources.all = append(sources.all, s)
	}
	return s
}

// lineStarts finds the lines of a text. As in Nix, \n, \r\n and a lone \r each
// end one.
func lineStarts(src string) []uint32 {
	lines := append(make([]uint32, 0, 1+strings.Count(src, "\n")), 0)
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\r':
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			lines = append(lines, uint32(i+1))
		case '\n':
			lines = append(lines, uint32(i+1))
		}
	}
	return lines
}

func (s *sourceLines) pos(offset int) Pos {
	if s.base == 0 {
		return 0
	}
	return s.base + Pos(offset)
}

// Place finds the file, line and column of a position. All are zero for 0.
func (p Pos) Place() Place {
	if p == 0 {
		return Place{}
	}
	sources.RLock()
	all := sources.all
	sources.RUnlock()
	s := all[sort.Search(len(all), func(i int) bool { return all[i].base > p })-1]
	offset := uint32(p - s.base)
	line := sort.Search(len(s.lines), func(i int) bool { return s.lines[i] > offset })
	return Place{File: s.file, Line: line, Col: int(offset-s.lines[line-1]) + 1}
}

func (p Pos) String() string { return p.Place().String() }
