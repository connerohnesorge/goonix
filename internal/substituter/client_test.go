package substituter_test

import (
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/substituter"
)

func TestNarInfoURLUsesHashOnly(t *testing.T) {
	c := substituter.NewClient(substituter.Config{CacheURL: "https://cache.example"})
	path := "/nix/store/00bgd045z0d4icpbc2yyz4gx48ak44la-net-tools-1.60_p20170221182432"
	u, err := c.NarInfoURL(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(u, "00bgd045z0d4icpbc2yyz4gx48ak44la.narinfo") {
		t.Fatalf("url=%q", u)
	}
	if strings.Contains(u, "net-tools") {
		t.Fatalf("url must not contain name suffix: %q", u)
	}
}
