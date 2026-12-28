//go:build linux

package local_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store/local"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

// nixStore runs nix-store on the store under root and returns its lines.
func nixStore(t *testing.T, root string, args ...string) []string {
	t.Helper()
	cmd := exec.Command("nix-store", append([]string{"--store", oracle.LocalStoreURI(root)}, args...)...)
	cmd.Env = oracle.BuildCmdEnv(root)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("nix-store %q: %v", args, err)
	}
	return strings.Fields(string(out))
}

func openStore(t *testing.T) *local.Store {
	t.Helper()
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = st.Close()
		_ = local.RemoveStoreTree(st.Root)
	})
	return st
}

// metadata lists the mode, modification time and link target of everything
// under root.
func metadata(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		link := ""
		if fi.Mode()&fs.ModeSymlink != 0 {
			if link, err = os.Readlink(p); err != nil {
				return err
			}
		}
		out[strings.TrimPrefix(p, root)] = fi.Mode().String() + " " + strconv.FormatInt(fi.ModTime().UnixNano(), 10) + " " + link
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAddToStoreMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	trees := testutil.WriteTrees(t)
	if len(trees) < 20 {
		t.Fatalf("%d fixture trees, want at least 20", len(trees))
	}
	nixRoot := t.TempDir()
	t.Cleanup(func() { _ = local.RemoveStoreTree(nixRoot) })
	paths := nixStore(t, nixRoot, append([]string{"--add"}, trees...)...)
	hashes := nixStore(t, nixRoot, append([]string{"-q", "--hash"}, paths...)...)
	sizes := nixStore(t, nixRoot, append([]string{"-q", "--size"}, paths...)...)
	if len(paths) != len(trees) || len(hashes) != len(trees) || len(sizes) != len(trees) {
		t.Fatalf("Nix gave %d paths, %d hashes and %d sizes for %d trees", len(paths), len(hashes), len(sizes), len(trees))
	}
	st := openStore(t)
	for i, tree := range trees {
		name := filepath.Base(tree)
		t.Run(name, func(t *testing.T) {
			got, err := st.AddToStore(tree, name)
			if err != nil {
				t.Fatal(err)
			}
			if got != paths[i] {
				t.Errorf("path %s, Nix has %s", got, paths[i])
			}
			meta, err := st.QueryPathMeta(got)
			if err != nil {
				t.Fatal(err)
			}
			if hash, size := "sha256:"+meta.NarHash, strconv.FormatInt(meta.NarSize, 10); hash != hashes[i] || size != sizes[i] {
				t.Errorf("NAR hash and size %s %s, Nix has %s %s", hash, size, hashes[i], sizes[i])
			}
			if len(meta.Refs) != 0 {
				t.Errorf("a source has references %q", meta.Refs)
			}
			gotMeta := metadata(t, local.PhysicalPath(st.Root, got))
			wantMeta := metadata(t, filepath.Join(nixRoot, paths[i]))
			if len(gotMeta) != len(wantMeta) {
				t.Errorf("%d entries, Nix has %d", len(gotMeta), len(wantMeta))
			}
			for p, want := range wantMeta {
				if gotMeta[p] != want {
					t.Errorf("%q: mode, time and target %q, Nix has %q", p, gotMeta[p], want)
				}
			}
		})
	}
	// Nothing is left to do the second time.
	for i, tree := range trees {
		if got, err := st.AddToStore(tree, filepath.Base(tree)); err != nil || got != paths[i] {
			t.Errorf("adding %s again: %s, %v", tree, got, err)
		}
	}
}
