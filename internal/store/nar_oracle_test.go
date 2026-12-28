//go:build !windows

package store_test

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

func TestNARMatchesNixDump(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the fixture names need a case-sensitive file system")
	}
	oracle.RequireNix224(t)
	trees := testutil.WriteTrees(t)
	if len(trees) < 50 {
		t.Fatalf("%d fixture trees, want at least 50", len(trees))
	}
	for _, tree := range trees {
		t.Run(filepath.Base(tree), func(t *testing.T) {
			want, err := exec.Command("nix-store", "--dump", tree).Output()
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if err := store.DumpPath(&got, tree); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Errorf("NAR differs from nix-store --dump: %d bytes, want %d", got.Len(), len(want))
			}
		})
	}
}
