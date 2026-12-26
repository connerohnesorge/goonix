// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// gitModule is one section of a .gitmodules file.
type gitModule struct{ path, url, branch string }

func readGitModules(file string) ([]gitModule, error) {
	out, err := gitRepo{}.run(nil, "config", "--file", file, "--null", "--list")
	if err != nil {
		return nil, fmt.Errorf("parsing .gitmodules file: %w", err)
	}
	byName := map[string]*gitModule{}
	for _, kv := range splitNUL(out) {
		key, value, _ := strings.Cut(kv, "\n")
		name, ok := strings.CutPrefix(key, "submodule.")
		dot := strings.LastIndex(name, ".")
		if !ok || dot < 0 {
			continue
		}
		m := byName[name[:dot]]
		if m == nil {
			m = &gitModule{}
			byName[name[:dot]] = m
		}
		switch name[dot+1:] {
		case "path":
			m.path = strings.TrimPrefix(path.Clean("/"+value), "/")
		case "url":
			m.url = value
		case "branch":
			m.branch = value
		}
	}
	byPath := map[string]gitModule{}
	for _, name := range sortedKeys(byName) {
		if m := byName[name]; m.path != "" {
			byPath[m.path] = *m
		}
	}
	var modules []gitModule
	for _, name := range sortedKeys(byPath) {
		modules = append(modules, byPath[name])
	}
	return modules, nil
}

// gitSubmodules puts the submodules of a commit in their directories in dest.
func gitSubmodules(repo gitRepo, rev, origin string, links []gitEntry, dest, tmp string) error {
	if len(links) == 0 {
		return nil
	}
	text, err := repo.run(nil, "cat-file", "blob", rev+":.gitmodules")
	if err != nil {
		return nil // Without .gitmodules, submodules are empty directories.
	}
	file := filepath.Join(tmp, "gitmodules")
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		return err
	}
	modules, err := readGitModules(file)
	if err != nil {
		return err
	}
	revs := map[string]string{}
	for _, l := range links {
		revs[l.path] = l.object
	}
	for _, m := range modules {
		if revs[m.path] == "" {
			continue
		}
		in := Attrs{
			"type": "git", "url": resolveSubmoduleURL(origin, m.url), "rev": revs[m.path],
			"submodules": true, "allRefs": true,
		}
		if m.branch != "" {
			in["ref"] = m.branch
		}
		if err := mountSubmodule(in, m.path, dest); err != nil {
			return err
		}
	}
	return nil
}

// mountSubmodule fetches a submodule and moves its tree to its place in dest.
func mountSubmodule(in Attrs, name, dest string) error {
	sub, err := Fetch(in)
	if err != nil {
		return fmt.Errorf("while fetching the submodule '%s': %w", name, err)
	}
	defer sub.Close()
	return moveInto(sub.Path, dest, name)
}

// moveInto replaces the empty directory name in dest by the directory src.
func moveInto(src, dest, name string) error {
	target := filepath.Join(dest, filepath.FromSlash(name))
	// All of them are directories first, so that MkdirAll follows no link.
	if err := realParents(dest, name); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Rename(src, target)
}

// resolveSubmoduleURL applies a submodule's URL that starts with ./ or ../ to
// the URL of the repository it is in.
func resolveSubmoduleURL(origin, sub string) string {
	if !strings.HasPrefix(sub, "./") && !strings.HasPrefix(sub, "../") {
		return sub
	}
	origin = strings.TrimSuffix(origin, "/")
	sep := "/"
	for {
		if rest, ok := strings.CutPrefix(sub, "./"); ok {
			sub = rest
			continue
		}
		rest, ok := strings.CutPrefix(sub, "../")
		if !ok {
			return origin + sep + sub
		}
		sub = rest
		if i := strings.LastIndexAny(origin, "/:"); i > 0 {
			origin, sep = origin[:i], origin[i:i+1]
		}
	}
}
