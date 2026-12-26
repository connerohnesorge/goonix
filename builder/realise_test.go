package builder_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/connerohnesorge/goonix/builder"
	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
)

// fakeSubstituter has exactly the paths in have.
type fakeSubstituter struct {
	have map[string]string

	mu    sync.Mutex
	asked []string
}

func (f *fakeSubstituter) TrySubstitute(_ context.Context, st *local.Store, p string) (bool, error) {
	f.mu.Lock()
	f.asked = append(f.asked, p)
	f.mu.Unlock()
	body, ok := f.have[p]
	if !ok {
		return false, nil
	}
	phys := local.PhysicalPath(st.Root, p)
	if err := os.WriteFile(phys, []byte(body), 0o444); err != nil {
		return false, err
	}
	h, n, err := local.NarHashAndSize(phys)
	if err != nil {
		return false, err
	}
	return true, st.RegisterValidPath(p, h, n, nil)
}

// When the root's outputs can be substituted, Nix never realises the root's
// inputs. The input here fails if it is ever built, and the substituter must
// not be asked for it.
func TestRealiseSubstitutableRootSkipsInputs(t *testing.T) {
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	expr := `let
	  dep = derivation { name = "never-built"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "exit 1" ]; };
	in derivation { name = "top"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo ${dep} > $out" ]; }`
	ev := eval.NewEvaluator().WithEffects(eval.IOEffects{})
	parsed, err := parser.ParseString(expr)
	if err != nil {
		t.Fatal(err)
	}
	val, err := ev.EvalWithBuiltins(parsed)
	if err != nil {
		t.Fatal(err)
	}
	fv, err := ev.ForceValue(val)
	if err != nil {
		t.Fatal(err)
	}
	drvPath, err := eval.ForceStrictDrvPath(ev, fv)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeRegisteredClosure(st, ev, drvPath, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	gd, ok := ev.RegisteredDerivation(drvPath)
	if !ok {
		t.Fatal(errNotRegistered)
	}
	outs, err := store.LogicalOutputPaths(gd)
	if err != nil {
		t.Fatal(err)
	}
	sub := &fakeSubstituter{have: map[string]string{outs["out"]: "cached\n"}}
	b := &builder.Builder{Store: st, Config: builder.Config{Substituter: sub}}
	if err := b.BuildRealisation(drvPath); err != nil {
		t.Fatal(err)
	}
	if len(sub.asked) != 1 || sub.asked[0] != outs["out"] {
		t.Fatalf("substituter asked for %v, want only %s", sub.asked, outs["out"])
	}
	body, err := os.ReadFile(local.PhysicalPath(st.Root, outs["out"]))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "cached\n" {
		t.Fatalf("out %q", body)
	}
	entries, err := filepath.Glob(filepath.Join(st.Root, "store", "*-never-built"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("input was built: %v", entries)
	}
}

// Nix does not ask a cache for a derivation that sets allowSubstitutes to false,
// unless always-allow-substitutes is set.
func TestRealiseWithoutSubstitutes(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the derivations are for x86_64-linux")
	}
	if !userMountNSAvailable() {
		t.Skip("no user namespaces")
	}
	t.Setenv("NIX_CONF_DIR", t.TempDir())
	for _, tc := range []struct {
		attrs, config string
		asked         int
	}{
		{`args = [ "-c" "echo > $out" ];`, "", 1},
		{`args = [ "-c" "echo > $out" ]; allowSubstitutes = false;`, "", 0},
		{`args = [ "-c" "echo > $out" ]; allowSubstitutes = false;`, "always-allow-substitutes = true", 1},
		{`args = [ "-c" "echo > $0" (builtins.placeholder "out") ]; __structuredAttrs = true; allowSubstitutes = false;`, "", 0},
		{`args = [ "-c" "echo > $0" (builtins.placeholder "out") ]; __structuredAttrs = true; allowSubstitutes = true;`, "", 1},
	} {
		t.Setenv("NIX_CONFIG", tc.config)
		sub := &fakeSubstituter{}
		got := goonixBuiltPaths(t, t.TempDir(), `builtins.derivationStrict { name = "x"; system = "x86_64-linux"; builder = "/bin/sh"; `+tc.attrs+` }`, sub)
		if got.err != "" {
			t.Fatal(got.err)
		}
		if len(sub.asked) != tc.asked {
			t.Errorf("%s %s: the cache was asked for %v", tc.attrs, tc.config, sub.asked)
		}
	}
}

func TestRelaxedSandboxIsRefused(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the derivations are for x86_64-linux")
	}
	t.Setenv("NIX_CONFIG", "build-use-sandbox = relaxed")
	got := goonixBuiltPaths(t, t.TempDir(), `builtins.derivationStrict { name = "x"; system = "x86_64-linux"; builder = "/bin/sh"; __noChroot = true; }`, nil)
	if !strings.Contains(got.err, "goonix always builds in a sandbox") {
		t.Errorf("error %q", got.err)
	}
}
