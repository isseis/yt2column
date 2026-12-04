// Package modelpattern reads a model ID pattern of the "Harness model mapping"
// table in .claude/commands/_context.md. A Verification pattern is either a
// literal model ID or a prefix followed by a trailing "*". Matching is by bytes
// only and never evaluates a regular expression or an unquoted glob, as
// _context.md's "Strict grammar" says.
package modelpattern

import "strings"

// The longest patterns the grammar accepts, in bytes: a literal pattern, the
// part of a prefix pattern before its "*", and the suffix a prefix pattern may
// match after that prefix.
const (
	MaxLiteralLen = 64
	MaxPrefixLen  = 63
	MaxSuffixLen  = 48
)

// Pattern is a validated Verification pattern: a literal exact match, or a
// prefix whose "*" stands for a suffix of 1 to MaxSuffixLen characters.
type Pattern struct {
	literal string
	prefix  string
	isWild  bool
}

// New builds a Pattern from pat. It does not validate pat; a caller that reads
// a pattern from a document checks its form with ValidLiteral or ValidPrefix
// first.
func New(pat string) Pattern {
	if prefix, ok := strings.CutSuffix(pat, "*"); ok {
		return Pattern{prefix: prefix, isWild: true}
	}
	return Pattern{literal: pat}
}

// Matches reports whether id matches p without regex or glob evaluation: "."
// matches only a literal ".", and the suffix after a prefix must be 1 to
// MaxSuffixLen bytes of [a-z0-9.-].
func (p Pattern) Matches(id string) bool {
	if !p.isWild {
		return id == p.literal
	}
	if len(id) <= len(p.prefix) || !strings.HasPrefix(id, p.prefix) {
		return false
	}
	suffix := id[len(p.prefix):]
	if len(suffix) > MaxSuffixLen {
		return false
	}
	for i := range len(suffix) {
		if !isBodyChar(suffix[i]) {
			return false
		}
	}
	return true
}

// IsPrefix reports whether p ends in a trailing "*", so that it matches a
// prefix rather than one exact model ID.
func (p Pattern) IsPrefix() bool { return p.isWild }

// Prefix returns the literal part of p before its trailing "*", or "" for a
// literal pattern.
func (p Pattern) Prefix() string { return p.prefix }

// MatchesAny reports whether id matches at least one pattern in pats.
func MatchesAny(id string, pats []Pattern) bool {
	for _, p := range pats {
		if p.Matches(id) {
			return true
		}
	}
	return false
}

// ValidLiteral reports whether pat is a valid literal pattern: 1 to
// MaxLiteralLen bytes whose first byte is [a-z0-9] and whose later bytes are
// [a-z0-9.-].
func ValidLiteral(pat string) bool {
	return len(pat) >= 1 && len(pat) <= MaxLiteralLen && isCore(pat)
}

// ValidPrefix reports whether prefix, the part of a trailing-* pattern before
// the "*", is valid: 1 to MaxPrefixLen bytes with the same shape as a literal
// pattern.
func ValidPrefix(prefix string) bool {
	return len(prefix) >= 1 && len(prefix) <= MaxPrefixLen && isCore(prefix)
}

func isCore(s string) bool {
	if len(s) == 0 || !isLowerAlnum(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isBodyChar(s[i]) {
			return false
		}
	}
	return true
}

func isLowerAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

func isBodyChar(c byte) bool {
	return isLowerAlnum(c) || c == '.' || c == '-'
}
