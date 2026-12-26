// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
	"github.com/nix-community/go-nix/pkg/nixbase32"

	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
)

// checkOutputs applies what d asks of its outputs. infos has the outputs that
// this build made, which are at physOuts, and loses the references that d
// discards. order has the outputs after those that they refer to.
func (b *Builder) checkOutputs(drvPath string, d *gonixdrv.Derivation, outPaths, physOuts map[string]string, infos map[string]local.PathMeta) (order []string, err error) {
	names := slices.Sorted(maps.Keys(infos))
	specs, err := outputCheckSpecs(drvPath, d, names)
	if err != nil {
		return nil, err
	}
	if err := discardReferences(drvPath, d, infos); err != nil {
		return nil, err
	}
	if order, err = sortOutputs(drvPath, outPaths, infos); err != nil {
		return nil, err
	}
	if isFixedOutput(d) && len(infos) > 0 {
		if err := checkFixedKind(d, outPaths["out"], physOuts["out"]); err != nil {
			return nil, err
		}
		hash := func() error { return checkFixedOutput(drvPath, d, outPaths["out"], physOuts["out"]) }
		if err := checkFixedReferences(drvPath, d, infos["out"].Refs, hash); err != nil {
			return nil, err
		}
		if err := hash(); err != nil {
			return nil, err
		}
	}
	for _, name := range names {
		if spec := specs[name]; spec != nil {
			if err := b.applyOutputChecks(drvPath, name, outPaths, infos, spec); err != nil {
				return nil, err
			}
		}
	}
	return order, nil
}

// outputCheckSpecs is what d asks of each output: outputChecks of the structured
// attributes, or without those the same four variables for every output.
func outputCheckSpecs(drvPath string, d *gonixdrv.Derivation, names []string) (map[string]map[string]any, error) {
	specs := make(map[string]map[string]any, len(names))
	if d.Env["__json"] == "" {
		spec := map[string]any{"ignoreSelfRefs": true}
		for _, key := range referenceChecks {
			if v, ok := d.Env[key]; ok {
				list := []any{}
				for _, word := range strings.Fields(v) {
					list = append(list, word)
				}
				spec[key] = list
			}
		}
		for _, name := range names {
			specs[name] = spec
		}
		return specs, nil
	}
	doc, err := parseNixJSON(d.Env["__json"])
	if err != nil {
		return nil, fmt.Errorf("cannot process __json attribute of '%s': %w", path.Base(drvPath), err)
	}
	checks, _ := doc["outputChecks"].(map[string]any)
	for _, name := range names {
		if spec, ok := checks[name].(map[string]any); ok {
			delete(spec, "ignoreSelfRefs")
			specs[name] = spec
		}
	}
	return specs, nil
}

// referenceChecks are in the order in which Nix applies them.
var referenceChecks = []string{"allowedReferences", "allowedRequisites", "disallowedReferences", "disallowedRequisites"}

// discardReferences empties the references of the outputs for which d sets
// unsafeDiscardReferences.
func discardReferences(drvPath string, d *gonixdrv.Derivation, infos map[string]local.PathMeta) error {
	if d.Env["__json"] == "" {
		return nil
	}
	doc, err := parseNixJSON(d.Env["__json"])
	if err != nil {
		return fmt.Errorf("cannot process __json attribute of '%s': %w", path.Base(drvPath), err)
	}
	discard, _ := doc["unsafeDiscardReferences"].(map[string]any)
	for name, info := range infos {
		v, ok := discard[name]
		if !ok {
			continue
		}
		flag, ok := v.(bool)
		if !ok {
			return fmt.Errorf("attribute 'unsafeDiscardReferences.\"%s\"' of derivation '%s' must be a Boolean", name, path.Base(drvPath))
		}
		if flag {
			info.Refs = nil
			infos[name] = info
		}
	}
	return nil
}

// sortOutputs puts the outputs after those that they refer to. It refuses outputs
// that refer to each other in a circle, but one may refer to itself.
func sortOutputs(drvPath string, outPaths map[string]string, infos map[string]local.PathMeta) (order []string, err error) {
	names := slices.Sorted(maps.Keys(infos))
	visited, parents := map[string]bool{}, map[string]bool{}
	var visit func(name, parent string) error
	visit = func(name, parent string) error {
		if parents[name] {
			return fmt.Errorf("cycle detected in build of '%s' in the references of output '%s' from output '%s'", drvPath, name, parent)
		}
		if visited[name] {
			return nil
		}
		visited[name], parents[name] = true, true
		for _, other := range names {
			if other != name && slices.Contains(infos[name].Refs, outPaths[other]) {
				if err := visit(other, name); err != nil {
					return err
				}
			}
		}
		delete(parents, name)
		order = append(order, name)
		return nil
	}
	for _, name := range names {
		if err := visit(name, ""); err != nil {
			return nil, err
		}
	}
	return order, nil
}

// checkFixedKind refuses what a flat or text hash cannot tell from a plain file:
// links, which would be followed out of the sandbox, and executables.
func checkFixedKind(d *gonixdrv.Derivation, logical, phys string) error {
	if mode, _, ok := strings.Cut(d.Outputs["out"].HashAlgorithm, ":"); ok && mode != "text" {
		return nil
	}
	fi, err := os.Lstat(phys)
	if err != nil {
		return err
	}
	if fi.Mode().IsRegular() && !store.IsExecutable(phys, fi) {
		return nil
	}
	return fmt.Errorf("output path '%s' should be a non-executable regular file since recursive hashing is not enabled (one of outputHashMode={flat,text} is true)", logical)
}

// checkFixedReferences refuses references in a fixed output: its path says
// nothing about them. hash checks the hash of the output.
func checkFixedReferences(drvPath string, d *gonixdrv.Derivation, refs []string, hash func() error) error {
	if len(refs) == 0 {
		return nil
	}
	if algo := d.Outputs["out"].HashAlgorithm; algo == "r:sha256" || strings.HasPrefix(algo, "text:") {
		err := fmt.Errorf("illegal path references in fixed-output derivation '%s'", drvPath)
		// Nix reports the references, with the exit status of the hash.
		if status := ExitStatus(hash()); status == statusHashMismatch {
			return &statusError{status, err}
		}
		return err
	}
	_, name, _ := strings.Cut(strings.TrimSuffix(path.Base(drvPath), ".drv"), "-")
	return fmt.Errorf("fixed output derivation '%s' is not allowed to refer to other store paths.\nYou may need to use the 'unsafeDiscardReferences' derivation attribute, see the manual for more details.", name)
}

// applyOutputChecks compares the output name with spec.
func (b *Builder) applyOutputChecks(drvPath, name string, outPaths map[string]string, infos map[string]local.PathMeta, spec map[string]any) error {
	logical, info := outPaths[name], infos[name]
	if raw, ok := spec["maxSize"]; ok {
		limit, err := jsonUint(raw)
		if err != nil {
			return fmt.Errorf("attribute 'outputChecks.%s.maxSize' must be an integer", name)
		}
		if uint64(info.NarSize) > limit {
			return fmt.Errorf("path '%s' is too large at %d bytes; limit is %d bytes", logical, info.NarSize, limit)
		}
	}
	if raw, ok := spec["maxClosureSize"]; ok {
		limit, err := jsonUint(raw)
		if err != nil {
			return fmt.Errorf("attribute 'outputChecks.%s.maxClosureSize' must be an integer", name)
		}
		_, size, err := b.outputClosure(logical, outPaths, infos)
		if err != nil {
			return err
		}
		if uint64(size) > limit {
			return fmt.Errorf("closure of path '%s' is too large at %d bytes; limit is %d bytes", logical, size, limit)
		}
	}
	check := func(key string, allowed, recursive bool) error {
		raw, ok := spec[key]
		if !ok {
			return nil
		}
		specSet := map[string]struct{}{}
		for _, el := range jsonItems(raw) {
			s, ok := el.(string)
			if !ok {
				return fmt.Errorf("attribute '%s' of derivation '%s' must be a list of strings", key, drvPath)
			}
			if isStorePath(s) {
				specSet[s] = struct{}{}
				continue
			}
			if p, ok := outPaths[s]; ok {
				specSet[p] = struct{}{}
				continue
			}
			return fmt.Errorf("derivation contains an illegal reference specifier '%s'", s)
		}
		var used map[string]struct{}
		if recursive {
			var err error
			used, _, err = b.outputClosure(logical, outPaths, infos)
			if err != nil {
				return err
			}
			if spec["ignoreSelfRefs"] == true {
				delete(used, logical)
			}
		} else {
			used = map[string]struct{}{}
			for _, r := range info.Refs {
				used[r] = struct{}{}
			}
		}
		var bad []string
		for p := range used {
			_, in := specSet[p]
			if allowed && !in || !allowed && in {
				bad = append(bad, p)
			}
		}
		sort.Strings(bad)
		if len(bad) == 0 {
			return nil
		}
		var msg strings.Builder
		for _, p := range bad {
			msg.WriteString("\n  ")
			msg.WriteString(p)
		}
		return fmt.Errorf("output '%s' is not allowed to refer to the following paths:%s", logical, msg.String())
	}
	for _, key := range referenceChecks {
		if err := check(key, strings.HasPrefix(key, "allowed"), strings.HasSuffix(key, "Requisites")); err != nil {
			return err
		}
	}
	return nil
}

func (b *Builder) outputClosure(start string, outPaths map[string]string, infos map[string]local.PathMeta) (map[string]struct{}, int64, error) {
	byPath := map[string]string{}
	for name, p := range outPaths {
		byPath[p] = name
	}
	seen := map[string]struct{}{}
	var size int64
	var walk func(string) error
	walk = func(p string) error {
		if _, ok := seen[p]; ok {
			return nil
		}
		seen[p] = struct{}{}
		// A sibling that was valid before this build has no info here and is
		// looked up like any other store path.
		if info, ok := infos[byPath[p]]; ok {
			size += info.NarSize
			for _, ref := range info.Refs {
				if err := walk(ref); err != nil {
					return err
				}
			}
			return nil
		}
		meta, err := b.Store.QueryPathMeta(p)
		if err != nil {
			return err
		}
		size += meta.NarSize
		for _, ref := range meta.Refs {
			if err := walk(ref); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(start); err != nil {
		return nil, 0, err
	}
	return seen, size, nil
}

// referenceGraphFile is the form that Nix wants of the file names in
// exportReferencesGraph.
var referenceGraphFile = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// writeReferenceGraphs writes the files that the exportReferencesGraph variable
// asks for into tmpDir. It is a list of file names, each followed by a store path
// whose closure the file describes in the format of
// "nix-store --register-validity".
func (b *Builder) writeReferenceGraphs(d *gonixdrv.Derivation, tmpDir string) error {
	value := d.Env["exportReferencesGraph"]
	words := strings.Fields(value)
	if len(words)%2 != 0 {
		return inputRejected("odd number of tokens in 'exportReferencesGraph': '%s'", value)
	}
	if len(words) == 0 {
		return nil
	}
	inputs, err := b.inputClosure(d)
	if err != nil {
		return err
	}
	graph := b.newPathGraph()
	for pair := range slices.Chunk(words, 2) {
		if !referenceGraphFile.MatchString(pair[0]) {
			return fmt.Errorf("invalid file name '%s' in 'exportReferencesGraph'", pair[0])
		}
		if _, ok := storeObject(pair[1]); !ok {
			return inputRejected("'exportReferencesGraph' contains a non-store path '%s'", pair[1])
		}
		root, err := parseStoreObject(pair[1])
		if err != nil {
			return err
		}
		paths, err := b.exportReferences(graph, []string{root}, inputs)
		if err != nil {
			return err
		}
		var text strings.Builder
		for _, p := range paths {
			meta, err := graph.meta(p)
			if err != nil {
				return err
			}
			// The empty line is for the deriver.
			fmt.Fprintf(&text, "%s\n\n%d\n", p, len(meta.Refs))
			for _, ref := range meta.Refs {
				text.WriteString(ref + "\n")
			}
		}
		if err := os.WriteFile(filepath.Join(tmpDir, pair[0]), []byte(text.String()), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// exportReferences is the closure of roots, and of the outputs of the
// derivations in it, sorted. The roots must be in inputs.
func (b *Builder) exportReferences(graph *pathGraph, roots []string, inputs map[string]struct{}) ([]string, error) {
	for _, root := range roots {
		if _, ok := inputs[root]; !ok {
			return nil, inputRejected("cannot export references of path '%s' because it is not in the input closure of the derivation", root)
		}
	}
	closure, err := graph.closure(roots)
	if err != nil {
		return nil, err
	}
	for _, p := range closure {
		if !strings.HasSuffix(p, ".drv") {
			continue
		}
		dep, err := b.Load(p)
		if err != nil {
			return nil, err
		}
		outs, err := store.LogicalOutputPaths(dep)
		if err != nil {
			return nil, err
		}
		roots = slices.AppendSeq(slices.Clone(roots), maps.Values(outs))
	}
	return graph.closure(roots)
}

// storeObject is the store path that p is or is inside of.
func storeObject(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, store.DefaultStoreDir+"/")
	if !ok {
		return "", false
	}
	name, _, _ := strings.Cut(rest, "/")
	return store.DefaultStoreDir + "/" + name, name != ""
}

// parseStoreObject is storeObject, and refuses what cannot be a store path.
func parseStoreObject(p string) (string, error) {
	obj, ok := storeObject(p)
	if !ok {
		return "", fmt.Errorf("path '%s' is not in the Nix store", p)
	}
	base := path.Base(obj)
	const hashLen = 32
	if len(base) < hashLen+1 {
		return "", fmt.Errorf("'%s' is too short to be a valid store path", base)
	}
	if i := strings.IndexFunc(base[:hashLen], func(c rune) bool { return !strings.ContainsRune(nixbase32.Alphabet, c) }); i >= 0 {
		return "", fmt.Errorf("store path '%s' contains illegal base-32 character '%s'", base, base[i:i+1])
	}
	if err := store.CheckName(base[hashLen+1:]); err != nil {
		return "", fmt.Errorf("path '%s' is not a valid store path: %w", base, err)
	}
	return obj, nil
}
