// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"
	"github.com/nix-community/go-nix/pkg/nixbase32"
	"github.com/nix-community/go-nix/pkg/nixhash"
	"github.com/ulikunitz/xz"

	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
	"github.com/connerohnesorge/goonix/substituter"
)

// errMountFallback signals that the sandbox could not be set up. runBuilder may
// rewrite paths only when AllowRelocated is set. A builder that already ran and
// exited nonzero is not this error.
var errMountFallback = errors.New("mount namespace unavailable")

// Loader loads derivations by store path.
type Loader func(drvPath string) (*gonixdrv.Derivation, error)

// Substituter tries binary-cache substitution before building.
type Substituter interface {
	TrySubstitute(ctx context.Context, st *local.Store, storePath string) (bool, error)
}

// Config controls builder behaviour.
type Config struct {
	// Substituter is optional; when set, output paths are fetched before building.
	Substituter Substituter
	// AllowRelocated permits physical-path rewriting when a /nix/store bind mount
	// is unavailable. Default false: builds fail unless the builder runs with logical
	// store paths under /nix/store (see runSandboxed).
	AllowRelocated bool
}

// Builder executes derivations into a local store.
type Builder struct {
	Store  *local.Store
	Config Config
	Load   Loader
}

// log is where builders write. As in Nix their output, standard output
// included, goes to the standard error of goonix.
func (b *Builder) log() io.Writer { return os.Stderr }

// buildSpawn is everything needed to start a builder on Linux.
type buildSpawn struct {
	system  string
	builder string
	args    []string
	env     []string
	// tmpDir is the build directory on the host.
	tmpDir string
	// inputs are the physical paths of the input closure.
	inputs []string
	// outPaths are the logical paths of all outputs, by name.
	outPaths   map[string]string
	privateNet bool
}

// BuildRealisation builds rootDrv and everything it depends on.
func (b *Builder) BuildRealisation(rootDrv string) error {
	// Hold off garbage collection until this build is done.
	unlock, err := b.Store.LockForBuild()
	if err != nil {
		return err
	}
	defer unlock()
	if b.Load == nil {
		b.Load = func(p string) (*gonixdrv.Derivation, error) {
			f, err := os.Open(local.PhysicalPath(b.Store.Root, p))
			if err != nil {
				return nil, err
			}
			defer f.Close()
			return store.ReadDerivation(f)
		}
	}
	// TopoSort rejects an unloadable graph before anything runs.
	if _, err := TopoSort(rootDrv, b.Load); err != nil {
		return err
	}
	r := &realiser{b: b, built: map[string]bool{}}
	return r.realise(rootDrv, nil)
}

// realiser makes derivation outputs valid the way Nix's goals do: a wanted
// output that is already valid or can be substituted is done, and only a
// derivation that has to be built has its inputs realised. So a cached
// package is fetched with its runtime closure, and its build-time inputs
// (the compiler, the bootstrap stages) are never fetched or built.
type realiser struct {
	b     *Builder
	built map[string]bool
}

// realise makes the outputs in wanted valid (every output when wanted is
// empty), substituting or building drvPath as needed.
func (r *realiser) realise(drvPath string, wanted []string) error {
	b := r.b
	d, err := b.Load(drvPath)
	if err != nil {
		return err
	}
	outPaths, err := store.LogicalOutputPaths(d)
	if err != nil {
		return err
	}
	cfg := b.Store.Config()
	for name, p := range outPaths {
		outPaths[name] = cfg.RewriteDefaultStoreDir(p)
	}
	names := wanted
	if len(names) == 0 {
		for name := range outPaths {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	substitute, err := substitutesAllowed(drvPath, d)
	if err != nil {
		return err
	}
	done := true
	for _, name := range names {
		p, ok := outPaths[name]
		if !ok {
			return fmt.Errorf("derivation '%s' does not have wanted outputs '%s'", drvPath, name)
		}
		valid, err := b.Store.HasPath(p)
		if err != nil {
			return err
		}
		if valid || substitute && b.trySubstitutePath(p) {
			continue
		}
		done = false
		break
	}
	if done {
		return nil
	}
	if r.built[drvPath] {
		return fmt.Errorf("build %s: outputs %v are not valid after building", drvPath, names)
	}
	r.built[drvPath] = true
	inputs := make([]string, 0, len(d.InputDerivations))
	for inp := range d.InputDerivations {
		inputs = append(inputs, inp)
	}
	sort.Strings(inputs)
	for _, inp := range inputs {
		if err := r.realise(inp, d.InputDerivations[inp]); err != nil {
			return err
		}
	}
	if err := b.buildOne(drvPath, d, outPaths); err != nil {
		return fmt.Errorf("build %s: %w", drvPath, err)
	}
	for _, name := range names {
		valid, err := b.Store.HasPath(outPaths[name])
		if err != nil {
			return err
		}
		if !valid {
			return fmt.Errorf("build %s: output '%s' is not valid after building", drvPath, name)
		}
	}
	return nil
}

// buildOne builds d. Outputs that are already valid are left alone; when
// every output is valid there is nothing to do.
func (b *Builder) buildOne(drvPath string, d *gonixdrv.Derivation, outPaths map[string]string) error {
	missing, err := b.missingOutputs(outPaths)
	if err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}
	if substitute, err := substitutesAllowed(drvPath, d); err != nil {
		return err
	} else if substitute && b.trySubstituteOutputs(missing) {
		return nil
	}
	// From here on only this process may write the outputs. Another one may
	// have built them while this one waited.
	locked := make([]string, 0, len(outPaths))
	for _, p := range outPaths {
		locked = append(locked, p)
	}
	unlock, err := b.Store.LockPaths(locked...)
	if err != nil {
		return err
	}
	defer unlock()
	if missing, err = b.missingOutputs(outPaths); err != nil || len(missing) == 0 {
		return err
	}
	// The sandbox leaves out what is not there, and a builder can miss a file
	// and still succeed.
	for _, src := range d.InputSources {
		if _, err := os.Lstat(local.PhysicalPath(b.Store.Root, src)); err != nil {
			return fmt.Errorf("input source '%s' is not in the store: %w", src, err)
		}
	}
	if err := b.checkRequirements(drvPath, d); err != nil {
		return err
	}
	switch {
	case d.Builder == builtinUnpack:
		return b.buildBuiltinUnpack(drvPath, d, outPaths)
	case d.Builder == "builtin:fetchurl" && isFixedOutput(d):
		return b.buildFetchurl(drvPath, d, outPaths)
	}
	return b.runBuilder(drvPath, d, outPaths)
}

// missingOutputs is the part of outPaths that is not valid.
func (b *Builder) missingOutputs(outPaths map[string]string) (map[string]string, error) {
	missing := map[string]string{}
	for name, p := range outPaths {
		ok, err := b.Store.HasPath(p)
		if err != nil {
			return nil, err
		}
		if !ok {
			missing[name] = p
		}
	}
	return missing, nil
}

// trySubstitutePath substitutes one store path and its references.
func (b *Builder) trySubstitutePath(p string) bool {
	sub := b.Config.Substituter
	if sub == nil {
		return false
	}
	ok, err := sub.TrySubstitute(context.Background(), b.Store, p)
	if err != nil {
		// The build goes on without the cache, but the user has to learn why:
		// a wrong key would otherwise look like an empty cache.
		fmt.Fprintf(os.Stderr, "warning: cannot substitute '%s': %v\n", p, err)
		return false
	}
	return ok
}

func (b *Builder) trySubstituteOutputs(outPaths map[string]string) bool {
	for _, p := range outPaths {
		if !b.trySubstitutePath(p) {
			return false
		}
	}
	return true
}

func isFixedOutput(d *gonixdrv.Derivation) bool {
	if len(d.Outputs) != 1 {
		return false
	}
	o, ok := d.Outputs["out"]
	return ok && o != nil && o.HashAlgorithm != ""
}

func (b *Builder) buildFetchurl(drvPath string, d *gonixdrv.Derivation, outPaths map[string]string) error {
	physOuts := map[string]string{"out": local.PhysicalPath(b.Store.Root, outPaths["out"])}
	if err := local.RemoveStoreTree(physOuts["out"]); err != nil {
		return err
	}
	if err := b.fetchFixedOutputURL(drvPath, d, physOuts["out"]); err != nil {
		return err
	}
	return b.registerRunOutputs(drvPath, d, outPaths, outPaths, physOuts)
}

// checkFixedOutput compares the file or tree at phys with the hash that d
// specifies. It must pass before the output is registered: a registered path
// is trusted by every later build.
func checkFixedOutput(drvPath string, d *gonixdrv.Derivation, outPath, phys string) error {
	want := d.Outputs["out"].Hash
	// The output says it all. The attributes are in __json when the derivation
	// has structured attributes.
	mode, algo, ok := strings.Cut(d.Outputs["out"].HashAlgorithm, ":")
	if !ok {
		mode, algo = "", mode
	}
	var err error
	switch mode {
	case "":
		err = local.VerifyFlatOutput(phys, want, algo)
	case "r":
		err = local.VerifyRecursiveOutput(phys, want)
	case "text":
		err = verifyTextOutput(outPath, phys, want, algo)
	case "git":
		err = local.VerifyGitOutput(phys, want, algo)
	default:
		return fmt.Errorf("unknown hash method '%s' in '%s'", mode, drvPath)
	}
	if err != nil {
		return fixedOutputHashError(drvPath, algo, want, err)
	}
	return nil
}

func fixedOutputHashError(drvPath, algo, want string, err error) error {
	var mm *local.OutputHashMismatch
	if !errors.As(err, &mm) {
		return err
	}
	spec, err1 := sriFromBase16(algo, want)
	got, err2 := sriFromBase16(algo, mm.GotBase16)
	if err1 != nil || err2 != nil {
		return fmt.Errorf("hash mismatch in fixed-output derivation '%s':\n  specified: %s\n     got:    %s", drvPath, want, mm.GotBase16)
	}
	return fmt.Errorf("hash mismatch in fixed-output derivation '%s':\n  specified: %s\n     got:    %s", drvPath, spec, got)
}

func sriFromBase16(algo, base16 string) (string, error) {
	algo = strings.TrimPrefix(algo, "text:")
	algo = strings.TrimPrefix(algo, "git:")
	if algo == "" {
		algo = "sha256"
	}
	raw, err := hex.DecodeString(base16)
	if err != nil {
		return "", err
	}
	var kind nixhash.Algorithm
	switch algo {
	case "md5":
		kind = nixhash.MD5
	case "sha1":
		kind = nixhash.SHA1
	case "sha256":
		kind = nixhash.SHA256
	case "sha512":
		kind = nixhash.SHA512
	default:
		return "", fmt.Errorf("unknown hash algorithm '%s'", algo)
	}
	h, err := nixhash.NewHash(kind, raw)
	if err != nil {
		return "", err
	}
	return h.Format(nixhash.SRI, true), nil
}

func verifyTextOutput(logical, phys, want, algo string) error {
	fi, err := os.Lstat(phys)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Mode()&0o111 != 0 {
		return fmt.Errorf("output path '%s' should be a non-executable regular file since recursive hashing is not enabled (one of outputHashMode={flat,text} is true)", logical)
	}
	raw := strings.TrimPrefix(algo, "text:")
	if raw == "" {
		raw = "sha256"
	}
	return local.VerifyFlatOutput(phys, want, raw)
}

func (b *Builder) fetchFixedOutputURL(drvPath string, d *gonixdrv.Derivation, phys string) error {
	urls := fetchURLs(d)
	if len(urls) == 0 {
		return fmt.Errorf("fixed-output fetchurl missing url")
	}
	// NovaNix's `urls` list: try each in order, and move on after any
	// failure, including a download whose hash is wrong. The last URL's
	// outcome is what the caller verifies and reports.
	var errs []string
	for i, rawURL := range urls {
		err := b.fetchOneURL(d, rawURL, phys)
		if err == nil && i < len(urls)-1 {
			err = checkFixedOutput(drvPath, d, d.Outputs["out"].Path, phys)
		}
		if err == nil {
			return nil
		}
		_ = local.RemoveStoreTree(phys)
		if len(urls) == 1 {
			return err
		}
		errs = append(errs, fmt.Sprintf("%s: %v", rawURL, err))
	}
	return fmt.Errorf("builtin:fetchurl: every URL failed:\n%s", strings.Join(errs, "\n"))
}

// fetchURLs is the derivation's `urls` (whitespace-separated, as NovaNix's
// fetchurl writes it) or, without one, its `url`.
func fetchURLs(d *gonixdrv.Derivation) []string {
	if v, ok := d.Env["urls"]; ok {
		return strings.FieldsFunc(v, func(r rune) bool {
			return r < 0x80 && (r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || r == '\v')
		})
	}
	if v := d.Env["url"]; v != "" {
		return []string{v}
	}
	return nil
}

// fetchAttempts and fetchRetryBase are NovaNix's per-URL retry policy for
// transient failures: five attempts, exponential backoff from 250ms.
const (
	fetchAttempts  = 5
	fetchRetryBase = 250 * time.Millisecond
)

type transientFetchError struct{ err error }

func (e transientFetchError) Error() string { return e.err.Error() }

func (b *Builder) fetchOneURL(d *gonixdrv.Derivation, rawURL, phys string) error {
	var err error
	for attempt := 0; attempt < fetchAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(fetchRetryBase << (attempt - 1))
		}
		err = b.fetchOneURLOnce(d, rawURL, phys)
		var te transientFetchError
		if err == nil || !errors.As(err, &te) {
			return err
		}
		_ = local.RemoveStoreTree(phys)
	}
	return err
}

// transientStatus reports whether an HTTP status is worth retrying: server
// errors and 408/429, but not the 5xx codes that cannot change on retry.
func transientStatus(code int) bool {
	switch code {
	case 408, 429:
		return true
	case 501, 505, 511:
		return false
	}
	return code >= 500
}

func (b *Builder) fetchOneURLOnce(d *gonixdrv.Derivation, rawURL, phys string) error {
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	var r io.ReadCloser
	switch u.Scheme {
	case "file":
		f, err := os.Open(fileURLPath(u))
		if err != nil {
			return err
		}
		r = f
	default:
		resp, err := http.Get(rawURL)
		if err != nil {
			return transientFetchError{err}
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			err := fmt.Errorf("fetchurl HTTP %s", resp.Status)
			if transientStatus(resp.StatusCode) {
				return transientFetchError{err}
			}
			return err
		}
		r = resp.Body
	}
	defer r.Close()
	if err := os.MkdirAll(filepath.Dir(phys), 0o755); err != nil {
		return err
	}
	body := &fetchReader{r: r}
	if d.Env["unpack"] == "1" {
		if err := unpackFetched(body, rawURL, phys); err != nil {
			return body.wrap(err)
		}
	} else {
		f, err := os.OpenFile(phys, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, body)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return body.wrap(err)
		}
	}
	if d.Env["executable"] == "1" {
		fi, err := os.Lstat(phys)
		if err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			if err := store.MarkExecutable(phys); err != nil {
				return err
			}
		}
	}
	return local.MakeReadOnly(phys)
}

// unpackFetched restores a downloaded NAR at phys, as builtin:fetchurl does
// for `unpack`. Like Nix, only a .xz URL is decompressed.
func unpackFetched(r io.Reader, rawURL, phys string) error {
	if strings.HasSuffix(rawURL, ".xz") {
		xr, err := xz.NewReader(r)
		if err != nil {
			return err
		}
		r = xr
	}
	return local.RestoreNAR(r, phys)
}

// fetchReader remembers whether reading the download failed, so that only a
// broken transfer is retried and not, for example, a full disk.
type fetchReader struct {
	r   io.Reader
	err error
}

func (f *fetchReader) Read(p []byte) (int, error) {
	n, err := f.r.Read(p)
	if err != nil && err != io.EOF {
		f.err = err
	}
	return n, err
}

func (f *fetchReader) wrap(err error) error {
	if err != nil && f.err != nil {
		return transientFetchError{err}
	}
	return err
}

// fileURLPath is the local path of a file:// URL. On Windows the URL path of
// file:///C:/x is /C:/x, and the leading slash is not part of the path.
func fileURLPath(u *url.URL) string {
	p := u.Path
	if runtime.GOOS == "windows" && len(p) > 2 && p[0] == '/' && p[2] == ':' {
		p = p[1:]
	}
	return filepath.FromSlash(p)
}

func (b *Builder) runBuilder(drvPath string, d *gonixdrv.Derivation, outPaths map[string]string) error {
	if nativeBuilds {
		return b.runNativeBuilder(drvPath, d, outPaths)
	}
	cfg := b.Store.Config()
	if cfg.LogicalStoreDir() != store.DefaultStoreDir && !b.Config.AllowRelocated {
		return fmt.Errorf("logical store directory is %q (expected %q); set AllowRelocated only for tests", cfg.LogicalStoreDir(), store.DefaultStoreDir)
	}
	tmpDir, err := os.MkdirTemp("", "goonix-build-")
	if err != nil {
		return err
	}
	// Builders leave read-only directories behind.
	defer func() { _ = local.RemoveStoreTree(tmpDir) }()

	physOuts := make(map[string]string, len(outPaths))
	for name, logical := range outPaths {
		physOuts[name] = local.PhysicalPath(b.Store.Root, logical)
	}
	// Only outputs that are not valid leave the sandbox. What an interrupted
	// build left at their paths must not end up in the new output.
	missing, err := b.missingOutputs(outPaths)
	if err != nil {
		return err
	}
	missingPhys := make(map[string]string, len(missing))
	for name := range missing {
		missingPhys[name] = physOuts[name]
		if err := local.RemoveStoreTree(physOuts[name]); err != nil {
			return err
		}
	}
	err = b.buildInSandbox(drvPath, d, outPaths, missingPhys, tmpDir)
	if errors.Is(err, errMountFallback) {
		if !b.Config.AllowRelocated {
			err = fmt.Errorf("cannot build with logical /nix/store paths: %w (set AllowRelocated for tests only, or enable user namespaces for bind mount)", err)
		} else {
			err = b.buildRelocated(drvPath, d, outPaths, physOuts, missing, tmpDir)
		}
	}
	if err != nil {
		removePhysOutputs(missingPhys)
		return err
	}
	return b.registerRunOutputs(drvPath, d, outPaths, missing, missingPhys)
}

// buildInSandbox runs the builder of d in a sandbox and moves the outputs in
// physOuts to their physical paths.
func (b *Builder) buildInSandbox(drvPath string, d *gonixdrv.Derivation, outPaths, physOuts map[string]string, tmpDir string) error {
	inputs, err := b.inputClosure(d)
	if err != nil {
		return err
	}
	rewrite := func(s string) string { return b.rewriteValueLogical(s, outPaths) }
	s := &buildSpawn{
		system:     d.Platform,
		builder:    d.Builder,
		tmpDir:     tmpDir,
		inputs:     b.physicalPaths(inputs),
		outPaths:   outPaths,
		privateNet: !isFixedOutput(d),
	}
	for _, a := range d.Arguments {
		s.args = append(s.args, rewrite(a))
	}
	if s.env, err = b.prepareBuild(drvPath, d, outPaths, tmpDir, sandboxBuildDir, rewrite); err != nil {
		return err
	}
	// Outputs are renamed into place, so the sandbox is in the store too.
	storeDir := filepath.Dir(local.PhysicalPath(b.Store.Root, drvPath))
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		return err
	}
	parent, err := os.MkdirTemp(storeDir, local.BuildRootPrefix)
	if err != nil {
		return err
	}
	defer func() { _ = local.RemoveStoreTree(parent) }()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0o750); err != nil {
		return err
	}
	if err := b.runSandboxed(s, root); err != nil {
		return err
	}
	// The builder owned these directories. Following a link would leave the
	// sandbox.
	for dir := filepath.Join(root, store.DefaultStoreDir); dir != root; dir = filepath.Dir(dir) {
		if fi, err := os.Lstat(dir); err != nil {
			return err
		} else if !fi.IsDir() {
			return fmt.Errorf("path '%s' is not a directory", dir)
		}
	}
	for name, phys := range physOuts {
		built := filepath.Join(root, outPaths[name])
		if err := checkBuiltOutput(drvPath, name, outPaths[name], built); err != nil {
			return err
		}
		if err := local.MakeReadOnly(built); err != nil {
			return err
		}
		if err := local.MoveStoreTree(built, phys); err != nil {
			return err
		}
	}
	return nil
}

// checkBuiltOutput refuses an output that is not there, or that somebody else
// could have written to.
func checkBuiltOutput(drvPath, name, logical, phys string) error {
	fi, err := os.Lstat(phys)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("builder for '%s' failed to produce output path for output '%s' at '%s'", drvPath, name, logical)
	}
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink == 0 && fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("suspicious ownership or permission on '%s' for output '%s'; rejecting this build output", logical, name)
	}
	return nil
}

// buildRelocated runs the builder of d without a sandbox, against the physical
// store. Tests use it where there are no user namespaces.
func (b *Builder) buildRelocated(drvPath string, d *gonixdrv.Derivation, outPaths, physOuts, missing map[string]string, tmpDir string) error {
	rewrite := func(s string) string { return b.rewriteValuePhys(s, d, outPaths, physOuts) }
	args := make([]string, 0, len(d.Arguments))
	for _, a := range d.Arguments {
		args = append(args, rewrite(a))
	}
	env, err := b.prepareBuild(drvPath, d, outPaths, tmpDir, tmpDir, rewrite)
	if err != nil {
		return err
	}
	cmd := exec.Command(d.Builder, args...)
	cmd.Dir = tmpDir
	cmd.Env = env
	cmd.Stdout = b.log()
	cmd.Stderr = b.log()
	restore, err := b.stashValidOutputs(outPaths, physOuts, missing)
	if err != nil {
		return err
	}
	runErr := cmd.Run()
	if err := restore(); err != nil {
		return err
	}
	return runErr
}

// stashValidOutputs moves the outputs that are already valid out of the way
// of a builder that writes straight into the physical store. The returned
// function puts them back over whatever the builder wrote there. They are not
// valid in between, so a run that is killed leaves outputs to build again and
// not wrong ones.
func (b *Builder) stashValidOutputs(outPaths, physOuts, missing map[string]string) (func() error, error) {
	type stash struct {
		logical, phys, dir string
		meta               local.PathMeta
	}
	var stashed []stash
	restore := func() error {
		var errs []error
		for _, s := range stashed {
			err := local.RemoveStoreTree(s.phys)
			if err == nil {
				err = local.MoveStoreTree(filepath.Join(s.dir, "out"), s.phys)
			}
			if err == nil {
				err = b.Store.RegisterPath(local.PathInfo{Path: s.logical, PathMeta: s.meta})
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("restoring '%s' from '%s': %w", s.logical, s.dir, err))
				continue
			}
			_ = os.RemoveAll(s.dir)
		}
		return errors.Join(errs...)
	}
	for name, logical := range outPaths {
		if _, ok := missing[name]; ok {
			continue
		}
		s := stash{logical: logical, phys: physOuts[name]}
		var err error
		if s.meta, err = b.Store.QueryPathMeta(logical); err != nil {
			return nil, errors.Join(err, restore())
		}
		if s.dir, err = os.MkdirTemp(filepath.Dir(s.phys), local.ValidStashPrefix); err != nil {
			return nil, errors.Join(err, restore())
		}
		if err = b.Store.Invalidate(logical); err == nil {
			if err = local.MoveStoreTree(s.phys, filepath.Join(s.dir, "out")); err != nil {
				err = errors.Join(err, b.Store.RegisterPath(local.PathInfo{Path: logical, PathMeta: s.meta}))
			}
		}
		if err != nil {
			_ = os.Remove(s.dir)
			return nil, errors.Join(err, restore())
		}
		stashed = append(stashed, s)
	}
	return restore, nil
}

// registerRunOutputs scans, checks and registers the outputs in missing, which
// are at physOuts, or removes them. The other outputs in outPaths were valid
// before the build.
func (b *Builder) registerRunOutputs(drvPath string, d *gonixdrv.Derivation, outPaths, missing, physOuts map[string]string) error {
	infos, err := b.scanOutputs(d, outPaths, missing, physOuts)
	var order []string
	if err == nil {
		order, err = b.checkOutputs(drvPath, d, outPaths, physOuts, infos)
	}
	if err != nil {
		removePhysOutputs(physOuts)
		return err
	}
	// A path is only registered when all that it refers to is, so an
	// interruption leaves no output without its references.
	for _, outName := range order {
		logicalOut, info := outPaths[outName], infos[outName]
		if err := b.Store.RecordDerivationOutput(drvPath, outName, logicalOut); err != nil {
			return err
		}
		info.Deriver = drvPath
		if isFixedOutput(d) {
			if info.CA, err = fixedContentAddress(d); err != nil {
				return err
			}
		}
		if err := b.Store.RegisterPath(local.PathInfo{Path: logicalOut, PathMeta: info}); err != nil {
			return err
		}
	}
	return nil
}

// fixedContentAddress is the content address of the output of d, which has a
// fixed hash.
func fixedContentAddress(d *gonixdrv.Derivation) (string, error) {
	out := d.Outputs["out"]
	hash, err := hex.DecodeString(out.Hash)
	if err != nil {
		return "", err
	}
	method := out.HashAlgorithm
	if !strings.HasPrefix(method, "text:") {
		method = "fixed:" + method
	}
	return method + ":" + nixbase32.EncodeToString(hash), nil
}

// scanOutputs gives the outputs in missing their final metadata and reads them.
func (b *Builder) scanOutputs(d *gonixdrv.Derivation, outPaths, missing, physOuts map[string]string) (map[string]local.PathMeta, error) {
	// An output can refer to the inputs and to the outputs. The store holds
	// other paths too, and a build does not know about them.
	known, err := b.inputClosure(d)
	if err != nil {
		return nil, err
	}
	also := slices.Collect(maps.Values(outPaths))
	for _, p := range also {
		known[p] = struct{}{}
	}
	infos := make(map[string]local.PathMeta, len(missing))
	for outName, logicalOut := range missing {
		if err := local.MakeReadOnly(physOuts[outName]); err != nil {
			return nil, err
		}
		var info local.PathMeta
		if info.Refs, err = b.Store.ScanPathReferencesAmong(logicalOut, also); err != nil {
			return nil, err
		}
		info.Refs = slices.DeleteFunc(info.Refs, func(p string) bool {
			_, ok := known[p]
			return !ok
		})
		if info.NarHash, info.NarSize, err = local.NarHashAndSize(physOuts[outName]); err != nil {
			return nil, err
		}
		infos[outName] = info
	}
	return infos, nil
}

// prepareBuild writes the files that the builder of d finds in its build
// directory, and returns its environment, in Nix's order. tmpDir is that
// directory on the host and buildDir where the builder sees it. rewrite
// replaces output placeholders.
func (b *Builder) prepareBuild(drvPath string, d *gonixdrv.Derivation, outPaths map[string]string, tmpDir, buildDir string, rewrite func(string) string) ([]string, error) {
	structured := d.Env["__json"] != ""
	cores, err := builderCores()
	if err != nil {
		return nil, err
	}
	// The derivation's own variables win over these.
	env := map[string]string{
		"PATH":            "/path-not-set",
		"HOME":            "/homeless-shelter",
		"NIX_STORE":       b.Store.Config().LogicalStoreDir(),
		"NIX_BUILD_CORES": cores,
	}
	if structured {
		if err := b.writeStructuredAttrsFiles(d, outPaths, tmpDir); err != nil {
			return nil, err
		}
	} else {
		passAsFile := strings.Fields(d.Env["passAsFile"])
		// In order, because one variable can be the path of another.
		for _, k := range slices.Sorted(maps.Keys(d.Env)) {
			v := d.Env[k]
			if !slices.Contains(passAsFile, k) {
				env[k] = v
				continue
			}
			file := passAsFileName(k)
			if err := os.WriteFile(filepath.Join(tmpDir, file), []byte(rewrite(v)), 0o644); err != nil {
				return nil, err
			}
			env[k+"Path"] = filepath.Join(buildDir, file)
		}
		if err := b.writeReferenceGraphs(d, tmpDir); err != nil {
			return nil, err
		}
	}
	// And these win over the derivation's.
	for _, k := range []string{"NIX_BUILD_TOP", "TMPDIR", "TEMPDIR", "TMP", "TEMP", "PWD"} {
		env[k] = buildDir
	}
	if isFixedOutput(d) {
		env["NIX_OUTPUT_CHECKED"] = "1"
		names, _, err := stringsAttr(drvPath, d, "impureEnvVars")
		if err != nil {
			return nil, err
		}
		for _, k := range names {
			env[k] = os.Getenv(k)
		}
	}
	env["NIX_LOG_FD"] = "2"
	env["TERM"] = "xterm-256color"
	if structured {
		env["NIX_ATTRS_JSON_FILE"] = filepath.Join(buildDir, ".attrs.json")
		env["NIX_ATTRS_SH_FILE"] = filepath.Join(buildDir, ".attrs.sh")
	}
	out := make([]string, 0, len(env))
	for _, k := range slices.Sorted(maps.Keys(env)) {
		out = append(out, rewrite(k+"="+env[k]))
	}
	return out, nil
}

// stringsAttr is the list of strings that d has for name. Without structured
// attributes it is the words of the variable.
func stringsAttr(drvPath string, d *gonixdrv.Derivation, name string) (list []string, ok bool, err error) {
	if d.Env["__json"] == "" {
		v, ok := d.Env[name]
		return strings.Fields(v), ok, nil
	}
	doc, err := parseNixJSON(d.Env["__json"])
	if err != nil {
		return nil, false, err
	}
	v, ok := doc[name]
	if !ok {
		return nil, false, nil
	}
	bad := fmt.Errorf("attribute '%s' of derivation '%s' must be a list of strings", name, path.Base(drvPath))
	items, isList := v.([]any)
	if !isList {
		return nil, true, bad
	}
	for _, item := range items {
		s, isString := item.(string)
		if !isString {
			return nil, true, bad
		}
		list = append(list, s)
	}
	return list, true, nil
}

// builderCores is the cores setting, which is the number of CPUs by default. 0
// is passed on: GNU make takes -j0 for every CPU.
func builderCores() (string, error) {
	settings, err := loadNixSettings()
	if err != nil {
		return "", err
	}
	if v := settings["cores"]; v != "" {
		return v, nil
	}
	return strconv.Itoa(runtime.NumCPU()), nil
}

func passAsFileName(name string) string {
	sum := sha256.Sum256([]byte(name))
	return ".attr-" + nixbase32.EncodeToString(sum[:])
}

func (b *Builder) rewriteValuePhys(val string, d *gonixdrv.Derivation, outPaths, physOuts map[string]string) string {
	cfg := b.Store.Config()
	out := val
	for name, logical := range outPaths {
		phys := physOuts[name]
		out = strings.ReplaceAll(out, store.OutputPlaceholder(name), phys)
		out = strings.ReplaceAll(out, cfg.RewriteDefaultStoreDir(store.OutputPlaceholder(name)), phys)
		out = strings.ReplaceAll(out, logical, phys)
	}
	for _, src := range d.InputSources {
		phys := local.PhysicalPath(b.Store.Root, src)
		out = strings.ReplaceAll(out, src, phys)
	}
	for inp := range d.InputDerivations {
		out = strings.ReplaceAll(out, inp, local.PhysicalPath(b.Store.Root, inp))
		if b.Load != nil {
			if dep, err := b.Load(inp); err == nil && dep != nil {
				if depOuts, err := store.LogicalOutputPaths(dep); err == nil {
					for _, logical := range depOuts {
						out = strings.ReplaceAll(out, logical, local.PhysicalPath(b.Store.Root, logical))
					}
				}
			}
		}
	}
	return cfg.RewriteDefaultStoreDir(out)
}

// rewriteValueLogical replaces output placeholders by the output paths.
func (b *Builder) rewriteValueLogical(val string, outPaths map[string]string) string {
	cfg := b.Store.Config()
	for name, logical := range outPaths {
		val = strings.ReplaceAll(val, store.OutputPlaceholder(name), logical)
		val = strings.ReplaceAll(val, cfg.RewriteDefaultStoreDir(store.OutputPlaceholder(name)), logical)
	}
	return cfg.RewriteDefaultStoreDir(val)
}

func removePhysOutputs(physOuts map[string]string) {
	for _, p := range physOuts {
		_ = local.RemoveStoreTree(p)
	}
}

// physicalPaths are the physical paths of the store paths in set, sorted.
func (b *Builder) physicalPaths(set map[string]struct{}) []string {
	phys := make([]string, 0, len(set))
	for _, p := range slices.Sorted(maps.Keys(set)) {
		phys = append(phys, local.PhysicalPath(b.Store.Root, p))
	}
	return phys
}

// DefaultSubstituter returns a cache.nixos.org client.
func DefaultSubstituter() Substituter {
	return substituter.NewClient(substituter.Config{})
}
