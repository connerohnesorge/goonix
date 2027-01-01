// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package ladder_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestAcceptanceTestsExist looks up every test that docs/acceptance.md names. The
// document leaves out "internal/" from the names of packages.
func TestAcceptanceTestsExist(t *testing.T) {
	root := ladderRoot(t)
	doc, err := os.ReadFile(filepath.Join(root, "docs", "acceptance.md"))
	if err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile("`([a-z/]+)\\.(Test\\w+)`").FindAllStringSubmatch(string(doc), -1)
	if len(named) < 20 {
		t.Fatalf("only %d tests are named", len(named))
	}
	sources := map[string]string{}
	for _, m := range named {
		dir, name := m[1], m[2]
		if _, ok := sources[dir]; !ok {
			files, _ := filepath.Glob(filepath.Join(root, dir, "*_test.go"))
			internal, _ := filepath.Glob(filepath.Join(root, "internal", dir, "*_test.go"))
			files = append(files, internal...)
			var all strings.Builder
			for _, f := range files {
				b, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				all.Write(b)
			}
			sources[dir] = all.String()
		}
		if !strings.Contains(sources[dir], "\nfunc "+name+"(") {
			t.Errorf("%s has no test %s", dir, name)
		}
	}
}
