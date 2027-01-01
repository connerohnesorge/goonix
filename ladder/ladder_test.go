package ladder_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/drvdiff"
	"github.com/connerohnesorge/goonix/internal/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

func ladderRoot(t *testing.T) string {
	t.Helper()
	testutil.NixpkgsPath(t)
	return testutil.ModuleRoot(t)
}

// TestLadderMatchesNix evaluates each step on the way to a package of nixpkgs.
// The derivation must be the one that Nix gives, now and when the golden file was
// written.
func TestLadderMatchesNix(t *testing.T) {
	lay := oracle.MustLayout(t)
	root := ladderRoot(t)
	for _, step := range []string{"input_drv", "tofile", "stdenv_nocc", "hello", "curl"} {
		t.Run(step, func(t *testing.T) {
			golden, err := os.ReadFile(filepath.Join(root, "testdata", "golden", step+".drvPath"))
			if err != nil {
				t.Fatal(err)
			}
			want := strings.TrimSpace(string(golden))
			src := "import " + filepath.Join(root, "testdata", "ladder", step+".nix")
			if nix := lay.EvalRaw(t, src); nix != want {
				t.Errorf("the golden file has %s, Nix gives %s", want, nix)
			}
			ev, got := drvPathOf(t, lay, src)
			if got != want {
				diff, err := firstDifference(ev, lay, src, got)
				t.Fatalf("goonix gives %s, want %s\n%s%v", got, want, diff, err)
			}
		})
	}
}

// drvPathOf evaluates src to the path of a derivation.
func drvPathOf(t *testing.T, lay oracle.Layout, src string) (*eval.Evaluator, string) {
	t.Helper()
	ev := eval.NewEvaluator()
	ev.NixPath.PrependEntries("nixpkgs=" + lay.Nixpkgs)
	ev.NixPath.PrependEntries("nix=" + lay.Nix)
	expr, err := ev.ParseString(src)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ev.Eval(expr)
	if err == nil {
		v, err = ev.ForceValue(v)
	}
	if err != nil {
		t.Fatal(err)
	}
	if v.Kind != eval.VKString {
		t.Fatalf("%s is a %v, want a string", src, v.Kind)
	}
	return ev, v.Text()
}

// firstDifference describes the first .drv that differs while its inputs do not,
// in the closures of got and of the drvPath that src gives with Nix.
func firstDifference(ev *eval.Evaluator, lay oracle.Layout, src, got string) (string, error) {
	// Evaluation alone writes no .drv.
	cmd := exec.Command("nix-instantiate", append(lay.InstantiateArgs(), "--eval", "--read-write-mode", "-E", src)...)
	cmd.Env = oracle.HermeticEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	want := strings.Trim(strings.TrimSpace(string(out)), `"`)
	return drvdiff.First(want, got, func(p string) (*store.Derivation, error) {
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return store.ReadDerivation(f)
	}, ev.Derivation)
}

func TestFirstDifferenceIsShown(t *testing.T) {
	lay := oracle.MustLayout(t)
	const top = `(derivation { name = "top"; system = "s"; builder = "b"; dep = derivation { name = "dep"; system = "s"; builder = "%s"; }; }).drvPath`
	ev, got := drvPathOf(t, lay, fmt.Sprintf(top, "other"))
	diff, err := firstDifference(ev, lay, fmt.Sprintf(top, "nix"+t.TempDir()), got)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff, "-dep.drv") || !strings.Contains(diff, "other") {
		t.Errorf("the difference is in the builder of dep, not in\n%s", diff)
	}
}
