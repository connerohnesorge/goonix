// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/nix-community/go-nix/pkg/nixhash"

	"github.com/connerohnesorge/goonix/fetch"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/place"
)

func (ev *Evaluator) materializeTreeSource(sourceDir, name string) (*Value, error) {
	cfg := store.Config{StoreDir: ev.Effects.StoreDir()}
	logical, err := cfg.StorePathForFilesystemPath(sourceDir, name)
	if err != nil {
		return nil, err
	}
	err = ev.addToStore(logical, func(phys string) error { return copyTree(cfg, sourceDir, phys, logical, name) })
	if err != nil {
		return nil, err
	}
	return StrWithContext(logical, []StringContextElem{{StorePath: logical}}, parser.Pos{}), nil
}

// copyTree copies a source to phys, which is where logical is on this machine.
// logical comes from an earlier read of the source, which can have changed.
func copyTree(cfg store.Config, sourceDir, phys, logical, name string) error {
	if err := place.Tree(sourceDir, phys); err != nil {
		return err
	}
	copied, err := cfg.StorePathForFilesystemPath(phys, name)
	if err == nil && copied != logical {
		err = fmt.Errorf("'%s' changed while it was being added to the store", sourceDir)
	}
	if err != nil {
		return errors.Join(err, place.Remove(phys))
	}
	return nil
}

func builtinFetchGit(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	params, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	var in fetch.Attrs
	if params.Kind == VKAttrs {
		if _, ok, err := attrValue(ev, params, "type"); err != nil {
			return nil, err
		} else if ok {
			return nil, evalErr(pos, "unexpected attribute 'type'")
		}
		if in, err = ev.fetchAttrs(pos, params); err != nil {
			return nil, err
		}
		in["type"] = "git"
		if raw, ok := in["url"].(string); ok {
			in["url"] = fetch.FixGitURL(raw)
		}
	} else {
		raw, err := ev.fetchString(pos, params)
		if err != nil {
			return nil, err
		}
		in = fetch.Attrs{"type": "git", "url": fetch.FixGitURL(raw)}
	}
	if _, ok := in["exportIgnore"]; !ok {
		if submodules, err := in.Bool("submodules"); err != nil {
			return nil, evalErr(pos, "%s", err)
		} else if !submodules {
			in["exportIgnore"] = true
		}
	}
	return ev.fetchTreeInput(pos, in, true)
}

func builtinFetchTree(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	if err := ev.requireExperimental(pos, "fetch-tree"); err != nil {
		return nil, err
	}
	params, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	var in fetch.Attrs
	if params.Kind == VKAttrs {
		if _, ok, err := attrValue(ev, params, "type"); err != nil {
			return nil, err
		} else if !ok {
			return nil, evalErr(pos, "attribute 'type' is missing in call to 'fetchTree'")
		}
		if in, err = ev.fetchAttrs(pos, params); err != nil {
			return nil, err
		}
		if _, ok := in["shallow"]; !ok && in["type"] == "git" {
			in["shallow"] = true
		}
		if _, ok := in["name"]; ok {
			return nil, evalErr(pos, "attribute 'name' isn’t supported in call to 'fetchTree'")
		}
	} else {
		raw, err := ev.fetchString(pos, params)
		if err != nil {
			return nil, err
		}
		if ev.xp == nil || !ev.xp["flakes"] {
			return nil, evalErr(pos, "passing a string argument to 'fetchTree' requires the 'flakes' experimental feature")
		}
		if in, err = fetch.URLAttrs(raw); err != nil {
			return nil, evalErr(pos, "%s", err)
		}
	}
	if in["type"] == "indirect" {
		if in, err = lookupIndirect(in); err != nil {
			return nil, evalErr(pos, "%s", err)
		}
	}
	return ev.fetchTreeInput(pos, in, false)
}

func builtinFetchMercurial(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	params, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	in := fetch.Attrs{"type": "hg", "name": "source"}
	raw := ""
	if params.Kind == VKAttrs {
		for _, name := range attrNames(ev, params) {
			v, _, err := attrValue(ev, params, name)
			if err != nil {
				return nil, err
			}
			switch name {
			case "url":
				if raw, err = ev.fetchString(pos, v); err != nil {
					return nil, err
				}
			case "rev":
				// Unlike in fetchGit, rev can be a branch or a tag too.
				s, err := ev.forceString(v, pos)
				if err != nil {
					return nil, err
				}
				if isGitRev(s) {
					in["rev"] = strings.ToLower(s)
				} else {
					in["ref"] = s
				}
			case "name":
				if in["name"], err = ev.forceString(v, pos); err != nil {
					return nil, err
				}
			default:
				return nil, evalErr(pos, "unsupported argument '%s' to 'fetchMercurial'", name) // stub-scan: exempt
			}
		}
		if raw == "" {
			return nil, evalErr(pos, "'url' argument required")
		}
	} else if raw, err = ev.fetchString(pos, params); err != nil {
		return nil, err
	}
	if !strings.Contains(raw, "://") {
		raw = "file://" + raw
	}
	in["url"] = raw
	tree, err := ev.fetchToStore(pos, in, false)
	if err != nil {
		return nil, err
	}
	out := Attrs(false)
	set := func(name string, v *Value) { out.Attrs.Binds[ev.Intern.Intern(name)] = &AttrBinding{Value: v} }
	set("outPath", tree.outPath(pos))
	if branch, ok := tree.attrs["ref"].(string); ok {
		set("branch", Str(branch, pos))
	}
	rev, _ := tree.attrs.Rev()
	if rev == "" {
		rev = emptyRev // a tree with changes
	}
	set("rev", Str(rev, pos))
	set("shortRev", Str(rev[:12], pos))
	if count, ok := tree.attrs["revCount"].(int64); ok {
		set("revCount", Int(count))
	}
	return out, nil
}

const emptyRev = "0000000000000000000000000000000000000000"

func builtinFetchurl(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return ev.fetchPinned(pos, args, "fetchurl", "")
}

func builtinFetchTarball(ev *Evaluator, pos parser.Pos, args []*Value) (*Value, error) {
	return ev.fetchPinned(pos, args, "fetchTarball", "source")
}

// fetchPinned is fetchurl and fetchTarball, which take a URL, or a set with
// url, name and sha256.
func (ev *Evaluator) fetchPinned(pos parser.Pos, args []*Value, who, name string) (*Value, error) {
	params, err := ev.forceValue(args[0])
	if err != nil {
		return nil, err
	}
	var raw, want string // want is the SHA-256 hash in base 16.
	how := "Please pass an attribute set with 'url' and 'name' attributes to '%s',  so that it can create a valid store path."
	if params.Kind == VKAttrs {
		how = "Please add a valid 'name' attribute to the argument for '%s', so that it can create a valid store path."
		hasURL := false
		for _, attr := range attrNames(ev, params) {
			v, _, err := attrValue(ev, params, attr)
			if err != nil {
				return nil, err
			}
			if attr != "url" && attr != "sha256" && attr != "name" {
				return nil, evalErr(pos, "unsupported argument '%s' to '%s'", attr, who) // stub-scan: exempt
			}
			s, err := ev.forceString(v, pos)
			if err != nil {
				return nil, err
			}
			switch attr {
			case "url":
				raw, hasURL = s, true
			case "sha256":
				if want, err = sha256Hex(s); err != nil {
					return nil, evalErr(pos, "%s", err)
				}
			case "name":
				name = s
				how = "Please change the value for the 'name' attribute passed to '%s', so that it can create a valid store path."
			}
		}
		if !hasURL {
			return nil, evalErr(pos, "'url' argument required")
		}
	} else if raw, err = ev.forceString(params, pos); err != nil {
		return nil, err
	}
	if who == "fetchTarball" {
		if channel, ok := strings.CutPrefix(raw, "channel:"); ok {
			raw = "https://nixos.org/channels/" + channel + "/nixexprs.tar.xz"
		}
	}
	if name == "" {
		name = path.Base(raw)
	}
	if err := store.CheckName(name); err != nil {
		return nil, evalErr(pos, "invalid store path name when fetching URL '%s': %s. %s", raw, err, fmt.Sprintf(how, who))
	}

	algo := "sha256"
	if who == "fetchTarball" {
		algo = "r:sha256"
	}
	if want != "" {
		p, err := store.FixedOutputPath(ev.storeConfig(), name, algo, want)
		if err != nil {
			return nil, err
		}
		if ev.inStore(p) {
			return StrWithContext(p, []StringContextElem{{StorePath: p}}, pos), nil
		}
	}

	var got string
	var file string
	if who == "fetchTarball" {
		in := fetch.Attrs{"type": "tarball", "url": raw}
		tree, err := fetch.Fetch(in)
		if err != nil {
			return nil, evalErr(pos, "%s", err)
		}
		defer tree.Close()
		file = tree.Path
		sri, err := narSRI(file)
		if err != nil {
			return nil, err
		}
		if got, err = sha256Hex(sri); err != nil {
			return nil, err
		}
	} else {
		tmp, err := os.MkdirTemp("", "goonix-url-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		if file, err = fetch.Download(raw, tmp); err != nil {
			return nil, evalErr(pos, "%s", err)
		}
		if got, err = fileSHA256(file); err != nil {
			return nil, err
		}
	}
	if want != "" && got != want {
		return nil, evalErr(pos, "hash mismatch in file downloaded from '%s':\n  specified: %s\n  got:       %s", raw, sha256Nix32(want), sha256Nix32(got))
	}
	logical, err := store.FixedOutputPath(ev.storeConfig(), name, algo, got)
	if err != nil {
		return nil, err
	}
	if err := ev.placeFetched(file, logical); err != nil {
		return nil, err
	}
	return StrWithContext(logical, []StringContextElem{{StorePath: logical}}, pos), nil
}

func (ev *Evaluator) placeFetched(file, logical string) error {
	return ev.addToStore(logical, func(phys string) error { return place.Tree(file, phys) })
}

func fileSHA256(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := f.WriteTo(h); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// sha256Hex is a SHA-256 hash in any of Nix's formats in base 16. As in Nix,
// an empty string is a hash that nothing has.
func sha256Hex(s string) (string, error) {
	if s == "" {
		return strings.Repeat("0", 64), nil
	}
	algo := nixhash.SHA256
	h, err := store.ParseHashAlgo(s, &algo)
	if err != nil {
		return "", fmt.Errorf("hash '%s' has wrong length for hash algorithm 'sha256'", s)
	}
	return h.Format(nixhash.Base16, false), nil
}

func sha256Nix32(base16 string) string {
	raw, err := hex.DecodeString(base16)
	if err != nil {
		return base16
	}
	h, err := nixhash.NewHash(nixhash.SHA256, raw)
	if err != nil {
		return base16
	}
	return h.Format(nixhash.NixBase32, true)
}

// verifyTreeHash compares the NAR hash of a tree with the one it should have.
func verifyTreeHash(treeDir, hash string) error {
	got, err := narSRI(treeDir)
	if err != nil {
		return err
	}
	want, err := store.ParseHash(hash)
	if err != nil {
		return err
	}
	if w := want.Format(nixhash.SRI, true); w != got {
		return fmt.Errorf("NAR hash mismatch in input, expected %s but got %s", w, got)
	}
	return nil
}

// fetchString is a string or path argument of a fetcher. A path is not copied
// to the store.
func (ev *Evaluator) fetchString(pos parser.Pos, v *Value) (string, error) {
	fv, err := ev.forceValue(v)
	if err != nil {
		return "", err
	}
	s, err := ev.coerceToString(fv, CoerceContext{Pos: pos})
	if err != nil {
		return "", err
	}
	return s.String, nil
}

// fetchAttrs are the attributes of the set that a fetcher got.
func (ev *Evaluator) fetchAttrs(pos parser.Pos, set *Value) (fetch.Attrs, error) {
	in := fetch.Attrs{}
	for _, name := range attrNames(ev, set) {
		v, _, err := attrValue(ev, set, name)
		if err != nil {
			return nil, err
		}
		if v, err = ev.forceValue(v); err != nil {
			return nil, err
		}
		switch v.Kind {
		case VKString, VKPath:
			if in[name], err = ev.fetchString(pos, v); err != nil {
				return nil, err
			}
		case VKBool:
			in[name] = v.Bool
		case VKInt:
			in[name] = v.Int
		default:
			return nil, evalErr(pos, "fetchTree argument '%s' is %s while a string, Boolean or integer is expected", name, nixShowType(v))
		}
	}
	return in, nil
}

func (in flakeInput) fetchAttrs() fetch.Attrs {
	out := fetch.Attrs{}
	for k, v := range in.attrs {
		out[k] = v
	}
	return out
}

func flakeInputFromAttrs(in fetch.Attrs) flakeInput {
	out := flakeInput{attrs: map[string]string{}}
	for k, v := range in {
		if s, ok := v.(string); ok {
			out.attrs[k] = s
		}
	}
	return out
}

// lookupIndirect is the input that the registries have for an indirect one.
func lookupIndirect(in fetch.Attrs) (fetch.Attrs, error) {
	if err := checkNames("indirect", []string{"id", "ref", "rev", "narHash"}, "id")(in); err != nil {
		return nil, err
	}
	if err := fetch.CheckFlakeID(in["id"].(string)); err != nil {
		return nil, err
	}
	if _, _, err := in.Str("ref"); err != nil {
		return nil, err
	}
	if _, err := in.Rev(); err != nil {
		return nil, err
	}
	resolved, err := lookupFlakeInput(flakeInputFromAttrs(in))
	return resolved.fetchAttrs(), err
}

// fetchedTree is an input in the store.
type fetchedTree struct {
	path string
	// dir is where the files are.
	dir     string
	narHash string
	attrs   fetch.Attrs
}

func (t *fetchedTree) outPath(pos parser.Pos) *Value {
	return StrWithContext(t.path, []StringContextElem{{StorePath: t.path}}, pos)
}

// archiveAttrs are the attributes of the inputs from GitHub, GitLab and
// SourceHut.
var archiveAttrs = []string{"owner", "repo", "ref", "rev", "narHash", "lastModified", "host", "treeHash"}

// inputKind is how to handle one type of input.
type inputKind struct {
	check func(fetch.Attrs) error
	get   func(fetch.Attrs) (*fetch.Tree, error)
	show  func(fetch.Attrs) string
}

func (ev *Evaluator) inputKind(in fetch.Attrs) inputKind {
	typ, _ := in["type"].(string)
	show := func(in fetch.Attrs) string { return flakeInputFromAttrs(in).toString() }
	forge := func(get func(fetch.Attrs) (*fetch.Tree, error)) inputKind {
		return inputKind{checkNames(typ, archiveAttrs, "owner", "repo"), get, show}
	}
	switch typ {
	case "path":
		return inputKind{checkNames(typ, []string{"path", "rev", "revCount", "lastModified", "narHash"}, "path"), fetchPath, fetch.PathURL}
	case "github":
		return forge(fetchGitHub)
	case "gitlab":
		return forge(fetchGitLab)
	case "sourcehut":
		return forge(fetchSourceHut)
	default:
		return inputKind{fetch.Check, fetch.Fetch, fetch.URL}
	}
}

// checkNames checks that an input has the string attributes in need, and none
// that is not in allowed.
func checkNames(typ string, allowed []string, need ...string) func(fetch.Attrs) error {
	return func(in fetch.Attrs) error {
		if err := fetch.CheckNames(in, typ, allowed); err != nil {
			return err
		}
		for _, name := range need {
			if _, err := in.NeedStr(name); err != nil {
				return err
			}
		}
		return nil
	}
}

// fetchToStore fetches an input, compares it with what is known about it and
// adds it to the store. With keep, the files are there afterwards even if
// evaluation must not write to the store.
func (ev *Evaluator) fetchToStore(pos parser.Pos, in fetch.Attrs, keep bool) (*fetchedTree, error) {
	kind := ev.inputKind(in)
	if err := kind.check(in); err != nil {
		return nil, evalErr(pos, "%s", err)
	}
	narHash, err := in.NarHash()
	if err != nil {
		return nil, evalErr(pos, "%s", err)
	}
	if narHash != "" {
		// Whoever knows the hash needs no download of what is there.
		base16, err := sha256Hex(narHash)
		if err != nil {
			return nil, err
		}
		p, err := store.FixedOutputPath(ev.storeConfig(), in.Name(), "r:sha256", base16)
		if err != nil {
			return nil, evalErr(pos, "%s", err)
		}
		if ev.inStore(p) {
			return &fetchedTree{path: p, dir: p, narHash: narHash, attrs: in}, nil
		}
	}
	if err := store.CheckName(in.Name()); err != nil {
		return nil, evalErr(pos, "%s", err)
	}
	tree, err := kind.get(in)
	if err != nil {
		return nil, evalErr(pos, "%s", err)
	}
	defer tree.Close()
	if narHash, err = narSRI(tree.Path); err != nil {
		return nil, err
	}
	tree.Attrs["narHash"] = narHash
	if err := fetch.CheckLocks(in, tree.Attrs, kind.show); err != nil {
		return nil, evalErr(pos, "%s", err)
	}
	base16, err := sha256Hex(narHash)
	if err != nil {
		return nil, err
	}
	p, err := store.FixedOutputPath(ev.storeConfig(), in.Name(), "r:sha256", base16)
	if err != nil {
		return nil, err
	}
	if err := ev.placeFetched(tree.Path, p); err != nil {
		return nil, err
	}
	out := &fetchedTree{path: p, dir: p, narHash: narHash, attrs: tree.Attrs}
	if keep && !ev.inStore(p) {
		if out.dir, err = tree.Keep(path.Base(p)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// fetchTreeInput is the result of fetchTree and fetchGit for an input. With
// emptyRev, which is for fetchGit, a tree without a commit has rev 000...
func (ev *Evaluator) fetchTreeInput(pos parser.Pos, in fetch.Attrs, withEmptyRev bool) (*Value, error) {
	tree, err := ev.fetchToStore(pos, in, false)
	if err != nil {
		return nil, err
	}
	return ev.treeAttrs(pos, tree, withEmptyRev)
}

// treeAttrs are the attributes of a tree that expressions see.
func (ev *Evaluator) treeAttrs(pos parser.Pos, tree *fetchedTree, withEmptyRev bool) (*Value, error) {
	out := Attrs(false)
	set := func(name string, v *Value) { out.Attrs.Binds[ev.Intern.Intern(name)] = &AttrBinding{Value: v} }
	set("outPath", tree.outPath(pos))
	set("narHash", Str(tree.narHash, pos))
	if tree.attrs["type"] == "git" {
		submodules, _ := tree.attrs.Bool("submodules")
		set("submodules", Bool(submodules))
	}
	rev, err := tree.attrs.Rev()
	if err != nil {
		return nil, evalErr(pos, "%s", err)
	}
	if rev == "" && withEmptyRev {
		rev = emptyRev
	}
	if rev != "" {
		set("rev", Str(rev, pos))
		set("shortRev", Str(rev[:min(7, len(rev))], pos))
	}
	count, ok := tree.attrs["revCount"].(int64)
	if ok || withEmptyRev {
		set("revCount", Int(count))
	}
	if dirty, ok := tree.attrs["dirtyRev"].(string); ok {
		set("dirtyRev", Str(dirty, pos))
		short, _ := tree.attrs["dirtyShortRev"].(string)
		set("dirtyShortRev", Str(short, pos))
	}
	if t, ok := tree.attrs["lastModified"].(int64); ok {
		set("lastModified", Int(t))
		set("lastModifiedDate", Str(time.Unix(t, 0).UTC().Format("20060102150405"), pos))
	}
	return out, nil
}

// fetchPath is an input of the type path, which is in place already.
func fetchPath(in fetch.Attrs) (*fetch.Tree, error) {
	p := in["path"].(string)
	if !filepath.IsAbs(filepath.FromSlash(p)) {
		return nil, fmt.Errorf("cannot fetch input '%s' because it uses a relative path", fetch.PathURL(in))
	}
	newest, err := treeMaxMtime(p)
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("path '%s' does not exist", p)
	}
	if err != nil {
		return nil, err
	}
	out := fetch.Attrs{}
	for k, v := range in {
		out[k] = v
	}
	out["lastModified"] = newest
	return &fetch.Tree{Path: p, Attrs: out}, nil
}

func treeMaxMtime(root string) (int64, error) {
	var newest int64
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		newest = max(newest, info.ModTime().Unix())
		return nil
	})
	return newest, err
}

// getAttrString gives the text of a string without its context, which these functions ignore.
func getAttrString(ev *Evaluator, set *Value, name string) (string, error) {
	v, err := ev.getAttr(set, name, parser.Pos{})
	if err != nil {
		return "", err
	}
	if v, err = ev.forceStringValue(v, parser.Pos{}); err != nil {
		return "", err
	}
	return v.String, nil
}

func getAttrBool(ev *Evaluator, set *Value, name string) (value, ok bool, err error) {
	b := set.Attrs.Binds[ev.Intern.Intern(name)]
	if b == nil {
		return false, false, nil
	}
	value, err = ev.forceBool(b.unforced(), parser.Pos{})
	return value, true, err
}
