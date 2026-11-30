//go:build test

package decide

import (
	"errors"
	"strings"
	"testing"
)

func TestParseHarnessMapping(t *testing.T) {
	t.Parallel()

	m, err := parseHarnessMapping([]byte(minimalValidContext))
	if err != nil {
		t.Fatalf("parseHarnessMapping(valid) error = %v", err)
	}
	pats, err := m.highAgentPatterns()
	if err != nil {
		t.Fatalf("highAgentPatterns() error = %v", err)
	}
	if len(pats) != 1 || !pats[0].matches("claude-opus-4-7") || pats[0].matches("claude-sonnet-4-6") {
		t.Fatalf("highAgentPatterns() = %+v, want pattern matching claude-opus-4-7 only", pats)
	}

	t.Run("CRLF and trailing fence ignored", func(t *testing.T) {
		t.Parallel()
		crlf := strings.ReplaceAll(minimalValidContext, "\n", "\r\n") + "```markdown\r\n### Harness model mapping\r\n```\r\n"
		parsed, err := parseHarnessMapping([]byte(crlf))
		if err != nil {
			t.Fatalf("parseHarnessMapping(CRLF) error = %v", err)
		}
		gotPats, err := parsed.highAgentPatterns()
		if err != nil || len(gotPats) != 1 || !gotPats[0].matches("claude-opus-4-7") || gotPats[0].matches("claude-sonnet-4-6") {
			t.Fatalf("CRLF highAgentPatterns() = (%+v, %v), want claude-opus-* match", gotPats, err)
		}
	})

	t.Run("errors classify as errContextDoc", func(t *testing.T) {
		t.Parallel()
		badCases := []struct {
			name string
			doc  string
		}{
			{"missing section", "### Other\n"},
			{"duplicate section", minimalValidContext + "\n" + minimalValidContext},
			{"unclosed fence", minimalValidContext + "\n```text\nunclosed\n"},
			{"indented row", strings.Replace(minimalValidContext, "| Harness |", " | Harness |", 1)},
			{"multiple tables", minimalValidContext + "\nprose\n\n| Harness | Role | Launch | Model | Verification pattern |\n"},
			{"unknown harness", strings.Replace(minimalValidContext, "`OpenCode`", "`Other`", 1)},
			{"whitespace model", strings.Replace(minimalValidContext, "`DeepSeek`", "`   `", 1)},
			{"regex dot-star", strings.Replace(minimalValidContext, "`claude-opus-*`", "`.*`", 1)},
			{"overlapping row delimiters", minimalValidContext + "| |\n"},
		}
		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				if _, err := parseHarnessMapping([]byte(tc.doc)); !errors.Is(err, errContextDoc) {
					t.Errorf("parseHarnessMapping error = %v, want errContextDoc", err)
				}
			})
		}
	})

	t.Run("no high agent pattern fails", func(t *testing.T) {
		t.Parallel()
		noHighAgent := strings.Replace(minimalValidContext, "| `Claude Code` | `high` | `agent` |", "| `Claude Code` | `high` | `swarm` |", 1)
		m, err := parseHarnessMapping([]byte(noHighAgent))
		if err != nil {
			t.Fatalf("parseHarnessMapping error = %v", err)
		}
		if _, err := m.highAgentPatterns(); !errors.Is(err, errContextDoc) {
			t.Errorf("highAgentPatterns() error = %v, want errContextDoc", err)
		}
	})
}

func TestModelPatternMatches(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		pat   string
		id    string
		match bool
	}{
		{"exact literal match", "v1.0", "v1.0", true},
		{"dot is literal not wildcard", "v1.0", "v1X0", false},
		{"prefix wildcard match", "v1.0-*", "v1.0-abc.1", true},
		{"prefix dot literal", "v1.0-*", "v1X0-abc", false},
		{"empty suffix rejected", "m-*", "m-", false},
		{"48-char suffix accepted", "m-*", "m-" + strings.Repeat("a", 48), true},
		{"49-char suffix rejected", "m-*", "m-" + strings.Repeat("a", 49), false},
		{"uppercase suffix rejected", "m-*", "m-A", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := newModelPattern(tc.pat).matches(tc.id); got != tc.match {
				t.Errorf("modelPattern(%q).matches(%q) = %v, want %v", tc.pat, tc.id, got, tc.match)
			}
		})
	}
}
