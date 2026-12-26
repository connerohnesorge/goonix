// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/place"
	"github.com/nix-community/go-nix/pkg/nixhash"
)

// coerceToPath is the path that a value stands for: a path, a string with an
// absolute path, or a set that coerces to one.
func (ev *Evaluator) coerceToPath(v *Value, pos parser.Pos) (string, []StringContextElem, error) {
	v, err := ev.forceValue(v)
	if err != nil {
		return "", nil, err
	}
	switch v.Kind {
	case VKPath:
		return v.Path(), nil, nil
	case VKAttrs:
		if b := v.Attrs().Get(ev.Intern.Intern("__toString")); b != nil {
			s, err := ev.call(b.Value, pos, v)
			if err != nil {
				return "", nil, err
			}
			return ev.coerceToPath(s, pos)
		}
	}
	s, err := ev.coerceToString(v, CoerceContext{Pos: pos})
	if err != nil {
		return "", nil, err
	}
	if !strings.HasPrefix(s.Text(), "/") && !filepath.IsAbs(s.Text()) {
		return "", nil, evalErr(pos, "string '%s' doesn't represent an absolute path", s.Text())
	}
	return filepath.Clean(s.Text()), s.Ctx(), nil
}

func (ev *Evaluator) isStoredDerivation(p string) bool {
	return strings.HasSuffix(p, ".drv") && path.Dir(p) == ev.Effects.StoreDir() && ev.checkValid(p) == nil
}

func builtinImport(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	p, err := ev.realisePath(args[0], pos, noSymlinks)
	if err != nil {
		return nil, err
	}
	if ev.isStoredDerivation(p) {
		v, err := ev.importDerivation(p, pos)
		return v, atPos(err, pos)
	}
	v, err := ev.importFile(p)
	return v, atPos(err, pos)
}

// importFile evaluates a file, or the default.nix of a directory, once.
func (ev *Evaluator) importFile(p string) (*Value, error) {
	if v, ok := ev.importCache[p]; ok {
		return v, nil
	}
	resolved, err := ev.resolveExprPath(p)
	if err != nil {
		return nil, err
	}
	v, ok := ev.importCache[resolved]
	if !ok {
		if v, err = ev.evalFile(resolved, NewEnv(), ev.isGlobal); err != nil {
			return nil, err
		}
		ev.importCache[resolved] = v
	}
	ev.importCache[p] = v
	return v, nil
}

func builtinScopedImport(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	p, err := ev.realisePath(args[1], pos, noSymlinks)
	if err != nil {
		return nil, err
	}
	if ev.isStoredDerivation(p) { // which does not see the scope
		v, err := ev.importDerivation(p, pos)
		return v, atPos(err, pos)
	}
	scope, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	env := NewEnv()
	for _, b := range scope.Attrs().All() {
		env.bind(b.Sym, b.Value)
	}
	if p, err = ev.resolveExprPath(p); err != nil {
		return nil, atPos(err, pos)
	}
	return ev.evalFile(p, env, func(name string) bool {
		return scope.Attrs().Get(ev.Intern.Intern(name)) != nil || ev.isGlobal(name)
	})
}

// evalFile evaluates a file in env, which has the names that known reports.
func (ev *Evaluator) evalFile(p string, env *Env, known func(string) bool) (*Value, error) {
	file, err := ev.resolveSymlinks(p, allSymlinks)
	if err != nil {
		return nil, err
	}
	text, err := ev.readFile(file)
	if err != nil {
		return nil, err
	}
	expr, err := parser.ParseSource(showPath(p), text, ev.syntax()...)
	if err != nil {
		return nil, err
	}
	ev.internNames(expr)
	if err := parser.CheckVars(expr, known, ev.age); err != nil {
		return nil, err
	}
	v, err := ev.evalExpr(expr, env)
	if err != nil {
		return nil, err
	}
	return ev.forceValue(v)
}

// builtinPathExists does not follow a symlink, unless the path ends in a slash
// and so has to be a directory.
func builtinPathExists(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	v, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	mustBeDir := v.Kind == VKString && (strings.HasSuffix(v.Text(), "/") || strings.HasSuffix(v.Text(), "/."))
	follow := parentSymlinks
	if mustBeDir {
		follow = allSymlinks
	}
	p, err := ev.realisePath(v, pos, follow)
	if err != nil {
		return nil, err
	}
	info, err := ev.lstat(p)
	if err != nil {
		return nil, atPos(err, pos)
	}
	return Bool(info != nil && (!mustBeDir || info.IsDir())), nil
}

// readFile reads a path without symlinks.
func (ev *Evaluator) readFile(p string) (string, error) {
	if name, ok := corepkgsFile(p); ok {
		return readCorepkgs(name)
	}
	content, err := ev.Effects.ReadFile(ev.keptPath(p))
	if errors.Is(err, syscall.EISDIR) { // only opening it was possible
		return "", fileError(err, "reading from file '%s'", p)
	}
	return string(content), fileError(err, "opening file '%s'", p)
}

func builtinReadFile(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	p, err := ev.realisePath(args[0], pos, allSymlinks)
	if err != nil {
		return nil, err
	}
	text, err := ev.readFile(p)
	if err != nil {
		return nil, atPos(err, pos)
	}
	if strings.Contains(text, "\x00") {
		return nil, evalErr(pos, "the contents of the file '%s' cannot be represented as a Nix string", p)
	}
	return Str(text, pos), nil
}

func builtinHashFile(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	algo, err := ev.hashAlgorithm(args[0], pos)
	if err != nil {
		return nil, err
	}
	p, err := ev.realisePath(args[1], pos, allSymlinks)
	if err != nil {
		return nil, err
	}
	content, err := ev.readFile(p)
	if err != nil {
		return nil, atPos(err, pos)
	}
	digest, err := store.HashStringDigest(algo.String(), content)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	return Str(digest, pos), nil
}

func builtinReadDir(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	p, err := ev.realisePath(args[0], pos, allSymlinks)
	if err != nil {
		return nil, err
	}
	var entries []fs.DirEntry
	if name, ok := corepkgsFile(p); ok {
		entries, err = readCorepkgsDir(name)
	} else {
		entries, err = ev.Effects.ReadDir(ev.keptPath(p))
		err = fileError(err, "reading directory %s", p)
	}
	if err != nil {
		return nil, atPos(err, pos)
	}
	out := make(map[string]*Value, len(entries))
	for _, e := range entries {
		out[e.Name()] = Str(fileType(e.Type()), pos)
	}
	return ev.set(out), nil
}

func builtinReadFileType(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	p, err := ev.realisePath(args[0], pos, noSymlinks)
	if err != nil {
		return nil, err
	}
	// Nix does not follow symlinks here, and complains about one on the way.
	for dir := filepath.Dir(p); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if info, err := ev.lstat(dir); err != nil {
			return nil, atPos(err, pos)
		} else if info != nil && info.Mode()&fs.ModeSymlink != 0 {
			return nil, evalErr(pos, "path '%s' is a symlink", dir)
		}
	}
	info, err := ev.lstat(p)
	if err != nil {
		return nil, atPos(err, pos)
	}
	if info == nil {
		return nil, evalErr(pos, "path '%s' does not exist", showPath(p))
	}
	return Str(fileType(info.Mode()), pos), nil
}

// fileType is the type of a file as builtins.readDir and filters give it.
func fileType(mode fs.FileMode) string {
	switch {
	case mode.IsDir():
		return "directory"
	case mode&fs.ModeSymlink != 0:
		return "symlink"
	case mode.IsRegular():
		return "regular"
	}
	return "unknown"
}

// builtinFindFile is builtins.findFile, which <name> stands for.
func builtinFindFile(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	list, err := ev.forceList(args[0], pos)
	if err != nil {
		return nil, err
	}
	entries := make([]nixPathEntry, len(list))
	for i, el := range list {
		set, err := ev.forceAttrs(el, pos)
		if err != nil {
			return nil, err
		}
		if b := set.Attrs().Get(ev.Intern.Intern("prefix")); b != nil {
			if entries[i].prefix, err = ev.forceString(b.Value, pos); err != nil {
				return nil, err
			}
		}
		v, err := ev.getAttr(set, ev.Intern.Intern("path"), pos)
		if err != nil {
			return nil, err
		}
		p, err := ev.coerceToString(v, CoerceContext{Pos: pos})
		if err != nil {
			return nil, err
		}
		entries[i].path = p.Text()
	}
	name, err := ev.forceString(args[1], pos)
	if err != nil {
		return nil, err
	}
	p, err := ev.findInSearchPath(entries, name)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	return Path(p), nil
}

func builtinNixPath(ev *Evaluator, pos parser.Pos, _ []*Value) (*Value, error) {
	var out []*Value
	for _, e := range ev.NixPath.entries {
		out = append(out, ev.set(map[string]*Value{"prefix": Str(e.prefix, pos), "path": Str(e.path, pos)}))
	}
	return List(out...), nil
}

func builtinGetEnv(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	name, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Str(os.Getenv(name), pos), nil
}

// builtinBaseNameOf drops one slash at the end, not all of them.
func builtinBaseNameOf(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	v, err := ev.coerceToString(args[0], CoerceContext{Pos: pos})
	if err != nil {
		return nil, err
	}
	s := v.Text()
	if len(s) > 1 {
		s = strings.TrimSuffix(s, "/")
	}
	return StrWithContext(s[strings.LastIndex(s, "/")+1:], v.Ctx(), pos), nil
}

func builtinDirOf(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	v, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if v.Kind == VKPath {
		if name, ok := corepkgsFile(v.Path()); ok && name == "." {
			return v, nil // the root
		}
		return Path(filepath.Dir(v.Path())), nil
	}
	if v, err = ev.coerceToString(v, CoerceContext{Pos: pos}); err != nil {
		return nil, err
	}
	dir := "."
	if i := strings.LastIndex(v.Text(), "/"); i >= 0 {
		// Like std::filesystem's parent_path: what is before the slashes that
		// end the directory, or the root. The root is its own parent.
		if dir = strings.TrimRight(v.Text()[:i], "/"); dir == "" {
			dir = "/"
			if strings.Trim(v.Text(), "/") == "" {
				dir = v.Text()
			}
		}
	}
	return StrWithContext(dir, v.Ctx(), pos), nil
}

func builtinToPath(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	p, ctx, err := ev.coerceToPath(args[0], pos)
	if err != nil {
		return nil, err
	}
	return StrWithContext(plainPath(p), ctx, pos), nil
}

func builtinPlaceholder(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	output, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, err
	}
	return Str(store.OutputPlaceholder(output), pos), nil
}

func (ev *Evaluator) storeConfig() store.Config {
	return store.Config{StoreDir: ev.Effects.StoreDir()}
}

func storePathValue(p string, pos parser.Pos) *Value {
	return StrWithContext(p, []StringContextElem{{StorePath: p}}, pos)
}

func builtinStorePath(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	p, ctx, err := ev.coerceToPath(args[0], pos)
	if err != nil {
		return nil, err
	}
	storeDir := ev.Effects.StoreDir()
	// As in Nix, symlinks are followed unless p is a store object itself.
	if path.Dir(p) != storeDir {
		if p, err = ev.resolveSymlinks(p, allSymlinks); err != nil {
			return nil, atPos(err, pos)
		}
	}
	if !strings.HasPrefix(p, storeDir+"/") {
		return nil, evalErr(pos, "path '%s' is not in the Nix store", plainPath(p))
	}
	object := topStorePath(storeDir, p)
	if _, err := ev.storeConfig().ParseAbsolute(object); err != nil {
		return nil, atPos(err, pos)
	}
	if err := ev.ensurePath(object); err != nil {
		return nil, atPos(err, pos)
	}
	ev.markForeign(object)
	all := contextUnion{}
	all.add(ctx)
	all.add([]StringContextElem{{StorePath: object}})
	return StrWithContext(p, all.elems, pos), nil
}

// topStorePath cuts a path inside a store object down to the object itself.
func topStorePath(storeDir, p string) string {
	rest, ok := strings.CutPrefix(p, storeDir+"/")
	if !ok {
		return p
	}
	base, _, _ := strings.Cut(rest, "/")
	return storeDir + "/" + base
}

func builtinToFile(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	name, err := ev.forceString(args[0], pos)
	if err != nil {
		return nil, err
	}
	content, err := ev.forceStringValue(args[1], pos)
	if err != nil {
		return nil, err
	}
	var refs []string
	for _, elem := range content.Ctx() {
		if elem.StorePath == "" {
			return nil, evalErr(pos, "files created by builtins.toFile may not reference derivations, but %s references %s", name, elem)
		}
		refs = append(refs, topStorePath(ev.storeConfig().LogicalStoreDir(), elem.StorePath))
	}
	p, err := ev.storeConfig().StorePathForText(name, content.Text(), refs...)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	if len(refs) > 0 {
		if ev.textRefs == nil {
			ev.textRefs = map[string][]string{}
		}
		ev.textRefs[p] = refs
	}
	return ev.addText(p, content.Text(), pos)
}

// addText puts a file into the store at p.
func (ev *Evaluator) addText(p, content string, pos parser.Pos) (*Value, error) {
	err := ev.addToStore(p, func(phys string) error { return place.Text(phys, content) })
	if err != nil {
		return nil, atPos(err, pos)
	}
	return storePathValue(p, pos), nil
}

// TextReferences returns the store paths that a file written by
// builtins.toFile refers to. Other files evaluation adds have no references.
func (ev *Evaluator) TextReferences(storePath string) []string { return ev.textRefs[storePath] }

// expectedHash parses the hash that a file is expected to have. As in Nix an
// empty one stands for all zeros, so that the error shows the right one. algo
// can be nil.
func (ev *Evaluator) expectedHash(s string, algo *nixhash.Algorithm, pos parser.Pos) (*nixhash.HashWithEncoding, error) {
	if s == "" {
		if algo == nil {
			return nil, evalErr(pos, "empty hash requires explicit hash algorithm")
		}
		zeros, err := nixhash.NewHash(*algo, make([]byte, algo.Func().Size()))
		if err != nil {
			return nil, evalErr(pos, "%v", err)
		}
		s = zeros.Format(nixhash.SRI, true)
		ev.warn("found empty hash, assuming '%s'", s)
	}
	hash, err := parseHash(s, algo)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	return hash, nil
}

// sha256Hash is the expected hash of a source.
func (ev *Evaluator) sha256Hash(v *Value, pos parser.Pos) (*nixhash.HashWithEncoding, error) {
	s, err := ev.forceString(v, pos)
	if err != nil {
		return nil, err
	}
	algo := nixhash.SHA256
	return ev.expectedHash(s, &algo, pos)
}

// source is a file or directory that is copied into the store.
type source struct {
	path   string
	ctx    []StringContextElem // of path
	name   string
	filter *Value                    // or nil
	flat   bool                      // hash the file's content, not a NAR
	hash   *nixhash.HashWithEncoding // the expected one, or nil
}

func builtinFilterSource(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	p, ctx, err := ev.coerceToPath(args[1], pos)
	if err != nil {
		return nil, err
	}
	filter, err := ev.forceFunction(args[0], pos)
	if err != nil {
		return nil, err
	}
	return ev.addSource(source{path: p, ctx: ctx, name: sourceName(p), filter: filter}, pos)
}

func builtinPath(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	set, err := ev.forceAttrs(args[0], pos)
	if err != nil {
		return nil, err
	}
	var src source
	for _, a := range set.Attrs().All() {
		v := a.Value
		switch name := ev.Intern.Lookup(a.Sym); name {
		case "path":
			src.path, src.ctx, err = ev.coerceToPath(v, pos)
		case "name":
			src.name, err = ev.forceString(v, pos)
		case "filter":
			src.filter, err = ev.forceFunction(v, pos)
		case "recursive":
			var recursive bool
			recursive, err = ev.forceBool(v, pos)
			src.flat = !recursive
		case "sha256":
			src.hash, err = ev.sha256Hash(v, pos)
		default:
			err = evalErr(pos, "unsupported argument '%s' to 'addPath'", name)
		}
		if err != nil {
			return nil, err
		}
	}
	if src.path == "" {
		return nil, evalErr(pos, "missing required 'path' attribute in the first argument to builtins.path")
	}
	if src.name == "" {
		src.name = sourceName(src.path)
	}
	return ev.addSource(src, pos)
}

func (ev *Evaluator) addSource(src source, pos parser.Pos) (*Value, error) {
	if strings.HasPrefix(src.path, ev.Effects.StoreDir()+"/") {
		if err := ev.realiseContext(src.ctx); err != nil {
			return nil, atPos(err, pos)
		}
	}
	if src.hash != nil { // the source is not needed if the store has it
		algo := "r:sha256"
		if src.flat {
			algo = "sha256"
		}
		p, err := store.FixedOutputPath(ev.storeConfig(), src.name, algo, src.hash.Format(nixhash.Base16, false))
		if err != nil {
			return nil, atPos(err, pos)
		}
		if ev.inStore(p) {
			return storePathValue(p, pos), nil
		}
	}
	if src.flat {
		return ev.addFlatFile(src, pos)
	}
	from, err := ev.resolveSourcePath(src.path)
	if err != nil {
		return nil, atPos(err, pos)
	}
	host, done, err := ev.onDisk(from)
	if err != nil {
		return nil, atPos(err, pos)
	}
	defer done()
	if src.filter != nil {
		tmp, err := os.MkdirTemp("", "goonix-filter-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		filtered := filepath.Join(tmp, "out")
		if err := ev.copyFiltered(pos, src.filter, host, plainPath(from), filtered); err != nil {
			return nil, err
		}
		host = filtered
	}
	if src.hash != nil && verifyTreeHash(host, src.hash.Format(nixhash.SRI, true)) != nil {
		return nil, sourceMismatch(src, pos)
	}
	v, err := ev.materializeTreeSource(host, src.name)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	return v, nil
}

func sourceMismatch(src source, pos parser.Pos) error {
	return evalErr(pos, "store path mismatch in (possibly filtered) path added from '%s'", showPath(src.path))
}

func (ev *Evaluator) addFlatFile(src source, pos parser.Pos) (*Value, error) {
	from, err := ev.resolveSymlinks(src.path, allSymlinks)
	if err != nil {
		return nil, atPos(err, pos)
	}
	content, err := ev.readFile(from)
	if err != nil {
		return nil, atPos(err, pos)
	}
	sum := sha256.Sum256([]byte(content))
	digest := hex.EncodeToString(sum[:])
	if src.hash != nil && src.hash.Format(nixhash.Base16, false) != digest {
		return nil, sourceMismatch(src, pos)
	}
	p, err := store.FixedOutputPath(ev.storeConfig(), src.name, "sha256", digest)
	if err != nil {
		return nil, evalErr(pos, "%v", err)
	}
	return ev.addText(p, content, pos)
}

// copyFiltered copies src to dest without the files that filter refuses. It is
// not called for src itself.
func (ev *Evaluator) copyFiltered(pos parser.Pos, filter *Value, host, src, dest string) error {
	info, err := os.Lstat(host)
	if err != nil {
		return err
	}
	switch mode := info.Mode(); {
	case mode&fs.ModeSymlink != 0:
		target, err := os.Readlink(host)
		if err != nil {
			return err
		}
		return os.Symlink(target, dest)
	case mode.IsRegular():
		content, err := os.ReadFile(host)
		if err != nil {
			return atPos(fileError(err, "opening file '%s'", src), pos)
		}
		return os.WriteFile(dest, content, mode.Perm()|0o400)
	case !mode.IsDir():
		return evalErr(pos, "file '%s' has an unsupported type", src)
	}
	if err := os.Mkdir(dest, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(host)
	if err != nil {
		return atPos(fileError(err, "reading directory '%s'", src), pos)
	}
	for _, e := range entries {
		child := filepath.Join(src, e.Name())
		keep, err := ev.callBool(filter, pos, Str(child, pos), Str(fileType(e.Type()), pos))
		if err != nil {
			return err
		}
		if !keep {
			continue
		}
		if err := ev.copyFiltered(pos, filter, filepath.Join(host, e.Name()), child, filepath.Join(dest, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
