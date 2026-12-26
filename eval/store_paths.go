// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/fetch"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
)

// This file is about store paths that an expression reads, which can be there
// from before the evaluation.

func (ev *Evaluator) readOnly() bool {
	_, ok := ev.Effects.(ReadOnlyEffects)
	return ok
}

// chroot is the directory that holds the store being written, or empty.
func (ev *Evaluator) chroot() string {
	eff := ev.Effects
	if ro, ok := eff.(ReadOnlyEffects); ok {
		eff = ro.Effects
	}
	if e, ok := eff.(ChrootIOEffects); ok {
		return e.PhysRoot
	}
	return chrootPhysRootFromEnv()
}

// markForeign notes that an expression names p. If this evaluation has not added
// p, it does not know what p refers to.
func (ev *Evaluator) markForeign(p string) {
	if ev.foreign == nil {
		ev.foreign = map[string]bool{}
	}
	ev.foreign[p] = true
}

func (ev *Evaluator) modulo() *store.ModuloCache {
	if ev.moduloCache == nil {
		ev.moduloCache = store.NewModuloCache()
		ev.moduloCache.Read = ev.Derivation
	}
	return ev.moduloCache
}

// readDerivation reads a derivation that is in the store.
func (ev *Evaluator) readDerivation(drvPath string) (*gonixdrv.Derivation, error) {
	if _, err := os.Lstat(ev.hostPath(drvPath)); err != nil {
		return nil, fmt.Errorf("path '%s' is not valid", drvPath)
	}
	text, err := ev.readFile(drvPath)
	if err != nil {
		return nil, err
	}
	drv, err := store.ReadDerivation(strings.NewReader(text))
	if err != nil {
		return nil, fmt.Errorf("error parsing derivation '%s': error: %w", drvPath, errors.Unwrap(err))
	}
	for _, p := range drv.InputSources {
		ev.markForeign(p)
	}
	return drv, nil
}

// Derivation gives the derivation at drvPath, which is from this evaluation or
// in the store.
func (ev *Evaluator) Derivation(drvPath string) (*gonixdrv.Derivation, error) {
	if drv, ok := ev.RegisteredDerivation(drvPath); ok {
		return drv, nil
	}
	drv, err := ev.readDerivation(drvPath)
	if err != nil {
		return nil, err
	}
	if !ev.readOnly() {
		if err := ev.checkOutputPaths(drvPath, drv); err != nil {
			return nil, err
		}
	}
	ev.modulo().Register(drvPath, drv)
	return drv, nil
}

// checkOutputPaths fails unless the outputs of a derivation that somebody wrote
// have the paths that follow from its content. A build of another one would put
// its own files where those of the right one belong.
func (ev *Evaluator) checkOutputPaths(drvPath string, drv *gonixdrv.Derivation) error {
	name := strings.TrimSuffix(storePathName(drvPath), ".drv")
	var byHash map[string]string
	for _, output := range slices.Sorted(maps.Keys(drv.Outputs)) {
		o := drv.Outputs[output]
		var want string
		var err error
		switch {
		case o.Hash != "":
			want, err = store.MakeFixedOutputPath(ev.storeConfig(), name, drv, output, o)
		case o.HashAlgorithm != "" || o.Path == "":
			continue // the path is not known before the build
		default:
			if byHash == nil {
				byHash, err = store.OutputPathsModulo(ev.storeConfig(), name, drv, ev.modulo())
			}
			want = byHash[output]
		}
		if err != nil {
			return err
		}
		if o.Hash == "" && o.Path != want {
			return fmt.Errorf("derivation '%s' has incorrect output '%s', should be '%s'", drvPath, o.Path, want)
		}
		if drv.Env[output] != want {
			return fmt.Errorf("derivation '%s' has incorrect environment variable '%s', should be '%s'", drvPath, output, want)
		}
		o.Path = want // that of a fixed output follows from its hash
	}
	return nil
}

func storePathName(p string) string {
	_, name, _ := strings.Cut(path.Base(p), "-")
	return name
}

// storeEffects is the store being written, if that knows what is valid.
func (ev *Evaluator) storeEffects() StoreEffects {
	e, _ := ev.Effects.(ChrootIOEffects)
	return e.Store
}

// references gives what the store path p refers to.
func (ev *Evaluator) references(p string) ([]string, error) {
	if refs, ok := ev.textRefs[p]; ok {
		return refs, nil
	}
	if ev.added[p] || !ev.foreign[p] {
		return nil, nil
	}
	if refs, ok := ev.foreignRefs[p]; ok {
		return refs, nil
	}
	closure, err := local.Closure(ev.chroot(), p)
	if err != nil {
		return nil, err
	}
	if closure == nil {
		return nil, fmt.Errorf("path '%s' is not valid", p)
	}
	if ev.foreignRefs == nil {
		ev.foreignRefs = map[string][]string{}
	}
	for q, refs := range closure {
		ev.markForeign(q)
		ev.foreignRefs[q] = refs
	}
	return closure[p], nil
}

// checkValid fails if p is not in the store. Derivations are written only when
// the evaluation needs them, or at its end.
func (ev *Evaluator) checkValid(p string) error {
	_, registered := ev.RegisteredDerivation(p)
	if st := ev.storeEffects(); st != nil {
		if registered {
			return st.WriteDerivation(p)
		}
		ok, err := st.IsValid(p)
		if err == nil && !ok {
			err = fmt.Errorf("path '%s' is not valid", p)
		}
		return err
	}
	if registered && !ev.readOnly() {
		return ev.copyStoredDerivation(p, map[string]bool{})
	}
	if _, err := os.Lstat(ev.hostPath(p)); err != nil {
		return fmt.Errorf("path '%s' is not valid", p)
	}
	return nil
}

// ensurePath is checkValid for a path that an expression names.
func (ev *Evaluator) ensurePath(p string) error {
	if ev.readOnly() || ev.checkValid(p) == nil {
		return nil
	}
	return fmt.Errorf("path '%s' does not exist and cannot be created", p)
}

// realiseContext puts what ctx refers to into the store: it builds the outputs
// that are not there.
func (ev *Evaluator) realiseContext(ctx []StringContextElem) error {
	for _, elem := range ctx {
		p := elem.StorePath
		if elem.DrvPath != "" {
			p = elem.DrvPath
		}
		if err := ev.checkValid(p); err != nil {
			return err
		}
	}
	for _, elem := range ctx {
		if elem.DrvPath == "" || elem.AllOutputs {
			continue
		}
		if err := ev.realiseOutput(elem.DrvPath, elem.output()); err != nil {
			return err
		}
	}
	return nil
}

func (ev *Evaluator) realiseOutput(drvPath, output string) error {
	drv, err := ev.Derivation(drvPath)
	if err != nil {
		return err
	}
	o := drv.Outputs[output]
	if o == nil {
		return fmt.Errorf("derivation '%s' does not have wanted outputs '%s'", drvPath, output)
	}
	if ev.checkValid(o.Path) == nil {
		return nil
	}
	st := ev.storeEffects()
	if st == nil {
		return fmt.Errorf("cannot build '%s^%s' during evaluation: only 'goonix build' does that", drvPath, output)
	}
	if err := st.Build(drvPath); err != nil {
		return err
	}
	return ev.checkValid(o.Path)
}

// setKept notes that the store path p is at host, in the cache.
func (ev *Evaluator) setKept(p, host string) {
	if ev.kept == nil {
		ev.kept = map[string]string{}
	}
	ev.kept[p] = host
}

// keptPath is where p is in the cache, if it is in something that was fetched
// and is not in the store. Otherwise it is p.
func (ev *Evaluator) keptPath(p string) string {
	if len(ev.kept) == 0 || !strings.HasPrefix(p, ev.Effects.StoreDir()+"/") {
		return p
	}
	top := topStorePath(ev.Effects.StoreDir(), p)
	if host, ok := ev.kept[top]; ok {
		return host + filepath.FromSlash(p[len(top):])
	}
	return p
}

// inStore tells if p is complete in the store, or in the cache if the store is
// not written.
func (ev *Evaluator) inStore(p string) bool {
	if ev.kept[p] != "" {
		return true
	}
	if ev.readOnly() && !storePathMaterialised(ev.hostPath(p)) {
		host, ok := fetch.Kept(path.Base(p))
		if ok {
			ev.setKept(p, host)
		}
		return ok
	}
	if st := ev.storeEffects(); st != nil {
		ok, err := st.IsValid(p)
		return ok && err == nil
	}
	return storePathMaterialised(ev.physicalStorePath(p))
}

// addToStore puts p into the store, unless it is there. write writes it to where
// it is on this machine.
func (ev *Evaluator) addToStore(p string, write func(phys string) error) error {
	if ev.added == nil {
		ev.added = map[string]bool{}
	}
	ev.added[p] = true
	err := ev.Effects.RealiseStorePath(p, func() error { return write(ev.physicalStorePath(p)) })
	if err == nil && strings.HasSuffix(p, ".drv") && !ev.readOnly() {
		_, err = ev.Derivation(p)
	}
	return err
}

//go:embed imported-drv-to-derivation.nix
var importedDrvNix string

// importDerivation gives the derivation whose file is in the store at drvPath.
func (ev *Evaluator) importDerivation(drvPath string, pos parser.Pos) (*Value, error) {
	drv, err := ev.Derivation(drvPath)
	if err != nil {
		return nil, err
	}
	attrs := map[string]*Value{
		"drvPath": StrWithContext(drvPath, []StringContextElem{{DrvPath: drvPath, AllOutputs: true}}, pos),
		"name":    Str(drv.Env["name"], pos),
	}
	names := slices.Sorted(maps.Keys(drv.Outputs))
	outputs := make([]*Value, len(names))
	for i, name := range names {
		outputs[i] = Str(name, pos)
		attrs[name] = StrWithContext(drv.Outputs[name].Path, []StringContextElem{{DrvPath: drvPath, Output: name}}, pos)
	}
	attrs["outputs"] = List(outputs...)

	expr, err := parser.ParseSource("/imported-drv-to-derivation.nix", importedDrvNix)
	if err != nil {
		return nil, err
	}
	f, err := ev.evalExpr(expr, NewEnv())
	if err != nil {
		return nil, err
	}
	return ev.call(f, pos, ev.set(attrs))
}
