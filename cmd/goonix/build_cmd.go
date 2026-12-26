package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"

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
	ev, err = a.configure(eval.NewEvaluator().WithEffects(eval.ChrootIOEffects{PhysRoot: physRoot, Place: place}))
	if err != nil {
		return err
	}
	var pkgs []eval.Package
	err = a.each(ev, func(auto, v *eval.Value) error {
		found, err := ev.Packages(auto, v)
		pkgs = append(pkgs, found...)
		return err
	})
	if err != nil {
		return err
	}
	var targets []builder.Target
	written, targeted := map[string]bool{}, map[string]bool{}
	for _, p := range pkgs {
		drvPath, err := p.DrvPath(ev)
		if err != nil {
			return err
		}
		output, err := p.OutputName(ev, drvPath)
		if err != nil {
			return err
		}
		gd, ok := ev.RegisteredDerivation(drvPath)
		if !ok {
			return fmt.Errorf("derivation '%s' was not registered during evaluation", drvPath)
		}
		if gd.Outputs[output] == nil {
			return fmt.Errorf("derivation '%s' does not have an output named '%s'", drvPath, output)
		}
		// Every output is built, whichever the package stands for.
		if targeted[drvPath] {
			continue
		}
		targeted[drvPath] = true
		targets = append(targets, builder.Target{DrvPath: drvPath})
		if err := writeRegisteredDrvClosure(st, ev, drvPath, written); err != nil {
			return err
		}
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
	if err := b.Build(targets...); err != nil {
		return err
	}
	for _, t := range targets {
		gd, _ := ev.RegisteredDerivation(t.DrvPath)
		if err := printOutputs(st, gd); err != nil {
			return err
		}
	}
	return nil
}

// printOutputs prints the name and path of every output.
func printOutputs(st *local.Store, gd *gonixdrv.Derivation) error {
	outPaths, err := store.LogicalOutputPaths(gd)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(outPaths)) {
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

func writeRegisteredDrvClosure(st *local.Store, ev *eval.Evaluator, drvPath string, seen map[string]bool) error {
	if seen[drvPath] {
		return nil
	}
	seen[drvPath] = true
	gd, ok := ev.RegisteredDerivation(drvPath)
	if !ok {
		return fmt.Errorf("derivation %s was not registered during eval", drvPath)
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
