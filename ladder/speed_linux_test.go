// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package ladder_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/connerohnesorge/goonix/internal/oracle"
	"github.com/connerohnesorge/goonix/internal/testutil"
)

// TestSystemSpeed evaluates a NixOS system with goonix and with Nix. goonix may
// take 1.5 times the memory, and with GOONIX_SPEED=1 the test also fails if it takes
// more than 1.5 times the time. That needs a machine that does nothing else, so
// without the variable the time is only logged.
func TestSystemSpeed(t *testing.T) {
	oracle.MustLayout(t)
	bin := buildGoonix(t, testutil.ModuleRoot(t), t.TempDir())
	expr := fmt.Sprintf(`(import %s/nixos {
	  system = "x86_64-linux";
	  configuration = {
	    boot.loader.grub.device = "nodev";
	    fileSystems."/" = { device = "/dev/sda1"; fsType = "ext4"; };
	    services.openssh.enable = true;
	    system.stateVersion = "24.11";
	  };
	}).config.system.build.toplevel.drvPath`, testutil.NixpkgsPath(t))
	env := append(os.Environ(), "HOME="+t.TempDir(), "NIX_PATH=")

	type cost struct {
		wall   time.Duration
		memory int64 // KiB
	}
	// measure gives the least of three runs.
	measure := func(name string, args ...string) (string, cost) {
		var out string
		var least cost
		for i := range 3 {
			cmd := exec.Command(name, append(args, expr)...)
			cmd.Env = env
			var stderr strings.Builder
			cmd.Stderr = &stderr
			start := time.Now()
			b, err := cmd.Output()
			c := cost{time.Since(start), cmd.ProcessState.SysUsage().(*syscall.Rusage).Maxrss}
			if err != nil {
				t.Fatalf("%s: %v\n%s", name, err, stderr.String())
			}
			out = strings.TrimSpace(string(b))
			if i == 0 {
				least = c
			}
			least = cost{min(least.wall, c.wall), min(least.memory, c.memory)}
		}
		return out, least
	}
	want, nix := measure("nix-instantiate", "--eval", "-E")
	got, goonix := measure(bin, "eval", "-E")
	if got != want {
		t.Errorf("goonix gives %s, want %s", got, want)
	}
	wall, memory := float64(goonix.wall)/float64(nix.wall), float64(goonix.memory)/float64(nix.memory)
	t.Logf("Nix %.1fs and %d MiB, goonix %.1fs and %d MiB: %.2f times the time and %.2f times the memory",
		nix.wall.Seconds(), nix.memory/1024, goonix.wall.Seconds(), goonix.memory/1024, wall, memory)
	if memory > 1.5 {
		t.Errorf("goonix takes %.2f times the memory of Nix", memory)
	}
	if wall > 1.5 && os.Getenv("GOONIX_SPEED") != "" {
		t.Errorf("goonix takes %.2f times the time of Nix", wall)
	}
}
