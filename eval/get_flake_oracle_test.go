// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package eval_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/parser"
)

const testFlake = `{
  outputs = { self }: {
    file = import ./value.nix;
    text = builtins.readFile ./text;
    here = toString ./.;
    again = self.file + 1;
    path = self.outPath;
    source = self.sourceInfo.outPath;
    attrs = builtins.attrNames self;
    info = { inherit (self) narHash lastModified; rev = self.rev or self.dirtyRev or "none"; };
  };
}
`

// TestGetFlakeMatchesNix compares flakes without inputs. All of their outputs
// are lazy, so the files must still be there after getFlake.
func TestGetFlakeMatchesNix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Nix does not run here")
	}
	oracle.RequireNix224(t)
	g := gitFixture{t: t, root: t.TempDir()}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var entries []archiveEntry
	for _, f := range [][2]string{
		{"flake.nix", testFlake}, {"value.nix", "41\n"}, {"text", "text\n"},
		{"sub/flake.nix", testFlake}, {"sub/value.nix", "1\n"}, {"sub/text", "sub\n"},
	} {
		name, body := f[0], f[1]
		g.write("repo/"+name, body)
		g.write("tree/"+name, body)
		entries = append(entries, archiveEntry{name: "src/" + name, body: body, time: 1600000000})
	}
	g.git("repo", "init", "-q")
	g.git("repo", "add", ".")
	g.git("repo", "commit", "-q", "-m", "one")
	if err := os.WriteFile(filepath.Join(g.root, "src.tar"), tarOf(t, entries...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(g.root, "none"), 0o755); err != nil {
		t.Fatal(err)
	}
	lay := oracle.MustLayout(t)
	const wrong = "narHash=sha256-47DEQpj8HBSa%2B/TImW%2B5JCeuQeRkm5NMpJWZG3hSuFU%3D"
	for _, ref := range []string{
		"git+file://@/repo", "git+file://@/repo?dir=sub", "path:@/tree", "@/tree", "@/tree?dir=sub", "@/tree?dir=sub#", "tarball+file://@/src.tar", "tarball+file://@/src.tar?dir=sub",
		"path:@/tree?lastModified=1", "tarball+file://@/src.tar?" + wrong, "path:@/tree?" + wrong, "path:@/none", "path:@/tree?dir=sub",
		"git+file://@/repo?dir=none", "./tree", "@/tree#frag", "",
	} {
		ref = strings.ReplaceAll(ref, "@", g.root)
		expr := `let f = builtins.getFlake "` + ref + `"; in builtins.toJSON { inherit (f) file text here again path source attrs info _type inputs; o = f.outputs.file; }`
		want, nixErr := lay.EvalExprAllowError(t, expr)
		got, err := evalPkgsExprStringAllowError(t, expr)
		if nixErr != nil {
			msg := nixErrorMessage(nixErr.Error())
			if err == nil || !strings.Contains(trimLines(err.Error()), msg) {
				t.Errorf("%s\nnix failed: %s\ngot %q, %v", ref, msg, got, err)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("%s\nnix %s\ngot %s, %v", ref, want, got, err)
		}
	}

	for _, body := range []string{
		`if self ? x then { } else { x = 1; }`, `builtins.seq self.outPath { x = 1; }`, `{ x = self.outputs.y; y = 1; }`, `{ x = self.x; }`, `1`,
	} {
		g.write("strict/flake.nix", "{ outputs = { self }: "+body+"; }")
		expr := `toString (builtins.getFlake "path:` + g.root + `/strict").x`
		want, nixErr := lay.EvalExprAllowError(t, expr)
		got, err := evalPkgsExprStringAllowError(t, expr)
		if got != want || (err == nil) != (nixErr == nil) {
			t.Errorf("%s\nnix %q, %v\ngot %q, %v", body, want, nixErr, got, err)
		}
	}

	// goonix eval does not write to the store.
	ev := eval.NewEvaluator().WithExperimental("flakes")
	ev = ev.WithEffects(eval.ReadOnlyEffects{Effects: eval.ChrootIOEffects{PhysRoot: t.TempDir()}})
	parsed, err := parser.ParseString(`let f = builtins.getFlake "git+file://` + g.root + `/repo?dir=sub"; in f.text + toString f.again`)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ev.EvalWithBuiltins(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if v.String != "sub\n2" {
		t.Fatalf("read-only: %q", v.String)
	}
}
