// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// Derivations are derivations by their path. The paths of the outputs of one
// depend on those that it takes as input, so an evaluation remembers them.
type Derivations struct {
	// Read, when set, gets a derivation that is not among them.
	Read func(drvPath string) (*Derivation, error)

	byPath map[string]*Derivation
	modulo map[string]string // Nix's hashDerivationModulo of each
	buf    []byte            // for the ATerm of one
}

// Add adds the derivation d, which is at drvPath.
func (c *Derivations) Add(drvPath string, d *Derivation) {
	if c.byPath == nil {
		c.byPath = map[string]*Derivation{}
	}
	c.byPath[drvPath] = d
}

// Lookup gives the derivation at drvPath if it has been added.
func (c *Derivations) Lookup(drvPath string) (*Derivation, bool) {
	d, ok := c.byPath[drvPath]
	return d, ok
}

func (c *Derivations) get(drvPath string) (*Derivation, error) {
	if d, ok := c.byPath[drvPath]; ok {
		return d, nil
	}
	if c.Read == nil {
		return nil, fmt.Errorf("derivation '%s' is not known", drvPath)
	}
	d, err := c.Read(drvPath)
	if err == nil {
		c.Add(drvPath, d)
	}
	return d, err
}

// SetPaths computes the paths of the outputs of d, a derivation with the given
// name, and writes them into it. Then it adds d, and gives its own path.
func (c *Derivations) SetPaths(cfg Config, name string, d *Derivation) (drvPath string, err error) {
	paths, err := c.OutputPaths(cfg, name, d)
	if err != nil {
		return "", err
	}
	for output, p := range paths {
		d.Outputs[output].Path = p
		d.Env[output] = p
	}
	c.buf = appendATerm(c.buf[:0], d, d.InputDerivations, false)
	if drvPath, err = drvPathOf(cfg, name, d, c.buf); err != nil {
		return "", err
	}
	c.Add(drvPath, d)
	return drvPath, nil
}

// OutputPaths computes the paths of the outputs of d. Those that d has now do
// not matter.
func (c *Derivations) OutputPaths(cfg Config, name string, d *Derivation) (map[string]string, error) {
	paths := make(map[string]string, len(d.Outputs))
	if out := fixedOutput(d); out != nil {
		p, err := FixedOutputPath(cfg, name, out.HashAlgorithm, out.Hash)
		if err != nil {
			return nil, err
		}
		paths["out"] = p
		return paths, nil
	}
	hash, err := c.hash(name, d, true)
	if err != nil {
		return nil, err
	}
	for output := range d.Outputs {
		pathName := name
		if output != "out" {
			pathName += "-" + output
		}
		if paths[output], err = makeStorePath(cfg, "output:"+output, hash, pathName); err != nil {
			return nil, err
		}
	}
	return paths, nil
}

// fixedOutput is the output of a fixed-output derivation, and nil for others.
func fixedOutput(d *Derivation) *Output {
	if o := d.Outputs["out"]; len(d.Outputs) == 1 && o != nil && o.HashAlgorithm != "" && o.Hash != "" {
		return o
	}
	return nil
}

// hash is the hash of d with each input derivation replaced by its own hash, so
// that it does not depend on how a fixed output is made. mask leaves out the
// output paths, which are not known yet.
func (c *Derivations) hash(name string, d *Derivation, mask bool) (string, error) {
	inputs := make(map[string][]string, len(d.InputDerivations))
	// Sorted, so that of two failures the same one is told every time.
	for _, p := range slices.Sorted(maps.Keys(d.InputDerivations)) {
		input, err := c.get(p)
		if err != nil {
			return "", err
		}
		hash, ok := c.modulo[p]
		if !ok {
			if hash, err = c.inputHash(p, input); err != nil {
				return "", err
			}
			if c.modulo == nil {
				c.modulo = map[string]string{}
			}
			c.modulo[p] = hash
		}
		for _, output := range d.InputDerivations[p] {
			if input.Outputs[output] == nil {
				return "", fmt.Errorf("no hash for output '%s' of derivation '%s'", output, name)
			}
			// Inputs that differ only in how a fixed output is made have one hash.
			if !slices.Contains(inputs[hash], output) {
				inputs[hash] = append(inputs[hash], output)
			}
		}
	}
	c.buf = appendATerm(c.buf[:0], d, inputs, mask)
	return hexSHA256(c.buf), nil
}

func (c *Derivations) inputHash(drvPath string, d *Derivation) (string, error) {
	if o := fixedOutput(d); o != nil {
		return hexSHA256([]byte("fixed:out:" + o.HashAlgorithm + ":" + o.Hash + ":" + o.Path)), nil
	}
	_, name, _ := strings.Cut(strings.TrimSuffix(path.Base(drvPath), ".drv"), "-")
	return c.hash(name, d, false)
}

// DrvPath is the path of the derivation d. It does not hold its name in a place
// that is sure to be there, so name says it.
func DrvPath(cfg Config, name string, d *Derivation) (string, error) {
	return drvPathOf(cfg, name, d, ATerm(d))
}

func drvPathOf(cfg Config, name string, d *Derivation, aterm []byte) (string, error) {
	refs := slices.AppendSeq(slices.Clone(d.InputSources), maps.Keys(d.InputDerivations))
	return textPath(cfg, name+".drv", aterm, refs)
}
