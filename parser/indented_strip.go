// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser

import "strings"

// indStringPart is one piece of an indented string before stripIndentation (Nix parser-state.hh).
type indStringPart struct {
	pos       Pos
	text      string
	hasIndent bool
	interp    Expr
}

// stripIndentation implements Nix ParserState::stripIndentation (2.24.9).
func stripIndentation(pos Pos, parts []indStringPart) Expr {
	if len(parts) == 0 {
		return &String{node: newNode(pos)}
	}

	atStartOfLine := true
	minIndent := 1_000_000
	curIndent := 0
	for _, p := range parts {
		if p.interp != nil || !p.hasIndent {
			if atStartOfLine {
				atStartOfLine = false
				if curIndent < minIndent {
					minIndent = curIndent
				}
			}
			continue
		}
		for j := 0; j < len(p.text); j++ {
			c := p.text[j]
			if atStartOfLine {
				switch c {
				case ' ':
					curIndent++
				case '\n':
					curIndent = 0
				default:
					atStartOfLine = false
					if curIndent < minIndent {
						minIndent = curIndent
					}
				}
			} else if c == '\n' {
				atStartOfLine = true
				curIndent = 0
			}
		}
	}

	out := &ConcatStrings{node: newNode(pos), ForceString: true}
	atStartOfLine = true
	curDropped := 0

	flushString := func(partPos Pos, t string, last bool) {
		s2 := make([]byte, 0, len(t))
		for j := 0; j < len(t); j++ {
			c := t[j]
			if atStartOfLine {
				switch c {
				case ' ':
					if curDropped >= minIndent {
						s2 = append(s2, c)
					}
					curDropped++
				case '\n':
					curDropped = 0
					s2 = append(s2, c)
				default:
					atStartOfLine = false
					curDropped = 0
					s2 = append(s2, c)
				}
			} else {
				s2 = append(s2, c)
				if c == '\n' {
					atStartOfLine = true
				}
			}
		}
		s := string(s2)
		if last {
			if p := strings.LastIndexByte(s, '\n'); p >= 0 {
				tail := s[p+1:]
				allSpace := true
				for i := 0; i < len(tail); i++ {
					if tail[i] != ' ' {
						allSpace = false
						break
					}
				}
				if allSpace {
					s = s[:p+1]
				}
			}
		}
		if s != "" {
			out.add(partPos, &String{node: newNode(partPos), Text: s})
		}
	}

	for i, p := range parts {
		if p.interp != nil {
			atStartOfLine = false
			curDropped = 0
			out.add(p.pos, p.interp)
			continue
		}
		flushString(p.pos, p.text, i == len(parts)-1)
	}

	if len(out.Parts) == 0 {
		return &String{node: newNode(pos)}
	}
	// Nix returns a lone literal string as is; anything else, including a
	// lone ${x}, is coerced to a string.
	if len(out.Parts) == 1 {
		if s, ok := out.Parts[0].(*String); ok {
			return s
		}
	}
	return out
}
