// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux && amd64

package builder_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/internal/builder"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store/local"
)

// failures are derivations that fail in different ways, by what follows the first
// letter of their name.
const failures = `
  drv = name: attrs: (builtins.derivationStrict ({ inherit name; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" ":" ]; } // attrs)).out;
  exits = name: drv name { args = [ "-c" "exit 1" ]; };
  absent = name: drv name { };
  wrong = name: drv name { args = [ "-c" "echo x > $out" ]; outputHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"; outputHashAlgo = "sha256"; };
  elsewhere = name: drv name { system = "riscv64-linux"; };
  works = name: drv name { args = [ "-c" "echo > $out" ]; };
  after = name: input: drv name { inherit input; };
`

// lateSubstituter is a cache that has nothing, and takes a while to say so.
type lateSubstituter struct{}

func (lateSubstituter) TrySubstitute(context.Context, *local.Store, string) (bool, error) {
	time.Sleep(time.Duration(rand.IntN(20)) * time.Millisecond)
	return false, nil
}

// Of several inputs that fail, Nix reports the one that it builds first, and that
// depends on their names and on how far they are from the target. The exit status tells which one it was.
func TestFirstFailureMatchesNix(t *testing.T) {
	lay := oracle.MustLayout(t)
	oracle.RequireNix224(t)
	const config = "max-jobs = 1"
	t.Setenv("NIX_CONFIG", config)
	for _, inputs := range []string{
		`(exits "f") (wrong "m")`,
		`(wrong "m") (exits "f")`,
		`(exits "z") (wrong "m")`,
		`(exits "f") (absent "n")`,
		`(exits "z") (absent "n")`,
		`(exits "f") (elsewhere "s")`,
		`(exits "f") (elsewhere "a")`,
		`(wrong "a-b") (exits "a")`,
		`(wrong "a") (exits "a")`,
		`(after "a" (works "z")) (exits "m") (wrong "n")`,
		`(after "z" (exits "b")) (wrong "a")`,
		`(after "a" (exits "z")) (wrong "b")`,
		`(after "z" (exits "b")) (wrong "m")`,
		`(after "z" (wrong "b")) (exits "m")`,
		`(after "z" (after "y" (after "x" (exits "b")))) (wrong "m")`,
		`(after "a" (works "b")) (wrong "c")`,
		`(exits "c") (drv "a" { input = works "b"; args = [ "-c" "exit 1" ]; }) (wrong "d")`,
		`(after "a" (works "b")) (after "c" (works "d")) (wrong "e")`,
		`(after "k" (after "l" (exits "b"))) (after "m" (wrong "c"))`,
		`(after "k" (after "l" (exits "b"))) (after "m" (after "l" (exits "b"))) (after "n" (wrong "c"))`,
		`(let l = after "l" (exits "b"); in [ (after "k" (after "j" l)) l ]) (after "m" (wrong "c"))`,
		`(let w = works "w"; in [ (after "k" [ w (works "b") ]) (drv "j" { inherit w; args = [ "-c" "exit 1" ]; }) ])`,
		`(map (n: exits "f${toString n}") (builtins.genList (n: n) 60)) (wrong "a")`,
		`(map (n: exits "f${toString n}") (builtins.genList (n: n) 60)) (wrong "z")`,
	} {
		t.Run(inputs, func(t *testing.T) {
			t.Parallel()
			expr := fmt.Sprintf(`let %s in builtins.derivationStrict { name = "all"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo > $out" ]; inputs = [ %s ]; }`, failures, inputs)
			nix, err := nixBuiltPaths(lay, t.TempDir(), `{ type = "derivation"; name = "all"; outputName = "out"; } // (`+expr+`)`, config, "")
			if err != nil {
				t.Fatal(err)
			}
			for _, cache := range []builder.Substituter{nil, lateSubstituter{}, lateSubstituter{}} {
				got := goonixBuiltPaths(t, t.TempDir(), expr, cache)
				if got.status != nix.status {
					t.Errorf("exit status %d, and %d from Nix\ngoonix: %s\nnix: %s", got.status, nix.status, got.err, nix.err[max(0, strings.LastIndex(nix.err, "error:")):])
				}
			}
		})
	}
}

// Builds run in Nix's order in any graph of derivations.
func TestBuildOrderMatchesNix(t *testing.T) {
	lay := oracle.MustLayout(t)
	oracle.RequireNix224(t)
	for seed := range uint64(6) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			random := rand.New(rand.NewPCG(seed, 0))
			const count = 30
			var graph strings.Builder
			for i := range count {
				// The names are in another order than the inputs.
				fmt.Fprintf(&graph, "  d%d = node \"%c-%d\" [", i, 'a'+rune(random.IntN(26)), i)
				for range random.IntN(4) {
					if i > 0 {
						fmt.Fprintf(&graph, " d%d", random.IntN(i))
					}
				}
				graph.WriteString(" ];\n")
			}
			expr := `let
  node = name: inputs: (builtins.derivationStrict { inherit name inputs; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo $name >> /shared/log; echo > $out" ]; }).out;
` + graph.String() + `in builtins.derivationStrict { name = "all"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo > $out" ]; inputs = [ ` +
				fmt.Sprintf("d%d d%d d%d d%d", count-1, count-2, random.IntN(count), random.IntN(count)) + ` ]; }`
			order := func(build func(config string) error) string {
				t.Helper()
				shared := t.TempDir()
				if err := build("max-jobs = 1\nextra-sandbox-paths = /shared=" + shared); err != nil {
					t.Fatal(err)
				}
				log, err := os.ReadFile(filepath.Join(shared, "log"))
				if err != nil {
					t.Fatal(err)
				}
				return strings.Join(strings.Fields(string(log)), " ")
			}
			nix := order(func(config string) error {
				got, err := nixBuiltPaths(lay, t.TempDir(), `{ type = "derivation"; name = "all"; outputName = "out"; } // (`+expr+`)`, config, "")
				if got.err != "" {
					err = errors.New(got.err)
				}
				return err
			})
			for _, cache := range []builder.Substituter{nil, lateSubstituter{}} {
				got := order(func(config string) error {
					t.Setenv("NIX_CONFIG", config)
					if got := goonixBuiltPaths(t, t.TempDir(), expr, cache); got.err != "" {
						return errors.New(got.err)
					}
					return nil
				})
				if got != nix {
					t.Errorf("order with cache %v\ngoonix %s\nnix    %s", cache, got, nix)
				}
			}
		})
	}
}
