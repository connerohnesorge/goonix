package substituter_test

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/nix-community/go-nix/pkg/narinfo"
	"github.com/nix-community/go-nix/pkg/narinfo/signature"
	"github.com/nix-community/go-nix/pkg/nixbase32"

	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/local"
	"github.com/connerohnesorge/goonix/substituter"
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
func (c *fakeCache) add(t *testing.T, name, contents string, refs []string, edit func(*narinfo.NarInfo)) string {
	t.Helper()
	sum := sha256.Sum256([]byte(name))
	hash := nixbase32.EncodeToString(sum[:20])
	path := "/nix/store/" + hash + "-" + name
	var nar bytes.Buffer
	src := t.TempDir() + "/f"
	if err := store.WriteTextToStore(src, contents); err != nil {
		t.Fatal(err)
	}
	if err := store.DumpPath(&nar, src); err != nil {
		t.Fatal(err)
	}
	narHash, narSize, err := local.HashNARStream(bytes.NewReader(nar.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf("StorePath: %s\nURL: nar/%s.nar\nCompression: none\nFileHash: sha256:%s\nFileSize: %d\nNarHash: sha256:%s\nNarSize: %d\nReferences: %s\n",
		path, narHash, narHash, narSize, narHash, narSize, strings.Join(refs, " "))
	ni, err := narinfo.Parse(strings.NewReader(text))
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
	ni.Signatures = append(ni.Signatures, sig)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.files["/"+hash+".narinfo"] = []byte(ni.String())
	c.files["/"+ni.URL] = nar.Bytes()
	return path
}

func (c *fakeCache) client() *substituter.Client {
	return substituter.NewClient(substituter.Config{CacheURL: c.URL, TrustedKeys: []signature.PublicKey{c.public}})
}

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
	const ca = "fixed:sha256:1094wph9z4nwlgvsd53abfz8i117ykiv5dwnq9nnhz846s7xqd7d"
	top := c.add(t, "top", "does not mention dep", []string{strings.TrimPrefix(dep, "/nix/store/")}, func(ni *narinfo.NarInfo) {
		ni.Deriver = deriver
		ni.CA = ca
	})
	st := openStore(t)
	if ok, err := c.client().TrySubstitute(st, top); err != nil || !ok {
		t.Fatalf("substitute: %v, %v", ok, err)
	}
	ni, err := c.client().FetchNarInfo(top)
	if err != nil {
		t.Fatal(err)
	}
	want := local.PathMeta{
		NarHash: strings.TrimPrefix(ni.NarHash.String(), "sha256:"),
		NarSize: int64(ni.NarSize),
		Refs:    []string{dep},
		Deriver: "/nix/store/" + deriver,
		Sigs:    []string{ni.Signatures[0].String()},
		CA:      ca,
	}
	if got, err := st.QueryPathMeta(top); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("registered %+v (%v)\nwant %+v", got, err, want)
	}
	if ok, err := st.HasPath(dep); err != nil || !ok {
		t.Errorf("the reference was not fetched: %v", err)
	}
}
