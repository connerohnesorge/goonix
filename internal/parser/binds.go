// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package parser

import (
	"slices"
)

func (p *parser) parseBraces() (*AttrSet, error) {
	if _, err := p.expect('{'); err != nil {
		return nil, err
	}
	return p.parseBinds('}')
}

// parseBinds parses bindings up to and with the token end.
func (p *parser) parseBinds(end tokenType) (*AttrSet, error) {
	set := &AttrSet{node: newNode(p.pos(p.lexer.tokens[p.i-1].start))}
	for !p.accept(end) {
		if p.is(tokInherit) {
			inh, err := p.parseInherit()
			if err != nil {
				return nil, err
			}
			if err := addInherit(set, *inh, false); err != nil {
				return nil, err
			}
			continue
		}
		if !p.atAttrName() {
			return nil, p.unexpected()
		}
		pos := p.here()
		path, err := nested(p, 2, p.parseAttrPath)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect('='); err != nil {
			return nil, err
		}
		val, err := nested(p, 4, p.parseExpr)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(';'); err != nil {
			return nil, err
		}
		if err := addAttr(set, path, val, pos); err != nil {
			return nil, err
		}
	}
	set.Binds = slices.Clone(set.Binds) // without the space for more
	return set, nil
}

func (p *parser) parseInherit() (*Inherit, error) {
	inh := &Inherit{Pos: p.here()}
	p.advance()
	if p.accept('(') {
		var err error
		if inh.From, err = nested(p, 4, p.parseExpr); err != nil {
			return nil, err
		}
		if _, err := p.expect(')'); err != nil {
			return nil, err
		}
	}
	for p.atAttrName() {
		name, err := p.parseAttrName()
		if err != nil {
			return nil, err
		}
		if name.Expr != nil {
			return nil, errorAt(name.Pos, "dynamic attributes not allowed in inherit")
		}
		inh.Names = append(inh.Names, name)
	}
	_, err := p.expect(';')
	return inh, err
}

func (p *parser) parseAttrPath() ([]AttrName, error) {
	var path []AttrName
	for {
		name, err := nested(p, 2*min(len(path), 1), p.parseAttrName)
		if err != nil {
			return nil, err
		}
		path = append(path, name)
		if !p.accept('.') {
			return slices.Clip(path), nil
		}
	}
}

func (p *parser) atAttrName() bool {
	return p.is(tokID) || p.is(tokOrKW) || p.is('"') || p.is(tokDollarCurly)
}

// parseAttrName parses a, "a" and ${e}. A string without interpolations gives
// a static name in either form.
func (p *parser) parseAttrName() (AttrName, error) {
	pos := p.here()
	var e Expr
	var err error
	switch {
	case p.is(tokID), p.is(tokOrKW):
		return AttrName{Name: p.advance().text, Pos: pos}, nil
	case p.accept('"'):
		if e, err = nested(p, 1, func() (Expr, error) { return p.parseStringParts(pos) }); err == nil {
			_, err = p.expect('"')
		}
	case p.is(tokDollarCurly):
		e, err = p.parseInterpolation()
	default:
		err = p.unexpected()
	}
	if err != nil {
		return AttrName{}, err
	}
	if s, ok := e.(*String); ok {
		return AttrName{Name: s.Text, Pos: pos}, nil
	}
	return AttrName{Expr: e, Pos: pos}, nil
}
