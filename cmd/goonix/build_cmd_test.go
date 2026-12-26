package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
)

func TestGoonixBuildEchoHiInTempStore(t *testing.T) {
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	root := t.TempDir()
	storeRoot := filepath.Join(root, "goonix-store")
	nixFile := filepath.Join(root, "t.nix")
	src := `builtins.derivationStrict {
  name = "cli-echo";
  system = "x86_64-linux";
  builder = "/bin/sh";
  args = [ "-c" "echo hi > $out" ];
}`
	if err := os.WriteFile(nixFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := goonixBinary(t)
	args := []string{"build", "--store", storeRoot}
	removeStoreAfter(t, args[2])
	if err := exec.Command("unshare", "-rm", "true").Run(); err != nil {
		args = append(args, "--allow-relocated-store")
	}
	args = append(args, nixFile)
	cmd := exec.Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("goonix build: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "out=/nix/store/") {
		t.Fatalf("unexpected output: %s", out)
	}
	st, err := local.OpenStore(storeRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 || kv[0] != "out" {
			continue
		}
		ok, err := st.IsValidPath(kv[1])
		if err != nil || !ok {
			t.Fatalf("output not valid in store: %q ok=%v err=%v", kv[1], ok, err)
		}
	}
}

func TestGoonixBuildDrvFileHashesToItsPath(t *testing.T) {
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	root := t.TempDir()
	storeRoot := filepath.Join(root, "goonix-store")
	nixFile := filepath.Join(root, "t.nix")
	src := "builtins.derivationStrict {\n" +
		"  name = \"quoted\";\n" +
		"  system = \"x86_64-linux\";\n" +
		"  builder = \"/bin/sh\";\n" +
		"  args = [ \"-c\" \"printf %s \\\"quote\\nline\\\" > \\$out\" ];\n" +
		"}\n"
	if err := os.WriteFile(nixFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := goonixBinary(t)
	args := []string{"build", "--store", storeRoot}
	removeStoreAfter(t, args[2])
	if err := exec.Command("unshare", "-rm", "true").Run(); err != nil {
		args = append(args, "--allow-relocated-store")
	}
	args = append(args, nixFile)
	cmd := exec.Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("goonix build: %v\n%s", err, out)
	}
	matches, err := filepath.Glob(filepath.Join(storeRoot, "store", "*-quoted.drv"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("drv files %v err %v", matches, err)
	}
	body, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "\\n") || !strings.Contains(string(body), "\\\"") {
		t.Fatalf("drv on disk is not ATerm-escaped:\n%s", body)
	}
	got, err := store.DrvPathFromATermBytes(store.Config{}, "quoted", body)
	if err != nil {
		t.Fatal(err)
	}
	want := "/nix/store/" + filepath.Base(matches[0])
	if got != want {
		t.Fatalf("on-disk drv hashes to %s, stored as %s", got, want)
	}
}

// build takes the same -A and --argstr as instantiate.
func TestGoonixBuildAttrAndArgstr(t *testing.T) {
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	root := t.TempDir()
	nixFile := filepath.Join(root, "t.nix")
	src := `{ x }: { d = derivation {
  name = "cli-arg-${x}";
  system = "x86_64-linux";
  builder = "/bin/sh";
  args = [ "-c" "echo hi > $out" ];
}; }`
	if err := os.WriteFile(nixFile, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := goonixBinary(t)
	args := []string{"build", "--store", filepath.Join(root, "store-root")}
	removeStoreAfter(t, args[2])
	if err := exec.Command("unshare", "-rm", "true").Run(); err != nil {
		args = append(args, "--allow-relocated-store")
	}
	args = append(args, nixFile, "-A", "d", "--argstr", "x", "yes")
	out, err := exec.Command(bin, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("goonix build: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "-cli-arg-yes") {
		t.Fatalf("unexpected output: %s", out)
	}
}

// removeStoreAfter deletes the store below root when the test ends. t.TempDir
// cannot, because the directories in it are read-only.
func removeStoreAfter(t *testing.T, root string) {
	t.Helper()
	t.Cleanup(func() { _ = local.RemoveStoreTree(filepath.Join(root, "store")) })
}
