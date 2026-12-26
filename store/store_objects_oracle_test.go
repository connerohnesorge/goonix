//go:build !windows

package store_test

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/testutil"
	"github.com/connerohnesorge/goonix/store"
	gonixnar "github.com/nix-community/go-nix/pkg/nar"
)

// unpack writes what ReadNAR reports below root.
func unpack(archive io.Reader, root string) error {
	return store.ReadNAR(archive, func(h *gonixnar.Header, contents io.Reader) error {
		p := filepath.Join(root, h.Path)
		switch h.Type {
		case gonixnar.TypeDirectory:
			return os.Mkdir(p, 0o755)
		case gonixnar.TypeSymlink:
			return os.Symlink(h.LinkTarget, p)
		}
		data, err := io.ReadAll(contents)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if h.Executable {
			mode = 0o755
		}
		return os.WriteFile(p, data, mode)
	})
}

func TestReadNARReadsNixDumps(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the fixture names need a case-sensitive file system")
	}
	oracle.RequireNix224(t)
	for _, tree := range testutil.WriteTrees(t) {
		t.Run(filepath.Base(tree), func(t *testing.T) {
			dump, err := exec.Command("nix-store", "--dump", tree).Output()
			if err != nil {
				t.Fatal(err)
			}
			root := filepath.Join(t.TempDir(), "x")
			if err := unpack(bytes.NewReader(dump), root); err != nil {
				t.Fatal(err)
			}
			again, err := exec.Command("nix-store", "--dump", root).Output()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(again, dump) {
				t.Error("the unpacked tree dumps to another archive")
			}
			for _, n := range []int{0, 7, 8, len(dump) / 2, len(dump) - 1} {
				if err := unpack(bytes.NewReader(dump[:n]), filepath.Join(t.TempDir(), "x")); err == nil {
					t.Errorf("accepted the first %d of %d bytes", n, len(dump))
				}
			}
		})
	}
}

func TestReadNARRefusesNonZeroPadding(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var dump bytes.Buffer
	if err := store.DumpPath(&dump, file); err != nil {
		t.Fatal(err)
	}
	one := []byte("\x01\x00\x00\x00\x00\x00\x00\x00x\x00")
	bad := bytes.Replace(dump.Bytes(), one, append(one[:9:9], 1), 1)
	if bytes.Equal(bad, dump.Bytes()) {
		t.Fatal("found no padding to change")
	}
	if err := unpack(bytes.NewReader(bad), filepath.Join(t.TempDir(), "x")); err == nil {
		t.Error("accepted padding that is not zero")
	}
}

func TestStorePathForTextMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	cfg := store.Config{}
	first, err := cfg.StorePathForText("a", "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := cfg.StorePathForText("b.txt", "one\nline "+first, first)
	if err != nil {
		t.Fatal(err)
	}
	// References count in order and once.
	third, err := cfg.StorePathForText("c", second+first, second, first, second)
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("nix-instantiate", "--eval", "--strict", "-E", `with builtins; let
	  a = toFile "a" "";
	  b = toFile "b.txt" "one\nline ${a}";
	in concatStringsSep " " [ a b (toFile "c" "${b}${a}") ]`).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join([]string{first, second, third}, " "), strings.Trim(strings.TrimSpace(string(out)), `"`); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestCheckNameMatchesNix(t *testing.T) {
	oracle.RequireNix224(t)
	for _, name := range []string{
		"a", "", ".", "..", ".a", ".-a", "..-a", "...", "...-a", "a b", "a/b", "é", "a+b?c=d_e.f-g", "~",
		strings.Repeat("n", 211), strings.Repeat("n", 212),
	} {
		expr := fmt.Sprintf("builtins.toFile %s \"\"", strconv.Quote(name))
		out, err := exec.Command("nix-instantiate", "--eval", "-E", expr).CombinedOutput()
		if got := store.CheckName(name); (got == nil) != (err == nil) {
			t.Errorf("CheckName(%q) = %v, Nix: %s", name, got, out)
		}
	}
}

func TestCopyPathToStoreReplacesWhole(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(filepath.Join(src, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "dir", "run"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("dir/run", filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	// A read-only leftover of a broken object is in the way.
	storeDir := filepath.Join(t.TempDir(), "store")
	dst := filepath.Join(storeDir, "x")
	if err := os.MkdirAll(filepath.Join(dst, "old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "old", "file"), nil, 0o444); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(dst, "old"), dst} {
		if err := os.Chmod(dir, 0o555); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CopyPathToStore(src, dst); err != nil {
		t.Fatal(err)
	}
	want, err := store.RecursivePathHash(src)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := store.RecursivePathHash(dst); err != nil || got != want {
		t.Errorf("hash of the copy %s, %v, want %s", got, err, want)
	}
	if err := store.WriteTextToStore(dst, "text"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "text" {
		t.Errorf("text %q, %v", got, err)
	}
	if left, err := os.ReadDir(storeDir); err != nil || len(left) != 1 {
		t.Errorf("left behind: %v, %v", left, err)
	}
}
