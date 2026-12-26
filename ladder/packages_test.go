// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package ladder_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

// packageSets are the parts of nixpkgs that 1.0 has to match completely.
var packageSets = []string{"pkgs", "pkgs.python3Packages", "pkgs.perlPackages", "pkgs.haskellPackages", "pkgs.nodePackages"}

// packageBatch is how many packages one process evaluates.
const packageBatch = 150

// TestPackageDrvPathsMatchNix compares the drvPath of every package in
// packageSets with Nix. That takes hours, so GOONIX_PACKAGES=2/20 selects one
// part of twenty and the test does nothing without it. Mismatches listed in
// testdata/parity/known-mismatches.txt are allowed. A listed package that
// matches fails the test, so the list can only shrink.
func TestPackageDrvPathsMatchNix(t *testing.T) {
	part, parts := 0, 0
	sel := os.Getenv("GOONIX_PACKAGES")
	if sel == "" {
		return
	}
	if n, err := fmt.Sscanf(sel, "%d/%d", &part, &parts); n != 2 || err != nil || part < 1 || part > parts {
		t.Fatalf("GOONIX_PACKAGES=%q, want for example 2/20", sel)
	}
	oracle.MustLayout(t)
	root := testutil.ModuleRoot(t)
	c := &packageComparison{
		t:   t,
		bin: filepath.Join(t.TempDir(), "goonix"),
		pre: fmt.Sprintf(`let pkgs = import %s { system = "x86_64-linux"; config = { }; overlays = [ ]; }; in `, testutil.NixpkgsPath(t)),
		env: append(os.Environ(), "HOME="+t.TempDir(), "NIX_PATH="),
	}
	if out, err := exec.Command("go", "build", "-o", c.bin, filepath.Join(root, "cmd", "goonix")).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	known := knownMismatches(t, filepath.Join(root, "testdata", "parity", "known-mismatches.txt"))

	type job struct {
		set   string
		names []string
	}
	var jobs []job
	total := 0
	for _, set := range packageSets {
		var names []string
		out, err := c.nix(c.pre + "builtins.attrNames " + set)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(out, &names); err != nil {
			t.Fatal(err)
		}
		var mine []string
		total += len(names) / parts
		for i, n := range names {
			if i%parts == part-1 {
				mine = append(mine, n)
			}
		}
		for len(mine) > 0 {
			n := min(packageBatch, len(mine))
			jobs = append(jobs, job{set, mine[:n]})
			mine = mine[n:]
		}
	}

	var wg sync.WaitGroup
	slots := make(chan struct{}, 2)
	for _, j := range jobs {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			c.compare(j.set, j.names)
		}()
	}
	wg.Wait()

	sort.Slice(c.results, func(i, j int) bool { return c.results[i].name < c.results[j].name })
	match := 0
	for _, r := range c.results {
		_, isKnown := known[r.name]
		switch {
		case r.nix == r.goonix && isKnown:
			t.Errorf("%s matches now: remove it from known-mismatches.txt", r.name)
		case r.nix == r.goonix:
			match++
		case !isKnown:
			t.Errorf("%s\n  nix    %s\n  goonix %s", r.name, r.nix, r.goonix)
		}
	}
	t.Logf("part %s: %d of %d derivations match", sel, match, len(c.results))
	sort.Strings(c.failed)
	t.Logf("Nix fails on %d: %q", len(c.failed), c.failed)
	if len(c.failed) > total/50 || len(c.results) < total/2 {
		t.Errorf("only %d of %d packages were compared", len(c.results), total)
	}
}

func knownMismatches(t *testing.T, path string) map[string]bool {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, line := range strings.Split(string(body), "\n") {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line != "" {
			known[line] = true
		}
	}
	return known
}

type packageResult struct{ name, nix, goonix string }

type packageComparison struct {
	t        *testing.T
	bin, pre string
	env      []string
	mu       sync.Mutex
	results  []packageResult
	failed   []string // Nix itself fails on these
}

func (c *packageComparison) nix(expr string) ([]byte, error) {
	cmd := exec.Command("nix-instantiate", "--eval", "--strict", "--json", "-E", expr)
	cmd.Env = c.env
	return cmd.Output()
}

func (c *packageComparison) goonix(expr string) ([]byte, string, error) {
	file := filepath.Join(c.t.TempDir(), "e.nix")
	if err := os.WriteFile(file, []byte("builtins.toJSON ("+expr+")"), 0o644); err != nil {
		return nil, "", err
	}
	cmd := exec.Command(c.bin, "eval", file)
	cmd.Env = c.env
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	return out, stderr.String(), err
}

// expr gives the drvPath of each named package, and null for what is not a
// derivation or throws.
func (c *packageComparison) expr(set string, names []string) string {
	quoted, _ := json.Marshal(names)
	list := strings.NewReplacer(`","`, `" "`).Replace(string(quoted))
	return c.pre + `builtins.listToAttrs (map (name: {
	  inherit name;
	  value = let r = builtins.tryEval (let p = ` + set + `.${name}; in if (p.type or null) == "derivation" then builtins.unsafeDiscardStringContext p.drvPath else null);
	    in if r.success then r.value else null;
	}) ` + list + `)`
}

// compare records the derivations among names. A batch that fails as a whole,
// for an error tryEval does not catch, is split until the package is found.
func (c *packageComparison) compare(set string, names []string) {
	halves := func() {
		c.compare(set, names[:len(names)/2])
		c.compare(set, names[len(names)/2:])
	}
	expr := c.expr(set, names)
	out, err := c.nix(expr)
	if err != nil {
		if len(names) > 1 {
			halves()
			return
		}
		// An error that tryEval does not catch, such as an abort.
		c.mu.Lock()
		c.failed = append(c.failed, strings.TrimPrefix(set+"."+names[0], "pkgs."))
		c.mu.Unlock()
		return
	}
	var want, got map[string]*string
	if err := json.Unmarshal(out, &want); err != nil {
		c.t.Error(err)
		return
	}
	out, stderr, err := c.goonix(expr)
	if err == nil {
		err = json.Unmarshal(out, &got)
	}
	if err != nil {
		if len(names) > 1 {
			halves()
			return
		}
		lines := strings.Split(strings.TrimSpace(stderr), "\n")
		msg := fmt.Sprintf("%v: %s", err, lines[len(lines)-1])
		got = map[string]*string{names[0]: &msg}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, n := range names {
		if want[n] == nil {
			continue
		}
		r := packageResult{name: strings.TrimPrefix(set+"."+n, "pkgs."), nix: *want[n], goonix: "no derivation"}
		if got[n] != nil {
			r.goonix = *got[n]
		}
		c.results = append(c.results, r)
	}
}
