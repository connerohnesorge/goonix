// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/builder"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/local"
)

func TestTopoSortOrder(t *testing.T) {
	load := func(p string) (*store.Derivation, error) {
		switch p {
		case "/nix/store/root.drv":
			return &store.Derivation{InputDerivations: map[string][]string{"/nix/store/aaa.drv": {"out"}}}, nil
		case "/nix/store/aaa.drv":
			return &store.Derivation{}, nil
		default:
			return nil, os.ErrNotExist
		}
	}
	order, err := builder.TopoSort("/nix/store/root.drv", load)
	if err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "/nix/store/aaa.drv" {
		t.Fatalf("order=%v", order)
	}
}

func TestBuildTrivialShAndToFileDep(t *testing.T) {
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	root := t.TempDir()
	st, err := local.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	docPath, err := st.AddToStoreText("builder-doc", "payload\n")
	if err != nil {
		t.Fatal(err)
	}
	drvs := &store.Derivations{}

	textDrv := &store.Derivation{
		Outputs: map[string]*store.Output{
			"out": {Path: store.OutputPlaceholder("out")},
		},
		InputSources: []string{docPath},
		Platform:     "x86_64-linux",
		Builder:      "/bin/sh",
		Arguments:    []string{"-c", "while IFS= read -r line || [ -n \"$line\" ]; do printf '%s\\n' \"$line\"; done < " + docPath + " > \"$out\""},
		Env: map[string]string{
			"name":    "with-doc",
			"out":     store.OutputPlaceholder("out"),
			"builder": "/bin/sh",
			"system":  "x86_64-linux",
		},
	}
	textDrvPath, err := writeDrv(st, textDrv, drvs)
	if err != nil {
		t.Fatal(err)
	}

	trivial := &store.Derivation{
		Outputs: map[string]*store.Output{
			"out": {Path: store.OutputPlaceholder("out")},
		},
		InputDerivations: map[string][]string{textDrvPath: {"out"}},
		Platform:         "x86_64-linux",
		Builder:          "/bin/sh",
		Arguments:        []string{"-c", "printf '%s\\n' ok > \"$out\""},
		Env: map[string]string{
			"name":    "trivial",
			"out":     store.OutputPlaceholder("out"),
			"builder": "/bin/sh",
			"system":  "x86_64-linux",
		},
	}
	rootDrv, err := writeDrv(st, trivial, drvs)
	if err != nil {
		t.Fatal(err)
	}

	b := &builder.Builder{Store: st, Config: builder.Config{AllowRelocated: true}}
	if err := b.BuildRealisation(rootDrv); err != nil {
		t.Fatal(err)
	}
	outPath := trivial.Outputs["out"].Path
	ok, err := st.IsValidPath(outPath)
	if err != nil || !ok {
		t.Fatalf("out valid=%v err=%v path=%s", ok, err, outPath)
	}
}

func TestBuildEchoHiMatchesNixBuild(t *testing.T) {
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	if _, err := exec.LookPath("nix-build"); err != nil {
		t.Skip("no nix-build")
	}
	root := t.TempDir()
	st, err := local.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	attrs := `{
	  name = "t";
	  system = "x86_64-linux";
	  builder = "/bin/sh";
	  args = [ "-c" "echo hi > $out" ];
	}`
	nixOutPath := oracle.NixBuildExpr(t, root, "derivation "+attrs)
	outPath, err := buildStrictEval(t, st, `builtins.derivationStrict `+attrs)
	if err != nil {
		t.Fatal(err)
	}
	phys := local.PhysicalPath(st.Root, outPath)
	gotHash, _, err := local.NarHashAndSize(phys)
	if err != nil {
		t.Fatal(err)
	}
	if outPath != nixOutPath {
		t.Fatalf("out path go=%q nix=%q", outPath, nixOutPath)
	}
	nixPhys := filepath.Join(root, "nix", "store", filepath.Base(nixOutPath))
	wantHash, _, err := local.NarHashAndSize(nixPhys)
	if err != nil {
		t.Fatal(err)
	}
	if gotHash != wantHash {
		t.Fatalf("nar hash go=%s nix=%s", gotHash, wantHash)
	}
}

func writeDrv(st *local.Store, d *store.Derivation, drvs *store.Derivations) (string, error) {
	p, err := drvs.SetPaths(st.Config(), d.Env["name"], d)
	if err != nil {
		return "", err
	}
	return p, st.WriteDerivation(p, d)
}

// Two .drv files that name each other cannot come from an evaluation, since the
// path of each is a hash of the other, but a file can be written by hand.
func TestTopoSortRefusesCycle(t *testing.T) {
	inputs := map[string]string{"/nix/store/a.drv": "/nix/store/b.drv", "/nix/store/b.drv": "/nix/store/c.drv", "/nix/store/c.drv": "/nix/store/b.drv"}
	_, err := builder.TopoSort("/nix/store/a.drv", func(p string) (*store.Derivation, error) {
		return &store.Derivation{InputDerivations: map[string][]string{inputs[p]: {"out"}}}, nil
	})
	if err == nil || !strings.Contains(err.Error(), "cycle detected in the inputs of '/nix/store/b.drv'") {
		t.Fatalf("got %v", err)
	}
}
