// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

// Package substituter fetches signed paths from a Nix binary cache (Phase 6).
package substituter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/nix-community/go-nix/pkg/narinfo/signature"
	"github.com/nix-community/go-nix/pkg/nixbase32"
	"github.com/nix-community/go-nix/pkg/nixhash"
	"github.com/nix-community/go-nix/pkg/storepath"

	"github.com/connerohnesorge/goonix/internal/store/local"
)

const defaultCache = "https://cache.nixos.org"

// cache.nixos.org-1 trusted public key (same as Nix defaults).
const cacheNixOSPublicKey = "cache.nixos.org-1:6NCHdD59X431o0gWypbMrAURkbJ16ZPMQFGspcDShjY="

const (
	// narInfoJobs and narJobs limit how many narinfo files and NARs a client
	// downloads at a time. They are Nix's http-connections and half of its
	// max-substitution-jobs, since unpacking keeps a processor busy.
	narInfoJobs = 25
	narJobs     = 8
	// diskJobs limits how many narinfo files it reads from disk at a time.
	diskJobs = 8
	// disabledFor is how long a cache that cannot be reached is left alone.
	disabledFor = time.Minute
)

// Config configures binary cache access.
type Config struct {
	// CacheURL is an http, https or file URL. As in Nix, a query string holds
	// settings and is not sent: "?trusted=true" accepts paths without a
	// trusted signature, and others are ignored.
	CacheURL   string
	HTTPClient *http.Client
	// TrustedKeys defaults to cache.nixos.org-1 when empty.
	TrustedKeys []signature.PublicKey
	// RequireSig rejects substitution when no valid signature is present (default true).
	RequireSig *bool
	// RetryDelay is the wait before the second attempt of a download. It
	// doubles each time. The default is Nix's 250 ms.
	RetryDelay time.Duration
	// StallTimeout is how long a server may send nothing before the download
	// starts again. The default is Nix's 5 minutes.
	StallTimeout time.Duration
}

// Client downloads narinfo + NAR payloads into a local store. Calls at the same
// time share its limits and what they download.
type Client struct {
	cfg        Config
	base       string // CacheURL without its settings
	requireSig bool

	narInfoLimit, narLimit, diskLimit limit

	cacheInfos flights[struct{}]
	narInfos   flights[*NarInfo]
	nars       flights[struct{}]

	mu            sync.Mutex
	infoOK        bool // nix-cache-info was checked
	disabledUntil time.Time
	// disabledBy is why, until a caller got it. The others get errDisabled.
	disabledBy error
}

// errDisabled ends the calls that run while the cache goes down.
var errDisabled = errors.New("the binary cache went down")

// NewClient constructs a substituter client.
func NewClient(cfg Config) *Client {
	if cfg.CacheURL == "" {
		cfg.CacheURL = defaultCache
	}
	if cfg.HTTPClient == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.MaxIdleConnsPerHost = narInfoJobs
		cfg.HTTPClient = &http.Client{Transport: tr, CheckRedirect: checkRedirect}
	}
	if len(cfg.TrustedKeys) == 0 {
		pk, err := signature.ParsePublicKey(cacheNixOSPublicKey)
		if err != nil {
			panic(err) // the key is a constant
		}
		cfg.TrustedKeys = []signature.PublicKey{pk}
	}
	if cfg.RetryDelay == 0 {
		cfg.RetryDelay = 250 * time.Millisecond
	}
	if cfg.StallTimeout == 0 {
		cfg.StallTimeout = 5 * time.Minute
	}
	c := &Client{
		cfg:          cfg,
		requireSig:   cfg.RequireSig == nil || *cfg.RequireSig,
		narInfoLimit: make(limit, narInfoJobs),
		narLimit:     make(limit, narJobs),
		diskLimit:    make(limit, diskJobs),
	}
	base, settings, _ := strings.Cut(cfg.CacheURL, "?")
	c.base = strings.TrimRight(base, "/")
	if strings.HasPrefix(c.base, "file://") {
		// From here on it is a path, to which file names are added as they are.
		if path, err := url.PathUnescape(c.base); err == nil {
			c.base = path
		}
	}
	if q, err := url.ParseQuery(settings); err == nil && (q.Get("trusted") == "true" || q.Get("trusted") == "1") {
		c.requireSig = false
	}
	return c
}

type foundKey struct{}

// WithFound returns a context with which TrySubstitute calls found when the cache
// has the path, before it asks for what that refers to and downloads anything.
// Until found returns nothing more happens, so it can wait for a turn. Nix asks its
// caches first, and starts to build and to download after that.
func WithFound(ctx context.Context, found func()) context.Context {
	return context.WithValue(ctx, foundKey{}, found)
}

// TrySubstitute makes storePath and everything it refers to valid in st, from
// the cache. It returns false without an error when the cache does not have
// storePath, or could not be reached a moment ago. Of the calls that run while
// the cache goes down, one says how, and the others only that it did.
//
// Cancelling ctx ends the call, but not in the middle of a query of the store or
// of a NAR that comes from a file:// cache.
func (c *Client) TrySubstitute(ctx context.Context, st *local.Store, storePath string) (bool, error) {
	if c == nil {
		return false, nil
	}
	if ok, err := st.HasPath(storePath); err != nil || ok {
		return ok, err
	}
	if c.disabled() {
		return false, nil
	}
	ok, err := c.substitute(ctx, st, storePath)
	return ok, c.reason(err)
}

func (c *Client) disabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.disabledUntil)
}

func (c *Client) disable(why error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !time.Now().Before(c.disabledUntil) {
		c.disabledUntil = time.Now().Add(disabledFor)
		c.disabledBy = why
	}
	return errDisabled
}

// reason is err for the caller of the client. For errDisabled that is what
// happened, unless another caller got it.
func (c *Client) reason(err error) error {
	if !errors.Is(err, errDisabled) {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disabledBy != nil {
		err, c.disabledBy = c.disabledBy, nil
	}
	return err
}

func (c *Client) substitute(ctx context.Context, st *local.Store, storePath string) (bool, error) {
	// The first failure ends all other downloads, and is what is reported.
	ctx, fail := context.WithCancelCause(ctx)
	defer fail(nil)
	if err := c.checkCacheInfo(ctx, st.StoreDir()); err != nil {
		return false, err
	}
	// Nothing is downloaded before everything is known to be there and signed.
	infos, err := c.closure(ctx, fail, st, storePath)
	if err != nil || infos == nil {
		return false, err
	}
	if err := c.checkAcyclic(infos); err != nil {
		return false, err
	}
	done := make(map[string]chan struct{}, len(infos))
	for p := range infos {
		done[p] = make(chan struct{})
	}
	for p, ni := range infos {
		go func() {
			defer close(done[p])
			// A path becomes valid after the paths it refers to.
			for _, ref := range ni.refPaths() {
				if ready, ok := done[ref]; ok && ref != p {
					<-ready
				}
			}
			if ctx.Err() != nil {
				return
			}
			_, err := c.nars.do(ctx, st.Root+"\x00"+p, func() (struct{}, error) {
				return struct{}{}, c.fetchMissing(ctx, st, ni)
			})
			if err != nil {
				fail(err)
			}
		}()
	}
	for _, ready := range done {
		<-ready
	}
	return ctx.Err() == nil, context.Cause(ctx)
}

// fetchMissing downloads a path, unless another call did so in the meantime.
func (c *Client) fetchMissing(ctx context.Context, st *local.Store, ni *NarInfo) error {
	if ok, err := st.HasPath(ni.StorePath); err != nil || ok {
		return err
	}
	return c.fetchPath(ctx, st, ni)
}

// checkAcyclic refuses paths that refer to each other in a circle. None of
// them could become valid first.
func (c *Client) checkAcyclic(infos map[string]*NarInfo) error {
	const visiting, visited = 1, 2
	state := make(map[string]int, len(infos))
	var visit func(p string) error
	visit = func(p string) error {
		ni, ok := infos[p]
		if !ok || state[p] == visited {
			return nil
		}
		state[p] = visiting
		for _, ref := range ni.refPaths() {
			if ref == p {
				continue
			}
			if state[ref] == visiting {
				return fmt.Errorf("cycle detected in the references of '%s' from '%s'", ref, p)
			}
			if err := visit(ref); err != nil {
				return err
			}
		}
		state[p] = visited
		return nil
	}
	for p := range infos {
		if err := visit(p); err != nil {
			return err
		}
	}
	return nil
}

// checkCacheInfo refuses a cache that was made for another store directory. A
// cache without a nix-cache-info file is taken as it is.
func (c *Client) checkCacheInfo(ctx context.Context, storeDir string) error {
	_, err := c.cacheInfos.do(ctx, storeDir, func() (struct{}, error) {
		return struct{}{}, c.fetchCacheInfo(ctx, storeDir)
	})
	return err
}

func (c *Client) fetchCacheInfo(ctx context.Context, storeDir string) error {
	c.mu.Lock()
	known := c.infoOK
	c.mu.Unlock()
	if known {
		return nil
	}
	info, err := c.get(ctx, "nix-cache-info")
	if err != nil && !errors.Is(err, errNotFound) {
		return err
	}
	for _, line := range strings.Split(info, "\n") {
		if name, value, _ := strings.Cut(line, ":"); name == "StoreDir" {
			if value = strings.TrimSpace(value); value != storeDir {
				return fmt.Errorf("binary cache '%s' is for Nix stores with prefix '%s', not '%s'", c.base, value, storeDir)
			}
		}
	}
	c.mu.Lock()
	c.infoOK = true
	c.mu.Unlock()
	return nil
}

// closure returns the narinfo of storePath and of everything it refers to that
// is not valid yet, or nil when the cache does not have storePath. The first
// failure is passed to fail, which cancels ctx.
func (c *Client) closure(ctx context.Context, fail context.CancelCauseFunc, st *local.Store, storePath string) (map[string]*NarInfo, error) {
	type answer struct {
		path string
		ni   *NarInfo // nil when the path is valid already
		err  error
	}
	infos := map[string]*NarInfo{}
	seen := map[string]bool{storePath: true}
	for level := []string{storePath}; len(level) > 0; {
		answers := make(chan answer, len(level))
		jobs := make(chan struct{}, narInfoJobs)
		for _, p := range level {
			go func() {
				jobs <- struct{}{}
				defer func() { <-jobs }()
				if ok, err := st.HasPath(p); err != nil || ok {
					answers <- answer{path: p, err: err}
					return
				}
				ni, err := c.narInfos.do(ctx, st.Root+"\x00"+p, func() (*NarInfo, error) {
					return c.narInfo(ctx, newNarInfoCache(st.Root, c.base), p)
				})
				if err != nil && !errors.Is(err, errNotFound) {
					// Before another lookup takes this one's place.
					fail(err)
				}
				answers <- answer{p, ni, err}
			}()
		}
		var next []string
		for range level {
			a := <-answers
			switch {
			case errors.Is(a.err, errNotFound) && a.path == storePath:
				return nil, nil
			case errors.Is(a.err, errNotFound):
				fail(fmt.Errorf("'%s' needs '%s', which the binary cache '%s' does not have", storePath, a.path, c.base))
			case a.err != nil:
				fail(a.err)
			case a.ni != nil:
				infos[a.path] = a.ni
				for _, ref := range a.ni.refPaths() {
					if !seen[ref] {
						seen[ref] = true
						next = append(next, ref)
					}
				}
			}
		}
		if ctx.Err() != nil {
			return nil, context.Cause(ctx)
		}
		if found, ok := ctx.Value(foundKey{}).(func()); ok && level[0] == storePath && infos[storePath] != nil {
			found()
		}
		level = next
	}
	return infos, nil
}

// narInfo returns the checked narinfo of storePath, from disk if it is recent.
func (c *Client) narInfo(ctx context.Context, disk narInfoCache, storePath string) (*NarInfo, error) {
	file, err := narInfoFile(storePath)
	if err != nil {
		return nil, err
	}
	// Not the place of a download: what is on disk does not wait for a server.
	if err := c.diskLimit.enter(ctx); err != nil {
		return nil, err
	}
	text, ok := disk.get(file)
	c.diskLimit.leave()
	if ok {
		if text == "" {
			return nil, fmt.Errorf("'%s' %w", c.url(file), errNotFound)
		}
		// The keys may have changed since. The cache may have a new answer.
		if ni, err := c.checkNarInfo(text, storePath); err == nil {
			return ni, nil
		}
	}
	text, err = c.getNarInfo(ctx, file)
	if errors.Is(err, errNotFound) {
		disk.put(file, "")
	}
	if err != nil {
		return nil, err
	}
	ni, err := c.checkNarInfo(text, storePath)
	if err != nil {
		return nil, err
	}
	disk.put(file, text)
	return ni, nil
}

// checkNarInfo parses a narinfo and checks that it is about storePath and that
// a trusted key signed it.
func (c *Client) checkNarInfo(text, storePath string) (*NarInfo, error) {
	ni, err := ParseNarInfo(text)
	if err != nil {
		return nil, fmt.Errorf("'%s' in binary cache '%s': %w", storePath, c.base, err)
	}
	if ni.StorePath != storePath {
		return nil, fmt.Errorf("binary cache '%s' has '%s' where '%s' should be", c.base, ni.StorePath, storePath)
	}
	if !c.requireSig {
		return ni, nil
	}
	fingerprint := ni.Fingerprint()
	for _, s := range ni.Sigs {
		sig, err := signature.ParseSignature(s)
		if err == nil && signature.VerifyFirst(fingerprint, []signature.Signature{sig}, c.cfg.TrustedKeys) {
			return ni, nil
		}
	}
	return nil, fmt.Errorf("cannot use '%s' from '%s' because it lacks a signature by a trusted key", storePath, c.base)
}

// fetchPath downloads one path. What it refers to is valid.
func (c *Client) fetchPath(ctx context.Context, st *local.Store, ni *NarInfo) error {
	info := local.PathInfo{Path: ni.StorePath, PathMeta: local.PathMeta{
		NarHash: ni.NarHash.Format(nixhash.NixBase32, false),
		NarSize: int64(ni.NarSize),
		Refs:    ni.refPaths(),
		Sigs:    ni.Sigs,
	}}
	if ni.Deriver != "" {
		info.Deriver = storepath.StoreDir + "/" + ni.Deriver
	}
	// Signatures do not cover the content address. Nix refuses a wrong one,
	// and goonix does without it.
	if st.Config().ContentAddressed(info.Path, ni.CA, info.Refs) {
		info.CA = ni.CA
	}
	// The place is kept between attempts, and given up to wait for the lock of
	// the path, whose owner may need a download itself.
	if err := c.narLimit.enter(ctx); err != nil {
		return err
	}
	leave := sync.OnceFunc(c.narLimit.leave)
	defer leave()
	err := c.retry(ctx, func() error {
		body, err := c.open(ctx, ni.URL)
		if err != nil {
			return err
		}
		defer body.Close()
		file := &fileChecker{r: body, h: sha256.New(), ni: ni}
		nar, err := decompressReader(file, ni.Compression)
		if err != nil {
			return err
		}
		defer nar.Close()
		return st.ImportPath(ctx, info, checkAtEOF{nar, file}, leave)
	})
	if err != nil {
		// The narinfo may be an old one from disk, and the fields about the
		// file are not signed. Next time the cache is asked again.
		if file, err := narInfoFile(ni.StorePath); err == nil {
			newNarInfoCache(st.Root, c.base).forget(file)
		}
	}
	return err
}

// fileChecker compares what is read through it with the narinfo's FileHash and
// FileSize. Nix does not: it relies on the NAR hash alone.
type fileChecker struct {
	r  io.Reader
	h  hash.Hash
	n  uint64
	ni *NarInfo
}

// maxSize is how long the file can be. Without a FileSize that is what a NAR
// that does not compress takes, so that a server cannot send padding forever.
func (f *fileChecker) maxSize() uint64 {
	if f.ni.FileSize != 0 {
		return f.ni.FileSize
	}
	return f.ni.NarSize + f.ni.NarSize/8 + 1<<20
}

func (f *fileChecker) Read(p []byte) (int, error) {
	n, err := f.r.Read(p)
	f.h.Write(p[:n])
	f.n += uint64(n)
	if f.n > f.maxSize() {
		return 0, fmt.Errorf("'%s' is longer than the %d bytes that its narinfo allows", f.ni.URL, f.maxSize())
	}
	return n, err
}

func (f *fileChecker) check() error {
	// A decompressor may stop before the end of the file.
	if _, err := io.Copy(io.Discard, f); err != nil {
		return err
	}
	if f.ni.FileSize != 0 && f.n != f.ni.FileSize {
		return fmt.Errorf("'%s' has %d bytes, and its narinfo says %d", f.ni.URL, f.n, f.ni.FileSize)
	}
	if want := f.ni.FileHash; want != nil && hex.EncodeToString(f.h.Sum(nil)) != want.Format(nixhash.Base16, false) {
		return fmt.Errorf("'%s' does not have the hash %s that its narinfo says", f.ni.URL, want.Format(nixhash.NixBase32, true))
	}
	return nil
}

// checkAtEOF is a decompressed NAR that only ends without an error when the
// compressed file is the right one.
type checkAtEOF struct {
	io.Reader
	file *fileChecker
}

func (c checkAtEOF) Read(p []byte) (int, error) {
	n, err := c.Reader.Read(p)
	if err == io.EOF {
		if checkErr := c.file.check(); checkErr != nil {
			err = checkErr
		}
	}
	return n, err
}

// IsNetworkUnavailable reports whether err means that the cache could not be
// reached or did not answer properly, and not that it lacks something.
func IsNetworkUnavailable(err error) bool {
	var transient transientError
	return errors.As(err, &transient)
}

func (c *Client) getNarInfo(ctx context.Context, file string) (string, error) {
	if err := c.narInfoLimit.enter(ctx); err != nil {
		return "", err
	}
	defer c.narInfoLimit.leave()
	return c.get(ctx, file)
}

// FetchNarInfo downloads the narinfo of storePath and checks its signature.
func (c *Client) FetchNarInfo(storePath string) (*NarInfo, error) {
	file, err := narInfoFile(storePath)
	if err != nil {
		return nil, err
	}
	text, err := c.getNarInfo(context.Background(), file)
	if err != nil {
		return nil, c.reason(err)
	}
	return c.checkNarInfo(text, storePath)
}

// NarInfoURL returns the binary-cache .narinfo URL for storePath (hash-only basename).
func (c *Client) NarInfoURL(storePath string) (string, error) {
	file, err := narInfoFile(storePath)
	return c.url(file), err
}

func narInfoFile(storePath string) (string, error) {
	sp, err := storepath.FromAbsolutePath(storePath)
	if err != nil {
		return "", err
	}
	return nixbase32.EncodeToString(sp.Digest) + ".narinfo", nil
}
