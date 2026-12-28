// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/internal/store/local"
	"github.com/connerohnesorge/goonix/internal/store/place"
)

const (
	reRef = `[a-zA-Z0-9@][a-zA-Z0-9_./@+-]*`
	reRev = `[0-9a-fA-F]{40}`
)

var (
	refPattern     = regexp.MustCompile(`^` + reRef + `$`)
	revPattern     = regexp.MustCompile(`^` + reRev + `$`)
	hostPattern    = regexp.MustCompile(`^` + reHost + `$`)
	flakeIDPattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]*$`)
)

// URLAttrs are the attributes of the input that a URL names.
func URLAttrs(raw string) (Attrs, error) {
	u, err := parseURL(raw)
	if err != nil {
		return nil, err
	}
	app, _, _ := strings.Cut(u.scheme, "+")
	switch {
	case u.scheme == "path":
		return pathURLAttrs(raw, u)
	case u.scheme == "flake":
		return indirectURLAttrs(raw, u)
	case u.scheme == "github", u.scheme == "gitlab", u.scheme == "sourcehut":
		return forgeURLAttrs(raw, u)
	case app == "git":
		return GitURLAttrs(raw)
	case app == "hg" && u.scheme != "hg":
		return HgURLAttrs(raw)
	case app == "http", app == "https", app == "file", app == "tarball":
		return CurlURLAttrs(raw)
	}
	return nil, fmt.Errorf("input '%s' is unsupported", raw)
}

func pathURLAttrs(raw string, u parsedURL) (Attrs, error) {
	if u.authority != nil && *u.authority != "" {
		return nil, fmt.Errorf("path URL '%s' should not have an authority ('%s')", raw, *u.authority)
	}
	out := Attrs{"type": "path", "path": u.path}
	for _, name := range sortedKeys(u.query) {
		switch name {
		case "rev", "narHash":
			out[name] = u.query[name]
		case "revCount", "lastModified":
			n, err := strconv.ParseInt(u.query[name], 10, 64)
			if err != nil || n < 0 {
				return nil, fmt.Errorf("path URL '%s' has invalid parameter '%s'", raw, name)
			}
			out[name] = n
		default:
			return nil, fmt.Errorf("path URL '%s' has unsupported parameter '%s'", raw, name)
		}
	}
	return out, nil
}

// PathURL shows an input of the type path the way Nix's messages do.
func PathURL(in Attrs) string {
	u := parsedURL{scheme: "path", query: map[string]string{}}
	for name, value := range in {
		switch name {
		case "type":
		case "path":
			u.path, _ = value.(string)
		default:
			u.query[name] = fmt.Sprint(value)
		}
	}
	return u.String()
}

// segments are the parts of a path that are not empty.
func segments(name string) []string {
	return strings.FieldsFunc(name, func(r rune) bool { return r == '/' })
}

func indirectURLAttrs(raw string, u parsedURL) (Attrs, error) {
	parts := segments(u.path)
	if len(parts) < 1 || len(parts) > 3 {
		return nil, fmt.Errorf("GitHub URL '%s' is invalid", raw)
	}
	out := Attrs{"type": "indirect", "id": parts[0]}
	switch {
	case len(parts) == 2 && revPattern.MatchString(parts[1]):
		out["rev"] = strings.ToLower(parts[1])
	case len(parts) == 2:
		if !refPattern.MatchString(parts[1]) {
			return nil, fmt.Errorf("in flake URL '%s', '%s' is not a commit hash or branch/tag name", raw, parts[1])
		}
		out["ref"] = parts[1]
	case len(parts) == 3:
		if !refPattern.MatchString(parts[1]) {
			return nil, fmt.Errorf("in flake URL '%s', '%s' is not a branch/tag name", raw, parts[1])
		}
		if !revPattern.MatchString(parts[2]) {
			return nil, fmt.Errorf("in flake URL '%s', '%s' is not a commit hash", raw, parts[2])
		}
		out["ref"], out["rev"] = parts[1], strings.ToLower(parts[2])
	}
	return out, CheckFlakeID(parts[0])
}

// CheckFlakeID reports a bad id of an indirect input.
func CheckFlakeID(id string) error {
	if !flakeIDPattern.MatchString(id) {
		return fmt.Errorf("'%s' is not a valid flake ID", id)
	}
	return nil
}

// forgeURLAttrs is for the inputs that are archives of a forge, such as
// github:owner/repo/branch.
func forgeURLAttrs(raw string, u parsedURL) (Attrs, error) {
	parts := segments(u.path)
	if len(parts) < 2 {
		return nil, fmt.Errorf("URL '%s' is invalid", raw)
	}
	out := Attrs{"type": u.scheme, "owner": parts[0], "repo": parts[1]}
	if len(parts) > 2 {
		switch name := strings.Join(parts[2:], "/"); {
		case len(parts) == 3 && revPattern.MatchString(name):
			out["rev"] = strings.ToLower(name)
		case refPattern.MatchString(name):
			out["ref"] = name
		case len(parts) == 3:
			return nil, fmt.Errorf("in URL '%s', '%s' is not a commit hash or branch/tag name", raw, name)
		default:
			return nil, fmt.Errorf("in URL '%s', '%s' is not a branch/tag name", raw, name)
		}
	}
	// In this order, which is Nix's, an error is about the first of two.
	if value, ok := u.query["host"]; ok {
		if !hostPattern.MatchString(value) {
			return nil, fmt.Errorf("URL '%s' contains an invalid instance host", raw)
		}
		out["host"] = value
	}
	if value, ok := u.query["ref"]; ok {
		if !refPattern.MatchString(value) {
			return nil, fmt.Errorf("URL '%s' contains an invalid branch/tag name", raw)
		}
		if out["ref"] != nil {
			return nil, fmt.Errorf("URL '%s' contains multiple branch/tag names", raw)
		}
		out["ref"] = value
	}
	if value, ok := u.query["rev"]; ok {
		if out["rev"] != nil {
			return nil, fmt.Errorf("URL '%s' contains multiple commit hashes", raw)
		}
		rev, err := Attrs{"rev": value}.Rev()
		if err != nil {
			return nil, err
		}
		out["rev"] = rev
	}
	if out["ref"] != nil && out["rev"] != nil {
		return nil, fmt.Errorf("URL '%s' contains both a commit hash and a branch/tag name %s %s", raw, out["ref"], out["rev"])
	}
	if value, ok := u.query["narHash"]; ok {
		out["narHash"] = value
	}
	return out, nil
}

var bareFlakeID = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]*(?:/(?:` + reRev + `|` + reRef + `(?:/` + reRev + `)?))?(?:#` + reFragment + `)?$`)

// FlakeRef is the input that a flake reference names, and the directory in it
// that has the flake. Unlike in a URL, the reference can be an id alone, or an
// absolute path.
func FlakeRef(raw string) (in Attrs, dir string, err error) {
	address := raw
	if bareFlakeID.MatchString(raw) {
		address = "flake:" + raw
	}
	fragment := ""
	if u, perr := parseURL(address); perr == nil {
		if in, err = URLAttrs(address); err != nil {
			return nil, "", err
		}
		dir, fragment = u.query["dir"], u.fragment
	} else {
		name, rest, hasFragment := strings.Cut(raw, "#")
		if fragment, err = url.PathUnescape(rest); err != nil {
			return nil, "", fmt.Errorf("invalid URI parameter '%s'", rest)
		}
		name, query, _ := strings.Cut(name, "?")
		if !filepath.IsAbs(filepath.FromSlash(name)) {
			return nil, "", fmt.Errorf("flake reference '%s' is not an absolute path", raw)
		}
		params, err := parseQuery(query)
		if err != nil {
			return nil, "", err
		}
		if !hasFragment {
			params = nil // Nix 2.24.9 only looks at them if a '#' follows.
		}
		in = Attrs{"type": "path", "path": path.Clean(filepath.ToSlash(name) + "/" + params["dir"])}
	}
	if fragment != "" {
		return nil, "", fmt.Errorf("unexpected fragment '%s' in flake reference '%s'", fragment, raw)
	}
	return in, dir, nil
}

// Keep copies a file or tree to a place in the cache where it stays, for a
// caller that cannot put it in the store. name must be the one of its store path,
// which says what is in it.
func Keep(source, name string) (string, error) {
	kept, err := keptPath(name)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		return "", err
	}
	// Others may read the tree already, so it is made once.
	unlock, err := local.LockFile(kept+".lock", true)
	if err != nil {
		return "", err
	}
	defer unlock()
	if _, err := os.Lstat(kept); err == nil {
		return kept, nil
	}
	return kept, place.Tree(source, kept)
}

// Kept is what Keep gave for name, in this run or an earlier one.
func Kept(name string) (string, bool) {
	kept, err := keptPath(name)
	if err != nil {
		return "", false
	}
	_, err = os.Lstat(kept)
	return kept, err == nil
}

func keptPath(name string) (string, error) {
	cache, err := cacheDir()
	return filepath.Join(cache, "trees", name), err
}
