package local

import (
	"slices"
	"strings"
	"testing"
)

// The scanner finds a hash at any offset, also right after another base-32
// character and across writes, and nothing else.
func TestReferenceScannerFindsHashAtAnyOffset(t *testing.T) {
	const hash = "0c0b1mzyr6mj9mq2vhr1yk9ihj2x4sz5"
	dep := "/nix/store/" + hash + "-dep"
	other := "/nix/store/" + strings.Repeat("z", 32) + "-other"
	for _, tc := range []struct {
		name, text string
		want       []string
	}{
		{"path", "a " + dep + " b", []string{dep}},
		{"after base-32 characters", "xyz" + hash + "-dep", []string{dep}},
		{"before base-32 characters", hash + "xyz", []string{dep}},
		{"cut short", hash[:31] + "-", nil},
		{"both", dep + strings.Repeat("z", 40), []string{dep, other}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, size := range []int{1, 7, 31, 32, 33, 4096} {
				s := newScanner([]string{dep, other})
				for chunk := range slices.Chunk([]byte(tc.text), size) {
					if n, err := s.Write(chunk); err != nil || n != len(chunk) {
						t.Fatalf("Write = %d, %v", n, err)
					}
				}
				if got := s.References(); !slices.Equal(got, tc.want) {
					t.Errorf("writes of %d: got %q, want %q", size, got, tc.want)
				}
			}
		})
	}
}
