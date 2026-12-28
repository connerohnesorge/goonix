package substituter_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nix-community/go-nix/pkg/narinfo/signature"
	"github.com/nix-community/go-nix/pkg/nixbase32"
	"github.com/nix-community/go-nix/pkg/nixhash"

	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/local"
	"github.com/connerohnesorge/goonix/internal/store/place"
	"github.com/connerohnesorge/goonix/internal/substituter"
)

// fakeCache is a signed binary cache. files maps URL paths, query included, to
// what the server answers.
type fakeCache struct {
	*httptest.Server
	secret signature.SecretKey
	public signature.PublicKey

	mu    sync.Mutex
	files map[string][]byte
	hits  map[string]int
	// handle can answer a request in place of files.
	handle func(w http.ResponseWriter, r *http.Request, hit int) (handled bool)
}

func newFakeCache(t *testing.T) *fakeCache {
	t.Helper()
	secret, public, err := signature.GenerateKeypair("test-1", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &fakeCache{secret: secret, public: public, hits: map[string]int{}, files: map[string][]byte{
		"/nix-cache-info": []byte("StoreDir: /nix/store\n"),
	}}
	c.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.hits[r.URL.RequestURI()]++
		if c.handle != nil && c.handle(w, r, c.hits[r.URL.RequestURI()]) {
			return
		}
		body, ok := c.files[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(c.Close)
	return c
}

// add serves a file with the given contents as the store path name, and
// returns the path. edit can change the narinfo before it is signed.
func (c *fakeCache) add(t *testing.T, name, contents string, refs []string, edit func(*substituter.NarInfo)) string {
	t.Helper()
	sum := sha256.Sum256([]byte(name))
	hash := nixbase32.EncodeToString(sum[:20])
	path := "/nix/store/" + hash + "-" + name
	var nar bytes.Buffer
	src := t.TempDir() + "/f"
	if err := place.Text(src, contents); err != nil {
		t.Fatal(err)
	}
	if err := store.DumpPath(&nar, src); err != nil {
		t.Fatal(err)
	}
	narHash, narSize, err := local.NarHashAndSize(src)
	if err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf("StorePath: %s\nURL: nar/%s.nar\nCompression: none\nFileHash: sha256:%s\nFileSize: %d\nNarHash: sha256:%s\nNarSize: %d\nReferences: %s\n",
		path, narHash, narHash, narSize, narHash, narSize, strings.Join(refs, " "))
	ni, err := substituter.ParseNarInfo(text)
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(ni)
	}
	sig, err := c.secret.Sign(rand.Reader, ni.Fingerprint())
	if err != nil {
		t.Fatal(err)
	}
	ni.Sigs = append(ni.Sigs, sig.String())
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files["/"+hash+".narinfo"] = []byte(ni.String())
	c.files["/"+ni.URL] = nar.Bytes()
	return path
}

func (c *fakeCache) trusted() []signature.PublicKey { return []signature.PublicKey{c.public} }

func (c *fakeCache) client() *substituter.Client { return c.clientAt(c.URL) }

func (c *fakeCache) clientAt(cacheURL string) *substituter.Client {
	return substituter.NewClient(substituter.Config{
		CacheURL:    cacheURL,
		TrustedKeys: c.trusted(),
		RetryDelay:  time.Millisecond,
		// Long enough for a busy machine, and only one test waits for it.
		StallTimeout: 2 * time.Second,
	})
}

// requests is the number of requests whose URL contains part.
func (c *fakeCache) requests(part string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for uri, hits := range c.hits {
		if strings.Contains(uri, part) {
			n += hits
		}
	}
	return n
}

func narInfoName(path string) string {
	hash, _, _ := strings.Cut(strings.TrimPrefix(path, "/nix/store/"), "-")
	return hash + ".narinfo"
}

func base(path string) string { return strings.TrimPrefix(path, "/nix/store/") }

func openStore(t *testing.T) *local.Store {
	t.Helper()
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = st.Close()
		_ = local.RemoveStoreTree(st.Root)
	})
	return st
}

// The store records what the narinfo says, and not what a scan would find.
func TestSubstituteRecordsNarInfo(t *testing.T) {
	c := newFakeCache(t)
	dep := c.add(t, "dep", "dep", nil, nil)
	const deriver = "00000000000000000000000000000000-top.drv"
	top := c.add(t, "top", "does not mention dep", []string{base(dep)}, func(ni *substituter.NarInfo) {
		ni.Deriver = deriver
		ni.CA = "fixed:sha256:1094wph9z4nwlgvsd53abfz8i117ykiv5dwnq9nnhz846s7xqd7d" // not signed, and wrong
	})
	st := openStore(t)
	if ok, err := c.client().TrySubstitute(context.Background(), st, top); err != nil || !ok {
		t.Fatalf("substitute: %v, %v", ok, err)
	}
	ni, err := c.client().FetchNarInfo(top)
	if err != nil {
		t.Fatal(err)
	}
	want := local.PathMeta{
		NarHash: ni.NarHash.Format(nixhash.NixBase32, false),
		NarSize: int64(ni.NarSize),
		Refs:    []string{dep},
		Deriver: "/nix/store/" + deriver,
		Sigs:    ni.Sigs,
	}
	if got, err := st.QueryPathMeta(top); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("registered %+v (%v)\nwant %+v", got, err, want)
	}
	if ok, err := st.HasPath(dep); err != nil || !ok {
		t.Errorf("the reference was not fetched: %v", err)
	}
}

func TestCacheURLWithQuery(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", "p", nil, func(ni *substituter.NarInfo) { ni.URL += "?sig=a%2Fb&x=1" })
	// Settings of the store are not part of the address.
	for _, u := range []string{c.URL, c.URL + "/", c.URL + "?priority=10", c.URL + "/?priority=10&want-mass-query=true"} {
		if ok, err := c.clientAt(u).TrySubstitute(context.Background(), openStore(t), p); err != nil || !ok {
			t.Errorf("%s: %v, %v", u, ok, err)
		}
	}
	if n := c.requests("priority"); n != 0 {
		t.Errorf("%d requests carry the settings", n)
	}
	if n := c.requests(".nar?sig=a%2Fb&x=1"); n != 4 {
		t.Errorf("%d NAR requests with the query, want 4", n)
	}
}

func TestAbsoluteNARURL(t *testing.T) {
	c, other := newFakeCache(t), newFakeCache(t)
	p := c.add(t, "p", "p", nil, func(ni *substituter.NarInfo) { ni.URL = other.URL + "/" + ni.URL })
	for uri, body := range c.files {
		if strings.HasPrefix(uri, "/"+other.URL) {
			other.files[strings.TrimPrefix(uri, "/"+other.URL)] = body
		}
	}
	if ok, err := c.client().TrySubstitute(context.Background(), openStore(t), p); err != nil || !ok {
		t.Errorf("%v, %v", ok, err)
	}
}

func TestPathTheCacheLacks(t *testing.T) {
	for _, code := range []int{http.StatusNotFound, http.StatusForbidden, http.StatusGone} {
		c := newFakeCache(t)
		c.handle = func(w http.ResponseWriter, r *http.Request, _ int) bool {
			w.WriteHeader(code)
			return true
		}
		st := openStore(t)
		const p = "/nix/store/00000000000000000000000000000000-p"
		for range 2 {
			if ok, err := c.client().TrySubstitute(context.Background(), st, p); ok || err != nil {
				t.Errorf("HTTP %d: %v, %v", code, ok, err)
			}
		}
		if n := c.requests(".narinfo"); n != 1 {
			t.Errorf("HTTP %d: asked %d times, want once", code, n)
		}
	}
}

// Nothing is downloaded for a path whose closure is not complete.
func TestReferenceTheCacheLacks(t *testing.T) {
	c := newFakeCache(t)
	const missing = "00000000000000000000000000000000-missing"
	dep := c.add(t, "dep", "dep", []string{missing}, nil)
	p := c.add(t, "p", "p", []string{base(dep)}, nil)
	ok, err := c.client().TrySubstitute(context.Background(), openStore(t), p)
	if ok || err == nil || !strings.Contains(err.Error(), missing) {
		t.Errorf("%v, %v", ok, err)
	}
	if n := c.requests(".nar"); n != c.requests(".narinfo") {
		t.Error("a NAR was downloaded")
	}
}

func TestSubstituteRefusals(t *testing.T) {
	zeros := strings.Repeat("0", 52)
	hash := func(t *testing.T, s string) *nixhash.Hash {
		h, err := nixhash.ParseAny("sha256:"+s, nil)
		if err != nil {
			t.Fatal(err)
		}
		return &h.Hash
	}
	for _, tc := range []struct {
		name, want string
		edit       func(*testing.T, *substituter.NarInfo)
		change     func(narinfo string) string
	}{
		{name: "NAR hash", want: "hash mismatch", edit: func(t *testing.T, ni *substituter.NarInfo) { ni.NarHash = hash(t, zeros) }},
		{name: "NAR size", want: "size mismatch", edit: func(_ *testing.T, ni *substituter.NarInfo) { ni.NarSize++ }},
		{name: "file hash", want: "does not have the hash", edit: func(t *testing.T, ni *substituter.NarInfo) { ni.FileHash = hash(t, zeros) }},
		{name: "file size", want: "its narinfo says", edit: func(_ *testing.T, ni *substituter.NarInfo) { ni.FileSize++ }},
		{name: "compression", want: "unknown compression", edit: func(_ *testing.T, ni *substituter.NarInfo) { ni.Compression = "new" }},
		{name: "endless file", want: "longer than the", edit: func(_ *testing.T, ni *substituter.NarInfo) { ni.FileSize = 10 }},
		{name: "local file", want: "refers to the local file", edit: func(_ *testing.T, ni *substituter.NarInfo) { ni.URL = "file:///etc/passwd" }},
		{name: "malformed URL", want: "invalid URL escape", edit: func(_ *testing.T, ni *substituter.NarInfo) { ni.URL = "http://%zz/" }},
		{name: "unsigned", want: "lacks a signature", change: func(s string) string { return s[:strings.Index(s, "Sig:")] }},
		{name: "untrusted", want: "lacks a signature", change: func(s string) string { return strings.Replace(s, "Sig: test-1:", "Sig: test-2:", 1) }},
		{name: "damaged signature", want: "lacks a signature", change: func(s string) string { return strings.Replace(s, "Sig: test-1:", "Sig: test-1:AAAA", 1) }},
		{name: "not a narinfo", want: "corrupt", change: func(string) string { return "<html>\n" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newFakeCache(t)
			p := c.add(t, "p", "p", nil, func(ni *substituter.NarInfo) {
				if tc.edit != nil {
					tc.edit(t, ni)
				}
			})
			if tc.change != nil {
				file := "/" + narInfoName(p)
				c.files[file] = []byte(tc.change(string(c.files[file])))
			}
			st := openStore(t)
			ok, err := c.client().TrySubstitute(context.Background(), st, p)
			if ok || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("%v, %v; want %q", ok, err, tc.want)
			}
			if _, err := os.Lstat(local.PhysicalPath(st.Root, p)); err == nil {
				t.Error("installed")
			}
			if valid, err := st.IsValidPath(p); err != nil || valid {
				t.Errorf("valid: %v, %v", valid, err)
			}
		})
	}
}

func TestSignatureNotRequired(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", "p", nil, nil)
	file := "/" + narInfoName(p)
	text := string(c.files[file])
	c.files[file] = []byte(text[:strings.Index(text, "Sig:")])
	if ok, err := c.clientAt(c.URL+"?trusted=true").TrySubstitute(context.Background(), openStore(t), p); err != nil || !ok {
		t.Errorf("trusted cache: %v, %v", ok, err)
	}
	no := false
	client := substituter.NewClient(substituter.Config{CacheURL: c.URL, RequireSig: &no})
	if ok, err := client.TrySubstitute(context.Background(), openStore(t), p); err != nil || !ok {
		t.Errorf("RequireSig false: %v, %v", ok, err)
	}
}

func TestAnswerForAnotherPath(t *testing.T) {
	c := newFakeCache(t)
	p, q := c.add(t, "p", "p", nil, nil), c.add(t, "q", "q", nil, nil)
	c.files["/"+narInfoName(p)] = c.files["/"+narInfoName(q)]
	if ok, err := c.client().TrySubstitute(context.Background(), openStore(t), p); ok || err == nil {
		t.Errorf("%v, %v", ok, err)
	}
	// The same hash with another name is not the same path.
	if ok, err := c.client().TrySubstitute(context.Background(), openStore(t), q+"-2"); ok || err == nil {
		t.Errorf("another name: %v, %v", ok, err)
	}
}

func TestCacheForAnotherStoreDir(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", "p", nil, nil)
	c.files["/nix-cache-info"] = []byte("WantMassQuery: 1\nStoreDir: /gnu/store\n")
	ok, err := c.client().TrySubstitute(context.Background(), openStore(t), p)
	if ok || err == nil || !strings.Contains(err.Error(), "/gnu/store") {
		t.Errorf("%v, %v", ok, err)
	}
	delete(c.files, "/nix-cache-info")
	if ok, err := c.client().TrySubstitute(context.Background(), openStore(t), p); err != nil || !ok {
		t.Errorf("no nix-cache-info: %v, %v", ok, err)
	}
}

// A server that fails now and then, and a transfer that breaks off.
func TestRetries(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", strings.Repeat("p", 1<<20), nil, nil)
	c.handle = func(w http.ResponseWriter, r *http.Request, hit int) bool {
		switch {
		case hit == 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case hit == 2:
			w.WriteHeader(http.StatusTooManyRequests)
		case hit == 3 && strings.HasSuffix(r.URL.Path, ".nar"):
			body := c.files[r.URL.Path]
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			_, _ = w.Write(body[:len(body)/2])
		default:
			return false
		}
		return true
	}
	if ok, err := c.client().TrySubstitute(context.Background(), openStore(t), p); err != nil || !ok {
		t.Errorf("%v, %v", ok, err)
	}
}

// A cache that is down costs one round of attempts, and then builds go on
// without it.
func TestCacheThatIsDown(t *testing.T) {
	c := newFakeCache(t)
	c.handle = func(w http.ResponseWriter, _ *http.Request, _ int) bool {
		w.WriteHeader(http.StatusBadGateway)
		return true
	}
	client, st := c.client(), openStore(t)
	ok, err := client.TrySubstitute(context.Background(), st, "/nix/store/00000000000000000000000000000000-p")
	if ok || !substituter.IsNetworkUnavailable(err) {
		t.Errorf("first path: %v, %v", ok, err)
	}
	n := c.requests("")
	if ok, err := client.TrySubstitute(context.Background(), st, "/nix/store/11111111111111111111111111111111-q"); ok || err != nil {
		t.Errorf("second path: %v, %v", ok, err)
	}
	if n != 5 || c.requests("") != n {
		t.Errorf("%d requests and then %d, want 5", n, c.requests(""))
	}
}

// Narinfo files are remembered, checked again, and forgotten when wrong.
func TestNarInfoIsRemembered(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", "p", nil, nil)
	st := openStore(t)
	fetch := func(client *substituter.Client) (bool, error) {
		t.Helper()
		if _, err := st.CollectGarbage(); err != nil {
			t.Fatal(err)
		}
		return client.TrySubstitute(context.Background(), st, p)
	}
	for range 3 {
		if ok, err := fetch(c.client()); err != nil || !ok {
			t.Fatalf("%v, %v", ok, err)
		}
	}
	if n := c.requests(".narinfo"); n != 1 {
		t.Errorf("asked %d times, want once", n)
	}
	other := newFakeCache(t)
	distrustful := substituter.NewClient(substituter.Config{CacheURL: c.URL, TrustedKeys: []signature.PublicKey{other.public}})
	if ok, err := fetch(distrustful); ok || err == nil {
		t.Errorf("other keys: %v, %v", ok, err)
	}
	// The cache deleted the NAR and has it under another name now.
	c.mu.Lock()
	for uri, body := range c.files {
		if strings.HasSuffix(uri, ".nar") {
			delete(c.files, uri)
			c.files["/moved.nar"] = body
		}
	}
	file := "/" + narInfoName(p)
	ni, err := substituter.ParseNarInfo(string(c.files[file]))
	if err != nil {
		t.Fatal(err)
	}
	ni.URL = "moved.nar"
	c.files[file] = []byte(ni.String())
	c.mu.Unlock()
	if ok, err := fetch(c.client()); ok || err == nil {
		t.Errorf("deleted NAR: %v, %v", ok, err)
	}
	if ok, err := fetch(c.client()); err != nil || !ok {
		t.Errorf("after the deleted NAR: %v, %v", ok, err)
	}
}

// Every path of a closure is fetched once, and none is valid before the ones
// it refers to.
func TestSubstituteLargeClosure(t *testing.T) {
	c := newFakeCache(t)
	var paths []string
	for i := range 120 {
		var refs []string
		for j := i - 1; j >= 0 && j > i-6; j-- {
			refs = append(refs, base(paths[j]))
		}
		paths = append(paths, c.add(t, fmt.Sprint("p", i), fmt.Sprint(i), refs, nil))
	}
	st := openStore(t)
	top := paths[len(paths)-1]
	if ok, err := c.client().TrySubstitute(context.Background(), st, top); err != nil || !ok {
		t.Fatalf("%v, %v", ok, err)
	}
	for _, p := range paths {
		if ok, err := st.HasPath(p); err != nil || !ok {
			t.Errorf("%s: %v, %v", p, ok, err)
		}
	}
	for uri, n := range c.hits {
		if n != 1 {
			t.Errorf("%s was fetched %d times", uri, n)
		}
	}
}

func TestReferenceCycle(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", "p", nil, nil)
	q := c.add(t, "q", "q", []string{base(p)}, nil)
	// add does not depend on what p was before.
	if again := c.add(t, "p", "p", []string{base(p), base(q)}, nil); again != p {
		t.Fatalf("%s and %s", p, again)
	}
	ok, err := c.client().TrySubstitute(context.Background(), openStore(t), p)
	if ok || err == nil || !strings.Contains(err.Error(), "cycle detected") {
		t.Errorf("%v, %v", ok, err)
	}
	self := c.add(t, "self", "self", nil, nil)
	c.add(t, "self", "self", []string{base(self)}, nil)
	if ok, err := c.client().TrySubstitute(context.Background(), openStore(t), self); err != nil || !ok {
		t.Errorf("a path that refers to itself: %v, %v", ok, err)
	}
}

// A cache that goes down halfway is not asked for every other path.
func TestCacheThatGoesDown(t *testing.T) {
	for _, kind := range []string{".narinfo", ".nar"} {
		c := newFakeCache(t)
		var leaves []string
		for i := range 200 {
			leaves = append(leaves, base(c.add(t, fmt.Sprint("leaf", i), fmt.Sprint(i), nil, nil)))
		}
		top := c.add(t, "top", "top", leaves, nil)
		c.handle = func(w http.ResponseWriter, r *http.Request, _ int) bool {
			if !strings.HasSuffix(r.URL.Path, kind) || r.URL.Path == "/"+narInfoName(top) {
				return false
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			return true
		}
		client, st := c.client(), openStore(t)
		ok, err := client.TrySubstitute(context.Background(), st, top)
		if ok || !substituter.IsNetworkUnavailable(err) || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: %v, %v", kind, ok, err)
		}
		// Requests that were cancelled may still reach the server.
		n := 0
		c.mu.Lock()
		for uri, hits := range c.hits {
			if strings.HasSuffix(uri, kind) {
				n += hits
			}
		}
		c.mu.Unlock()
		// All that run at once may use their attempts.
		if limit := 5*25 + 1; n > limit {
			t.Errorf("%s: %d requests, want at most %d", kind, n, limit)
		}
		if ok, err := client.TrySubstitute(context.Background(), st, top); ok || err != nil {
			t.Errorf("%s: asked again: %v, %v", kind, ok, err)
		}
	}
}

// A server that stops in the middle of a file.
func TestStalledDownload(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", strings.Repeat("p", 1<<20), nil, nil)
	stalled := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.mu.Lock()
		body := c.files[r.URL.Path]
		c.hits["stalled"]++
		first := c.hits["stalled"] == 1
		c.mu.Unlock()
		if !first {
			_, _ = w.Write(body)
			return
		}
		_, _ = w.Write(body[:len(body)/2])
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer stalled.Close()
	file := "/" + narInfoName(p)
	c.files[file] = []byte(strings.Replace(string(c.files[file]), "URL: ", "URL: "+stalled.URL+"/", 1))
	if ok, err := c.client().TrySubstitute(context.Background(), openStore(t), p); err != nil || !ok {
		t.Errorf("%v, %v", ok, err)
	}
	if c.hits["stalled"] != 2 {
		t.Errorf("%d attempts, want 2", c.hits["stalled"])
	}
}

// A narinfo that was wrong once does not stay on disk.
func TestWrongNarInfoIsForgotten(t *testing.T) {
	c := newFakeCache(t)
	p := c.add(t, "p", "p", nil, nil)
	file := "/" + narInfoName(p)
	good := string(c.files[file])
	for _, bad := range []string{
		strings.Replace(good, "Compression: none", "Compression: xz", 1),
		strings.Replace(good, "URL: ", "URL: http://127.0.0.1:1/", 1),
	} {
		st := openStore(t)
		c.files[file] = []byte(bad)
		if ok, err := c.client().TrySubstitute(context.Background(), st, p); ok || err == nil {
			t.Errorf("wrong narinfo: %v, %v", ok, err)
		}
		c.files[file] = []byte(good)
		if ok, err := c.client().TrySubstitute(context.Background(), st, p); err != nil || !ok {
			t.Errorf("after it was repaired: %v, %v", ok, err)
		}
	}
}

func TestCacheURLWithoutScheme(t *testing.T) {
	ok, err := substituter.NewClient(substituter.Config{CacheURL: "cache.example.org"}).
		TrySubstitute(context.Background(), openStore(t), "/nix/store/00000000000000000000000000000000-p")
	if ok || err == nil || substituter.IsNetworkUnavailable(err) {
		t.Errorf("%v, %v", ok, err)
	}
}

// The caller learns that the cache has a path before anything else is asked for,
// and not at all for a path that the cache lacks.
func TestWithFound(t *testing.T) {
	c := newFakeCache(t)
	dep := c.add(t, "dep", "dep", nil, nil)
	top := c.add(t, "top", "top", []string{base(dep)}, nil)
	client, st := c.client(), openStore(t)
	found := 0
	ctx := substituter.WithFound(context.Background(), func() {
		found++
		if infos, nars := c.requests(".narinfo"), c.requests("nar/"); infos != 1 || nars != 0 {
			t.Errorf("found after %d narinfo files and %d downloads", infos, nars)
		}
	})
	if ok, err := client.TrySubstitute(ctx, st, top); err != nil || !ok {
		t.Fatalf("%v, %v", ok, err)
	}
	if ok, err := client.TrySubstitute(ctx, st, "/nix/store/00000000000000000000000000000000-p"); err != nil || ok {
		t.Fatalf("%v, %v", ok, err)
	}
	if found != 1 {
		t.Errorf("found %d times, want once", found)
	}
}
