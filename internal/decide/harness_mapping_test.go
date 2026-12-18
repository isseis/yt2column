//go:build test

package decide

import (
	"errors"
	"strings"
	"testing"
)

func TestHighAgentPatterns(t *testing.T) {
	t.Parallel()

	m, err := parseHarnessMapping([]byte(minimalValidContext))
	if err != nil {
		t.Fatalf("parseHarnessMapping(valid) error = %v", err)
	}
	pats, err := highAgentPatterns(m.Rows())
	if err != nil {
		t.Fatalf("highAgentPatterns() error = %v", err)
	}
	if len(pats) != 1 || !pats[0].Matches("claude-opus-4-7") || pats[0].Matches("claude-sonnet-4-6") {
		t.Fatalf("highAgentPatterns() = %+v, want pattern matching claude-opus-4-7 only", pats)
	}

	t.Run("no high agent pattern fails", func(t *testing.T) {
		t.Parallel()
		noHighAgent := strings.Replace(minimalValidContext, "| `Claude Code` | `high` | `agent` |", "| `Claude Code` | `high` | `swarm` |", 1)
		m, err := parseHarnessMapping([]byte(noHighAgent))
		if err != nil {
			t.Fatalf("parseHarnessMapping error = %v", err)
		}
		if _, err := highAgentPatterns(m.Rows()); !errors.Is(err, errContextDoc) {
			t.Errorf("highAgentPatterns() error = %v, want errContextDoc", err)
		}
	})
}

// grammarContext places section in a _context.md between two other sections,
// as the real one holds its tables.
func grammarContext(section string) string {
	return "# Project Context\n\n### Command routing\n\nprose\n\n" + section + "### PR title and squash subject\n\nprose\n"
}
