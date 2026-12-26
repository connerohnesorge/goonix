// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder_test

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/nix-community/go-nix/pkg/nixbase32"

	"github.com/connerohnesorge/goonix/builder"
	"github.com/connerohnesorge/goonix/eval"
	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/parser"
	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
)

// checkCases are derivations that ask something of their outputs or of the
// machine. In them dep is a store path, top one that refers to it, and other one
// that no derivation here refers to by itself.
var checkCases = map[string]struct {
	attrs    string
	config   string
	features string // experimental ones
}{
	"allowedReferences":         {attrs: `args = [ "-c" "echo ${top} > $out" ]; allowedReferences = [ top ];`},
	"allowedReferences bad":     {attrs: `args = [ "-c" "echo ${top} ${other} > $out" ]; allowedReferences = [ dep ];`},
	"allowedReferences self":    {attrs: `args = [ "-c" "echo $out > $out" ]; allowedReferences = [ ];`},
	"allowedReferences out":     {attrs: `args = [ "-c" "echo $out > $out" ]; allowedReferences = [ "out" ];`},
	"allowedReferences unknown": {attrs: `args = [ "-c" "echo > $out" ]; allowedReferences = [ "nope" ];`},
	"allowedRequisites":         {attrs: `args = [ "-c" "echo $out ${top} > $out" ]; allowedRequisites = [ top dep ];`},
	"allowedRequisites bad":     {attrs: `args = [ "-c" "echo ${top} > $out" ]; allowedRequisites = [ top ];`},
	"disallowedReferences":      {attrs: `args = [ "-c" "echo ${top} > $out" ]; disallowedReferences = [ dep ];`},
	"disallowedReferences bad":  {attrs: `args = [ "-c" "echo ${top} > $out" ]; disallowedReferences = [ top ];`},
	"disallowedRequisites bad":  {attrs: `args = [ "-c" "echo ${top} > $out" ]; disallowedRequisites = [ dep ];`},
	"disallowedRequisites self": {attrs: `args = [ "-c" "echo $out > $out" ]; disallowedRequisites = [ "out" ];`},
	"structured checks": {attrs: `__structuredAttrs = true; args = [ "-c" "echo ${top} > $0" (builtins.placeholder "out") ];
	  outputChecks.out = { allowedRequisites = [ top dep ]; maxClosureSize = 100000; }; allowedReferences = [ ];`},
	"structured self": {attrs: `__structuredAttrs = true; args = [ "-c" "echo $0 > $0" (builtins.placeholder "out") ];
	  outputChecks.out.disallowedRequisites = [ "out" ];`},
	"structured closure size": {attrs: `__structuredAttrs = true; args = [ "-c" "echo ${top} > $0" (builtins.placeholder "out") ];
	  outputChecks.out.maxClosureSize = 300;`},
	"structured not strings": {attrs: `__structuredAttrs = true; args = [ "-c" "echo > $0" (builtins.placeholder "out") ];
	  outputChecks.out.allowedReferences = [ 1 ];`},
	"structured one string": {attrs: `__structuredAttrs = true; args = [ "-c" "echo ${top} > $0" (builtins.placeholder "out") ];
	  outputChecks.out = { allowedReferences = top; disallowedReferences = null; maxSize = 1.0e6; maxClosureSize = -1; };`},
	"structured size is a fraction": {attrs: `__structuredAttrs = true; args = [ "-c" "echo ${top} > $0" (builtins.placeholder "out") ];
	  outputChecks.out.maxSize = 10.9;`},
	"structured no store path": {attrs: `__structuredAttrs = true; args = [ "-c" "echo > $0" (builtins.placeholder "out") ];
	  outputChecks.out.disallowedReferences = [ "/nix/store/foo-bar" ];`},
	"structured discard": {attrs: `__structuredAttrs = true; args = [ "-c" "echo ${top} > $0" (builtins.placeholder "out") ];
	  unsafeDiscardReferences.out = true; outputChecks.out.allowedReferences = [ ];`},
	"structured discard not a boolean": {attrs: `__structuredAttrs = true; args = [ "-c" "echo ${top} > $0" (builtins.placeholder "out") ];
	  unsafeDiscardReferences.out = "yes";`},

	"outputs":              {attrs: `outputs = [ "out" "lib" ]; args = [ "-c" "echo $lib > $out; echo $lib > $lib" ]; allowedReferences = [ "lib" ];`},
	"outputs in a circle":  {attrs: `outputs = [ "out" "lib" ]; args = [ "-c" "echo $lib > $out; echo $out > $lib" ];`},
	"three in a circle":    {attrs: `outputs = [ "out" "a" "b" ]; args = [ "-c" "echo $a > $out; echo $b > $a; echo $out > $b" ];`},
	"output not made":      {attrs: `outputs = [ "out" "lib" ]; args = [ "-c" "echo > $out" ];`},
	"other paths are text": {attrs: `args = [ "-c" "echo ${builtins.unsafeDiscardStringContext other} ${top} > $out" ];`},

	"fixed flat with references": {attrs: `args = [ "-c" "echo ${top} > $out" ]; outputHashAlgo = "sha256"; outputHashMode = "flat"; outputHash = hash;`},
	"fixed tree with references": {attrs: `args = [ "-c" "echo $out > $out" ]; outputHashAlgo = "sha1"; outputHashMode = "recursive"; outputHash = "da39a3ee5e6b4b0d3255bfef95601890afd80709";`},
	"fixed wrong hash":           {attrs: `args = [ "-c" "echo > $out" ]; outputHashAlgo = "sha256"; outputHashMode = "recursive"; outputHash = hash;`},
	"fixed text": {attrs: `args = [ "-c" "echo -n > $out" ]; outputHashAlgo = "sha256"; outputHashMode = "text"; outputHash = hash;`,
		features: "dynamic-derivations"},
	"fixed text with references": {attrs: `args = [ "-c" "echo ${top} > $out" ]; outputHashAlgo = "sha256"; outputHashMode = "text"; outputHash = hash;`,
		features: "dynamic-derivations"},
	"fixed link":       {attrs: `builder = "${PROBE}"; args = [ "link" ]; outputHashAlgo = "sha256"; outputHashMode = "flat"; outputHash = hash;`},
	"fixed executable": {attrs: `builder = "${PROBE}"; args = [ "executable" ]; outputHashAlgo = "sha256"; outputHashMode = "flat"; outputHash = hash;`},
	"fixed directory":  {attrs: `builder = "${PROBE}"; args = [ "directory" ]; outputHashAlgo = "sha256"; outputHashMode = "flat"; outputHash = hash;`},
	"fixed right hash": {attrs: `args = [ "-c" "echo -n > $out" ]; outputHashAlgo = "sha256"; outputHashMode = "flat"; outputHash = hash;`},

	"builder fails": {attrs: `args = [ "-c" "echo > $out; exit 3" ];`},
	// It is the first process of its namespace, which only the kernel can kill.
	"builder is killed":       {attrs: `args = [ "-c" "ulimit -t 1; while :; do :; done" ];`},
	"builder is not there":    {attrs: `builder = "/nope";`},
	"builder is no program":   {attrs: `builder = top;`},
	"builder is unknown":      {attrs: `builder = "builtin:nope";`},
	"fixed builder fails":     {attrs: `args = [ "-c" "exit 3" ]; outputHashAlgo = "sha256"; outputHash = hash;`},
	"fixed builder not there": {attrs: `builder = "/nope"; outputHashAlgo = "sha256"; outputHash = hash;`},
	"input fails":             {attrs: `args = [ "-c" "echo > $out" ]; input = (builtins.derivationStrict (base // { name = "input"; args = [ "-c" "exit 3" ]; })).out;`},
	"input has wrong hash": {attrs: `args = [ "-c" "echo > $out" ];
	  input = (builtins.derivationStrict (base // { name = "input"; args = [ "-c" "echo > $out" ]; outputHashAlgo = "sha256"; outputHash = hash; })).out;`},

	"graph": {attrs: `args = [ "-c" "read -r a < graph; while read -r l; do echo $l; done < graph > $out; while read -r l; do echo $l; done < drvs >> $out" ];
	  exportReferencesGraph = [ "graph" top "drvs" topDrv ];`},
	"graph of a file in a path": {attrs: `args = [ "-c" "while read -r l; do echo $l; done < graph > $out" ]; exportReferencesGraph = [ "graph" "${top}/x" ];`},
	"graph odd":                 {attrs: `args = [ "-c" "echo > $out" ]; exportReferencesGraph = [ "graph" top "x" ];`},
	"graph name":                {attrs: `args = [ "-c" "echo > $out" ]; exportReferencesGraph = [ "../graph" top ];`},
	"graph no path":             {attrs: `args = [ "-c" "echo > $out" ]; exportReferencesGraph = [ "graph" "/etc" ];`},
	"graph no input":            {attrs: `args = [ "-c" "echo > $out" ]; exportReferencesGraph = [ "graph" (builtins.unsafeDiscardStringContext other) ];`},
	"graph short":               {attrs: `args = [ "-c" "echo > $out" ]; exportReferencesGraph = [ "graph" "/nix/store/foo" ];`},
	"graph hash":                {attrs: `args = [ "-c" "echo > $out" ]; exportReferencesGraph = [ "graph" "/nix/store/00000000000000000000000000000e00-x" ];`},
	"graph path name":           {attrs: `args = [ "-c" "echo > $out" ]; exportReferencesGraph = [ "graph" "/nix/store/00000000000000000000000000000000-x@y" ];`},
	"graph no path name":        {attrs: `args = [ "-c" "echo > $out" ]; exportReferencesGraph = [ "graph" "/nix/store/00000000000000000000000000000000-" ];`},
	"structured graph short":    {attrs: `__structuredAttrs = true; args = [ "-c" "echo > $0" (builtins.placeholder "out") ]; exportReferencesGraph.g = "/nix/store/foo";`},
	"structured graph no path":  {attrs: `__structuredAttrs = true; args = [ "-c" "echo > $0" (builtins.placeholder "out") ]; exportReferencesGraph.g = "/etc";`},
	"structured graph": {attrs: `__structuredAttrs = true; args = [ "-c" "while IFS= read -r l || [ -n \"$l\" ]; do echo \"$l\"; done < $NIX_ATTRS_JSON_FILE > $0" (builtins.placeholder "out") ];
	  exportReferencesGraph = { drvs = [ topDrv ]; one = top; none = null; text = [ (builtins.toFile "x" "y") (builtins.toFile "z" "to ${builtins.toFile "x" "y"}") ];
	    source = [ ./output_checks.go (builtins.path { path = ./output_checks.go; name = "flat"; recursive = false; }) ]; };`},
	"structured shell": {attrs: `__structuredAttrs = true; args = [ "-c" "while IFS= read -r l; do echo \"$l\"; done < $NIX_ATTRS_SH_FILE > $0" (builtins.placeholder "out") ];
	  numbers = [ 0 (-1) 2147483648 5000000000 (-5000000000) 3.0 0.99999999999 (-0.99999999999) 1.0e10 16777217 ]; half = 1.5; halves = [ 1 0.5 ]; text = "a'b\u2028\\u2028";
	  nested.a = [ ]; set = { a = 1; b = null; "c d" = true; e = false; };`},

	"platform":          {attrs: `system = "riscv64-linux"; args = [ "-c" "echo > $out" ];`},
	"platform allowed":  {attrs: `system = "riscv64-linux"; args = [ "-c" "echo > $out" ];`, config: "extra-platforms = riscv64-linux"},
	"platform is set":   {attrs: `args = [ "-c" "echo > $out" ];`, config: "system = riscv64-linux\nextra-platforms ="},
	"platform level 1":  {attrs: `system = "x86_64-v1-linux"; args = [ "-c" "echo > $out" ];`},
	"platform level 3":  {attrs: `system = "x86_64-v3-linux"; args = [ "-c" "echo > $out" ];`},
	"platform level 4":  {attrs: `system = "x86_64-v4-linux"; args = [ "-c" "echo > $out" ];`},
	"platform 32 bit":   {attrs: `system = "i686-linux"; args = [ "-c" "echo > $out" ];`},
	"features":          {attrs: `requiredSystemFeatures = [ "big-parallel" "benchmark" ]; args = [ "-c" "echo > $out" ];`},
	"features of users": {attrs: `requiredSystemFeatures = [ "uid-range" ]; args = [ "-c" "echo > $out" ];`},
	"features missing":  {attrs: `requiredSystemFeatures = [ "gccarch-alderlake" "big-parallel" ]; args = [ "-c" "echo > $out" ];`},
	"features allowed":  {attrs: `requiredSystemFeatures = [ "moon" ]; args = [ "-c" "echo > $out" ];`, config: "extra-system-features = moon"},
	"features replaced": {attrs: `requiredSystemFeatures = [ "big-parallel" ]; args = [ "-c" "echo > $out" ];`, config: "system-features = moon"},
	"structured features": {attrs: `__structuredAttrs = true; requiredSystemFeatures = [ "moon" ];
	  args = [ "-c" "echo > $0" (builtins.placeholder "out") ];`},
	"structured features no list": {attrs: `__structuredAttrs = true; requiredSystemFeatures = "moon";
	  args = [ "-c" "echo > $0" (builtins.placeholder "out") ];`},
	"no jobs":               {attrs: `args = [ "-c" "echo > $out" ];`, config: "max-jobs = 0"},
	"no sandbox":            {attrs: `__noChroot = true; args = [ "-c" "echo > $out" ];`},
	"structured no sandbox": {attrs: `__structuredAttrs = true; __noChroot = "x"; args = [ "-c" "echo > $0" (builtins.placeholder "out") ];`},
}

func checkExpr(attrs string) string {
	return `let
	  base = { system = "x86_64-linux"; builder = "/bin/sh"; };
	  dep = (builtins.derivationStrict (base // { name = "dep"; args = [ "-c" "echo dep > $out" ]; })).out;
	  other = (builtins.derivationStrict (base // { name = "other"; args = [ "-c" "echo other > $out" ]; })).out;
	  topStrict = builtins.derivationStrict (base // { name = "top"; args = [ "-c" "echo ${dep} > $out" ]; });
	  top = topStrict.out;
	  topDrv = topStrict.drvPath;
	  hash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855";
	in { type = "derivation"; name = "checked"; outputName = "out"; } // builtins.derivationStrict (base // { name = "checked"; inherit other; ` + attrs + ` })`
}

// builtPaths is what a build made, and what the store knows about each output.
type builtPaths struct {
	info map[string]string
	err  string
	// status is the exit status of nix-store --realise, or of goonix for it.
	status int
}

// TestOutputChecksMatchNix builds each of checkCases with Nix and with goonix.
// The outputs and what the stores know about them
// must be equal, or the errors.
func TestOutputChecksMatchNix(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the derivations are for x86_64-linux")
	}
	lay := oracle.MustLayout(t)
	oracle.RequireNix224(t)
	probe := buildProbe(t)
	exprOf := func(name string) string {
		return checkExpr(strings.ReplaceAll(checkCases[name].attrs, "PROBE", probe))
	}
	names := slices.Sorted(maps.Keys(checkCases))
	roots := map[string]string{}
	for _, name := range names {
		roots[name] = t.TempDir()
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	want := map[string]builtPaths{}
	limit := make(chan struct{}, runtime.NumCPU())
	for _, name := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			limit <- struct{}{}
			defer func() { <-limit }()
			got, err := nixBuiltPaths(lay, roots[name], exprOf(name), checkCases[name].config, checkCases[name].features)
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			mu.Lock()
			defer mu.Unlock()
			want[name] = got
		}()
	}
	wg.Wait()
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			t.Setenv("NIX_CONFIG", checkCases[name].config)
			root := t.TempDir()
			got := goonixBuiltPaths(t, root, exprOf(name), nil, strings.Fields(checkCases[name].features)...)
			want := want[name]
			if want.err != "" || got.err != "" {
				if got.err == "" || !strings.Contains(want.err, got.err) {
					t.Fatalf("goonix: %s\nnix: %s", got.err, want.err)
				}
				if got.status != want.status {
					t.Errorf("exit status %d, and %d from Nix for: %s", got.status, want.status, want.err)
				}
				return
			}
			if !maps.Equal(got.info, want.info) {
				t.Errorf("outputs\ngoonix %s\nnix    %s", got.info, want.info)
			}
			for p := range want.info {
				compareNarDump(t, roots[name], p, root, p)
			}
		})
	}
}

func nixBuiltPaths(lay oracle.Layout, root, expr, config, features string) (builtPaths, error) {
	run := func(name string, args ...string) (string, string, error) {
		cmd := exec.Command(name, append([]string{"--store", oracle.LocalStoreURI(root)}, args...)...)
		cmd.Env = append(oracle.BuildCmdEnv(root), "NIX_CONFIG="+config)
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}
	more := []string{"--option", "extra-experimental-features", features}
	drv, msg, err := run("nix-instantiate", append(append(lay.InstantiateArgs(), more...), "-E", expr)...)
	if err != nil {
		return builtPaths{}, fmt.Errorf("nix-instantiate: %w\n%s", err, msg)
	}
	drv, _, _ = strings.Cut(strings.TrimSpace(drv), "!")
	outs, msg, err := run("nix-store", append(append(oracle.UnprivilegedBuildArgs(), more...), "--realise", drv)...)
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return builtPaths{}, err
		}
		return builtPaths{err: plainWords(msg), status: exit.ExitCode()}, nil
	}
	raw, msg, err := run("nix", append([]string{"--extra-experimental-features", "nix-command", "path-info", "--json"}, strings.Fields(outs)...)...)
	if err != nil {
		return builtPaths{}, fmt.Errorf("nix path-info: %w\n%s", err, msg)
	}
	var infos map[string]struct {
		NarHash, Deriver, CA string
		NarSize              int64
		References           []string
	}
	if err := json.Unmarshal([]byte(raw), &infos); err != nil {
		return builtPaths{}, err
	}
	built := builtPaths{info: map[string]string{}}
	for out, info := range infos {
		slices.Sort(info.References)
		built.info[out] = fmt.Sprintln(info.NarHash, info.NarSize, info.References, info.Deriver, info.CA)
	}
	return built, nil
}

func goonixBuiltPaths(t *testing.T, root, expr string, sub builder.Substituter, features ...string) builtPaths {
	t.Helper()
	st, err := local.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// Only root can remove read-only directories.
	t.Cleanup(func() { _ = local.RemoveStoreTree(root) })
	ev := eval.NewEvaluator().WithEffects(storeEffects(st)).WithExperimental(features...)
	parsed, err := parser.ParseString(expr)
	if err != nil {
		t.Fatal(err)
	}
	val, err := ev.EvalWithBuiltins(parsed)
	if err != nil {
		t.Fatal(err)
	}
	drvPath, err := eval.ForceStrictDrvPath(ev, val)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeRegisteredClosure(st, ev, drvPath, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	b := &builder.Builder{Store: st, Config: builder.Config{Substituter: sub}}
	if err := b.BuildRealisation(drvPath); err != nil {
		status := builder.ExitStatus(err)
		// goonix says which derivation it was building before Nix's words.
		for inner := errors.Unwrap(err); inner != nil; inner = errors.Unwrap(err) {
			err = inner
		}
		return builtPaths{err: plainWords(err.Error()), status: status}
	}
	gd, _ := ev.RegisteredDerivation(drvPath)
	outs, err := store.LogicalOutputPaths(gd)
	if err != nil {
		t.Fatal(err)
	}
	built := builtPaths{info: map[string]string{}}
	for _, out := range outs {
		info, err := st.QueryPathMeta(out)
		if err != nil {
			t.Fatal(err)
		}
		hash, err := nixbase32.DecodeString(info.NarHash)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(info.Refs)
		built.info[out] = fmt.Sprintln("sha256-"+base64.StdEncoding.EncodeToString(hash), info.NarSize, info.Refs, info.Deriver, info.CA)
	}
	return built
}

var terminalColours = regexp.MustCompile("\x1b\\[[0-9;]*m")

// nixBuildRoot is where Nix keeps the sandbox of a build in a store of the test.
var nixBuildRoot = regexp.MustCompile(`/\S+\.drv\.chroot/root/`)

// plainWords is s without colours and line breaks, and with the paths that a
// builder sees.
func plainWords(s string) string {
	s = nixBuildRoot.ReplaceAllString(s, "/")
	return strings.Join(strings.Fields(terminalColours.ReplaceAllString(s, "")), " ")
}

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
