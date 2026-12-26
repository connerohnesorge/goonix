// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

// span is a part of the string: a group's, or the whole match's. An end of -1
// means that the group is not part of the match.
type span struct{ start, end int }

// match matches the whole of s and gives the groups, the match itself first.
func (re *regex) match(s string) []span {
	m := &regexMatcher{re: re, s: s, whole: true, lineBegin: true}
	if !m.run(0) {
		return nil
	}
	return m.best
}

// all finds the matches in s from left to right. After an empty match, one that
// is not empty is tried for at the same place.
func (re *regex) all(s string) [][]span {
	var out [][]span
	m := &regexMatcher{re: re, s: s, lineBegin: true}
	for at := 0; m.search(at); {
		found := m.best
		out = append(out, found)
		at = found[0].end
		if found[0].start == at {
			if at == len(s) {
				break
			}
			again := &regexMatcher{re: re, s: s, begin: at, lineBegin: m.lineBegin, notEmpty: true}
			if again.run(at) {
				out = append(out, again.best)
				at = again.best[0].end
			} else {
				at++
			}
		}
		m.lineBegin = false
	}
	return out
}

// memoAfter is the number of steps after which the matcher starts to remember
// where it has been. Most matches take fewer, and those that would take a time
// exponential in the length of the string take many more.
const memoAfter = 20000

// maxNested limits the memory for places inside loops whose bodies can match
// nothing. Unlike other places, there can be exponentially many of them.
const maxNested = 1 << 26

type regexMatcher struct {
	re        *regex
	s         string
	whole     bool // only a match that ends where s ends will do
	notEmpty  bool // only a match that is not empty will do
	begin     int  // where the search started
	lineBegin bool // begin is the start of a line

	groups []span
	best   []span
	stack  []regexFrame
	steps  int
	memo   map[regexPlace]bool
	nested int // the bytes of visits in memo
}

// regexPlace is a choice that the matcher has to make. Whether it leads to a
// match does not depend on the groups so far.
type regexPlace struct {
	state int32
	pos   int
	// visits has a byte for each loop whose body can match nothing: how often
	// it has been entered at pos. It lacks the zeros at its end.
	visits string
}

// regexFrame is something to do once it is known if a path leads to a match.
type regexFrame struct {
	todo  regexTodo
	place regexPlace // of todoStart and todoEnd: the group and its former value
}

type regexTodo uint8

const (
	todoStart  regexTodo = iota // restore the start of a group
	todoEnd                     // restore the end of a group
	todoNext                    // try next if there was no match
	todoOther                   // try next too
	todoFound                   // there was a match in the first alternative
	todoRecall                  // note the result in memo
)

// search finds the first match that starts at or after from.
func (m *regexMatcher) search(from int) bool {
	m.begin = from
	m.steps, m.memo, m.nested = 0, nil, 0 // what led to the last match is worth finding again
	for at := from; at <= len(m.s); at++ {
		if first := m.re.first; first != nil {
			for at < len(m.s) && !first.has(m.s[at]) {
				at++
			}
			if at == len(m.s) {
				return false
			}
		}
		if m.run(at) {
			return true
		}
	}
	return false
}

// run looks for a match that starts at pos and leaves it in best. Of the
// matches on the paths that it tries, that is the first of the longest ones. It
// tries both sides of every alternative, but the end of a repetition only if
// repeating once more did not lead to a match.
func (m *regexMatcher) run(pos int) bool {
	if m.groups == nil {
		m.groups = make([]span, m.re.groups)
		for i := range m.groups {
			m.groups[i].end = -1
		}
	}
	m.best = nil
	m.stack = m.stack[:0]
	at := regexPlace{pos: pos}
	for {
		found := m.follow(&at)
		if found && m.whole {
			return true
		}
		if !m.back(&at, found) {
			return m.best != nil
		}
	}
}

// follow goes on from at until it can not, and tells if that is a match.
func (m *regexMatcher) follow(at *regexPlace) bool {
	for {
		m.steps++
		s := &m.re.states[at.state]
		switch s.op {
		case opByte:
			if at.pos == len(m.s) || !s.set.has(m.s[at.pos]) {
				return false
			}
			at.pos++
			at.visits = ""
			at.state = s.next

		case opOpen:
			g := &m.groups[s.group]
			m.push(todoStart, regexPlace{state: s.group, pos: g.start})
			g.start = at.pos
			at.state = s.next

		case opClose:
			g := &m.groups[s.group]
			m.push(todoEnd, regexPlace{state: s.group, pos: g.end})
			g.end = at.pos
			at.state = s.next

		case opLineBegin:
			if at.pos != m.begin || !m.lineBegin {
				return false
			}
			at.state = s.next

		case opLineEnd:
			if at.pos != len(m.s) {
				return false
			}
			at.state = s.next

		case opEither:
			if found, ok := m.recall(*at); ok {
				return found
			}
			m.push(todoOther, *at)
			at.state = s.alt

		case opRepeat:
			if found, ok := m.recall(*at); ok {
				return found
			}
			if s.nullable {
				visits, ok := countVisit(at.visits, int(s.loop))
				if !ok {
					at.state = s.next
					continue
				}
				m.push(todoNext, *at)
				at.visits = visits
			} else {
				m.push(todoNext, *at)
			}
			at.state = s.alt

		case opAccept:
			if m.whole && at.pos != len(m.s) || m.notEmpty && at.pos == m.begin {
				return false
			}
			if m.best == nil || m.best[0].end < at.pos {
				m.best = append(m.best[:0], m.groups...)
			}
			return true
		}
	}
}

// back undoes the path that ended until there is another one to try from at. It
// is false if there is none.
func (m *regexMatcher) back(at *regexPlace, found bool) bool {
	for len(m.stack) > 0 {
		f := m.stack[len(m.stack)-1]
		m.stack = m.stack[:len(m.stack)-1]
		switch f.todo {
		case todoStart:
			m.groups[f.place.state].start = f.place.pos
		case todoEnd:
			m.groups[f.place.state].end = f.place.pos
		case todoNext:
			if found {
				continue
			}
			*at = f.place
			at.state = m.re.states[at.state].next
			return true
		case todoOther:
			if found {
				m.push(todoFound, regexPlace{})
			}
			*at = f.place
			at.state = m.re.states[at.state].next
			return true
		case todoFound:
			found = true
		case todoRecall:
			m.memo[f.place] = found
		}
	}
	return false
}

func (m *regexMatcher) push(todo regexTodo, place regexPlace) {
	m.stack = append(m.stack, regexFrame{todo, place})
}

// recall tells what a place led to if the matcher has been there. It need not
// go there again even for a longer match: the first visit has found them all.
func (m *regexMatcher) recall(at regexPlace) (found, ok bool) {
	if m.steps < memoAfter {
		return false, false
	}
	if m.memo == nil {
		m.memo = make(map[regexPlace]bool)
	}
	if found, ok = m.memo[at]; ok {
		return found, true
	}
	if at.visits != "" {
		if m.nested > maxNested {
			return false, false
		}
		m.nested += len(at.visits) + 64 // and what the map and the header take
	}
	m.push(todoRecall, at)
	return found, ok
}

// countVisit adds a visit to a loop. It is false for the third one at the same
// place, because the body has matched nothing twice then.
func countVisit(visits string, loop int) (string, bool) {
	counts := make([]byte, max(len(visits), loop+1))
	copy(counts, visits)
	if counts[loop] == 2 {
		return "", false
	}
	counts[loop]++
	return string(counts), true
}
