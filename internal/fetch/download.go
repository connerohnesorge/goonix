// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package fetch

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// These are Nix's download-attempts, the first of the growing delays between
// them, and stalled-download-timeout.
var (
	attempts     = 5
	retryDelay   = 250 * time.Millisecond
	stallTimeout = 5 * time.Minute
)

// download is a file from a URL, in a directory of its own.
type download struct {
	path string
	// immutable is the URL that always has the same contents, if the server
	// named one.
	immutable string
}

var immutableLink = regexp.MustCompile(`(?i)<([^>]*)>; rel="immutable"`)

// transientError is a failure that may go away.
type transientError struct{ err error }

func (e transientError) Error() string { return e.err.Error() }
func (e transientError) Unwrap() error { return e.err }

// Download writes the file at a file, http or https URL to dir.
func Download(raw, dir string) (string, error) {
	d, err := get(raw, dir, nil)
	return d.path, err
}

// get downloads a file. An http server also gets the given header.
func get(raw, dir string, header http.Header) (download, error) {
	u, err := parseURL(raw)
	if err != nil {
		return download{}, err
	}
	switch u.scheme {
	case "file":
		src, err := os.Open(u.filePath())
		if err == nil {
			if info, serr := src.Stat(); serr != nil || !info.Mode().IsRegular() {
				src.Close()
				err = errors.New("not a file")
			}
		}
		if err != nil {
			return download{}, fmt.Errorf("unable to download '%s': Couldn't read a file:// file (37)", raw)
		}
		defer src.Close()
		path := filepath.Join(dir, "download")
		return download{path: path}, writeNew(path, src, false)
	case "http", "https":
	default:
		return download{}, fmt.Errorf("unable to download '%s': Unsupported protocol (1)", raw)
	}
	delay := retryDelay
	for i := 1; ; i++ {
		d, err := getOnce(raw, dir, header)
		var transient transientError
		if err == nil || i >= attempts || !errors.As(err, &transient) {
			return d, err
		}
		warn("%s; retrying in %d ms", err, delay.Milliseconds())
		time.Sleep(delay)
		delay *= 2
	}
}

func getOnce(raw, dir string, header http.Header) (download, error) {
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	stalled := time.AfterFunc(stallTimeout, func() {
		cancel(fmt.Errorf("no data for %v", stallTimeout))
	})
	defer stalled.Stop()
	fail := func(err error) (download, error) {
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		return download{}, transientError{fmt.Errorf("unable to download '%s': %w", raw, err)}
	}
	address, _, _ := strings.Cut(raw, "#")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return download{}, err
	}
	for name, values := range header {
		req.Header[name] = values
	}
	req.Header.Set("User-Agent", "goonix")
	// Some servers compress all the same: see below.
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := Client(req.URL.Hostname()).Do(req)
	if err != nil {
		return fail(err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent, http.StatusPartialContent:
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		err := fmt.Errorf("unable to download '%s': HTTP error %d", raw, resp.StatusCode)
		if len(body) > 0 {
			err = fmt.Errorf("%w\n\nresponse body:\n\n%s", err, body)
		}
		switch code := resp.StatusCode; {
		case code == 408 || code == 429 || code >= 500 && code != 501 && code != 505 && code != 511:
			err = transientError{err}
		}
		return download{}, err
	}
	f, err := os.CreateTemp(dir, "download-")
	if err != nil {
		return download{}, err
	}
	err = decode(f, readerFunc(func(p []byte) (int, error) {
		n, err := resp.Body.Read(p)
		stalled.Reset(stallTimeout)
		return n, err
	}), strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	if cerr := f.Close(); cerr != nil {
		return download{}, cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return fail(err)
	}
	d := download{path: f.Name()}
	for _, link := range resp.Header.Values("Link") {
		if m := immutableLink.FindStringSubmatch(link); m != nil {
			d.immutable = m[1]
		}
	}
	return d, nil
}

// decode copies the body of an answer to w. An archive that the server labels
// as compressed for the transfer is decompressed, as in Nix, although that is
// not the file that the server has.
func decode(w io.Writer, body io.Reader, encoding string) error {
	switch encoding {
	case "", "none":
		_, err := io.Copy(w, body)
		return err
	case "gzip", "zstd", "xz", "bzip2":
	case "br":
		return errors.New("the server compressed the file with brotli, which goonix cannot decompress")
	default:
		return fmt.Errorf("the server compressed the file with '%s', which goonix does not know", encoding)
	}
	d, err := decompress(body)
	if err != nil {
		return err
	}
	defer d.close()
	if d.layers == 0 {
		return fmt.Errorf("the server says that it compressed the file with %s, and it did not", encoding)
	}
	_, err = io.Copy(w, d)
	return err
}

// Client is the HTTP client for a host.
func Client(host string) *http.Client {
	if !strings.HasSuffix(host, "sr.ht") {
		return client
	}
	// HTTP/2 has stalled in the TLS handshake with git.sr.ht. HTTP/1.1 gets an
	// answer from the same host.
	return http1
}

var client = &http.Client{CheckRedirect: checkRedirect}

// maxRedirects is how many redirects Nix follows.
const maxRedirects = 10

// checkRedirect keeps an access token from every server but the first. The
// header with it can have any name. Go itself removes only the well-known ones,
// and not for another port, for a subdomain or for plain http.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > maxRedirects {
		return fmt.Errorf("Maximum (%d) redirects followed", maxRedirects)
	}
	first := via[0]
	if req.URL.Scheme == first.URL.Scheme && req.URL.Host == first.URL.Host {
		return nil
	}
	for name := range first.Header {
		if name != "User-Agent" && name != "Accept-Encoding" {
			req.Header.Del(name)
		}
	}
	return nil
}

var http1 = &http.Client{CheckRedirect: checkRedirect, Transport: &http.Transport{
	Proxy:           http.ProxyFromEnvironment,
	TLSClientConfig: &tls.Config{NextProtos: []string{"http/1.1"}},
	TLSNextProto:    map[string]func(string, *tls.Conn) http.RoundTripper{},
}}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

var curlAttrs = []string{"type", "url", "narHash", "name", "unpack", "rev", "revCount", "lastModified"}

func checkCurl(in Attrs) error {
	raw, err := in.NeedStr("url")
	if err != nil {
		return err
	}
	_, err = parseURL(raw)
	return err
}

func curlInputURL(in Attrs) string {
	raw, _ := in["url"].(string)
	u, err := parseURL(raw)
	if err != nil {
		return raw
	}
	if hash, err := in.NarHash(); err == nil && hash != "" {
		u.query["narHash"] = hash
	}
	return u.String()
}

// fetchFile gets a single file. In the store it is an executable-free NAR.
func fetchFile(in Attrs) (*Tree, error) {
	tmp, err := os.MkdirTemp("", "goonix-file-")
	if err != nil {
		return nil, err
	}
	d, err := get(in["url"].(string), tmp, nil)
	if err != nil {
		os.RemoveAll(tmp)
		return nil, err
	}
	return &Tree{Path: d.path, Attrs: in, tmp: tmp}, nil
}
