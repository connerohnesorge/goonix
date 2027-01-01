package local

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/internal/store"
)

const crashStoreEnv = "GOONIX_TEST_CRASH_STORE"

// crashWork adds a file, a tree and a NAR per round to the store at root. It
// gives up the same paths each time it runs.
func crashWork(root, src string, started func()) error {
	st, err := OpenStore(root)
	if err != nil {
		return err
	}
	defer st.Close()
	started()
	for i := range 40 {
		tree := filepath.Join(src, fmt.Sprintf("tree%d", i))
		if _, err := st.AddToStoreText(fmt.Sprintf("text%d", i), strings.Repeat("text", 1<<14+i)); err != nil {
			return err
		}
		if _, err := st.AddToStore(tree, filepath.Base(tree)); err != nil {
			return err
		}
		hash, size, err := NarHashAndSize(tree)
		if err != nil {
			return err
		}
		var nar bytes.Buffer
		if err := store.DumpPath(&nar, tree); err != nil {
			return err
		}
		p := fmt.Sprintf("/nix/store/%032d-nar", i)
		if err := st.ImportPath(context.Background(), PathInfo{Path: p, PathMeta: PathMeta{NarHash: hash, NarSize: size}}, &nar, nil); err != nil {
			return err
		}
	}
	return nil
}

// TestCrashHelper is the process that TestKilledWriterLeavesNoPartialPath kills.
func TestCrashHelper(t *testing.T) {
	dirs := filepath.SplitList(os.Getenv(crashStoreEnv))
	if len(dirs) != 2 {
		return
	}
	if err := crashWork(dirs[0], dirs[1], func() { fmt.Println("started") }); err != nil {
		t.Fatal(err)
	}
}

func TestKilledWriterLeavesNoPartialPath(t *testing.T) {
	src := t.TempDir()
	for i := range 40 {
		for j := range 20 {
			dir := filepath.Join(src, fmt.Sprintf("tree%d", i), fmt.Sprintf("d%d", j%4))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(j)), bytes.Repeat([]byte{byte(i)}, 5000*j), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	whole := t.TempDir()
	t.Cleanup(func() { _ = RemoveStoreTree(whole) })
	if err := crashWork(whole, src, func() {}); err != nil {
		t.Fatal(err)
	}
	want := objectHashes(t, whole)
	root := t.TempDir()
	t.Cleanup(func() { _ = RemoveStoreTree(root) })
	killed := 0
	for round := range 25 {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCrashHelper$")
		cmd.Env = append(os.Environ(), crashStoreEnv+"="+root+string(filepath.ListSeparator)+src)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if line, err := bufio.NewReader(stdout).ReadString('\n'); err != nil || strings.TrimSpace(line) != "started" {
			t.Fatalf("helper said %q, %v", line, err)
		}
		time.Sleep(time.Duration(round*3) * time.Millisecond)
		if err := cmd.Process.Kill(); err == nil {
			killed++
		}
		_ = cmd.Wait()
		checkValidPaths(t, root)
		// An object that is not valid yet is all there too.
		for name, hash := range objectHashes(t, root) {
			if hash != want[name] {
				t.Errorf("round %d left part of %s in the store", round, name)
			}
		}
	}
	if killed == 0 {
		t.Error("no run was killed")
	}
	// What the killed runs left behind is not in the way of the next one.
	if err := crashWork(root, src, func() {}); err != nil {
		t.Fatal(err)
	}
	if n := checkValidPaths(t, root); n != 3*40 {
		t.Errorf("%d valid paths, want %d", n, 3*40)
	}
}

// objectHashes returns the NAR hash of each object in the store at root,
// without the temporary directories.
func objectHashes(t *testing.T, root string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "store"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		hash, _, err := NarHashAndSize(filepath.Join(root, "store", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = hash
	}
	return out
}

// checkValidPaths checks that every valid path in the store at root is all
// there, and returns how many there are.
func checkValidPaths(t *testing.T, root string) int {
	t.Helper()
	st, err := OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	paths, err := st.listValidPaths()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		meta, err := st.QueryPathMeta(p)
		if err != nil {
			t.Fatal(err)
		}
		hash, size, err := NarHashAndSize(PhysicalPath(root, p))
		if err != nil || hash != meta.NarHash || size != meta.NarSize {
			t.Errorf("%s is valid and damaged: hash %s size %d (%v), registered %s %d", p, hash, size, err, meta.NarHash, meta.NarSize)
		}
	}
	return len(paths)
}

// A source that is edited while it is copied never becomes a valid path with
// content that is not the path's.
func TestAddToStoreOfChangingSource(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	write := func(b byte) {
		if err := os.WriteFile(src, bytes.Repeat([]byte{b}, 1<<20), 0o644); err != nil {
			t.Error(err)
		}
	}
	write(0)
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for b := byte(1); ; b++ {
			select {
			case <-stop:
				return
			default:
				write(b)
			}
		}
	}()
	st, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for range 50 {
		_, _ = st.AddToStore(src, "src") // may fail, with the source changing
	}
	close(stop)
	<-stopped
	paths, err := st.listValidPaths()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if got, err := st.Config().StorePathForFilesystemPath(PhysicalPath(st.Root, p), "src"); err != nil || got != p {
			t.Errorf("%s holds the content of %s (%v)", p, got, err)
		}
	}
	if _, err := st.AddToStore(src, "src"); err != nil {
		t.Errorf("adding a source that no longer changes: %v", err)
	}
}
