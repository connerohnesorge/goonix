// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/nix-community/go-nix/pkg/nixbase32"

	"github.com/connerohnesorge/goonix/internal/store/local"
)

// pathGraph is what the store knows about paths. It asks the store once for each.
type pathGraph struct {
	st    *local.Store
	known map[string]local.PathMeta
}

func (b *Builder) newPathGraph() *pathGraph {
	return &pathGraph{st: b.Store, known: map[string]local.PathMeta{}}
}

// meta is what the store knows about p, which must be valid.
func (g *pathGraph) meta(p string) (local.PathMeta, error) {
	if meta, ok := g.known[p]; ok {
		return meta, nil
	}
	if valid, err := g.st.IsValidPath(p); err != nil {
		return local.PathMeta{}, err
	} else if !valid {
		return local.PathMeta{}, fmt.Errorf("path '%s' is not valid", p)
	}
	meta, err := g.st.QueryPathMeta(p)
	if err != nil {
		return local.PathMeta{}, err
	}
	slices.Sort(meta.Refs)
	g.known[p] = meta
	return meta, nil
}

// closure is roots and all that they refer to, sorted. Every path must be valid.
func (g *pathGraph) closure(roots []string) ([]string, error) {
	seen := map[string]struct{}{}
	todo := slices.Clone(roots)
	for len(todo) > 0 {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		meta, err := g.meta(p)
		if err != nil {
			return nil, err
		}
		todo = append(todo, meta.Refs...)
	}
	return slices.Sorted(maps.Keys(seen)), nil
}

// contentAddress is the content address of p, or empty. goonix does not record
// it for the files that evaluation adds, but it follows from the path: it has to
// be the hash that p was made from.
func (g *pathGraph) contentAddress(p string) (string, error) {
	meta, err := g.meta(p)
	if err != nil || meta.CA != "" {
		return meta.CA, err
	}
	cfg := g.st.Config()
	if ca := "fixed:r:sha256:" + meta.NarHash; cfg.ContentAddressed(p, ca, meta.Refs) {
		return ca, nil
	}
	phys := local.PhysicalPath(g.st.Root, p)
	if fi, err := os.Lstat(phys); err != nil || !fi.Mode().IsRegular() {
		return "", err
	}
	body, err := os.ReadFile(phys)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	for _, method := range []string{"text:sha256:", "fixed:sha256:"} {
		if ca := method + nixbase32.EncodeToString(sum[:]); cfg.ContentAddressed(p, ca, meta.Refs) {
			return ca, nil
		}
	}
	return "", nil
}

// json describes p the way Nix does in .attrs.json.
func (g *pathGraph) json(p string) (map[string]any, error) {
	meta, err := g.meta(p)
	if err != nil {
		return nil, err
	}
	closure, err := g.closure([]string{p})
	if err != nil {
		return nil, err
	}
	var closureSize int64
	for _, q := range closure {
		closureSize += g.known[q].NarSize
	}
	info := map[string]any{
		"closureSize": closureSize,
		"narHash":     "sha256:" + meta.NarHash,
		"narSize":     meta.NarSize,
		"path":        p,
		"references":  append([]string{}, meta.Refs...),
		"valid":       true,
	}
	ca, err := g.contentAddress(p)
	if ca != "" {
		info["ca"] = ca
	}
	return info, err
}
