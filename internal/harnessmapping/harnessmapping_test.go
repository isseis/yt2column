//go:build test

package harnessmapping

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// validTable is a mapping section Parse accepts. Each case of TestParseGrammar
// changes one part of it, so a case fails only by the rule it names.
const validTable = "### Harness model mapping\n\n" +
	"| Harness | Role | Launch | Model | Verification pattern |\n" +
	"|---|---|---|---|---|\n" +
	"| `Claude Code` | `high` | `agent` | `opus` | `claude-opus-*` |\n" +
	"| `Claude Code` | `standard` | `agent` | `sonnet` | `claude-sonnet-*` |\n" +
	"| `Claude Code` | `cross-check` | `agent` | `fable` | `claude-fable-*` |\n" +
	"| `Claude Code` | `cross-check-light` | `agent` | `opus` | `claude-opus-*` |\n" +
	"| `Antigravity` | `cross-check` | `none` | `fable` | `-` |\n" +
	"| `Antigravity` | `cross-check-light` | `swarm` | `claude-opus-5-5-high` | `claude-opus-5-5-high` |\n" +
	"| `OpenCode` | `low` | `none` | `DeepSeek` | `-` |\n\n"

// validRows are the rows of validTable, in table order.
var validRows = []Row{
	{Harness: "Claude Code", Role: RoleHigh, Launch: LaunchAgent, Model: "opus", Pattern: "claude-opus-*"},
	{Harness: "Claude Code", Role: RoleStandard, Launch: LaunchAgent, Model: "sonnet", Pattern: "claude-sonnet-*"},
	{Harness: "Claude Code", Role: RoleCrossCheck, Launch: LaunchAgent, Model: "fable", Pattern: "claude-fable-*"},
	{Harness: "Claude Code", Role: RoleCrossCheckLight, Launch: LaunchAgent, Model: "opus", Pattern: "claude-opus-*"},
	{Harness: "Antigravity", Role: RoleCrossCheck, Launch: LaunchNone, Model: "fable", Pattern: "-"},
	{Harness: "Antigravity", Role: RoleCrossCheckLight, Launch: LaunchSwarm, Model: "claude-opus-5-5-high", Pattern: "claude-opus-5-5-high"},
	{Harness: "OpenCode", Role: RoleLow, Launch: LaunchNone, Model: "DeepSeek", Pattern: "-"},
}

// contextDoc places section in a _context.md between two other sections, as
// the real one holds the table.
func contextDoc(section string) string {
	return "# Project Context\n\n### Command routing\n\nprose\n\n" + section + "### PR title and squash subject\n\nprose\n"
}

func TestParseRowsAndFind(t *testing.T) {
	t.Parallel()

	table, err := Parse([]byte(contextDoc(validTable)))
	if err != nil {
		t.Fatalf("Parse(valid) error = %v", err)
	}
	if got := table.Rows(); !slices.Equal(got, validRows) {
		t.Errorf("Rows() = %+v, want %+v (table order)", got, validRows)
	}
	if row, ok := table.Find("Antigravity", RoleCrossCheckLight); !ok || row != validRows[5] {
		t.Errorf("Find(Antigravity, cross-check-light) = (%+v, %v), want (%+v, true)", row, ok, validRows[5])
	}
	for _, miss := range []struct {
		harness string
		role    Role
	}{
		{"OpenCode", RoleCrossCheck},
		{"Antigravity", RoleHigh},
		{"claude code", RoleHigh},
	} {
		if row, ok := table.Find(miss.harness, miss.role); ok {
			t.Errorf("Find(%q, %q) = (%+v, true), want false", miss.harness, miss.role, row)
		}
	}

	t.Run("CRLF and trailing fence ignored", func(t *testing.T) {
		t.Parallel()
		crlf := strings.ReplaceAll(contextDoc(validTable), "\n", "\r\n") + "```markdown\r\n### Harness model mapping\r\n```\r\n"
		parsed, err := Parse([]byte(crlf))
		if err != nil {
			t.Fatalf("Parse(CRLF) error = %v", err)
		}
		if got := parsed.Rows(); !slices.Equal(got, validRows) {
			t.Errorf("Rows() of CRLF = %+v, want %+v", got, validRows)
		}
	})
}

func TestZeroTable(t *testing.T) {
	t.Parallel()

	var table Table
	if rows := table.Rows(); len(rows) != 0 {
		t.Errorf("zero Table Rows() = %+v, want none", rows)
	}
	if row, ok := table.Find("Claude Code", RoleHigh); ok {
		t.Errorf("zero Table Find = (%+v, true), want false", row)
	}
}

func TestParseGrammar(t *testing.T) {
	t.Parallel()

	table := func(t *testing.T, oldText, newText string) string {
		t.Helper()
		changed := strings.Replace(validTable, oldText, newText, 1)
		if changed == validTable {
			t.Fatalf("validTable does not contain %q", oldText)
		}
		return contextDoc(changed)
	}
	const header = "| Harness | Role | Launch | Model | Verification pattern |\n"
	const separator = "|---|---|---|---|---|\n"
	const crossCheckPattern = "`claude-fable-*`"
	cases := []struct {
		name string
		doc  func(t *testing.T) string
		want string
	}{
		{"missing mapping section", func(*testing.T) string { return contextDoc("") }, "missing Harness model mapping section"},
		{"duplicate mapping section", func(*testing.T) string { return contextDoc(validTable + validTable) }, "duplicate Harness model mapping section"},
		{"unclosed fence", func(*testing.T) string { return contextDoc(validTable) + "\n```text\nunclosed\n" }, "unclosed code fence in _context.md"},
		{"empty table with zero data rows", func(*testing.T) string {
			return contextDoc("### Harness model mapping\n\n" + header + separator + "\n")
		}, "missing or empty Harness model mapping table"},
		{"wrong header", func(t *testing.T) string { return table(t, header, "| Harness | Role | Launch | Model | Pattern |\n") }, "invalid Harness model mapping header"},
		{"wrong separator", func(t *testing.T) string { return table(t, separator, "|---|---|---|---|\n") }, "invalid Harness model mapping separator"},
		{"wrong column count", func(t *testing.T) string {
			return table(t, "| `OpenCode` | `low` | `none` | `DeepSeek` | `-` |", "| `OpenCode` | `low` | `none` | `DeepSeek` |")
		}, "must have 5 columns"},
		{"indented table row", func(t *testing.T) string { return table(t, header, " "+header) }, "indented table row"},
		{"unquoted cell", func(t *testing.T) string { return table(t, "`fable`", "fable") }, "single code span"},
		{"multiple tables", func(*testing.T) string { return contextDoc(validTable + "prose\n\n" + header + "\n") }, "multiple tables"},
		{"unknown Harness", func(t *testing.T) string { return table(t, "`OpenCode`", "`OtherHarness`") }, "unknown Harness"},
		{"unknown Role", func(t *testing.T) string { return table(t, "`low`", "`ultra`") }, "unknown Role"},
		{"unknown Launch", func(t *testing.T) string { return table(t, "`none`", "`cli`") }, "unknown Launch"},
		{"whitespace-only Model", func(t *testing.T) string { return table(t, "`DeepSeek`", "`   `") }, "invalid Model"},
		{"duplicate Harness Role", func(*testing.T) string {
			return contextDoc(strings.TrimSuffix(validTable, "\n") + "| `Claude Code` | `cross-check` | `agent` | `fable2` | `claude-fable-2-*` |\n\n")
		}, "duplicate (Harness, Role)"},
		{"none launch with non-dash pattern", func(t *testing.T) string { return table(t, "| `-` |", "| `deepseek` |") }, "Launch none row must have Verification pattern -"},
		{"agent launch with dash pattern", func(t *testing.T) string { return table(t, crossCheckPattern, "`-`") }, "cannot have Verification pattern -"},
		{"swarm launch with dash pattern", func(t *testing.T) string {
			return table(t, "| `claude-opus-5-5-high` | `claude-opus-5-5-high` |", "| `claude-opus-5-5-high` | `-` |")
		}, "cannot have Verification pattern -"},
		{"64-char prefix plus star", func(t *testing.T) string { return table(t, crossCheckPattern, "`"+strings.Repeat("a", 64)+"*`") }, "invalid prefix Verification pattern"},
		{"regex alternation pipe forbidden", func(t *testing.T) string { return table(t, crossCheckPattern, "`claude-(a|b)`") }, "forbidden character"},
		{"broken uncollected role row fails whole table", func(t *testing.T) string {
			return table(t, "`claude-sonnet-*`", "`claude-[0-9]+`")
		}, "invalid literal Verification pattern"},
		{"overlapping row delimiters", func(*testing.T) string {
			return contextDoc(strings.TrimSuffix(validTable, "\n") + "| |\n\n")
		}, "malformed Harness model mapping row"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := Parse([]byte(tc.doc(t)))
			if !errors.Is(err, ErrMapping) {
				t.Fatalf("Parse error = %v, want ErrMapping", err)
			}
			if rows := got.Rows(); len(rows) != 0 {
				t.Errorf("Parse returned rows %+v with its error, want none", rows)
			}
			// Every rejection is ErrMapping, so the reason in its text, which
			// the decision tool's subcommands write to standard error, is the
			// only way to tell that the case failed by the rule it names and
			// not by an earlier one. The wording is not a contract; a
			// reworded reason only needs this table's want updated.
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Parse error = %q, want it to contain %q", err, tc.want)
			}
		})
	}
}
