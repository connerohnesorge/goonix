// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/nix-community/go-nix/pkg/nixhash"
)

func builtinToString(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return ev.coerceToString(args[0], CoerceContext{Mode: CoerceString, Pos: pos})
}

// copiedString is how most builtins take a string: a set can stand for one, and
// a path for its copy in the store.
func (ev *Evaluator) copiedString(v *Value, pos parser.Pos) (*Value, error) {
	return ev.coerceToString(v, CoerceContext{Pos: pos, CopyPaths: true})
}

func builtinStringLength(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	s, err := ev.copiedString(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Int(int64(len(s.String))), nil
}

func builtinSubstring(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	n, err := ev.forceInt(args[0], pos)
	if err != nil {
		return nil, err
	}
	start := int(int32(n)) // Nix keeps 32 bits
	if start < 0 {
		return nil, evalErr(pos, "negative start position in 'substring'")
	}
	if n, err = ev.forceInt(args[1], pos); err != nil {
		return nil, err
	}
	length := int(int32(n))
	if length == 0 {
		// Nothing to take but the context.
		if s, err := ev.forceValue(args[2]); err != nil || s.Kind == VKString {
			return StrWithContext("", contextOf(s), pos), err
		}
	}
	s, err := ev.copiedString(args[2], pos)
	if err != nil {
		return nil, err
	}
	text := s.String[min(start, len(s.String)):]
	if length >= 0 { // otherwise all of it
		text = text[:min(length, len(text))]
	}
	return StrWithContext(text, s.Ctx, pos), nil
}

func builtinConcatStringsSep(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	sep, err := ev.forceStringValue(args[0], pos)
	if err != nil {
		return nil, err
	}
	list, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	var out strings.Builder
	var ctx contextUnion
	ctx.add(sep.Ctx)
	for i, el := range list {
		if i > 0 {
			out.WriteString(sep.String)
		}
		s, err := ev.copiedString(el, pos)
		if err != nil {
			return nil, err
		}
		out.WriteString(s.String)
		ctx.add(s.Ctx)
	}
	return StrWithContext(out.String(), ctx.elems, pos), nil
}

func builtinReplaceStrings(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	fromList, err := ev.forceList(args[0], pos)
	if err != nil {
		return nil, err
	}
	toList, err := ev.forceList(args[1], pos)
	if err != nil {
		return nil, err
	}
	if len(fromList) != len(toList) {
		return nil, evalErr(pos, "'from' and 'to' arguments passed to builtins.replaceStrings have different lengths")
	}
	from := make([]string, len(fromList))
	var first [256]bool // the bytes that a match can start with
	empty := false
	for i, el := range fromList {
		v, err := ev.forceStringValue(el, pos)
		if err != nil {
			return nil, err
		}
		if from[i] = v.String; from[i] == "" {
			empty = true
		} else {
			first[from[i][0]] = true
		}
	}
	sv, err := ev.forceStringValue(args[2], pos)
	if err != nil {
		return nil, err
	}
	// At each position the first pattern that matches wins, and what it puts in
	// is not searched again. A replacement is evaluated when it is used. An
	// empty pattern matches at every position, the end included.
	s := sv.String
	var ctx contextUnion
	ctx.add(sv.Ctx)
	to := make([]*Value, len(toList))
	var out strings.Builder
	for p := 0; p <= len(s); {
		match := -1
		if empty || p < len(s) && first[s[p]] {
			match = slices.IndexFunc(from, func(f string) bool { return strings.HasPrefix(s[p:], f) })
		}
		if match >= 0 {
			if to[match] == nil {
				if to[match], err = ev.forceStringValue(toList[match], pos); err != nil {
					return nil, err
				}
				ctx.add(to[match].Ctx)
			}
			out.WriteString(to[match].String)
			if from[match] != "" {
				p += len(from[match])
				continue
			}
		}
		if p < len(s) {
			out.WriteByte(s[p])
		}
		p++
	}
	return StrWithContext(out.String(), ctx.elems, pos), nil
}

// regexArgs evaluates the arguments of match and split. The expression is looked
// at before the string is.
func (ev *Evaluator) regexArgs(args []*Value, pos parser.Pos) (*regex, *Value, error) {
	src, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, nil, err
	}
	re, ok := ev.regexes[src]
	if !ok {
		if re, err = compileRegex(src); err != nil {
			return nil, nil, evalErr(pos, "%v '%s'", err, src)
		}
		ev.regexes[src] = re
	}
	s, err := ev.forceStringValue(args[1], pos)
	return re, s, err
}

func builtinMatch(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	re, s, err := ev.regexArgs(args, pos)
	if err != nil {
		return nil, err
	}
	match := re.match(s.String)
	if match == nil {
		return Null(), nil
	}
	return groupValues(s.String, match, pos), nil
}

func builtinSplit(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	re, s, err := ev.regexArgs(args, pos)
	if err != nil {
		return nil, err
	}
	matches := re.all(s.String)
	if len(matches) == 0 {
		return List(args[1]), nil // with its context
	}
	elems := make([]*Value, 0, 2*len(matches)+1)
	end := 0
	for _, match := range matches {
		elems = append(elems, Str(s.String[end:match[0].start], pos), groupValues(s.String, match, pos))
		end = match[0].end
	}
	return List(append(elems, Str(s.String[end:], pos))...), nil
}

// groupValues lists the groups of a match, null for those that are not in it.
func groupValues(s string, match []span, pos parser.Pos) *Value {
	groups := make([]*Value, len(match)-1)
	for i, g := range match[1:] {
		if g.end < 0 {
			groups[i] = Null()
		} else {
			groups[i] = Str(s[g.start:g.end], pos)
		}
	}
	return List(groups...)
}

func builtinCompareVersions(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	a, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, err
	}
	b, err := ev.forceString(args[1], pos)
	if err != nil {
		return nil, err
	}
	return Int(int64(compareVersions(a, b))), nil
}

func builtinSplitVersion(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	version, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, err
	}
	return List(splitVersion(version)...), nil
}

func builtinHashString(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	algo, err := ev.hashAlgorithm(args[0], pos)
	if err != nil {
		return nil, err
	}
	s, err := ev.forceStringValue(args[1], pos)
	if err != nil {
		return nil, err
	}
	digest, err := store.HashStringDigest(algo.String(), s.String)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	return Str(digest, pos), nil
}

func (ev *Evaluator) hashAlgorithm(v *Value, pos parser.Pos) (nixhash.Algorithm, error) {
	name, err := ev.forceString(v, pos)
	if err != nil {
		return 0, err
	}
	algo, err := parseHashAlgorithm(name)
	if err != nil {
		return 0, evalErr(pos, "%v", err)
	}
	return algo, nil
}

func parseHashAlgorithm(name string) (nixhash.Algorithm, error) {
	algo, err := nixhash.ParseAlgorithm(name)
	if err != nil {
		return 0, fmt.Errorf("unknown hash algorithm '%s', expect 'md5', 'sha1', 'sha256', or 'sha512'", name)
	}
	return algo, nil
}

// parseHash parses a hash that says its algorithm, or is of the algorithm algo
// if that is not nil.
func parseHash(s string, algo *nixhash.Algorithm) (*nixhash.HashWithEncoding, error) {
	hash, err := store.ParseHashAlgo(s, algo)
	if err == nil {
		return hash, nil
	}
	// What follows only finds Nix's words for the error.
	name, digest, typed := strings.Cut(s, ":")
	kind := ""
	if !typed {
		if name, digest, typed = strings.Cut(s, "-"); typed {
			kind = "SRI"
		}
	}
	switch {
	case typed:
		own, err := parseHashAlgorithm(name)
		if err != nil {
			return nil, err
		}
		if algo != nil && own != *algo {
			return nil, fmt.Errorf("hash '%s' should have type '%s'", s, algo)
		}
		algo = &own
	case algo == nil:
		return nil, fmt.Errorf("hash '%s' does not include a type, nor is the type otherwise known from context", s)
	default:
		digest = s
	}
	if size := algo.Func().Size(); kind == "" {
		switch len(digest) {
		case size * 2:
			kind = "base-16"
		case (size*8-1)/5 + 1:
			kind = "base-32"
		case (size + 2) / 3 * 4:
			kind = "base-64"
		default:
			return nil, fmt.Errorf("hash '%s' has wrong length for hash algorithm '%s'", digest, algo)
		}
	}
	return nil, fmt.Errorf("invalid %s hash '%s'", kind, digest)
}

func builtinConvertHash(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	attr := func(name string) (string, error) {
		v, err := ev.getAttr(set, name, pos)
		if err != nil {
			return "", err
		}
		return ev.forceString(v, pos)
	}
	text, err := attr("hash")
	if err != nil {
		return nil, err
	}
	var algo *nixhash.Algorithm
	if b := set.Attrs.Binds[ev.Intern.Intern("hashAlgo")]; b != nil {
		a, err := ev.hashAlgorithm(b.unforced(), pos)
		if err != nil {
			return nil, err
		}
		algo = &a
	}
	format, err := attr("toHashFormat")
	if err != nil {
		return nil, err
	}
	var enc nixhash.Encoding
	switch format {
	case "base16":
		enc = nixhash.Base16
	case "base32":
		ev.warn(`"base32" is a deprecated alias for hash format "nix32".`)
		enc = nixhash.NixBase32
	case "nix32":
		enc = nixhash.NixBase32
	case "base64":
		enc = nixhash.Base64
	case "sri":
		enc = nixhash.SRI
	default:
		return nil, evalErr(pos, "unknown hash format '%s', expect 'base16', 'base32', 'base64', or 'sri'", format)
	}
	hash, err := parseHash(text, algo)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	return Str(hash.Format(enc, enc == nixhash.SRI), pos), nil
}

func builtinHasContext(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	s, err := ev.forceStringValue(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Bool(len(s.Ctx) > 0), nil
}

func builtinUnsafeDiscardStringContext(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	s, err := ev.copiedString(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Str(s.String, pos), nil
}

// builtinUnsafeDiscardOutputDependency makes the reference to a derivation with
// all its outputs one to the .drv file.
func builtinUnsafeDiscardOutputDependency(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	s, err := ev.copiedString(args[0], pos)
	if err != nil {
		return nil, err
	}
	var ctx contextUnion
	for _, elem := range s.Ctx {
		if elem.AllOutputs {
			elem = StringContextElem{StorePath: elem.DrvPath}
		}
		ctx.add([]StringContextElem{elem})
	}
	return StrWithContext(s.String, ctx.elems, pos), nil
}

// builtinAddDrvOutputDependencies is the opposite of
// unsafeDiscardOutputDependency.
func builtinAddDrvOutputDependencies(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	s, err := ev.copiedString(args[0], pos)
	if err != nil {
		return nil, err
	}
	if len(s.Ctx) != 1 {
		return nil, evalErr(pos, "context of string '%s' must have exactly one element, but has %d", s.String, len(s.Ctx))
	}
	elem := s.Ctx[0]
	switch {
	case elem.AllOutputs:
		return s, nil
	case elem.DrvPath != "":
		return nil, evalErr(pos, "`addDrvOutputDependencies` can only act on derivations, not on a derivation output such as '%s'", elem.output())
	case !strings.HasSuffix(elem.StorePath, ".drv"):
		return nil, evalErr(pos, "path '%s' is not a derivation", elem.StorePath)
	}
	return StrWithContext(s.String, []StringContextElem{{DrvPath: elem.StorePath, AllOutputs: true}}, pos), nil
}

func builtinGetContext(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	s, err := ev.forceStringValue(args[0], pos)
	if err != nil {
		return nil, err
	}
	type entry struct {
		path, allOutputs bool
		outputs          map[string]bool
	}
	entries := map[string]*entry{}
	at := func(path string) *entry {
		if entries[path] == nil {
			entries[path] = &entry{outputs: map[string]bool{}}
		}
		return entries[path]
	}
	for _, elem := range s.Ctx {
		switch {
		case elem.DrvPath == "":
			at(elem.StorePath).path = true
		case elem.AllOutputs:
			at(elem.DrvPath).allOutputs = true
		default:
			at(elem.DrvPath).outputs[elem.output()] = true
		}
	}
	out := make(map[string]*Value, len(entries))
	for path, e := range entries {
		info := map[string]*Value{}
		if e.path {
			info["path"] = Bool(true)
		}
		if e.allOutputs {
			info["allOutputs"] = Bool(true)
		}
		if len(e.outputs) > 0 {
			var names []*Value
			for _, name := range slices.Sorted(maps.Keys(e.outputs)) {
				names = append(names, Str(name, pos))
			}
			info["outputs"] = List(names...)
		}
		out[path] = ev.set(info)
	}
	return ev.set(out), nil
}

func builtinAppendContext(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	s, err := ev.forceStringValue(args[0], pos)
	if err != nil {
		return nil, err
	}
	set, err := ev.forceAttrs(args[1], pos)
	if err != nil {
		return nil, err
	}
	var ctx contextUnion
	ctx.add(s.Ctx)
	for _, sym := range sortedSyms(set.Attrs) {
		path := ev.Intern.Lookup(sym)
		if _, err := ev.storeConfig().ParseAbsolute(path); err != nil {
			return nil, evalErr(pos, "context key '%s' is not a store path", parser.QuoteAttrName(path))
		}
		if err := ev.ensurePath(path); err != nil {
			return nil, atPos(err, pos)
		}
		ev.markForeign(path)
		isDrv := strings.HasSuffix(path, ".drv")
		info, err := ev.forceAttrs(set.Attrs.Binds[sym].unforced(), pos)
		if err != nil {
			return nil, err
		}
		flag := func(name string) (bool, error) {
			b := info.Attrs.Binds[ev.Intern.Intern(name)]
			if b == nil {
				return false, nil
			}
			return ev.forceBool(b.unforced(), pos)
		}
		if ok, err := flag("path"); err != nil {
			return nil, err
		} else if ok {
			ctx.add([]StringContextElem{{StorePath: path}})
		}
		if ok, err := flag("allOutputs"); err != nil {
			return nil, err
		} else if ok {
			if !isDrv {
				return nil, evalErr(pos, "tried to add all-outputs context of %s, which is not a derivation, to a string", parser.QuoteAttrName(path))
			}
			ctx.add([]StringContextElem{{DrvPath: path, AllOutputs: true}})
		}
		b := info.Attrs.Binds[ev.Intern.Intern("outputs")]
		if b == nil {
			continue
		}
		outputs, err := ev.forceList(b.unforced(), pos)
		if err != nil {
			return nil, err
		}
		if len(outputs) > 0 && !isDrv {
			return nil, evalErr(pos, "tried to add derivation output context of %s, which is not a derivation, to a string", parser.QuoteAttrName(path))
		}
		for _, el := range outputs {
			name, err := ev.forceString(el, pos)
			if err != nil {
				return nil, err
			}
			ctx.add([]StringContextElem{{DrvPath: path, Output: name}})
		}
	}
	return StrWithContext(s.String, ctx.elems, pos), nil
}
