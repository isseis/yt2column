//go:build test

package modelpattern

import (
	"strings"
	"testing"
)

func TestPatternMatches(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		pat   string
		id    string
		match bool
	}{
		{"dot is literal not wildcard", "v1.0", "v1X0", false},
		{"prefix wildcard match", "v1.0-*", "v1.0-abc.1", true},
		{"prefix dot literal", "v1.0-*", "v1X0-abc", false},
		{"empty suffix rejected", "m-*", "m-", false},
		{"48-char suffix accepted", "m-*", "m-" + strings.Repeat("a", 48), true},
		{"49-char suffix rejected", "m-*", "m-" + strings.Repeat("a", 49), false},
		{"uppercase suffix rejected", "m-*", "m-A", false},
		{"exact dot literal matches", "v1.0", "v1.0", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := New(tc.pat).Matches(tc.id); got != tc.match {
				t.Errorf("New(%q).Matches(%q) = %v, want %v", tc.pat, tc.id, got, tc.match)
			}
		})
	}
}

func TestMatchesAny(t *testing.T) {
	t.Parallel()

	pats := []Pattern{New("v1.0"), New("m-*")}
	cases := []struct {
		name string
		id   string
		pats []Pattern
		want bool
	}{
		{"matches a literal", "v1.0", pats, true},
		{"matches a prefix", "m-abc", pats, true},
		{"matches none", "v1.1", pats, false},
		{"empty slice", "v1.0", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := MatchesAny(tc.id, tc.pats); got != tc.want {
				t.Errorf("MatchesAny(%q, %v) = %v, want %v", tc.id, tc.pats, got, tc.want)
			}
		})
	}
}

func TestValidLiteral(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  bool
	}{
		{"one character", "a", true},
		{"longest literal", strings.Repeat("a", 64), true},
		{"dots and hyphens inside", "v1.0-beta", true},
		{"empty", "", false},
		{"one over the longest literal", strings.Repeat("a", 65), false},
		{"starts with a dot", ".a", false},
		{"starts with a hyphen", "-a", false},
		{"uppercase first character", "A", false},
		{"uppercase later character", "aB", false},
		{"underscore", "a_b", false},
		{"space", "a b", false},
		{"regex dot-star", ".*", false},
		{"mid wildcard", "a*b", false},
		{"regex alternation", "a|b", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ValidLiteral(tc.input); got != tc.want {
				t.Errorf("ValidLiteral(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestValidPrefix(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  bool
	}{
		{"one character", "a", true},
		{"longest prefix", strings.Repeat("a", 63), true},
		{"empty", "", false},
		{"one over the longest prefix", strings.Repeat("a", 64), false},
		{"uppercase", "A", false},
		{"mid wildcard", "a*b", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ValidPrefix(tc.input); got != tc.want {
				t.Errorf("ValidPrefix(%q) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}
