// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder_test

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nix-community/go-nix/pkg/nixbase32"
	"github.com/ulikunitz/xz"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store"
	"github.com/connerohnesorge/goonix/internal/store/local"
)

// fileServer serves files, and fails the first request for a name that starts
// with "busy".
func fileServer(t *testing.T, files map[string][]byte) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	asked := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		mu.Lock()
		again := asked[r.UserAgent()+name]
		asked[r.UserAgent()+name] = true
		mu.Unlock()
		body, ok := files[strings.TrimPrefix(name, "busy-")]
		switch {
		case !ok:
			http.NotFound(w, r)
		case strings.HasPrefix(name, "busy-") && !again:
			http.Error(w, "busy", http.StatusServiceUnavailable)
		default:
			_, _ = w.Write(body)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestFetchurlMatchesNix downloads with builtin:fetchurl of Nix and of goonix.
func TestFetchurlMatchesNix(t *testing.T) {
	lay := oracle.MustLayout(t)
	tree := filepath.Join(t.TempDir(), "tree")
	if err := os.MkdirAll(filepath.Join(tree, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "bin", "tool"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("bin/tool", filepath.Join(tree, "link")); err != nil {
		t.Fatal(err)
	}
	hexNarHash := func(p string) string {
		hash, _, err := local.NarHashAndSize(p)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := nixbase32.DecodeString(hash)
		if err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(raw)
	}
	var nar, packed bytes.Buffer
	if err := store.DumpPath(&nar, tree); err != nil {
		t.Fatal(err)
	}
	w, err := xz.NewWriter(&packed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(nar.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	srv := fileServer(t, map[string][]byte{"tree.nar": nar.Bytes(), "tree.nar.xz": packed.Bytes(), "tool": []byte("#!/bin/sh\n")})
	treeHash := `outputHashMode = "recursive"; outputHash = "` + hexNarHash(tree) + `";`
	toolHash := `outputHashMode = "recursive"; outputHash = "` + hexNarHash(filepath.Join(tree, "bin", "tool")) + `";`

	for name, tc := range map[string]struct{ file, attrs string }{
		"nar":              {"tree.nar", `unpack = true; ` + treeHash},
		"compressed nar":   {"tree.nar.xz", `unpack = true; ` + treeHash},
		"executable":       {"tool", `executable = true; ` + toolHash},
		"not executable":   {"tool", toolHash},
		"after a failure":  {"busy-tool", `executable = true; ` + toolHash},
		"not a compressed": {"tree.nar", treeHash},
	} {
		t.Run(name, func(t *testing.T) {
			expr := fmt.Sprintf(`let s = builtins.derivationStrict {
			  name = "fetched"; system = "builtin"; builder = "builtin:fetchurl"; preferLocalBuild = true;
			  url = "%s/%s"; outputHashAlgo = "sha256"; %s
			}; in { type = "derivation"; name = "fetched"; outputName = "out"; } // s`, srv.URL, tc.file, tc.attrs)
			nixRoot, root := t.TempDir(), t.TempDir()
			t.Cleanup(func() { _ = local.RemoveStoreTree(nixRoot) })
			want, err := nixBuiltPaths(lay, nixRoot, expr, "", "")
			if err != nil {
				t.Fatal(err)
			}
			got := goonixBuiltPaths(t, root, expr, nil)
			if want.err != "" || got.err != "" {
				if got.err == "" || !strings.Contains(want.err, got.err) {
					t.Fatalf("goonix: %s\nnix: %s", got.err, want.err)
				}
				return
			}
			if !maps.Equal(got.info, want.info) {
				t.Errorf("outputs\ngoonix %s\nnix    %s", got.info, want.info)
			}
		})
	}
}

// The urls attribute is NovaNix's, and Nix does not have it.
func TestFetchurlTriesEveryURL(t *testing.T) {
	good := []byte("good")
	hash, err := fodOutputHashSRI("sha256", "flat", good)
	if err != nil {
		t.Fatal(err)
	}
	srv := fileServer(t, map[string][]byte{"good": good, "bad": []byte("bad")})
	for urls, want := range map[string]string{
		"none bad good": "",
		"none bad":      "hash mismatch",
		"none none":     "every URL failed",
		"":              "missing url",
	} {
		words := strings.Fields(urls)
		for i, name := range words {
			words[i] = srv.URL + "/" + name
		}
		got := goonixBuiltPaths(t, t.TempDir(), fmt.Sprintf(`builtins.derivationStrict {
		  name = "fetched"; system = "builtin"; builder = "builtin:fetchurl"; urls = "%s";
		  outputHashMode = "flat"; outputHashAlgo = "sha256"; outputHash = "%s";
		}`, strings.Join(words, " "), hash), nil)
		if (want == "") != (got.err == "") || !strings.Contains(got.err, want) {
			t.Errorf("%q: error %q, want %q", urls, got.err, want)
		}
	}
}
