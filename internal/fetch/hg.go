// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/internal/store/local"
)

func checkHg(in Attrs) error {
	raw, err := in.NeedStr("url")
	if err != nil {
		return err
	}
	if _, err := parseURL(raw); err != nil {
		return err
	}
	ref, ok, err := in.Str("ref")
	if err != nil {
		return err
	}
	if ok && !refPattern.MatchString(ref) {
		return fmt.Errorf("invalid Mercurial branch/tag name '%s'", ref)
	}
	return nil
}

// HgURLAttrs are the attributes of an hg+ URL.
func HgURLAttrs(raw string) (Attrs, error) {
	u, err := parseURL(raw)
	if err != nil {
		return nil, err
	}
	out := Attrs{"type": "hg"}
	for _, name := range []string{"rev", "ref", "narHash"} {
		if value, ok := u.query[name]; ok {
			out[name] = value
			delete(u.query, name)
		}
	}
	u.scheme = strings.TrimPrefix(u.scheme, "hg+")
	u.fragment = ""
	out["url"] = u.String()
	return out, nil
}

func hgInputURL(in Attrs) string {
	raw, _ := in["url"].(string)
	u, err := parseURL(raw)
	if err != nil {
		return raw
	}
	u.scheme = "hg+" + u.scheme
	if rev, err := in.Rev(); err == nil && rev != "" {
		u.query["rev"] = rev
	}
	if ref, ok := in["ref"].(string); ok {
		u.query["ref"] = ref
	}
	return u.String()
}

// hg runs Mercurial. HGPLAIN keeps the user's settings out of its output.
// HGRCSKIPREPO leaves out the configuration in the repository, which can name
// programs to run. Nix reads it.
func hg(args ...string) (string, error) {
	cmd := exec.Command("hg", args...)
	cmd.Env = append(os.Environ(), "HGPLAIN=", "HGRCSKIPREPO=1")
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("hg is needed to fetch a Mercurial repository, and it is not in PATH")
		}
		return "", fmt.Errorf("hg failed with exit code %d\nhg %s: %s", cmd.ProcessState.ExitCode(), args[0], strings.TrimSpace(stderr.String()))
	}
	return out.String(), nil
}

func fetchHg(in Attrs) (*Tree, error) {
	u, err := parseURL(in["url"].(string))
	if err != nil {
		return nil, err
	}
	rev, err := in.Rev()
	if err != nil {
		return nil, err
	}
	if rev != "" && len(rev) != 40 {
		return nil, fmt.Errorf("Hash '%s' is not supported by Mercurial. Only sha1 is supported.", in["rev"])
	}
	tmp, err := os.MkdirTemp("", "goonix-hg-")
	if err != nil {
		return nil, err
	}
	tree := &Tree{Path: filepath.Join(tmp, "tree"), Attrs: in, tmp: tmp}
	if err := os.Mkdir(tree.Path, 0o755); err != nil {
		tree.Close()
		return nil, err
	}
	url := u.base
	if u.scheme == "file" {
		url = u.filePath()
	}
	done := false
	if _, hasRef := in["ref"]; !hasRef && rev == "" && u.scheme == "file" {
		if _, err := os.Stat(filepath.Join(url, ".hg")); err == nil {
			if done, err = hgFromWorkTree(in, url, tree.Path); err != nil {
				tree.Close()
				return nil, err
			}
		}
	}
	if !done {
		if err := hgFromCommit(in, url, rev, tree.Path); err != nil {
			tree.Close()
			return nil, err
		}
	}
	return tree, nil
}

// hgFromWorkTree copies the tracked files of a working tree with changes. It
// reports false if there are none: the commit is fetched then.
func hgFromWorkTree(in Attrs, dir, dest string) (bool, error) {
	changed, err := hg("status", "-R", dir, "--modified", "--added", "--removed")
	if err != nil || changed == "" {
		return false, err
	}
	warn("Mercurial tree '%s' is unclean", dir)
	branch, err := hg("branch", "-R", dir)
	if err != nil {
		return false, err
	}
	in["ref"] = strings.TrimRight(branch, "\r\n")
	files, err := hg("status", "-R", dir, "--clean", "--modified", "--added", "--no-status", "--print0")
	if err != nil {
		return false, err
	}
	symlinks := links{}
	for _, name := range splitNUL(files) {
		if err := checkName(name); err != nil {
			return false, err
		}
		target := filepath.Join(dest, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return false, err
		}
		if err := symlinks.copy(filepath.Join(dir, filepath.FromSlash(name)), dest, name); err != nil {
			return false, err
		}
	}
	return true, symlinks.make(dest)
}

// hgFromCommit writes the files of the commit that rev, or else the branch or
// tag in in, names.
func hgFromCommit(in Attrs, url, rev, dest string) error {
	if _, ok := in["ref"]; !ok {
		in["ref"] = "default"
	}
	cache, err := cacheDir()
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(url))
	repo := filepath.Join(cache, "hg", hex.EncodeToString(sum[:]))
	if err := os.MkdirAll(filepath.Dir(repo), 0o755); err != nil {
		return err
	}
	unlock, err := local.LockFile(repo+".lock", true)
	if err != nil {
		return err
	}
	defer unlock()

	have := false
	err = makeRepository(repo, func(dir string) error {
		have = true
		_, err := hg("clone", "--noupdate", "--", url, dir)
		return err
	})
	if err != nil {
		return err
	}
	if !have && rev != "" {
		out, err := hg("log", "-R", repo, "-r", rev, "--template", "1")
		have = err == nil && out == "1"
	}
	if !have {
		if _, err := hg("pull", "-R", repo, "--", url); err != nil {
			// A pull that was interrupted has to be undone first.
			if _, jerr := os.Stat(filepath.Join(repo, ".hg", "store", "journal")); jerr != nil {
				return err
			}
			if _, err := hg("recover", "-R", repo); err != nil {
				return err
			}
			if _, err := hg("pull", "-R", repo, "--", url); err != nil {
				return err
			}
		}
	}

	which := rev
	if which == "" {
		which = in["ref"].(string)
	}
	out, err := hg("log", "-R", repo, "-r", which, "--template", "{node} {rev} {branch}")
	if err != nil {
		return err
	}
	fields := strings.SplitN(out, " ", 3)
	if len(fields) != 3 {
		return fmt.Errorf("hg log: %q", out)
	}
	count, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return err
	}
	in["rev"], in["revCount"], in["ref"] = fields[0], count, fields[2]
	if _, err := hg("archive", "-R", repo, "-r", fields[0], "--", dest); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dest, ".hg_archival.txt")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
