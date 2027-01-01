// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package substituter_test

import (
	"context"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store/local"
	"github.com/connerohnesorge/goonix/internal/substituter"
)

// hello is the output of hello in the pinned nixpkgs.
const hello = "/nix/store/hwz2l7ihv2skq7gr5l3paavs3rr9il7z-hello-2.12.1"

func TestSubstituteHelloFromCache(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	root := t.TempDir()
	st, err := local.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	t.Cleanup(func() { _ = local.RemoveStoreTree(root) })
	c := substituter.NewClient(substituter.Config{})
	path := hello
	ok, err := c.TrySubstitute(context.Background(), st, path)
	if err != nil {
		if substituter.IsNetworkUnavailable(err) {
			t.Skipf("substitute: %v", err)
		}
		t.Fatalf("substitute: %v", err)
	}
	if !ok {
		t.Skip("path not substituted (cache miss or offline)")
	}
	valid, err := st.IsValidPath(path)
	if err != nil || !valid {
		t.Fatalf("valid=%v err=%v", valid, err)
	}
}

func TestSubstituteNetToolsFromCache(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	st, err := local.OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	t.Cleanup(func() { _ = local.RemoveStoreTree(st.Root) })
	c := substituter.NewClient(substituter.Config{})
	path := "/nix/store/00bgd045z0d4icpbc2yyz4gx48ak44la-net-tools-1.60_p20170221182432"
	ok, err := c.TrySubstitute(context.Background(), st, path)
	if err != nil {
		if substituter.IsNetworkUnavailable(err) {
			t.Skipf("substitute: %v", err)
		}
		t.Fatalf("substitute: %v", err)
	}
	if !ok {
		t.Skip("path not substituted (offline or cache miss)")
	}
	valid, err := st.IsValidPath(path)
	if err != nil || !valid {
		t.Fatalf("valid=%v err=%v", valid, err)
	}
}
