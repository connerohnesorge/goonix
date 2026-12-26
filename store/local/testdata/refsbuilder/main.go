// Refsbuilder is the builder of TestScanReferencesMatchesNix. It writes
// outputs that mention their inputs in every place a reference can be in, and
// near misses. It is static, so that it runs in Nix's sandbox by itself.
package main

import (
	"os"
	"path/filepath"
	"strings"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	out, dev, link, none := os.Getenv("out"), os.Getenv("dev"), os.Getenv("link"), os.Getenv("none")
	// hash is the hash part of the input in the environment variable name.
	hash := func(name string) string { return filepath.Base(os.Getenv(name))[:32] }
	write := func(path string, parts ...string) {
		check(os.WriteFile(path, []byte(strings.Join(parts, "")), 0o644))
	}
	check(os.Mkdir(out, 0o755))
	check(os.Mkdir(dev, 0o755))
	write(out+"/plain", "see ", os.Getenv("a"), "/bin")
	check(os.Symlink(os.Getenv("b"), out+"/symlink"))
	write(out+"/adjacent", "0000", hash("c"), hash("d"), "zzzz")
	write(out + "/" + hash("e") + "-in-a-name")
	write(out+"/across-buffers", strings.Repeat("x", 1<<16-20), hash("f"), strings.Repeat("x", 1<<17))
	write(out+"/binary", "\x00\xff", hash("g"), "\x00")
	write(out+"/near-misses",
		hash("h")[:31], "\n",
		hash("i")[:16], "\n", hash("i")[16:], "\n",
		strings.ToUpper(hash("j")), "\n")
	write(out+"/self", out)
	write(dev+"/siblings", out, "\n", link)
	check(os.Symlink(os.Getenv("k"), link))
	write(none, "nothing")
}
