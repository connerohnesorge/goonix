// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
)

// Package is a derivation that an expression has for the user to instantiate
// or build.
type Package struct {
	set *Value
}

// maxPackageDepth is how deep lists and sets of derivations may nest, and how
// often a functor may give another. Nix has no limit but its stack, which a list
// that contains itself overflows.
const maxPackageDepth = 100_000

// Packages is Nix's getDerivations: v itself if it is a derivation, or else
// those in the set or list v. args are the arguments for the functions on the
// way. A set in a set counts only when it has recurseForDerivations = true.
func (ev *Evaluator) Packages(args, v *Value) ([]Package, error) {
	f := packageFinder{ev: ev, args: args, seen: map[*AttrSet]bool{}}
	err := f.find(v, 0)
	return f.found, err
}

type packageFinder struct {
	ev    *Evaluator
	args  *Value
	seen  map[*AttrSet]bool
	found []Package
}

// attrPathRe matches the attributes that are looked at.
var attrPathRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9\-_+]*$`)

func (f *packageFinder) find(v *Value, depth int) error {
	if depth > maxPackageDepth {
		return errors.New("stack overflow (possible infinite recursion)")
	}
	v, err := f.ev.AutoCall(f.args, v)
	if err != nil {
		return err
	}
	if other, err := f.add(v); err != nil || !other {
		return err
	}
	switch v.Kind {
	case VKAttrs:
		_, all := v.Attrs.Binds[f.ev.Intern.Intern("_combineChannels")]
		for _, name := range f.ev.sortedNames(v.Attrs) {
			if !attrPathRe.MatchString(name) {
				continue
			}
			if err := f.member(v.Attrs.Binds[f.ev.Intern.Intern(name)].unforced(), all, depth); err != nil {
				return err
			}
		}
		return nil
	case VKList:
		for _, el := range v.List {
			other, err := f.add(el)
			if err != nil {
				return err
			}
			if other {
				if err := f.find(el, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return errors.New("expression does not evaluate to a derivation (or a set or list of those)")
}

// member looks at an attribute of a set.
func (f *packageFinder) member(v *Value, all bool, depth int) error {
	if all {
		return f.find(v, depth+1)
	}
	if other, err := f.add(v); err != nil || !other {
		return err
	}
	v, err := f.ev.forceValue(v)
	if err != nil || v.Kind != VKAttrs {
		return err
	}
	b, ok := v.Attrs.Binds[f.ev.Intern.Intern("recurseForDerivations")]
	if !ok {
		return nil
	}
	recurse, err := f.ev.forceValue(b.unforced())
	if err != nil {
		return err
	}
	if recurse.Kind != VKBool {
		return fmt.Errorf("expected a Boolean but found %s: %s", nixShowType(recurse), f.ev.errorPrint(recurse))
	}
	if !recurse.Bool {
		return nil
	}
	return f.find(v, depth+1)
}

// add adds v if it is a derivation that was not there yet. It reports whether
// v is something else, which may have derivations in it.
func (f *packageFinder) add(v *Value) (other bool, err error) {
	v, err = f.ev.forceValue(v)
	if err != nil {
		return false, err
	}
	if v.Kind != VKAttrs {
		return true, nil
	}
	if ok, err := f.ev.isDerivationType(v); err != nil || !ok {
		return true, err
	}
	if f.seen[v.Attrs] {
		return false, nil
	}
	f.seen[v.Attrs] = true
	p := Package{v}
	if _, err := p.attr(f.ev, "name", "derivation name missing"); err != nil {
		return false, err
	}
	f.found = append(f.found, p)
	return false, nil
}

// DrvPath is the path of the derivation.
func (p Package) DrvPath(ev *Evaluator) (string, error) {
	v, err := p.value(ev, "drvPath", "derivation does not contain a 'drvPath' attribute")
	if err != nil {
		return "", err
	}
	s, err := ev.coerceToString(v, CoerceContext{Mode: CoerceStrict, Pos: parser.Pos{}})
	if err != nil {
		return "", err
	}
	drvPath := path.Clean(s.String)
	if _, err := (store.Config{StoreDir: ev.Effects.StoreDir()}).ParseAbsolute(drvPath); err != nil {
		return "", fmt.Errorf("path '%s' is not in the Nix store", s.String)
	}
	if !strings.HasSuffix(drvPath, ".drv") {
		return "", fmt.Errorf("path '%s' is not a valid derivation path", drvPath)
	}
	return drvPath, nil
}

// OutputName is the name of the output that v stands for.
func (p Package) OutputName(ev *Evaluator, drvPath string) (string, error) {
	missing := fmt.Sprintf("derivation '%s' lacks an 'outputName' attribute", drvPath)
	name, err := p.attr(ev, "outputName", missing)
	if err == nil && name == "" {
		err = errors.New(missing)
	}
	return name, err
}

// value evaluates an attribute. missing is the error when there is none.
func (p Package) value(ev *Evaluator, name, missing string) (*Value, error) {
	b, ok := p.set.Attrs.Binds[ev.Intern.Intern(name)]
	if !ok {
		return nil, errors.New(missing)
	}
	return ev.forceValue(b.unforced())
}

// attr is an attribute that has to be a string without context.
func (p Package) attr(ev *Evaluator, name, missing string) (string, error) {
	v, err := p.value(ev, name, missing)
	if err != nil {
		return "", err
	}
	if v.Kind != VKString {
		return "", fmt.Errorf("expected a string but found %s: %s", nixShowType(v), ev.errorPrint(v))
	}
	if len(v.Ctx) > 0 {
		return "", fmt.Errorf("the string '%s' is not allowed to refer to a store path", v.String)
	}
	return v.String, nil
}
