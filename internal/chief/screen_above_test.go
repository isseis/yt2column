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
	}{
		{"claude-merge-question.ansi", claude, " ▐▛███▛█   Claude Code v2.1.357", "    詳細: /tmp/runpr.Ab12Cd/merge-1.md"},
		{"claude-question-single.ansi", claude, " ▐▛███▛█   Claude Code v2.1.357", "  small red fruit). Do not run any other tool and do not write files."},
		{"claude-question-multi.ansi", claude, " ▐▛███▛█   Claude Code v2.1.357", "  'Red' (Warm), 'Green' (Calm), 'Blue' (Cool). No other tools."},
		{"claude-permission-current.ansi", claude, "❯ Next sample. First print exactly these lines as your reply text:", "  ⎿  $ touch /tmp/chief-sample-permission-check"},
		{"claude-question-tabs-review.ansi", claude, " ▐▛███▛█   Claude Code v2.1.357", "  (Hot), 'Juice' (Cold), 'Water' (Plain). No other tools."},
		{"claude-permission-warning.ansi", claude, "⏺\u00a0User answered Claude's questions:", "     Remote Login stat…"},
		{"opencode-merge-question.ansi", openCode, "  ┃", "     → Asked 1 question"},
		{"opencode-question-single.ansi", openCode, "  ┃", "     → Asked 1 question"},
		{"opencode-question-tabs-review.ansi", openCode, "  ┃", "     → Asked 2 questions"},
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
		})
	}

	empty := []struct {
		name   string
		agent  paneinput.AgentKind
		screen string
	}{
		{"claude with blank lines", claude, "\n\n" + cutFrom(t, "claude-question-single.ansi", "────")},
		{"opencode", openCode, cutFrom(t, "opencode-question-single.ansi", "Questions")},
	}
	for _, c := range empty {
		t.Run("empty "+c.name, func(t *testing.T) {
			t.Parallel()
			state, rows := readAboveText(c.agent, c.screen).displayRows()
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
		// The frame edge is found in these two, but their body does not read
		// as a question.
		{"claude unread body", claude, strings.Replace(readScreenSample(t, "claude-question-single.ansi"), "Type something else", "Type something new", 1)},
		{"opencode unread body", openCode, strings.Replace(readScreenSample(t, "opencode-question-single.ansi"), "2.", "7.", 1)},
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

// TestAboveTextKeepsABlockNextToTheOpenCodePanel checks that a conversation
// block drawn with the panel's bar right above it is in the text above, not
// taken as part of the panel.
func TestAboveTextKeepsABlockNextToTheOpenCodePanel(t *testing.T) {
	t.Parallel()
	const block = "  ┃  # Runs make test"
	screen := block + "\n  ┃\n" + cutFrom(t, "opencode-question-single.ansi", "Questions")
	state, rows := readAboveText(paneinput.AgentOpenCode, screen).displayRows()
	if state != abovePresent || !slices.Equal(rows, []string{block}) {
		t.Errorf("state = %v, rows = %q, want the block", state, rows)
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
