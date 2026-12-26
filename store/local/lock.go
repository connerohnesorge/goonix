// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import (
	"context"
	"os"
	"path/filepath"
	"slices"
)

// lockGC locks <root>/gc.lock: exclusively for garbage collection, shared for
// builds.
func (s *Store) lockGC(exclusive bool) (func(), error) {
	return LockFile(filepath.Join(s.Root, "gc.lock"), exclusive)
}

func (s *Store) locksDir() string { return filepath.Join(s.Root, "locks") }

// LockPaths gives the caller the sole right to write the given store paths
// until unlock is called. Whoever waited must check again whether the paths
// are valid. It is not reentrant. Hold LockForBuild too: garbage collection
// removes the lock files.
func (s *Store) LockPaths(logical ...string) (unlock func(), err error) {
	return s.LockPathsContext(context.Background(), nil, logical...)
}

// LockPathsContext is LockPaths, but gives up when ctx is done. It calls
// waiting, if that is not nil, when someone else has one of the locks: until
// they are done the caller should not keep what they may need.
func (s *Store) LockPathsContext(ctx context.Context, waiting func(), logical ...string) (unlock func(), err error) {
	if err := os.MkdirAll(s.locksDir(), 0o755); err != nil {
		return nil, err
	}
	var held []func()
	unlock = func() {
		for _, u := range slices.Backward(held) {
			u()
		}
	}
	// Always in the same order, so that two callers cannot wait for each other.
	for _, p := range slices.Compact(slices.Sorted(slices.Values(logical))) {
		file := filepath.Join(s.locksDir(), filepath.Base(p))
		u, err := lockFile(file, true, false)
		if err == nil && u == nil {
			if waiting != nil {
				waiting()
			}
			u, err = waitForLock(ctx, file)
		}
		if err != nil {
			unlock()
			return nil, err
		}
		held = append(held, u)
	}
	return unlock, nil
}

// waitForLock is LockFile, but returns when ctx is done. The wait itself cannot
// be interrupted: it goes on by itself then, and gives the lock back.
func waitForLock(ctx context.Context, file string) (func(), error) {
	if ctx.Done() == nil {
		return LockFile(file, true)
	}
	type result struct {
		unlock func()
		err    error
	}
	locked := make(chan result)
	go func() {
		unlock, err := LockFile(file, true)
		select {
		case locked <- result{unlock, err}:
		case <-ctx.Done():
			if err == nil {
				unlock()
			}
		}
	}()
	select {
	case got := <-locked:
		return got.unlock, got.err
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

// HasPath reports whether logicalPath is valid and on disk. A path can be
// registered and yet missing when something other than goonix removed it.
func (s *Store) HasPath(logicalPath string) (bool, error) {
	valid, err := s.IsValidPath(logicalPath)
	if err != nil || !valid {
		return false, err
	}
	_, err = os.Lstat(PhysicalPath(s.Root, logicalPath))
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

// Invalidate makes logicalPath not valid and leaves its files alone.
func (s *Store) Invalidate(logicalPath string) error {
	_, err := s.DB.Exec(`DELETE FROM ValidPaths WHERE path = ?`, logicalPath)
	return err
}

// tempPrefixes start the names of the directories that store objects are
// written in before they are moved into place.
var tempPrefixes = []string{".import-", ".add-", BuildRootPrefix, ValidStashPrefix, trashPrefix}

// trashPrefix starts the names of store objects that gc is deleting.
const trashPrefix = ".trash-"

// BuildRootPrefix starts the names of the directories that a sandboxed build
// has as its root. They are in the store so that outputs can be renamed into
// place.
const BuildRootPrefix = ".build-"

// ValidStashPrefix starts the names of the directories that hold a valid
// output while a builder writes at its path.
const ValidStashPrefix = ".valid-"
