// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"runtime"
	"slices"
	"strconv"
	"strings"

	gonixdrv "github.com/nix-community/go-nix/pkg/derivation"

	"github.com/connerohnesorge/goonix/internal/nixconf"
)

// checkRequirements refuses a derivation that this machine cannot build the way
// it asks for.
func (b *Builder) checkRequirements(drvPath string, d *gonixdrv.Derivation) error {
	settings, err := loadNixSettings()
	if err != nil {
		return err
	}
	noChroot, err := boolAttr(drvPath, d, "__noChroot", false)
	if err != nil {
		return err
	}
	if noChroot && runtime.GOOS == "linux" {
		if mode := settings["sandbox"]; mode != "false" && mode != "relaxed" {
			return fmt.Errorf("derivation '%s' has '__noChroot' set, but that's not allowed when 'sandbox' is 'true'", drvPath)
		}
		return fmt.Errorf("derivation '%s' has '__noChroot' set, but goonix always builds in a sandbox", drvPath)
	}
	required, _, err := stringsAttr(drvPath, d, "requiredSystemFeatures")
	if err != nil {
		return err
	}
	slices.Sort(required)
	required = slices.Compact(required)

	system := settings["system"]
	if system == "" {
		system = hostSystem(runtime.GOARCH, runtime.GOOS)
	}
	platforms := settings.list("extra-platforms", extraPlatforms)
	features := settings.list("system-features", systemFeatures)
	able := d.Platform == system || strings.HasPrefix(d.Builder, "builtin:") || slices.Contains(platforms, d.Platform)
	// Windows runs programs for other CPUs, and the relocated builds of the
	// tests run the same scripts everywhere.
	if nativeBuilds || b.Config.AllowRelocated && runtime.GOOS != "linux" {
		able = true
	}
	jobs, err := settings.maxJobs()
	if err != nil {
		return err
	}
	if jobs == 0 {
		return errors.New("Unable to start any build; either increase '--max-jobs' or enable remote builds.\n\nFor more information run 'man nix.conf' and search for '/machines'.") //nolint:staticcheck // Nix's words
	}
	for _, f := range required {
		able = able && slices.Contains(features, f)
	}
	if able && slices.Contains(required, "uid-range") {
		return errors.New("feature 'uid-range' requires the setting 'auto-allocate-uids' to be enabled")
	}
	if able {
		return nil
	}
	return fmt.Errorf("a '%s' with features {%s} is required to build '%s', but I am a '%s' with features {%s}",
		d.Platform, strings.Join(required, ", "), drvPath, system, strings.Join(features, ", "))
}

// hostSystem is Nix's name of a Go architecture and operating system.
func hostSystem(goarch, goos string) string {
	cpus := map[string]string{"amd64": "x86_64", "arm64": "aarch64", "386": "i686", "arm": "armv7l", "ppc64le": "powerpc64le"}
	if cpu, ok := cpus[goarch]; ok {
		goarch = cpu
	}
	return goarch + "-" + goos
}

// systemFeatures is the default of the system-features setting.
func systemFeatures() []string {
	features := []string{"nixos-test", "benchmark", "big-parallel"}
	if runtime.GOOS != "linux" {
		return features
	}
	features = append(features, "uid-range")
	if f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0); err == nil {
		_ = f.Close()
		features = append(features, "kvm")
	}
	return features
}

// extraPlatforms is the default of the extra-platforms setting.
func extraPlatforms() []string {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return nil
	}
	info, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return []string{"i686-linux"}
	}
	return append(cpuLevels(string(info)), "i686-linux")
}

// cpuLevels are the platforms of the x86-64 microarchitecture levels that the
// first CPU in cpuinfo reaches. The libcpuid of Nix 2.24.9 knows AVX-512 only
// on Intel's, and so an AMD CPU never has level 4.
func cpuLevels(cpuinfo string) []string {
	cpu, _, _ := strings.Cut(cpuinfo, "\n\n")
	_, flags, _ := strings.Cut(cpu, "\nflags")
	flags, _, _ = strings.Cut(flags, "\n")
	have := strings.Fields(flags)
	if !strings.Contains(cpu, "GenuineIntel") {
		have = slices.DeleteFunc(have, func(f string) bool { return strings.HasPrefix(f, "avx512") })
	}
	var platforms []string
	for i, need := range []string{
		"cmov cx8 fpu fxsr mmx sse sse2",
		"cx16 lahf_lm popcnt pni ssse3 sse4_1 sse4_2",
		"avx avx2 f16c fma abm movbe",
		"avx512f avx512bw avx512cd avx512dq avx512vl",
	} {
		for _, flag := range strings.Fields(need) {
			if !slices.Contains(have, flag) {
				return platforms
			}
		}
		platforms = append(platforms, fmt.Sprintf("x86_64-v%d-linux", i+1))
	}
	return platforms
}

// list is the setting name as a sorted set of words. byDefault is its value when
// no file sets it.
func (s nixSettings) list(name string, byDefault func() []string) []string {
	set := map[string]struct{}{}
	words := strings.Fields(s["extra-"+name])
	if v, ok := s[name]; ok {
		words = append(words, strings.Fields(v)...)
	} else {
		words = append(words, byDefault()...)
	}
	for _, w := range words {
		set[w] = struct{}{}
	}
	return slices.Sorted(maps.Keys(set))
}

// maxJobs is how many builds run at once.
func (s nixSettings) maxJobs() (int, error) {
	v, ok := s["max-jobs"]
	switch {
	case !ok:
		return 1, nil
	case v == "auto":
		return runtime.NumCPU(), nil
	}
	n, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		return 0, errors.New("configuration setting 'max-jobs' should be 'auto' or an integer")
	}
	return int(n), nil
}

// substitutesAllowed reports whether the outputs of d may come from a cache.
func substitutesAllowed(drvPath string, d *gonixdrv.Derivation) (bool, error) {
	allowed, err := boolAttr(drvPath, d, "allowSubstitutes", true)
	if err != nil || allowed {
		return allowed, err
	}
	settings, err := loadNixSettings()
	if err != nil {
		return false, err
	}
	return nixconf.Settings(settings).Bool("always-allow-substitutes"), nil
}

// boolAttr is the boolean that d has for name.
func boolAttr(drvPath string, d *gonixdrv.Derivation, name string, byDefault bool) (bool, error) {
	if d.Env["__json"] == "" {
		v, ok := d.Env[name]
		return ok && v == "1" || !ok && byDefault, nil
	}
	doc, err := parseNixJSON(d.Env["__json"])
	if err != nil {
		return false, fmt.Errorf("cannot process __json attribute of '%s': %w", path.Base(drvPath), err)
	}
	v, ok := doc[name]
	if !ok {
		return byDefault, nil
	}
	value, ok := v.(bool)
	if !ok {
		return false, fmt.Errorf("attribute '%s' of derivation '%s' must be a Boolean", name, path.Base(drvPath))
	}
	return value, nil
}
