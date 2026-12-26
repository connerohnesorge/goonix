// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build nixpkgsparity

// These tests take hours, so they need a build tag:
//
//	NIX_CONFIG="max-jobs = 4" go test -tags nixpkgsparity -timeout 0 -v -run 'TestFiftyPackages' ./builder
//
// GOONIX_PARITY_STORE names a store to keep, and then a second run goes on where
// the first one stopped. What is in it already is compared again, but not built
// again. The two tests need a store each.

package builder_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
	"github.com/nix-community/go-nix/pkg/nixhash"

	"github.com/connerohnesorge/goonix/builder"
	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/testutil"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
	"github.com/connerohnesorge/goonix/substituter"
)

// parityPackages are attributes of the pinned nixpkgs whose build gives the same
// output every time.
var parityPackages = strings.Fields(`
	acl attr autoconf automake bash bc bison brotli bzip2 cmark coreutils cowsay
	dash diffutils ed expat figlet file findutils flex gawk gmp gnugrep gnumake
	gnum4 gnupatch gnused gnutar gzip hello indent jansson jq less libffi libidn2
	libpng libtasn1 libtool libunistring libuv libyaml lua5_4 lz4 lzip mpfr
	ncurses nettle oniguruma patchelf pcre2 pigz pkg-config popt readline re2c sl
	sqlite time tree which xz yajl zlib zstd
`)

// refusingSubstituter has all that the cache has, but for some paths.
type refusingSubstituter struct {
	*substituter.Client
	refuse map[string]bool
}

func (s refusingSubstituter) TrySubstitute(ctx context.Context, st *local.Store, p string) (bool, error) {
	if s.refuse[p] {
		return false, nil
	}
	return s.Client.TrySubstitute(ctx, st, p)
}

// parityStore is a store with the derivations of an attribute of nixpkgs.
type parityStore struct {
	*local.Store
	ev *eval.Evaluator
}

// openParityStore opens the store at root, or a temporary one.
func openParityStore(t *testing.T, root string) *local.Store {
	t.Helper()
	if root == "" {
		root = t.TempDir()
		t.Cleanup(func() { _ = local.RemoveStoreTree(root) })
	}
	st, err := local.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// evaluating is held while files are added to the store: storeEffects does not lock
// it.
var evaluating sync.Mutex

// instantiateNixpkgs evaluates an attribute and writes its derivations to st.
func instantiateNixpkgs(t *testing.T, st *local.Store, attr string) (parityStore, string) {
	t.Helper()
	evaluating.Lock()
	defer evaluating.Unlock()
	ev := eval.NewEvaluator().WithEffects(storeEffects(st))
	// Without it these tests fail, and are not skipped.
	nixpkgs := filepath.Join(testutil.ModuleRoot(t), "testdata", "nixpkgs")
	expr, err := parser.ParseString(`(import ` + nixpkgs + ` { system = "x86_64-linux"; config = { }; overlays = [ ]; }).` + attr)
	if err != nil {
		t.Fatal(err)
	}
	val, err := ev.EvalWithBuiltins(expr)
	if err != nil {
		t.Fatal(err)
	}
	drvPath, err := eval.ForceStrictDrvPath(ev, val)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeRegisteredClosure(st, ev, drvPath, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	return parityStore{st, ev}, drvPath
}

func (s parityStore) load(drvPath string) (*gonixdrv.Derivation, error) {
	d, ok := s.ev.RegisteredDerivation(drvPath)
	if !ok {
		return nil, errNotRegistered
	}
	return d, nil
}

// compareWithCache compares the outputs of drvPath with those that Nix built for
// the cache.
func (s parityStore) compareWithCache(t *testing.T, cache *substituter.Client, drvPath string) {
	t.Helper()
	outs := s.outputs(t, drvPath)
	for _, name := range slices.Sorted(maps.Keys(outs)) {
		p := outs[name]
		got, err := s.QueryPathMeta(p)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		want, err := cache.FetchNarInfo(p)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if hash := want.NarHash.Format(nixhash.NixBase32, false); got.NarHash != hash || uint64(got.NarSize) != want.NarSize {
			t.Errorf("%s: goonix built %s (%d bytes), Nix %s (%d bytes)", p, got.NarHash, got.NarSize, hash, want.NarSize)
		}
		var refs []string
		for _, r := range want.References {
			refs = append(refs, store.DefaultStoreDir+"/"+strings.TrimPrefix(r, store.DefaultStoreDir+"/"))
		}
		slices.Sort(refs)
		slices.Sort(got.Refs)
		if !slices.Equal(got.Refs, refs) {
			t.Errorf("%s: goonix has references %v, Nix %v", p, got.Refs, refs)
		}
	}
}

// TestFiftyPackagesMatchNix builds each package from source and takes only its
// inputs from the cache.
func TestFiftyPackagesMatchNix(t *testing.T) {
	shared := openParityStore(t, os.Getenv("GOONIX_PARITY_STORE"))
	cache := substituter.NewClient(substituter.Config{})
	names := parityPackages
	if v := os.Getenv("GOONIX_PARITY_PACKAGES"); v != "" {
		names = strings.Fields(v)
	}
	if len(names) == 0 {
		t.Fatal("no packages")
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if buildParityPackage(t, shared, cache, name) {
				return
			}
			// The package is an input of another one, which got it from the
			// cache.
			if !buildParityPackage(t, openParityStore(t, ""), cache, name) {
				t.Error("the package came from the cache")
			}
		})
	}
}

// buildParityPackage realises a package and compares its outputs. It returns false
// when they were not built.
func buildParityPackage(t *testing.T, st *local.Store, cache *substituter.Client, name string) bool {
	t.Helper()
	s, drvPath := instantiateNixpkgs(t, st, name)
	outs := s.outputs(t, drvPath)
	refuse := map[string]bool{}
	for _, p := range outs {
		refuse[p] = true
	}
	b := &builder.Builder{Store: st, Load: s.load, Config: builder.Config{Substituter: refusingSubstituter{cache, refuse}}}
	start := time.Now()
	if err := b.BuildRealisation(drvPath); err != nil {
		t.Fatal(err)
	}
	if !s.built(t, drvPath) {
		return false
	}
	t.Logf("built in %s", time.Since(start).Round(time.Second))
	s.compareWithCache(t, cache, drvPath)
	return true
}

func (s parityStore) outputs(t *testing.T, drvPath string) map[string]string {
	t.Helper()
	d, err := s.load(drvPath)
	if err != nil {
		t.Fatal(err)
	}
	outs, err := store.LogicalOutputPaths(d)
	if err != nil {
		t.Fatal(err)
	}
	return outs
}

// built reports whether goonix built the outputs of drvPath: those are valid and
// have no signature, and the ones from the cache have one.
func (s parityStore) built(t *testing.T, drvPath string) bool {
	t.Helper()
	for _, p := range s.outputs(t, drvPath) {
		if ok, err := s.HasPath(p); err != nil {
			t.Fatal(err)
		} else if !ok {
			return false
		}
		meta, err := s.QueryPathMeta(p)
		if err != nil {
			t.Fatal(err)
		}
		if len(meta.Sigs) != 0 {
			return false
		}
	}
	return true
}

// TestStdenvFromSeedsMatchesNix builds stdenv and all that it needs, from the
// bootstrap seeds of nixpkgs. Only outputs with a fixed hash, which are the seeds
// and the sources, come from the cache. Every derivation that is built on the way
// is compared.
func TestStdenvFromSeedsMatchesNix(t *testing.T) {
	st := openParityStore(t, os.Getenv("GOONIX_PARITY_STORE"))
	cache := substituter.NewClient(substituter.Config{})
	s, drvPath := instantiateNixpkgs(t, st, "stdenv")
	order, err := builder.TopoSort(drvPath, s.load)
	if err != nil {
		t.Fatal(err)
	}
	refuse := map[string]bool{}
	var toBuild []string
	for _, p := range order {
		d, err := s.load(p)
		if err != nil {
			t.Fatal(err)
		}
		if o := d.Outputs["out"]; o != nil && o.HashAlgorithm != "" {
			continue
		}
		toBuild = append(toBuild, p)
		for _, out := range s.outputs(t, p) {
			refuse[out] = true
		}
	}
	b := &builder.Builder{Store: st, Load: s.load, Config: builder.Config{Substituter: refusingSubstituter{cache, refuse}}}
	buildErr := b.BuildRealisation(drvPath)
	compared := 0
	for _, p := range toBuild {
		if s.built(t, p) {
			compared++
			s.compareWithCache(t, cache, p)
		} else if buildErr == nil {
			t.Errorf("goonix did not build %s", p)
		}
	}
	t.Logf("goonix built %d of %d derivations, which are compared", compared, len(toBuild))
	if buildErr != nil {
		t.Fatal(buildErr)
	}
}
