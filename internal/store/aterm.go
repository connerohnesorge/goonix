// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"maps"
	"slices"
)

// ATerm is d in ATerm form, as it is in the .drv file. go-nix's own writer does
// not escape builder arguments.
func ATerm(d *Derivation) []byte {
	return appendATerm(nil, d, d.InputDerivations, false)
}

// appendATerm appends d in ATerm form to b, with inputs as its input
// derivations. mask leaves the output paths out.
func appendATerm(b []byte, d *Derivation, inputs map[string][]string, mask bool) []byte {
	b = append(b, "Derive(["...)
	for i, name := range slices.Sorted(maps.Keys(d.Outputs)) {
		o := d.Outputs[name]
		p := o.Path
		if mask {
			p = ""
		}
		b = appendComma(b, i)
		b = appendStrings(b, '(', ')', name, p, o.HashAlgorithm, o.Hash)
	}
	b = append(b, "],["...)
	for i, p := range slices.Sorted(maps.Keys(inputs)) {
		b = appendComma(b, i)
		b = append(b, '(')
		b = appendString(b, p)
		b = append(b, ',')
		b = appendStrings(b, '[', ']', slices.Sorted(slices.Values(inputs[p]))...)
		b = append(b, ')')
	}
	b = append(b, "],"...)
	b = appendStrings(b, '[', ']', slices.Sorted(slices.Values(d.InputSources))...)
	b = append(b, ',')
	b = appendString(b, d.Platform)
	b = append(b, ',')
	b = appendString(b, d.Builder)
	b = append(b, ',')
	b = appendStrings(b, '[', ']', d.Arguments...)
	b = append(b, ",["...)
	for i, name := range slices.Sorted(maps.Keys(d.Env)) {
		value := d.Env[name]
		if mask && d.Outputs[name] != nil {
			value = ""
		}
		b = appendComma(b, i)
		b = appendStrings(b, '(', ')', name, value)
	}
	return append(b, "])"...)
}

// appendComma appends what goes before element i of a list.
func appendComma(b []byte, i int) []byte {
	if i > 0 {
		b = append(b, ',')
	}
	return b
}

func appendStrings(b []byte, start, end byte, elems ...string) []byte {
	b = append(b, start)
	for i, s := range elems {
		b = appendComma(b, i)
		b = appendString(b, s)
	}
	return append(b, end)
}

func appendString(b []byte, s string) []byte {
	b = append(b, '"')
	start := 0
	for i := range len(s) {
		escaped := s[i]
		switch s[i] {
		case '"', '\\':
		case '\n':
			escaped = 'n'
		case '\r':
			escaped = 'r'
		case '\t':
			escaped = 't'
		default:
			continue
		}
		b = append(b, s[start:i]...)
		b = append(b, '\\', escaped)
		start = i + 1
	}
	b = append(b, s[start:]...)
	return append(b, '"')
}
