// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package builder_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/store/local"
)

// buildProbe compiles testdata/probe. It has to run in a sandbox without any
// library.
func buildProbe(t *testing.T) string {
	t.Helper()
	probe := filepath.Join(t.TempDir(), "probe")
	cmd := exec.Command("go", "build", "-trimpath", "-o", probe, "testdata/probe/main.go")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return probe
}

// The builder sees the same process, environment and files in goonix as in
// Nix.
func TestSandboxLooksLikeNix(t *testing.T) {
	if _, err := exec.LookPath("nix-store"); err != nil {
		t.Skip("no nix-store")
	}
	probe := buildProbe(t)
	source := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(source, []byte("source\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Nix gets this variable from the test, and not these certificates.
	t.Setenv("LANG", "from the caller")
	t.Setenv("NIX_SSL_CERT_FILE", "")
	t.Setenv("SSL_CERT_FILE", "")

	for name, attrs := range map[string]string{
		"plain": `args = [ "a b" "" (builtins.placeholder "out") ]; input = ` + source + `;`,
		"own variables": `PATH = "/p"; HOME = "/h"; NIX_STORE = "/s"; NIX_BUILD_CORES = "7"; TERM = "vt100";
			TMPDIR = "/t"; PWD = "/w"; NIX_BUILD_TOP = "/b"; NIX_LOG_FD = "9"; NIX_OUTPUT_CHECKED = "no";
			impureEnvVars = "LANG";`,
		"pass as file":          `passAsFile = [ "big" "place" ]; big = "text"; place = builtins.placeholder "out";`,
		"structured attributes": `__structuredAttrs = true; out = builtins.placeholder "out"; list = [ 1 "two" ];`,
		"32 bit":                `system = "i686-linux";`,
		"undeclared output":     `input = two.a;`,
		"fixed output": `impureEnvVars = [ "LANG" "GOONIX_TEST_UNSET" ];
			outputHashAlgo = "sha256"; outputHash = "";`,
	} {
		t.Run(name, func(t *testing.T) {
			expr := `let
			  two = builtins.derivationStrict {
			    name = "two"; system = "x86_64-linux"; builder = "/bin/sh"; outputs = [ "a" "b" ];
			    args = [ "-c" "echo a > $a; echo b > $b" ];
			  };
			in builtins.derivationStrict ({
			  name = "probe"; system = "x86_64-linux"; builder = "${` + probe + `}";
			} // {` + attrs + `})`
			if name == "structured attributes" {
				// The probe finds its output in the environment.
				expr = strings.Replace(expr, `builder = "${`+probe+`}";`,
					`builder = "/bin/sh"; args = [ "-c" "out=$0 exec ${`+probe+`}" (builtins.placeholder "out") ];`, 1)
			}
			goRoot, nixRoot := t.TempDir(), t.TempDir()
			st, err := local.OpenStore(goRoot)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			for _, f := range []string{probe, source} {
				if _, err := st.AddToStoreRecursive(f, filepath.Base(f)); err != nil {
					t.Fatal(err)
				}
			}
			goOut, goErr := buildStrictEval(t, st, expr)
			if name == "fixed output" {
				// The hash is not known. That both report the same one shows
				// that both saw the same.
				got := regexp.MustCompile(`got: +sha256-\S+`)
				nixErr := realiseStructuredErr(t, nixRoot, expr)
				want := got.FindString(nixErr)
				if goErr == nil || want == "" || got.FindString(goErr.Error()) != want {
					t.Errorf("goonix: %v\nnix: %s", goErr, nixErr)
				}
				return
			}
			if goErr != nil {
				t.Fatal(goErr)
			}
			nixOut := realiseStructured(t, nixRoot, expr)
			if goOut != nixOut {
				t.Fatalf("output path: goonix=%s nix=%s", goOut, nixOut)
			}
			diffLines(t, local.PhysicalPath(goRoot, goOut), nixRoot+nixOut)
		})
	}
}

// diffLines compares two text files and reports the lines that differ.
func diffLines(t *testing.T, got, want string) {
	t.Helper()
	out, err := exec.Command("diff", "--label", "goonix", "--label", "nix", "-U0", got, want).CombinedOutput()
	if err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
