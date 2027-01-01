// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"path/filepath"
	"strings"

	"github.com/connerohnesorge/goonix/internal/nixconf"
)

func (p *parser) parsePath(pos Pos, t token) (Expr, error) {
	text, err := p.absPath(t)
	if err != nil {
		return nil, err
	}
	path := &Path{node: newNode(pos), Text: text}
	if p.accept(tokPathEnd) {
		return path, nil
	}
	if p.is(tokStr) && p.peek(1) != tokDollarCurly {
		p.advance() // more text only ever leads up to a ${
		_, err := p.expect(tokDollarCurly)
		return nil, err
	}
	e := &ConcatStrings{node: newNode(pos), Parts: []Expr{path}, At: []Pos{pos}}
	if err := p.parseInterpolated(1, e); err != nil {
		return nil, err
	}
	if _, err := p.expect(tokPathEnd); err != nil {
		return nil, err
	}
	return e, nil
}

// absPath makes a path literal absolute: ./a starts at the directory of the
// file, and ~/a at the home directory. The slash at the end of ./a/${b} stays.
func (p *parser) absPath(t token) (string, error) {
	if t.typ == tokHPath {
		home, err := nixconf.Home()
		if err != nil {
			return "", err
		}
		return home + t.text[1:], nil
	}
	path := t.text
	if !strings.HasPrefix(path, "/") {
		path = filepath.Join(p.dir, path)
	}
	path = filepath.Clean(path)
	if strings.HasSuffix(t.text, "/") && len(t.text) > 1 {
		path += "/"
	}
	return path, nil
}

// parseStringParts parses what is between two quotes.
func (p *parser) parseStringParts(pos Pos) (Expr, error) {
	if p.is(tokStr) && p.peek(1) != tokDollarCurly {
		return &String{node: newNode(pos), Text: p.advance().text}, nil
	}
	if !p.is(tokStr) && !p.is(tokDollarCurly) {
		return &String{node: newNode(pos)}, nil
	}
	e := &ConcatStrings{node: newNode(pos), ForceString: true}
	if err := p.parseInterpolated(0, e); err != nil {
		return nil, err
	}
	return e, nil
}

// parseInterpolated adds text and ${e} to into until something else comes.
// The rule it is part of has n symbols before these.
func (p *parser) parseInterpolated(n int, into *ConcatStrings) error {
	first := len(into.Parts)
	for {
		at := p.here()
		switch {
		case p.is(tokStr):
			into.add(at, &String{node: newNode(at), Text: p.advance().text})
		case p.is(tokDollarCurly):
			e, err := nested(p, n+min(len(into.Parts)-first, 1), p.parseInterpolation)
			if err != nil {
				return err
			}
			into.add(at, e)
		default:
			return nil
		}
	}
}

func (p *parser) parseInterpolation() (Expr, error) {
	if _, err := p.expect(tokDollarCurly); err != nil {
		return nil, err
	}
	e, err := nested(p, 1, p.parseExpr)
	if err != nil {
		return nil, err
	}
	_, err = p.expect('}')
	return e, err
}

func (p *parser) parseIndString(pos Pos) (Expr, error) {
	var parts []indStringPart
	for {
		switch {
		case p.is(tokIndStr):
			at := p.here()
			t := p.advance()
			parts = append(parts, indStringPart{pos: at, text: t.text, hasIndent: t.indent})
		case p.is(tokDollarCurly):
			at := p.here()
			e, err := nested(p, 2, p.parseInterpolation)
			if err != nil {
				return nil, err
			}
			parts = append(parts, indStringPart{pos: at, interp: e})
		default:
			// The lexer ends the text at a ${, at '' or at the end of the file.
			if !p.accept(tokIndClose) {
				return nil, p.errorAt(p.cur().start, "syntax error, unexpected %s, expecting IND_STR or DOLLAR_CURLY or IND_STRING_CLOSE", p.cur().typ)
			}
			return stripIndentation(pos, parts), nil
		}
	}
}
