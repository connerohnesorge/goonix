// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"sort"
	"strings"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
	"github.com/nix-community/go-nix/pkg/nixhash"
	"github.com/nix-community/go-nix/pkg/storepath"
)

// ModuloKind matches Nix DrvHash::Kind for output-path purposes.
type ModuloKind int

const (
	ModuloRegular ModuloKind = iota
	ModuloDeferred
)

// ModuloResult is the output of hashDerivationModulo (Nix DrvHash).
type ModuloResult struct {
	Kind   ModuloKind
	Hashes map[string][]byte // per output name, raw SHA-256 digest
}

// ModuloCache memoizes pathDerivationModulo by derivation store path.
type ModuloCache struct {
	// Read, when set, gets a derivation that is not registered.
	Read func(drvPath string) (*gonixdrv.Derivation, error)

	byPath map[string]*gonixdrv.Derivation
	modulo map[string]ModuloResult
}

// NewModuloCache returns an empty derivation modulo cache.
func NewModuloCache() *ModuloCache {
	return &ModuloCache{
		byPath: make(map[string]*gonixdrv.Derivation),
		modulo: make(map[string]ModuloResult),
	}
}

// Register stores a derivation for later lookup by its drvPath.
func (c *ModuloCache) Register(drvPath string, d *gonixdrv.Derivation) {
	if c == nil || drvPath == "" || d == nil {
		return
	}
	if c.byPath == nil {
		c.byPath = make(map[string]*gonixdrv.Derivation)
	}
	c.byPath[drvPath] = d
}

// Count returns registered derivations in the cache.
func (c *ModuloCache) Count() int {
	if c == nil || c.byPath == nil {
		return 0
	}
	return len(c.byPath)
}

// Lookup returns a registered derivation by store path.
func (c *ModuloCache) Lookup(drvPath string) (*gonixdrv.Derivation, bool) {
	if c == nil {
		return nil, false
	}
	d, ok := c.byPath[drvPath]
	return d, ok
}

// RangeRegistered calls f for each derivation in the cache until f returns false.
func (c *ModuloCache) RangeRegistered(f func(drvPath string, d *gonixdrv.Derivation) bool) {
	if c == nil || c.byPath == nil {
		return
	}
	for p, d := range c.byPath {
		if !f(p, d) {
			return
		}
	}
}

// When maskOutputs is true, output paths and matching env vars are blanked (static output hashes).
// Input derivations are replaced with hex keys from pathDerivationModulo (maskOutputs=false on deps).
func (c *ModuloCache) HashDerivationModulo(d *gonixdrv.Derivation, maskOutputs bool) (ModuloResult, error) {
	if d == nil {
		return ModuloResult{}, fmt.Errorf("nil derivation")
	}
	if fixed, ok := fixedOutputModulo(d); ok {
		return fixed, nil
	}
	reps, kind, err := c.buildInputReplacements(d)
	if err != nil {
		return ModuloResult{}, err
	}
	digest, err := hashDerivationATerm(d, maskOutputs, reps)
	if err != nil {
		return ModuloResult{}, err
	}
	hashes := make(map[string][]byte, len(d.Outputs))
	for outName := range d.Outputs {
		hashes[outName] = digest
	}
	return ModuloResult{Kind: kind, Hashes: hashes}, nil
}

// PathDerivationModulo is hashDerivationModulo(dep, maskOutputs=false) memoized by drvPath.
func (c *ModuloCache) PathDerivationModulo(drvPath string) (ModuloResult, error) {
	if c == nil {
		return ModuloResult{}, fmt.Errorf("nil modulo cache")
	}
	if r, ok := c.modulo[drvPath]; ok {
		return r, nil
	}
	d, ok := c.byPath[drvPath]
	if !ok {
		if c.Read == nil {
			return ModuloResult{}, fmt.Errorf("derivation %q not in modulo cache", drvPath)
		}
		var err error
		if d, err = c.Read(drvPath); err != nil {
			return ModuloResult{}, err
		}
		c.Register(drvPath, d)
	}
	r, err := c.HashDerivationModulo(d, false)
	if err != nil {
		_, name, _ := strings.Cut(strings.TrimSuffix(path.Base(drvPath), ".drv"), "-")
		return ModuloResult{}, nameMissingOutput(err, name)
	}
	c.modulo[drvPath] = r
	return r, nil
}

// missingOutputError is the name of an output that a derivation takes from
// another one, which does not have it.
type missingOutputError string

func (e missingOutputError) Error() string { return fmt.Sprintf("no hash for output '%s'", string(e)) }

// nameMissingOutput adds the name of the derivation that takes the output.
func nameMissingOutput(err error, name string) error {
	if missing, ok := err.(missingOutputError); ok {
		return fmt.Errorf("%w of derivation '%s'", missing, name)
	}
	return err
}

func (c *ModuloCache) buildInputReplacements(d *gonixdrv.Derivation) (inputReplacements, ModuloKind, error) {
	reps := make(inputReplacements, len(d.InputDerivations))
	kind := ModuloRegular
	paths := make([]string, 0, len(d.InputDerivations))
	for p := range d.InputDerivations {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, drvPath := range paths {
		depRes, err := c.PathDerivationModulo(drvPath)
		if err != nil {
			return nil, kind, err
		}
		if depRes.Kind == ModuloDeferred {
			kind = ModuloDeferred
		}
		outNames := d.InputDerivations[drvPath]
		if len(outNames) == 0 {
			return nil, kind, fmt.Errorf("empty input outputs for %q", drvPath)
		}
		h, ok := depRes.Hashes[outNames[0]]
		if !ok {
			return nil, kind, missingOutputError(outNames[0])
		}
		for _, o := range outNames[1:] {
			h2, ok := depRes.Hashes[o]
			if !ok {
				return nil, kind, missingOutputError(o)
			}
			if !bytes.Equal(h, h2) {
				return nil, kind, fmt.Errorf("inconsistent modulo hashes for %q outputs", drvPath)
			}
		}
		reps[drvPath] = hex.EncodeToString(h)
	}
	return reps, kind, nil
}

func hashDerivationATerm(d *gonixdrv.Derivation, maskOutputs bool, reps inputReplacements) ([]byte, error) {
	h := sha256.New()
	if err := writeDerivationForHash(h, d, maskOutputs, reps); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

func fixedOutputModulo(d *gonixdrv.Derivation) (ModuloResult, bool) {
	if len(d.Outputs) == 0 {
		return ModuloResult{}, false
	}
	hashes := make(map[string][]byte, len(d.Outputs))
	allFixed := true
	for outName, o := range d.Outputs {
		if o.HashAlgorithm == "" || o.Hash == "" {
			allFixed = false
			break
		}
		outPath := o.Path
		if outPath == "" {
			outPath = d.Env[outName]
		}
		if outPath == "" {
			allFixed = false
			break
		}
		methodAlgo := fixedMethodAlgo(d, o)
		payload := "fixed:out:" + methodAlgo + ":" + o.Hash + ":" + outPath
		sum := sha256.Sum256([]byte(payload))
		hashes[outName] = sum[:]
	}
	if !allFixed {
		return ModuloResult{}, false
	}
	return ModuloResult{Kind: ModuloRegular, Hashes: hashes}, true
}

// OutputPathsModulo computes output store paths using hashDerivationModulo (maskOutputs=true).
func OutputPathsModulo(cfg Config, name string, d *gonixdrv.Derivation, cache *ModuloCache) (map[string]string, error) {
	res, err := cache.HashDerivationModulo(d, true)
	if err != nil {
		return nil, nameMissingOutput(err, name)
	}
	if res.Kind == ModuloDeferred {
		return nil, fmt.Errorf("deferred output paths not supported")
	}
	out := make(map[string]string, len(d.Outputs))
	storeDir := cfg.storeDir()
	for outName := range d.Outputs {
		pathName := name
		if outName != "out" {
			pathName = name + "-" + outName
		}
		digest, ok := res.Hashes[outName]
		if !ok {
			return nil, fmt.Errorf("missing modulo hash for output %q", outName)
		}
		storeHash := hashStringsModulo("output", outName, "sha256", hex.EncodeToString(digest), storeDir, pathName)
		var err error
		if out[outName], err = cfg.MakeAbsolute(pathName, nixhash.CompressHash(storeHash, storepath.PathHashSize)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func hashStringsModulo(parts ...string) []byte {
	h := sha256.New()
	for i, p := range parts {
		if i > 0 {
			h.Write([]byte{':'})
		}
		h.Write([]byte(p))
	}
	return h.Sum(nil)
}

// InputReplacementsHex builds the map expected by go-nix CalculateOutputPaths (Nix inputs2 keys).
func InputReplacementsHex(cache *ModuloCache, d *gonixdrv.Derivation) (map[string]string, error) {
	reps, _, err := cache.buildInputReplacements(d)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(reps))
	for k, v := range reps {
		out[k] = v
	}
	return out, nil
}
