// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build nixpkgsparity && linux

// These tests take hours, so they need a build tag:
//
//	NIX_CONFIG="max-jobs = 4" go test -tags nixpkgsparity -timeout 0 -v -run 'TestFiftyPackages' ./internal/builder
//
// GOONIX_PARITY_STORE names a store to keep, and then a second run goes on where
// the first one stopped. What is in it already is compared again, but not built
// again. The two tests need a store each. GOONIX_PARITY_PACKAGES names packages to
// build instead of all, and GOONIX_PARITY_PART=2/6 takes the second of six parts.

package builder_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nix-community/go-nix/pkg/nixhash"
	"golang.org/x/sys/unix"

	"github.com/connerohnesorge/goonix/internal/builder"
	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/local"
	"github.com/connerohnesorge/goonix/internal/substituter"
	"github.com/connerohnesorge/goonix/internal/testutil"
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

// limitStack gives builds the usual stack limit of 8 MiB, as they had when the
// cache was built. The script of libtool has the longest command line in it, which
// Linux takes from that limit. GitHub's machines have 16 MiB, and there a build with
// Nix differs from the cache as well.
func limitStack(t *testing.T) {
	t.Helper()
	var old unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_STACK, &old); err != nil {
		t.Fatal(err)
	}
	if err := unix.Setrlimit(unix.RLIMIT_STACK, &unix.Rlimit{Cur: 8 << 20, Max: old.Max}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Setrlimit(unix.RLIMIT_STACK, &old) })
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

// evaluating is held while files are added to the store: newEvaluator does not
// lock it.
var evaluating sync.Mutex

// instantiateNixpkgs evaluates an attribute and writes its derivations to st.
func instantiateNixpkgs(t *testing.T, st *local.Store, attr string) (parityStore, string) {
	t.Helper()
	evaluating.Lock()
	defer evaluating.Unlock()
	ev := newEvaluator(st)
	// Without it these tests fail, and are not skipped.
	nixpkgs := filepath.Join(testutil.ModuleRoot(t), "testdata", "nixpkgs")
	drvPath, _, err := instantiate(ev, st, `(import `+nixpkgs+` { system = "x86_64-linux"; config = { }; overlays = [ ]; }).`+attr)
	if err != nil {
		t.Fatal(err)
	}
	return parityStore{st, ev}, drvPath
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
	limitStack(t)
	shared := openParityStore(t, os.Getenv("GOONIX_PARITY_STORE"))
	cache := substituter.NewClient(substituter.Config{})
	names := parityPackages
	if v := os.Getenv("GOONIX_PARITY_PACKAGES"); v != "" {
		names = strings.Fields(v)
	}
	if v := os.Getenv("GOONIX_PARITY_PART"); v != "" {
		var part, parts int
		if n, err := fmt.Sscanf(v, "%d/%d", &part, &parts); n != 2 || err != nil || part < 1 || part > parts {
			t.Fatalf("GOONIX_PARITY_PART=%q, want for example 2/6", v)
		}
		var mine []string
		for i, name := range names {
			if i%parts == part-1 {
				mine = append(mine, name)
			}
		}
		names = mine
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
	b := &builder.Builder{Store: st, Load: s.ev.Derivation, Config: builder.Config{Substituter: refusingSubstituter{cache, refuse}}}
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
	d, err := s.ev.Derivation(drvPath)
	if err != nil {
		t.Fatal(err)
	}
	return store.LogicalOutputPaths(d)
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
	limitStack(t)
	st := openParityStore(t, os.Getenv("GOONIX_PARITY_STORE"))
	cache := substituter.NewClient(substituter.Config{})
	s, drvPath := instantiateNixpkgs(t, st, "stdenv")
	order, err := builder.TopoSort(drvPath, s.ev.Derivation)
	if err != nil {
		t.Fatal(err)
	}
	refuse := map[string]bool{}
	var toBuild []string
	for _, p := range order {
		d, err := s.ev.Derivation(p)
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
	b := &builder.Builder{Store: st, Load: s.ev.Derivation, Config: builder.Config{Substituter: refusingSubstituter{cache, refuse}}}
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
