//go:build linux

package local_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store/local"
	"github.com/connerohnesorge/goonix/internal/store/place"
)

// Nix builds the outputs of testdata/refsbuilder, and goonix scans the same
// bytes.
func TestScanReferencesMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	builder := filepath.Join(t.TempDir(), "refsbuilder")
	build := exec.Command("go", "build", "-o", builder, "./testdata/refsbuilder")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	expr := `
derivation ({
  name = "refs"; system = "x86_64-linux"; builder = ` + builder + `;
  outputs = [ "out" "dev" "link" "none" ];
} // builtins.listToAttrs (map (n: { name = n; value = builtins.toFile n n; })
  [ "a" "b" "c" "d" "e" "f" "g" "h" "i" "j" "k" ]))`
	root := t.TempDir()
	t.Cleanup(func() { _ = local.RemoveStoreTree(root) })
	cmd := exec.Command("nix-instantiate", "--store", oracle.LocalStoreURI(root), "-E", expr)
	cmd.Env = oracle.BuildCmdEnv(root)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	fields := strings.Fields(string(out))
	drv := fields[len(fields)-1]
	outputs := nixStore(t, root, append(oracle.UnprivilegedBuildArgs(), "--realise", drv)...)
	if len(outputs) != 4 {
		t.Fatalf("outputs %q", outputs)
	}
	candidates := append(nixStore(t, root, "-qR", drv), outputs...)

	st := openStore(t)
	for _, p := range candidates {
		if err := st.RegisterValidPath(p, "", 0, nil); err != nil {
			t.Fatal(err)
		}
	}
	total := 0
	for _, p := range outputs {
		want := nixStore(t, root, "-q", "--references", p)
		slices.Sort(want)
		total += len(want)
		if err := place.Tree(filepath.Join(root, p), local.PhysicalPath(st.Root, p)); err != nil {
			t.Fatal(err)
		}
		got, err := st.ScanPathReferences(p)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s refers to\n%s\nNix recorded\n%s", p, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	if total < 11 {
		t.Errorf("Nix recorded %d references: the fixture is broken", total)
	}
}
