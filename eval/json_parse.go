// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
)

func builtinFromJSON(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	s, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, err
	}
	v, err := ev.parseJSON(s)
	return v, atPos(err, pos)
}

// parseJSON reads JSON into a value. Nix uses the nlohmann JSON library for
// this; the grammar and the error messages are those of its parser. encoding/json
// takes some text that this library refuses, and does not nest as deep.
func (ev *Evaluator) parseJSON(text string) (*Value, error) {
	lex := &jsonLexer{text: text}
	if err := lex.byteOrderMark(); err != nil {
		return nil, err
	}
	// The arrays and sets around the current value, the outermost first.
	type container struct {
		isSet bool
		elems []*Value
		attrs []Attr
		key   data.Symbol
	}
	var around []*container
	key := func(c *container) error {
		if lex.token != jsonString {
			return lex.unexpected(jsonString, "object key")
		}
		c.key = ev.Intern.Intern(lex.str) // before the names in its value
		if lex.next(); lex.token != jsonColon {
			return lex.unexpected(jsonColon, "object separator")
		}
		lex.next()
		return nil
	}
	for lex.next(); ; {
		var v *Value
		switch lex.token {
		case jsonOpenSet:
			v = Attrs(&AttrSet{})
			if lex.next(); lex.token != jsonCloseSet {
				c := &container{isSet: true}
				around = append(around, c)
				if err := key(c); err != nil {
					return nil, err
				}
				continue
			}
		case jsonOpenList:
			v = List()
			if lex.next(); lex.token != jsonCloseList {
				around = append(around, &container{})
				continue
			}
		case jsonNull:
			v = Null()
		case jsonTrue, jsonFalse:
			v = Bool(lex.token == jsonTrue)
		case jsonString:
			s, _, _ := strings.Cut(lex.str, "\x00") // a string ends there in Nix
			v = Str(s, 0)
		case jsonNumber:
			if v = jsonNumberValue(lex.str); v.Kind == VKFloat && math.IsInf(v.Float(), 0) {
				return nil, fmt.Errorf("[json.exception.out_of_range.406] number overflow parsing '%s'", lex.str)
			}
		case jsonInvalid:
			return nil, lex.unexpected("", "value")
		case jsonEnd:
			if lex.pos == 0 {
				return nil, lex.error("attempting to parse an empty input; check that your input string or stream contains the expected JSON")
			}
			fallthrough
		default:
			return nil, lex.unexpected("'[', '{', or a literal", "value")
		}
		// v is complete. It may complete what is around it.
		for {
			if len(around) == 0 {
				if lex.next(); lex.token != jsonEnd {
					return nil, lex.unexpected(jsonEnd, "value")
				}
				return v, nil
			}
			c := around[len(around)-1]
			lex.next()
			if !c.isSet {
				c.elems = append(c.elems, v)
				if lex.token == jsonComma {
					lex.next()
					break
				}
				if lex.token != jsonCloseList {
					return nil, lex.unexpected(jsonCloseList, "array")
				}
				v = List(c.elems...)
			} else {
				c.attrs = append(c.attrs, Attr{Sym: c.key, Value: v})
				if lex.token == jsonComma {
					lex.next()
					if err := key(c); err != nil {
						return nil, err
					}
					break
				}
				if lex.token != jsonCloseSet {
					return nil, lex.unexpected(jsonCloseSet, "object")
				}
				slices.Reverse(c.attrs) // the last of two equal names counts
				v = Attrs(newAttrSet(c.attrs))
			}
			around = around[:len(around)-1]
		}
	}
}

func jsonNumberValue(s string) *Value {
	if !strings.ContainsAny(s, ".eE") {
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return Int(i)
		}
		if u, err := strconv.ParseUint(s, 10, 64); err == nil {
			return Int(int64(u)) // Nix takes the same bits
		}
	}
	f, _ := strconv.ParseFloat(s, 64) // infinite if s is too large
	return Float(f)
}

// jsonToken is a kind of token, under the name that it has in errors.
type jsonToken string

const (
	jsonNull      jsonToken = "null literal"
	jsonTrue      jsonToken = "true literal"
	jsonFalse     jsonToken = "false literal"
	jsonString    jsonToken = "string literal"
	jsonNumber    jsonToken = "number literal"
	jsonOpenList  jsonToken = "'['"
	jsonOpenSet   jsonToken = "'{'"
	jsonCloseList jsonToken = "']'"
	jsonCloseSet  jsonToken = "'}'"
	jsonColon     jsonToken = "':'"
	jsonComma     jsonToken = "','"
	jsonEnd       jsonToken = "end of input"
	jsonInvalid   jsonToken = "<parse error>"
)

type jsonLexer struct {
	text  string
	start int // of the last string or number, which is where "last read" starts
	pos   int // of the next byte
	past  int // how often the end was read as if it were a byte

	token  jsonToken
	str    string // the text of a string or a number
	reason string // of jsonInvalid
}

func (l *jsonLexer) error(msg string) error {
	line := strings.Count(l.text[:l.pos], "\n")
	column := l.pos - (strings.LastIndexByte(l.text[:l.pos], '\n') + 1) + l.past
	return fmt.Errorf("[json.exception.parse_error.101] parse error at line %d, column %d: %s", line+1, column, msg)
}

// unexpected is the error of a token that cannot be where it is.
func (l *jsonLexer) unexpected(expected jsonToken, context string) error {
	var msg strings.Builder
	msg.WriteString("syntax error while parsing " + context + " - ")
	if l.token == jsonInvalid {
		msg.WriteString(l.reason + "; last read: '")
		for i := l.start; i < l.pos; i++ {
			if c := l.text[i]; c < 0x20 {
				fmt.Fprintf(&msg, "<U+%04X>", c)
			} else {
				msg.WriteByte(c)
			}
		}
		msg.WriteByte('\'')
	} else {
		msg.WriteString("unexpected " + string(l.token))
	}
	if expected != "" {
		msg.WriteString("; expected " + string(expected))
	}
	return l.error(msg.String())
}

// byteOrderMark skips a byte order mark at the start of the text.
func (l *jsonLexer) byteOrderMark() error {
	const mark = "\ufeff"
	if l.peek() != mark[0] {
		return nil
	}
	for i := range len(mark) {
		if c, _ := l.read(); c != mark[i] {
			l.token, l.reason = jsonInvalid, "invalid BOM; must be 0xEF 0xBB 0xBF if given"
			return l.unexpected("", "value")
		}
	}
	return nil
}

// read gives the next byte, or 0 and false at the end.
func (l *jsonLexer) read() (byte, bool) {
	if l.pos == len(l.text) {
		l.past = 1
		return 0, false
	}
	l.pos++
	return l.text[l.pos-1], true
}

// peek gives the next byte, or 0 at the end.
func (l *jsonLexer) peek() byte {
	if l.pos == len(l.text) {
		return 0
	}
	return l.text[l.pos]
}

func (l *jsonLexer) next() {
	for l.pos < len(l.text) && strings.IndexByte(" \t\n\r", l.text[l.pos]) >= 0 {
		l.pos++
	}
	c, ok := l.read()
	if !ok {
		l.token = jsonEnd
		return
	}
	var err error
	switch c {
	case '[':
		l.token = jsonOpenList
	case ']':
		l.token = jsonCloseList
	case '{':
		l.token = jsonOpenSet
	case '}':
		l.token = jsonCloseSet
	case ':':
		l.token = jsonColon
	case ',':
		l.token = jsonComma
	case 't':
		err = l.literal("true", jsonTrue)
	case 'f':
		err = l.literal("false", jsonFalse)
	case 'n':
		err = l.literal("null", jsonNull)
	case '"':
		err = l.string()
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		err = l.number(c)
	case 0: // the library takes it for the end
		l.token = jsonEnd
	default:
		err = errors.New("invalid literal")
	}
	if err != nil {
		l.token, l.reason = jsonInvalid, err.Error()
	}
}

func (l *jsonLexer) literal(word string, token jsonToken) error {
	for i := 1; i < len(word); i++ {
		if c, ok := l.read(); !ok || c != word[i] {
			return errors.New("invalid literal")
		}
	}
	l.token = token
	return nil
}

func (l *jsonLexer) number(c byte) error {
	l.start = l.pos - 1
	digits := func() bool {
		start := l.pos
		for c := l.peek(); c >= '0' && c <= '9'; c = l.peek() {
			l.pos++
		}
		return l.pos > start
	}
	expect := func(what string) error {
		l.read()
		return errors.New("invalid number; expected " + what)
	}
	if c == '-' {
		if c = l.peek(); c < '0' || c > '9' {
			return expect("digit after '-'")
		}
		l.pos++
	}
	if c != '0' {
		digits()
	}
	if l.peek() == '.' {
		l.pos++
		if !digits() {
			return expect("digit after '.'")
		}
	}
	if c := l.peek(); c == 'e' || c == 'E' {
		l.pos++
		what := "'+', '-', or digit after exponent"
		if c := l.peek(); c == '+' || c == '-' {
			l.pos++
			what = "digit after exponent sign"
		}
		if !digits() {
			return expect(what)
		}
	}
	l.token, l.str = jsonNumber, l.text[l.start:l.pos]
	return nil
}

func (l *jsonLexer) string() error {
	l.start = l.pos - 1
	var out strings.Builder
	for {
		c, ok := l.read()
		switch {
		case !ok:
			return errors.New("invalid string: missing closing quote")
		case c == '"':
			l.token, l.str = jsonString, out.String()
			return nil
		case c == '\\':
			if err := l.escape(&out); err != nil {
				return err
			}
		case c < 0x20:
			names := strings.Fields("NUL SOH STX ETX EOT ENQ ACK BEL BS HT LF VT FF CR SO SI DLE DC1 DC2 DC3 DC4 NAK SYN ETB CAN EM SUB ESC FS GS RS US")
			short := map[byte]string{'\b': ` or \b`, '\t': ` or \t`, '\n': ` or \n`, '\f': ` or \f`, '\r': ` or \r`}[c]
			return fmt.Errorf(`invalid string: control character U+%04X (%s) must be escaped to \u%04X%s`, c, names[c], c, short)
		case c < utf8.RuneSelf:
			out.WriteByte(c)
		default:
			l.pos--
			if err := l.utf8(&out); err != nil {
				return err
			}
		}
	}
}

// utf8 copies a character of more than one byte.
func (l *jsonLexer) utf8(out *strings.Builder) error {
	r, size := utf8.DecodeRuneInString(l.text[l.pos:])
	if r != utf8.RuneError || size > 1 {
		out.WriteString(l.text[l.pos : l.pos+size])
		l.pos += size
		return nil
	}
	// The library reads up to the first byte that cannot follow.
	bad, ok := invalidUTF8(l.text[l.pos:])
	if ok {
		l.pos += bad + 1
	} else {
		l.pos, l.past = len(l.text), 1
	}
	return errors.New("invalid string: ill-formed UTF-8 byte")
}

func (l *jsonLexer) escape(out *strings.Builder) error {
	c, _ := l.read()
	if i := strings.IndexByte(`"\/bfnrt`, c); i >= 0 {
		out.WriteByte("\"\\/\b\f\n\r\t"[i])
		return nil
	}
	if c != 'u' {
		return errors.New("invalid string: forbidden character after backslash")
	}
	r, err := l.hex()
	if err != nil {
		return err
	}
	switch {
	case r >= 0xd800 && r < 0xdc00:
		missing := errors.New("invalid string: surrogate U+D800..U+DBFF must be followed by U+DC00..U+DFFF")
		if c, _ := l.read(); c != '\\' {
			return missing
		}
		if c, _ := l.read(); c != 'u' {
			return missing
		}
		low, err := l.hex()
		if err != nil {
			return err
		}
		if low < 0xdc00 || low > 0xdfff {
			return missing
		}
		r = 0x10000 + (r-0xd800)<<10 + (low - 0xdc00)
	case r >= 0xdc00 && r < 0xe000:
		return errors.New("invalid string: surrogate U+DC00..U+DFFF must follow U+D800..U+DBFF")
	}
	out.WriteRune(r)
	return nil
}

func (l *jsonLexer) hex() (rune, error) {
	var r rune
	for range 4 {
		c, _ := l.read()
		i := strings.IndexByte("0123456789abcdefABCDEF", c)
		if i < 0 {
			return 0, errors.New(`invalid string: '\u' must be followed by 4 hex digits`)
		}
		if i > 15 {
			i -= 6
		}
		r = r<<4 | rune(i)
	}
	return r, nil
}
