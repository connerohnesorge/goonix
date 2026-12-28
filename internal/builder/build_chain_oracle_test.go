package builder_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store/local"
)

func TestBuildChainQuotedArgsMatchesNixBuild(t *testing.T) {
	if _, err := exec.LookPath("nix-build"); err != nil {
		t.Skip("no nix-build")
	}
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	if _, err := exec.LookPath("nix-store"); err != nil {
		t.Skip("no nix-store")
	}

	bottomAttrs := `{ name = "chain-bottom"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo bottom > $out" ]; }`
	topAttrs := `let bottom = builtins.derivationStrict ` + bottomAttrs + `; in builtins.derivationStrict {
	  name = "chain-top";
	  system = "x86_64-linux";
	  builder = "/bin/sh";
	  args = [
	    "-c"
	    "while IFS= read -r line || [ -n \"$line\" ]; do printf \"%s\\n\" \"$line\"; done < ${bottom.out} > $out; printf \"%s\" \"tab\\tquote\" >> $out"
	  ];
	}`
	envAttrs := `{ name = "chain-env"; system = "x86_64-linux"; builder = "/bin/sh"; args = [
	  "-c" "echo env > $out"
	  "\"quoted\""
	  "back\\\\slash"
	  "tab\tchar"
	  "line\nbreak"
	]; }`

	lay := oracle.MustLayout(t)
	wantBottom := lay.EvalRaw(t, `(builtins.derivationStrict `+bottomAttrs+`).out`)
	wantTop := lay.EvalRaw(t, `(`+topAttrs+`).out`)
	wantEnv := lay.EvalRaw(t, `(builtins.derivationStrict `+envAttrs+`).out`)

	goRoot := t.TempDir()
	st, err := local.OpenStore(goRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	goBottom, err := buildStrictEval(t, st, `builtins.derivationStrict `+bottomAttrs)
	if err != nil {
		t.Fatal(err)
	}
	goTop, err := buildStrictEval(t, st, topAttrs)
	if err != nil {
		t.Fatal(err)
	}
	goEnv, err := buildStrictEval(t, st, `builtins.derivationStrict `+envAttrs)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name     string
		want     string
		got      string
		buildNix func(root string) string
	}{
		{"bottom", wantBottom, goBottom, func(r string) string { return oracle.NixBuildExpr(t, r, "derivation "+bottomAttrs) }},
		{"top", wantTop, goTop, func(r string) string { return oracle.NixBuildExpr(t, r, topBuildExpr(bottomAttrs)) }},
		{"env", wantEnv, goEnv, func(r string) string { return oracle.NixBuildExpr(t, r, "derivation "+envAttrs) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("out path go=%q nix-eval=%q", tc.got, tc.want)
			}
			nixRoot := t.TempDir()
			nixOut := tc.buildNix(nixRoot)
			if nixOut != tc.want {
				t.Fatalf("nix-build out=%q eval=%q", nixOut, tc.want)
			}
			compareNarDump(t, nixRoot, nixOut, goRoot, tc.got)
		})
	}
}

func topBuildExpr(bottomAttrs string) string {
	return `let bottom = derivation ` + bottomAttrs + `; in derivation {
	  name = "chain-top";
	  system = "x86_64-linux";
	  builder = "/bin/sh";
	  args = [
	    "-c"
	    "while IFS= read -r line || [ -n \"$line\" ]; do printf \"%s\\n\" \"$line\"; done < ${bottom} > $out; printf \"%s\" \"tab\\tquote\" >> $out"
	  ];
	}`
}

func compareNarDump(t *testing.T, nixStoreRoot, nixOut, goStoreRoot, goOut string) {
	t.Helper()
	goPhys := local.PhysicalPath(goStoreRoot, goOut)
	nixPhys := filepath.Join(nixStoreRoot, "nix", "store", filepath.Base(nixOut))
	goInfo, errGo := os.Stat(goPhys)
	nixInfo, errNix := os.Stat(nixPhys)
	if errGo != nil || errNix != nil {
		t.Fatalf("stat outputs: go=%v nix=%v", errGo, errNix)
	}
	if goInfo.IsDir() != nixInfo.IsDir() {
		t.Fatalf("output kind mismatch go dir=%v nix dir=%v", goInfo.IsDir(), nixInfo.IsDir())
	}
	if !goInfo.IsDir() {
		gb, err := os.ReadFile(goPhys)
		if err != nil {
			t.Fatal(err)
		}
		nb, err := os.ReadFile(nixPhys)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gb, nb) {
			t.Fatalf("flat output mismatch go=%q nix=%q", gb, nb)
		}
		return
	}
	wantHash, _, err := local.NarHashAndSize(nixPhys)
	if err != nil {
		t.Fatal(err)
	}
	gotHash, _, err := local.NarHashAndSize(goPhys)
	if err != nil {
		t.Fatal(err)
	}
	if gotHash != wantHash {
		t.Fatalf("NAR hash go=%s nix=%s", gotHash, wantHash)
	}
}
