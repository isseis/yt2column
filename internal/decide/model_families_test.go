//go:build test

package decide

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/relayinputs"
)

const grammarValidFamiliesTable = "### Model families\n\n" +
	"| Model pattern | Family | Series |\n" +
	"|---|---|---|\n" +
	"| `claude-opus-*` | `Anthropic` | `Opus` |\n" +
	"| `claude-fable-*` | `Anthropic` | `Fable` |\n" +
	"| `gemini-4-neon-high` | `Gemini` | `Neon` |\n\n"

func TestParseModelFamiliesLookup(t *testing.T) {
	t.Parallel()

	mf, err := parseModelFamilies([]byte(grammarContext(grammarValidFamiliesTable)))
	if err != nil {
		t.Fatalf("parseModelFamilies(valid) error = %v", err)
	}

	cases := []struct {
		id     string
		wantOK bool
		fam    relayinputs.Family
		series string
	}{
		{"claude-opus-4-7", true, relayinputs.FamilyAnthropic, "Opus"},
		{"claude-fable-1", true, relayinputs.FamilyAnthropic, "Fable"},
		{"gemini-4-neon-high", true, relayinputs.FamilyGemini, "Neon"},
		{"gemini-4-neon-medium", false, "", ""},
		{"unknown-model-1", false, "", ""},
	}
	for _, tc := range cases {
		fam, ser, ok := mf.lookup(tc.id)
		if ok != tc.wantOK || fam != tc.fam || ser.String() != tc.series {
			t.Errorf("lookup(%q) = (%q, %q, %v), want (%q, %q, %v)", tc.id, fam, ser.String(), ok, tc.fam, tc.series, tc.wantOK)
		}
	}

	t.Run("CRLF and fenced duplicate ignored", func(t *testing.T) {
		t.Parallel()
		doc := strings.ReplaceAll(grammarContext(grammarValidFamiliesTable), "\n", "\r\n") +
			"```markdown\r\n### Model families\r\n```\r\n"
		parsed, err := parseModelFamilies([]byte(doc))
		if err != nil {
			t.Fatalf("parseModelFamilies(CRLF) error = %v", err)
		}
		fam, ser, ok := parsed.lookup("claude-opus-5-0")
		if !ok || fam != relayinputs.FamilyAnthropic || ser.String() != "Opus" {
			t.Errorf("CRLF lookup = (%q, %q, %v), want (Anthropic, Opus, true)", fam, ser.String(), ok)
		}
	})
}

func TestParseModelFamiliesGrammar(t *testing.T) {
	t.Parallel()

	if _, err := parseModelFamilies([]byte(grammarContext(grammarValidFamiliesTable))); err != nil {
		t.Fatalf("parseModelFamilies(valid) error = %v", err)
	}

	table := func(t *testing.T, oldText, newText string) string {
		t.Helper()
		changed := strings.Replace(grammarValidFamiliesTable, oldText, newText, 1)
		if changed == grammarValidFamiliesTable {
			t.Fatalf("grammarValidFamiliesTable does not contain %q", oldText)
		}
		return grammarContext(changed)
	}
	const header = "| Model pattern | Family | Series |\n"
	const separator = "|---|---|---|\n"

	cases := []struct {
		name string
		doc  func(t *testing.T) string
		want string
	}{
		{"missing section", func(*testing.T) string { return grammarContext("") }, "missing Model families section"},
		{"duplicate section", func(*testing.T) string { return grammarContext(grammarValidFamiliesTable + grammarValidFamiliesTable) }, "duplicate Model families section"},
		{"unclosed fence", func(*testing.T) string { return grammarContext(grammarValidFamiliesTable) + "\n```text\nunclosed\n" }, "unclosed code fence in _context.md"},
		{"empty table", func(*testing.T) string {
			return grammarContext("### Model families\n\n" + header + separator + "\n")
		}, "missing or empty Model families table"},
		{"wrong header", func(t *testing.T) string { return table(t, header, "| Pattern | Family | Series |\n") }, "invalid Model families header"},
		{"wrong separator", func(t *testing.T) string { return table(t, separator, "|---|---|\n") }, "invalid Model families separator"},
		{"wrong column count", func(t *testing.T) string {
			return table(t, "| `gemini-4-neon-high` | `Gemini` | `Neon` |", "| `gemini-4-neon-high` | `Gemini` |")
		}, "must have 3 columns"},
		{"indented row", func(t *testing.T) string { return table(t, header, " "+header) }, "indented table row"},
		{"unquoted cell", func(t *testing.T) string { return table(t, "`Opus`", "Opus") }, "single code span"},
		{"forbidden char in cell", func(t *testing.T) string { return table(t, "`claude-opus-*`", "`claude-(a|b)`") }, "forbidden character"},
		{"multiple tables", func(*testing.T) string {
			return grammarContext(grammarValidFamiliesTable + "prose\n\n" + header + "\n")
		}, "multiple tables"},
		{"dash pattern rejected", func(t *testing.T) string { return table(t, "`gemini-4-neon-high`", "`-`") }, "invalid literal Model pattern"},
		{"invalid prefix pattern", func(t *testing.T) string { return table(t, "`claude-opus-*`", "`"+strings.Repeat("a", 64)+"*`") }, "invalid prefix Model pattern"},
		{"invalid family", func(t *testing.T) string { return table(t, "`Gemini`", "`Google`") }, "invalid Family"},
		{"invalid series", func(t *testing.T) string { return table(t, "`Neon`", "`unknown`") }, "invalid Series"},
		{"duplicate pattern", func(*testing.T) string {
			return grammarContext(strings.TrimSuffix(grammarValidFamiliesTable, "\n") + "| `claude-opus-*` | `Anthropic` | `Opus2` |\n\n")
		}, "duplicate Model pattern"},
		{"overlapping prefix and literal", func(*testing.T) string {
			return grammarContext(strings.TrimSuffix(grammarValidFamiliesTable, "\n") + "| `claude-opus-4-7` | `Anthropic` | `Opus` |\n\n")
		}, "overlapping Model patterns"},
		{"overlapping prefixes", func(*testing.T) string {
			return grammarContext(strings.TrimSuffix(grammarValidFamiliesTable, "\n") + "| `claude-*` | `Anthropic` | `Claude` |\n\n")
		}, "overlapping Model patterns"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseModelFamilies([]byte(tc.doc(t)))
			if !errors.Is(err, errContextDoc) {
				t.Fatalf("parseModelFamilies error = %v, want errContextDoc", err)
			}
			// Every grammar error wraps errContextDoc; checking the diagnostic
			// phrase confirms the case failed on the intended rule rather than
			// an earlier check.
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("parseModelFamilies error = %q, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestRealContextModelFamilies(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile(filepath.Join("..", "..", ".claude", "commands", "_context.md"))
	if err != nil {
		t.Fatalf("ReadFile(_context.md): %v", err)
	}
	mf, err := parseModelFamilies(raw)
	if err != nil {
		t.Fatalf("parseModelFamilies(real _context.md) error = %v", err)
	}

	cases := []struct {
		id     string
		fam    relayinputs.Family
		series string
	}{
		{"claude-opus-4-7", relayinputs.FamilyAnthropic, "Opus"},
		{"claude-sonnet-4-6", relayinputs.FamilyAnthropic, "Sonnet"},
		{"claude-haiku-4-5", relayinputs.FamilyAnthropic, "Haiku"},
		{"claude-fable-1", relayinputs.FamilyAnthropic, "Fable"},
		{"gemini-4-neon-high", relayinputs.FamilyGemini, "Neon"},
		{"gemini-4-hydrogen-medium", relayinputs.FamilyGemini, "Hydrogen"},
	}
	for _, tc := range cases {
		fam, ser, ok := mf.lookup(tc.id)
		if !ok || fam != tc.fam || ser.String() != tc.series {
			t.Errorf("real _context.md lookup(%q) = (%q, %q, %v), want (%q, %q, true)", tc.id, fam, ser.String(), ok, tc.fam, tc.series)
		}
	}
	if fam, ser, ok := mf.lookup("gpt-5-unknown"); ok {
		t.Errorf("real _context.md lookup(unmapped) = (%q, %q, true), want false", fam, ser.String())
	}
}
