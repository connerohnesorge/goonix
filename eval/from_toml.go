// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
	"github.com/pelletier/go-toml/v2/unstable"
)

func builtinFromTOML(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	text, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, err
	}
	v, err := parseTOMLDocument(ev, text)
	if err != nil {
		return nil, evalErr(pos, "while parsing TOML: %v", err)
	}
	return v, nil
}

// maxTOMLDepth is how deep arrays may nest. The parser calls itself for each.
const maxTOMLDepth = 200000

func parseTOMLDocument(ev *Evaluator, src string) (*Value, error) {
	depth := 0
	for i := range len(src) { // with those in strings and comments, which does no harm
		switch src[i] {
		case '[', '{':
			if depth++; depth > maxTOMLDepth {
				return nil, errStackOverflow
			}
		case ']', '}':
			depth = max(depth-1, 0)
		}
	}
	var p unstable.Parser
	p.Reset([]byte(src))
	doc := &tomlDoc{ev: ev, root: Attrs(&AttrSet{}), cur: nil, closed: map[*Value]bool{}, inline: map[*Value]bool{}, arrays: map[*Value][]*Value{}}
	doc.cur = doc.root
	timestamps := ev.xp != nil && ev.xp["parse-toml-timestamps"]
	for p.NextExpression() {
		n := p.Expression()
		switch n.Kind {
		case unstable.Comment:
			continue
		case unstable.Table:
			t, err := doc.define(tomlKey(n), false)
			if err != nil {
				return nil, err
			}
			doc.cur = t
		case unstable.ArrayTable:
			t, err := doc.define(tomlKey(n), true)
			if err != nil {
				return nil, err
			}
			doc.cur = t
		case unstable.KeyValue:
			val, err := doc.value(n.Value(), timestamps)
			if err != nil {
				return nil, err
			}
			if err := doc.insert(doc.cur, tomlKey(n), val); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unexpected TOML node %s", n.Kind)
		}
	}
	if err := p.Error(); err != nil {
		return nil, err
	}
	return doc.root, nil
}

type tomlDoc struct {
	ev     *Evaluator
	root   *Value
	cur    *Value
	closed map[*Value]bool     // tables closed by a header or a dotted key
	inline map[*Value]bool     // inline tables, which stay immutable
	arrays map[*Value][]*Value // the elements of lists that [[array of tables]] made
}

func tomlKey(n *unstable.Node) []string {
	var keys []string
	it := n.Key()
	for it.Next() {
		keys = append(keys, string(it.Node().Data))
	}
	return keys
}

func (d *tomlDoc) put(set *Value, key string, val *Value) {
	set.Attrs().put(Attr{Sym: d.ev.Intern.Intern(key), Value: val})
}

func (d *tomlDoc) get(set *Value, key string) (*Value, bool) {
	b := set.Attrs().Get(d.ev.Intern.Intern(key))
	if b == nil {
		return nil, false
	}
	return b.Value, true
}

// define creates a [table] or [[array]] header, descending into the last
// element of an array-of-tables the way TOML 1.0 specifies.
func (d *tomlDoc) define(keys []string, array bool) (*Value, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("empty TOML table name")
	}
	cur := d.root
	for i, k := range keys {
		last := i == len(keys)-1
		existing, ok := d.get(cur, k)
		if !last {
			if !ok {
				t := Attrs(&AttrSet{})
				d.put(cur, k, t)
				cur = t
				continue
			}
			if existing.Kind == VKList && len(existing.List()) > 0 && existing.List()[len(existing.List())-1].Kind == VKAttrs {
				cur = existing.List()[len(existing.List())-1]
				continue
			}
			if existing.Kind == VKAttrs {
				if d.inline[existing] {
					return nil, fmt.Errorf("[error] toml::insert_value: inserting to an inline table (%s) but inline tables are immutable", k)
				}
				cur = existing
				continue
			}
			return nil, fmt.Errorf("TOML key %q is not a table", k)
		}
		if array {
			var list *Value
			if ok && existing.Kind == VKList && d.arrays[existing] != nil {
				list = existing
			} else if ok {
				return nil, fmt.Errorf("[error] toml::insert_value: array of table (%q) collides with existing value", k)
			} else {
				list = List()
				d.put(cur, k, list)
			}
			t := Attrs(&AttrSet{})
			d.arrays[list] = append(d.arrays[list], t)
			*list = *List(d.arrays[list]...)
			return t, nil
		}
		if ok && existing.Kind == VKAttrs {
			// A header may reopen a parent that another header created.
			// A dotted key closes its table, so [a] after a.b = 1 is an error,
			// matching toml11. A second header is also an error.
			if d.closed[existing] {
				return nil, fmt.Errorf("[error] toml::insert_value: table (%q) already exists.", k)
			}
			d.closed[existing] = true
			return existing, nil
		}
		if ok && existing.Kind == VKList {
			return nil, fmt.Errorf("[error] toml::insert_value: array of tables (%q) already exists.", k)
		}
		if ok {
			return nil, fmt.Errorf("[error] toml::insert_value: value (%q) already exists.", strings.Join(keys, "."))
		}
		t := Attrs(&AttrSet{})
		d.closed[t] = true
		d.put(cur, k, t)
		return t, nil
	}
	return cur, nil
}

func (d *tomlDoc) insert(cur *Value, keys []string, val *Value) error {
	if len(keys) == 0 {
		return fmt.Errorf("empty TOML key")
	}
	for i, k := range keys {
		if i == len(keys)-1 {
			if _, ok := d.get(cur, k); ok {
				return fmt.Errorf("[error] toml::insert_value: value (%q) already exists.", k)
			}
			d.put(cur, k, val)
			return nil
		}
		existing, ok := d.get(cur, k)
		if !ok {
			t := Attrs(&AttrSet{})
			// Dotted keys close the tables they create. [a] after a.b = 1
			// is "table already exists"; [a.b] then [a] stays valid because
			// that parent is created by a header and is not closed.
			d.closed[t] = true
			d.put(cur, k, t)
			cur = t
			continue
		}
		if existing.Kind != VKAttrs {
			return fmt.Errorf("TOML key %q is not a table", k)
		}
		if d.inline[existing] {
			return fmt.Errorf("[error] toml::insert_value: inserting to an inline table (%s) but inline tables are immutable", k)
		}
		cur = existing
	}
	return nil
}

func (d *tomlDoc) value(n *unstable.Node, timestamps bool) (*Value, error) {
	if n == nil {
		return nil, fmt.Errorf("missing TOML value")
	}
	switch n.Kind {
	case unstable.String:
		return Str(string(n.Data), 0), nil
	case unstable.Bool:
		return Bool(string(n.Data) == "true"), nil
	case unstable.Integer:
		if !tomlInteger.Match(n.Data) {
			return nil, fmt.Errorf("invalid number %s", n.Data)
		}
		i, err := parseTOMLInt(string(n.Data))
		if err != nil {
			return nil, err
		}
		return Int(i), nil
	case unstable.Float:
		if !tomlFloat.Match(n.Data) {
			return nil, fmt.Errorf("invalid number %s", n.Data)
		}
		raw := strings.ToLower(strings.ReplaceAll(string(n.Data), "_", ""))
		switch raw {
		case "nan", "+nan":
			return Float(math.NaN()), nil
		case "-nan":
			return Float(math.Copysign(math.NaN(), -1)), nil
		}
		f, err := strconv.ParseFloat(raw, 64)
		if errors.Is(err, strconv.ErrRange) {
			f, err = math.Copysign(math.MaxFloat64, f), nil // as in Nix
		}
		if err != nil {
			return nil, err
		}
		// inf and nan are Nix floats. toJSON prints them as null.
		return Float(f), nil
	case unstable.Array:
		var elems []*Value
		for c := n.Child(); c != nil; c = c.Next() {
			el, err := d.value(c, timestamps)
			if err != nil {
				return nil, err
			}
			elems = append(elems, el)
		}
		return List(elems...), nil
	case unstable.InlineTable:
		t := Attrs(&AttrSet{})
		for c := n.Child(); c != nil; c = c.Next() {
			if c.Kind != unstable.KeyValue {
				continue
			}
			val, err := d.value(c.Value(), timestamps)
			if err != nil {
				return nil, err
			}
			if err := d.insert(t, tomlKey(c), val); err != nil {
				return nil, err
			}
		}
		d.closed[t] = true
		d.inline[t] = true
		return t, nil
	case unstable.LocalDate, unstable.LocalTime, unstable.LocalDateTime, unstable.DateTime:
		if !timestamps {
			return nil, fmt.Errorf("Dates and times are not supported")
		}
		stamp := Attrs(&AttrSet{})
		d.put(stamp, "_type", Str("timestamp", 0))
		d.put(stamp, "value", Str(nixTOMLTimestamp(string(n.Data)), 0))
		return stamp, nil
	default:
		return nil, fmt.Errorf("TOML value %s", n.Kind)
	}
}

// The parser takes more than TOML allows, such as 01 and 1__0.
var (
	tomlInteger = regexp.MustCompile(`^([+-]?(0|[1-9](_?[0-9])*)|0x[0-9a-fA-F](_?[0-9a-fA-F])*|0o[0-7](_?[0-7])*|0b[01](_?[01])*)$`)
	tomlFloat   = regexp.MustCompile(`^[+-]?(inf|nan|(0|[1-9](_?[0-9])*)(\.[0-9](_?[0-9])*)?([eE][+-]?[0-9](_?[0-9])*)?)$`)
)

// parseTOMLInt reads an integer. One that does not fit becomes the nearest that
// does, as in Nix, but of a binary one the last 64 bits count.
// lib.fromHexString of nixpkgs needs that.
func parseTOMLInt(s string) (int64, error) {
	s = strings.ReplaceAll(s, "_", "")
	if digits, ok := strings.CutPrefix(s, "0b"); ok {
		var n uint64
		for _, d := range digits {
			n = n<<1 | uint64(d-'0')
		}
		return int64(n), nil
	}
	base := 10
	for prefix, b := range map[string]int{"0x": 16, "0o": 8} {
		if digits, ok := strings.CutPrefix(s, prefix); ok {
			s, base = digits, b
		}
	}
	// ParseInt gives the nearest integer with its range error.
	n, err := strconv.ParseInt(s, base, 64)
	if errors.Is(err, strconv.ErrRange) {
		err = nil
	}
	return n, err
}

// nixTOMLTimestamp matches toml11's printer: a space between a date and a
// time becomes 'T'. The rest of the literal is kept.
func nixTOMLTimestamp(raw string) string {
	raw = strings.TrimSpace(raw)
	date, rest, ok := strings.Cut(raw, " ")
	if !ok || len(date) != 10 || len(rest) < 8 {
		return raw
	}
	return date + "T" + rest
}
