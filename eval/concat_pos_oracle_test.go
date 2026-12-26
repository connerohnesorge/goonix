package eval_test

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/connerohnesorge/goonix/internal/oracle"
)

var (
	nixErrorPos = regexp.MustCompile(`at «string»:(\d+:\d+)`)
	ansiCodes   = regexp.MustCompile(`\x1b\[[0-9;]*m`)
)

// TestConcatErrorPositionsMatchNix checks that an operand that cannot be added
// is reported where Nix reports it.
func TestConcatErrorPositionsMatchNix(t *testing.T) {
	oracle.RequireNix224(t)
	for _, src := range []string{
		`1 + "a"`, `1 + (null)`, `1.5 + 1 + "a"`, `"a" + 1`, `"a" + ("b" + 1)`, `/a + null`, `null + "a"`, `(1 + 1) + ''a''`,
		`"${1}"`, `"ab${1}c"`, `"${"a"}${(1)}"`, `/a/${1}`, `/a/${"b"}${null}`,
		"''\n  a\n  ${1}''",
	} {
		cmd := exec.Command("nix-instantiate", "--eval", "-E", src)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if cmd.Run() == nil {
			t.Fatalf("Nix accepts %q", src)
		}
		all := nixErrorPos.FindAllStringSubmatch(ansiCodes.ReplaceAllString(stderr.String(), ""), -1)
		if len(all) == 0 {
			t.Fatalf("%q: Nix gives no position: %s", src, &stderr)
		}
		want := "«string»:" + all[len(all)-1][1] + ": "
		if _, err := printValue(src, false); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: got %v, want an error at %s", src, err, want)
		}
	}
}
