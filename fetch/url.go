// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

// parsedURL is a URL taken apart the way Nix does it: base is all before the
// query, and path is decoded.
type parsedURL struct {
	base, scheme string
	authority    *string
	path         string
	query        map[string]string
	fragment     string
}

// These follow RFC 3986, with what Nix adds to it: '"' in all parts, and ' '
// and '^' in queries and fragments.
const (
	reEscape   = `%[0-9a-fA-F][0-9a-fA-F]`
	reChar     = `[a-zA-Z0-9._~!$&'"()*+,;=-]`
	reUser     = `(?:` + reEscape + `|` + reChar + `|:)*`
	reIPv6     = `[0-9a-fA-F:]+(?:%\w+)?`
	reHost     = `(?:\[` + reIPv6 + `\]|` + reIPv6 + `|(?:` + reEscape + `|` + reChar + `)*)`
	reSegment  = `(?:` + reEscape + `|` + reChar + `|[:@])*`
	reQuery    = `(?:` + reEscape + `|` + reChar + `|[:@/? ])*`
	reFragment = `(?:` + reEscape + `|` + reChar + `|[:@/? ^])*`
)

var (
	urlPattern = regexp.MustCompile(`^(([a-z][a-z0-9+.-]*):` +
		`(?://((?:` + reUser + `@)?` + reHost + `(?::[0-9]+)?)((?:/` + reSegment + `)*)|(/?` + reSegment + `(?:/` + reSegment + `)*)))` +
		`(?:\?(` + reQuery + `))?(?:#(` + reFragment + `))?$`)
	scpPattern = regexp.MustCompile(`^([^/]*)@(.*):(.*)$`)
)

func parseURL(raw string) (parsedURL, error) {
	m := urlPattern.FindStringSubmatchIndex(raw)
	if m == nil {
		return parsedURL{}, fmt.Errorf("'%s' is not a valid URL", raw)
	}
	group := func(i int) (string, bool) {
		if m[2*i] < 0 {
			return "", false
		}
		return raw[m[2*i]:m[2*i+1]], true
	}
	var u parsedURL
	u.base, _ = group(1)
	u.scheme, _ = group(2)
	path, _ := group(5)
	if authority, ok := group(3); ok {
		u.authority = &authority
		path, _ = group(4)
	}
	if u.transport() == "file" {
		if u.authority != nil && *u.authority != "" {
			return parsedURL{}, fmt.Errorf("file:// URL '%s' has unexpected authority '%s'", raw, *u.authority)
		}
		if path == "" {
			path = "/"
		}
	}
	var err error
	if u.path, err = url.PathUnescape(path); err != nil {
		return parsedURL{}, fmt.Errorf("invalid URI parameter '%s'", path)
	}
	query, _ := group(6)
	if u.query, err = parseQuery(query); err != nil {
		return parsedURL{}, err
	}
	fragment, _ := group(7)
	if u.fragment, err = url.PathUnescape(fragment); err != nil {
		return parsedURL{}, fmt.Errorf("invalid URI parameter '%s'", fragment)
	}
	return u, nil
}

func parseQuery(query string) (map[string]string, error) {
	out := map[string]string{}
	for _, part := range strings.Split(query, "&") {
		name, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		decoded, err := url.PathUnescape(value)
		if err != nil {
			return nil, fmt.Errorf("invalid URI parameter '%s'", value)
		}
		if _, dup := out[name]; !dup {
			out[name] = decoded
		}
	}
	return out, nil
}

// transport is the scheme without the application before it: file for
// git+file.
func (u parsedURL) transport() string {
	if _, after, ok := strings.Cut(u.scheme, "+"); ok {
		return after
	}
	return u.scheme
}

func (u parsedURL) String() string {
	var b strings.Builder
	b.WriteString(u.scheme + ":")
	if u.authority != nil {
		b.WriteString("//" + *u.authority)
	}
	b.WriteString(percentEncode(u.path, ":@/"))
	sep := "?"
	for _, name := range sortedKeys(u.query) {
		b.WriteString(sep + percentEncode(name, ":@/?") + "=" + percentEncode(u.query[name], ":@/?"))
		sep = "&"
	}
	if u.fragment != "" {
		b.WriteString("#" + percentEncode(u.fragment, ""))
	}
	return b.String()
}

// filePath is the path of a file URL on this system.
func (u parsedURL) filePath() string {
	p := u.path
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

func percentEncode(s, keep string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~"+keep, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// FixGitURL makes a URL of the other two ways that Git names a repository:
// user@host:path and a plain path.
func FixGitURL(raw string) string {
	switch {
	case !strings.HasPrefix(raw, "/") && scpPattern.MatchString(raw):
		return scpPattern.ReplaceAllString(raw, "ssh://$1@$2/$3")
	case strings.HasPrefix(raw, "file:"), strings.Contains(raw, "://"):
		return raw
	default:
		return FileURL(raw)
	}
}

// FileURL is the file URL of a path.
func FileURL(path string) string {
	none := ""
	path = filepath.ToSlash(path)
	if runtime.GOOS == "windows" && len(path) > 1 && path[1] == ':' {
		path = "/" + path
	}
	return parsedURL{scheme: "file", authority: &none, path: path}.String()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
