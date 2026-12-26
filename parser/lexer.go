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
	"sort"
	"strings"
)

// tokenType names the terminals of Nix's grammar. A single-character token is
// its own byte.
type tokenType uint16

const (
	tokEOF tokenType = iota + 256
	tokInvalid
	tokID
	tokInt
	tokFloat
	tokStr    // text in a quoted string, or after the start of a path
	tokIndStr // text in an indented string
	tokPath
	tokHPath // ~/path
	tokSPath // <path>
	tokPathEnd
	tokURI
	tokIf
	tokThen
	tokElse
	tokAssert
	tokWith
	tokLet
	tokIn
	tokRec
	tokInherit
	tokOrKW
	tokEq
	tokNeq
	tokLeq
	tokGeq
	tokAnd
	tokOr
	tokImpl
	tokPipeFrom
	tokPipeInto
	tokUpdate
	tokConcat
	tokEllipsis
	tokDollarCurly
	tokIndOpen
	tokIndClose
	tokBad // where a lexical error stopped the lexer
)

var tokenNames = map[tokenType]string{
	tokEOF: "end of file", tokInvalid: "invalid token",
	tokID: "ID", tokInt: "INT_LIT", tokFloat: "FLOAT_LIT", tokStr: "STR",
	tokIndStr: "IND_STR", tokPath: "PATH", tokHPath: "HPATH", tokSPath: "SPATH",
	tokPathEnd: "PATH_END", tokURI: "URI", tokIf: "IF", tokThen: "THEN",
	tokElse: "ELSE", tokAssert: "ASSERT", tokWith: "WITH", tokLet: "LET",
	tokIn: "IN_KW", tokRec: "REC", tokInherit: "INHERIT", tokOrKW: "OR_KW",
	tokEq: "EQ", tokNeq: "NEQ", tokLeq: "LEQ", tokGeq: "GEQ", tokAnd: "AND",
	tokOr: "OR", tokImpl: "IMPL", tokPipeFrom: "PIPE_FROM", tokPipeInto: "PIPE_INTO", tokUpdate: "UPDATE", tokConcat: "CONCAT",
	tokEllipsis: "ELLIPSIS", tokDollarCurly: "DOLLAR_CURLY",
	tokIndOpen: "IND_STRING_OPEN", tokIndClose: "IND_STRING_CLOSE",
}

func (t tokenType) String() string {
	if name, ok := tokenNames[t]; ok {
		return name
	}
	return "'" + string(rune(t)) + "'"
}

var keywords = map[string]tokenType{
	"if": tokIf, "then": tokThen, "else": tokElse, "assert": tokAssert,
	"with": tokWith, "let": tokLet, "in": tokIn, "rec": tokRec,
	"inherit": tokInherit, "or": tokOrKW,
}

type token struct {
	typ        tokenType
	indent     bool // tokIndStr: the text can hold indentation
	start, end int  // byte offsets in the source
	text       string
}

// source is one Nix expression's text and where its lines start.
type source struct {
	file  string
	src   string
	lines []int
	pipes bool // the operators <| and |> are allowed
}

func newSource(file, src string) *source {
	s := &source{file: file, src: src, lines: make([]int, 1, 1+strings.Count(src, "\n"))}
	// As in Nix, \n, \r\n and a lone \r each end a line.
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\r':
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			s.lines = append(s.lines, i+1)
		case '\n':
			s.lines = append(s.lines, i+1)
		}
	}
	return s
}

func (s *source) pos(offset int) Pos {
	i := sort.SearchInts(s.lines, offset+1) - 1
	return Pos{File: s.file, Line: int32(i + 1), Col: int32(offset - s.lines[i] + 1)}
}

func (s *source) errorAt(offset int, format string, args ...any) error {
	p := s.pos(offset)
	return errorAt(p, format, args...)
}

// lexState is a start condition of Nix's lexer.l.
type lexState uint8

const (
	stInitial lexState = iota // the bottom of the stack
	stDefault
	stString
	stIndString
	stInPath
	stInPathSlash
)

// lexer follows Nix's lexer.l: in each start condition the longest match
// wins, and among equally long ones the first rule.
type lexer struct {
	*source
	i      int
	states []lexState
	tokens []token
}

// lex splits s into tokens. The last one is tokEOF, or tokBad where a lexical
// error stopped it, which is the error returned.
func lex(s *source) ([]token, error) {
	l := &lexer{source: s, states: []lexState{stInitial}, tokens: make([]token, 0, len(s.src)/4+1)}
	for {
		var err error
		switch l.states[len(l.states)-1] {
		case stString:
			l.lexString()
		case stIndString:
			l.lexIndString()
		case stInPath, stInPathSlash:
			err = l.lexInPath()
		default:
			err = l.lexExpr()
		}
		if err != nil {
			l.emit(tokBad, 0)
			return l.tokens, err
		}
		if n := len(l.tokens); n > 0 && l.tokens[n-1].typ == tokEOF {
			return l.tokens, nil
		}
	}
}

func (l *lexer) push(s lexState) { l.states = append(l.states, s) }

func (l *lexer) pop() { l.states = l.states[:len(l.states)-1] }

// emit adds a token of n bytes and moves past it.
func (l *lexer) emit(typ tokenType, n int) *token {
	l.tokens = append(l.tokens, token{typ: typ, start: l.i, end: l.i + n, text: l.src[l.i : l.i+n]})
	l.i += n
	return &l.tokens[len(l.tokens)-1]
}

// at is the byte n places ahead, or 0 at the end.
func (l *lexer) at(n int) byte {
	if l.i+n < len(l.src) {
		return l.src[l.i+n]
	}
	return 0
}

func (l *lexer) lexExpr() error {
	if l.skipBlank(); l.i >= len(l.src) {
		l.emit(tokEOF, 0)
		return nil
	}
	c := l.src[l.i]
	rest := l.src[l.i:]
	// Paths and URIs start with characters that other tokens start with too,
	// and win when they are longer.
	if isPathChar(c) || c == '/' || c == '~' {
		if n := matchPathStart(rest); n > 0 {
			typ := tokPath
			if c == '~' {
				typ = tokHPath
			}
			l.emit(typ, n)
			l.push(stInPathSlash)
			return nil
		}
		word := matchWord(rest)
		if n := matchPath(rest); n > word {
			l.startPath(tokPath, n)
			return nil
		}
		if n := matchHPath(rest); n > 0 {
			l.startPath(tokHPath, n)
			return nil
		}
		if isAlpha(c) {
			if n := matchURI(rest); n > word {
				l.emit(tokURI, n)
				return nil
			}
		}
		if isAlpha(c) || c == '_' {
			t := l.emit(tokID, word)
			if kw, ok := keywords[t.text]; ok {
				t.typ = kw
			}
			return nil
		}
		if n := matchFloat(rest); n > word {
			l.emit(tokFloat, n)
			return nil
		}
		if word > 0 {
			l.emit(tokInt, word)
			return nil
		}
	}
	if c == '<' {
		if n := matchSPath(rest); n > 0 {
			l.emit(tokSPath, n)
			return nil
		}
	}
	if strings.HasPrefix(rest, "...") {
		l.emit(tokEllipsis, 3)
		return nil
	}
	if len(rest) > 1 {
		if typ, ok := twoCharTokens[[2]byte{rest[0], rest[1]}]; ok {
			switch typ {
			case tokDollarCurly:
				l.push(stDefault)
				l.emit(typ, 2)
			case tokIndOpen:
				l.push(stIndString)
				l.emit(typ, 2+matchBlankLine(rest[2:]))
			case tokPipeFrom, tokPipeInto:
				if l.pipes {
					l.emit(typ, 2)
					return nil
				}
				return l.errorAt(l.i, "experimental Nix feature 'pipe-operators' is disabled; add '--extra-experimental-features pipe-operators' to enable it")
			default:
				l.emit(typ, 2)
			}
			return nil
		}
	}
	switch c {
	case 0:
		// Bison takes the token number 0 for the end of the input.
		l.emit(tokEOF, 0)
		return nil
	case '{':
		l.push(stDefault)
	case '}':
		if l.states[len(l.states)-1] != stInitial {
			l.pop()
		}
	case '"':
		l.push(stString)
	}
	if strings.IndexByte("{}\"()[]:;,.@=?!<>+-*/", c) >= 0 {
		l.emit(tokenType(c), 1)
	} else {
		l.emit(tokInvalid, 1)
	}
	return nil
}

var twoCharTokens = map[[2]byte]tokenType{
	{'=', '='}: tokEq, {'!', '='}: tokNeq, {'<', '='}: tokLeq, {'>', '='}: tokGeq,
	{'&', '&'}: tokAnd, {'|', '|'}: tokOr, {'-', '>'}: tokImpl, {'/', '/'}: tokUpdate,
	{'+', '+'}: tokConcat, {'$', '{'}: tokDollarCurly, {'\'', '\''}: tokIndOpen,
	{'<', '|'}: tokPipeFrom, {'|', '>'}: tokPipeInto,
}

// skipBlank skips white space and comments.
func (l *lexer) skipBlank() {
	for l.i < len(l.src) {
		switch c := l.src[l.i]; {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			l.i++
		case c == '#':
			n := strings.IndexAny(l.src[l.i:], "\r\n")
			if n < 0 {
				n = len(l.src) - l.i
			}
			l.i += n
		case c == '/' && l.at(1) == '*':
			n := strings.Index(l.src[l.i+2:], "*/")
			if n < 0 {
				return
			}
			l.i += n + 4
		default:
			return
		}
	}
}

func (l *lexer) startPath(typ tokenType, n int) {
	l.emit(typ, n)
	l.push(pathState(l.src[l.i-1]))
}

func pathState(last byte) lexState {
	if last == '/' {
		return stInPathSlash
	}
	return stInPath
}

// lexInPath lexes what follows a path without a space: more path characters
// or an interpolation. Anything else ends the path.
func (l *lexer) lexInPath() error {
	slash := l.states[len(l.states)-1] == stInPathSlash
	rest := l.src[l.i:]
	if strings.HasPrefix(rest, "${") {
		l.pop()
		l.push(stInPath)
		l.push(stDefault)
		l.emit(tokDollarCurly, 2)
		return nil
	}
	n := matchPathChars(rest)
	if n < len(rest) && rest[n] == '/' {
		n++
	}
	if n = max(n, matchPath(rest)); n > 0 {
		l.pop()
		l.emit(tokStr, n)
		l.push(pathState(l.src[l.i-1]))
		return nil
	}
	if slash {
		return l.errorAt(l.i, "path has a trailing slash")
	}
	l.pop()
	l.emit(tokPathEnd, 0)
	return nil
}

func (l *lexer) lexString() {
	rest := l.src[l.i:]
	n := 0
scan:
	for n < len(rest) {
		switch rest[n] {
		case '"':
			break scan
		case '\\':
			if n+1 >= len(rest) {
				break scan
			}
			n += 2
		case '$':
			if n+1 >= len(rest) || rest[n+1] == '{' {
				break scan
			}
			switch rest[n+1] {
			case '"':
				n++
				break scan
			case '\\':
				if n+2 >= len(rest) {
					break scan
				}
				n += 3
			default:
				n += 2 // so $${ is text
			}
		default:
			n++
		}
	}
	switch {
	case n > 0:
		t := l.emit(tokStr, n)
		t.text = unescape(t.text)
	case strings.HasPrefix(rest, "${"):
		l.push(stDefault)
		l.emit(tokDollarCurly, 2)
	case strings.HasPrefix(rest, `"`):
		l.pop()
		l.emit('"', 1)
	default:
		l.i = len(l.src)
		l.emit(tokEOF, 0)
	}
}

func (l *lexer) lexIndString() {
	rest := l.src[l.i:]
	n := 0
	for n < len(rest) {
		c := rest[n]
		if c != '$' && c != '\'' {
			n++
			continue
		}
		if n+1 >= len(rest) || rest[n+1] == '\'' || c == '$' && rest[n+1] == '{' || c == '\'' && rest[n+1] == '$' {
			break
		}
		n += 2 // so $${ is text
	}
	switch {
	case n > 0:
		l.emit(tokIndStr, n).indent = true
	case rest == "":
		l.emit(tokEOF, 0)
	case strings.HasPrefix(rest, "''$"):
		l.emit(tokIndStr, 3).text = "$"
	case strings.HasPrefix(rest, "'''"):
		l.emit(tokIndStr, 3).text = "''"
	case strings.HasPrefix(rest, `''\`) && len(rest) > 3:
		t := l.emit(tokIndStr, 4)
		t.text = unescape(t.text[2:])
	case strings.HasPrefix(rest, "''"):
		l.pop()
		l.emit(tokIndClose, 2)
	case strings.HasPrefix(rest, "${"):
		l.push(stDefault)
		l.emit(tokDollarCurly, 2)
	default:
		l.emit(tokIndStr, 1)
	}
}

// unescape is Nix's unescapeStr. It ends at a NUL, and turns a carriage
// return, with or without a newline after it, into a newline.
func unescape(s string) string {
	if !strings.ContainsAny(s, "\\\r\x00") {
		return s
	}
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s) && s[i] != 0; i++ {
		c := s[i]
		switch c {
		case '\\':
			i++
			switch c = s[i]; c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			}
		case '\r':
			c = '\n'
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
		}
		b = append(b, c)
	}
	return string(b)
}

// matchBlankLine matches ( *\n)?, which ” takes with it.
func matchBlankLine(s string) int {
	n := len(s) - len(strings.TrimLeft(s, " "))
	if n < len(s) && s[n] == '\n' {
		return n + 1
	}
	return 0
}

func isAlpha(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isPathChar(c byte) bool {
	return isAlpha(c) || isDigit(c) || c == '.' || c == '_' || c == '-' || c == '+'
}

func matchDigits(s string) int {
	n := 0
	for n < len(s) && isDigit(s[n]) {
		n++
	}
	return n
}

// matchWord matches an identifier or an integer.
func matchWord(s string) int {
	if !isAlpha(s[0]) && s[0] != '_' {
		return matchDigits(s)
	}
	n := 1
	for n < len(s) && (isAlpha(s[n]) || isDigit(s[n]) || s[n] == '_' || s[n] == '\'' || s[n] == '-') {
		n++
	}
	return n
}

// matchFloat matches (([1-9][0-9]*\.[0-9]*)|(0?\.[0-9]+))([Ee][+-]?[0-9]+)?
func matchFloat(s string) int {
	n := matchDigits(s)
	if n >= len(s) || s[n] != '.' || n > 1 && s[0] == '0' {
		return 0
	}
	frac := matchDigits(s[n+1:])
	if frac == 0 && (n == 0 || s[0] == '0') {
		return 0
	}
	n += 1 + frac
	if n < len(s) && (s[n] == 'e' || s[n] == 'E') {
		e := n + 1
		if e < len(s) && (s[e] == '+' || s[e] == '-') {
			e++
		}
		if digits := matchDigits(s[e:]); digits > 0 {
			n = e + digits
		}
	}
	return n
}

func matchPathChars(s string) int {
	n := 0
	for n < len(s) && isPathChar(s[n]) {
		n++
	}
	return n
}

// matchSegments matches (/{PATH_CHAR}+)*
func matchSegments(s string) int {
	n := 0
	for n < len(s) && s[n] == '/' {
		seg := matchPathChars(s[n+1:])
		if seg == 0 {
			break
		}
		n += 1 + seg
	}
	return n
}

// matchPath matches {PATH_CHAR}*(/{PATH_CHAR}+)+/?
func matchPath(s string) int {
	first := matchPathChars(s)
	segs := matchSegments(s[first:])
	if segs == 0 {
		return 0
	}
	n := first + segs
	if n < len(s) && s[n] == '/' {
		n++
	}
	return n
}

// matchHPath matches ~(/{PATH_CHAR}+)+/?
func matchHPath(s string) int {
	if s[0] != '~' {
		return 0
	}
	if n := matchPath(s[1:]); n > 0 && s[1] == '/' {
		return 1 + n
	}
	return 0
}

// matchPathStart matches the {PATH_CHAR}*/ or ~/ that an interpolation
// follows.
func matchPathStart(s string) int {
	n := 1
	if s[0] != '~' {
		n = matchPathChars(s)
	}
	if strings.HasPrefix(s[n:], "/${") {
		return n + 1
	}
	return 0
}

// matchSPath matches <{PATH_CHAR}+(/{PATH_CHAR}+)*>
func matchSPath(s string) int {
	first := matchPathChars(s[1:])
	if first == 0 {
		return 0
	}
	n := 1 + first
	n += matchSegments(s[n:])
	if n < len(s) && s[n] == '>' {
		return n + 1
	}
	return 0
}

// matchURI matches [a-zA-Z][a-zA-Z0-9+\-.]*:[a-zA-Z0-9%/?:@&=+$,\-_.!~*']+
func matchURI(s string) int {
	n := 1
	for n < len(s) && (isAlpha(s[n]) || isDigit(s[n]) || s[n] == '+' || s[n] == '-' || s[n] == '.') {
		n++
	}
	if n >= len(s) || s[n] != ':' {
		return 0
	}
	n++
	body := n
	for n < len(s) && (isAlpha(s[n]) || isDigit(s[n]) || strings.IndexByte("%/?:@&=+$,-_.!~*'", s[n]) >= 0) {
		n++
	}
	if n == body {
		return 0
	}
	return n
}
