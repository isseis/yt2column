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
		{"dot is literal not wildcard", "v1.0", "v1X0", false},
		{"prefix wildcard match", "v1.0-*", "v1.0-abc.1", true},
		{"prefix dot literal", "v1.0-*", "v1X0-abc", false},
		{"empty suffix rejected", "m-*", "m-", false},
		{"48-char suffix accepted", "m-*", "m-" + strings.Repeat("a", 48), true},
		{"49-char suffix rejected", "m-*", "m-" + strings.Repeat("a", 49), false},
		{"uppercase suffix rejected", "m-*", "m-A", false},
		{"unregistered model rejected", "m-*", "other-m-4", false},
		{"exact dot literal matches", "v1.0", "v1.0", true},
		{"64-char literal pattern accepted", strings.Repeat("a", 64), strings.Repeat("a", 64), true},
		{"63-char prefix plus star accepted", strings.Repeat("b", 63) + "*", strings.Repeat("b", 63) + "x", true},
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

// grammarValidTable is a mapping section parseHarnessMapping accepts. Each
// case of TestParseHarnessMappingGrammar changes one part of it, so a case
// fails only by the rule it names.
const grammarValidTable = "### Harness model mapping\n\n" +
	"| Harness | Role | Launch | Model | Verification pattern |\n" +
	"|---|---|---|---|---|\n" +
	"| `Claude Code` | `high` | `agent` | `opus` | `claude-opus-*` |\n" +
	"| `Claude Code` | `standard` | `agent` | `sonnet` | `claude-sonnet-*` |\n" +
	"| `Claude Code` | `cross-check` | `agent` | `fable` | `claude-fable-*` |\n" +
	"| `Claude Code` | `cross-check-light` | `agent` | `opus` | `claude-opus-*` |\n" +
	"| `Antigravity` | `cross-check` | `none` | `fable` | `-` |\n" +
	"| `Antigravity` | `cross-check-light` | `swarm` | `claude-opus-5-5-high` | `claude-opus-5-5-high` |\n" +
	"| `OpenCode` | `low` | `none` | `DeepSeek` | `-` |\n\n"

// grammarContext places section in a _context.md between two other sections,
// as the real one holds the table.
func grammarContext(section string) string {
	return "# Project Context\n\n### Command routing\n\nprose\n\n" + section + "### PR title and squash subject\n\nprose\n"
}

func TestParseHarnessMappingGrammar(t *testing.T) {
	t.Parallel()

	// Positive control: the unchanged table parses, so each case below fails
	// by its own change.
	if _, err := parseHarnessMapping([]byte(grammarContext(grammarValidTable))); err != nil {
		t.Fatalf("parseHarnessMapping(valid table) error = %v", err)
	}

	// The longest patterns the grammar accepts parse too, so a limit lowered
	// by one fails here and the rejections below at one more character.
	for name, pattern := range map[string]string{
		"64-char literal pattern":  strings.Repeat("a", 64),
		"63-char prefix plus star": strings.Repeat("a", 63) + "*",
	} {
		accepted := strings.Replace(grammarValidTable, "`claude-fable-*`", "`"+pattern+"`", 1)
		if _, err := parseHarnessMapping([]byte(grammarContext(accepted))); err != nil {
			t.Errorf("parseHarnessMapping(%s) error = %v, want nil", name, err)
		}
	}

	table := func(t *testing.T, oldText, newText string) string {
		t.Helper()
		changed := strings.Replace(grammarValidTable, oldText, newText, 1)
		if changed == grammarValidTable {
			t.Fatalf("grammarValidTable does not contain %q", oldText)
		}
		return grammarContext(changed)
	}
	const header = "| Harness | Role | Launch | Model | Verification pattern |\n"
	const separator = "|---|---|---|---|---|\n"
	const crossCheckPattern = "`claude-fable-*`"
	cases := []struct {
		name string
		doc  func(t *testing.T) string
		want string
	}{
		{"missing mapping section", func(*testing.T) string { return grammarContext("") }, "missing Harness model mapping section"},
		{"duplicate mapping section", func(*testing.T) string { return grammarContext(grammarValidTable + grammarValidTable) }, "duplicate Harness model mapping section"},
		{"unclosed fence", func(*testing.T) string { return grammarContext(grammarValidTable) + "\n```text\nunclosed\n" }, "unclosed code fence in _context.md"},
		{"empty table with zero data rows", func(*testing.T) string {
			return grammarContext("### Harness model mapping\n\n" + header + separator + "\n")
		}, "missing or empty Harness model mapping table"},
		{"wrong header", func(t *testing.T) string { return table(t, header, "| Harness | Role | Launch | Model | Pattern |\n") }, "invalid Harness model mapping header"},
		{"wrong separator", func(t *testing.T) string { return table(t, separator, "|---|---|---|---|\n") }, "invalid Harness model mapping separator"},
		{"wrong column count", func(t *testing.T) string {
			return table(t, "| `OpenCode` | `low` | `none` | `DeepSeek` | `-` |", "| `OpenCode` | `low` | `none` | `DeepSeek` |")
		}, "must have 5 columns"},
		{"indented table row", func(t *testing.T) string { return table(t, header, " "+header) }, "indented table row"},
		{"unquoted cell", func(t *testing.T) string { return table(t, "`fable`", "fable") }, "single code span"},
		{"multiple tables", func(*testing.T) string { return grammarContext(grammarValidTable + "prose\n\n" + header + "\n") }, "multiple tables"},
		{"unknown Harness", func(t *testing.T) string { return table(t, "`OpenCode`", "`OtherHarness`") }, "unknown Harness"},
		{"unknown Role", func(t *testing.T) string { return table(t, "`low`", "`ultra`") }, "unknown Role"},
		{"unknown Launch", func(t *testing.T) string { return table(t, "`none`", "`cli`") }, "unknown Launch"},
		{"whitespace-only Model", func(t *testing.T) string { return table(t, "`DeepSeek`", "`   `") }, "invalid Model"},
		{"duplicate Harness Role", func(*testing.T) string {
			return grammarContext(strings.TrimSuffix(grammarValidTable, "\n") + "| `Claude Code` | `cross-check` | `agent` | `fable2` | `claude-fable-2-*` |\n\n")
		}, "duplicate (Harness, Role)"},
		{"none launch with non-dash pattern", func(t *testing.T) string { return table(t, "| `-` |", "| `deepseek` |") }, "Launch none row must have Verification pattern -"},
		{"agent launch with dash pattern", func(t *testing.T) string { return table(t, crossCheckPattern, "`-`") }, "cannot have Verification pattern -"},
		{"swarm launch with dash pattern", func(t *testing.T) string {
			return table(t, "| `claude-opus-5-5-high` | `claude-opus-5-5-high` |", "| `claude-opus-5-5-high` | `-` |")
		}, "cannot have Verification pattern -"},
		{"65-char literal pattern", func(t *testing.T) string { return table(t, crossCheckPattern, "`"+strings.Repeat("a", 65)+"`") }, "invalid literal Verification pattern"},
		{"64-char prefix plus star", func(t *testing.T) string { return table(t, crossCheckPattern, "`"+strings.Repeat("a", 64)+"*`") }, "invalid prefix Verification pattern"},
		{"regex dot-star metacharacter", func(t *testing.T) string { return table(t, crossCheckPattern, "`.*`") }, "invalid prefix Verification pattern"},
		{"regex char class metacharacter", func(t *testing.T) string { return table(t, crossCheckPattern, "`claude-[a-z]+`") }, "invalid literal Verification pattern"},
		{"regex alternation pipe forbidden", func(t *testing.T) string { return table(t, crossCheckPattern, "`claude-(a|b)`") }, "forbidden character"},
		{"regex anchors metacharacter", func(t *testing.T) string { return table(t, crossCheckPattern, "`^claude-fable$`") }, "invalid literal Verification pattern"},
		{"mid-wildcard", func(t *testing.T) string { return table(t, crossCheckPattern, "`claude*fable`") }, "invalid literal Verification pattern"},
		{"broken uncollected role row fails whole table", func(t *testing.T) string {
			return table(t, "`claude-sonnet-*`", "`claude-[0-9]+`")
		}, "invalid literal Verification pattern"},
		{"overlapping row delimiters", func(*testing.T) string {
			return grammarContext(strings.TrimSuffix(grammarValidTable, "\n") + "| |\n\n")
		}, "malformed Harness model mapping row"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseHarnessMapping([]byte(tc.doc(t)))
			if !errors.Is(err, errContextDoc) {
				t.Fatalf("parseHarnessMapping error = %v, want errContextDoc", err)
			}
			// Every rejection is errContextDoc, so the reason in its text,
			// which the subcommands write to standard error, is the only
			// way to tell that the case failed by the rule it names and not
			// by an earlier one. The wording is not a contract; a reworded
			// reason only needs this table's want updated.
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("parseHarnessMapping error = %q, want it to contain %q", err, tc.want)
			}
		})
	}
}
