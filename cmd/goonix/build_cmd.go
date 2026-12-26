package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
	"github.com/nix-community/go-nix/pkg/narinfo/signature"

	"github.com/connerohnesorge/goonix/builder"
	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
	"github.com/connerohnesorge/goonix/substituter"
)

func cmdBuild(args []string) error {
	var physRoot, substituterURL string
	var allowRelocated bool
	var trustedKeys []string
	a, err := parseExprArgs(map[string]flagSpec{
		"--store":       stringFlag(&physRoot),
		"--substituter": stringFlag(&substituterURL),
		"--trusted-key": listFlag(&trustedKeys),
		// Rewrites store paths when /nix/store cannot be mounted. For tests only.
		"--allow-relocated-store": boolFlag(&allowRelocated),
	}, args)
	if err != nil {
		return err
	}
	if len(a.files) != 1 || len(a.attrs) != 1 || a.stdin {
		return usagef("build expects one file and one attribute")
	}
	if physRoot == "" {
		physRoot = defaultBuildStoreRoot()
	}
	st, err := local.OpenStore(physRoot)
	if err != nil {
		return err
	}
	defer st.Close()

	// Files the evaluation adds to the store (builder scripts, toFile, path
	// coercions) go to the physical store the builder reads from.
	// Garbage collection waits from here on: evaluation already relies on
	// paths that are in the store.
	unlock, err := st.LockForBuild()
	if err != nil {
		return err
	}
	defer unlock()

	var ev *eval.Evaluator
	placed := map[string]bool{}
	place := func(p string, produce func() error) error {
		if placed[p] {
			return nil
		}
		if err := placeSource(st, p, func() []string { return ev.TextReferences(p) }, produce); err != nil {
			return err
		}
		placed[p] = true
		return nil
	}
	subCfg := substituter.Config{CacheURL: substituterURL}
	for _, k := range trustedKeys {
		pk, err := signature.ParsePublicKey(k)
		if err != nil {
			return usagef("invalid --trusted-key %q: %v", k, err)
		}
		subCfg.TrustedKeys = append(subCfg.TrustedKeys, pk)
	}
	sub := substituter.NewClient(subCfg)
	b := &builder.Builder{
		Store: st,
		Config: builder.Config{
			Substituter:    sub,
			AllowRelocated: allowRelocated,
		},
		Load: func(p string) (*gonixdrv.Derivation, error) {
			if d, ok := ev.RegisteredDerivation(p); ok {
				return d, nil
			}
			f, err := os.Open(local.PhysicalPath(st.Root, p))
			if err != nil {
				return nil, err
			}
			defer f.Close()
			return store.ReadDerivation(f)
		},
	}
	target := &buildStore{store: st, builder: b, written: map[string]bool{}}
	ev, err = a.configure(eval.NewEvaluator().WithEffects(eval.ChrootIOEffects{PhysRoot: physRoot, Place: place, Store: target}))
	if err != nil {
		return err
	}
	target.ev = ev
	var fv *eval.Value
	err = a.each(ev, func(auto, v *eval.Value) error {
		var err error
		fv, err = ev.AutoCall(auto, v)
		return err
	})
	if err != nil {
		return err
	}
	drvPath, err := eval.ForceStrictDrvPath(ev, fv)
	if err != nil {
		return err
	}
	gd, err := ev.Derivation(drvPath)
	if err != nil {
		return err
	}
	if err := target.Build(drvPath); err != nil {
		return err
	}
	outPaths, err := store.LogicalOutputPaths(gd)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(outPaths))
	for name := range outPaths {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		p := st.Config().RewriteDefaultStoreDir(outPaths[name])
		// On Windows the result is printed where it is on disk, the path a
		// user runs, as NovaNix prints it.
		if runtime.GOOS == "windows" {
			p = local.PhysicalPath(st.Root, p)
		}
		fmt.Printf("%s=%s\n", name, p)
	}
	return nil
}

// buildStore is the store that goonix build evaluates with. What an evaluation
// reads from the output of a derivation is built first.
type buildStore struct {
	store   *local.Store
	builder *builder.Builder
	ev      *eval.Evaluator
	written map[string]bool // derivations that are in the store
}

func (s *buildStore) IsValid(p string) (bool, error) { return s.store.HasPath(p) }

func (s *buildStore) WriteDerivation(drvPath string) error {
	return writeRegisteredDrvClosure(s.store, s.ev, drvPath, s.written)
}

func (s *buildStore) Build(drvPath string) error {
	if err := s.WriteDerivation(drvPath); err != nil {
		return err
	}
	return s.builder.BuildRealisation(drvPath)
}

func writeRegisteredDrvClosure(st *local.Store, ev *eval.Evaluator, drvPath string, seen map[string]bool) error {
	if seen[drvPath] {
		return nil
	}
	seen[drvPath] = true
	gd, err := ev.Derivation(drvPath)
	if err != nil {
		return err
	}
	for dep := range gd.InputDerivations {
		if err := writeRegisteredDrvClosure(st, ev, dep, seen); err != nil {
			return err
		}
	}
	aterm, err := eval.SerializeGoNixDerivation(gd)
	if err != nil {
		return err
	}
	return st.WriteDerivation(aterm, drvPath)
}

// placeSource writes a file or tree that evaluation adds to the store and makes
// it valid. Without that, no output could refer to it, builds would not see its
// references, and gc would never collect it. A path that is not valid yet is
// written again: what is there may be half a copy from an interrupted run. The
// lock keeps another goonix from replacing a path that is already in use.
func placeSource(st *local.Store, p string, refs func() []string, produce func() error) error {
	if ok, err := st.HasPath(p); err != nil || ok {
		return err
	}
	unlock, err := st.LockPaths(p)
	if err != nil {
		return err
	}
	defer unlock()
	if ok, err := st.HasPath(p); err != nil || ok {
		return err
	}
	if err := produce(); err != nil {
		return err
	}
	phys := local.PhysicalPath(st.Root, p)
	if err := local.MakeReadOnly(phys); err != nil {
		return err
	}
	narHash, narSize, err := local.NarHashAndSize(phys)
	if err != nil {
		return err
	}
	return st.RegisterValidPath(p, narHash, narSize, refs())
}

// defaultBuildStoreRoot is the physical store root build uses without
// --store. On Windows it is C:\nix, so the store is C:\nix\store, NovaNix's
// default and the directory its binary cache's outputs were built in.
func defaultBuildStoreRoot() string {
	if runtime.GOOS == "windows" {
		return `C:\nix`
	}
	return filepath.Join(os.TempDir(), "goonix-build-store")
}
