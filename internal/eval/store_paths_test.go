// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/place"
)

// The hashes of an empty file, in each form that Nix prints.
var emptyHashes = []struct{ algo, form, hash string }{
	{"md5", "base16", "d41d8cd98f00b204e9800998ecf8427e"},
	{"md5", "nix32", "3y8bwfr609h3lh9ch0izcqq7fl"},
	{"md5", "base64", "1B2M2Y8AsgTpgAmY7PhCfg=="},
	{"md5", "sri", "md5-1B2M2Y8AsgTpgAmY7PhCfg=="},
	{"sha1", "base16", "da39a3ee5e6b4b0d3255bfef95601890afd80709"},
	{"sha1", "nix32", "143xibwh31h9bvxzalr0sjvbbvpa6ffs"},
	{"sha1", "base64", "2jmj7l5rSw0yVb/vlWAYkK/YBwk="},
	{"sha1", "sri", "sha1-2jmj7l5rSw0yVb/vlWAYkK/YBwk="},
	{"sha256", "base16", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	{"sha256", "nix32", "0mdqa9w1p6cmli6976v4wi0sw9r4p5prkj7lzfd1877wk11c9c73"},
	{"sha256", "base64", "47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="},
	{"sha256", "sri", "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="},
	{"sha512", "base16", "cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e"},
	{"sha512", "nix32", "0zdl9zrg8r3i9c1g90lgg9ip5ijzv3yhz91i0zzn3r8ap9ws784gkp9dk9j3aglhgf1amqb0pj21mh7h1nxcl18akqvvf7ggqsy30yg"},
	{"sha512", "base64", "z4PhNX7vuL3xVChQ1m2AB9Yg5AULVxXcg/SpIdNs6c5H0NE8XYXysP+DGNKHfuwvY7kxvUdBeoGlODJ6+SfaPg=="},
	{"sha512", "sri", "sha512-z4PhNX7vuL3xVChQ1m2AB9Yg5AULVxXcg/SpIdNs6c5H0NE8XYXysP+DGNKHfuwvY7kxvUdBeoGlODJ6+SfaPg=="},
}

// TestSourcePathsMatchNix compares store paths of every type with Nix 2.24.9:
// texts with references, sources, and derivations with one and more outputs,
// with a fixed output, and with inputs of all these kinds.
func TestSourcePathsMatchNix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixtures have symbolic links and executable files")
	}
	root := realTempDir(t)
	write := func(name, body string, mode os.FileMode) {
		t.Helper()
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("file", "contents\n", 0o644)
	write("run.sh", "#!/bin/sh\n", 0o755)
	write("empty", "", 0o644)
	write("dir/a", "a\n", 0o644)
	write("dir/b.c", "b\n", 0o600)
	write("dir/sub/run", "#!/bin/sh\n", 0o755)
	write("dir/sub/deep/z", "z\n", 0o644)
	write("name+with-every_kind=of.char?acter", "x", 0o644)
	write("x.drv", "x", 0o644)
	for name, target := range map[string]string{"dir/link": "sub/run", "to-dir": "dir", "to-link": filepath.Join(root, "dir/link"), "to-nothing": "nowhere/x", "loop": "loop"} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "links"), 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range 41 {
		target := "../file"
		if i < 40 {
			target = fmt.Sprint(i + 1)
		}
		if err := os.Symlink(target, filepath.Join(root, "links", fmt.Sprint(i))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "nothing"), 0o755); err != nil {
		t.Fatal(err)
	}

	var cases []fetchCase
	add := func(name, expr string) { cases = append(cases, fetchCase{name, expr}) }

	// Texts.
	for i, text := range []string{`""`, `"x"`, `"a longer text\n"`, `"ünïcode"`} {
		add(fmt.Sprint("toFile ", i), `builtins.toFile "t" `+text)
	}
	add("toFile name", `builtins.toFile "a-name.with+chars" "x"`)
	for _, n := range []int{1, 2, 3, 10} {
		add(fmt.Sprintf("toFile with %d references", n),
			fmt.Sprintf(`builtins.toFile "t" (toString (builtins.genList (i: builtins.toFile "r${toString i}" (toString i)) %d))`, n))
	}
	add("toFile reference twice", `let r = builtins.toFile "r" "r"; in builtins.toFile "t" "${r} ${r}"`)
	add("toFile chain", `let r = builtins.toFile "r" "r"; s = builtins.toFile "s" r; in builtins.toFile "t" "${s} ${r}"`)
	add("toFile refers to a source", `builtins.toFile "t" "${@ROOT@/dir}"`)
	add("toFile refers to a derivation", `builtins.toFile "t" "${derivation { name = "d"; system = "x"; builder = "b"; }}"`)

	// Sources.
	for _, name := range []string{"file", "run.sh", "empty", "dir", "dir/link", "dir/sub", "nothing", "dir/b.c"} {
		add("source "+name, `"${@ROOT@/`+name+`}"`)
	}
	add("path no path", `builtins.path { name = "x"; }`)
	add("path no set", `builtins.path @ROOT@/dir`)
	add("source with every kind of character", `"${@ROOT@ + "/name+with-every_kind=of.char?acter"}"`)
	for name, args := range map[string]string{
		"name": `name = "other";`, "not recursive": `recursive = false;`, "not recursive executable": `recursive = false; path = @ROOT@/run.sh;`,
		"recursive file": `path = @ROOT@/run.sh;`, "filter all": `path = @ROOT@/dir; filter = p: t: true;`, "filter none": `path = @ROOT@/dir; filter = p: t: false;`,
		"filter by type": `path = @ROOT@/dir; filter = p: t: t != "symlink";`, "filter by name": `path = @ROOT@/dir; filter = p: t: baseNameOf p != "deep";`,
		"filter prints":         `path = @ROOT@/dir; filter = p: t: builtins.elem t [ "regular" "directory" ];`,
		"known hash":            `sha256 = "0mdqa9w1p6cmli6976v4wi0sw9r4p5prkj7lzfd1877wk11c9c73"; path = @ROOT@/empty; recursive = false;`,
		"wrong hash":            `sha256 = "0mdqa9w1p6cmli6976v4wi0sw9r4p5prkj7lzfd1877wk11c9c73";`,
		"wrong hash and filter": `sha256 = "0mdqa9w1p6cmli6976v4wi0sw9r4p5prkj7lzfd1877wk11c9c73"; path = @ROOT@/dir; filter = p: t: true;`,
		"known hash of a tree":  `sha256 = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="; path = @ROOT@/dir;`,
		"bad hash":              `sha256 = "zzz";`, "empty hash": `sha256 = "";`, "hash with another algorithm": `sha256 = "sha1-2jmj7l5rSw0yVb/vlWAYkK/YBwk=";`,
		"relative string": `path = "dir";`, "set with outPath": `path = { outPath = "@ROOT@/dir"; };`, "set with __toString": `path = { __toString = s: @ROOT@/dir; };`,
		"number": `path = 1;`, "name is not a string": `name = 1;`, "filter is not a function": `filter = 1;`, "recursive is not a boolean": `recursive = 1;`,
		"directory, not recursive": `path = @ROOT@/dir; recursive = false;`, "link, not recursive": `path = @ROOT@/dir/link; recursive = false;`,
		"empty name": `name = "";`, "name with a dot": `name = ".x";`, "name ..": `name = "..";`,
		"string": `path = "@ROOT@/dir";`, "bad name": `name = "a/b";`, "missing": `path = @ROOT@/none;`, "unknown attribute": `x = 1;`,
	} {
		if !strings.Contains(args, "path =") {
			args += ` path = @ROOT@/file;`
		}
		add("path "+name, `builtins.path { `+args+` }`)
	}
	add("filterSource all", `builtins.filterSource (p: t: true) @ROOT@/dir`)
	add("filterSource some", `builtins.filterSource (p: t: t == "directory" || baseNameOf p == "a") @ROOT@/dir`)
	add("filterSource string", `builtins.filterSource (p: t: true) "@ROOT@/dir"`)
	add("filterSource no function", `builtins.filterSource 1 @ROOT@/dir`)
	add("filterSource file", `builtins.filterSource (p: t: true) @ROOT@/run.sh`)
	add("path plus a store path", `let d = "${@ROOT@/dir}"; in "${/. + d}"`)
	add("source missing", `"${@ROOT@/none}"`)
	add("source through a link", `"${@ROOT@/to-dir/sub}"`)
	add("source link to a link", `"${@ROOT@/to-link}"`)
	add("source link to nothing", `"${@ROOT@/to-nothing}"`)
	add("source link to itself", `"${@ROOT@/loop}"`)
	add("source named .drv", `"${@ROOT@/x.drv}"`)
	add("source below a file", `"${@ROOT@/file/x}"`)
	add("path below a file", `builtins.path { path = @ROOT@/file/x; }`)
	for _, n := range []int{40, 0} { // the last link
		add(fmt.Sprintf("source through %d links", 41-n), fmt.Sprintf(`"${@ROOT@/links/%d}"`, n))
	}
	add("source in JSON", `builtins.toJSON @ROOT@/dir/link`)
	add("source context", `builtins.toJSON (builtins.getContext "${@ROOT@/dir}")`)
	add("path without copy", `builtins.toJSON (builtins.hasContext (toString (/. + (builtins.unsafeDiscardStringContext "${@ROOT@/dir}"))))`)
	// The argument of the filter shows which path it sees, and in what order.
	seen := `builtins.path { path = %s; filter = p: t: if baseNameOf p == "z" || baseNameOf p == "file" then throw "${p} ${t}" else true; }`
	add("filter argument", fmt.Sprintf(seen, "@ROOT@/dir"))
	add("filter argument through a link", fmt.Sprintf(seen, "@ROOT@/to-dir"))
	add("filter is not asked about the source", fmt.Sprintf(seen, "@ROOT@/file"))

	// Derivations. all shows the paths of every output.
	drv := func(name, attrs string) {
		add(name, `let base = { system = "x86_64-linux"; builder = "/bin/sh"; };
			fod = derivation (base // { name = "fod"; outputHash = "da39a3ee5e6b4b0d3255bfef95601890afd80709"; outputHashAlgo = "sha1"; });
			rfod = derivation (base // { name = "rfod"; outputHashMode = "recursive"; outputHash = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="; });
			multi = derivation (base // { name = "multi"; outputs = [ "out" "dev" "lib" ]; dep = fod; });
			chain = derivation (base // { name = "chain"; outputs = [ "bin" "out" ]; inherit (multi) dev lib; });
			d = derivation (base // { name = "d"; } // `+attrs+`);
			in builtins.toJSON ({ drv = d.drvPath; } // builtins.listToAttrs (map (o: { name = o; value = d.${o}.outPath; }) (d.outputs or [ "out" ])))`)
	}
	for name, attrs := range map[string]string{
		"plain": `{ }`, "name": `{ name = "a-1.2+b"; }`, "args": `{ args = [ "-c" "echo \"x\ty\n\\" ]; }`,
		"environment": `{ a = 1; b = true; c = false; d = null; e = [ 1 "x" [ 2 ] ]; f = "ü"; }`,
		"two outputs": `{ outputs = [ "out" "dev" ]; }`, "three outputs": `{ outputs = [ "out" "a" "b" ]; }`,
		"first output is not out": `{ outputs = [ "dev" "out" ]; }`, "no output out": `{ outputs = [ "bin" "dev" ]; }`,
		"one output, not out": `{ outputs = [ "lib" ]; }`, "outputs not in order": `{ outputs = [ "z" "out" "a" ]; }`,
		"text input": `{ x = builtins.toFile "t" "t"; }`, "source input": `{ x = @ROOT@/dir; }`, "builder from a source": `{ builder = @ROOT@/run.sh; }`,
		"input with a fixed output": `{ x = fod; }`, "input with a recursive fixed output": `{ x = rfod; }`, "both fixed outputs": `{ x = [ fod rfod ]; }`,
		"input with three outputs": `{ x = multi; }`, "other output of an input": `{ x = multi.dev; }`, "all outputs of an input": `{ x = multi.all; }`,
		"chain": `{ x = chain; }`, "chain, two outputs": `{ outputs = [ "out" "doc" ]; x = chain; y = chain.out; z = multi.lib; }`,
		"diamond": `{ x = multi; y = chain; z = fod; }`, "fixed output with inputs": `{ x = chain; outputHash = "sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="; }`,
		"input drvPath, no use": `{ x = builtins.unsafeDiscardOutputDependency multi.drvPath; }`,
		"other system":          `{ system = "aarch64-darwin"; }`,
		"structured":            `{ __structuredAttrs = true; outputs = [ "out" "dev" ]; x = multi.dev; y.z = [ 1 null ]; }`,
	} {
		drv("derivation "+name, attrs)
	}
	for _, h := range emptyHashes {
		for _, mode := range []string{"flat", "recursive"} {
			drv(fmt.Sprintf("fixed %s %s %s", h.algo, h.form, mode), fmt.Sprintf(`{ outputHash = "%s"; outputHashAlgo = "%s"; outputHashMode = "%s"; }`, h.hash, h.algo, mode))
		}
	}

	for _, a := range []string{"__impure", "__contentAddressed"} {
		for _, v := range []string{"true", "false", "1"} {
			drv("derivation "+a+" "+v, "{ "+a+" = "+v+"; }")
			drv("structured derivation "+a+" "+v, "{ __structuredAttrs = true; "+a+" = "+v+"; }")
		}
	}

	// <nix/fetchurl.nix>.
	fetchurl := func(name, attrs string) {
		add("fetchurl.nix "+name, `let d = import <nix/fetchurl.nix> { `+attrs+` }; in builtins.toJSON { drv = d.drvPath; out = d.outPath; inherit (d) name; }`)
	}
	for _, h := range emptyHashes {
		if h.form == "base64" {
			continue
		}
		attrs := `url = "http://example.org/a.tar.xz"; ` + h.algo + ` = "` + h.hash + `";`
		if h.form == "sri" {
			attrs = `url = "http://example.org/a.tar.xz"; hash = "` + h.hash + `";`
		}
		fetchurl(h.algo+" "+h.form, attrs)
		if h.form == "sri" {
			fetchurl(h.algo+" executable", attrs+` executable = true;`)
			fetchurl(h.algo+" unpack", attrs+` unpack = true;`)
		}
	}
	fetchurl("name", `url = "http://example.org/a"; name = "b"; sha256 = "0mdqa9w1p6cmli6976v4wi0sw9r4p5prkj7lzfd1877wk11c9c73";`)
	fetchurl("outputHash", `url = "http://example.org/a"; outputHashAlgo = "sha256"; outputHash = "0mdqa9w1p6cmli6976v4wi0sw9r4p5prkj7lzfd1877wk11c9c73";`)
	fetchurl("impure", `url = "http://example.org/a"; impure = true;`)

	runNixCases(t, "store/paths.json", map[string]string{"@ROOT@": root}, cases)
	golden, err := os.ReadFile(filepath.Join("..", "..", "testdata", "store", "paths.json"))
	if err != nil {
		t.Fatal(err)
	}
	var results map[string]struct{ Value string }
	if err := json.Unmarshal(golden, &results); err != nil {
		t.Fatal(err)
	}
	paths := 0
	for _, r := range results {
		if strings.Contains(r.Value, "/nix/store/") {
			paths++
		}
	}
	if paths < 100 {
		t.Errorf("%d cases have a store path, want at least 100", paths)
	}
}

// TestSourceInsideTheStore uses files that are already in the store. Nix copies
// them again, under a name that holds the hash of the first copy. goonix finds
// them in a store with another root too.
func TestSourceInsideTheStore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixture has symbolic links")
	}
	dir := filepath.Join(realTempDir(t), "goonix-inside-store")
	if err := os.MkdirAll(filepath.Join(dir, "sub", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"file": "f", "sub/run": "r", "sub/deep/z": "z"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, target := range map[string]string{"link": "sub/run", "to-dir": "sub", "sub/up": "../file"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := store.Config{}.StorePathForFilesystemPath(dir, filepath.Base(dir))
	if err != nil {
		t.Fatal(err)
	}
	var cases []fetchCase
	for name, expr := range map[string]string{
		"whole": `"${@S@}"`, "directory": `"${@S@/sub}"`, "file": `"${@S@/file}"`, "link": `"${@S@/link}"`,
		"through a link": `"${@S@/to-dir/deep}"`, "link upwards": `"${@S@/to-dir/up}"`, "missing": `"${@S@/none}"`,
		"JSON": `builtins.toJSON @S@/sub`, "path": `builtins.path { path = @S@/sub; name = "x"; }`,
		"flat":     `builtins.path { path = @S@/link; recursive = false; }`,
		"filter":   `builtins.path { path = @S@; filter = p: t: baseNameOf p != "deep"; }`,
		"argument": `builtins.filterSource (p: t: if baseNameOf p == "z" then throw "${p} ${t}" else true) @S@/to-dir`,
		"context":  `builtins.toJSON (builtins.getContext "${@S@/sub}")`, "no copy": `toString @S@/sub`,
		"no copy, context": `builtins.toJSON (builtins.hasContext (toString @S@/sub))`,
		"read":             `builtins.readFile @S@/sub/deep/z`, "list": `builtins.toJSON (builtins.readDir @S@/sub)`,
		"derivation":                  `(derivation { name = "d"; system = "x"; builder = "b"; src = @S@/sub; }).drvPath`,
		"known":                       `builtins.path { path = /none; name = "goonix-inside-store"; sha256 = "@H@"; }`,
		"known, filter":               `builtins.path { path = @S@; name = "goonix-inside-store"; sha256 = "@H@"; filter = throw "asked"; }`,
		"known, filter is a function": `builtins.path { path = @S@; name = "goonix-inside-store"; sha256 = "@H@"; filter = p: t: throw "asked"; }`,
		"known hash, other name":      `builtins.path { path = /none; name = "other"; sha256 = "@H@"; }`,
	} {
		cases = append(cases, fetchCase{name, expr})
	}
	hash, err := store.RecursivePathHash(dir)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := place.Tree(dir, filepath.Join(root, "store", filepath.Base(stored))); err != nil {
		t.Fatal(err)
	}
	defer func(old eval.Store) { testStore = old }(testStore)
	testStore = eval.Store{Root: root}
	names := map[string]string{"@S@": stored, "@H@": hash}
	t.Run("Nix", func(t *testing.T) {
		oracle.RequireNix224(t)
		out, err := exec.Command("nix-store", "--add", dir).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != stored {
			t.Fatalf("nix-store --add: %v\n%s\nwant %s", err, out, stored)
		}
		runNixCases(t, "store/inside.json", names, cases)
		if out, err := exec.Command("nix-store", "--delete", stored).CombinedOutput(); err != nil {
			t.Fatalf("nix-store --delete: %v\n%s", err, out)
		}
	})
	t.Run("only in another root", func(t *testing.T) {
		// Without Nix, and without the copy in its store.
		t.Setenv("PATH", "")
		t.Setenv("GOONIX_REQUIRE_NIX_224", "")
		old := *updateNix
		*updateNix = false
		defer func() { *updateNix = old }()
		runNixCases(t, "store/inside.json", names, cases)
	})
}

// realTempDir is t.TempDir without symbolic links, which it has on macOS.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
