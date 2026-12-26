// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"

	"github.com/connerohnesorge/goonix/store"
)

var shVarName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// writeStructuredAttrsFiles writes .attrs.json and .attrs.sh the way Nix 2.24.9
// prepareStructuredAttrs + writeStructuredAttrsShell do. The derivation env
// keeps only __json; these files are what the builder reads.
func (b *Builder) writeStructuredAttrsFiles(d *gonixdrv.Derivation, outPaths map[string]string, tmpDir string) error {
	if d == nil || d.Env == nil || d.Env["__json"] == "" {
		return nil
	}
	body, shell, err := b.structuredAttrsBodies(d, outPaths, nil)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmpDir, ".attrs.json"), []byte(body), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(tmpDir, ".attrs.sh"), []byte(shell), 0o644)
}

// structuredAttrsBodies renders .attrs.json and .attrs.sh. rewrite, when
// set, is applied to every string in the document before it is encoded (a
// native build's physical store spelling); output placeholders map to
// outPaths, or to rewrite's result for them.
func (b *Builder) structuredAttrsBodies(d *gonixdrv.Derivation, outPaths map[string]string, rewrite func(string) string) (string, string, error) {
	doc, err := parseNixJSON(d.Env["__json"])
	if err != nil {
		return "", "", fmt.Errorf("cannot process __json attribute: %s", err.Error())
	}
	if err := b.expandExportReferencesGraph(d, doc); err != nil {
		return "", "", err
	}
	outputs := map[string]any{}
	names := make([]string, 0, len(outPaths))
	for name := range outPaths {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		outputs[name] = store.OutputPlaceholder(name)
	}
	doc["outputs"] = outputs
	if rewrite != nil {
		doc = rewriteJSONStrings(doc, rewrite).(map[string]any)
		body, err := marshalNixJSON(doc)
		if err != nil {
			return "", "", err
		}
		return string(body), writeStructuredAttrsShell(doc), nil
	}

	body, err := marshalNixJSON(doc)
	if err != nil {
		return "", "", err
	}
	for _, name := range names {
		body = bytes.ReplaceAll(body, []byte(store.OutputPlaceholder(name)), []byte(outPaths[name]))
	}
	rewritten, err := parseNixJSON(string(body))
	if err != nil {
		return "", "", err
	}
	return string(body), writeStructuredAttrsShell(rewritten), nil
}

// rewriteJSONStrings applies f to every string in a decoded JSON value.
func rewriteJSONStrings(v any, f func(string) string) any {
	switch t := v.(type) {
	case string:
		return f(t)
	case map[string]any:
		for k, e := range t {
			t[k] = rewriteJSONStrings(e, f)
		}
		return t
	case []any:
		for i, e := range t {
			t[i] = rewriteJSONStrings(e, f)
		}
		return t
	default:
		return v
	}
}

func parseNixJSON(raw string) (map[string]any, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func marshalNixJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	// Unlike encoding/json, Nix does not escape the line separators.
	raw := strings.NewReplacer(`\\`, `\\`, `\u2028`, "\u2028", `\u2029`, "\u2029")
	return []byte(raw.Replace(strings.TrimRight(buf.String(), "\n"))), nil
}

func writeStructuredAttrsShell(doc map[string]any) string {
	keys := make([]string, 0, len(doc))
	for k := range doc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, key := range keys {
		if !shVarName.MatchString(key) {
			continue
		}
		value := doc[key]
		if s, ok := handleSimpleType(value); ok {
			fmt.Fprintf(&b, "declare %s=%s\n", key, s)
			continue
		}
		switch typed := value.(type) {
		case []any:
			parts := make([]string, 0, len(typed))
			good := true
			for _, el := range typed {
				s, ok := handleSimpleType(el)
				if !ok {
					good = false
					break
				}
				parts = append(parts, s)
			}
			if good {
				fmt.Fprintf(&b, "declare -a %s=(%s)\n", key, strings.Join(append(parts, ""), " "))
			}
		case map[string]any:
			sub := make([]string, 0, len(typed))
			for k := range typed {
				sub = append(sub, k)
			}
			sort.Strings(sub)
			good := true
			var body strings.Builder
			for _, k := range sub {
				s, ok := handleSimpleType(typed[k])
				if !ok {
					good = false
					break
				}
				fmt.Fprintf(&body, "[%s]=%s ", shellEscape(k), s)
			}
			if good {
				fmt.Fprintf(&b, "declare -A %s=(%s)\n", key, body.String())
			}
		}
	}
	return b.String()
}

func handleSimpleType(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return shellEscape(v), true
	case json.Number:
		return shellNumber(v)
	case nil:
		return "''", true
	case bool:
		if v {
			return "1", true
		}
		return "", true
	default:
		return "", false
	}
}

// shellNumber writes n if it is whole. Nix decides that on a 32 bit float, and
// then writes a 32 bit integer, so large numbers come out wrong. Builders see
// those, and goonix has to build the same outputs.
func shellNumber(n json.Number) (string, bool) {
	if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
		return strconv.Itoa(int(int32(i))), true
	}
	if u, err := strconv.ParseUint(n.String(), 10, 64); err == nil {
		return strconv.Itoa(int(int32(u))), true
	}
	f, err := n.Float64()
	if err != nil {
		return "", false
	}
	if whole := float64(float32(f)); math.Ceil(whole) != whole {
		return "", false
	}
	if f <= math.MinInt32-1 || f >= math.MaxInt32+1 {
		return strconv.Itoa(math.MinInt32), true
	}
	return strconv.Itoa(int(f)), true
}

func shellEscape(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func (b *Builder) expandExportReferencesGraph(d *gonixdrv.Derivation, doc map[string]any) error {
	raw, ok := doc["exportReferencesGraph"]
	if !ok {
		return nil
	}
	obj, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	inputs, err := b.inputClosure(d)
	if err != nil {
		return err
	}
	graph := b.newPathGraph()
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		var roots []string
		for _, el := range jsonItems(obj[key]) {
			p, ok := el.(string)
			if !ok {
				return fmt.Errorf("exportReferencesGraph.%s must be a list of store paths", key)
			}
			root, err := parseStoreObject(p)
			if err != nil {
				return err
			}
			roots = append(roots, root)
		}
		closure, err := b.exportReferences(graph, roots, inputs)
		if err != nil {
			return err
		}
		infos := make([]any, 0, len(closure))
		for _, p := range closure {
			info, err := graph.json(p)
			if err != nil {
				return err
			}
			infos = append(infos, info)
		}
		doc[key] = infos
	}
	return nil
}

// inputClosure is the closure of the sources of d and of the outputs that it
// takes from its input derivations: all that its builder may see.
func (b *Builder) inputClosure(d *gonixdrv.Derivation) (map[string]struct{}, error) {
	set := map[string]struct{}{}
	var walk func(string) error
	walk = func(p string) error {
		if p == "" {
			return nil
		}
		if _, ok := set[p]; ok {
			return nil
		}
		ok, err := b.Store.IsValidPath(p)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		set[p] = struct{}{}
		refs, err := b.Store.QueryReferences(p)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			if err := walk(ref); err != nil {
				return err
			}
		}
		return nil
	}
	for _, src := range d.InputSources {
		if err := walk(src); err != nil {
			return nil, err
		}
	}
	if b.Load == nil {
		return set, nil
	}
	for drvPath, outs := range d.InputDerivations {
		dep, err := b.Load(drvPath)
		if err != nil || dep == nil {
			continue
		}
		depOuts, err := store.LogicalOutputPaths(dep)
		if err != nil {
			return nil, err
		}
		for _, name := range outs {
			if err := walk(depOuts[name]); err != nil {
				return nil, err
			}
		}
	}
	return set, nil
}

// jsonItems are the values that Nix visits when it walks v. For a value that is
// no list that is the value itself, and for null there are none.
func jsonItems(v any) []any {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		return t
	case map[string]any:
		items := make([]any, 0, len(t))
		for _, k := range slices.Sorted(maps.Keys(t)) {
			items = append(items, t[k])
		}
		return items
	}
	return []any{v}
}

// jsonUint converts a number to an unsigned one as C++ does: a negative number
// becomes a huge one.
func jsonUint(v any) (uint64, error) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, errors.New("not a number")
	}
	if u, err := strconv.ParseUint(n.String(), 10, 64); err == nil {
		return u, nil
	}
	if i, err := n.Int64(); err == nil {
		return uint64(i), nil
	}
	f, err := n.Float64()
	if err != nil {
		return 0, err
	}
	if f < 0 {
		return uint64(int64(f)), nil
	}
	return uint64(f), nil
}

var storePathName = regexp.MustCompile(`^[0-9a-df-np-sv-z]{32}-[0-9a-zA-Z+._?=-]+$`)

func isStorePath(p string) bool {
	rest, ok := strings.CutPrefix(p, store.DefaultStoreDir+"/")
	return ok && storePathName.MatchString(rest)
}
