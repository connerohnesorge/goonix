// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"

	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
	"github.com/connerohnesorge/goonix/substituter"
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
	// a database connection. downloads limits how many paths are substituted at
	// once, like Nix's max-substitution-jobs. It does not limit the questions
	// whether the cache has a path.
	lookups, downloads chan struct{}
	// turns limits how many derivations build, and how many hold or wait for
	// the locks of their outputs. There are more of those, because another
	// goonix can hold a lock for as long as it builds.
	turns *turns
	// sandbox is locked while the first build that needs one fetches what every
	// sandbox has.
	sandbox struct {
		goalLock
		ready bool
	}

	mu    sync.Mutex
	goals map[string]*goal
}

// goal is the state of one derivation. Its lock is held while the derivation is
// realised. Derivations have no cycles, so holding it while waiting for the
// inputs is safe.
type goal struct {
	goalLock
	place place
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
	builds = min(max(1, builds), 1<<16)
	return &realiser{
		b:         b,
		lookups:   make(chan struct{}, 16),
		downloads: make(chan struct{}, 16),
		turns:     newTurns(builds+32, builds),
		goals:     map[string]*goal{},
	}, nil
}

// run makes the outputs of targets valid.
func (r *realiser) run(targets []Target) error {
	ctx, stop := context.WithCancelCause(context.Background())
	defer stop(nil)
	r.turns.wake()
	defer r.turns.sleep()
	for _, t := range targets {
		r.turns.target(&r.goal(t.DrvPath).place)
	}
	r.turns.all(len(targets), func(i int) { _ = r.realise(ctx, stop, targets[i].DrvPath, targets[i].Outputs) })
	return context.Cause(ctx)
}

func (r *realiser) goal(drvPath string) *goal {
	r.mu.Lock()
	defer r.mu.Unlock()
	g := r.goals[drvPath]
	if g == nil {
		g = &goal{place: place{key: goalKey(drvPath)}, valid: map[string]bool{}}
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
	r.turns.lock(&g.goalLock)
	defer func() {
		// Who waits for the goal must find that it failed, and why.
		if err != nil {
			stop(err)
		}
		r.turns.unlock(&g.goalLock)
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

	inputs := slices.Collect(maps.Keys(d.InputDerivations))
	places := make([]*place, len(inputs))
	for i, in := range inputs {
		places[i] = &r.goal(in).place
	}
	r.turns.needs(&g.place, places)
	r.turns.all(len(inputs), func(i int) { _ = r.realise(ctx, stop, inputs[i], d.InputDerivations[inputs[i]]) })
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}

	if err := r.fetchSandboxPaths(ctx, drvPath, d); err != nil {
		return err
	}
	err = r.turns.take(ctx, &r.turns.ready, &g.place, func() error { return r.build(ctx, g, drvPath, d, outPaths) })
	if err != nil {
		return fmt.Errorf("build %s: %w", drvPath, err)
	}
	r.turns.finish(&g.place)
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

// goalKey orders derivations by name, like Nix.
func goalKey(drvPath string) string {
	_, name, _ := strings.Cut(path.Base(drvPath), "-")
	return name + "$" + drvPath
}

// valid reports whether the store has p.
func (r *realiser) valid(ctx context.Context, p string) (ok bool, err error) {
	err = within(ctx, r.lookups, func() (err error) {
		ok, err = r.b.Store.HasPath(p)
		return err
	})
	return ok, err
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
				downloading := false
				r.turns.mayWait(slowCache, func(waiting func()) {
					found := substituter.WithFound(ctx, func() {
						waiting()
						select {
						case r.downloads <- struct{}{}:
							downloading = true
						case <-ctx.Done():
						}
					})
					valid = b.trySubstitutePath(found, p)
				})
				if downloading {
					<-r.downloads
				}
				if ctx.Err() != nil {
					return false, context.Cause(ctx)
				}
				if valid {
					r.turns.finish(&g.place)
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

// slowCache is how long the builds wait for an answer of the cache, or for the
// shell of the sandbox. A longer wait can change their order.
const slowCache = 2 * time.Second

// fetchSandboxPaths downloads what every sandbox has, if d is the first
// derivation that needs one. A build that has the locks of its outputs must not
// do it: one of those outputs can be in the closure.
func (r *realiser) fetchSandboxPaths(ctx context.Context, drvPath string, d *gonixdrv.Derivation) error {
	if r.b.Config.Substituter == nil || nativeBuilds || strings.HasPrefix(d.Builder, "builtin:") || r.b.checkRequirements(drvPath, d) != nil {
		return nil
	}
	r.turns.lock(&r.sandbox.goalLock)
	defer r.turns.unlock(&r.sandbox.goalLock)
	if r.sandbox.ready {
		return nil
	}
	missing, err := r.b.missingSandboxPaths()
	if err != nil {
		return err
	}
	r.turns.mayWait(slowCache, func(func()) {
		for _, p := range missing {
			r.b.trySubstitutePath(ctx, p)
		}
	})
	r.sandbox.ready = true
	return context.Cause(ctx)
}

// build builds d. Outputs that are already valid are left alone; when every
// output is valid there is nothing to do.
func (r *realiser) build(ctx context.Context, g *goal, drvPath string, d *gonixdrv.Derivation, outPaths map[string]string) error {
	b := r.b
	missing, err := b.missingOutputs(outPaths)
	if err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}
	// From here on only this process may write the outputs. Another one may
	// have built them while this one waited.
	locked := make([]string, 0, len(outPaths))
	for _, p := range outPaths {
		locked = append(locked, p)
	}
	var unlock func()
	r.turns.mayWait(0, func(waiting func()) { unlock, err = b.Store.LockPathsContext(ctx, waiting, locked...) })
	if err != nil {
		return err
	}
	defer unlock()
	if missing, err = b.missingOutputs(outPaths); err != nil || len(missing) == 0 {
		return err
	}
	err = r.turns.take(ctx, &r.turns.builds, &g.place, func() error {
		// The sandbox leaves out what is not there, and a builder can miss a
		// file and still succeed.
		for _, src := range d.InputSources {
			if _, err := os.Lstat(local.PhysicalPath(b.Store.Root, src)); err != nil {
				return fmt.Errorf("input source '%s' is not in the store: %w", src, err)
			}
		}
		if err := b.checkRequirements(drvPath, d); err != nil {
			return err
		}
		// The next build starts when this one has.
		started := sync.OnceFunc(r.turns.sleep)
		defer r.turns.wake()
		defer started()
		return b.run(ctx, drvPath, d, outPaths, started)
	})
	return describeBuilderFailure(drvPath, d, err)
}
