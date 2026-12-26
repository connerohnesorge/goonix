// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
)

// What was fetched can be read and imported when the store is not written, as in
// nix-instantiate --eval. The files have names of their own, so that the store of
// this machine does not have them, and goonix goes first.
func TestReadFetchedWithoutStoreMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	t.Setenv("GOONIX_CHROOT_PHYS", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"default.nix": "{ here = toString ./.; sub = import ./sub; dir = \"" + dir + "\"; }", "sub/default.nix": "builtins.readFile ../text", "text": dir,
	} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"tar", "-czf", filepath.Join(dir, "src.tgz"), "-C", dir, "src"},
		{"git", "init", "-q", src},
		{"git", "-C", src, "add", "."},
	} {
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	for _, fetch := range []string{"builtins.fetchGit DIR/src", `builtins.fetchTarball "file://DIR/src.tgz"`} {
		for _, use := range []string{
			"import (F)",
			`builtins.readDir "${F}/sub"`,
			`builtins.readFile ((F) + "/text")`,
			`map builtins.pathExists [ "${F}/text" "${F}/nope" ]`,
			`builtins.unsafeGetAttrPos "here" (import (F))`,
			`builtins.path { path = "${F}/sub"; name = "x"; }`,
			`import "${F}/nope.nix"`,
		} {
			src := strings.ReplaceAll(strings.ReplaceAll(use, "F", fetch), "DIR", dir)
			got := goonixResult(src, eval.ReadOnlyEffects{Effects: eval.PureEffects{}})
			if want := nixResult(src); got != want {
				t.Errorf("%s\n  nix    %s\n  goonix %s", src, want, got)
			}
		}
	}
	src2 := `builtins.readFile (builtins.fetchurl "file://` + src + `/text")`
	if got, want := goonixResult(src2, eval.ReadOnlyEffects{Effects: eval.PureEffects{}}), nixResult(src2); got != want {
		t.Errorf("%s\n  nix    %s\n  goonix %s", src2, want, got)
	}
}
