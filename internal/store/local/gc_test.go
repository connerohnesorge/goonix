package local

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/internal/store"
)

func TestGCKeepsRootsAndReferences(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	kept, err := st.AddToStoreText("kept", "keep-me\n")
	if err != nil {
		t.Fatal(err)
	}
	referrer, err := st.AddToStoreText("referrer", "see "+kept+"\n")
	if err != nil {
		t.Fatal(err)
	}
	junk, err := st.AddToStoreText("junk", "delete-me\n")
	if err != nil {
		t.Fatal(err)
	}
	refs, err := st.QueryReferences(referrer)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0] != kept {
		t.Fatalf("referrer refs=%v want %s", refs, kept)
	}

	rootLink := filepath.Join(t.TempDir(), "result")
	if err := st.AddPermRoot(referrer, rootLink); err != nil {
		t.Fatal(err)
	}
	target, err := store.ReadLinkTarget(rootLink)
	if err != nil || target != referrer {
		t.Fatalf("perm root -> %q err %v", target, err)
	}
	autoName, err := nix32SHA1(rootLink)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(st.PhysicalGCRootsDir(), "auto", autoName)); err != nil {
		t.Fatalf("indirect root: %v", err)
	}

	deleted, err := st.CollectGarbage()
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 1 || deleted[0] != junk {
		t.Fatalf("deleted %v, want only %s", deleted, junk)
	}
	for _, p := range []string{kept, referrer} {
		ok, err := st.IsValidPath(p)
		if err != nil || !ok {
			t.Fatalf("%s valid=%v err=%v", p, ok, err)
		}
		if _, err := os.Lstat(PhysicalPath(st.Root, p)); err != nil {
			t.Fatalf("physical %s: %v", p, err)
		}
	}
	if _, err := os.Lstat(PhysicalPath(st.Root, junk)); !os.IsNotExist(err) {
		t.Fatalf("junk still on disk: %v", err)
	}

	if err := os.Remove(rootLink); err != nil {
		t.Fatal(err)
	}
	deleted, err = st.CollectGarbage()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(st.PhysicalGCRootsDir(), "auto", autoName)); !os.IsNotExist(err) {
		t.Fatalf("stale auto root still present: %v", err)
	}
	got := map[string]bool{}
	for _, p := range deleted {
		got[p] = true
	}
	if !got[kept] || !got[referrer] {
		t.Fatalf("after dropping the root, deleted %v", deleted)
	}
}

func TestDirectGCRootPinsPath(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	keep, err := st.AddToStoreText("direct", "d\n")
	if err != nil {
		t.Fatal(err)
	}
	drop, err := st.AddToStoreText("drop", "x\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddGCRoot("pinned", keep); err != nil {
		t.Fatal(err)
	}
	deleted, err := st.CollectGarbage()
	if err != nil {
		t.Fatal(err)
	}
	if len(deleted) != 1 || deleted[0] != drop {
		t.Fatalf("deleted %v", deleted)
	}
	ok, err := st.IsValidPath(keep)
	if err != nil || !ok {
		t.Fatalf("pinned path valid=%v err=%v", ok, err)
	}
}

func TestAutoRootHashMatchesNixHash(t *testing.T) {
	if _, err := exec.LookPath("nix-hash"); err != nil {
		t.Skip("nix-hash not installed")
	}
	path := "/var/example/goonix-gc-root"
	f := filepath.Join(t.TempDir(), "bytes")
	if err := os.WriteFile(f, []byte(path), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("nix-hash", "--type", "sha1", "--base32", "--flat", f).Output()
	if err != nil {
		t.Fatal(err)
	}
	got, err := nix32SHA1(path)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(string(out))
	if got != want {
		t.Fatalf("auto root hash go=%s nix-hash=%s", got, want)
	}
}

// A gc that is interrupted leaves no damaged path valid, and the next one
// deletes what is left.
func TestGCFinishesInterruptedRun(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const a, b = "/nix/store/00000000000000000000000000000000-a", "/nix/store/11111111111111111111111111111111-b"
	for p, refs := range map[string][]string{a: {b}, b: nil} {
		if err := os.WriteFile(PhysicalPath(st.Root, p), []byte("x"), 0o444); err != nil {
			t.Fatal(err)
		}
		if err := st.RegisterValidPath(p, "h", 1, refs); err != nil {
			t.Fatal(err)
		}
	}
	// As if gc was killed after it forgot the paths.
	if err := st.forgetPaths([]string{a, b}); err != nil {
		t.Fatal(err)
	}
	// An older run also left part of b behind.
	if err := os.MkdirAll(filepath.Join(st.Root, "store", trashPrefix+filepath.Base(b), "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{a, b} {
		if ok, err := st.IsValidPath(p); err != nil || ok {
			t.Errorf("%s is valid (%v)", p, err)
		}
	}
	// a is needed again before the next gc, and is a root there.
	if err := st.RegisterValidPath(a, "h", 1, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.AddGCRoot("keep", a); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CollectGarbage(); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.HasPath(a); err != nil || !ok {
		t.Errorf("gc deleted a root (%v)", err)
	}
	entries, err := os.ReadDir(filepath.Join(st.Root, "store"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != filepath.Base(a) {
			t.Errorf("gc left %s", e.Name())
		}
	}
}

// Writing a .drv that is there already does not replace the file, which another
// process may be using, and records what it refers to.
func TestWriteDerivationKeepsFile(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const drv, src = "/nix/store/00000000000000000000000000000000-x.drv", "/nix/store/22222222222222222222222222222222-src"
	d := &store.Derivation{
		Outputs:      map[string]*store.Output{"out": {Path: "/nix/store/11111111111111111111111111111111-x"}},
		InputSources: []string{src},
	}
	content := store.ATerm(d)
	// Whoever holds the lock writes the file while the other one waits.
	unlock, err := st.LockPaths(drv)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- st.WriteDerivation(drv, d) }()
	time.Sleep(200 * time.Millisecond)
	phys := PhysicalPath(st.Root, drv)
	if err := os.WriteFile(phys, content, 0o444); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(phys)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if after, err := os.Stat(phys); err != nil || !os.SameFile(before, after) {
		t.Errorf("the file was replaced (%v)", err)
	}
	if refs, err := st.QueryReferences(drv); err != nil || len(refs) != 1 || refs[0] != src {
		t.Errorf("references %q (%v)", refs, err)
	}
}

func TestRegisterReplacesReferences(t *testing.T) {
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const p = "/nix/store/00000000000000000000000000000000-p"
	for _, ref := range []string{"/nix/store/11111111111111111111111111111111-old", "/nix/store/22222222222222222222222222222222-new"} {
		if err := st.RegisterValidPath(p, "h", 1, []string{ref}); err != nil {
			t.Fatal(err)
		}
		if got, err := st.QueryReferences(p); err != nil || len(got) != 1 || got[0] != ref {
			t.Errorf("references %q (%v), want %q", got, err, ref)
		}
	}
}
