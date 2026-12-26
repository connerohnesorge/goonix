// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"

	"github.com/connerohnesorge/goonix/store"
)

// realiser makes derivation outputs valid the way Nix's goals do: a wanted
// output that is already valid or can be substituted is done, and only a
// derivation that has to be built has its inputs realised. So a cached
// package is fetched with its runtime closure, and its build-time inputs
// (the compiler, the bootstrap stages) are never fetched or built.
//
// Inputs are realised at the same time, within the limit of max-jobs. The first
// failure stops the other builds.
type realiser struct {
	b *Builder
	// lookups limits how much is read from the store at once: each query needs
	// a database connection. substitution limits how many paths are asked of
	// the substituter at once, like Nix's max-substitution-jobs. The substituter
	// has its own limits for the downloads of their closures.
	lookups, substitution chan struct{}
	// ready limits how many derivations hold or wait for the locks of their
	// outputs. It has room for more than max-jobs, because another goonix can
	// hold a lock for as long as it builds.
	ready chan struct{}

	mu    sync.Mutex
	goals map[string]*goal
}

// goal is the state of one derivation. Its lock is held while the derivation is
// realised. Derivations have no cycles, so holding it while waiting for the
// inputs is safe.
type goal struct {
	mu    sync.Mutex
	valid map[string]bool // outputs that are known to be valid
	built bool
}

func (b *Builder) newRealiser() (*realiser, error) {
	settings, err := loadNixSettings()
	if err != nil {
		return nil, err
	}
	builds, err := settings.maxJobs()
	if err != nil {
		return nil, err
	}
	// checkRequirements reports a limit of 0.
	b.slots = make(chan struct{}, min(max(1, builds), 1<<16))
	return &realiser{
		b:            b,
		lookups:      make(chan struct{}, 16),
		substitution: make(chan struct{}, 16),
		ready:        make(chan struct{}, cap(b.slots)+32),
		goals:        map[string]*goal{},
	}, nil
}

// run makes the outputs of targets valid.
func (r *realiser) run(targets []Target) error {
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	var wg sync.WaitGroup
	for _, t := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = r.realise(ctx, stop, t.DrvPath, t.Outputs)
		}()
	}
	wg.Wait()
	return context.Cause(ctx)
}

func (r *realiser) goal(drvPath string) *goal {
	r.mu.Lock()
	defer r.mu.Unlock()
	g := r.goals[drvPath]
	if g == nil {
		g = &goal{valid: map[string]bool{}}
		r.goals[drvPath] = g
	}
	return g
}

// within calls f when slots has room, and returns its error.
func within(ctx context.Context, slots chan struct{}, f func() error) error {
	select {
	case slots <- struct{}{}:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	defer func() { <-slots }()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	return f()
}

// realise makes the outputs in wanted valid (every output when wanted is
// empty), substituting or building drvPath as needed. It calls stop with its
// error, and returns the first one that any call had.
func (r *realiser) realise(ctx context.Context, stop context.CancelCauseFunc, drvPath string, wanted []string) error {
	if err := r.realiseGoal(ctx, stop, drvPath, wanted); err != nil {
		// Errors from before the goal was locked did not call it yet.
		stop(err)
		return context.Cause(ctx)
	}
	return nil
}

func (r *realiser) realiseGoal(ctx context.Context, stop context.CancelCauseFunc, drvPath string, wanted []string) (err error) {
	b := r.b
	var d *gonixdrv.Derivation
	err = within(ctx, r.lookups, func() (err error) {
		d, err = b.Load(drvPath)
		return err
	})
	if err != nil {
		return err
	}
	outPaths, err := store.LogicalOutputPaths(d)
	if err != nil {
		return err
	}
	cfg := b.Store.Config()
	for name, p := range outPaths {
		outPaths[name] = cfg.RewriteDefaultStoreDir(p)
	}
	names := slices.Sorted(slices.Values(wanted))
	if len(names) == 0 {
		names = slices.Sorted(maps.Keys(outPaths))
	}
	g := r.goal(drvPath)
	g.mu.Lock()
	defer func() {
		// Who waits for the goal must find that it failed, and why.
		if err != nil {
			stop(err)
		}
		g.mu.Unlock()
	}()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	done, err := r.available(ctx, g, drvPath, d, outPaths, names)
	if err != nil || done {
		return err
	}
	if g.built {
		return fmt.Errorf("build %s: outputs %v are not valid after building", drvPath, names)
	}
	g.built = true

	var wg sync.WaitGroup
	for _, inp := range slices.Sorted(maps.Keys(d.InputDerivations)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = r.realise(ctx, stop, inp, d.InputDerivations[inp])
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}

	err = within(ctx, r.ready, func() error { return b.buildOne(ctx, drvPath, d, outPaths) })
	if err != nil {
		return fmt.Errorf("build %s: %w", drvPath, err)
	}
	for _, name := range names {
		valid, err := r.valid(ctx, outPaths[name])
		if err != nil {
			return err
		}
		if !valid {
			return fmt.Errorf("build %s: output '%s' is not valid after building", drvPath, name)
		}
		g.valid[name] = true
	}
	return nil
}

// valid reports whether the store has p.
func (r *realiser) valid(ctx context.Context, p string) (ok bool, err error) {
	err = within(ctx, r.lookups, func() (err error) {
		ok, err = r.b.Store.HasPath(p)
		return err
	})
	return ok, err
}

// lockPaths is LockPaths of the store, but gives up when ctx is done.
func (b *Builder) lockPaths(ctx context.Context, paths ...string) (unlock func(), err error) {
	type result struct {
		unlock func()
		err    error
	}
	locked := make(chan result, 1)
	go func() {
		unlock, err := b.Store.LockPaths(paths...)
		locked <- result{unlock, err}
	}()
	select {
	case got := <-locked:
		return got.unlock, got.err
	case <-ctx.Done():
		go func() {
			if got := <-locked; got.err == nil {
				got.unlock()
			}
		}()
		return nil, context.Cause(ctx)
	}
}

// available reports whether the outputs in names are valid, substituting them
// when that is possible.
func (r *realiser) available(ctx context.Context, g *goal, drvPath string, d *gonixdrv.Derivation, outPaths map[string]string, names []string) (bool, error) {
	b := r.b
	for _, name := range names {
		if g.valid[name] {
			continue
		}
		p, ok := outPaths[name]
		if !ok {
			return false, fmt.Errorf("derivation '%s' does not have wanted outputs '%s'", drvPath, name)
		}
		valid, err := r.valid(ctx, p)
		if err != nil {
			return false, err
		}
		if !valid && b.Config.Substituter != nil {
			allowed, err := substitutesAllowed(drvPath, d)
			if err != nil {
				return false, err
			}
			if allowed {
				err := within(ctx, r.substitution, func() error {
					valid = b.trySubstitutePath(ctx, p)
					return context.Cause(ctx)
				})
				if err != nil {
					return false, err
				}
			}
		}
		if !valid {
			return false, nil
		}
		g.valid[name] = true
	}
	return true, nil
}
