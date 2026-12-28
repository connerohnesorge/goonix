// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestLockPathsContext(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	a, b := "/nix/store/a", "/nix/store/b"
	unlock, err := st.LockPathsContext(context.Background(), func() { t.Error("waits for a free lock") }, b)
	if err != nil {
		t.Fatal(err)
	}
	waits := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	go func() { <-waits; cancel() }()
	if _, err := st.LockPathsContext(ctx, func() { close(waits) }, a, b); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	// The call that gave up kept neither a nor, once it is free, b.
	unlockA, err := st.LockPathsContext(context.Background(), func() { t.Error("a is still locked") }, a)
	if err != nil {
		t.Fatal(err)
	}
	unlockA()
	unlock()
	time.Sleep(100 * time.Millisecond) // for a wait that goes on to get b
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if unlock, err = st.LockPathsContext(ctx, nil, a, b); err != nil {
		t.Fatal(err)
	}
	unlock()
}

// A wait that can be cancelled also ends when the lock is free.
func TestLockPathsContextGetsLock(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	unlock, err := st.LockPaths("/nix/store/a")
	if err != nil {
		t.Fatal(err)
	}
	free := false
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	again, err := st.LockPathsContext(ctx, func() { free = true; unlock() }, "/nix/store/a")
	if err != nil || !free {
		t.Fatalf("%v, waited: %v", err, free)
	}
	defer again()
	if u, err := lockFile(filepath.Join(st.locksDir(), "a"), true, false); u != nil || err != nil {
		t.Errorf("the lock is free: %v", err)
	}
}

func TestConnectionsAreLimited(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for range maxConnections {
		conn, err := st.DB.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := st.DB.Conn(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("one more connection: %v", err)
	}
}
