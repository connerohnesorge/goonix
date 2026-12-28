// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local_test

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store/local"
	gonixnar "github.com/nix-community/go-nix/pkg/nar"
	"github.com/nix-community/go-nix/pkg/nixbase32"
)

func TestNarHashMatchesGoNixDump(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "tree")
	if err := os.MkdirAll(filepath.Join(sub, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "nested", "a"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, size, err := local.NarHashAndSize(sub)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := gonixnar.DumpPath(&buf, sub); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	want := nixbase32.EncodeToString(sum[:])
	if got != want {
		t.Fatalf("hash goonix=%s go-nix=%s", got, want)
	}
	if size != int64(buf.Len()) {
		t.Fatalf("size=%d buf=%d", size, buf.Len())
	}
}

func TestAddToStoreTextAndReferences(t *testing.T) {
	root := t.TempDir()
	st, err := local.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dep, err := st.AddToStoreText("dep-doc", "no refs here")
	if err != nil {
		t.Fatal(err)
	}
	body := "uses " + dep
	path, err := st.AddToStoreText("main-doc", body)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := st.IsValidPath(path)
	if err != nil || !ok {
		t.Fatalf("valid=%v err=%v", ok, err)
	}
	refs, err := st.QueryReferences(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0] != dep {
		t.Fatalf("refs=%v want [%s]", refs, dep)
	}
}

func TestNarHashMatchesNixStoreDump(t *testing.T) {
	if _, err := exec.LookPath("nix-store"); err != nil {
		t.Skip("nix-store not on PATH")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "sample")
	if err := os.WriteFile(p, []byte("xyzzy"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("nix-store", "--dump", p).Output()
	if err != nil {
		t.Fatalf("nix-store --dump: %v", err)
	}
	sum := sha256.Sum256(out)
	want := nixbase32.EncodeToString(sum[:])
	got, _, err := local.NarHashAndSize(p)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("flat hash go=%s nix=%s", got, want)
	}
}

func TestGCRootStub(t *testing.T) {
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p, err := st.AddToStoreText("gc-test", "x")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddGCRoot("test-root", p); err != nil {
		t.Fatal(err)
	}
	got, ok, err := st.GCRootPath("test-root")
	if err != nil || !ok || got != p {
		t.Fatalf("root=%q ok=%v err=%v", got, ok, err)
	}
}

// A store that an older goonix made has fewer columns.
func TestOpenStoreAddsMissingColumns(t *testing.T) {
	root := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	const old, added = "/nix/store/00000000000000000000000000000000-old", "/nix/store/11111111111111111111111111111111-new"
	for _, q := range []string{
		`CREATE TABLE ValidPaths (path TEXT PRIMARY KEY, narHash TEXT, narSize INTEGER NOT NULL DEFAULT 0)`,
		`INSERT INTO ValidPaths VALUES ('` + old + `', 'hash', 7)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		st, err := local.OpenStore(root)
		if err != nil {
			t.Fatal(err)
		}
		if meta, err := st.QueryPathMeta(old); err != nil || meta.NarHash != "hash" || meta.NarSize != 7 {
			t.Errorf("old path: %+v, %v", meta, err)
		}
		want := local.PathMeta{NarHash: "h", NarSize: 1, Refs: []string{old}, Deriver: "/nix/store/x.drv", Sigs: []string{"a:b", "c:d"}, CA: "fixed:x"}
		if err := st.RegisterPath(local.PathInfo{Path: added, PathMeta: want}); err != nil {
			t.Fatal(err)
		}
		if got, err := st.QueryPathMeta(added); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("new path: %+v, %v; want %+v", got, err, want)
		}
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
