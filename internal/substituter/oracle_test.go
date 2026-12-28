//go:build linux

package substituter_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nix-community/go-nix/pkg/narinfo/signature"
	"github.com/nix-community/go-nix/pkg/nixhash"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/store/local"
	"github.com/connerohnesorge/goonix/internal/substituter"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

// runNix runs a Nix command on the store under root and returns its output.
func runNix(t *testing.T, root, command string, args ...string) string {
	t.Helper()
	if root != "" {
		args = append([]string{"--store", oracle.LocalStoreURI(root)}, args...)
	}
	state := root
	if state == "" {
		state = t.TempDir()
	}
	if command == "nix" {
		args = append([]string{"--extra-experimental-features", "nix-command"}, args...)
	}
	cmd := exec.Command(command, args...)
	cmd.Env = append(oracle.BuildCmdEnv(state), "NIX_SSL_CERT_FILE="+os.Getenv("NIX_SSL_CERT_FILE"))
	for _, name := range []string{"http_proxy", "https_proxy", "HTTPS_PROXY", "NO_PROXY", "no_proxy"} {
		if v := os.Getenv(name); v != "" {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s %q: %v\n%s", command, args, err, stderr.String())
	}
	return string(out)
}

// compareWithNix checks that st holds the same paths as the Nix store under
// root: the same facts in the database and the same files.
func compareWithNix(t *testing.T, st *local.Store, root string, paths []string) {
	t.Helper()
	var infos map[string]struct {
		CA         *string
		Deriver    *string
		NarHash    string
		NarSize    int64
		References []string
		Signatures []string
	}
	out := runNix(t, root, "nix", append([]string{"path-info", "--json"}, paths...)...)
	if err := json.Unmarshal([]byte(out), &infos); err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		want, ok := infos[p]
		if !ok {
			t.Fatalf("Nix does not know %s", p)
		}
		got, err := st.QueryPathMeta(p)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		hash, err := nixhash.ParseAny(want.NarHash, nil)
		if err != nil {
			t.Fatal(err)
		}
		deref := func(s *string) string {
			if s == nil {
				return ""
			}
			return *s
		}
		slices.Sort(want.References)
		if got.NarHash != hash.Format(nixhash.NixBase32, false) || got.NarSize != want.NarSize ||
			got.CA != deref(want.CA) || got.Deriver != deref(want.Deriver) ||
			!slices.Equal(got.Refs, want.References) || !slices.Equal(got.Sigs, want.Signatures) {
			t.Errorf("%s:\ngoonix has %+v\nNix has %+v", p, got, want)
		}
		if onDisk, size, err := local.NarHashAndSize(local.PhysicalPath(st.Root, p)); err != nil || onDisk != got.NarHash || size != got.NarSize {
			t.Errorf("%s: the files have hash %s and size %d (%v), and not %s and %d", p, onDisk, size, err, got.NarHash, got.NarSize)
		}
	}
}

// Nix writes a binary cache in every format, and goonix gets the same store
// from it as Nix does.
func TestSubstituteFromNixCache(t *testing.T) {
	oracle.RequireNix224(t)
	work := t.TempDir()
	source := filepath.Join(work, "source")
	t.Cleanup(func() { _ = local.RemoveStoreTree(work) })

	var paths []string
	paths = append(paths, strings.Fields(runNix(t, source, "nix-store", append([]string{"--add"}, testutil.WriteTrees(t)...)...))...)
	// A chain of references, and a derivation.
	top := strings.Trim(strings.TrimSpace(runNix(t, source, "nix-instantiate", "--eval", "--strict", "--read-write-mode", "-E", `
		let dep = builtins.toFile "dep" "dep";
		    mid = builtins.toFile "mid" "see ${dep}";
		    drv = derivation { name = "d"; system = "x"; builder = mid; };
		in "${builtins.toFile "top" "see ${mid} and ${dep}"} ${builtins.unsafeDiscardStringContext drv.drvPath}"`)), `"`)
	for _, p := range strings.Fields(top) {
		paths = append(paths, strings.Fields(runNix(t, source, "nix-store", "-qR", p))...)
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)

	secretFile, publicFile := filepath.Join(work, "secret"), filepath.Join(work, "public")
	runNix(t, "", "nix-store", "--generate-binary-cache-key", "oracle-1", secretFile, publicFile)
	public, err := os.ReadFile(publicFile)
	if err != nil {
		t.Fatal(err)
	}
	key, err := signature.ParsePublicKey(strings.TrimSpace(string(public)))
	if err != nil {
		t.Fatal(err)
	}
	for _, compression := range []string{"none", "xz", "zstd", "bzip2", "gzip"} {
		t.Run(compression, func(t *testing.T) {
			cache := "file://" + filepath.Join(t.TempDir(), "a%20b")
			runNix(t, source, "nix", append([]string{"copy", "--to", cache + "?compression=" + compression + "&secret-key=" + secretFile}, paths...)...)
			copied := t.TempDir()
			t.Cleanup(func() { _ = local.RemoveStoreTree(copied) })
			runNix(t, copied, "nix", append([]string{"copy", "--from", cache, "--option", "trusted-public-keys", strings.TrimSpace(string(public))}, paths...)...)

			st := openStore(t)
			client := substituter.NewClient(substituter.Config{CacheURL: cache, TrustedKeys: []signature.PublicKey{key}})
			for _, p := range paths {
				if ok, err := client.TrySubstitute(context.Background(), st, p); err != nil || !ok {
					t.Fatalf("%s: %v, %v", p, ok, err)
				}
			}
			compareWithNix(t, st, copied, paths)
		})
	}
}

// The pinned nixpkgs' hello, from cache.nixos.org.
func TestSubstituteHelloMatchesNix(t *testing.T) {
	if testing.Short() {
		t.Skip("network")
	}
	oracle.RequireNix224(t)
	root := t.TempDir()
	t.Cleanup(func() { _ = local.RemoveStoreTree(root) })
	runNix(t, root, "nix", "copy", "--from", "https://cache.nixos.org", hello)
	paths := strings.Fields(runNix(t, root, "nix-store", "-qR", hello))
	if len(paths) < 4 {
		t.Fatalf("closure of hello: %q", paths)
	}
	st := openStore(t)
	if ok, err := substituter.NewClient(substituter.Config{}).TrySubstitute(context.Background(), st, hello); err != nil || !ok {
		t.Fatalf("%v, %v", ok, err)
	}
	compareWithNix(t, st, root, paths)
}
