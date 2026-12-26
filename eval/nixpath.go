// Copyright 2026 The goonix authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package eval

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/connerohnesorge/goonix/internal/nixconf"
)

// NixPath resolves <name> paths using NIX_PATH and -I entries.
type NixPath struct {
	entries []nixPathEntry
}

type nixPathEntry struct {
	prefix string // empty means absolute path prefix in entry
	path   string
}

// NewNixPathFromEnv is Nix's search path without -I: NIX_PATH, or the settings
// nix-path and extra-nix-path if it is not set, and then the user's and root's
// channels.
func NewNixPathFromEnv() *NixPath {
	raw, ok := os.LookupEnv("NIX_PATH")
	// CheckSettings reports errors.
	settings, _ := nixconf.Load()
	np := ParseNixPath(raw)
	if !ok {
		for _, s := range strings.Fields(settings["nix-path"] + " " + settings["extra-nix-path"]) {
			np.entries = append(np.entries, parseNixPathEntry(s))
		}
	}
	if restricted, _ := settings.Bool("restrict-eval"); !restricted {
		xdg, _ := settings.Bool("use-xdg-base-directories")
		np.entries = append(np.entries, channelEntries(xdg)...)
	}
	return np
}

// CheckSettings is an error if Nix's settings for the search path have one.
func CheckSettings(settings nixconf.Settings) error {
	for _, name := range []string{"restrict-eval", "use-xdg-base-directories"} {
		if _, err := settings.Bool(name); err != nil {
			return err
		}
	}
	return nil
}

// channelEntries is getDefaultNixPath in Nix: the channels that exist.
func channelEntries(xdg bool) []nixPathEntry {
	state := "/nix/var/nix"
	if dir := os.Getenv("NIX_STATE_DIR"); dir != "" {
		state = filepath.ToSlash(filepath.Clean(dir))
	}
	root := state + "/profiles/per-user/root/channels"
	candidates := []nixPathEntry{{prefix: "nixpkgs", path: root + "/nixpkgs"}, {path: root}}
	// Without a home directory there are no channels of the user. A path that is
	// not absolute would find some in the working directory.
	if home, err := nixconf.Home(); err == nil {
		user := home + "/.nix-defexpr"
		if xdg {
			dir, ok := os.LookupEnv("XDG_STATE_HOME")
			if !ok {
				dir = home + "/.local/state"
			}
			user = dir + "/nix/defexpr"
		}
		candidates = append([]nixPathEntry{{path: user + "/channels"}}, candidates...)
	}
	var entries []nixPathEntry
	for _, e := range candidates {
		if _, err := os.Lstat(e.path); err == nil {
			entries = append(entries, e)
		}
	}
	return entries
}

func parseNixPathEntry(s string) nixPathEntry {
	prefix, dir, ok := strings.Cut(s, "=")
	if !ok {
		return nixPathEntry{path: s}
	}
	return nixPathEntry{prefix: prefix, path: dir}
}

// ParseNixPath parses a NIX_PATH string, whose entries have a colon between
// them. An entry can be a URL, which has a colon too.
func ParseNixPath(raw string) *NixPath {
	np := &NixPath{}
	for raw != "" {
		end := strings.IndexByte(raw, ':')
		if end < 0 {
			end = len(raw)
		} else if start := strings.LastIndexByte(raw[:end], '=') + 1; isPseudoURL(raw[start:]) || strings.HasPrefix(raw[start:], "flake:") {
			if next := strings.IndexByte(raw[end+1:], ':'); next >= 0 {
				end += 1 + next
			} else {
				end = len(raw)
			}
		}
		// Nix makes a setting of it, where spaces separate entries.
		for _, s := range strings.Fields(raw[:end]) {
			np.entries = append(np.entries, parseNixPathEntry(s))
		}
		raw = strings.TrimPrefix(raw[end:], ":")
	}
	return np
}

// isPseudoURL tells if Nix downloads an entry with this path.
func isPseudoURL(s string) bool {
	if strings.HasPrefix(s, "channel:") {
		return true
	}
	scheme, _, ok := strings.Cut(s, "://")
	return ok && slices.Contains([]string{"http", "https", "file", "channel", "git", "s3", "ssh"}, scheme)
}

// PrependEntries adds parsed NIX_PATH components before existing entries.
func (np *NixPath) PrependEntries(raw string) {
	merged := ParseNixPath(raw)
	np.entries = append(merged.entries, np.entries...)
}

// PrependPaths adds -I values before existing entries, the first one first.
// Unlike in NIX_PATH, a colon does not separate entries.
func (np *NixPath) PrependPaths(paths ...string) {
	entries := make([]nixPathEntry, 0, len(paths)+len(np.entries))
	for _, p := range paths {
		entries = append(entries, parseNixPathEntry(p))
	}
	np.entries = append(entries, np.entries...)
}

// WorkingDir is the working directory without symlinks. os.Getwd trusts $PWD,
// which has them.
func WorkingDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

// AbsPath makes a path from the command line absolute, as Nix does.
func AbsPath(path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	dir, err := WorkingDir()
	return filepath.Join(dir, path), err
}

// FindFile resolves <name> against the search path, as Nix's
// EvalState::findFile does.
func (ev *Evaluator) FindFile(name string) (string, error) {
	return ev.findInSearchPath(ev.NixPath.entries, name)
}

// findInSearchPath tries each entry in order. An entry with a prefix matches
// name itself or name below prefix/; an entry without a prefix is a
// directory that name is looked up in. The first existing candidate wins.
// Like Nix, a nix/... name that no entry provides falls back to the built-in
// corepkgs files (<nix/fetchurl.nix>).
func (ev *Evaluator) findInSearchPath(entries []nixPathEntry, name string) (string, error) {
	for _, e := range entries {
		suffix := name
		if e.prefix != "" {
			var ok bool
			suffix, ok = strings.CutPrefix(name, e.prefix)
			if !ok || suffix != "" && suffix[0] != '/' {
				continue
			}
			suffix = strings.TrimPrefix(suffix, "/")
		}
		found, ok, err := ev.resolveEntry(e.path)
		if err != nil {
			return "", err
		}
		if !ok {
			continue
		}
		if suffix != "" {
			found += "/" + suffix
		}
		// A symlink to nothing exists.
		if _, err := os.Lstat(ev.hostPath(found)); err == nil {
			return filepath.Clean(found), nil
		}
	}
	if rest, ok := strings.CutPrefix(name, "nix/"); ok {
		// The root is its own parent. The file may not exist.
		return filepath.Join(corepkgs, filepath.Join(string(filepath.Separator), rest)), nil
	}
	return "", thrownErr(0, fmt.Sprintf("file '%s' was not found in the Nix search path (add it using $NIX_PATH or -I)", name))
}

// resolveEntry is the directory that the path of an entry stands for: a URL is
// downloaded, once. There is none for a path that does not exist and for a
// tarball that cannot be downloaded.
func (ev *Evaluator) resolveEntry(p string) (dir string, ok bool, err error) {
	if dir, ok := ev.searchDirs[p]; ok {
		return dir, true, nil
	}
	if isPseudoURL(p) {
		v, err := builtinFetchTarball(ev, 0, []*Value{Str(p, 0)})
		if err == nil {
			ev.searchDirs[p] = v.Text()
			return v.Text(), true, nil
		}
		fmt.Fprintf(os.Stderr, "warning: Nix search path entry '%s' cannot be downloaded, ignoring\n", p)
	}
	if ref, ok := strings.CutPrefix(p, "flake:"); ok {
		if err := ev.requireExperimental(0, "flakes"); err != nil {
			return "", false, err
		}
		_, tree, err := ev.fetchFlake(0, ref)
		if err != nil {
			return "", false, err
		}
		ev.searchDirs[p] = tree.path
		return tree.path, true, nil
	}
	// -I takes a directory relative to the working directory.
	if dir, err = AbsPath(p); err != nil {
		return "", false, err
	}
	if _, err := os.Lstat(ev.hostPath(dir)); err != nil {
		fmt.Fprintf(os.Stderr, "warning: Nix search path entry '%s' does not exist, ignoring\n", p)
		return "", false, nil
	}
	return dir, true, nil
}
