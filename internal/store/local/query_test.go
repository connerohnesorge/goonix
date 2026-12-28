package local_test

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store/local"
)

func TestReferencesMatchNix(t *testing.T) {
	oracle.RequireNix224(t)
	nix, err := exec.LookPath("nix-store")
	if err != nil {
		t.Fatal(err)
	}
	if nix, err = filepath.EvalSymlinks(nix); err != nil {
		t.Fatal(err)
	}
	object := strings.Join(strings.Split(nix, "/")[:4], "/")
	out, err := exec.Command("nix-store", "--query", "--references", object).Output()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Fields(string(out))
	slices.Sort(want)
	closure, err := local.Closure("", object)
	if got := closure[object]; err != nil || len(got) == 0 || !slices.Equal(got, want) {
		t.Fatalf("goonix %q %v\nNix %q", got, err, want)
	}
	out, err = exec.Command("nix-store", "--query", "--requisites", object).Output()
	if err != nil {
		t.Fatal(err)
	}
	want = strings.Fields(string(out))
	slices.Sort(want)
	if got := slices.Sorted(maps.Keys(closure)); !slices.Equal(got, want) {
		t.Fatalf("goonix %q\nNix %q", got, want)
	}
}

func TestReferencesInAStore(t *testing.T) {
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	text, err := st.AddToStoreText("text", "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RegisterReferences(text, []string{text}); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		got, err := local.Closure(st.Root, text)
		if err != nil || len(got) != 1 || !slices.Equal(got[text], []string{text}) {
			t.Fatalf("Closure = %q, %v", got, err)
		}
	}
	check()
	if got, err := local.Closure(st.Root, "/nix/store/00000000000000000000000000000000-x"); err != nil || got != nil {
		t.Fatalf("Closure of a path that is not there = %q, %v", got, err)
	}

	// Without a write-ahead log the database is left as it is, so that a user
	// who may not write to it can read it.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadDir(st.Root)
	if err != nil {
		t.Fatal(err)
	}
	check()
	after, err := os.ReadDir(st.Root)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("reading the database made %v out of %v", after, before)
	}
}
