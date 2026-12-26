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

// packageBatch is how many packages one process evaluates.
const packageBatch = 150

// Two answers that are not a store path. Each program has to give the same one.
const (
	notDerivation = "not a derivation"
	refused       = "refused" // by a throw or a failed assertion
)

// packageSource is a set of derivations to compare. The names in its results
// start with label.
type packageSource struct {
	label string
	expr  string // an attribute set
	batch int
}

// nixpkgsExpr is the nixpkgs at path, without the machine's settings.
func nixpkgsExpr(path, config string) string {
	return fmt.Sprintf(`import %s { system = "x86_64-linux"; config = %s; overlays = [ ]; }`, path, config)
}

// listPackages is a function from nixpkgs to the attribute paths to compare:
// all top-level attributes, and the contents of the sets among them. Sets are
// entered below the top level only where recurseForDerivations says so.
//
// Left out are nixpkgs itself under other names and for other platforms, the
// NixOS tests, and the Python versions that nixpkgs does not recurse into.
const listPackages = `pkgs: let
  try = e: let r = builtins.tryEval e; in r.success && r.value;
  isSet = v: builtins.isAttrs v && (v.type or null) != "derivation";
  skip = n: builtins.match "pkgs.*|buildPackages|targetPackages|__splicedPackages|gitAndTools|tests|nixosTests|(python|pypy)[0-9]*Packages" n != null;
  walk = path: set: builtins.concatMap (n: let v = set.${n}; in
    if try (isSet v && v.recurseForDerivations or false) then walk (path ++ [ n ]) v else [ (path ++ [ n ]) ]) (builtins.attrNames set);
  top = n: let v = pkgs.${n}; in
    if try (isSet v && (v.recurseForDerivations or false || !skip n)) then walk [ n ] v else [ [ n ] ];
in builtins.concatMap top (builtins.attrNames pkgs)`

// TestPackageDrvPathsMatchNix compares the drvPath of every package that
// listPackages finds with Nix, and that both refuse the same ones. What nixpkgs
// refuses by default, such as unfree packages, is compared again with a
// configuration that allows it. The systems of nixos/release.nix are compared
// too, and some packages of a nixpkgs that is itself in the store.
//
// That takes hours, so GOONIX_PACKAGES=2/20 selects one part of twenty and the
// test does nothing without it. Mismatches listed in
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
	nixpkgs := testutil.NixpkgsPath(t)
	c := &packageComparison{
		t:    t,
		bin:  buildGoonix(t, root, t.TempDir()),
		env:  append(os.Environ(), "HOME="+t.TempDir(), "NIX_PATH="),
		seen: map[string]bool{},
	}
	known := knownMismatches(t, filepath.Join(root, "testdata", "parity", "known-mismatches.txt"))
	// Neighbours share much of their evaluation, so a part gets whole batches.
	mine := func(src packageSource, all [][]string) [][]string {
		var out [][]string
		for i, path := range all {
			if i/src.batch%parts == part-1 {
				out = append(out, path)
			}
		}
		return out
	}

	packages := packageSource{"", nixpkgsExpr(nixpkgs, "{ }"), packageBatch}
	names := mine(packages, c.list("("+listPackages+") ("+packages.expr+")"))
	c.compareAll(packages, names)
	compared := len(c.results)

	allowed := packageSource{"allowed:", nixpkgsExpr(nixpkgs, `{
	  allowUnfree = true; allowBroken = true; allowUnsupportedSystem = true; allowInsecurePredicate = _: true;
	}`), packageBatch}
	c.compareAll(allowed, c.refused)

	systems := packageSource{"nixos:", fmt.Sprintf(`(import %s/nixos/release.nix {
	  nixpkgs = { outPath = %[1]s; revCount = 1; shortRev = "gfedcba"; };
	  stableBranch = true;
	  supportedSystems = [ "x86_64-linux" ];
	}).closures`, nixpkgs), 1}
	c.compareAll(systems, mine(systems, c.list(`map (n: [ n "x86_64-linux" ]) (builtins.attrNames (`+systems.expr+`))`)))

	out, err := exec.Command("nix-store", "--add", nixpkgs).Output()
	if err != nil {
		t.Fatalf("nix-store --add: %v", err)
	}
	inStore := packageSource{"store:", nixpkgsExpr(strings.TrimSpace(string(out)), "{ }"), packageBatch}
	var some [][]string
	for i := 0; i < len(names); i += 50 {
		some = append(some, names[i])
	}
	c.compareAll(inStore, some)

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
	t.Logf("part %s: %d of %d answers match, %d were compared under another name", sel, match, len(c.results), c.repeated)
	sort.Strings(c.failed)
	t.Logf("Nix fails on %d: %q", len(c.failed), c.failed)
	if len(c.failed) > len(names)/50 || compared+c.repeated < len(names)*9/10 {
		t.Errorf("only %d of %d packages were compared", compared+c.repeated, len(names))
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
	bin      string
	env      []string
	mu       sync.Mutex
	results  []packageResult
	seen     map[string]bool // derivations compared, by Nix's path
	repeated int             // packages left out because of seen
	refused  [][]string      // Nix refuses these
	failed   []string        // Nix fails on these with an error tryEval does not catch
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

// list evaluates expr, a list of attribute paths, with Nix.
func (c *packageComparison) list(expr string) [][]string {
	c.t.Helper()
	out, err := c.nix(expr)
	if err != nil {
		c.t.Fatalf("listing: %v", err)
	}
	var paths [][]string
	if err := json.Unmarshal(out, &paths); err != nil {
		c.t.Fatal(err)
	}
	return paths
}

// answers gives a list with an answer for each path: a drvPath, notDerivation or
// refused.
func (src packageSource) answers(paths [][]string) string {
	var list strings.Builder
	for _, path := range paths {
		list.WriteString("[")
		for _, name := range path {
			quoted, _ := json.Marshal(name)
			list.WriteString(" " + strings.ReplaceAll(string(quoted), "${", `\${`))
		}
		list.WriteString(" ] ")
	}
	return `let set = ` + src.expr + `; in map (path: let
	  r = builtins.tryEval (let p = builtins.foldl' (s: n: s.${n}) set path; in
	    if (p.type or null) == "derivation" then builtins.unsafeDiscardStringContext p.drvPath else "` + notDerivation + `");
	in if r.success then r.value else "` + refused + `") [ ` + list.String() + `]`
}

// compareAll compares paths two processes at a time.
func (c *packageComparison) compareAll(src packageSource, paths [][]string) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 2)
	for len(paths) > 0 {
		n := min(src.batch, len(paths))
		batch := paths[:n]
		paths = paths[n:]
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			c.compare(src, batch)
		}()
	}
	wg.Wait()
}

// compare records what both programs answer for paths. A batch that fails as a
// whole, for an error tryEval does not catch, is split until the package is found.
func (c *packageComparison) compare(src packageSource, paths [][]string) {
	out, err := c.nix(src.answers(paths))
	if err != nil {
		if len(paths) > 1 {
			c.compare(src, paths[:len(paths)/2])
			c.compare(src, paths[len(paths)/2:])
			return
		}
		c.mu.Lock()
		c.failed = append(c.failed, src.name(paths[0]))
		c.mu.Unlock()
		return
	}
	var want []string
	if err := json.Unmarshal(out, &want); err != nil || len(want) != len(paths) {
		c.t.Errorf("%d answers for %d packages from Nix: %v", len(want), len(paths), err)
		return
	}

	var todo [][]string
	var todoWant []string
	c.mu.Lock()
	for i, path := range paths {
		switch {
		case strings.HasPrefix(want[i], "/"):
			// The same derivation under another name is skipped, since
			// python3Packages and python312Packages are one set.
			key := src.label + want[i]
			if c.seen[key] {
				c.repeated++
				continue
			}
			c.seen[key] = true
		case want[i] == refused && src.label == "":
			c.refused = append(c.refused, path)
		}
		todo = append(todo, path)
		todoWant = append(todoWant, want[i])
	}
	c.mu.Unlock()
	if len(todo) > 0 {
		c.compareGoonix(src, todo, todoWant)
	}
}

func (c *packageComparison) compareGoonix(src packageSource, paths [][]string, want []string) {
	out, stderr, err := c.goonix(src.answers(paths))
	var got []string
	if err == nil {
		err = json.Unmarshal(out, &got)
	}
	if err == nil && len(got) != len(paths) {
		err = fmt.Errorf("%d answers for %d packages", len(got), len(paths))
	}
	if err != nil {
		if h := len(paths) / 2; h > 0 {
			c.compareGoonix(src, paths[:h], want[:h])
			c.compareGoonix(src, paths[h:], want[h:])
			return
		}
		lines := strings.Split(strings.TrimSpace(stderr), "\n")
		got = []string{fmt.Sprintf("%v: %s", err, lines[len(lines)-1])}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, path := range paths {
		c.results = append(c.results, packageResult{src.name(path), want[i], got[i]})
	}
}

func (src packageSource) name(path []string) string { return src.label + strings.Join(path, ".") }

// TestRefusedPackagesFailLikeNix compares the message for packages that
// nixpkgs refuses, one for each reason.
func TestRefusedPackagesFailLikeNix(t *testing.T) {
	oracle.MustLayout(t)
	bin := buildGoonix(t, testutil.ModuleRoot(t), t.TempDir())
	env := append(os.Environ(), "HOME="+t.TempDir(), "NIX_PATH=")
	stderr := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Env = env
		var b strings.Builder
		cmd.Stderr = &b
		if cmd.Run() == nil {
			t.Errorf("%s %v succeeds", name, args)
		}
		return b.String()
	}
	for _, c := range []struct{ name, reason string }{
		{"espresso", "unfree"},
		{"av-98", "broken"},
		{"freeimage", "insecure"},
		{"vim-darwin", "not available on"},
		{"limesctl", "has been removed"},
	} {
		file := filepath.Join(t.TempDir(), "e.nix")
		expr := fmt.Sprintf("(%s).%s.drvPath", nixpkgsExpr(testutil.NixpkgsPath(t), "{ }"), c.name)
		if err := os.WriteFile(file, []byte(expr), 0o644); err != nil {
			t.Fatal(err)
		}
		// Nix indents the message, and trims the end of its lines.
		var want, got []string
		nix := stderr("nix-instantiate", "--eval", file)
		for _, line := range strings.Split(nix[strings.LastIndex(nix, "error:")+len("error:"):], "\n") {
			want = append(want, strings.TrimSpace(line))
		}
		for _, line := range strings.Split(stderr(bin, "eval", file), "\n") {
			got = append(got, strings.TrimSpace(line))
		}
		message := strings.TrimSpace(strings.Join(want, "\n"))
		if !strings.Contains(message, c.reason) {
			t.Errorf("%s: Nix does not say %q:\n%s", c.name, c.reason, message)
		}
		if all := strings.Join(got, "\n"); !strings.Contains(all, message) {
			t.Errorf("%s\n nix:\n%s\n goonix:\n%s", c.name, message, all)
		}
	}
}
