// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/parser"
)

// CoerceMode selects Nix coerceToString rules for non-string types.
type CoerceMode int

const (
	// CoerceStrict rejects null, bool, int, float, and list (attrsets use __toString / outPath).
	CoerceStrict CoerceMode = iota
	// CoerceString is Nix string/derivation-env/toString coercion: null→"", bool→1/"", numbers, lists joined with spaces.
	CoerceString
)

// CoerceContext configures coerceToString.
type CoerceContext struct {
	Mode CoerceMode
	Pos  parser.Pos
	// CopyPaths copies paths into the store (derivation env / realised strings).
	CopyPaths bool
}

// contextUnion collects contexts, each element once. Without that, a context
// can double in size with every string that is built from another one twice.
type contextUnion struct {
	elems []StringContextElem
	seen  map[StringContextElem]struct{} // set once elems is long
}

func (u *contextUnion) add(ctx []StringContextElem) {
	for _, e := range ctx {
		if u.seen == nil {
			if slices.Contains(u.elems, e) {
				continue
			}
			if len(u.elems) == 16 {
				u.seen = make(map[StringContextElem]struct{}, 32)
				for _, have := range u.elems {
					u.seen[have] = struct{}{}
				}
			}
		} else if _, ok := u.seen[e]; ok {
			continue
		}
		if u.seen != nil {
			u.seen[e] = struct{}{}
		}
		u.elems = append(u.elems, e)
	}
}

// coerceToString is Nix's EvalState::coerceToString.
func (ev *Evaluator) coerceToString(v *Value, cc CoerceContext) (*Value, error) {
	if err := ev.nest(); err != nil {
		return nil, err
	}
	defer ev.unnest()
	v, err := ev.forceValue(v)
	if err != nil {
		return nil, err
	}
	switch v.Kind {
	case VKString:
		return v, nil
	case VKPath:
		return ev.coercePathToString(v, cc.Pos, cc.CopyPaths)
	case VKAttrs:
		if b := v.Attrs().Get(ev.Intern.Intern("__toString")); b != nil {
			s, err := ev.call(b.Value, cc.Pos, v)
			if err != nil {
				return nil, err
			}
			return ev.coerceToString(s, cc)
		}
		if b := v.Attrs().Get(ev.Intern.Intern("outPath")); b != nil {
			return ev.coerceToString(b.Value, cc)
		}
	}
	if cc.Mode == CoerceString {
		switch v.Kind {
		case VKNull:
			return Str("", cc.Pos), nil
		case VKBool:
			if v.Bool() {
				return Str("1", cc.Pos), nil
			}
			return Str("", cc.Pos), nil
		case VKInt:
			return Str(strconv.FormatInt(v.Int(), 10), cc.Pos), nil
		case VKFloat:
			return Str(formatNixToStringFloat(v.Float()), cc.Pos), nil
		case VKList:
			return ev.coerceListToString(v.List(), cc)
		}
	}
	return nil, evalErr(cc.Pos, "cannot coerce %s to a string: %s", nixShowType(v), ev.errorPrint(v))
}

func (ev *Evaluator) coerceListToString(elems []*Value, cc CoerceContext) (*Value, error) {
	var out strings.Builder
	var ctx contextUnion
	for i, el := range elems {
		s, err := ev.coerceToString(el, cc)
		if err != nil {
			return nil, err
		}
		out.WriteString(s.Text())
		ctx.add(s.Ctx())
		if i == len(elems)-1 {
			break
		}
		// As in Nix, no space follows an empty list.
		if el, err = ev.forceValue(el); err != nil {
			return nil, err
		}
		if el.Kind != VKList || len(el.List()) != 0 {
			out.WriteByte(' ')
		}
	}
	return StrWithContext(out.String(), ctx.elems, cc.Pos), nil
}

// coercePathToString is the path case of Nix's coerceToString. A path is copied
// to the store or left alone because of copyPaths only. Where it is does not
// matter: a file of a source tree in the store is copied like any other, and a
// path that is not copied has no context.
func (ev *Evaluator) coercePathToString(fv *Value, pos parser.Pos, copyPaths bool) (*Value, error) {
	if !copyPaths {
		return Str(plainPath(fv.Path()), pos), nil
	}
	return ev.copyPathToStore(fv.Path(), pos)
}

// copyPathToStore is Nix's EvalState::copyPathToStore. It gives the store path
// of a copy of p, named after p even when p is a symlink to something else.
func (ev *Evaluator) copyPathToStore(p string, pos parser.Pos) (*Value, error) {
	if strings.HasSuffix(p, ".drv") {
		return nil, evalErr(pos, "file names are not allowed to end in '.drv'")
	}
	storePath, ok := ev.copiedPaths[p]
	if !ok {
		source, err := ev.resolveSourcePath(p)
		if err != nil {
			return nil, atPos(err, pos)
		}
		ev.copyPathTrace = append(ev.copyPathTrace, CopyPathTraceEvent{SourcePath: p, Pos: pos})
		host, done, err := ev.onDisk(source)
		if err != nil {
			return nil, atPos(err, pos)
		}
		defer done()
		v, err := ev.materializeTreeSource(host, sourceName(p))
		if err != nil {
			return nil, evalErr(pos, "%s", err.Error())
		}
		storePath = v.Text()
		if ev.copiedPaths == nil {
			ev.copiedPaths = make(map[string]string)
		}
		ev.copiedPaths[p] = storePath
	}
	return StrWithContext(storePath, []StringContextElem{{StorePath: storePath}}, pos), nil
}

// sourceName is the name that the file p has in the store.
func sourceName(p string) string {
	if name := filepath.Base(plainPath(p)); !os.IsPathSeparator(name[0]) {
		return name
	}
	return "source" // the root directory
}

// resolveSourcePath gives p with all symlinks followed. It must exist.
func (ev *Evaluator) resolveSourcePath(p string) (string, error) {
	resolved, err := ev.resolveSymlinks(p, allSymlinks)
	if err != nil {
		return "", err
	}
	info, err := ev.lstat(resolved)
	if err != nil {
		return "", err
	}
	if info == nil {
		return "", fmt.Errorf("path '%s' does not exist", showPath(resolved))
	}
	return resolved, nil
}

func hasNixStringContext(ctx []StringContextElem) bool {
	for _, elem := range ctx {
		if elem.DrvPath != "" || elem.StorePath != "" {
			return true
		}
	}
	return false
}
