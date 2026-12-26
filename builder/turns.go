// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"
)

// turns decides which derivation is next when several could go on. That decides
// which one of several failures the user sees.
//
// Nix has one thread for all of them. It goes from the targets to their inputs,
// one level after the other, and handles the derivations of a level in the order
// of their names. A derivation wants to be built as soon as it is known that all
// its inputs are there. So the first builds are those near the targets. When a build
// ends, all that wait for one get in line again, by name, and what only waited for
// that build comes after them.
//
// Here each derivation has its own goroutine. One that is at work, and not
// waiting for something, is awake. Only when none is, the first of those that
// wait for a turn, in Nix's order, gets it.
type turns struct {
	mu    sync.Mutex
	awake int
	// ready and builds are what a derivation takes in turn: first the right to
	// lock its outputs, and then to build.
	ready, builds turnQueue
	// finished counts the derivations that were built or substituted.
	finished int
}

// place says where a derivation is in Nix's order. Its fields belong to turns.mu.
type place struct {
	key    string
	inputs []*place // those that are looked at
	// known is false until a target or a derivation that has this one as an
	// input leads to it. level is the length of the shortest such way.
	known bool
	level int
	// finished is the count of turns after this one was built or substituted,
	// or 0 when it did not have to be.
	finished int
}

// compare is the order of two derivations that wait.
func (t *turns) compare(p, q *place) int {
	if t.finished == 0 {
		return cmp.Or(
			cmp.Compare(p.level, q.level),
			// Nix finds out that it needs no input before it looks at the next
			// level.
			cmp.Compare(min(len(p.inputs), 1), min(len(q.inputs), 1)),
			strings.Compare(p.key, q.key))
	}
	if newP, newQ := p.unblocked() == t.finished, q.unblocked() == t.finished; newP != newQ {
		if newP {
			return 1
		}
		return -1
	}
	return strings.Compare(p.key, q.key)
}

// unblocked is the count of turns when the last input was there.
func (p *place) unblocked() int {
	last := 0
	for _, in := range p.inputs {
		last = max(last, in.finished)
	}
	return last
}

func (p *place) reach(level int) {
	if p.known && p.level <= level {
		return
	}
	p.known, p.level = true, level
	for _, in := range p.inputs {
		in.reach(level + 1)
	}
}

// target says that p is wanted by itself.
func (t *turns) target(p *place) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p.reach(0)
}

// needs says that p cannot be substituted, and needs inputs.
func (t *turns) needs(p *place, inputs []*place) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p.inputs = inputs
	for _, in := range inputs {
		in.reach(p.level + 1)
	}
}

// finish says that p was built or substituted just now.
func (t *turns) finish(p *place) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.finished++
	p.finished = t.finished
}

type turnQueue struct {
	free    int
	waiting []*turn
}

type turn struct {
	place *place
	// given is closed when the turn has come. The waiter is awake from then on.
	given chan struct{}
}

func newTurns(ready, builds int) *turns {
	return &turns{ready: turnQueue{free: ready}, builds: turnQueue{free: builds}}
}

// wake makes one more goroutine awake.
func (t *turns) wake() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.awake++
}

// sleep is the end of a wake.
func (t *turns) sleep() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fallAsleep()
}

func (t *turns) fallAsleep() {
	t.awake--
	if t.awake > 0 {
		return
	}
	// Those that do not have the locks yet may be first in the order of builds.
	for _, q := range []*turnQueue{&t.ready, &t.builds} {
		if q.free == 0 || len(q.waiting) == 0 {
			continue
		}
		next := slices.MinFunc(q.waiting, func(a, b *turn) int { return t.compare(a.place, b.place) })
		q.remove(next)
		q.free--
		t.awake++
		close(next.given)
		return
	}
}

func (q *turnQueue) remove(w *turn) {
	q.waiting = slices.DeleteFunc(q.waiting, func(other *turn) bool { return other == w })
}

// mayWait calls f, which calls waiting when it has to wait for a long time. Until
// then the caller is awake, or a wait that is none would let the others go first.
// It also sleeps after limit, if that is not 0.
func (t *turns) mayWait(limit time.Duration, f func(waiting func())) {
	var asleep, done bool // belong to t.mu
	waiting := func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if !asleep && !done {
			asleep = true
			t.fallAsleep()
		}
	}
	if limit > 0 {
		defer time.AfterFunc(limit, waiting).Stop()
	}
	f(waiting)
	t.mu.Lock()
	defer t.mu.Unlock()
	done = true
	if asleep {
		t.awake++
	}
}

// take waits for a turn in q, and calls f in it. The caller is awake, and so is
// f.
func (t *turns) take(ctx context.Context, q *turnQueue, p *place, f func() error) error {
	w := &turn{place: p, given: make(chan struct{})}
	t.mu.Lock()
	q.waiting = append(q.waiting, w)
	t.fallAsleep()
	t.mu.Unlock()
	select {
	case <-w.given:
	case <-ctx.Done():
		t.mu.Lock()
		select {
		case <-w.given:
		default:
			q.remove(w)
			t.awake++
			t.mu.Unlock()
			return context.Cause(ctx)
		}
		t.mu.Unlock()
	}
	defer func() {
		t.mu.Lock()
		q.free++
		t.mu.Unlock()
	}()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return f()
}

// goalLock is a lock whose next owner is awake before the last one sleeps. Its
// fields belong to turns.mu.
type goalLock struct {
	locked  bool
	waiting []chan struct{}
}

func (t *turns) lock(l *goalLock) {
	t.mu.Lock()
	if !l.locked {
		l.locked = true
		t.mu.Unlock()
		return
	}
	next := make(chan struct{})
	l.waiting = append(l.waiting, next)
	t.fallAsleep()
	t.mu.Unlock()
	<-next
}

func (t *turns) unlock(l *goalLock) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(l.waiting) == 0 {
		l.locked = false
		return
	}
	t.awake++
	close(l.waiting[0])
	l.waiting = l.waiting[1:]
}

// all calls f for each of n numbers at once, and returns when every call has. The
// caller sleeps in between, but is awake before the last call sleeps.
func (t *turns) all(n int, f func(i int)) {
	var wg sync.WaitGroup
	left := n
	done := func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if left--; left >= 0 {
			t.fallAsleep()
		}
	}
	t.mu.Lock()
	t.awake += n
	t.mu.Unlock()
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer done()
			f(i)
		}()
	}
	// One of the n+1 calls of done, the last one, does not sleep: from then on
	// it is this goroutine that is awake.
	done()
	wg.Wait()
}
