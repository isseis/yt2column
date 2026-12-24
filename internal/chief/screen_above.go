package chief

import (
	"slices"
	"strings"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// aboveState says what was read above a question. The zero value is
// aboveUnreadable.
type aboveState int

const (
	// aboveUnreadable is a screen whose question frame was not read.
	aboveUnreadable aboveState = iota
	// aboveEmpty is a question with no visible line above its frame.
	aboveEmpty
	// abovePresent is a question with lines above its frame.
	abovePresent
)

// aboveText is the lines that were visible above the question's frame. It is
// untrusted text of another agent: the only use is to show it to the human,
// so nothing chooses behavior by its content and no check value, record, or
// input holds it. Only this file touches lines, and only the view reads them
// through displayRows.
type aboveText struct {
	state aboveState
	lines []string
}

// displayRows returns the state and a copy of the lines, as the screen drew
// them. They are not sanitized: whoever shows them must sanitize every line.
func (a aboveText) displayRows() (aboveState, []string) {
	return a.state, slices.Clone(a.lines)
}

// readAboveText reads what a pane's screen shows above its question, for the
// agents whose questions chief reads. Contract: the frame's edge is found by
// the functions the question reader uses; a screen that does not read as a
// question is aboveUnreadable; blank lines at both ends are dropped and
// nothing else is chosen by content.
func readAboveText(agent paneinput.AgentKind, raw string) aboveText {
	if readScreen(agent, raw).Kind != ScreenQuestion {
		return aboveText{}
	}
	all, err := parseANSIScreen(raw)
	if err != nil {
		return aboveText{}
	}
	lines := trimmedLines(all)
	top := -1
	switch agent {
	case paneinput.AgentClaudeCode:
		top = claudeQuestionTop(lines)
	case paneinput.AgentOpenCode:
		top = openCodeQuestionTop(lines)
	}
	if top < 0 {
		return aboveText{}
	}
	texts := make([]string, 0, top)
	for _, l := range lines[:top] {
		texts = append(texts, l.text)
	}
	blank := func(s string) bool { return strings.TrimSpace(s) == "" }
	for len(texts) > 0 && blank(texts[0]) {
		texts = texts[1:]
	}
	for len(texts) > 0 && blank(texts[len(texts)-1]) {
		texts = texts[:len(texts)-1]
	}
	if len(texts) == 0 {
		return aboveText{state: aboveEmpty}
	}
	return aboveText{state: abovePresent, lines: texts}
}
