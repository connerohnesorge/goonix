// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package oracle

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/connerohnesorge/goonix/internal/testutil"
)

// Layout has the paths of the pinned sources.
type Layout struct {
	Nixpkgs string
	Nix     string
}

// MustLayout finds the pinned sources, and skips the test without Nix.
func MustLayout(t *testing.T) Layout {
	t.Helper()
	if _, err := exec.LookPath("nix-instantiate"); err != nil {
		if os.Getenv("GOONIX_REQUIRE_NIX_224") == "1" {
			t.Fatal("nix-instantiate not on PATH")
		}
		t.Skip("nix-instantiate not on PATH")
	}
	testdata := filepath.Join(testutil.ModuleRoot(t), "testdata")
	l := Layout{Nixpkgs: filepath.Join(testdata, "nixpkgs"), Nix: filepath.Join(testdata, "nix")}
	checkOnce.Do(func() { pinErr = l.checkPin() })
	if pinErr != nil {
		t.Fatal(pinErr)
	}
	return l
}

var (
	checkOnce sync.Once
	pinErr    error
)

// checkPin fails if nixpkgs is not the pinned revision. That is in a file beside
// the archive that was unpacked, or known to git.
func (l Layout) checkPin() error {
	rev, err := os.ReadFile(filepath.Join(l.Nixpkgs, ".pinned-rev"))
	if err != nil {
		rev, err = os.ReadFile(filepath.Join(filepath.Dir(l.Nixpkgs), "pinned-nixpkgs-rev"))
	}
	if err != nil {
		rev, err = exec.Command("git", "-C", l.Nixpkgs, "rev-parse", "HEAD").Output()
	}
	if err != nil {
		return fmt.Errorf("the revision of %s is not known: %w", l.Nixpkgs, err)
	}
	if rev := strings.TrimSpace(string(rev)); rev != NixpkgsRev {
		return fmt.Errorf("the revision of %s is %q, want %s", l.Nixpkgs, rev, NixpkgsRev)
	}
	version, err := l.eval("-E", `(import <nixpkgs/lib>).version`)
	if err == nil && !strings.HasPrefix(version, NixpkgsRelease) {
		err = fmt.Errorf("lib.version is %q, want %s", version, NixpkgsRelease)
	}
	return err
}
