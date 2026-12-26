// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package builder

import (
	"runtime"
	"slices"
	"testing"
)

func TestCPULevels(t *testing.T) {
	const (
		v1 = "cmov cx8 fpu fxsr mmx sse sse2"
		v2 = v1 + " cx16 lahf_lm popcnt pni ssse3 sse4_1 sse4_2"
		v3 = v2 + " avx avx2 f16c fma abm movbe"
	)
	for flags, want := range map[string]int{
		"":                                0,
		v1:                                1,
		v1 + " avx avx2":                  1,
		v2:                                2,
		v3 + " avx512f":                   3,
		v3 + " avx512f avx512bw avx512cd": 3,
		v3 + " avx512f avx512bw avx512cd avx512dq avx512vl": 4,
	} {
		got := cpuLevels("vendor_id\t: GenuineIntel\nprocessor\t: 0\nflags\t\t: " + flags + "\nbugs\t\t: x\n\nprocessor\t: 1\nflags\t\t: " + v3 + "\n")
		all := []string{"x86_64-v1-linux", "x86_64-v2-linux", "x86_64-v3-linux", "x86_64-v4-linux"}
		if !slices.Equal(got, all[:want]) {
			t.Errorf("%q: %v, want %d levels", flags, got, want)
		}
	}
}

func TestCPULevelsOfAMD(t *testing.T) {
	flags := "cmov cx8 fpu fxsr mmx sse sse2 cx16 lahf_lm popcnt pni ssse3 sse4_1 sse4_2 avx avx2 f16c fma abm movbe avx512f avx512bw avx512cd avx512dq avx512vl"
	if got := cpuLevels("vendor_id\t: AuthenticAMD\nflags\t\t: " + flags + "\n"); len(got) != 3 {
		t.Errorf("%v, want 3 levels", got)
	}
}

func TestJobs(t *testing.T) {
	for value, want := range map[string]int{"": -1, "0": 0, "12": 12, "auto": runtime.NumCPU(), "-1": -1, "many": -1, "4000000000": 4000000000, "99999999999": -1} {
		got, err := nixSettings{"max-jobs": value}.maxJobs()
		if err != nil {
			got = -1
		}
		if got != want {
			t.Errorf("%q: %d, %v, want %d", value, got, err, want)
		}
	}
	if got, err := (nixSettings{}).maxJobs(); got != 1 || err != nil {
		t.Errorf("not set: %d, %v", got, err)
	}
}

func TestHostSystem(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"amd64", "linux"}:   "x86_64-linux",
		{"arm64", "darwin"}:  "aarch64-darwin",
		{"386", "linux"}:     "i686-linux",
		{"riscv64", "linux"}: "riscv64-linux",
	} {
		if got := hostSystem(in[0], in[1]); got != want {
			t.Errorf("%v: %s, want %s", in, got, want)
		}
	}
}
