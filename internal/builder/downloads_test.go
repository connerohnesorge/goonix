// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

//go:build linux && amd64

package builder_test

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/local"
	"github.com/connerohnesorge/goonix/internal/substituter"
)

// Inputs that share many references do not all download at once, since each
// download keeps track of all its references. Without a limit this is 200 times
// 200 goroutines.
func TestManyDownloads(t *testing.T) {
	if !userMountNSAvailable() {
		t.Skip("no user namespaces")
	}
	t.Setenv("NIX_CONF_DIR", t.TempDir())
	t.Setenv("NIX_CONFIG", "")
	const inputs, shared = 200, 200
	expr := fmt.Sprintf(`builtins.derivationStrict { name = "all"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "echo > $out" ];
	  parts = builtins.genList (n: (builtins.derivationStrict { name = "part-${toString n}"; system = "x86_64-linux"; builder = "/bin/sh"; args = [ "-c" "exit 1" ]; }).out) %d; }`, inputs)
	// All paths are looked up before the first build, which fails.
	names := &fakeSubstituter{}
	goonixBuiltPaths(t, t.TempDir(), expr, names)

	src := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(src, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var nar bytes.Buffer
	if err := store.DumpPath(&nar, src); err != nil {
		t.Fatal(err)
	}
	hash, size, err := local.NarHashAndSize(src)
	if err != nil {
		t.Fatal(err)
	}
	infos := map[string]string{}
	add := func(name string, refs []string) {
		digest, _, _ := strings.Cut(name, "-")
		infos["/"+digest+".narinfo"] = fmt.Sprintf("StorePath: /nix/store/%s\nURL: f.nar\nCompression: none\nFileHash: sha256:%s\nFileSize: %d\nNarHash: sha256:%s\nNarSize: %d\nReferences: %s\n",
			name, hash, size, hash, size, strings.Join(refs, " "))
	}
	refs := make([]string, shared)
	for i := range refs {
		refs[i] = fmt.Sprintf("%032d-shared", i)
		add(refs[i], nil)
	}
	parts := 0
	for _, p := range names.asked {
		if strings.Contains(p, "-part-") {
			parts++
			add(filepath.Base(p), refs)
		}
	}
	if parts != inputs {
		t.Fatalf("%d of %d inputs were looked up", parts, inputs)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch info, ok := infos[r.URL.Path]; {
		case ok:
			fmt.Fprint(w, info)
		case r.URL.Path == "/f.nar":
			_, _ = w.Write(nar.Bytes())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	most, stop, stopped := 0, make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			most = max(most, runtime.NumGoroutine())
			select {
			case <-stop:
				return
			case <-time.After(time.Millisecond):
			}
		}
	}()
	unsigned := false
	got := goonixBuiltPaths(t, t.TempDir(), expr, substituter.NewClient(substituter.Config{CacheURL: server.URL, RequireSig: &unsigned}))
	close(stop)
	<-stopped
	if got.err != "" {
		t.Fatal(got.err)
	}
	if most > 10000 {
		t.Errorf("%d goroutines", most)
	}
	t.Logf("%d goroutines", most)
}
