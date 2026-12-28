// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package substituter

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// errNotFound means that the cache answered, and does not have the file.
var errNotFound = errors.New("does not exist in the binary cache")

// transientError is a failure that may go away: no connection, a transfer
// that broke off, an overloaded server.
type transientError struct{ err error }

func (e transientError) Error() string { return e.err.Error() }
func (e transientError) Unwrap() error { return e.err }

// attempts is Nix's download-attempts.
const attempts = 5

// retry calls f until it succeeds, fails for good, or has had its attempts.
// After those the cache counts as down, for the other callers too.
func (c *Client) retry(ctx context.Context, f func() error) error {
	delay := c.cfg.RetryDelay
	for i := 1; ; i++ {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if c.disabled() {
			return errDisabled
		}
		err := f()
		if err == nil || !IsNetworkUnavailable(err) {
			return err
		}
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if i == attempts {
			return c.disable(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(delay):
		}
		delay *= 2
	}
}

// url is the address of a file that a narinfo or the protocol names. Like Nix
// it is not parsed, so that a query string stays one.
func (c *Client) url(file string) string {
	for _, scheme := range []string{"https://", "http://", "file://"} {
		if strings.HasPrefix(file, scheme) {
			return file
		}
	}
	return c.base + "/" + file
}

// open starts one download.
func (c *Client) open(ctx context.Context, file string) (io.ReadCloser, error) {
	address := c.url(file)
	if path, ok := strings.CutPrefix(address, "file://"); ok {
		if !strings.HasPrefix(c.base, "file://") {
			// Nix would read it. A server has no business naming local
			// files, or on Windows other machines.
			return nil, fmt.Errorf("binary cache '%s' refers to the local file '%s'", c.base, address)
		}
		return openFile(path)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	// Give up on a server that sends nothing for this long.
	stalled := time.AfterFunc(c.cfg.StallTimeout, func() {
		cancel(fmt.Errorf("unable to download '%s': no data for %v", address, c.cfg.StallTimeout))
	})
	fail := func(err error) (io.ReadCloser, error) {
		stalled.Stop()
		cancel(nil)
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return fail(err)
	}
	if req.URL.Host == "" || req.URL.Scheme != "http" && req.URL.Scheme != "https" {
		return fail(fmt.Errorf("'%s' is not an http, https or file URL", address))
	}
	resp, err := c.cfg.HTTPClient.Do(req)
	switch {
	case errors.Is(err, errTooManyRedirects):
		return fail(err)
	case err != nil:
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		return fail(transientError{err})
	}
	if resp.StatusCode == http.StatusOK {
		stalled.Stop()
		return &bodyReader{body: resp.Body, ctx: ctx, cancel: cancel, stalled: stalled, timeout: c.cfg.StallTimeout}, nil
	}
	_ = resp.Body.Close()
	err = fmt.Errorf("unable to download '%s': HTTP error %d", address, resp.StatusCode)
	switch code := resp.StatusCode; {
	// S3 answers 403 for a file that does not exist when it may not list the
	// bucket.
	case code == 404 || code == 410 || code == 401 || code == 403 || code == 407:
		return fail(fmt.Errorf("'%s' %w (HTTP %d)", address, errNotFound, code))
	case code == 408 || code == 429:
		return fail(transientError{err})
	case code == 501 || code == 505 || code == 511 || code < 500:
		return fail(err)
	}
	return fail(transientError{err})
}

var errTooManyRedirects = errors.New("too many redirects")

func checkRedirect(_ *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errTooManyRedirects
	}
	return nil
}

// openFile opens a file of a file:// cache. path has no escapes.
func openFile(path string) (io.ReadCloser, error) {
	if runtime.GOOS == "windows" {
		path = strings.TrimPrefix(path, "/")
	}
	f, err := os.Open(filepath.FromSlash(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("'%s' %w", path, errNotFound)
	}
	return f, err
}

// bodyReader marks a transfer that breaks off or stalls as worth another try.
type bodyReader struct {
	body    io.ReadCloser
	ctx     context.Context
	cancel  context.CancelCauseFunc
	stalled *time.Timer
	timeout time.Duration
}

func (b *bodyReader) Read(p []byte) (int, error) {
	// Only waiting for the server counts, and not what the caller does with
	// the data.
	b.stalled.Reset(b.timeout)
	n, err := b.body.Read(p)
	b.stalled.Stop()
	if err != nil && err != io.EOF {
		if b.ctx.Err() != nil {
			err = context.Cause(b.ctx)
		}
		err = transientError{err}
	}
	return n, err
}

func (b *bodyReader) Close() error {
	b.stalled.Stop()
	b.cancel(nil)
	return b.body.Close()
}

// maxTextFile limits narinfo files and nix-cache-info, which are read whole.
const maxTextFile = 16 << 20

// get downloads a small file.
func (c *Client) get(ctx context.Context, file string) (body string, err error) {
	err = c.retry(ctx, func() error {
		r, err := c.open(ctx, file)
		if err != nil {
			return err
		}
		defer r.Close()
		b, err := io.ReadAll(io.LimitReader(r, maxTextFile+1))
		if err != nil {
			return err
		}
		if len(b) > maxTextFile {
			return fmt.Errorf("'%s' is too long", c.url(file))
		}
		body = string(b)
		return nil
	})
	return body, err
}
