package ladder_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store/local"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

// buildParityCases are nixpkgs packages built from source by both goonix and
// Nix. pkgs is the pinned nixpkgs. fromSource changes the derivation, so that
// no binary cache has its outputs and only its inputs can be substituted.
var buildParityCases = []struct{ name, expr string }{
	{"runCommand", `pkgs.runCommand "goonix-parity" { } "mkdir $out; echo hi > $out/a; ln -s a $out/b"`},
	{"which", `fromSource pkgs.which`},
	{"tree", `fromSource pkgs.tree`},
	{"zlib", `fromSource pkgs.zlib`},
	{"hello", `fromSource pkgs.hello`},
	{"lua", `fromSource pkgs.lua5_4`},
	{"jq", `fromSource pkgs.jq`},
}

// TestBuildOutputsMatchNix builds each package with goonix and with nix-store,
// and compares the NAR hash and the references of every output.
func TestBuildOutputsMatchNix(t *testing.T) {
	if testing.Short() {
		t.Skip("builds nixpkgs packages from source")
	}
	for _, tool := range []string{"nix-instantiate", "nix-store", "nix-hash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s", tool)
		}
	}
	nixpkgs := testutil.NixpkgsPath(t)
	work := t.TempDir()

	goonix := buildGoonix(t, testutil.ModuleRoot(t), work)

	// One store for all cases, so shared inputs are downloaded once.
	root := filepath.Join(work, "root")
	t.Cleanup(func() { makeDirsWritable(root) })

	for _, tc := range buildParityCases {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "case.nix")
			src := `let
  pkgs = import ` + nixpkgs + ` { system = "x86_64-linux"; config = { }; overlays = [ ]; };
  fromSource = p: p.overrideAttrs (_: { goonixBuildParity = "1"; });
in ` + tc.expr + "\n"
			if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}

			// The path is printed as drv!output when the default output is not out.
			drv, _, _ := strings.Cut(nixLines(t, "nix-instantiate", file)[0], "!")
			nixLines(t, "nix-store", "--realise", drv)
			outputs := nixLines(t, "nix-store", "--query", "--outputs", drv)

			if out, err := exec.Command(goonix, "build", "--store", root, file).CombinedOutput(); err != nil {
				t.Fatalf("goonix build: %v\n%s", err, tail(string(out), 4000))
			}

			st, err := local.OpenStore(root)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			for _, out := range outputs {
				phys := local.PhysicalPath(st.Root, out)
				want := nixLines(t, "nix-hash", "--type", "sha256", out)[0]
				if got := nixLines(t, "nix-hash", "--type", "sha256", phys)[0]; got != want {
					diff, _ := exec.Command("diff", "-rq", "--no-dereference", out, phys).CombinedOutput()
					t.Errorf("%s: NAR hash goonix=%s nix=%s\n%s", out, got, want, tail(string(diff), 2000))
				}
				wantRefs := nixLines(t, "nix-store", "--query", "--references", out)
				gotRefs, err := st.QueryReferences(out)
				if err != nil {
					t.Fatal(err)
				}
				slices.Sort(wantRefs)
				slices.Sort(gotRefs)
				if !slices.Equal(gotRefs, wantRefs) {
					t.Errorf("%s: references goonix=%q nix=%q", out, gotRefs, wantRefs)
				}
			}
		})
	}
}

// nixLines runs a Nix command and returns the non-empty lines it prints.
func nixLines(t *testing.T, name string, args ...string) []string {
	t.Helper()
	cmd := exec.Command(name, args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %q: %v\n%s", name, args, err, tail(stderr.String(), 4000))
	}
	return strings.Fields(string(out))
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// makeDirsWritable lets t.TempDir remove a store, whose directories are 0555.
func makeDirsWritable(root string) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o755)
		}
		return nil
	})
}
