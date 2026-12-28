//go:build windows

package builder_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store/local"
)

// A cmd.exe /c builder runs through the shell with its arguments joined, as
// NovaNix runs it, and writes the physical output path it is given.
func TestNativeCmdBuilderWritesOut(t *testing.T) {
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = realiseAttrs(t, st, `{
	  name = "cmd-out";
	  system = "x86_64-windows";
	  builder = "C:\\Windows\\System32\\cmd.exe";
	  args = [ "/c" "echo hi> %out%" ];
	}`, false)
	if err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(st.Root, "store", "*-cmd-out"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("outputs %v %v", matches, err)
	}
	body, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "hi\r\n" {
		t.Fatalf("out %q", body)
	}
}

// A builder that exits zero without writing $out fails the build.
func TestNativeBuilderMissingOutputFails(t *testing.T) {
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = realiseAttrs(t, st, `{
	  name = "no-out";
	  system = "x86_64-windows";
	  builder = "C:\\Windows\\System32\\cmd.exe";
	  args = [ "/c" "exit 0" ];
	}`, false)
	if err == nil || !strings.Contains(err.Error(), "failed to produce output path for output 'out'") {
		t.Fatalf("err %v", err)
	}
}

// A derivation for another system is refused before anything runs.
func TestNativeBuilderRefusesForeignSystem(t *testing.T) {
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = realiseAttrs(t, st, `{
	  name = "linux-only";
	  system = "x86_64-linux";
	  builder = "/bin/sh";
	  args = [ "-c" "echo hi > $out" ];
	}`, false)
	if err == nil || !strings.Contains(err.Error(), "a 'x86_64-linux' with features {} is required") {
		t.Fatalf("err %v", err)
	}
}

// A relative store root still gives the builder absolute output paths.
func TestNativeBuilderRelativeStoreRoot(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })
	st, err := local.OpenStore("rel")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = realiseAttrs(t, st, `{
	  name = "rel-out";
	  system = "x86_64-windows";
	  builder = "C:\\Windows\\System32\\cmd.exe";
	  args = [ "/c" "echo hi> %out%" ];
	}`, false)
	if err != nil {
		t.Fatal(err)
	}
}

// Builds of one derivation for two stores have the same build directory, which
// is named after the output, and take turns.
func TestNativeBuildsOfOneOutputTakeTurns(t *testing.T) {
	var wg sync.WaitGroup
	for i := range 2 {
		st, err := local.OpenStore(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := realiseAttrs(t, st, `{
			  name = "turns";
			  system = "x86_64-windows";
			  builder = "C:\\Windows\\System32\\cmd.exe";
			  args = [ "/c" "(if exist mine exit 3)" "&" "(echo hi)> mine" "&" "C:\\Windows\\System32\\ping.exe -n 3 127.0.0.1 >nul" "&" "type mine> %out%" ];
			}`, false)
			if err != nil {
				t.Errorf("build %d: %v", i, err)
				return
			}
			matches, _ := filepath.Glob(filepath.Join(st.Root, "store", "*-turns"))
			if len(matches) != 1 {
				t.Errorf("build %d: outputs %v", i, matches)
				return
			}
			if body, err := os.ReadFile(matches[0]); err != nil || string(body) != "hi\r\n" {
				t.Errorf("build %d: out %q, %v", i, body, err)
			}
		}()
	}
	wg.Wait()
}
