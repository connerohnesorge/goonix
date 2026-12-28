package ladder_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/parser"
)

// TestParsePrintMatchesNix compares goonix's parse printer with
// nix-instantiate --parse on every 25th .nix file of the pinned nixpkgs, or with
// GOONIX_PARSE=all on each of the 36,860.
func TestParsePrintMatchesNix(t *testing.T) {
	root := ladderRoot(t)
	oracle.RequireNix224(t)
	if testing.Short() {
		t.Skip("runs nix-instantiate once per file")
	}
	step := 25
	if os.Getenv("GOONIX_PARSE") == "all" {
		step = 1
	}
	nixpkgs := filepath.Join(root, "testdata", "nixpkgs")
	n := 0
	var wg sync.WaitGroup
	slots := make(chan struct{}, runtime.NumCPU())
	err := filepath.WalkDir(nixpkgs, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".nix") {
			return err
		}
		n++
		if (n-1)%step != 0 {
			return nil
		}
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			want, nixErr := exec.Command("nix-instantiate", "--parse", p).Output()
			expr, err := parser.ParseFile(p)
			switch {
			case (err == nil) != (nixErr == nil):
				t.Errorf("%s: %v, and in Nix %v", p, err, nixErr)
			case err == nil && parser.Print(expr) != strings.TrimSpace(string(want)):
				t.Errorf("%s differs from nix-instantiate --parse", p)
			}
		}()
		return nil
	})
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d files, 1 in %d compared", n, step)
}
