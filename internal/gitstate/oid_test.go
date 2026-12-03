//go:build test

package gitstate

import (
	"strings"
	"testing"
)

func TestValidObjectID(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		s    string
		want bool
	}{
		{"sha1", strings.Repeat("0123456789abcdef", 3)[:40], true},
		{"sha256", strings.Repeat("0123456789abcdef", 4), true},
		{"empty", "", false},
		{"39_digits", strings.Repeat("a", 39), false},
		{"41_digits", strings.Repeat("a", 41), false},
		{"63_digits", strings.Repeat("a", 63), false},
		{"uppercase", strings.Repeat("A", 40), false},
		{"not_hex", strings.Repeat("g", 40), false},
		{"trailing_newline", strings.Repeat("a", 39) + "\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ValidObjectID(tc.s); got != tc.want {
				t.Errorf("ValidObjectID(%q) = %v, want %v", tc.s, got, tc.want)
			}
		})
	}
}
