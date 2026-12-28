// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"maps"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/internal/parser"
	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/nix-community/go-nix/pkg/nixhash"
)

func builtinDerivationStrict(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	attrs, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	drvPath, drv, err := ev.strictDerivation(attrs, pos)
	if err != nil {
		return nil, err
	}
	set := map[string]*Value{
		"drvPath": StrWithContext(drvPath, []StringContextElem{{DrvPath: drvPath, AllOutputs: true}}, pos),
	}
	for name, o := range drv.Outputs {
		set[name] = StrWithContext(o.Path, []StringContextElem{{DrvPath: drvPath, Output: name}}, pos)
	}
	return ev.AttrsOf(set), nil
}

// strictDerivation makes the derivation that attrs describes. It follows Nix's
// derivationStrict.
func (ev *Evaluator) strictDerivation(attrs *Value, pos parser.Pos) (drvPath string, drv *store.Derivation, err error) {
	nameValue, err := ev.getAttr(attrs, ev.Intern("name"), pos)
	if err != nil {
		return "", nil, err
	}
	name, err := ev.forceString(nameValue, pos)
	if err != nil {
		return "", nil, err
	}
	if err := store.CheckName(name); err != nil {
		return "", nil, evalErr(pos, "invalid derivation name: %s. Please pass a different 'name'.", err)
	}
	b := &derivationBuilder{
		ev:   ev,
		pos:  pos,
		name: name,
		drv: &store.Derivation{
			Env:     map[string]string{},
			Outputs: map[string]*store.Output{"out": {}},
		},
	}
	if b.structured, err = ev.optionalBool(attrs, "__structuredAttrs", pos); err != nil {
		return "", nil, err
	}
	if b.ignoreNulls, err = ev.optionalBool(attrs, "__ignoreNulls", pos); err != nil {
		return "", nil, err
	}
	for _, key := range attrNames(ev, attrs) {
		if key == "__ignoreNulls" {
			continue
		}
		if err := b.attribute(key, attrs.Attrs().Get(ev.Intern(key)).Value); err != nil {
			return "", nil, err
		}
	}
	drvPath, err = b.finish()
	return drvPath, b.drv, err
}

func (ev *Evaluator) optionalBool(set *Value, name string, pos parser.Pos) (bool, error) {
	b := set.Attrs().Get(ev.Intern(name))
	if b == nil {
		return false, nil
	}
	return ev.forceBool(b.Value, pos)
}

// derivationBuilder collects the attributes of one derivation.
type derivationBuilder struct {
	ev   *Evaluator
	pos  parser.Pos
	name string
	drv  *store.Derivation

	structured  bool // __structuredAttrs
	ignoreNulls bool // __ignoreNulls
	json        strings.Builder
	jsonErr     error // the first string that JSON cannot hold

	ctx contextUnion

	hash     *string // outputHash
	hashAlgo string
	hashMode string
}

// string coerces v as the attributes that go into the environment are.
func (b *derivationBuilder) string(v *Value) (string, error) {
	s, err := b.ev.coerceToString(v, CoerceContext{Mode: CoerceString, Pos: b.pos, CopyPaths: true})
	if err != nil {
		return "", err
	}
	b.ctx.add(s.Ctx())
	return s.Text(), nil
}

func (b *derivationBuilder) attribute(key string, v *Value) error {
	ev := b.ev
	if b.ignoreNulls {
		fv, err := ev.forceValue(v)
		if err != nil {
			return err
		}
		if fv.Kind == VKNull {
			return nil
		}
	}
	feature := map[string]string{
		"__contentAddressed": "ca-derivations",
		"__impure":           "impure-derivations",
	}[key]
	if feature != "" {
		on, err := ev.forceBool(v, b.pos)
		if err != nil {
			return err
		}
		if on {
			if err := ev.requireExperimental(b.pos, feature); err != nil {
				return err
			}
			return evalErr(b.pos, "goonix does not support '%s = true'", key)
		}
	}
	if key == "args" {
		elems, err := ev.forceList(v, b.pos)
		if err != nil {
			return err
		}
		for _, el := range elems {
			s, err := b.string(el)
			if err != nil {
				return err
			}
			b.drv.Arguments = append(b.drv.Arguments, s)
		}
		return nil
	}
	if b.structured {
		return b.structuredAttribute(key, v)
	}
	s, err := b.string(v)
	if err != nil {
		return err
	}
	b.drv.Env[key] = s
	if key == "outputs" {
		return b.setOutputs(strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\n\r", r) }))
	}
	return b.special(key, s)
}

// structuredAttribute adds an attribute to the JSON of the derivation. The
// attributes that Nix itself reads must then have the right type.
func (b *derivationBuilder) structuredAttribute(key string, v *Value) error {
	if key == "__structuredAttrs" {
		return nil
	}
	ev := b.ev
	if err := b.addJSON(key, v); err != nil {
		return err
	}
	switch key {
	case "builder":
		s, err := ev.forceStringValue(v, b.pos)
		if err != nil {
			return err
		}
		b.ctx.add(s.Ctx())
		b.drv.Builder = s.Text()
	case "system", "outputHash", "outputHashAlgo", "outputHashMode":
		s, err := ev.forceString(v, b.pos)
		if err != nil {
			return err
		}
		return b.special(key, s)
	case "outputs":
		elems, err := ev.forceList(v, b.pos)
		if err != nil {
			return err
		}
		names := make([]string, len(elems))
		for i, el := range elems {
			if names[i], err = ev.forceString(el, b.pos); err != nil {
				return err
			}
		}
		return b.setOutputs(names)
	case "allowedReferences", "allowedRequisites", "disallowedReferences", "disallowedRequisites", "maxSize", "maxClosureSize":
		ev.warn("In a derivation named '%s', 'structuredAttrs' disables the effect of the derivation attribute '%s'; use 'outputChecks.<output>.%s' instead", b.name, key, key)
	}
	return nil
}

func (b *derivationBuilder) addJSON(key string, v *Value) error {
	// An invalid string only counts once every attribute is evaluated.
	invalid := func(err error) {
		if b.jsonErr == nil {
			b.jsonErr = err
		}
	}
	p := &jsonPrinter{ev: b.ev, strict: true, printing: map[any]bool{}}
	if err := p.value(v); err != nil {
		return err
	}
	if p.invalid != nil {
		invalid(p.invalid)
	}
	b.ctx.add(p.ctx.elems)
	name := &jsonPrinter{ev: b.ev}
	if err := name.string(key); err != nil {
		return err
	}
	if name.invalid != nil {
		invalid(name.invalid)
	}
	if b.json.Len() > 0 {
		b.json.WriteByte(',')
	}
	b.json.WriteString(name.out.String() + ":" + p.out.String())
	return nil
}

// special handles the attributes that mean something to Nix.
func (b *derivationBuilder) special(key, s string) error {
	switch key {
	case "builder":
		b.drv.Builder = s
	case "system":
		b.drv.Platform = s
	case "outputHash":
		b.hash = &s
	case "outputHashAlgo":
		b.hashAlgo = s
	case "outputHashMode":
		b.hashMode = s
		switch s {
		case "flat", "nar", "recursive":
		case "text":
			return b.ev.requireExperimental(b.pos, "dynamic-derivations")
		case "git":
			return b.ev.requireExperimental(b.pos, "git-hashing")
		default:
			return evalErr(b.pos, "invalid value '%s' for 'outputHashMode' attribute", s)
		}
	}
	return nil
}

func (b *derivationBuilder) setOutputs(names []string) error {
	outputs := make(map[string]*store.Output, len(names))
	for _, name := range names {
		if _, dup := outputs[name]; dup {
			return evalErr(b.pos, "duplicate derivation output '%s'", name)
		}
		if name == "drvPath" {
			return evalErr(b.pos, "invalid derivation output name 'drvPath'")
		}
		outputs[name] = &store.Output{}
	}
	if len(outputs) == 0 {
		return evalErr(b.pos, "derivation cannot have an empty set of outputs")
	}
	b.drv.Outputs = outputs
	return nil
}

// finish checks the derivation and gives it its paths.
func (b *derivationBuilder) finish() (drvPath string, err error) {
	ev, drv := b.ev, b.drv
	if b.structured {
		if b.jsonErr != nil {
			return "", b.jsonErr
		}
		drv.Env["__json"] = "{" + b.json.String() + "}"
	}
	inputs := derivationInputs{drvs: map[string]map[string]struct{}{}, srcs: map[string]struct{}{}}
	for _, elem := range b.ctx.elems {
		if err := inputs.add(ev, elem); err != nil {
			return "", atPos(err, b.pos)
		}
	}
	drv.InputDerivations, drv.InputSources = inputs.sorted()

	if drv.Builder == "" {
		return "", evalErr(b.pos, "required attribute 'builder' missing")
	}
	if drv.Platform == "" {
		return "", evalErr(b.pos, "required attribute 'system' missing")
	}
	_, out := drv.Outputs["out"]
	onlyOut := out && len(drv.Outputs) == 1
	if strings.HasSuffix(b.name, ".drv") && (b.hashMode != "text" || !onlyOut) {
		return "", evalErr(b.pos, "derivation names are allowed to end in '.drv' only if they produce a single derivation file")
	}
	if b.hash != nil {
		if !onlyOut {
			return "", evalErr(b.pos, "multiple outputs are not supported in fixed-output derivations")
		}
		var algo *nixhash.Algorithm // Nix ignores one that it does not know
		if a, err := nixhash.ParseAlgorithm(b.hashAlgo); err == nil {
			algo = &a
		}
		hash, err := ev.expectedHash(*b.hash, algo, b.pos)
		if err != nil {
			return "", err
		}
		method := map[string]string{"nar": "r:", "recursive": "r:", "text": "text:", "git": "git:"}[b.hashMode]
		drv.Outputs["out"].Hash = hash.Format(nixhash.Base16, false)
		drv.Outputs["out"].HashAlgorithm = method + hash.Algo().String()
	} else {
		for name := range drv.Outputs {
			drv.Env[name] = "" // in the hash that the output paths come from
		}
	}
	if drvPath, err = ev.derivations().SetPaths(ev.store.config(), b.name, drv); err != nil {
		return "", evalErr(b.pos, "%s", err)
	}
	ev.made[drvPath] = true
	return drvPath, nil
}

// derivationInputs are the store paths that a derivation depends on.
type derivationInputs struct {
	drvs map[string]map[string]struct{} // the outputs of each derivation
	srcs map[string]struct{}
}

func (in *derivationInputs) add(ev *Evaluator, elem StringContextElem) error {
	switch {
	case elem.AllOutputs:
		// The builder can reach every path in the graph of the derivation.
		if err := ev.checkValid(elem.DrvPath); err != nil {
			return err
		}
		return in.addClosure(ev, elem.DrvPath)
	case elem.DrvPath != "":
		in.addOutput(elem.DrvPath, elem.output())
	case elem.StorePath != "":
		in.srcs[elem.StorePath] = struct{}{}
	}
	return nil
}

func (in *derivationInputs) addOutput(drvPath, output string) {
	if in.drvs[drvPath] == nil {
		in.drvs[drvPath] = map[string]struct{}{}
	}
	in.drvs[drvPath][output] = struct{}{}
}

// addClosure adds root, what it refers to, and so on, and every output of the
// derivations among them.
func (in *derivationInputs) addClosure(ev *Evaluator, root string) error {
	seen := map[string]bool{root: true}
	for todo := []string{root}; len(todo) > 0; {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		in.srcs[p] = struct{}{}
		var refs []string
		if strings.HasSuffix(p, ".drv") {
			drv, err := ev.Derivation(p)
			if err != nil {
				return err
			}
			for output := range drv.Outputs {
				in.addOutput(p, output)
			}
			refs = slices.AppendSeq(slices.Clone(drv.InputSources), maps.Keys(drv.InputDerivations))
		} else {
			var err error
			if refs, err = ev.references(p); err != nil {
				return err
			}
		}
		for _, ref := range refs {
			if !seen[ref] {
				seen[ref] = true
				todo = append(todo, ref)
			}
		}
	}
	return nil
}

func (in *derivationInputs) sorted() (drvs map[string][]string, srcs []string) {
	drvs = make(map[string][]string, len(in.drvs))
	for p, outputs := range in.drvs {
		drvs[p] = sortedKeys(outputs)
	}
	return drvs, sortedKeys(in.srcs)
}

func sortedKeys(set map[string]struct{}) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
