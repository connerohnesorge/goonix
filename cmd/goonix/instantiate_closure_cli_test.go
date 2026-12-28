package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store"
)

func TestInstantiateAndBuildWriteDependencyDrvs(t *testing.T) {
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	root := t.TempDir()
	nixFile := filepath.Join(root, "t.nix")
	src := `let
  dep = derivation {
    name = "cli-dep";
    system = "x86_64-linux";
    builder = "/bin/sh";
    args = [ "-c" "printf dep > $out" ];
  };
in derivation {
  name = "cli-top";
  system = "x86_64-linux";
  builder = "/bin/sh";
  args = [ "-c" "printf top > $out" ];
  inherit dep;
}
`
	if err := os.WriteFile(nixFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := goonixBinary(t)

	instRoot := filepath.Join(root, "inst-root")
	if err := os.MkdirAll(instRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "instantiate", "--store", instRoot, nixFile)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("goonix instantiate: %v\n%s", err, out)
	}
	top := strings.TrimSpace(string(out))
	if !strings.HasPrefix(top, "/nix/store/") || !strings.HasSuffix(top, "-cli-top.drv") {
		t.Fatalf("instantiate printed %q", top)
	}
	assertDrvClosure(t, filepath.Join(instRoot, "store"))

	buildStore := filepath.Join(root, "build-store")
	args := []string{"build", "--store", buildStore}
	removeStoreAfter(t, args[2])
	if err := exec.Command("unshare", "-rm", "true").Run(); err != nil {
		args = append(args, "--allow-relocated-store")
	}
	args = append(args, nixFile)
	cmd = exec.Command(bin, args...)
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("goonix build: %v\n%s", err, out)
	}
	assertDrvClosure(t, filepath.Join(buildStore, "store"))
}

func assertDrvClosure(t *testing.T, dir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "*.drv"))
	if err != nil {
		t.Fatal(err)
	}
	var dep, top bool
	for _, path := range matches {
		base := filepath.Base(path)
		if strings.Contains(base, "-cli-dep.drv") {
			dep = true
		}
		if strings.Contains(base, "-cli-top.drv") {
			top = true
		}
		checkDrvFile(t, path)
	}
	if !dep || !top {
		t.Fatalf("drv files in %s: %v", dir, matches)
	}
}

// checkDrvFile fails t unless the name of the .drv file says what it holds.
func checkDrvFile(t *testing.T, file string) {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	drv, err := store.ReadDerivation(bytes.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(store.ATerm(drv), text) {
		t.Errorf("%s reads as another derivation", file)
	}
	want := filepath.Base(file)
	if got, err := store.DrvPath(store.Config{}, strings.TrimSuffix(want[33:], ".drv"), drv); err != nil || got != store.DefaultStoreDir+"/"+want {
		t.Errorf("%s has the path %s, %v", file, got, err)
	}
}
