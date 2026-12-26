// Copyright 2026 The goonix authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package store_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/connerohnesorge/goonix/store"
	"github.com/nix-community/go-nix/pkg/derivation"
)

func TestReadDerivationDrvPath(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "m5j1yp47lw1psd9n6bzina1167abbprr-bash44-023.drv"))
	if err != nil {
		t.Fatal(err)
	}
	drv, err := store.ReadDerivation(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.DrvPathFromDerivation(store.Config{}, "bash44-023", drv)
	if err != nil {
		t.Fatal(err)
	}
	want := "/nix/store/m5j1yp47lw1psd9n6bzina1167abbprr-bash44-023.drv"
	if got != want {
		t.Fatalf("DrvPath = %q, want %q", got, want)
	}
}

func TestDrvPathCustomStoreDir(t *testing.T) {
	// The paths are from Nix 2.24.9 with NIX_STORE_DIR=/tmp/gf/cs/store.
	want := "/tmp/gf/cs/store/im02419g5f2rc6k4szv36b26fc4gaxi6-foo.drv"
	const dir = "/tmp/gf/cs/store"
	out := dir + "/299syw1v1wlrk5ka6gwm813g78i4w4wj-foo"
	drv := &derivation.Derivation{
		Outputs:          map[string]*derivation.Output{"out": {Path: out}},
		InputDerivations: map[string][]string{dir + "/7cvp751nw4r1jjkhc9bg1c3i28kwnbkw-bar.drv": {"out"}},
		Builder:          ":",
		Platform:         ":",
		Env: map[string]string{
			"bar": dir + "/hylqp24wkwqqrw8lpkfr9pchimkvn3fj-bar", "builder": ":", "name": "foo", "out": out, "system": ":",
		},
	}
	got, err := store.DrvPathFromDerivation(store.Config{StoreDir: dir}, "foo", drv)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("DrvPath = %q, want %q", got, want)
	}
}
