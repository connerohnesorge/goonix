// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package substituter

import (
	"context"
	"errors"
	"testing"
	"time"
)

// startFlight runs f for the key "k" and returns once it is running.
func startFlight(g *flights[int], f func() (int, error)) (done chan error) {
	running := make(chan struct{})
	done = make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- errors.New("panic")
			}
		}()
		_, err := g.do(context.Background(), "k", func() (int, error) {
			close(running)
			return f()
		})
		done <- err
	}()
	<-running
	return done
}

func TestFlightSharesFailure(t *testing.T) {
	var g flights[int]
	fail, end := errors.New("wrong hash"), make(chan struct{})
	first := startFlight(&g, func() (int, error) { <-end; return 0, fail })
	second := make(chan error, 1)
	go func() {
		_, err := g.do(context.Background(), "k", func() (int, error) { return 0, errors.New("done twice") })
		second <- err
	}()
	time.Sleep(20 * time.Millisecond) // for the second call to wait
	close(end)
	for _, err := range []error{<-first, <-second} {
		if err != fail {
			t.Errorf("%v", err)
		}
	}
	if v, err := g.do(context.Background(), "k", func() (int, error) { return 7, nil }); v != 7 || err != nil {
		t.Errorf("a later call: %d, %v", v, err)
	}
}

func TestFlightWaiterIsCancelled(t *testing.T) {
	var g flights[int]
	end := make(chan struct{})
	first := startFlight(&g, func() (int, error) { <-end; return 0, nil })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := g.do(ctx, "k", func() (int, error) { return 0, nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	close(end)
	if err := <-first; err != nil {
		t.Error(err)
	}
}

func TestFlightThatPanics(t *testing.T) {
	var g flights[int]
	if err := <-startFlight(&g, func() (int, error) { panic("x") }); err == nil {
		t.Error("no panic")
	}
	if v, err := g.do(context.Background(), "k", func() (int, error) { return 7, nil }); v != 7 || err != nil {
		t.Errorf("%d, %v", v, err)
	}
}

func TestLimitIsCancelled(t *testing.T) {
	l := make(limit, 1)
	if err := l.enter(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.enter(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	l.leave()
	if err := l.enter(context.Background()); err != nil {
		t.Error(err)
	}
}
