// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/nix-community/go-nix/pkg/nixbase32"
	"github.com/nix-community/go-nix/pkg/nixhash"
	"github.com/ulikunitz/xz"

	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/local"
	storeplace "github.com/connerohnesorge/goonix/internal/store/place"
)

func isFixedOutput(d *store.Derivation) bool {
	if len(d.Outputs) != 1 {
		return false
	}
	o, ok := d.Outputs["out"]
	return ok && o != nil && o.HashAlgorithm != ""
}

func (b *Builder) buildFetchurl(ctx context.Context, drvPath string, d *store.Derivation, outPaths map[string]string) error {
	physOuts := map[string]string{"out": local.PhysicalPath(b.Store.Root, outPaths["out"])}
	if err := local.RemoveStoreTree(physOuts["out"]); err != nil {
		return err
	}
	if err := b.fetchFixedOutputURL(ctx, drvPath, d, physOuts["out"]); err != nil {
		return err
	}
	return b.registerRunOutputs(drvPath, d, outPaths, outPaths, physOuts)
}

// checkFixedOutput compares the file or tree at phys with the hash that d
// specifies. It must pass before the output is registered: a registered path
// is trusted by every later build.
func checkFixedOutput(drvPath string, d *store.Derivation, outPath, phys string) error {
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
		spec, got = want, mm.GotBase16
	}
	return &statusError{statusHashMismatch, fmt.Errorf("hash mismatch in fixed-output derivation '%s':\n  specified: %s\n     got:    %s", drvPath, spec, got)}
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

func (b *Builder) fetchFixedOutputURL(ctx context.Context, drvPath string, d *store.Derivation, phys string) error {
	urls := fetchURLs(d)
	if len(urls) == 0 {
		return fmt.Errorf("fixed-output fetchurl missing url")
	}
	// NovaNix's `urls` list: try each in order, and move on after any
	// failure, including a download whose hash is wrong. The last URL's
	// outcome is what the caller verifies and reports.
	var errs []string
	for i, rawURL := range urls {
		err := b.fetchOneURL(ctx, d, rawURL, phys)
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
func fetchURLs(d *store.Derivation) []string {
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

func (b *Builder) fetchOneURL(ctx context.Context, d *store.Derivation, rawURL, phys string) error {
	var err error
	for attempt := 0; attempt < fetchAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return context.Cause(ctx)
			case <-time.After(fetchRetryBase << (attempt - 1)):
			}
		}
		err = b.fetchOneURLOnce(ctx, d, rawURL, phys)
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

func (b *Builder) fetchOneURLOnce(ctx context.Context, d *store.Derivation, rawURL, phys string) error {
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
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(req)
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
			if err := storeplace.MarkExecutable(phys); err != nil {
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

// fixedContentAddress is the content address of the output of d, which has a
// fixed hash.
func fixedContentAddress(d *store.Derivation) (string, error) {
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
