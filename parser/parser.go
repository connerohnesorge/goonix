// Copyright 2026 The goonix authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package parser

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/internal/nixconf"
)

// Feature is syntax that Nix has behind an experimental feature of that name.
type Feature string

// PipeOperators are the operators <| and |>, which call functions.
const PipeOperators Feature = "pipe-operators"

// ParseString parses a Nix expression from source text. Its relative paths
// start at the current directory.
func ParseString(src string, features ...Feature) (Expr, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	// Getwd trusts $PWD, which can have symlinks. Nix does not.
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		return nil, err
	}
	return parse(newSource(stringFile, src), dir, features)
}

// Error says what is wrong with the text at a position.
type Error struct {
	Pos Pos
	Msg string
}

func (e *Error) Error() string { return e.Pos.String() + ": " + e.Msg }

func errorAt(pos Pos, format string, args ...any) error {
	return &Error{Pos: pos, Msg: fmt.Sprintf(format, args...)}
}

// ParseFile parses a Nix expression from a file.
func ParseFile(path string, features ...Feature) (Expr, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	return ParseSource(abs, string(src), features...)
}

// ParseSource parses text as if it were the file with the absolute path file.
func ParseSource(file, text string, features ...Feature) (Expr, error) {
	return parse(newSource(file, text), filepath.Dir(file), features)
}

// parse parses src, whose relative paths start at dir.
func parse(src *source, dir string, features []Feature) (Expr, error) {
	src.pipes = slices.Contains(features, PipeOperators)
	p := &parser{source: src, dir: dir, lexer: newLexer(src)}
	p.lexer.more()
	expr, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(tokEOF); err != nil {
		return nil, err
	}
	return expr, nil
}

// maxStack is how many symbols Nix's Bison parser keeps on its stack before it
// gives up with "memory exhausted". Counting them here refuses the same
// expressions, but for a few symbols: Bison needs more room where it cannot
// tell yet if a { starts a function or a set.
const maxStack = 9996

// parser is a recursive-descent parser for the grammar in Nix's parser.y.
type parser struct {
	*source
	dir   string
	lexer *lexer // its error is reported if the parser gets as far as tokBad
	i     int    // of the current one of the lexer's tokens
	stack int    // symbols of unfinished rules, as Bison would have them
}

func (p *parser) cur() token { return p.lexer.tokens[p.i] }

func (p *parser) is(typ tokenType) bool { return p.lexer.tokens[p.i].typ == typ }

// peek is the type of the token n places ahead, where n is at most maxPeek.
func (p *parser) peek(n int) tokenType {
	return p.lexer.tokens[min(p.i+n, len(p.lexer.tokens)-1)].typ
}

const maxPeek = 2

func (p *parser) advance() token {
	l := p.lexer
	t := l.tokens[p.i]
	if p.i+1+maxPeek >= len(l.tokens) && !l.done {
		// The token before the current one stays, see parseBinds.
		l.tokens = l.tokens[:copy(l.tokens, l.tokens[p.i:])]
		p.i = 0
		l.more()
	}
	if p.i < len(l.tokens)-1 {
		p.i++
	}
	return t
}

// accept moves past the current token if it is a typ.
func (p *parser) accept(typ tokenType) bool {
	if p.is(typ) {
		p.advance()
		return true
	}
	return false
}

func (p *parser) expect(typ tokenType) (token, error) {
	if p.is(tokBad) {
		return token{}, p.lexer.err
	}
	if !p.is(typ) {
		return token{}, p.errorAt(p.cur().start, "syntax error, unexpected %s, expecting %s", p.cur().typ, typ)
	}
	return p.advance(), nil
}

func (p *parser) unexpected() error {
	if p.is(tokBad) {
		return p.lexer.err
	}
	return p.errorAt(p.cur().start, "syntax error, unexpected %s", p.cur().typ)
}

// here is the position of the current token.
func (p *parser) here() Pos { return p.pos(p.cur().start) }

// nested runs parse, which is one of the methods below, in a rule that has n
// symbols before it.
func nested[T any](p *parser, n int, parse func() (T, error)) (T, error) {
	if p.stack += n; p.stack > maxStack {
		var none T
		return none, p.errorAt(p.cur().start, "memory exhausted")
	}
	v, err := parse()
	p.stack -= n
	return v, err
}

// parseExpr parses a function, or something that extends as far to the right
// as a function does.
func (p *parser) parseExpr() (Expr, error) {
	switch p.cur().typ {
	case tokID:
		if next := p.peek(1); next == ':' || next == '@' {
			return p.parseLambda()
		}
	case '{':
		if p.atFormals() {
			return p.parseLambda()
		}
	case tokAssert:
		pos := p.here()
		p.advance()
		cond, body, err := p.parsePair(';')
		if err != nil {
			return nil, err
		}
		return &Assert{P: pos, Cond: cond, Body: body}, nil
	case tokWith:
		pos := p.here()
		p.advance()
		attrs, body, err := p.parsePair(';')
		if err != nil {
			return nil, err
		}
		return &With{P: pos, Attrs: attrs, Body: body}, nil
	case tokLet:
		if p.peek(1) != '{' {
			return p.parseLet()
		}
	case tokIf:
		pos := p.here()
		p.advance()
		cond, then, err := p.parsePair(tokThen)
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(tokElse); err != nil {
			return nil, err
		}
		els, err := nested(p, 5, p.parseExpr)
		if err != nil {
			return nil, err
		}
		return &If{P: pos, Cond: cond, Then: then, Else: els}, nil
	}
	return p.parsePipes()
}

// parsePipes parses a |> f |> g, which is g (f a), or g <| f <| a. They do not
// mix.
func (p *parser) parsePipes() (Expr, error) {
	left, err := p.parseOp(precImpl)
	if err != nil {
		return nil, err
	}
	if p.is(tokPipeFrom) {
		return p.parsePipeFrom(left)
	}
	for p.is(tokPipeInto) {
		pos := p.here()
		p.advance()
		f, err := nested(p, 2, func() (Expr, error) { return p.parseOp(precImpl) })
		if err != nil {
			return nil, err
		}
		left = addArg(pos, f, left)
	}
	return left, nil
}

// parsePipeFrom parses the <| after f and what follows it.
func (p *parser) parsePipeFrom(f Expr) (Expr, error) {
	pos := p.here()
	p.advance()
	arg, err := nested(p, 2, func() (Expr, error) {
		arg, err := p.parseOp(precImpl)
		if err == nil && p.is(tokPipeFrom) {
			return p.parsePipeFrom(arg)
		}
		return arg, err
	})
	if err != nil {
		return nil, err
	}
	return addArg(pos, f, arg), nil
}

// addArg calls f with arg. As in Nix, the argument joins a call that is already
// there, even one that an operator made: (a - b) c is __sub a b c.
func addArg(pos Pos, f, arg Expr) Expr {
	if call, ok := f.(*Call); ok {
		call.Args = append(call.Args, arg)
		return call
	}
	return &Call{P: pos, Fun: f, Args: []Expr{arg}}
}

// parsePair parses two expressions with sep between them, after a keyword.
func (p *parser) parsePair(sep tokenType) (Expr, Expr, error) {
	a, err := nested(p, 1, p.parseExpr)
	if err != nil {
		return nil, nil, err
	}
	if _, err := p.expect(sep); err != nil {
		return nil, nil, err
	}
	b, err := nested(p, 3, p.parseExpr)
	return a, b, err
}

func (p *parser) parseLet() (Expr, error) {
	pos := p.here()
	p.advance()
	binds, err := p.parseBinds(tokIn)
	if err != nil {
		return nil, err
	}
	body, err := nested(p, 3, p.parseExpr)
	if err != nil {
		return nil, err
	}
	for _, b := range binds.Binds {
		if b.Path[0].Expr != nil {
			return nil, errorAt(pos, "dynamic attributes not allowed in let")
		}
	}
	return &Let{P: pos, Attrs: binds, Body: body}, nil
}

// atFormals reports whether the { here opens the arguments of a function and
// not an attribute set.
func (p *parser) atFormals() bool {
	switch p.peek(1) {
	case tokEllipsis:
		return true
	case tokID:
		next := p.peek(2)
		return next == ',' || next == '?' || next == '}'
	case '}':
		next := p.peek(2)
		return next == ':' || next == '@'
	}
	return false
}

// parseLambda parses x: e, { a }: e, { a } @ x: e and x @ { a }: e.
func (p *parser) parseLambda() (Expr, error) {
	fn := &Lambda{P: p.here()}
	var err error
	if p.is(tokID) {
		fn.Arg = p.advance().text
		if p.accept('@') {
			fn.ArgFirst = true
			if fn.Formals, err = p.parseFormals(); err != nil {
				return nil, err
			}
		}
	} else {
		if fn.Formals, err = p.parseFormals(); err != nil {
			return nil, err
		}
		if p.accept('@') {
			arg, err := p.expect(tokID)
			if err != nil {
				return nil, err
			}
			fn.Arg = arg.text
		}
	}
	if _, err := p.expect(':'); err != nil {
		return nil, err
	}
	symbols := 2 // x :
	if fn.Formals != nil {
		symbols = 4 // { formals } :
		if fn.Arg != "" {
			symbols = 6
		}
	}
	if fn.Body, err = nested(p, symbols, p.parseExpr); err != nil {
		return nil, err
	}
	if fn.Formals != nil {
		if err := checkFormals(fn); err != nil {
			return nil, err
		}
	}
	return fn, nil
}

func (p *parser) parseFormals() (*Formals, error) {
	f := &Formals{P: p.here()}
	if _, err := p.expect('{'); err != nil {
		return nil, err
	}
	for {
		if p.accept(tokEllipsis) {
			f.Ellipsis = true
			break
		}
		if !p.is(tokID) {
			break
		}
		param := Formal{P: p.here(), Name: p.advance().text}
		if p.accept('?') {
			var err error
			if param.Default, err = nested(p, 3+2*len(f.Params), p.parseExpr); err != nil {
				return nil, err
			}
		}
		f.Params = append(f.Params, param)
		if !p.accept(',') {
			break
		}
	}
	_, err := p.expect('}')
	return f, err
}

// checkFormals rejects an argument name that is used twice.
func checkFormals(fn *Lambda) error {
	seen := make(map[string]bool, len(fn.Formals.Params))
	for _, f := range fn.Formals.Params {
		if seen[f.Name] {
			return errorAt(f.P, "duplicate formal function argument '%s'", f.Name)
		}
		seen[f.Name] = true
	}
	if seen[fn.Arg] {
		return errorAt(fn.P, "duplicate formal function argument '%s'", fn.Arg)
	}
	return nil
}

// Operator precedence, loosest first, as parser.y declares it.
const (
	precImpl = iota
	precOr
	precAnd
	precEq
	precRel
	precUpdate
	precNot
	precAdd
	precMul
	precConcat
	precHas
	precNegate
	precApp
)

type assoc uint8

const (
	leftAssoc assoc = iota
	rightAssoc
	nonAssoc
)

type operator struct {
	prec  int
	assoc assoc
}

func binaryOperator(typ tokenType) (operator, bool) {
	switch typ {
	case tokImpl:
		return operator{precImpl, rightAssoc}, true
	case tokOr:
		return operator{precOr, leftAssoc}, true
	case tokAnd:
		return operator{precAnd, leftAssoc}, true
	case tokEq, tokNeq:
		return operator{precEq, nonAssoc}, true
	case '<', '>', tokLeq, tokGeq:
		return operator{precRel, nonAssoc}, true
	case tokUpdate:
		return operator{precUpdate, rightAssoc}, true
	case '+', '-':
		return operator{precAdd, leftAssoc}, true
	case '*', '/':
		return operator{precMul, leftAssoc}, true
	case tokConcat:
		return operator{precConcat, rightAssoc}, true
	case '?':
		// Nix declares this nonassoc, but its right side is not an operand,
		// so a ? b ? c is allowed.
		return operator{precHas, leftAssoc}, true
	}
	return operator{}, false
}

// parseOp parses operators that bind at least as tightly as prec.
func (p *parser) parseOp(prec int) (Expr, error) {
	start := p.here()
	left, err := p.parsePrefix()
	if err != nil {
		return nil, err
	}
	for {
		op, ok := binaryOperator(p.cur().typ)
		if !ok || op.prec < prec {
			return left, nil
		}
		pos := p.here()
		typ := p.advance().typ
		if typ == '?' {
			path, err := nested(p, 2, p.parseAttrPath)
			if err != nil {
				return nil, err
			}
			left = &HasAttr{P: start, Expr: left, Path: path}
		} else {
			next := op.prec + 1
			if op.assoc == rightAssoc {
				next = op.prec
			}
			at := p.here()
			right, err := nested(p, 2, func() (Expr, error) { return p.parseOp(next) })
			if err != nil {
				return nil, err
			}
			if typ == '+' {
				left = &ConcatStrings{P: pos, Parts: []Expr{left, right}, At: []Pos{start, at}}
			} else {
				left = binaryExpr(typ, pos, left, right)
			}
		}
		if op.assoc == nonAssoc {
			if next, ok := binaryOperator(p.cur().typ); ok && next.prec == op.prec {
				return nil, p.unexpected()
			}
		}
	}
}

func (p *parser) parsePrefix() (Expr, error) {
	pos := p.here()
	switch {
	case p.accept('!'):
		// !a + b is !(a + b), even in -!a + b.
		e, err := nested(p, 1, func() (Expr, error) { return p.parseOp(precNot + 1) })
		if err != nil {
			return nil, err
		}
		return &Not{P: pos, Expr: e}, nil
	case p.accept('-'):
		e, err := nested(p, 1, func() (Expr, error) { return p.parseOp(precNegate + 1) })
		if err != nil {
			return nil, err
		}
		return primopCall(pos, "__sub", &Integer{P: pos}, e), nil
	}
	return p.parseApply()
}

// primopCall is how Nix's parser writes most operators: as a call to a
// variable, which a program can shadow.
func primopCall(pos Pos, name string, args ...Expr) *Call {
	return &Call{P: pos, Fun: &Var{P: pos, Name: name}, Args: args}
}

func binaryExpr(typ tokenType, pos Pos, left, right Expr) Expr {
	switch typ {
	case '-':
		return primopCall(pos, "__sub", left, right)
	case '*':
		return primopCall(pos, "__mul", left, right)
	case '/':
		return primopCall(pos, "__div", left, right)
	case '<':
		return primopCall(pos, "__lessThan", left, right)
	case '>':
		return primopCall(pos, "__lessThan", right, left)
	case tokLeq:
		return &Not{P: pos, Expr: primopCall(pos, "__lessThan", right, left)}
	case tokGeq:
		return &Not{P: pos, Expr: primopCall(pos, "__lessThan", left, right)}
	}
	return &BinaryOp{P: pos, Op: operatorText[typ], Left: left, Right: right}
}

var operatorText = map[tokenType]string{
	tokImpl: "->", tokOr: "||", tokAnd: "&&", tokEq: "==", tokNeq: "!=",
	tokUpdate: "//", tokConcat: "++",
}

// parseApply parses function calls: f a b.
func (p *parser) parseApply() (Expr, error) {
	pos := p.here()
	left, err := p.parseSelect()
	if err != nil {
		return nil, err
	}
	for p.atSimple() {
		arg, err := nested(p, 1, p.parseSelect)
		if err != nil {
			return nil, err
		}
		left = addArg(pos, left, arg)
	}
	return left, nil
}

// atSimple reports whether the current token starts an operand.
func (p *parser) atSimple() bool {
	switch p.cur().typ {
	case tokID, tokInt, tokFloat, '"', tokIndOpen, tokPath, tokHPath, tokSPath,
		tokURI, '(', tokLet, tokRec, '{', '[':
		return true
	}
	return false
}

// parseSelect parses an operand, a.b.c, and a.b or c.
func (p *parser) parseSelect() (Expr, error) {
	pos := p.here()
	e, err := p.parseSimple()
	if err != nil {
		return nil, err
	}
	if p.accept('.') {
		path, err := nested(p, 2, p.parseAttrPath)
		if err != nil {
			return nil, err
		}
		if !p.accept(tokOrKW) {
			return &Select{P: pos, Expr: e, Path: path}, nil
		}
		def, err := nested(p, 4, p.parseSelect)
		if err != nil {
			return nil, err
		}
		return &SelectOr{P: pos, Expr: e, Path: path, Default: def}, nil
	}
	if p.accept(tokOrKW) {
		// Nixpkgs once had a function called or, so that map or [...] is a
		// call with the variable or.
		return &Call{P: pos, Fun: e, Args: []Expr{&Var{P: pos, Name: "or"}}}, nil
	}
	return e, nil
}

func (p *parser) parseSimple() (Expr, error) {
	pos := p.here()
	t := p.cur()
	if !p.atSimple() {
		return nil, p.unexpected()
	}
	p.advance()
	switch t.typ {
	case tokID:
		if t.text == "__curPos" {
			return &CurPos{P: pos}, nil
		}
		return &Var{P: pos, Name: t.text}, nil
	case tokInt:
		n, err := strconv.ParseInt(t.text, 10, 64)
		if err != nil {
			return nil, p.errorAt(t.start, "invalid integer '%s'", t.text)
		}
		return &Integer{P: pos, Value: n}, nil
	case tokFloat:
		f, ok := parseFloat(t.text)
		if !ok {
			return nil, p.errorAt(t.start, "invalid float '%s'", t.text)
		}
		return &Float{P: pos, Value: f}, nil
	case '"':
		e, err := nested(p, 1, func() (Expr, error) { return p.parseStringParts(pos) })
		if err != nil {
			return nil, err
		}
		_, err = p.expect('"')
		return e, err
	case tokIndOpen:
		return p.parseIndString(pos)
	case tokPath, tokHPath:
		return p.parsePath(pos, t)
	case tokSPath:
		return primopCall(pos, "__findFile", &Var{P: pos, Name: "__nixPath"},
			&String{P: pos, Text: t.text[1 : len(t.text)-1]}), nil
	case tokURI:
		return &String{P: pos, Text: t.text}, nil
	case '(':
		e, err := nested(p, 1, p.parseExpr)
		if err != nil {
			return nil, err
		}
		_, err = p.expect(')')
		return e, err
	case tokLet:
		// let { ..., body = ... } is (rec { ..., body = ... }).body
		set, err := nested(p, 1, p.parseBraces)
		if err != nil {
			return nil, err
		}
		set.Recursive = true
		return &Select{P: pos, Expr: set, Path: []AttrName{{Name: "body", Pos: pos}}}, nil
	case tokRec:
		set, err := nested(p, 1, p.parseBraces)
		if err != nil {
			return nil, err
		}
		set.Recursive = true
		return set, nil
	case '{':
		return p.parseBinds('}')
	default: // '['
		list := &List{P: pos}
		for p.atSimple() {
			elem, err := nested(p, 2, p.parseSelect)
			if err != nil {
				return nil, err
			}
			list.Elems = append(list.Elems, elem)
		}
		if !p.is(']') {
			return nil, p.unexpected()
		}
		p.advance()
		return list, nil
	}
}

// parseFloat rejects what C's strtod reports as out of range, which includes
// numbers too close to zero for full precision.
func parseFloat(text string) (float64, bool) {
	f, err := strconv.ParseFloat(text, 64)
	const minNormal = 0x1p-1022
	if err != nil || math.Abs(f) < minNormal && !isZero(text) {
		return 0, false
	}
	return f, true
}

// isZero reports whether a float literal has no digit but 0 before its
// exponent.
func isZero(text string) bool {
	for i := 0; i < len(text) && text[i] != 'e' && text[i] != 'E'; i++ {
		if text[i] >= '1' && text[i] <= '9' {
			return false
		}
	}
	return true
}

func (p *parser) parsePath(pos Pos, t token) (Expr, error) {
	text, err := p.absPath(t)
	if err != nil {
		return nil, err
	}
	path := &Path{P: pos, Text: text}
	if p.accept(tokPathEnd) {
		return path, nil
	}
	if p.is(tokStr) && p.peek(1) != tokDollarCurly {
		p.advance() // more text only ever leads up to a ${
		_, err := p.expect(tokDollarCurly)
		return nil, err
	}
	e := &ConcatStrings{P: pos, Parts: []Expr{path}, At: []Pos{pos}}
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
		return &String{P: pos, Text: p.advance().text}, nil
	}
	if !p.is(tokStr) && !p.is(tokDollarCurly) {
		return &String{P: pos}, nil
	}
	e := &ConcatStrings{P: pos, ForceString: true}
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
			into.add(at, &String{P: at, Text: p.advance().text})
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

func (p *parser) parseBraces() (*AttrSet, error) {
	if _, err := p.expect('{'); err != nil {
		return nil, err
	}
	return p.parseBinds('}')
}

// parseBinds parses bindings up to and with the token end.
func (p *parser) parseBinds(end tokenType) (*AttrSet, error) {
	set := &AttrSet{P: p.pos(p.lexer.tokens[p.i-1].start)}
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
