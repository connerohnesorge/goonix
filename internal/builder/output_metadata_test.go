package builder_test

import (
	"os"
	"os/exec"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store/local"
)

// A build sees the modes and times that Nix gives its inputs, also when the
// input was built here.
func TestBuiltOutputsHaveStoreMetadata(t *testing.T) {
	if _, err := exec.LookPath("nix-store"); err != nil {
		t.Skip("no nix-store")
	}
	expr := `builtins.derivationStrict {
	  name = "script";
	  system = "x86_64-linux";
	  builder = "/bin/sh";
	  args = [ "-c" "echo hi > $out" ];
	}`
	goRoot, nixRoot := t.TempDir(), t.TempDir()
	st, err := local.OpenStore(goRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	goOut, err := buildStrictEval(t, st, expr)
	if err != nil {
		t.Fatal(err)
	}
	nixOut := realiseStructured(t, nixRoot, expr)
	got, err := os.Lstat(local.PhysicalPath(goRoot, goOut))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.Lstat(nixRoot + nixOut)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode() != want.Mode() || !got.ModTime().Equal(want.ModTime()) {
		t.Errorf("goonix: %v %v, nix: %v %v", got.Mode(), got.ModTime(), want.Mode(), want.ModTime())
	}
}
