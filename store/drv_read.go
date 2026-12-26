// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
	"github.com/nix-community/go-nix/pkg/storepath"
)

// ReadDerivation parses a derivation in ATerm form. go-nix's own reader keeps
// the backslashes of escaped characters everywhere but in environment values,
// so a builder argument with a quote or a newline came out wrong.
func ReadDerivation(r io.Reader) (*Derivation, error) {
	in, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	p := &drvParser{rest: string(in)}
	d := p.derivation()
	if p.err != nil {
		return nil, &DerivationSyntaxError{p.err}
	}
	if err := checkDerivationPaths(d); err != nil {
		return nil, &DerivationSyntaxError{err}
	}
	return d, nil
}

// DerivationSyntaxError says why a text is not a derivation.
type DerivationSyntaxError struct{ Err error }

func (e *DerivationSyntaxError) Error() string { return "error parsing derivation: " + e.Err.Error() }
func (e *DerivationSyntaxError) Unwrap() error { return e.Err }

func checkDerivationPaths(d *Derivation) error {
	if len(d.Outputs) == 0 {
		return errors.New("no outputs")
	}
	for name, o := range d.Outputs {
		if err := storepath.Validate(o.Path); err != nil {
			return fmt.Errorf("output '%s': %w", name, err)
		}
	}
	for p := range d.InputDerivations {
		if err := storepath.Validate(p); err != nil {
			return err
		}
	}
	for _, p := range d.InputSources {
		if err := storepath.Validate(p); err != nil {
			return err
		}
	}
	return nil
}

// drvParser reads the ATerm from the front of rest. After the first error,
// which it keeps, every method does nothing.
type drvParser struct {
	rest string
	err  error
}

func (p *drvParser) derivation() *Derivation {
	d := &Derivation{
		Outputs:          map[string]*gonixdrv.Output{},
		InputDerivations: map[string][]string{},
		Env:              map[string]string{},
	}
	p.expect("D") // DrvWithVersion( is not supported
	p.expect("erive(")
	p.list(func() {
		p.expect("(")
		name := p.string()
		o := &gonixdrv.Output{}
		p.expect(",")
		o.Path = p.string()
		p.expect(",")
		o.HashAlgorithm = p.string()
		p.expect(",")
		o.Hash = p.string()
		p.expect(")")
		d.Outputs[name] = o
	})
	p.expect(",")
	p.list(func() {
		p.expect("(")
		drv := p.string()
		p.expect(",")
		d.InputDerivations[drv] = p.set()
		p.expect(")")
	})
	p.expect(",")
	d.InputSources = p.set()
	p.expect(",")
	d.Platform = p.string()
	p.expect(",")
	d.Builder = p.string()
	p.expect(",")
	d.Arguments = p.strings()
	p.expect(",")
	p.list(func() {
		p.expect("(")
		name := p.string()
		p.expect(",")
		d.Env[name] = p.string()
		p.expect(")")
	})
	p.expect(")")
	if p.err == nil && p.rest != "" {
		p.err = errors.New("unexpected text after the end")
	}
	return d
}

func (p *drvParser) expect(s string) {
	if p.err != nil {
		return
	}
	rest, ok := strings.CutPrefix(p.rest, s)
	if !ok {
		p.err = fmt.Errorf("expected string '%s'", s)
		return
	}
	p.rest = rest
}

func (p *drvParser) list(item func()) {
	p.expect("[")
	for first := true; p.err == nil; first = false {
		if rest, ok := strings.CutPrefix(p.rest, "]"); ok {
			p.rest = rest
			return
		}
		if !first {
			p.expect(",")
		}
		item()
	}
}

func (p *drvParser) strings() []string {
	out := []string{}
	p.list(func() { out = append(out, p.string()) })
	return out
}

// set reads a list that Nix holds as a set.
func (p *drvParser) set() []string {
	out := p.strings()
	slices.Sort(out)
	return slices.Compact(out)
}

func (p *drvParser) string() string {
	p.expect(`"`)
	if p.err != nil {
		return ""
	}
	end := strings.IndexAny(p.rest, `"\`)
	if end >= 0 && p.rest[end] == '"' {
		s := p.rest[:end]
		p.rest = p.rest[end+1:]
		return s
	}
	var b strings.Builder
	for i := 0; i < len(p.rest); i++ {
		c := p.rest[i]
		if c == '"' {
			p.rest = p.rest[i+1:]
			return b.String()
		}
		if c == '\\' {
			i++
			if i == len(p.rest) {
				break
			}
			switch c = p.rest[i]; c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			}
		}
		b.WriteByte(c)
	}
	p.err = errors.New("unterminated string")
	return ""
}

// WriteDerivation writes d in ATerm form, as it is in the .drv file. go-nix's
// own writer does not escape builder arguments.
func WriteDerivation(w io.Writer, d *Derivation) error {
	return WriteDerivationForHash(w, d, false, nil)
}
