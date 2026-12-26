package main

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
)

// buildRig runs goonix build in one store. Builds use /bin/sh in the sandbox.
type buildRig struct {
	t          *testing.T
	bin, store string
	args       []string
}

func newBuildRig(t *testing.T) *buildRig {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("needs the Linux sandbox")
	}
	if err := exec.Command("unshare", "-rmp", "--fork", "true").Run(); err != nil {
		t.Skip("user namespace unavailable")
	}
	dir := t.TempDir()
	r := &buildRig{t: t, bin: filepath.Join(dir, "goonix"), store: filepath.Join(dir, "root")}
	if out, err := exec.Command("go", "build", "-o", r.bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	t.Cleanup(func() { _ = local.RemoveStoreTree(filepath.Join(r.store, "store")) })
	// No test here may depend on a cache.
	r.args = []string{"--substituter", "file:///nonexistent"}
	return r
}

// build evaluates and builds expr, and returns the printed output paths by
// output name together with everything goonix printed.
func (r *buildRig) build(expr string) (map[string]string, string, error) {
	r.t.Helper()
	file := filepath.Join(r.t.TempDir(), "t.nix")
	if err := os.WriteFile(file, []byte(expr), 0o644); err != nil {
		r.t.Fatal(err)
	}
	args := append([]string{"build", "--store", r.store}, r.args...)
	out, err := exec.Command(r.bin, append(args, file)...).CombinedOutput()
	paths := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if name, p, ok := strings.Cut(line, "=/nix/store/"); ok && !strings.Contains(name, " ") {
			paths[name] = "/nix/store/" + p
		}
	}
	return paths, string(out), err
}

func (r *buildRig) mustBuild(expr string) map[string]string {
	r.t.Helper()
	paths, out, err := r.build(expr)
	if err != nil {
		r.t.Fatalf("goonix build: %v\n%s", err, out)
	}
	return paths
}

func (r *buildRig) phys(logical string) string { return local.PhysicalPath(r.store, logical) }

func (r *buildRig) read(logical string) string {
	r.t.Helper()
	b, err := os.ReadFile(r.phys(logical))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

func (r *buildRig) open() *local.Store {
	r.t.Helper()
	st, err := local.OpenStore(r.store)
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { st.Close() })
	return st
}

// Files evaluation adds to the store are valid paths with references: a
// builder can follow a reference between them, and an output that mentions
// one refers to it. Nix gives the same paths and references.
func TestBuildRegistersEvalTimeStorePaths(t *testing.T) {
	r := newBuildRig(t)
	expr := `let
	  a = builtins.toFile "a.txt" "from a\n";
	  b = builtins.toFile "b.txt" "${a}\n";
	in derivation {
	  name = "refs"; system = "x86_64-linux"; builder = "/bin/sh";
	  args = [ "-c" "read p < ${b}; read l < $p; echo \"$l ${b}\" > $out" ];
	}`
	out := r.mustBuild(expr)["out"]
	body := r.read(out)
	if !strings.HasPrefix(body, "from a /nix/store/") {
		t.Fatalf("out %q", body)
	}
	b := strings.Fields(body)[2]
	st := r.open()
	refs, err := st.QueryReferences(out)
	if err != nil || !slices.Equal(refs, []string{b}) {
		t.Errorf("references of out: %q %v, want %q", refs, err, b)
	}
	refs, err = st.QueryReferences(b)
	if err != nil || len(refs) != 1 || !strings.HasSuffix(refs[0], "-a.txt") {
		t.Errorf("references of b.txt: %q %v, want a.txt", refs, err)
	}

	if _, err := exec.LookPath("nix-instantiate"); err != nil {
		t.Skip("no nix-instantiate")
	}
	want, err := exec.Command("nix-instantiate", "--eval", "-E", "("+expr+").outPath").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%q", out); got != strings.TrimSpace(string(want)) {
		t.Errorf("out path %s, Nix has %s", got, want)
	}
}

// A copy that an interrupted run left half done is not taken for the source.
func TestBuildReplacesPartialSource(t *testing.T) {
	r := newBuildRig(t)
	src := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"one", "two"} {
		if err := os.WriteFile(filepath.Join(src, f), []byte(f+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	logical, err := store.Config{}.StorePathForFilesystemPath(src, "src")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(r.phys(logical), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.phys(logical), "one"), []byte("on"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := r.mustBuild(`derivation {
	  name = "src-user"; system = "x86_64-linux"; builder = "/bin/sh";
	  args = [ "-c" "read a < ${` + src + `}/one; read b < ${` + src + `}/two; echo $a $b > $out" ];
	}`)["out"]
	if got := r.read(out); got != "one two\n" {
		t.Errorf("out %q", got)
	}
}

// Nix files in the host's own /nix/store can be read while building into
// another store.
func TestBuildEvaluatesFilesInHostStore(t *testing.T) {
	r := newBuildRig(t)
	if _, err := exec.LookPath("nix-store"); err != nil {
		t.Skip("no nix-store")
	}
	dir := filepath.Join(t.TempDir(), "host-src")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "marker"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	added, err := exec.Command("nix-store", "--add", dir).Output()
	if err != nil {
		t.Fatal(err)
	}
	host := strings.TrimSpace(string(added))
	out := r.mustBuild(`derivation {
	  name = "host"; system = "x86_64-linux"; builder = "/bin/sh";
	  args = [ "-c" "echo $text > $out" ];
	  text = builtins.toJSON [ (builtins.pathExists "` + host + `/marker") (builtins.attrNames (builtins.readDir "` + host + `")) ];
	}`)["out"]
	if got := r.read(out); got != "[true,[\"marker\"]]\n" {
		t.Errorf("out %q", got)
	}
}

const zeroSHA256 = "0000000000000000000000000000000000000000000000000000000000000000"

// A fixed-output build with the wrong hash fails every time, and its output
// never becomes valid.
func TestBuildWrongFixedHashFailsTwice(t *testing.T) {
	r := newBuildRig(t)
	for range 2 {
		_, out, err := r.build(`derivation {
		  name = "bad-fod"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo hi > $out" ];
		  outputHashMode = "flat"; outputHashAlgo = "sha256"; outputHash = "` + zeroSHA256 + `";
		}`)
		if err == nil || !strings.Contains(out, "hash mismatch in fixed-output derivation") {
			t.Fatalf("err %v\n%s", err, out)
		}
	}
}

// When one output is valid and another is not, the build adds only the
// missing one, whether the builder succeeds or fails.
func TestBuildKeepsValidOutputs(t *testing.T) {
	for _, tc := range []struct{ name, end string }{{"success", ""}, {"failure", "; exit 1"}} {
		t.Run(tc.name, func(t *testing.T) {
			r := newBuildRig(t)
			expr := `derivation {
			  name = "two"; system = "x86_64-linux"; builder = "/bin/sh"; outputs = [ "out" "dev" ];
			  args = [ "-c" "echo new > $out; echo new > $dev` + tc.end + `" ];
			}`
			instantiated, err := exec.Command(r.bin, "eval", "-A", "all", writeNix(t, "{ all = let d = "+expr+`; in "${d.out} ${d.dev}"; }`)).CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, instantiated)
			}
			paths := strings.Fields(string(instantiated))
			st := r.open()
			if err := os.WriteFile(r.phys(paths[0]), []byte("old\n"), 0o444); err != nil {
				t.Fatal(err)
			}
			hash, size, err := local.NarHashAndSize(r.phys(paths[0]))
			if err != nil {
				t.Fatal(err)
			}
			if err := st.RegisterValidPath(paths[0], hash, size, nil); err != nil {
				t.Fatal(err)
			}
			_, out, err := r.build(expr)
			if (err != nil) != (tc.end != "") {
				t.Fatalf("goonix build: %v\n%s", err, out)
			}
			if got := r.read(paths[0]); got != "old\n" {
				t.Errorf("valid output is now %q", got)
			}
			if err == nil {
				if got := r.read(paths[1]); got != "new\n" {
					t.Errorf("missing output is %q", got)
				}
			}
		})
	}
}

func writeNix(t *testing.T, expr string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "t.nix")
	if err := os.WriteFile(file, []byte(expr), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// <nix/fetchurl.nix> with executable = true makes the output the file itself,
// executable, hashed as a NAR. nixpkgs gets its bootstrap busybox this way.
func TestBuildFetchurlExecutable(t *testing.T) {
	r := newBuildRig(t)
	src := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(src, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	var nar bytes.Buffer
	if err := store.DumpPath(&nar, src); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(nar.Bytes())
	fetch := `import <nix/fetchurl.nix> {
	  name = "tool"; url = "file://` + src + `"; executable = true; sha256 = "` + hex.EncodeToString(sum[:]) + `";
	}`
	// A link that is in the way is replaced and not written through.
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	listed, err := exec.Command(r.bin, "eval", writeNix(t, "\"${"+fetch+"}\"")).Output()
	if err != nil {
		t.Fatal(err)
	}
	r.open()
	if err := os.Symlink(victim, r.phys(strings.TrimSpace(string(listed)))); err != nil {
		t.Fatal(err)
	}
	out := r.mustBuild(fetch)["out"]
	if b, err := os.ReadFile(victim); err != nil || string(b) != "mine" {
		t.Errorf("file outside the store is now %q (%v)", b, err)
	}
	fi, err := os.Lstat(r.phys(out))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode() != 0o555 {
		t.Errorf("mode %v, want an executable file", fi.Mode())
	}
}

// builtin:unpack checks a fixed-output hash, has one output, and reads only
// files that are inputs of the derivation.
func TestBuildUnpackRefusals(t *testing.T) {
	r := newBuildRig(t)
	dir := t.TempDir()
	archive := filepath.Join(dir, "a.tar")
	writeTar(t, archive, &tar.Header{Name: "f", Typeflag: tar.TypeReg, Mode: 0o644})
	loop := filepath.Join(dir, "loop.tar")
	writeTar(t, loop, &tar.Header{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o755}, &tar.Header{Name: "d/self", Typeflag: tar.TypeSymlink, Linkname: "."})
	link := filepath.Join(dir, "link.tar")
	if err := os.Symlink(archive, link); err != nil {
		t.Fatal(err)
	}
	// Evaluation stores what a link points to, so the link itself is added here.
	storedLink, err := r.open().AddToStoreRecursive(link, "link.tar")
	if err != nil {
		t.Fatal(err)
	}

	unpack := func(name, srcs, extra string) string {
		return `derivation { name = "` + name + `"; system = "builtin"; builder = "builtin:unpack"; srcs = ` + srcs + `; ` + extra + ` }`
	}
	r.mustBuild(unpack("good", `"${`+archive+`}"`, ""))
	for _, tc := range []struct{ name, expr, want string }{
		{"wrong hash", unpack("bad-hash", `"${`+archive+`}"`, `outputHashMode = "recursive"; outputHashAlgo = "sha256"; outputHash = "`+zeroSHA256+`";`), "hash mismatch"},
		{"two outputs", unpack("two-outs", `"${`+archive+`}"`, `outputs = [ "out" "dev" ];`), "only the output 'out'"},
		{"undeclared source", unpack("undeclared", `builtins.unsafeDiscardStringContext "${`+archive+`}"`, ""), "not an input"},
		{"symlink source", unpack("symlink", `builtins.storePath "`+storedLink+`"`, ""), "not a regular file"},
		{"link to its own directory", unpack("loop", `"${`+loop+`}"`, ""), "contains it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, out, err := r.build(tc.expr)
			if err == nil || !strings.Contains(out, tc.want) {
				t.Errorf("err %v, want %q in\n%s", err, tc.want, out)
			}
		})
	}
}

func writeTar(t *testing.T, path string, hdrs ...*tar.Header) {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range hdrs {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Builds that start together in one store all see the whole source.
func TestBuildConcurrentRunsShareSource(t *testing.T) {
	r := newBuildRig(t)
	src := filepath.Join(t.TempDir(), "big")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	const files = 400
	for i := range files {
		if err := os.WriteFile(filepath.Join(src, fmt.Sprint(i)), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for i := range 6 {
		// Half of them build the same derivation.
		file := writeNix(t, fmt.Sprintf(`derivation {
		  name = "count-%d"; system = "x86_64-linux"; builder = "/bin/sh"; src = %s;
		  args = [ "-c" "n=0; for f in $src/*; do read l < $f && n=$((n+1)); done; echo $n > $out" ];
		}`, i/2, src))
		wg.Add(1)
		go func() {
			defer wg.Done()
			args := append([]string{"build", "--store", r.store}, r.args...)
			out, err := exec.Command(r.bin, append(args, file)...).CombinedOutput()
			if err != nil {
				t.Errorf("goonix build: %v\n%s", err, out)
				return
			}
			p := strings.TrimPrefix(strings.TrimSpace(string(out[bytes.LastIndex(out, []byte("out=/nix")):])), "out=")
			if body, err := os.ReadFile(r.phys(p)); err != nil || string(body) != fmt.Sprintln(files) {
				t.Errorf("builder saw %q files (%v), want %d", body, err, files)
			}
		}()
	}
	wg.Wait()
}

// A path that is registered but gone from disk is written again.
func TestBuildRestoresDeletedSource(t *testing.T) {
	r := newBuildRig(t)
	src := filepath.Join(t.TempDir(), "src.txt")
	if err := os.WriteFile(src, []byte("hi\n"), 0o645); err != nil {
		t.Fatal(err)
	}
	expr := func(name string) string {
		return `derivation { name = "` + name + `"; system = "x86_64-linux"; builder = "/bin/sh"; src = ` + src + `;
		  args = [ "-c" "read l < $src; [ -x $src ] && l=$l-exec; echo $l > $out" ]; }`
	}
	// Mode 0645 is not executable to Nix, which looks at the owner bit.
	if got := r.read(r.mustBuild(expr("first"))["out"]); got != "hi\n" {
		t.Errorf("out %q", got)
	}
	logical, err := store.Config{}.StorePathForFilesystemPath(src, "src.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(r.phys(logical)); err != nil {
		t.Fatal(err)
	}
	if got := r.read(r.mustBuild(expr("second"))["out"]); got != "hi\n" {
		t.Errorf("out %q", got)
	}
}

// gc waits for a build that is still evaluating.
func TestGCWaitsForEvaluation(t *testing.T) {
	r := newBuildRig(t)
	st := r.open()
	fifo := filepath.Join(t.TempDir(), "fifo")
	if err := exec.Command("mkfifo", fifo).Run(); err != nil {
		t.Skip("no mkfifo")
	}
	file := writeNix(t, `derivation { name = "slow-eval"; system = "x86_64-linux"; builder = "/bin/sh";
	  text = builtins.readFile `+fifo+`; args = [ "-c" "echo $text > $out" ]; }`)
	args := append([]string{"build", "--store", r.store}, r.args...)
	build := exec.Command(r.bin, append(args, file)...)
	if err := build.Start(); err != nil {
		t.Fatal(err)
	}
	// Opening the fifo for writing returns once evaluation reads it.
	w, err := os.OpenFile(fifo, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	collected := make(chan error, 1)
	go func() {
		_, err := st.CollectGarbage()
		collected <- err
	}()
	select {
	case err := <-collected:
		t.Errorf("gc finished during evaluation (%v)", err)
	case <-time.After(500 * time.Millisecond):
	}
	if _, err := w.WriteString("done"); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if err := build.Wait(); err != nil {
		t.Error(err)
	}
	if err := <-collected; err != nil {
		t.Error(err)
	}
}

// Quotes, backslashes and line breaks in arguments survive the .drv file.
func TestBuildArgumentEscapes(t *testing.T) {
	r := newBuildRig(t)
	out := r.mustBuild(`derivation { name = "args"; system = "x86_64-linux"; builder = "/bin/sh";
	  args = [ "-c" "printf '%s' \"$1\" > $out" "x" "a\"b\\n\n\t\\" ]; }`)["out"]
	if got, want := r.read(out), "a\"b\\n\n\t\\"; got != want {
		t.Errorf("argument is %q, want %q", got, want)
	}
}

// An output that is registered but gone from disk is built again.
func TestBuildRestoresDeletedOutput(t *testing.T) {
	r := newBuildRig(t)
	const expr = `derivation { name = "again"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo hi > $out" ]; }`
	out := r.mustBuild(expr)["out"]
	if err := os.Remove(r.phys(out)); err != nil {
		t.Fatal(err)
	}
	if got := r.read(r.mustBuild(expr)["out"]); got != "hi\n" {
		t.Errorf("out %q", got)
	}
}

func TestBuildStructuredFixedOutput(t *testing.T) {
	r := newBuildRig(t)
	f := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(f, []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var nar bytes.Buffer
	if err := store.DumpPath(&nar, f); err != nil {
		t.Fatal(err)
	}
	recursive, flat := sha256.Sum256(nar.Bytes()), sha256.Sum256([]byte("hi\n"))
	for mode, sum := range map[string][32]byte{"recursive": recursive, "flat": flat} {
		// The attributes are written for bash, which the sandbox does not have.
		out := r.mustBuild(`derivation { name = "fixed"; system = "x86_64-linux"; builder = "/bin/sh"; __structuredAttrs = true;
		  outputHashMode = "` + mode + `"; outputHash = "sha256:` + hex.EncodeToString(sum[:]) + `";
		  args = [ "-c" ''
		    while read -r l; do case "$l" in *"['out']='"*) p=''${l#*"['out']='"}; p=''${p%%"'"*}; esac; done < /build/.attrs.sh
		    echo hi > "$p"
		  '' ]; }`)["out"]
		if got := r.read(out); got != "hi\n" {
			t.Errorf("%s: out %q", mode, got)
		}
	}
}
