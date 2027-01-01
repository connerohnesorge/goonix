// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder_test

import (
	"fmt"
	"testing"

	"github.com/connerohnesorge/goonix/internal/builder"
	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/local"
)

// newEvaluator gives an evaluator that adds files to st, and not to the store of
// this machine.
func newEvaluator(st *local.Store) *eval.Evaluator {
	place := func(p string, produce func() error) error {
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
		refs, err := st.ScanPathReferences(p)
		if err != nil {
			return err
		}
		return st.RegisterValidPath(p, narHash, narSize, refs)
	}
	return eval.NewEvaluator().WithStore(eval.Store{Root: st.Root, Place: place})
}

// instantiate evaluates expr to a derivation, and writes that and what it needs
// to st.
func instantiate(ev *eval.Evaluator, st *local.Store, expr string) (string, *store.Derivation, error) {
	parsed, err := ev.ParseString(expr)
	if err != nil {
		return "", nil, err
	}
	val, err := ev.Eval(parsed)
	if err != nil {
		return "", nil, err
	}
	drvPath, err := eval.ForceStrictDrvPath(ev, val)
	if err != nil {
		return "", nil, err
	}
	for _, p := range ev.DerivationClosure(drvPath, map[string]bool{}) {
		drv, ok := ev.RegisteredDerivation(p)
		if !ok {
			return "", nil, fmt.Errorf("derivation %s is not known", p)
		}
		if err := st.WriteDerivation(p, drv); err != nil {
			return "", nil, err
		}
	}
	drv, _ := ev.RegisteredDerivation(drvPath)
	return drvPath, drv, nil
}

// buildStrictEval builds the derivation that expr gives, and returns the path of
// its output.
func buildStrictEval(t *testing.T, st *local.Store, expr string) (string, error) {
	t.Helper()
	drvPath, drv, err := instantiate(newEvaluator(st), st, expr)
	if err != nil {
		return "", err
	}
	b := &builder.Builder{Store: st, Config: builder.Config{AllowRelocated: true}}
	if err := b.BuildRealisation(drvPath); err != nil {
		return "", err
	}
	return drv.Outputs["out"].Path, nil
}

// realiseAttrs builds the derivation with these attributes.
func realiseAttrs(t *testing.T, st *local.Store, attrs string, allowRelocated bool) error {
	t.Helper()
	drvPath, _, err := instantiate(newEvaluator(st), st, `builtins.derivationStrict `+attrs)
	if err != nil {
		return err
	}
	b := &builder.Builder{Store: st, Config: builder.Config{AllowRelocated: allowRelocated}}
	return b.BuildRealisation(drvPath)
}
