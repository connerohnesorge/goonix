// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// gitEntry is a file, symbolic link, directory or submodule of a tree.
type gitEntry struct {
	mode, object, path string
}

// export writes the tree of rev to dest and returns its submodules. Contents
// are those of the objects: attributes such as eol, ident and export-subst
// have no effect, unlike in git checkout and git archive. workTree is the
// working tree of the repository, or "".
func (r gitRepo) export(rev string, exportIgnore bool, workTree, dest, tmp string) (submodules []gitEntry, err error) {
	entries, err := r.tree(rev)
	if err != nil {
		return nil, err
	}
	if exportIgnore {
		index, err := r.attributesIndex(rev, entries, workTree, tmp)
		if err != nil {
			return nil, err
		}
		if entries, err = index.dropIgnored(entries, workTree); err != nil {
			return nil, err
		}
	}

	cmd := r.command("cat-file", "--batch")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		_ = stdin.Close()
		if err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return
		}
		if werr := cmd.Wait(); werr != nil {
			err = fmt.Errorf("git cat-file: %w\n%s", werr, stderr.String())
		}
	}()
	go func() {
		w := bufio.NewWriter(stdin)
		for _, e := range entries {
			if e.isFile() || e.isLink() {
				fmt.Fprintln(w, e.object)
			}
		}
		_ = w.Flush()
		_ = stdin.Close()
	}()

	symlinks := links{}
	objects := bufio.NewReader(stdout)
	for _, e := range entries {
		target := filepath.Join(dest, filepath.FromSlash(e.path))
		switch {
		case e.isFile():
			err = readObject(objects, func(r io.Reader) error { return writeNew(target, r, e.mode == "100755") })
		case e.isLink():
			err = readObject(objects, func(r io.Reader) error { return symlinks.read(e.path, r) })
		case e.mode == "040000":
			err = os.Mkdir(target, 0o755)
		case e.mode == "160000":
			submodules = append(submodules, e)
			err = os.Mkdir(target, 0o755)
		default:
			err = fmt.Errorf("file '%s' has an unsupported Git file type", e.path)
		}
		if err != nil {
			return nil, err
		}
	}
	return submodules, symlinks.make(dest)
}

func (e gitEntry) isFile() bool { return strings.HasPrefix(e.mode, "100") }
func (e gitEntry) isLink() bool { return e.mode == "120000" }

// readObject reads one answer of git cat-file --batch: a line with the size,
// the contents and a newline.
func readObject(r *bufio.Reader, use func(io.Reader) error) error {
	header, err := r.ReadString('\n')
	if err != nil {
		return fmt.Errorf("git cat-file: %w", err)
	}
	fields := strings.Fields(header)
	if len(fields) != 3 {
		return fmt.Errorf("git cat-file: %s", strings.TrimSpace(header))
	}
	size, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return err
	}
	body := &io.LimitedReader{R: r, N: size}
	if err := use(body); err != nil {
		return err
	}
	if body.N != 0 {
		return fmt.Errorf("git cat-file: %w", io.ErrUnexpectedEOF)
	}
	_, err = r.Discard(1)
	return err
}

// tree lists the tree of rev, each directory before what is in it.
func (r gitRepo) tree(rev string) ([]gitEntry, error) {
	out, err := r.run(nil, "ls-tree", "-r", "-t", "-z", "--full-tree", rev)
	if err != nil {
		return nil, err
	}
	var entries []gitEntry
	for _, line := range splitNUL(out) {
		meta, name, _ := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return nil, fmt.Errorf("git ls-tree: %q", line)
		}
		// Git does not make trees with such names, but a server can.
		if err := checkName(name); err != nil {
			return nil, fmt.Errorf("Git tree '%s': %w", rev, err)
		}
		entries = append(entries, gitEntry{mode: fields[0], object: fields[2], path: name})
	}
	return entries, nil
}

// attributesIndex is the repository with an index of its own, that has the
// .gitattributes files that count for a commit. Those are the ones of the
// commit, unless rev is an annotated tag, for which Nix finds none. In a
// repository with a working tree, those of the index and of the working tree
// count too, and win over the ones of the commit in this order.
func (r gitRepo) attributesIndex(rev string, entries []gitEntry, workTree, tmp string) (gitRepo, error) {
	out := gitRepo{dir: r.dir, index: filepath.Join(tmp, "index")}
	files := map[string]string{}
	add := func(name, object string) error {
		text, err := r.run(nil, "cat-file", "blob", object)
		if err == nil {
			files[name] += text + "\n"
		}
		return err
	}
	isAttributes := func(name string) bool { return path.Base(name) == ".gitattributes" }
	if r.objectType(rev) == "commit" {
		for _, e := range entries {
			if isAttributes(e.path) && e.isFile() {
				if err := add(e.path, e.object); err != nil {
					return out, err
				}
			}
		}
	}
	if workTree != "" {
		staged, err := r.staged()
		if err != nil {
			return out, err
		}
		dirs := map[string]bool{".": true}
		for _, list := range [][]gitEntry{entries, staged} {
			for _, e := range list {
				dirs[path.Dir(e.path)] = true
			}
		}
		for _, e := range staged {
			if isAttributes(e.path) && e.isFile() && strings.Trim(e.object, "0") != "" {
				if err := add(e.path, e.object); err != nil {
					return out, err
				}
			}
		}
		for _, dir := range sortedKeys(dirs) {
			name := path.Join(dir, ".gitattributes")
			if b, err := os.ReadFile(filepath.Join(workTree, filepath.FromSlash(name))); err == nil {
				files[name] += string(b) + "\n"
			}
		}
	}
	// The objects go to a repository in tmp: the one that is fetched from
	// stays as it is.
	out.dir = filepath.Join(tmp, "attributes")
	if _, err := (gitRepo{}).run(nil, "init", "--quiet", "--bare", "--", out.dir); err != nil {
		return out, err
	}
	if info, err := r.line("rev-parse", "--git-path", "info/attributes"); err == nil {
		if !filepath.IsAbs(info) {
			info = filepath.Join(r.dir, info)
		}
		if b, err := os.ReadFile(info); err == nil {
			if err := os.MkdirAll(filepath.Join(out.dir, "info"), 0o755); err != nil {
				return out, err
			}
			if err := os.WriteFile(filepath.Join(out.dir, "info", "attributes"), b, 0o644); err != nil {
				return out, err
			}
		}
	}
	for _, name := range sortedKeys(files) {
		object, err := out.run(strings.NewReader(files[name]), "hash-object", "-w", "--stdin", "--no-filters")
		if err != nil {
			return out, err
		}
		if _, err := out.run(nil, "update-index", "--add", "--cacheinfo", "100644,"+strings.TrimSpace(object)+","+name); err != nil {
			return out, err
		}
	}
	return out, nil
}

// staged lists the index.
func (r gitRepo) staged() ([]gitEntry, error) {
	out, err := r.run(nil, "ls-files", "-z", "--stage", "--full-name")
	if err != nil {
		return nil, err
	}
	var entries []gitEntry
	for _, line := range splitNUL(out) {
		meta, name, _ := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return nil, fmt.Errorf("git ls-files: %q", line)
		}
		if err := checkName(name); err != nil {
			return nil, err
		}
		entries = append(entries, gitEntry{mode: fields[0], object: fields[1], path: name})
	}
	return entries, nil
}

// dropIgnored removes the entries that have the attribute export-ignore, and
// what is under them. A pattern that ends in a slash only matches a directory,
// which for Nix is what is a directory in the working tree.
func (r gitRepo) dropIgnored(entries []gitEntry, workTree string) ([]gitEntry, error) {
	var in strings.Builder
	for _, e := range entries {
		in.WriteString(e.path)
		if workTree != "" {
			if info, err := os.Stat(filepath.Join(workTree, filepath.FromSlash(e.path))); err == nil && info.IsDir() {
				in.WriteString("/")
			}
		}
		in.WriteString("\x00")
	}
	if in.Len() == 0 {
		return entries, nil
	}
	out, err := r.run(strings.NewReader(in.String()), "check-attr", "--cached", "--stdin", "-z", "export-ignore")
	if err != nil {
		return nil, err
	}
	ignored := map[string]bool{}
	for f := splitNUL(out); len(f) >= 3; f = f[3:] {
		ignored[strings.TrimSuffix(f[0], "/")] = f[2] == "set"
	}
	var kept []gitEntry
	for _, e := range entries {
		if ignored[path.Dir(e.path)] {
			ignored[e.path] = true
		}
		if !ignored[e.path] {
			kept = append(kept, e)
		}
	}
	return kept, nil
}

func splitNUL(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\x00"), "\x00")
}
