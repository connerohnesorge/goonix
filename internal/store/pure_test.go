// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package store_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os/exec"
	"strings"
	"testing"
)

// TestStoreIsPure holds package store to what it promises: it computes paths
// and hashes. It has no database and never writes to the file system.
func TestStoreIsPure(t *testing.T) {
	reads := map[string]bool{
		"Open": true, "ReadFile": true, "ReadDir": true, "Lstat": true, "Stat": true, "Readlink": true,
		"ModeSymlink": true, "FileInfo": true, "FileMode": true, "DirEntry": true, "IsNotExist": true, "File": true,
	}
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, pkg := range pkgs {
		for name, file := range pkg.Files {
			osName := "os"
			for _, imp := range file.Imports {
				switch path := strings.Trim(imp.Path.Value, `"`); path {
				case "os":
					if imp.Name != nil {
						osName = imp.Name.Name
					}
				case "os/exec", "syscall", "golang.org/x/sys/unix", "golang.org/x/sys/windows", "net", "net/http", "io/ioutil", "database/sql":
					t.Errorf("%s imports %s", name, path)
				}
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == osName && !reads[sel.Sel.Name] {
						t.Errorf("%s uses os.%s, which is not known to only read", name, sel.Sel.Name)
					}
				}
				return true
			})
		}
	}

	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if strings.Contains(dep, "sqlite") || strings.HasPrefix(dep, "github.com/connerohnesorge/goonix/internal/store/") {
			t.Errorf("package store depends on %s", dep)
		}
	}
}
