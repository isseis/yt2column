//go:build test

package chief

import (
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// cutFrom returns the plain sample from the line that holds marker on, for a
// screen with nothing above its question frame.
func cutFrom(t *testing.T, sample, marker string) string {
	t.Helper()
	lines := strings.Split(plainSample(t, sample), "\n")
	i := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, marker) })
	if i < 0 {
		t.Fatalf("%s has no line with %q", sample, marker)
	}
	return strings.Join(lines[i:], "\n")
}

// TestAboveText checks, on the screen samples of both agents, which lines are
// cut as the text above the question, and when there is none or nothing can
// be read.
func TestAboveText(t *testing.T) {
	t.Parallel()
	const claude, openCode = paneinput.AgentClaudeCode, paneinput.AgentOpenCode
	cases := []struct {
		sample      string
		agent       paneinput.AgentKind
		first, last string
		// inside is text of the question frame, which must not be cut.
		inside string
	}{
		{"claude-merge-question.ansi", claude, " ▐▛███▛█   Claude Code v2.1.322", "  詳細: /tmp/runpr.Ab12Cd/merge-1.md", "どうしますか（第 1 回。要約と詳細ファイルを確認のうえ）\n"},
		{"claude-question-single.ansi", claude, " ▐▛███▛█   Claude Code v2.1.322", "  'Cherry' (A small red fruit). Do not run any other tool and do not write files.", "1. Apple"},
		{"claude-question-tabs-review.ansi", claude, " ▐▛███▛█   Claude Code v2.1.322", "  'Tea' (Hot), 'Juice' (Cold), 'Water' (Plain). No other tools.", "Review your answers"},
		{"claude-permission-warning.ansi", claude, "⏺\u00a0User answered Claude's questions:", "     Remote Login stat…", "Do you want to proceed?"},
		{"opencode-merge-question.ansi", openCode, "  ┃", "     → Asked 1 question", "Questions"},
		{"opencode-question-single.ansi", openCode, "  ┃", "     → Asked 1 question", "Questions"},
		{"opencode-question-tabs-review.ansi", openCode, "  ┃", "     → Asked 2 questions", "Fruit: Banana"},
	}
	for _, c := range cases {
		t.Run(c.sample, func(t *testing.T) {
			t.Parallel()
			state, rows := readAboveText(c.agent, readScreenSample(t, c.sample)).displayRows()
			if state != abovePresent || len(rows) == 0 {
				t.Fatalf("state = %v with %d rows, want present", state, len(rows))
			}
			if rows[0] != c.first {
				t.Errorf("first row = %q, want %q", rows[0], c.first)
			}
			if rows[len(rows)-1] != c.last {
				t.Errorf("last row = %q, want %q", rows[len(rows)-1], c.last)
			}
			if joined := strings.Join(rows, "\n") + "\n"; strings.Contains(joined, c.inside) {
				t.Errorf("rows hold %q of the question frame:\n%s", c.inside, joined)
			}
		})
	}

	empty := []struct {
		name   string
		agent  paneinput.AgentKind
		screen string
	}{
		{"claude", claude, cutFrom(t, "claude-question-single.ansi", "☐ Fruit")},
		{"claude with blank lines", claude, "\n\n" + cutFrom(t, "claude-question-single.ansi", "────")},
		{"opencode", openCode, cutFrom(t, "opencode-question-single.ansi", "Questions")},
	}
	for _, c := range empty {
		t.Run("empty "+c.name, func(t *testing.T) {
			t.Parallel()
			raw := c.screen
			if c.agent == claude && !strings.HasPrefix(strings.TrimLeft(raw, "\n"), "─") {
				raw = strings.Repeat("─", 40) + "\n" + raw
			}
			state, rows := readAboveText(c.agent, raw).displayRows()
			if state != aboveEmpty || len(rows) != 0 {
				t.Errorf("state = %v, rows = %q, want empty", state, rows)
			}
		})
	}

	unreadable := []struct {
		name   string
		agent  paneinput.AgentKind
		screen string
	}{
		{"claude prompt", claude, readScreenSample(t, "claude-idle.ansi")},
		{"opencode prompt", openCode, readScreenSample(t, "opencode-done.ansi")},
		{"broken escape", claude, "\x1b]0;x\x07" + readScreenSample(t, "claude-question-single.ansi")},
		{"unknown agent", paneinput.AgentUnknown, readScreenSample(t, "claude-question-single.ansi")},
		{"another agent's screen", openCode, readScreenSample(t, "claude-question-single.ansi")},
	}
	for _, c := range unreadable {
		t.Run("unreadable "+c.name, func(t *testing.T) {
			t.Parallel()
			state, rows := readAboveText(c.agent, c.screen).displayRows()
			if state != aboveUnreadable || len(rows) != 0 {
				t.Errorf("state = %v, rows = %q, want unreadable", state, rows)
			}
		})
	}
}

// TestAboveTextDoesNotChangeTheRelay checks that two screens that differ only
// above the question give the same check value and the same relay decision,
// while the text above differs.
func TestAboveTextDoesNotChangeTheRelay(t *testing.T) {
	t.Parallel()
	for agent, sample := range map[paneinput.AgentKind]string{
		paneinput.AgentClaudeCode: "claude-merge-question.ansi",
		paneinput.AgentOpenCode:   "opencode-merge-question.ansi",
	} {
		t.Run(sample, func(t *testing.T) {
			t.Parallel()
			original := readScreenSample(t, sample)
			changed := strings.Replace(original, "NEXT: /mkarch 0123", "NEXT: /mkarch 9999", 2)
			if changed == original {
				t.Fatalf("%s holds no line to change", sample)
			}
			_, before := readAboveText(agent, original).displayRows()
			_, after := readAboveText(agent, changed).displayRows()
			if len(before) == 0 || slices.Equal(before, after) {
				t.Fatalf("the two screens show the same text above the question")
			}
			q, p := readScreen(agent, original).Question, readScreen(agent, changed).Question
			if q == nil || p == nil {
				t.Fatal("a screen shows no question")
			}
			a := Agent{Pane: PaneID{id: "w1:p1"}, Kind: agent, Status: AgentBlocked}
			if checkValue(a, *q) != checkValue(a, *p) {
				t.Error("the text above changed the check value")
			}
			if !relayable(a, *q) || relayable(a, *q) != relayable(a, *p) {
				t.Error("the text above changed whether the question is relayed")
			}
		})
	}
}
