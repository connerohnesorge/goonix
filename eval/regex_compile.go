// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"errors"
	"math"
	"slices"
	"strings"
)

// Nix hands the regular expressions of builtins.match and builtins.split to
// C++'s std::regex with the "extended" grammar, and its results are those of
// libstdc++: for alternatives the longest match, for repetitions the first one
// that a greedy search finds. Go's regexp has another syntax and always finds
// the longest match, so this file and regex_match.go have their own engine.

var (
	errRegexSyntax = errors.New("invalid regular expression")
	errRegexSpace  = errors.New("memory limit exceeded by regular expression")
)

// maxRegexStates is libstdc++'s limit on the size of the automaton. States are
// created here for the same constructs as there, so that the same expressions
// are too big.
const maxRegexStates = 100000

type regexOp uint8

const (
	opJoin      regexOp = iota // goes to next
	opByte                     // a byte that is in the set
	opOpen                     // the start of a group
	opClose                    // the end of a group
	opLineBegin                // ^
	opLineEnd                  // $
	opEither                   // both alt and next, the longest match wins
	opRepeat                   // alt, the body, if that leads to a match, and next if not
	opAccept
)

const noState = -1

type regexState struct {
	op        regexOp
	nullable  bool // of opRepeat: the body can match nothing
	next, alt int32
	group     int32
	loop      int32 // of a nullable opRepeat: its index in the visit counts
	set       *byteSet
}

type byteSet [4]uint64

func (s *byteSet) add(c byte)      { s[c>>6] |= 1 << (c & 63) }
func (s *byteSet) has(c byte) bool { return s[c>>6]&(1<<(c&63)) != 0 }

// regex is a compiled regular expression.
type regex struct {
	states []regexState
	groups int32 // with group 0, the whole match

	// first holds the bytes that a match can start with. It is nil if a match
	// can be empty.
	first *byteSet
}

// fragment is a part of the automaton that is entered at start and left through
// the next of end.
type fragment struct {
	start, end int32
	nullable   bool
}

type regexCompiler struct {
	regexScanner
	states []regexState
	groups int32
}

func compileRegex(src string) (re *regex, err error) {
	c := &regexCompiler{regexScanner: regexScanner{src: src}}
	defer func() {
		if r := recover(); r != nil {
			failure, ok := r.(regexFailure)
			if !ok {
				panic(r)
			}
			re, err = nil, failure.err
		}
	}()

	c.advance()
	all := c.group(tokEOF)
	c.append(&all, c.single(regexState{op: opAccept}, true))
	return c.finish(), nil
}

// regexFailure is what the compiler panics with.
type regexFailure struct{ err error }

func failRegex(err error) { panic(regexFailure{err}) }

func (c *regexCompiler) add(s regexState) int32 {
	if len(c.states) == maxRegexStates {
		failRegex(errRegexSpace)
	}
	c.states = append(c.states, s)
	return int32(len(c.states) - 1)
}

func (c *regexCompiler) single(s regexState, nullable bool) fragment {
	s.next = noState
	if s.op != opRepeat {
		s.alt = noState
	}
	id := c.add(s)
	return fragment{id, id, nullable}
}

func (c *regexCompiler) empty() fragment { return c.single(regexState{op: opJoin}, true) }

func (c *regexCompiler) repeat(body fragment) fragment {
	return c.single(regexState{op: opRepeat, alt: body.start, nullable: body.nullable}, true)
}

func (c *regexCompiler) append(f *fragment, g fragment) {
	c.states[f.end].next = g.start
	f.end = g.end
	f.nullable = f.nullable && g.nullable
}

// group compiles a group, after its parenthesis, up to and with the token end.
func (c *regexCompiler) group(end regexToken) fragment {
	n := c.groups
	c.groups++
	f := c.single(regexState{op: opOpen, group: n}, true)
	body := c.disjunction()
	if !c.accept(end) {
		failRegex(errRegexSyntax)
	}
	c.append(&f, body)
	c.append(&f, c.single(regexState{op: opClose, group: n}, true))
	return f
}

func (c *regexCompiler) disjunction() fragment {
	left := c.sequence()
	for c.accept(tokOr) {
		right := c.sequence()
		end := c.empty()
		nullable := left.nullable || right.nullable
		c.append(&left, end)
		c.append(&right, end)
		either := c.add(regexState{op: opEither, alt: left.start, next: right.start})
		left = fragment{either, end.end, nullable}
	}
	return left
}

func (c *regexCompiler) sequence() fragment {
	var terms []fragment
	for {
		f, ok := c.term()
		if !ok {
			break
		}
		terms = append(terms, f)
	}
	f := c.empty()
	for _, t := range slices.Backward(terms) {
		c.append(&t, f)
		f = t
	}
	return f
}

func (c *regexCompiler) term() (f fragment, ok bool) {
	switch {
	case c.accept(tokLineBegin):
		return c.single(regexState{op: opLineBegin}, true), true
	case c.accept(tokLineEnd):
		return c.single(regexState{op: opLineEnd}, true), true
	case c.accept(tokAny):
		set := &byteSet{^uint64(1), math.MaxUint64, math.MaxUint64, math.MaxUint64}
		f = c.single(regexState{op: opByte, set: set}, false)
	case c.token == tokChar:
		set := new(byteSet)
		set.add(c.char)
		c.advance()
		f = c.single(regexState{op: opByte, set: set}, false)
	case c.accept(tokOpen):
		f = c.group(tokClose)
	case c.token == tokBracket || c.token == tokNotBracket:
		f = c.single(regexState{op: opByte, set: c.bracket()}, false)
	default:
		return fragment{}, false
	}
	for c.quantifier(&f) {
	}
	return f, true
}

func (c *regexCompiler) quantifier(f *fragment) bool {
	switch {
	case c.accept(tokStar):
		loop := c.repeat(*f)
		c.append(f, loop)
		*f = loop
	case c.accept(tokPlus):
		c.append(f, c.repeat(*f))
	case c.accept(tokQuestion):
		end := c.empty()
		option := c.repeat(*f)
		c.append(f, end)
		c.append(&option, end)
		*f = option
	case c.accept(tokBrace):
		c.interval(f)
	default:
		return false
	}
	return true
}

// interval compiles f{min}, f{min,} and f{min,max}, after the opening brace.
func (c *regexCompiler) interval(f *fragment) {
	least := c.count()
	most, unlimited := least, false
	if c.accept(tokComma) {
		if c.token == tokCount {
			most = c.count()
		} else {
			unlimited = true
		}
	}
	if !c.accept(tokEndBrace) {
		failRegex(errRegexSyntax)
	}

	body := *f
	*f = c.empty()
	for range least {
		c.append(f, c.clone(body))
	}
	if unlimited {
		again := c.clone(body)
		c.append(f, c.repeat(again))
		c.append(&again, fragment{start: f.end, end: f.end})
		return
	}
	if most < least {
		failRegex(errRegexSyntax)
	}
	end := c.empty()
	for range most - least {
		again := c.clone(body)
		option := c.repeat(again)
		c.append(f, option)
		// Not taking this one takes none of those after it either.
		c.states[option.start].next = end.start
		f.end = again.end
	}
	c.append(f, end)
}

func (c *regexCompiler) count() int {
	if c.token != tokCount {
		failRegex(errRegexSyntax)
	}
	n := 0
	for _, digit := range []byte(c.text) {
		n = n*10 + int(digit-'0')
		if n > math.MaxInt32 {
			failRegex(errRegexSyntax)
		}
	}
	c.advance()
	return n
}

// clone copies f.
func (c *regexCompiler) clone(f fragment) fragment {
	copies := map[int32]int32{noState: noState}
	todo := []int32{f.start}
	var made []int32
	for len(todo) > 0 {
		old := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if _, ok := copies[old]; ok {
			continue
		}
		s := c.states[old]
		if old == f.end {
			s.next = noState
		}
		copies[old] = c.add(s)
		made = append(made, copies[old])
		todo = append(todo, s.alt, s.next)
	}
	for _, id := range made {
		s := &c.states[id]
		s.next, s.alt = copies[s.next], copies[s.alt]
	}
	return fragment{copies[f.start], copies[f.end], f.nullable}
}

// finish drops the joins, numbers the loops whose body can match nothing, and
// finds the bytes that a match can start with.
func (c *regexCompiler) finish() *regex {
	re := &regex{states: c.states, groups: c.groups}
	skip := func(id int32) int32 {
		for id != noState && re.states[id].op == opJoin {
			id = re.states[id].next
		}
		return id
	}
	loops := int32(0)
	for i := range re.states {
		s := &re.states[i]
		s.next, s.alt = skip(s.next), skip(s.alt)
		if s.op == opRepeat && s.nullable {
			s.loop = loops
			loops++
		}
	}

	first := new(byteSet)
	seen := make([]bool, len(re.states))
	todo := []int32{0}
	for len(todo) > 0 {
		id := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if id == noState || seen[id] {
			continue
		}
		seen[id] = true
		switch s := &re.states[id]; s.op {
		case opAccept:
			return re
		case opByte:
			for i := range first {
				first[i] |= s.set[i]
			}
		default:
			todo = append(todo, s.next, s.alt)
		}
	}
	re.first = first
	return re
}

// bracket compiles a bracket expression. A dash is an ordinary character only
// at the start and at the end.
func (c *regexCompiler) bracket() *byteSet {
	negate := c.token == tokNotBracket
	c.advance()

	set := new(byteSet)
	last := noChar // the character that a dash would make the start of a range
	push := func(char byte) {
		set.add(char)
		last = int(char)
	}
	switch {
	case c.token == tokChar:
		push(c.char)
		c.advance()
	case c.accept(tokDash):
		push('-')
	}
	for !c.accept(tokEndBracket) {
		switch c.token {
		case tokChar:
			push(c.char)
			c.advance()
		case tokCollating:
			char, ok := collatingElement(c.text)
			if !ok {
				failRegex(errRegexSyntax)
			}
			push(char)
			c.advance()
		case tokEquivalence:
			char, ok := collatingElement(c.text)
			if !ok {
				failRegex(errRegexSyntax)
			}
			set.add(char)
			if 'a' <= char|0x20 && char|0x20 <= 'z' {
				set.add(char ^ 0x20)
			}
			last = afterClass
			c.advance()
		case tokClass:
			if !set.addClass(strings.ToLower(c.text)) {
				failRegex(errRegexSyntax)
			}
			last = afterClass
			c.advance()
		case tokDash:
			c.advance()
			if c.accept(tokEndBracket) {
				set.add('-')
				return set.result(negate)
			}
			if last < 0 {
				failRegex(errRegexSyntax)
			}
			end := byte('-')
			switch c.token {
			case tokChar:
				end = c.char
			case tokDash:
			default:
				failRegex(errRegexSyntax)
			}
			// char is signed.
			if int8(last) > int8(end) {
				failRegex(errRegexSyntax)
			}
			for char := int(int8(last)); char <= int(int8(end)); char++ {
				set.add(byte(char))
			}
			last = noChar
			c.advance()
		default:
			failRegex(errRegexSyntax)
		}
	}
	return set.result(negate)
}

// What bracket's last is if it is not a character.
const (
	noChar     = -1
	afterClass = -2
)

func (s *byteSet) result(negate bool) *byteSet {
	if negate {
		for i := range s {
			s[i] = ^s[i]
		}
	}
	return s
}

// addClass adds a character class in the C locale.
func (s *byteSet) addClass(name string) bool {
	in := func(char byte, ranges string) bool {
		for i := 0; i < len(ranges); i += 2 {
			if ranges[i] <= char && char <= ranges[i+1] {
				return true
			}
		}
		return false
	}
	const punct = "!/:@[`{~"
	ranges, ok := map[string]string{
		"d":      "09",
		"w":      "09AZ__az",
		"s":      "\t\r  ",
		"alnum":  "09AZaz",
		"alpha":  "AZaz",
		"blank":  "\t\t  ",
		"cntrl":  "\x00\x1f\x7f\x7f",
		"digit":  "09",
		"graph":  "!~",
		"lower":  "az",
		"print":  " ~",
		"punct":  punct,
		"space":  "\t\r  ",
		"upper":  "AZ",
		"xdigit": "09AFaf",
	}[name]
	if !ok {
		return false
	}
	for char := range 128 {
		if in(byte(char), ranges) {
			s.add(byte(char))
		}
	}
	return true
}

// collatingNames are POSIX's names of the characters that are not letters, in
// order of their code; the letters stand for themselves.
var collatingNames = strings.Fields(`
	NUL SOH STX ETX EOT ENQ ACK alert backspace tab newline vertical-tab
	form-feed carriage-return SO SI DLE DC1 DC2 DC3 DC4 NAK SYN ETB CAN EM SUB
	ESC IS4 IS3 IS2 IS1 space exclamation-mark quotation-mark number-sign
	dollar-sign percent-sign ampersand apostrophe left-parenthesis
	right-parenthesis asterisk plus-sign comma hyphen period slash zero one two
	three four five six seven eight nine colon semicolon less-than-sign
	equals-sign greater-than-sign question-mark commercial-at
	A B C D E F G H I J K L M N O P Q R S T U V W X Y Z
	left-square-bracket backslash right-square-bracket circumflex underscore
	grave-accent
	a b c d e f g h i j k l m n o p q r s t u v w x y z
	left-curly-bracket vertical-line right-curly-bracket tilde DEL`)

func collatingElement(name string) (byte, bool) {
	i := slices.Index(collatingNames, name)
	return byte(i), i >= 0
}

type regexToken uint8

const (
	tokEOF regexToken = iota
	tokChar
	tokAny
	tokOr
	tokStar
	tokPlus
	tokQuestion
	tokLineBegin
	tokLineEnd
	tokOpen
	tokClose
	tokBracket
	tokNotBracket
	tokEndBracket
	tokDash
	tokCollating
	tokEquivalence
	tokClass
	tokBrace
	tokCount
	tokComma
	tokEndBrace
)

// regexScanner has one token of lookahead: token, and char or text for what it
// says.
type regexScanner struct {
	src   string
	pos   int
	mode  regexMode
	token regexToken
	char  byte
	text  string
}

type regexMode uint8

const (
	modeNormal regexMode = iota
	modeBracketStart
	modeBracket
	modeBrace
)

func (s *regexScanner) accept(t regexToken) bool {
	if s.token != t {
		return false
	}
	s.advance()
	return true
}

func (s *regexScanner) advance() {
	if s.pos == len(s.src) {
		// Brackets and braces that are not closed fail in the compiler.
		s.token = tokEOF
		return
	}
	c := s.src[s.pos]
	s.pos++
	switch s.mode {
	case modeNormal:
		s.normal(c)
	case modeBracketStart, modeBracket:
		s.bracket(c)
	case modeBrace:
		s.brace(c)
	}
}

func (s *regexScanner) ordinary(c byte) { s.token, s.char = tokChar, c }

func (s *regexScanner) normal(c byte) {
	switch c {
	case 0:
		failRegex(errRegexSyntax)
	case '\\':
		if s.pos == len(s.src) || !strings.ContainsRune(`.[\()*+?{|^$`, rune(s.src[s.pos])) {
			failRegex(errRegexSyntax)
		}
		s.ordinary(s.src[s.pos])
		s.pos++
	case '.':
		s.token = tokAny
	case '|':
		s.token = tokOr
	case '*':
		s.token = tokStar
	case '+':
		s.token = tokPlus
	case '?':
		s.token = tokQuestion
	case '^':
		s.token = tokLineBegin
	case '$':
		s.token = tokLineEnd
	case '(':
		s.token = tokOpen
	case ')':
		s.token = tokClose
	case '{':
		s.token, s.mode = tokBrace, modeBrace
	case '[':
		s.token, s.mode = tokBracket, modeBracketStart
		if s.pos < len(s.src) && s.src[s.pos] == '^' {
			s.token = tokNotBracket
			s.pos++
		}
	default:
		s.ordinary(c)
	}
}

func (s *regexScanner) bracket(c byte) {
	start := s.mode == modeBracketStart
	s.mode = modeBracket
	switch {
	case c == '-':
		s.token = tokDash
	case c == ']' && !start:
		s.token, s.mode = tokEndBracket, modeNormal
	case c == '[':
		if s.pos == len(s.src) {
			failRegex(errRegexSyntax)
		}
		kind := s.src[s.pos]
		switch kind {
		case '.':
			s.token = tokCollating
		case '=':
			s.token = tokEquivalence
		case ':':
			s.token = tokClass
		default:
			s.ordinary(c)
			return
		}
		// The name ends at the first dot, colon or equals sign like the one at
		// its start, and then the bracket must follow.
		name, rest, ok := strings.Cut(s.src[s.pos+1:], string(rune(kind)))
		if !ok || !strings.HasPrefix(rest, "]") {
			failRegex(errRegexSyntax)
		}
		s.text = name
		s.pos = len(s.src) - len(rest) + 1
	default:
		s.ordinary(c)
	}
}

func (s *regexScanner) brace(c byte) {
	switch {
	case '0' <= c && c <= '9':
		start := s.pos - 1
		for s.pos < len(s.src) && '0' <= s.src[s.pos] && s.src[s.pos] <= '9' {
			s.pos++
		}
		s.token, s.text = tokCount, s.src[start:s.pos]
	case c == ',':
		s.token = tokComma
	case c == '}':
		s.token, s.mode = tokEndBrace, modeNormal
	default:
		failRegex(errRegexSyntax)
	}
}
