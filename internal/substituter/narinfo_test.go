package substituter

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/store"
)

// fixtures returns the files in testdata/narinfo, which are as
// cache.nixos.org served them.
func fixtures(t *testing.T) map[string]string {
	t.Helper()
	files, err := filepath.Glob("testdata/narinfo/*.narinfo")
	if err != nil || len(files) < 50 {
		t.Fatalf("%d fixtures (%v), want at least 50", len(files), err)
	}
	out := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(f)] = string(b)
	}
	return out
}

func TestRealNarInfoRoundTrip(t *testing.T) {
	seen := map[string]int{}
	for name, text := range fixtures(t) {
		ni, err := ParseNarInfo(text)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := ni.String(); got != text {
			t.Errorf("%s: printed\n%s\nfrom\n%s", name, got, text)
		}
		seen[ni.Compression]++
		if ni.Deriver == "" {
			seen["no deriver"]++
		}
		if ni.CA != "" {
			seen["ca"]++
			if !(store.Config{}).ContentAddressed(ni.StorePath, ni.CA, ni.refPaths()) {
				t.Errorf("%s: %s is not the content address of %s", name, ni.CA, ni.StorePath)
			}
			if (store.Config{}).ContentAddressed(ni.StorePath+"x", ni.CA, ni.refPaths()) {
				t.Errorf("%s: %s fits another path too", name, ni.CA)
			}
		}
		if len(ni.References) == 0 {
			seen["no references"]++
		}
	}
	for _, kind := range []string{"xz", "zstd", "no deriver", "ca", "no references"} {
		if seen[kind] == 0 {
			t.Errorf("no fixture has %s", kind)
		}
	}
}

// Changing any byte of what is signed makes the signature wrong.
func TestRealNarInfoSignatures(t *testing.T) {
	c := NewClient(Config{})
	for name, text := range fixtures(t) {
		ni, err := ParseNarInfo(text)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.checkNarInfo(text, ni.StorePath); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		lines := strings.SplitAfter(text, "\n")
		for i, line := range lines {
			field, value, _ := strings.Cut(line, ": ")
			if !slices.Contains([]string{"StorePath", "NarHash", "NarSize", "References"}, field) {
				continue
			}
			signed := len(strings.TrimSuffix(value, "\n"))
			// Every byte of the short fields, and a sample of the references.
			for at := 0; at < signed; at += 1 + signed/40 {
				changed := []byte(value)
				// 1 and 2 are digits, base-32 characters and valid in names.
				changed[at] = '1'
				if value[at] == '1' {
					changed[at] = '2'
				}
				mutated := slices.Clone(lines)
				mutated[i] = field + ": " + string(changed)
				bad := strings.Join(mutated, "")
				path := ni.StorePath
				if field == "StorePath" {
					path = strings.TrimSuffix(string(changed), "\n")
				}
				if _, err := c.checkNarInfo(bad, path); err == nil {
					t.Errorf("%s: accepted %s", name, mutated[i])
				}
			}
		}
	}
}

func TestParseNarInfoRefusals(t *testing.T) {
	const hash = "sha256:0000000000000000000000000000000000000000000000000000"
	const good = "StorePath: /nix/store/00000000000000000000000000000000-p\nURL: nar/x\nNarHash: " + hash + "\nNarSize: 1\n"
	ni, err := ParseNarInfo(good + "NewField: ignored\nDeriver: unknown-deriver\n")
	if err != nil {
		t.Fatal(err)
	}
	if ni.Compression != "bzip2" || ni.Deriver != "" {
		t.Errorf("compression %q, deriver %q", ni.Compression, ni.Deriver)
	}
	for bad, want := range map[string]string{
		"":                                      "StorePath missing",
		good + "Sig: x":                         "expecting '\\n' at line 5",
		good + "\n":                             "expecting ':' at line 5",
		good + "NarSize: -1\n":                  "invalid NarSize at line 5",
		good + "NarSize: 1e3\n":                 "invalid NarSize",
		good + "NarSize: 9999999999999999999\n": "invalid NarSize",
		good + "FileSize: x\n":                  "invalid FileSize",
		good + "FileHash: sha256:00\n":          "bad hash",
		good + "NarHash: md5:d41d8cd98f00b204e9800998ecf8427e\n": "bad hash",
		good + "References: ../../etc\n":                         "invalid reference",
		good + "Deriver: x\n":                                    "invalid Deriver",
		good + "StorePath: /etc/passwd\n":                        "invalid StorePath",
		good + "CA: a\nCA: b\n":                                  "extra CA at line 6",
		strings.Replace(good, "NarSize: 1", "NarSize: 0", 1):     "NarSize missing or zero",
		strings.Replace(good, "URL: nar/x", "URL: ", 1):          "URL missing",
		strings.Replace(good, "NarHash", "Hash", 1):              "NarHash missing",
	} {
		if _, err := ParseNarInfo(bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", bad, err, want)
		}
	}
}
