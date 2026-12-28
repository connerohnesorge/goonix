// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package substituter

import (
	"context"
	"sync"
)

// flights shares the result of work that several callers want at a time.
type flights[T any] struct {
	mu      sync.Mutex
	running map[string]*flight[T]
}

type flight[T any] struct {
	done  chan struct{}
	value T
	err   error
	// cancelled is set when the caller that did the work gave up. That says
	// nothing about the work, so another caller takes over.
	cancelled bool
}

// do returns the result of f for key, or that of the caller that runs it now.
func (g *flights[T]) do(ctx context.Context, key string, f func() (T, error)) (T, error) {
	for {
		g.mu.Lock()
		fl, ok := g.running[key]
		if !ok {
			fl = &flight[T]{done: make(chan struct{})}
			if g.running == nil {
				g.running = map[string]*flight[T]{}
			}
			g.running[key] = fl
		}
		g.mu.Unlock()
		if !ok {
			return g.run(ctx, key, fl, f)
		}
		select {
		case <-fl.done:
			if !fl.cancelled {
				return fl.value, fl.err
			}
		case <-ctx.Done():
			var none T
			return none, context.Cause(ctx)
		}
	}
}

// run does the work of fl for its waiters.
func (g *flights[T]) run(ctx context.Context, key string, fl *flight[T], f func() (T, error)) (T, error) {
	fl.cancelled = true // if f panics
	defer func() {
		g.mu.Lock()
		delete(g.running, key)
		g.mu.Unlock()
		close(fl.done)
	}()
	fl.value, fl.err = f()
	fl.cancelled = fl.err != nil && ctx.Err() != nil
	return fl.value, fl.err
}

// limit is how many can do something at a time.
type limit chan struct{}

// enter waits for a place. The caller must leave when err is nil.
func (l limit) enter(ctx context.Context) error {
	select {
	case l <- struct{}{}:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func (l limit) leave() { <-l }
