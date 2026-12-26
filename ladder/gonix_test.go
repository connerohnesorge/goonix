// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package ladder_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/nix-community/go-nix/pkg/derivation"
	"github.com/nix-community/go-nix/pkg/nar"
	"github.com/nix-community/go-nix/pkg/narinfo"
	"github.com/nix-community/go-nix/pkg/narinfo/signature"
	"github.com/nix-community/go-nix/pkg/nixhash"

	"github.com/connerohnesorge/goonix/internal/testutil"
	"github.com/connerohnesorge/goonix/store"
)

// goNixPackages are the packages of go-nix that goonix imports. The decision
// is in docs/decisions/go-nix.md.
var goNixPackages = []string{"derivation", "nar", "narinfo/signature", "nixbase32", "nixhash", "storepath"}

// TestGoNixPackages holds goonix to that list, and the list to packages that
// need no C compiler.
func TestGoNixPackages(t *testing.T) {
	const prefix = "github.com/nix-community/go-nix/pkg/"
	list := func(cgo string, args ...string) []string {
		t.Helper()
		cmd := exec.Command("go", append([]string{"list"}, args...)...)
		cmd.Dir = ladderRoot(t)
		cmd.Env = append(os.Environ(), "CGO_ENABLED="+cgo)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("go list %v: %v", args, err)
		}
		return strings.Fields(string(out))
	}
	allowed := map[string]bool{}
	var paths []string
	for _, p := range goNixPackages {
		allowed[prefix+p] = true
		paths = append(paths, prefix+p)
	}
	used := map[string]bool{}
	for _, imp := range list("0", "-f", `{{join .Imports "\n"}}`, "./...") {
		if strings.HasPrefix(imp, prefix) {
			used[imp] = true
			if !allowed[imp] {
				t.Errorf("goonix imports %s, which docs/decisions/go-nix.md does not list", imp)
			}
		}
	}
	for p := range allowed {
		if !used[p] {
			t.Errorf("goonix no longer imports %s", p)
		}
	}
	// With cgo on, a package that would use it says so.
	if cgo := list("1", append([]string{"-deps", "-f", `{{if and .CgoFiles (not .Standard)}}{{.ImportPath}}{{end}}`}, paths...)...); len(cgo) > 0 {
		t.Errorf("packages that use cgo: %v", cgo)
	}
}

// TestGoNixAgainstGoldens runs the parts of go-nix that goonix could use on
// real data from Nix. The numbers are the ones in docs/decisions/go-nix.md, so
// a new version of go-nix that is better fails here too.
func TestGoNixAgainstGoldens(t *testing.T) {
	root := ladderRoot(t)
	check := func(what string, total, wantTotal, wrong, wantWrong int) {
		t.Helper()
		t.Logf("%s: %d of %d wrong", what, wrong, total)
		if total != wantTotal || wrong != wantWrong {
			t.Errorf("%s: %d of %d are wrong, want %d of %d", what, wrong, total, wantWrong, wantTotal)
		}
	}

	st := t.TempDir()
	bin := buildGoonix(t, root, t.TempDir())
	args := append([]string{"instantiate", "--store", st, filepath.Join(root, "testdata", "nixpkgs"), "-A", "hello"}, pinnedArgs...)
	if out, err := exec.Command(bin, args...).CombinedOutput(); err != nil {
		t.Fatalf("goonix instantiate: %v\n%s", err, out)
	}
	files, err := filepath.Glob(filepath.Join(st, "store", "*.drv"))
	if err != nil {
		t.Fatal(err)
	}
	unread, changed, paths := 0, 0, 0
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := derivation.ReadDerivation(bytes.NewReader(body))
		if err != nil {
			unread++
			continue
		}
		var again bytes.Buffer
		if err := d.WriteDerivation(&again); err != nil || !bytes.Equal(again.Bytes(), body) {
			changed++
		}
		if p, err := d.DrvPath(); err != nil || filepath.Base(p) != filepath.Base(f) {
			paths++
		}
	}
	check("derivation: read", len(files), 253, unread, 0)
	check("derivation: write", len(files), 253, changed, 0)
	check("derivation: path", len(files), 253, paths, 0)

	// None of these builders has an argument with a quote. go-nix writes such
	// an argument without the escape that it needs.
	quoted := &derivation.Derivation{
		Outputs: map[string]*derivation.Output{"out": {Path: "/nix/store/0c4d8f5d9aqlyqgvlm0aqs0hmqvd4x5r-q"}},
		Builder: "/bin/sh", Platform: "x86_64-linux", Arguments: []string{`"`}, Env: map[string]string{"name": "q"},
	}
	var ours, theirs bytes.Buffer
	if err := store.WriteDerivation(&ours, quoted); err != nil {
		t.Fatal(err)
	}
	if err := quoted.WriteDerivation(&theirs); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ours.String(), `["\""]`) || !strings.Contains(theirs.String(), `["""]`) {
		t.Errorf("a quote in an argument: goonix\n%s\ngo-nix\n%s", &ours, &theirs)
	}

	if runtime.GOOS != "darwin" { // where the files A and a of one tree are the same
		// nardump.go is compared with Nix on the same trees by
		// store.TestNARMatchesNixDump.
		trees := testutil.WriteTrees(t)
		badNAR := 0
		for _, tree := range trees {
			var want, got bytes.Buffer
			if err := store.DumpPath(&want, tree); err != nil {
				t.Fatal(err)
			}
			if err := nar.DumpPath(&got, tree); err != nil || !bytes.Equal(got.Bytes(), want.Bytes()) {
				badNAR++
			}
		}
		check("nar: write", len(trees), 57, badNAR, 1) // It refuses a file named ..x.
	}

	key, err := signature.ParsePublicKey("cache.nixos.org-1:6NCHdD59X431o0gWypbMrAURkbJ16ZPMQFGspcDShjY=")
	if err != nil {
		t.Fatal(err)
	}
	infos, err := filepath.Glob(filepath.Join(root, "substituter", "testdata", "narinfo", "*.narinfo"))
	if err != nil {
		t.Fatal(err)
	}
	badParse, badPrint, badSig := 0, 0, 0
	for _, f := range infos {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		ni, err := narinfo.Parse(bytes.NewReader(body))
		if err != nil {
			badParse++
			continue
		}
		if ni.String() != string(body) {
			badPrint++
		}
		if !signature.VerifyFirst(ni.Fingerprint(), ni.Signatures, []signature.PublicKey{key}) {
			badSig++
		}
	}
	check("narinfo: read", len(infos), 64, badParse, 0)
	check("narinfo: print", len(infos), 64, badPrint, 12)
	check("narinfo/signature: verify", len(infos), 64, badSig, 0)

	// The two hash packages are compared by TestSourcePathsMatchNix in eval too.
	h, err := nixhash.ParseAny("sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := h.Format(nixhash.NixBase32, true); got != "sha256:0mdqa9w1p6cmli6976v4wi0sw9r4p5prkj7lzfd1877wk11c9c73" {
		t.Errorf("nixhash: %s", got)
	}
}
