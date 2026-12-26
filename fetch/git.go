// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/connerohnesorge/goonix/store/local"
)

const nullRev = "0000000000000000000000000000000000000000"

// badGitRef finds what git-check-ref-format does not allow in a ref.
var badGitRef = regexp.MustCompile(`//|^[./]|/\.|\.\.|[[:cntrl:][:space:]:?^~\[]|\\|\*|\.lock$|\.lock/|@\{|[/.]$|^@$|^$`)

func checkGit(in Attrs) error {
	for _, name := range []string{"verifyCommit", "keytype", "publicKey", "publicKeys"} {
		if _, ok := in[name]; ok {
			return fmt.Errorf("experimental Nix feature 'verified-fetches' is disabled; add '--extra-experimental-features verified-fetches' to enable it")
		}
	}
	ref, hasRef, err := in.Str("ref")
	if err != nil {
		return err
	}
	if hasRef && badGitRef.MatchString(ref) {
		return fmt.Errorf("invalid Git branch/tag name '%s'", ref)
	}
	raw, err := in.NeedStr("url")
	if err != nil {
		return err
	}
	if _, err := parseURL(FixGitURL(raw)); err != nil {
		return err
	}
	for _, name := range []string{"shallow", "submodules", "allRefs", "exportIgnore"} {
		if _, err := in.Bool(name); err != nil {
			return err
		}
	}
	return nil
}

// GitURLAttrs are the attributes of a git+ URL. Parameters that are not
// attributes stay in the URL.
func GitURLAttrs(raw string) (Attrs, error) {
	u, err := parseURL(raw)
	if err != nil {
		return nil, err
	}
	out := Attrs{"type": "git"}
	for name, value := range u.query {
		switch name {
		case "rev", "ref", "keytype", "publicKey", "publicKeys":
			out[name] = value
		case "shallow", "submodules", "exportIgnore", "allRefs", "verifyCommit":
			out[name] = value == "1"
		default:
			continue
		}
		delete(u.query, name)
	}
	u.scheme = strings.TrimPrefix(u.scheme, "git+")
	u.fragment = ""
	out["url"] = u.String()
	return out, nil
}

func gitInputURL(in Attrs) string {
	raw, _ := in["url"].(string)
	u, err := parseURL(FixGitURL(raw))
	if err != nil {
		return raw
	}
	if u.scheme != "git" {
		u.scheme = "git+" + u.scheme
	}
	if rev, err := in.Rev(); err == nil && rev != "" {
		u.query["rev"] = rev
	}
	if ref, ok := in["ref"].(string); ok {
		u.query["ref"] = ref
	}
	for _, name := range []string{"shallow", "submodules", "exportIgnore"} {
		if on, _ := in.Bool(name); on {
			u.query[name] = "1"
		}
	}
	return u.String()
}

// gitRepo runs git in one repository.
type gitRepo struct {
	// dir is a working tree or a bare repository.
	dir string
	// index replaces the index of the repository.
	index string
	// config is added to the configuration.
	config [][2]string
	// remote is for commands that talk to another repository. For the others,
	// Git cannot do so: it would get the missing objects of a partial clone
	// with the programs that the configuration of that clone names.
	remote bool
}

// gitEnv is the environment for git: without the variables that point it at a
// repository, as in a Git hook, and without questions for the user.
func gitEnv() []string {
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "GIT_OBJECT_DIRECTORY": true,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES": true, "GIT_COMMON_DIR": true, "GIT_NAMESPACE": true, "GIT_PREFIX": true,
	}
	var env []string
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); !drop[name] {
			env = append(env, kv)
		}
	}
	// A replacement object would change the contents of a pinned commit.
	return append(env, "GIT_TERMINAL_PROMPT=0", "GIT_ATTR_NOSYSTEM=1", "GIT_OPTIONAL_LOCKS=0", "GIT_NO_REPLACE_OBJECTS=1", "LC_ALL=C")
}

func (r gitRepo) command(args ...string) *exec.Cmd {
	// A repository can name a program to run as its file system monitor.
	full := []string{"-c", "core.fsmonitor=false"}
	if r.dir != "" {
		full = append(full, "-C", r.dir)
	}
	cmd := exec.Command("git", append(full, args...)...)
	cmd.Env = gitEnv()
	if r.index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+r.index)
	}
	if !r.remote {
		cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none")
	}
	if len(r.config) > 0 {
		// The user can have passed some in the same way.
		n, _ := strconv.Atoi(os.Getenv("GIT_CONFIG_COUNT"))
		for _, kv := range r.config {
			cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", n, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", n, kv[1]))
			n++
		}
		cmd.Env = append(cmd.Env, fmt.Sprintf("GIT_CONFIG_COUNT=%d", n))
	}
	return cmd
}

func (r gitRepo) run(stdin io.Reader, args ...string) (string, error) {
	cmd := r.command(args...)
	cmd.Stdin = stdin
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", fmt.Errorf("git is needed to fetch a Git repository, and it is not in PATH")
		}
		return "", fmt.Errorf("git %s: %w\n%s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out.String(), nil
}

func (r gitRepo) line(args ...string) (string, error) {
	out, err := r.run(nil, args...)
	return strings.TrimSpace(out), err
}

// resolve is the object that a branch, tag or full ref names. It is not
// peeled: an annotated tag gives the tag.
func (r gitRepo) resolve(ref string) (string, error) {
	notFound := fmt.Errorf("resolving Git reference '%s': revspec '%s' not found", ref, ref)
	if strings.HasPrefix(ref, "-") {
		return "", notFound
	}
	rev, err := r.line("rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		return "", notFound
	}
	return rev, nil
}

func (r gitRepo) objectType(rev string) string {
	typ, err := r.line("cat-file", "-t", rev)
	if err != nil {
		return ""
	}
	return typ
}

func (r gitRepo) lastModified(rev string) (int64, error) {
	switch r.objectType(rev) {
	case "commit", "tag":
	case "":
		return 0, fmt.Errorf("getting Git object '%s': object not found - no match for id (%s)", rev, rev)
	default:
		return 0, fmt.Errorf("peeling Git object '%s': the git_object of id '%s' can not be successfully peeled into a commit (git_object_t=1).", rev, rev)
	}
	out, err := r.line("log", "-1", "--no-show-signature", "--format=%ct", rev, "--")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(out, 10, 64)
}

func (r gitRepo) revCount(rev string) (int64, error) {
	out, err := r.line("rev-list", "--count", rev, "--")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(out, 10, 64)
}

func (r gitRepo) shallow() bool {
	out, err := r.line("rev-parse", "--is-shallow-repository")
	return err == nil && out == "true"
}

// headRef is the branch that HEAD names, or "" if HEAD is detached.
func (r gitRepo) headRef() string {
	ref, err := r.line("symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return ""
	}
	return ref
}

func fetchGit(in Attrs) (*Tree, error) {
	in["url"] = FixGitURL(in["url"].(string))
	u, err := parseURL(in["url"].(string))
	if err != nil {
		return nil, err
	}
	submodules, _ := in.Bool("submodules")
	exportIgnore, _ := in.Bool("exportIgnore")
	if submodules && exportIgnore {
		return nil, errors.New("exportIgnore and submodules are not supported together yet")
	}
	tmp, err := os.MkdirTemp("", "goonix-git-")
	if err != nil {
		return nil, err
	}
	tree := &Tree{Path: filepath.Join(tmp, "tree"), Attrs: in, tmp: tmp}
	if err := os.Mkdir(tree.Path, 0o755); err != nil {
		tree.Close()
		return nil, err
	}
	// A file URL of a repository with a working tree is that repository. All
	// others, bare ones too, are copied to the cache.
	isLocal := false
	if u.scheme == "file" {
		_, err := os.Stat(filepath.Join(u.filePath(), ".git"))
		isLocal = err == nil
	}
	_, hasRef := in["ref"]
	_, hasRev := in["rev"]
	if isLocal && !hasRef && !hasRev {
		err = gitFromWorkTree(in, u.filePath(), tree.Path)
	} else {
		err = gitFromCommit(in, u, isLocal, tree.Path, tmp)
	}
	if err != nil {
		tree.Close()
		return nil, err
	}
	return tree, nil
}

// gitFromCommit writes the tree of the commit that in names to dest.
func gitFromCommit(in Attrs, u parsedURL, isLocal bool, dest, tmp string) error {
	rev, err := in.Rev()
	if err != nil {
		return err
	}
	shallow, _ := in.Bool("shallow")
	display := u.base
	var repo gitRepo
	if isLocal {
		display = u.path
		repo = gitRepo{dir: u.filePath()}
		ref, ok := in["ref"].(string)
		if !ok {
			if ref = repo.headRef(); ref == "" {
				ref = "master"
			}
			in["ref"] = ref
		}
		if rev == "" {
			if rev, err = repo.resolve(ref); err != nil {
				return err
			}
		}
	} else {
		allRefs, _ := in.Bool("allRefs")
		repo, rev, err = gitDownload(in, u.base, rev, shallow, allRefs)
		if err != nil {
			return err
		}
	}
	in["rev"] = rev
	if repo.shallow() && !shallow {
		return fmt.Errorf("'%s' is a shallow Git repository, but shallow repositories are only allowed when `shallow = true;` is specified", display)
	}
	lastModified, err := repo.lastModified(rev)
	if err != nil {
		return err
	}
	in["lastModified"] = lastModified
	if !shallow {
		count, err := repo.revCount(rev)
		if err != nil {
			return err
		}
		in["revCount"] = count
	}
	exportIgnore, _ := in.Bool("exportIgnore")
	workTree := ""
	if isLocal {
		workTree = repo.dir
	}
	links, err := repo.export(rev, exportIgnore, workTree, dest, tmp)
	if err != nil {
		return err
	}
	if submodules, _ := in.Bool("submodules"); !submodules {
		return nil
	}
	origin := u.base
	if isLocal {
		if origin, err = repo.line("config", "--get", "remote.origin.url"); err != nil {
			origin = u.path
		}
	}
	return gitSubmodules(repo, rev, origin, links, dest, tmp)
}

// gitDownload brings the cached copy of a repository up to date and resolves
// what in asks for.
func gitDownload(in Attrs, base, rev string, shallow, allRefs bool) (gitRepo, string, error) {
	cache, err := cacheDir()
	if err != nil {
		return gitRepo{}, "", err
	}
	sum := sha256.Sum256([]byte(base))
	dir := filepath.Join(cache, "git", hex.EncodeToString(sum[:]))
	if shallow {
		dir += "-shallow"
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return gitRepo{}, "", err
	}
	unlock, err := local.LockFile(dir+".lock", true)
	if err != nil {
		return gitRepo{}, "", err
	}
	defer unlock()
	repo := gitRepo{dir: dir}
	err = makeRepository(dir, func(dir string) error {
		_, err := gitRepo{}.run(nil, "init", "--quiet", "--bare", "--", dir)
		return err
	})
	if err != nil {
		return gitRepo{}, "", err
	}

	ref, ok := in["ref"].(string)
	if !ok {
		ref = repo.remoteHead(base)
		in["ref"] = ref
	}
	if rev != "" && repo.objectType(rev) != "" {
		return repo, rev, nil
	}

	// Refs go where they cannot collide with one another: a branch a/b with a
	// branch a that was deleted since.
	full := ref
	if !strings.HasPrefix(ref, "refs/") && ref != "HEAD" {
		full = "refs/heads/" + ref
	}
	refSum := sha256.Sum256([]byte(full))
	stored := "refs/goonix/" + hex.EncodeToString(refSum[:])
	// A fetch that was stopped can leave these. The lock of dir says that no
	// other fetch is running.
	for _, name := range []string{"shallow.lock", "packed-refs.lock", stored + ".lock"} {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(name))); err != nil && !os.IsNotExist(err) {
			return gitRepo{}, "", err
		}
	}
	// As a pack, all objects of a fetch are there or none.
	args := []string{"-c", "gc.auto=0", "-c", "fetch.unpackLimit=1", "fetch", "--quiet", "--force", "--no-tags", "--no-write-fetch-head"}
	if shallow {
		args = append(args, "--depth", "1")
	}
	var spec string
	switch {
	case allRefs:
		args = append(args, "--prune")
		spec = "+refs/*:refs/goonix-all/*"
		stored = "refs/goonix-all/" + strings.TrimPrefix(full, "refs/")
	case rev != "":
		spec = rev
	default:
		spec = "+" + full + ":" + stored
	}
	remote := gitRepo{dir: dir, remote: true}
	_, fetchErr := remote.run(nil, append(args, "--", base, spec)...)
	why := func(err error) error {
		if fetchErr != nil {
			return fmt.Errorf("%w\n%w", err, fetchErr)
		}
		return err
	}
	if rev != "" {
		if repo.objectType(rev) == "" {
			return gitRepo{}, "", why(fmt.Errorf("Cannot find Git revision '%s' in ref '%s' of repository '%s'! "+
				"Please make sure that the rev exists on the ref you've specified or add allRefs = true; to fetchGit.", rev, ref, base))
		}
		return repo, rev, nil
	}
	if allRefs && full == "HEAD" {
		stored = "HEAD"
	}
	rev, err = repo.resolve(stored)
	if err != nil {
		return gitRepo{}, "", why(fmt.Errorf("resolving Git reference '%s': revspec '%s' not found", ref, ref))
	}
	if fetchErr != nil {
		warn("could not update local clone of Git repository '%s'; continuing with the most recent version", base)
	}
	return repo, rev, nil
}

// makeRepository calls create for the directory of a cached repository, unless
// it is there. If goonix is stopped before create returns, dir is not there.
func makeRepository(dir string, create func(dir string) error) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	// The lock of dir keeps others away from this directory too.
	part := dir + ".part"
	if err := os.RemoveAll(part); err != nil {
		return err
	}
	if err := create(part); err != nil {
		return errors.Join(err, os.RemoveAll(part))
	}
	return os.Rename(part, dir)
}

// remoteHead is the branch that HEAD names in the repository at url. It runs in
// r, since git would else read the configuration of a repository that goonix
// was started in.
func (r gitRepo) remoteHead(url string) string {
	r.remote = true
	out, err := r.run(nil, "ls-remote", "--symref", "--", url, "HEAD")
	line, _, _ := strings.Cut(out, "\n")
	target, _, _ := strings.Cut(strings.TrimPrefix(line, "ref: "), "\t")
	if err != nil || target == "" {
		warn("could not read HEAD ref from repo at '%s', using 'master'", url)
		return "master"
	}
	return target
}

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

// dirty tells if the index or the working tree has changes.
func (r gitRepo) dirty() (bool, error) {
	// Git compares a file with a filter, as Git LFS has one, by running the
	// program that the configuration of the repository names. Nix runs none.
	out, err := r.run(nil, "config", "--null", "--name-only", "--get-regexp", `^filter\.`)
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) {
		return false, err
	}
	for _, name := range splitNUL(out) {
		value := ""
		if strings.HasSuffix(name, ".required") {
			value = "false"
		}
		r.config = append(r.config, [2]string{name, value})
	}
	status, err := r.run(nil, "status", "--porcelain=v1", "-z", "--untracked-files=no", "--ignore-submodules=all")
	return status != "", err
}

// gitFromWorkTree writes the files that Git tracks in the working tree at dir
// to dest, as they are now.
func gitFromWorkTree(in Attrs, dir, dest string) error {
	repo := gitRepo{dir: dir}
	staged, err := repo.staged()
	if err != nil {
		return err
	}
	dirty, err := repo.dirty()
	if err != nil {
		return err
	}

	submodules, _ := in.Bool("submodules")
	mounts := map[string]bool{}
	if submodules {
		file := filepath.Join(dir, ".gitmodules")
		if _, err := os.Stat(file); err == nil {
			modules, err := readGitModules(file)
			if err != nil {
				return err
			}
			for _, m := range modules {
				mounts[m.path] = true
			}
		}
	}

	var files []gitEntry
	seen := map[string]bool{".": true}
	add := func(e gitEntry) {
		if !seen[e.path] {
			seen[e.path] = true
			files = append(files, e)
		}
	}
	for _, e := range staged {
		if e.mode == "160000" {
			continue
		}
		info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(e.path)))
		if err != nil || info.IsDir() || realParents(dir, e.path) != nil {
			dirty = true // for Git it can be clean, in a sparse checkout
			continue
		}
		parts := strings.Split(e.path, "/")
		for i := 1; i < len(parts); i++ {
			add(gitEntry{mode: "040000", path: strings.Join(parts[:i], "/")})
		}
		add(gitEntry{path: e.path})
	}
	if exportIgnore, _ := in.Bool("exportIgnore"); exportIgnore {
		if files, err = repo.dropIgnored(files, dir); err != nil {
			return err
		}
	}
	symlinks := links{}
	for _, e := range files {
		if e.mode == "040000" {
			err = os.Mkdir(filepath.Join(dest, filepath.FromSlash(e.path)), 0o755)
		} else {
			err = symlinks.copy(filepath.Join(dir, filepath.FromSlash(e.path)), dest, e.path)
		}
		if err != nil {
			return err
		}
	}
	if err := symlinks.make(dest); err != nil {
		return err
	}
	for _, name := range sortedKeys(mounts) {
		sub, err := Fetch(Attrs{"type": "git", "url": FileURL(filepath.Join(dir, filepath.FromSlash(name))), "submodules": true})
		if err != nil {
			return fmt.Errorf("while fetching the submodule '%s': %w", name, err)
		}
		if _, clean := sub.Attrs["rev"]; !clean {
			dirty = true
		}
		err = moveInto(sub.Path, dest, name)
		sub.Close()
		if err != nil {
			return err
		}
	}

	head, headErr := repo.line("rev-parse", "--verify", "--quiet", "HEAD")
	if headErr != nil {
		head = ""
	}
	in["lastModified"] = int64(0)
	if head != "" {
		if in["lastModified"], err = repo.lastModified(head); err != nil {
			return err
		}
	}
	if dirty {
		warn("Git tree '%s' is dirty", dir)
		if head != "" {
			in["dirtyRev"] = head + "-dirty"
			in["dirtyShortRev"] = head[:7] + "-dirty"
		}
		return nil
	}
	if ref := repo.headRef(); ref != "" {
		in["ref"] = ref
	}
	in["rev"], in["revCount"] = nullRev, int64(0)
	if head != "" {
		in["rev"] = head
		if in["revCount"], err = repo.revCount(head); err != nil {
			return err
		}
	}
	return nil
}
