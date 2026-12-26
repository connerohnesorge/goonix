// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
)

// TestStorePathsMatchNix evaluates every line of testdata/store-paths.nix where
// the store can be written, with goonix and with Nix. Each has a store of its
// own, which is empty at the start. A line can use what the lines before it
// have put there.
func TestStorePathsMatchNix(t *testing.T) {
	oracle.RequireNix224(t)
	t.Setenv("GOONIX_CHROOT_PHYS", "")
	dir := t.TempDir()
	for name, text := range map[string]string{
		"src/a":           "the text of a, in a test of goonix",
		"src/default.nix": `"imported in a test of goonix"`,
		"src/sub/b":       "b",
	} {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("sub/b", filepath.Join(dir, "src/l")); err != nil {
		t.Fatal(err)
	}
	defs := "let src = builtins.path { path = " + dir + `/src; name = "goonix-store-path-test"; };
		drv = name: attrs: derivation ({ name = "goonix-" + name; system = "s"; builder = "b"; } // attrs);
		in `
	nixStore, goStore := t.TempDir(), t.TempDir()
	t.Cleanup(func() { _ = exec.Command("chmod", "-R", "u+w", nixStore, goStore).Run() })

	f, err := os.Open("testdata/store-paths.nix")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	in := bufio.NewScanner(f)
	for in.Scan() {
		src := in.Text()
		if src == "" || strings.HasPrefix(src, "#") {
			continue
		}
		got := goonixResult(defs+src, eval.ChrootIOEffects{PhysRoot: goStore})
		if want := nixResult(defs+src, "--store", nixStore, "--read-write-mode"); got != want {
			t.Errorf("%s\ngoonix %s\nNix    %s", src, got, want)
		}
	}
	if err := in.Err(); err != nil {
		t.Fatal(err)
	}
}

// Nix imports a derivation file only from a store that is where it says, so
// here the two share one.
func TestImportDerivationMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	t.Setenv("GOONIX_CHROOT_PHYS", "")
	dir := t.TempDir()
	t.Cleanup(func() { _ = exec.Command("chmod", "-R", "u+w", dir).Run() })
	t.Setenv("NIX_STORE_DIR", dir+"/store")
	t.Setenv("NIX_STATE_DIR", dir+"/var")
	for _, src := range []string{
		`import (drv "d" { }).drvPath`,
		`builtins.scopedImport { a = 1; } (drv "d" { }).drvPath`,
		`import (drv "d" { outputs = [ "out" "dev" ]; }).drvPath`,
		`builtins.getContext (import (drv "d" { outputs = [ "out" "dev" ]; }).drvPath).dev.outPath`,
		`builtins.getContext (import (drv "d" { outputs = [ "out" "dev" ]; }).drvPath).drvPath`,
		`(drv "e" { a = import (drv "d" { }).drvPath; }).drvPath`,
		`(drv "e" { a = (import (drv "d" { }).drvPath).drvPath; }).drvPath`,
	} {
		src = `let drv = name: attrs: derivation ({ inherit name; system = "s"; builder = "b"; } // attrs); in ` + src
		want := nixResult(src, "--read-write-mode")
		if got := goonixResult(src, eval.IOEffects{Root: dir + "/store"}); got != want {
			t.Errorf("%s\ngoonix %s\nNix    %s", src, got, want)
		}
	}
}
