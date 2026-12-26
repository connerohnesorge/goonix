// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"

	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/klauspost/compress/zstd"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/connerohnesorge/goonix/data"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/nix-community/go-nix/pkg/nixhash"
)

func (ev *Evaluator) materializeTreeSource(sourceDir, name string) (*Value, error) {
	cfg := store.Config{StoreDir: ev.Effects.StoreDir()}
	logical, err := cfg.StorePathForFilesystemPath(sourceDir, name)
	if err != nil {
		return nil, err
	}
	phys := ev.physicalStorePath(logical)
	err = ev.Effects.RealiseStorePath(logical, func() error {
		return store.CopyPathToStore(sourceDir, phys)
	})
	if err != nil {
		return nil, err
	}
	return StrWithContext(logical, []StringContextElem{{StorePath: logical}}, parser.Pos{}), nil
}

// treeMeta is the backend-specific half of Nix 2.24.9 emitTreeAttrs.
// hasLast is set for path, git, and tarball inputs that have a mtime.
// revCount is set only when a git input is not shallow.
type treeMeta struct {
	hasLast      bool
	lastModified int64
	rev          string
	revCount     *int64
	submodules   *bool
}

func (ev *Evaluator) emitTreeAttrs(pos parser.Pos, outPath, narHash string, meta treeMeta) *Value {
	av := Attrs(false)
	av.Attrs.Binds[ev.Intern.Intern("outPath")] = &AttrBinding{Value: StrWithContext(outPath, []StringContextElem{{StorePath: outPath}}, pos)}
	av.Attrs.Binds[ev.Intern.Intern("narHash")] = &AttrBinding{Value: Str(narHash, pos)}
	if meta.hasLast {
		av.Attrs.Binds[ev.Intern.Intern("lastModified")] = &AttrBinding{Value: Int(meta.lastModified)}
		av.Attrs.Binds[ev.Intern.Intern("lastModifiedDate")] = &AttrBinding{Value: Str(time.Unix(meta.lastModified, 0).UTC().Format("20060102150405"), pos)}
	}
	if meta.rev != "" {
		short := meta.rev
		if len(short) > 7 {
			short = short[:7]
		}
		av.Attrs.Binds[ev.Intern.Intern("rev")] = &AttrBinding{Value: Str(meta.rev, pos)}
		av.Attrs.Binds[ev.Intern.Intern("shortRev")] = &AttrBinding{Value: Str(short, pos)}
	}
	if meta.revCount != nil {
		av.Attrs.Binds[ev.Intern.Intern("revCount")] = &AttrBinding{Value: Int(*meta.revCount)}
	}
	if meta.submodules != nil {
		av.Attrs.Binds[ev.Intern.Intern("submodules")] = &AttrBinding{Value: Bool(*meta.submodules)}
	}
	return av
}

func (ev *Evaluator) treeFromDir(pos parser.Pos, dir, name string, meta treeMeta, computeLast bool) (*Value, error) {
	src, err := ev.materializeTreeSource(dir, name)
	if err != nil {
		return nil, err
	}
	nar, err := narSRI(dir)
	if err != nil {
		return nil, err
	}
	if computeLast {
		m, err := treeMaxMtime(dir)
		if err != nil {
			return nil, err
		}
		meta.hasLast = true
		meta.lastModified = m
	}
	return ev.emitTreeAttrs(pos, src.String, nar, meta), nil
}

func treeMaxMtime(root string) (int64, error) {
	var max int64
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		st, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if mt := st.ModTime().Unix(); mt > max {
			max = mt
		}
		return nil
	})
	return max, err
}

func builtinGroupBy(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	if fv.Kind != VKLambda && fv.Kind != VKBuiltin && fv.Kind != VKPartialBuiltin {
		return nil, evalErr(pos, "groupBy expects a function")
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	binds := make(map[data.Symbol]*AttrBinding)
	for _, el := range list {
		keyV, err := ev.applyCall(fv, el, pos)
		if err != nil {
			return nil, err
		}
		key, err := ev.forceString(keyV)
		if err != nil {
			return nil, err
		}
		sym := ev.Intern.Intern(key)
		b, ok := binds[sym]
		if !ok {
			b = &AttrBinding{Value: List()}
			binds[sym] = b
		}
		b.Value.List = append(b.Value.List, el)
	}
	return &Value{Kind: VKAttrs, Attrs: &AttrSet{Binds: binds}}, nil
}

func builtinPartition(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	fv, err := ev.mustWHNF(args[0], pos)
	if err != nil {
		return nil, err
	}
	if fv.Kind != VKLambda && fv.Kind != VKBuiltin && fv.Kind != VKPartialBuiltin {
		return nil, evalErr(pos, "partition expects a function")
	}
	list, err := forceList(ev, pos, args[1])
	if err != nil {
		return nil, err
	}
	var right, wrong []*Value
	for _, el := range list {
		okV, err := ev.applyCall(fv, el, pos)
		if err != nil {
			return nil, err
		}
		ok, err := ev.forceBool(ev, okV, nil)
		if err != nil {
			return nil, err
		}
		if ok {
			right = append(right, el)
		} else {
			wrong = append(wrong, el)
		}
	}
	out := Attrs(false)
	out.Attrs.Binds[ev.Intern.Intern("right")] = &AttrBinding{Value: List(right...)}
	out.Attrs.Binds[ev.Intern.Intern("wrong")] = &AttrBinding{Value: List(wrong...)}
	return out, nil
}

func builtinConvertHash(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	set, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if set.Kind != VKAttrs {
		return nil, evalErr(pos, "convertHash expects attribute set")
	}
	hashStr, err := getAttrString(ev, set, "hash")
	if err != nil {
		return nil, err
	}
	toFmt, err := getAttrString(ev, set, "toHashFormat")
	if err != nil {
		return nil, err
	}
	var algo *nixhash.Algorithm
	algoName := ""
	if name, err := getAttrString(ev, set, "hashAlgo"); err == nil && name != "" {
		a, aerr := nixhash.ParseAlgorithm(name)
		if aerr != nil {
			return nil, evalErr(pos, "unknown hash algorithm '%s'", name)
		}
		algo = &a
		algoName = name
	}
	hw, err := store.ParseHashAlgo(hashStr, algo)
	if err != nil {
		if algoName != "" {
			return nil, evalErr(pos, "hash '%s' has wrong length for hash algorithm '%s'", hashStr, algoName)
		}
		return nil, evalErr(pos, "%s", err.Error())
	}
	var enc nixhash.Encoding
	switch toFmt {
	case "nix32", "base32":
		enc = nixhash.NixBase32
	case "hex", "base16":
		enc = nixhash.Base16
	case "base64":
		enc = nixhash.Base64
	case "sri":
		enc = nixhash.SRI
	default:
		return nil, evalErr(pos, "unknown hash format '%s'", toFmt)
	}
	// Nix includes the algorithm prefix only for SRI.
	return Str(hw.Format(enc, enc == nixhash.SRI), pos), nil
}

func builtinHashFile(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	algo, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	path, err := ev.forceString(args[1])
	if err != nil {
		return nil, err
	}
	var h hash.Hash
	switch algo {
	case "md5":
		h = md5.New()
	case "sha1":
		h = sha1.New()
	case "sha256":
		h = sha256.New()
	case "sha512":
		h = sha512.New()
	default:
		return nil, evalErr(pos, "unknown hash algorithm '%s'", algo)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return Str(hex.EncodeToString(h.Sum(nil)), pos), nil
}

func builtinFromTOML(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	s, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	v, err := parseTOMLDocument(ev, s)
	if err != nil {
		return nil, evalErr(pos, "while parsing TOML: %s", err.Error())
	}
	return v, nil
}

func builtinReadFileType(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	p, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, evalErr(pos, "path '%s' does not exist", p)
		}
		return nil, err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		return Str("symlink", pos), nil
	case info.IsDir():
		return Str("directory", pos), nil
	case info.Mode().IsRegular():
		return Str("regular", pos), nil
	default:
		return Str("unknown", pos), nil
	}
}

func builtinScopedImport(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	scope, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	path, err := ev.importPathArg(args[1], pos)
	if err != nil {
		return nil, err
	}
	return ev.importModuleInScope(path, scope)
}

func (ev *Evaluator) importModuleInScope(path string, scope *Value) (*Value, error) {
	expr, err := parser.ParseFile(path)
	if err != nil {
		return nil, err
	}
	err = parser.CheckVars(expr, func(name string) bool {
		if scope != nil && scope.Kind == VKAttrs && scope.Attrs.Binds[ev.Intern.Intern(name)] != nil {
			return true
		}
		return ev.isGlobal(name)
	})
	if err != nil {
		return nil, err
	}
	prev := ev.curFile
	ev.curFile = path
	defer func() { ev.curFile = prev }()
	env := NewEnv()
	env.bind(ev.Intern.Intern("builtins"), ev.BuiltinAttrSet())
	ev.bindCorepkgsEnv(env)
	if scope != nil && scope.Kind == VKAttrs {
		for sym, b := range scope.Attrs.Binds {
			if b.Thunk != nil {
				env.bindThunk(sym, b.Thunk)
			} else {
				env.bind(sym, b.Value)
			}
		}
	}
	return ev.evalExpr(expr, env)
}

func builtinTraceVerbose(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	if _, err := ev.forceString(args[0]); err != nil {
		return nil, err
	}
	return args[1], nil
}

func builtinBreak(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	return args[0], nil
}

func builtinCurrentTime(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if len(args) != 0 {
		return nil, evalErr(pos, "currentTime expects no arguments")
	}
	return Int(time.Now().Unix()), nil
}

func builtinToPath(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	s, err := ev.forceString(args[0])
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(s) {
		if ev.curFile != "" {
			s = filepath.Join(filepath.Dir(ev.curFile), s)
		}
	}
	return Path(s), nil
}

func builtinHasContextReal(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	sv, err := ev.coerceToString(args[0], CoerceContext{Mode: CoerceString, Pos: pos, CopyPaths: false})
	if err != nil {
		return nil, err
	}
	return Bool(len(sv.Ctx) > 0), nil
}

func builtinLangVersion6(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return Int(6), nil
}

func builtinAddDrvOutputDependencies(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 2); err != nil {
		return nil, err
	}
	sv, err := ev.coerceToString(args[0], CoerceContext{Mode: CoerceString, Pos: pos, CopyPaths: false})
	if err != nil {
		return nil, err
	}
	if len(sv.Ctx) != 1 {
		return nil, evalErr(pos, "context of string %q must have exactly one element, but has %d", sv.String, len(sv.Ctx))
	}
	drvPath, err := ev.forceString(args[1])
	if err != nil {
		return nil, err
	}
	elem := sv.Ctx[0]
	if elem.Output == "" {
		return nil, evalErr(pos, "addDrvOutputDependencies expects a placeholder context element")
	}
	newCtx := []StringContextElem{{DrvPath: drvPath, Output: elem.Output}}
	return StrWithContext(sv.String, newCtx, pos), nil
}

func builtinUnsafeDiscardOutputDependency(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	sv, err := ev.coerceToString(args[0], CoerceContext{Mode: CoerceString, Pos: pos, CopyPaths: false})
	if err != nil {
		return nil, err
	}
	out := make([]StringContextElem, 0, len(sv.Ctx))
	for _, c := range sv.Ctx {
		// Only derivation-deep context is rewritten. A built output
		// (!out!drv) stays a built output; Nix does not drop that.
		if c.AllOutputs && c.DrvPath != "" {
			out = append(out, StringContextElem{StorePath: c.DrvPath})
			continue
		}
		out = append(out, c)
	}
	return StrWithContext(sv.String, out, pos), nil
}

func fetchURLBytes(rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "file":
		p := u.Path
		if runtime.GOOS == "windows" && strings.HasPrefix(p, "/") {
			p = p[1:]
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			// Nix 2.24.9's curl file:// error, including the CURLE code.
			return nil, fmt.Errorf("unable to download '%s': Couldn't read a file:// file (37)", rawURL)
		}
		return b, nil
	case "http", "https":
		client := http.DefaultClient
		if strings.HasSuffix(u.Hostname(), "sr.ht") {
			client = srhtClient()
		}
		resp, err := client.Get(rawURL)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("unable to download '%s': HTTP error %d", rawURL, resp.StatusCode)
		}
		return io.ReadAll(resp.Body)
	default:
		return nil, fmt.Errorf("URL scheme '%s' is not recognised", u.Scheme)
	}
}

// unpackTarball unpacks a gzip, zstd or plain tar archive into dest, which
// must be a fresh directory the caller owns: each format attempt starts from
// an empty dest. It returns the newest entry mtime.
func unpackTarball(data []byte, dest string) (int64, error) {
	attempt := func(r io.Reader) (int64, error) {
		if err := os.RemoveAll(dest); err != nil {
			return 0, err
		}
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return 0, err
		}
		return untar(r, dest)
	}
	if gr, err := gzip.NewReader(bytes.NewReader(data)); err == nil {
		defer gr.Close()
		if mt, err := attempt(gr); err == nil {
			return mt, nil
		} else if errors.Is(err, errUnsafeTarEntry) {
			return 0, err
		}
	}
	if len(data) >= 4 && data[0] == 0x28 && data[1] == 0xb5 && data[2] == 0x2f && data[3] == 0xfd {
		if zr, err := zstd.NewReader(bytes.NewReader(data)); err == nil {
			defer zr.Close()
			if mt, err := attempt(zr); err == nil {
				return mt, nil
			} else if errors.Is(err, errUnsafeTarEntry) {
				return 0, err
			}
		}
	}
	return attempt(bytes.NewReader(data))
}

var errUnsafeTarEntry = errors.New("tarball entry escapes the unpack directory")

// untar writes the entries of r under dest. An entry name or hard link
// target that is not local to dest is an error. Symlinks are created last,
// so no entry is ever written through a symlink from the archive.
func untar(r io.Reader, dest string) (int64, error) {
	var maxMtime int64
	type link struct{ name, target string }
	var hardlinks, symlinks []link
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
		if mt := hdr.ModTime.Unix(); mt > maxMtime {
			maxMtime = mt
		}
		if hdr.Name == "" {
			continue
		}
		if !filepath.IsLocal(hdr.Name) {
			return 0, fmt.Errorf("%w: %q", errUnsafeTarEntry, hdr.Name)
		}
		target := filepath.Join(dest, hdr.Name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return 0, err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return 0, err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return 0, err
			}
			_, err = io.Copy(f, tr)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return 0, err
			}
		case tar.TypeLink:
			if !filepath.IsLocal(hdr.Linkname) {
				return 0, fmt.Errorf("%w: hard link %q -> %q", errUnsafeTarEntry, hdr.Name, hdr.Linkname)
			}
			hardlinks = append(hardlinks, link{hdr.Name, hdr.Linkname})
		case tar.TypeSymlink:
			symlinks = append(symlinks, link{hdr.Name, hdr.Linkname})
		}
	}
	for _, l := range hardlinks {
		target := filepath.Join(dest, l.name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return 0, err
		}
		_ = os.Remove(target)
		if err := os.Link(filepath.Join(dest, l.target), target); err != nil {
			return 0, err
		}
	}
	for _, l := range symlinks {
		target := filepath.Join(dest, l.name)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return 0, err
		}
		_ = os.Remove(target)
		if err := os.Symlink(l.target, target); err != nil {
			return 0, err
		}
	}
	return maxMtime, nil
}

func builtinFetchTarball(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	params, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	var rawURL, name, sha string
	switch params.Kind {
	case VKString:
		rawURL = params.String
		name = "source"
	case VKAttrs:
		rawURL, err = getAttrString(ev, params, "url")
		if err != nil {
			return nil, err
		}
		name, _ = getAttrString(ev, params, "name")
		if name == "" {
			name = "source"
		}
		sha, _ = getAttrString(ev, params, "sha256")
	default:
		return nil, evalErr(pos, "fetchTarball expects a string or an attribute set")
	}
	data, err := fetchURLBytes(rawURL)
	if err != nil {
		return nil, archiveDownloadError(err)
	}
	tmp, err := os.MkdirTemp("", "goonix-tar-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	unpackDir := filepath.Join(tmp, "tree")
	if _, err := unpackTarball(data, unpackDir); err != nil {
		// Single-file archive: write bytes as lone file.
		if err := os.MkdirAll(unpackDir, 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(unpackDir, "data"), data, 0o644); err != nil {
			return nil, err
		}
	} else {
		unpackDir = stripSingleDir(unpackDir)
	}
	if sha != "" {
		if err := verifyTreeHash(unpackDir, sha); err != nil {
			return nil, err
		}
	}
	return ev.materializeTreeSource(unpackDir, name)
}

func verifyTreeHash(treeDir, hashStr string) error {
	wantB32, err := store.RecursivePathHash(treeDir)
	if err != nil {
		return err
	}
	wantParsed, err := store.ParseHash("sha256:" + wantB32)
	if err != nil {
		return err
	}
	gotParsed, err := store.ParseHash(hashStr)
	if err != nil {
		return err
	}
	if wantParsed.Format(nixhash.Base16, false) != gotParsed.Format(nixhash.Base16, false) {
		return fmt.Errorf("NAR hash mismatch in input, expected %s but got %s", gotParsed.Format(nixhash.SRI, true), wantParsed.Format(nixhash.SRI, true))
	}
	return nil
}

func builtinFetchGit(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	params, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if params.Kind != VKAttrs {
		return nil, evalErr(pos, "fetchGit expects attribute set")
	}
	rawURL, err := getAttrString(ev, params, "url")
	if err != nil {
		return nil, err
	}
	rev, err := getAttrString(ev, params, "rev")
	if err != nil {
		return nil, err
	}
	name, _ := getAttrString(ev, params, "name")
	if name == "" {
		name = "source"
	}
	dir, cleanup, err := gitExportTree(rawURL, rev)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return ev.materializeTreeSource(dir, name)
}

func builtinFetchTree(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := ev.requireExperimental(pos, "fetch-tree"); err != nil {
		return nil, err
	}
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	params, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if params.Kind != VKAttrs {
		if ev.xp == nil || !ev.xp["flakes"] {
			return nil, evalErr(pos, "passing a string argument to 'fetchTree' requires the 'flakes' experimental feature")
		}
		raw, err := ev.forceString(params)
		if err != nil {
			return nil, err
		}
		return ev.fetchTreeURL(pos, raw)
	}
	typ, err := getAttrString(ev, params, "type")
	if err != nil {
		return nil, evalErr(pos, "attribute 'type' is missing in call to 'fetchTree'")
	}
	switch typ {
	case "git":
		rev, err := getAttrString(ev, params, "rev")
		if err != nil {
			return nil, err
		}
		rawURL, err := getAttrString(ev, params, "url")
		if err != nil {
			return nil, err
		}
		shallow := true
		if b, ok, err := getAttrBool(ev, params, "shallow"); err != nil {
			return nil, err
		} else if ok {
			shallow = b
		}
		submodules := false
		if b, ok, err := getAttrBool(ev, params, "submodules"); err != nil {
			return nil, err
		} else if ok {
			submodules = b
		}
		dir, cleanup, meta, err := gitExportTreeMeta(rawURL, rev, !shallow, submodules)
		if err != nil {
			return nil, err
		}
		defer cleanup()
		meta.submodules = &submodules
		return ev.treeFromDir(pos, dir, "source", meta, false)
	case "path":
		p, err := getAttrString(ev, params, "path")
		if err != nil {
			return nil, err
		}
		if (strings.HasPrefix(p, "./") || strings.HasPrefix(p, "../")) && ev.curFile != "" {
			p = filepath.Join(filepath.Dir(ev.curFile), p)
		}
		return ev.treeFromDir(pos, p, "source", treeMeta{}, true)
	case "file":
		rawURL, err := getAttrString(ev, params, "url")
		if err != nil {
			return nil, err
		}
		return ev.fetchTreeFile(rawURL)
	case "tarball":
		rawURL, err := getAttrString(ev, params, "url")
		if err != nil {
			return nil, err
		}
		return ev.fetchTreeTarball(rawURL, true)
	case "github":
		owner, err := getAttrString(ev, params, "owner")
		if err != nil {
			return nil, err
		}
		repo, err := getAttrString(ev, params, "repo")
		if err != nil {
			return nil, err
		}
		return ev.fetchTreeGitHub(owner, repo, fetchTreeRevOrRef(ev, params))
	case "gitlab":
		owner, err := getAttrString(ev, params, "owner")
		if err != nil {
			return nil, err
		}
		repo, err := getAttrString(ev, params, "repo")
		if err != nil {
			return nil, err
		}
		return ev.fetchTreeGitLab(owner, repo, fetchTreeRevOrRef(ev, params))
	case "sourcehut":
		owner, err := getAttrString(ev, params, "owner")
		if err != nil {
			return nil, err
		}
		repo, err := getAttrString(ev, params, "repo")
		if err != nil {
			return nil, err
		}
		return ev.fetchTreeSourceHut(owner, repo, fetchTreeRevOrRef(ev, params))
	case "indirect":
		id, err := getAttrString(ev, params, "id")
		if err != nil {
			return nil, err
		}
		in := flakeInput{attrs: map[string]string{"type": "indirect", "id": id}}
		if ref, err := getAttrString(ev, params, "ref"); err == nil && ref != "" {
			in.attrs["ref"] = ref
		}
		if rev, err := getAttrString(ev, params, "rev"); err == nil && rev != "" {
			in.attrs["rev"] = rev
		}
		resolved, err := lookupFlakeInput(in)
		if err != nil {
			return nil, evalErr(pos, "%s", err.Error())
		}
		return ev.fetchResolvedTree(pos, resolved)
	default:
		// Nix 2.24 prints the input attrs. A single type attribute is the common case.
		return nil, evalErr(pos, "cannot show unsupported input '{\"type\":%q}'", typ)
	}
}

// sourcehutRoot and gitlabAPI are the hosts fetchTree uses. Tests point
// them at a local server.
var (
	sourcehutRoot = "https://git.sr.ht"
	gitlabAPI     = "https://gitlab.com/api/v4"
)

func downloadChecked(rawURL string) ([]byte, error) {
	return downloadAuthorized(rawURL, "")
}

// downloadAuthorized sends auth, if there is any, as the Authorization header.
func downloadAuthorized(rawURL, auth string) ([]byte, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	if u, err := url.Parse(rawURL); err == nil && strings.HasSuffix(u.Hostname(), "sr.ht") {
		// The default HTTP/2 transport has stalled in the TLS handshake
		// against git.sr.ht and never surfaced the 404 Nix reports. Forcing
		// HTTP/1.1 gets that status from the same host.
		client = srhtClient()
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("unable to download '%s': %s", rawURL, err.Error())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unable to download '%s': HTTP error %d\n\nresponse body:\n\n%s", rawURL, resp.StatusCode, body)
	}
	return body, nil
}

func srhtClient() *http.Client {
	tr := &http.Transport{
		ForceAttemptHTTP2: false,
		TLSClientConfig:   &tls.Config{NextProtos: []string{"http/1.1"}},
		TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{},
	}
	return &http.Client{Timeout: 60 * time.Second, Transport: tr}
}

func (ev *Evaluator) fetchTreeURL(pos parser.Pos, raw string) (*Value, error) {
	switch {
	case strings.HasPrefix(raw, "github:"):
		parts := strings.Split(strings.TrimPrefix(raw, "github:"), "/")
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			return nil, evalErr(pos, "URL '%s' is invalid", raw)
		}
		rev := ""
		if len(parts) >= 3 {
			rev = parts[2]
		}
		return ev.fetchTreeGitHub(parts[0], parts[1], rev)
	case strings.HasPrefix(raw, "gitlab:"):
		parsed, err := parseGitArchiveRef("gitlab", strings.TrimPrefix(raw, "gitlab:"), raw)
		if err != nil {
			return nil, evalErr(pos, "%s", err.Error())
		}
		return ev.fetchTreeGitLab(parsed.Owner, parsed.Repo, firstNonEmpty(parsed.Rev, parsed.Ref))
	case strings.HasPrefix(raw, "sourcehut:"):
		parsed, err := parseGitArchiveRef("sourcehut", strings.TrimPrefix(raw, "sourcehut:"), raw)
		if err != nil {
			return nil, evalErr(pos, "%s", err.Error())
		}
		return ev.fetchTreeSourceHut(parsed.Owner, parsed.Repo, firstNonEmpty(parsed.Rev, parsed.Ref))
	case strings.HasPrefix(raw, "git+http://"), strings.HasPrefix(raw, "git+https://"), strings.HasPrefix(raw, "git+ssh://"), strings.HasPrefix(raw, "git+file://"):
		parsed, err := parseFlakeRefString(raw)
		if err != nil {
			return nil, evalErr(pos, "%s", err.Error())
		}
		return ev.fetchTreeGit(parsed)
	case strings.HasPrefix(raw, "flake:"):
		parsed, err := parseFlakeRefString(raw)
		if err != nil {
			return nil, evalErr(pos, "%s", err.Error())
		}
		resolved, err := lookupFlakeInput(flakeInputFromRef(parsed))
		if err != nil {
			return nil, evalErr(pos, "%s", err.Error())
		}
		return ev.fetchResolvedTree(pos, resolved)
	default:
		return ev.fetchTreeTarball(raw, true)
	}
}

func (ev *Evaluator) fetchTreeFile(rawURL string) (*Value, error) {
	data, err := fetchURLBytes(rawURL)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp("", "goonix-file-*")
	if err != nil {
		return nil, err
	}
	name := tmp.Name()
	defer os.Remove(name)
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	// fetchTree re-ingests the downloaded file as a NAR ("source"), so the
	// outPath is the recursive path, not the flat download path.
	return ev.treeFromDir(parser.Pos{}, name, "source", treeMeta{}, false)
}

func archiveDownloadError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "Couldn't read a file:// file") {
		return fmt.Errorf("Failed to open archive (Source threw exception: error: %s)", err.Error())
	}
	return err
}

func (ev *Evaluator) fetchTreeTarball(rawURL string, strip bool) (*Value, error) {
	return ev.fetchTreeTarballRev(rawURL, strip, "")
}

func (ev *Evaluator) fetchTreeTarballRev(rawURL string, strip bool, rev string) (*Value, error) {
	data, err := fetchURLBytes(rawURL)
	if err != nil {
		return nil, archiveDownloadError(err)
	}
	tmp, err := os.MkdirTemp("", "goonix-tar-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	dest := filepath.Join(tmp, "unpacked")
	lm, err := unpackTarball(data, dest)
	if err != nil {
		return nil, fmt.Errorf("Failed to open archive (Unrecognized archive format)")
	}
	if strip {
		dest = stripSingleDir(dest)
	}
	meta := treeMeta{}
	if lm > 0 {
		meta.hasLast = true
		meta.lastModified = lm
	}
	if isGitRev(rev) {
		meta.rev = rev
	}
	return ev.treeFromDir(parser.Pos{}, dest, "source", meta, false)
}

func unpackTarballDir(rawURL string) (string, error) {
	data, err := fetchURLBytes(rawURL)
	if err != nil {
		return "", archiveDownloadError(err)
	}
	tmp, err := os.MkdirTemp("", "goonix-flake-tar-")
	if err != nil {
		return "", err
	}
	dest := filepath.Join(tmp, "unpacked")
	if _, err := unpackTarball(data, dest); err != nil {
		os.RemoveAll(tmp)
		return "", fmt.Errorf("Failed to open archive (Unrecognized archive format)")
	}
	return dest, nil
}

func stripSingleDir(dir string) string {
	ents, err := os.ReadDir(dir)
	if err != nil || len(ents) != 1 || !ents[0].IsDir() {
		return dir
	}
	return filepath.Join(dir, ents[0].Name())
}

// fetchTreeRevOrRef prefers an explicit rev, then a ref. The string form
// already does this. The attrset form has to as well, or ref="v1.0.0"
// silently fetches the default branch.
func fetchTreeRevOrRef(ev *Evaluator, params *Value) string {
	if rev, err := getAttrString(ev, params, "rev"); err == nil && rev != "" {
		return rev
	}
	if ref, err := getAttrString(ev, params, "ref"); err == nil {
		return ref
	}
	return ""
}

func (ev *Evaluator) fetchTreeGit(f flakeRef) (*Value, error) {
	rev := f.Rev
	if rev == "" {
		rev = f.Ref
	}
	sub := f.Submodules != nil && *f.Submodules
	dir, cleanup, meta, err := gitExportTreeMeta(f.URL, rev, false, sub)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	if f.Submodules != nil {
		meta.submodules = f.Submodules
	} else {
		off := false
		meta.submodules = &off
	}
	return ev.treeFromDir(parser.Pos{}, dir, "source", meta, false)
}

func (ev *Evaluator) fetchTreeGitHub(owner, repo, rev string) (*Value, error) {
	dir, cleanup, sha, lm, err := fetchGitHubTree(owner, repo, rev)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	meta := treeMeta{rev: sha}
	if lm > 0 {
		meta.hasLast = true
		meta.lastModified = lm
	}
	return ev.treeFromDir(parser.Pos{}, dir, "source", meta, false)
}

func fetchGitHubTree(owner, repo, rev string) (string, func(), string, int64, error) {
	sha := rev
	if len(sha) != 40 {
		auth, err := githubAuthorization()
		if err != nil {
			return "", nil, "", 0, err
		}
		body, err := downloadAuthorized(githubAPI+"/repos/"+owner+"/"+repo+"/commits/"+refOrHead(rev), auth)
		if err != nil {
			return "", nil, "", 0, err
		}
		var parsed struct {
			SHA string `json:"sha"`
		}
		if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.SHA) != 40 {
			return "", nil, "", 0, fmt.Errorf("unable to parse GitHub commit for %s/%s", owner, repo)
		}
		sha = parsed.SHA
	}
	data, err := fetchURLBytes("https://codeload.github.com/" + owner + "/" + repo + "/tar.gz/" + sha)
	if err != nil {
		return "", nil, "", 0, err
	}
	tmp, err := os.MkdirTemp("", "goonix-gh-")
	if err != nil {
		return "", nil, "", 0, err
	}
	dest := filepath.Join(tmp, "unpacked")
	lm, err := unpackTarball(data, dest)
	if err != nil {
		os.RemoveAll(tmp)
		return "", nil, "", 0, fmt.Errorf("Failed to open archive (Unrecognized archive format)")
	}
	return stripSingleDir(dest), func() { os.RemoveAll(tmp) }, sha, lm, nil
}

func (ev *Evaluator) fetchTreeGitLab(owner, repo, rev string) (*Value, error) {
	project := url.PathEscape(owner + "/" + repo)
	body, err := downloadChecked(gitlabAPI + "/projects/" + project + "/repository/commits?ref_name=" + url.QueryEscape(refOrHead(rev)))
	if err != nil {
		return nil, err
	}
	var commits []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &commits); err != nil || len(commits) == 0 || commits[0].ID == "" {
		return nil, fmt.Errorf("No commits returned by GitLab API -- does the git ref really exist?")
	}
	archive := gitlabAPI + "/projects/" + project + "/repository/archive.tar.gz?sha=" + commits[0].ID
	return ev.fetchTreeTarballRev(archive, true, commits[0].ID)
}

func (ev *Evaluator) fetchTreeSourceHut(owner, repo, rev string) (*Value, error) {
	base := sourcehutRoot + "/" + owner + "/" + repo
	sha := rev
	if !isGitRev(sha) {
		// Nix resolves HEAD and tags through the dumb git protocol, not
		// git.sr.ht/<owner>/<repo>/<rev>, which is always a 404.
		resolved, err := sourcehutResolveRef(base, refOrHead(rev))
		if err != nil {
			return nil, err
		}
		sha = resolved
	}
	return ev.fetchTreeTarballRev(base+"/archive/"+sha+".tar.gz", true, sha)
}

var lsRemoteLine = regexp.MustCompile(`^(ref: *)?(\S+)(?:\t+(.*))?$`)

func sourcehutResolveRef(base, ref string) (string, error) {
	pattern := "refs/(heads|tags)/" + ref
	if ref == "HEAD" {
		body, err := downloadChecked(base + "/HEAD")
		if err != nil {
			return "", err
		}
		line, _, _ := strings.Cut(string(body), "\n")
		_, target, _, ok := parseLsRemoteLine(strings.TrimRight(line, "\r"))
		if !ok {
			return "", fmt.Errorf("in '%s', couldn't resolve HEAD ref '%s'", base, ref)
		}
		pattern = target
	}
	re, err := regexp.Compile("^(?:" + pattern + ")$")
	if err != nil {
		return "", err
	}
	body, err := downloadChecked(base + "/info/refs")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		_, target, reference, ok := parseLsRemoteLine(strings.TrimRight(line, "\r"))
		if !ok || reference == "" {
			continue
		}
		if re.MatchString(reference) {
			return target, nil
		}
	}
	return "", fmt.Errorf("in '%s', couldn't find ref '%s'", base, ref)
}

func parseLsRemoteLine(line string) (symbolic bool, target, reference string, ok bool) {
	m := lsRemoteLine.FindStringSubmatch(line)
	if m == nil {
		return false, "", "", false
	}
	return m[1] != "", m[2], m[3], true
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func refOrHead(rev string) string {
	if rev == "" {
		return "HEAD"
	}
	return rev
}

func (ev *Evaluator) filterSourceToStore(pos parser.Pos, pred *Value, src, name string) (*Value, error) {
	tmp, err := os.MkdirTemp("", "goonix-filter-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	dest := filepath.Join(tmp, "out")
	if err := ev.copyFiltered(pos, pred, src, dest, true); err != nil {
		return nil, err
	}
	return ev.materializeTreeSource(dest, name)
}

func (ev *Evaluator) copyFiltered(pos parser.Pos, pred *Value, src, dest string, isRoot bool) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	typ := "unknown"
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		typ = "symlink"
	case info.IsDir():
		typ = "directory"
	case info.Mode().IsRegular():
		typ = "regular"
	}
	okV, err := ev.applyCall2(pred, Str(src, pos), Str(typ, pos), pos)
	if err != nil {
		return err
	}
	keep, err := ev.forceBool(ev, okV, nil)
	if err != nil {
		return err
	}
	if !keep && !isRoot {
		return nil
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		return os.Symlink(target, dest)
	}
	if info.IsDir() {
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, ent := range entries {
			if err := ev.copyFiltered(pos, pred, filepath.Join(src, ent.Name()), filepath.Join(dest, ent.Name()), false); err != nil {
				return err
			}
		}
		return nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dest, data, info.Mode().Perm())
}

func builtinFetchMercurial(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := arity(pos, args, 1); err != nil {
		return nil, err
	}
	params, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	if params.Kind != VKAttrs {
		return nil, evalErr(pos, "fetchMercurial expects attribute set")
	}
	rawURL, err := getAttrString(ev, params, "url")
	if err != nil {
		return nil, err
	}
	rev, _ := getAttrString(ev, params, "rev")
	name, _ := getAttrString(ev, params, "name")
	if name == "" {
		name = "source"
	}
	if _, err := exec.LookPath("hg"); err != nil {
		return nil, evalErr(pos, "fetchMercurial: hg not found on PATH")
	}
	tmp, err := os.MkdirTemp("", "goonix-hg-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	dest := filepath.Join(tmp, "src")
	cmd := exec.Command("hg", "clone", rawURL, dest)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("hg clone: %w\n%s", err, out)
	}
	if rev != "" {
		cmd := exec.Command("hg", "update", "-r", rev)
		cmd.Dir = dest
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("hg update: %w\n%s", err, out)
		}
	}
	return ev.materializeTreeSource(dest, name)
}
