package builder

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store/local"
)

// While a builder may write at the path of a valid output, that output is not
// valid, so an interrupted run cannot leave a wrong one behind.
func TestStashValidOutputs(t *testing.T) {
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const out = "/nix/store/00000000000000000000000000000000-x"
	const dep = "/nix/store/11111111111111111111111111111111-dep"
	phys := local.PhysicalPath(st.Root, out)
	if err := os.WriteFile(phys, []byte("old"), 0o444); err != nil {
		t.Fatal(err)
	}
	want := local.PathMeta{NarHash: "hash", NarSize: 3, Refs: []string{dep}, Deriver: "/nix/store/x.drv", Sigs: []string{"key:sig"}, CA: "fixed:x"}
	if err := st.RegisterPath(local.PathInfo{Path: out, PathMeta: want}); err != nil {
		t.Fatal(err)
	}
	b := &Builder{Store: st}
	restore, err := b.stashValidOutputs(map[string]string{"out": out}, map[string]string{"out": phys}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if valid, err := st.IsValidPath(out); err != nil || valid {
		t.Errorf("valid while stashed: %v %v", valid, err)
	}
	if err := os.WriteFile(phys, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := restore(); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(phys); err != nil || string(body) != "old" {
		t.Errorf("restored %q %v", body, err)
	}
	if meta, err := st.QueryPathMeta(out); err != nil || !reflect.DeepEqual(meta, want) {
		t.Errorf("metadata %+v %v, want %+v", meta, err, want)
	}

	// What a killed run leaves is cleaned up by gc.
	if _, err := b.stashValidOutputs(map[string]string{"out": out}, map[string]string{"out": phys}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CollectGarbage(); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(st.Root, "store", ".valid-*")); len(left) != 0 {
		t.Errorf("left behind: %q", left)
	}
}
