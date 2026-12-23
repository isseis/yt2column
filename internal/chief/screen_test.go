//go:build test

package chief

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// readScreenSample returns a screen sample under testdata/screens.
func readScreenSample(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "screens", name))
	if err != nil {
		t.Fatalf("read sample: %v", err)
	}
	return string(data)
}

var sgrSequence = regexp.MustCompile("\x1b\\[[0-9;]*m")

// plainSample returns a sample with its SGR sequences removed, for building
// broken variants of a shape by editing its text.
func plainSample(t *testing.T, name string) string {
	t.Helper()
	return sgrSequence.ReplaceAllString(readScreenSample(t, name), "")
}

// wantScreen is the reading a sample must give. Labels lists every option
// label in order and Relayable the labels that may be relayed.
type wantScreen struct {
	kind       ScreenKind
	question   QuestionKind
	relay      RelayBlock
	merge      bool
	text       string
	labels     []string
	relayable  []string
	tabs       []string
	inputEmpty bool
	inputLeft  string
	model      string
	effort     string
	newSession bool
	// background is the OpenCode path line's reading of background shells.
	background BackgroundRuns
	// cursor is the option the selection is on, read for single-select
	// questions only.
	cursor int
}

const sampleModel = "DeepSeek V4.1 Flash 1017 OpenCode Go"

var (
	fruitLabels       = []string{"Apple", "Banana", "Cherry"}
	claudeFruitSingle = wantScreen{
		kind: ScreenQuestion, question: QuestionSingle, relay: RelayAllowed,
		text:      "Which fruit do you prefer?",
		labels:    append(append([]string{}, fruitLabels...), claudeFreeTextLabel),
		relayable: fruitLabels,
		cursor:    1,
	}
	openCodeFruitSingle = wantScreen{
		kind: ScreenQuestion, question: QuestionSingle, relay: RelayAllowed,
		text:      "Which fruit do you prefer?",
		labels:    append(append([]string{}, fruitLabels...), "Type your own answer"),
		relayable: fruitLabels,
		cursor:    1,
	}
	claudeFreeTextLabel = "Type something else"
	mergeText           = "PR #123 をどうしますか（第 1 回。要約と詳細ファイルを確認のうえ）"
	mergeLabels         = []string{"マージ", "マージしない"}
)

// claudeScreenWants and openCodeScreenWants give the reading each screen
// sample must give; every file under testdata/screens has an entry.
var claudeScreenWants = map[string]wantScreen{
	"claude-idle.ansi":                   {kind: ScreenPrompt, inputEmpty: true},
	"claude-started.ansi":                {kind: ScreenPrompt, inputEmpty: true},
	"claude-working.ansi":                {kind: ScreenPrompt, inputEmpty: true},
	"claude-after-clear.ansi":            {kind: ScreenPrompt, inputEmpty: true},
	"claude-after-model.ansi":            {kind: ScreenPrompt, inputEmpty: true},
	"claude-command-report.ansi":         {kind: ScreenPrompt, inputEmpty: true},
	"claude-titled-rule.ansi":            {kind: ScreenPrompt, inputEmpty: true},
	"claude-command-report-recap.ansi":   {kind: ScreenPrompt, inputEmpty: true},
	"claude-input-left.ansi":             {kind: ScreenPrompt, inputLeft: "unsent draft text"},
	"claude-question-single.ansi":        claudeFruitSingle,
	"claude-question-single-cursor.ansi": withCursor(claudeFruitSingle, 3),
	"claude-question-multi.ansi": {
		kind: ScreenQuestion, question: QuestionMulti, relay: RelayBlockMulti,
		text:   "Which colors do you like?",
		labels: []string{"Red", "Green", "Blue", "[ ] Type something else"},
	},
	"claude-question-tabs.ansi": {
		kind: ScreenQuestion, question: QuestionTabs, relay: RelayBlockTabs,
		text: "Which fruit?", tabs: []string{"Fruit", "Drink"},
		labels: []string{"Apple", "Banana", claudeFreeTextLabel},
	},
	"claude-question-tabs-second.ansi": {
		kind: ScreenQuestion, question: QuestionTabs, relay: RelayBlockTabs,
		text: "Which drink?", tabs: []string{"Fruit", "Drink"},
		labels: []string{"Tea", "Juice", "Water", claudeFreeTextLabel},
	},
	"claude-question-tabs-review.ansi": {
		kind: ScreenQuestion, question: QuestionTabs, relay: RelayBlockTabs,
		text:   "Fruit:  Banana\nDrink:  Water",
		tabs:   []string{"Fruit", "Drink"},
		labels: []string{"Submit answers", "Cancel"},
	},
	"claude-question-tabs-back.ansi": {
		kind: ScreenQuestion, question: QuestionTabs, relay: RelayBlockTabs,
		text: "Which fruit?", tabs: []string{"Fruit", "Drink"},
		labels: []string{"Apple", "Banana ✔", claudeFreeTextLabel},
	},
	"claude-question-wrapped-text.ansi": {
		kind: ScreenQuestion, question: QuestionSingle, relay: RelayAllowed,
		text: "Which fruit do you prefer for the long afternoon picnic that we are planning to\n" +
			"hold in the park next week, considering that it should be easy to carry, easy to\n" +
			"share among several people, and not too messy to eat outdoors in warm weather?",
		labels:    []string{"Apple", "Banana", claudeFreeTextLabel},
		relayable: []string{"Apple", "Banana"},
		cursor:    1,
	},
	"claude-question-wrapped-option.ansi": {
		kind: ScreenQuestion, question: QuestionSingle, relay: RelayAllowed,
		text:      "Which plan do you prefer?",
		labels:    []string{wrappedOptionLabel, "Buy snacks", claudeFreeTextLabel},
		relayable: []string{wrappedOptionLabel, "Buy snacks"},
		cursor:    1,
	},
	"claude-question-no-description.ansi": {
		kind: ScreenQuestion, question: QuestionSingle, relay: RelayAllowed,
		text:      "Which fruit do you prefer?",
		labels:    append(append([]string{}, fruitLabels...), claudeFreeTextLabel),
		relayable: fruitLabels,
		cursor:    1,
	},
	"claude-permission-current.ansi": {
		kind: ScreenQuestion, question: QuestionPermission, relay: RelayBlockPermission,
		text: "Bash command\nCreate the empty file /tmp/chief-sample-permission-check\n\n" + strings.Repeat("╌", 86) +
			"\ntouch /tmp/chief-sample-permission-check\n" + strings.Repeat("╌", 86) + "\n\nDo you want to proceed?",
		labels: []string{"Yes", "Yes, and always allow access to /tmp from this project", "Yes, and switch to auto mode · auto mode handles these prompts for you", "No"},
	},
	"claude-permission.ansi": {
		kind: ScreenQuestion, question: QuestionPermission, relay: RelayBlockPermission,
		text: "Bash command\nTip: auto mode handles these prompts for you — choose \"switch to auto mode\" below\n" +
			"Create an empty marker file in /tmp\n" + strings.Repeat("╌", 83) + "\ntouch /tmp/chief-sample-permission-check\n" +
			strings.Repeat("╌", 83) + "\nDo you want to proceed?",
		labels: []string{"Yes", "Yes, and always allow access to /tmp from this project", "Yes, and switch to auto mode · auto mode handles these prompts for you", "No"},
	},
	// A permission prompt whose command wraps onto lines marked "│" and
	// that ends with a warning and a blank line before the proceed line.
	"claude-permission-warning.ansi": {
		kind: ScreenQuestion, question: QuestionPermission, relay: RelayBlockPermission,
		text: "Bash command\nTip: auto mode handles these prompts for you — choose \"switch to auto mode\" below\n" +
			"Read sshd configuration and service status\n" + strings.Repeat("╌", 83) + "\n" +
			"│ echo \"=== sshd_config (non-comment) ===\"; grep -vE '^\\s*(#|$)'\n" +
			"│ /etc/ssh/sshd_config; echo; echo \"=== sshd_config.d ===\"; ls -la\n" +
			"│ /etc/ssh/sshd_config.d/ 2>&1; for f in /etc/ssh/sshd_config.d/*; do [ -f \"$f\" ]\n" +
			"│ && { echo \"--- $f\"; grep -vE '^\\s*(#|$)' \"$f\"; }; done; echo; echo \"=== Remote\n" +
			"│ Login status ===\"; launchctl print-disabled system 2>/dev/null | grep -i ssh;\n" +
			"│ launchctl list 2>/dev/null | grep -i ssh; echo; echo \"=== listening on 22 ===\";\n" +
			"│ netstat -an -p tcp 2>/dev/null | grep -E '\\.22 .*LISTEN'; echo; echo \"=== ssh\n" +
			"│ version ===\"; ssh -V 2>&1\n" + strings.Repeat("╌", 83) + "\n" +
			"Contains brace with quote character (expansion obfuscation)\n\nDo you want to proceed?",
		labels: []string{"Yes", "Yes, and switch to auto mode · auto mode handles these prompts for you", "No"},
	},
	// A permission prompt whose second option's label wraps onto a line
	// indented to the label's column.
	"claude-permission-wrapped.ansi": {
		kind: ScreenQuestion, question: QuestionPermission, relay: RelayBlockPermission,
		text: "Bash command\nTip: auto mode handles these prompts for you — choose \"switch to auto mode\" below\n" +
			"Fetch main, fast-forward, show latest commit and task identification guide\n" + strings.Repeat("╌", 83) + "\n" +
			"│ git fetch origin main 2>&1 | tail -2; git merge --ff-only origin/main 2>&1 |\n" +
			"│ tail -2; git log --oneline -1 --no-show-signature; cat\n" +
			"│ docs/dev/conventions/task_identification.md | head -40\n" + strings.Repeat("╌", 83) + "\n" +
			"This command requires approval\n\nDo you want to proceed?",
		labels: []string{
			"Yes", "Yes, and don't ask again for git merge and git log commands in /Users/user/.herdr/worktrees/yt2column/chief-poc",
			"Yes, and switch to auto mode · auto mode handles these prompts for you", "No",
		},
	},
	"claude-merge-question.ansi": {
		kind: ScreenQuestion, question: QuestionSingle, relay: RelayAllowed, merge: true,
		text:      mergeText,
		labels:    append(append([]string{}, mergeLabels...), claudeFreeTextLabel),
		relayable: mergeLabels,
		cursor:    1,
	},
}

var openCodeScreenWants = map[string]wantScreen{
	"opencode-done.ansi":      {kind: ScreenPrompt, inputEmpty: true, model: sampleModel, effort: "high", background: BackgroundRunsNone},
	"opencode-after-new.ansi": {kind: ScreenPrompt, inputEmpty: true, model: sampleModel, effort: "high", newSession: true},
	// OpenCode v2.4.3 draws the placeholder in gray 128, the same shape as
	// the v2.2.6 sample above with gray 138.
	"opencode-after-new-v2.4.3.ansi": {kind: ScreenPrompt, inputEmpty: true, model: sampleModel, effort: "high", newSession: true, background: BackgroundRunsUnreadable},
	// A model with no reasoning effort: one separator on the status line.
	"opencode-model-no-effort.ansi": {kind: ScreenPrompt, inputEmpty: true, model: "DeepSeek V4 Pro OpenCode Go", effort: "", newSession: true},
	"opencode-input-left.ansi":      {kind: ScreenPrompt, inputLeft: "unsent draft text", model: sampleModel, effort: "high", background: BackgroundRunsNone},
	"opencode-runpr-report.txt":     {kind: ScreenPrompt, inputEmpty: true, model: sampleModel, effort: "high", background: BackgroundRunsNone},
	// A shell the agent ran in the background, still running after the
	// agent ended its response, and the same pane after the shell ended
	// (OpenCode v2.4.3, whose status line has no reasoning effort).
	"opencode-background-shell.ansi":       {kind: ScreenPrompt, inputEmpty: true, model: sampleModel, background: BackgroundRunsLeft},
	"opencode-background-ended.ansi":       {kind: ScreenPrompt, inputEmpty: true, model: sampleModel, background: BackgroundRunsNone},
	"opencode-question-single.ansi":        openCodeFruitSingle,
	"opencode-question-single-cursor.ansi": withCursor(openCodeFruitSingle, 3),
	"opencode-question-multi.ansi": {
		kind: ScreenQuestion, question: QuestionMulti, relay: RelayBlockMulti,
		text: "Which colors do you like?", tabs: []string{"Color preferences"},
		labels: []string{"Red", "Green", "Blue", "Type your own answer"},
	},
	"opencode-question-tabs.ansi": {
		kind: ScreenQuestion, question: QuestionTabs, relay: RelayBlockTabs,
		text: "Which fruit?", tabs: []string{"Fruit", "Drink"},
		labels: []string{"Apple", "Banana", "Type your own answer"},
	},
	"opencode-question-tabs-second.ansi": {
		kind: ScreenQuestion, question: QuestionTabs, relay: RelayBlockTabs,
		text: "Which drink?", tabs: []string{"Fruit", "Drink"},
		labels: []string{"Tea", "Juice", "Water", "Type your own answer"},
	},
	"opencode-question-tabs-review.ansi": {
		kind: ScreenQuestion, question: QuestionTabs, relay: RelayBlockTabs,
		text: "Fruit: Banana\nDrink: Water", tabs: []string{"Fruit", "Drink"},
	},
	"opencode-merge-question.ansi": {
		kind: ScreenQuestion, question: QuestionSingle, relay: RelayAllowed, merge: true,
		text:      mergeText,
		labels:    append(append([]string{}, mergeLabels...), "Type your own answer"),
		relayable: mergeLabels,
		cursor:    1,
	},
}

// wrappedOptionLabel is the first line of the wrapped option name in
// claude-question-wrapped-option.ansi; the rest of the name reads as its
// description.
const wrappedOptionLabel = "Bring a large basket of assorted seasonal fruit that everyone attending the"

// withCursor returns want with the selection on option n.
func withCursor(want wantScreen, n int) wantScreen {
	want.cursor = n
	return want
}

func TestParseScreenSamples(t *testing.T) {
	t.Parallel()
	readers := []struct {
		name         string
		parse, other func(string) Screen
		samples      map[string]wantScreen
	}{
		{"claude", parseClaudeScreen, parseOpenCodeScreen, claudeScreenWants},
		{"opencode", parseOpenCodeScreen, parseClaudeScreen, openCodeScreenWants},
	}
	for _, r := range readers {
		for name, want := range r.samples {
			t.Run(r.name+"/"+name, func(t *testing.T) {
				raw := readScreenSample(t, name)
				checkScreen(t, r.parse(raw), want)
				// The other agent's reader must not read this agent's screen.
				if got := r.other(raw); got.Kind != ScreenUnmatched {
					t.Errorf("the other reader read %s as kind %v", name, got.Kind)
				}
			})
		}
	}
}

// TestPickerQuestionRelayable reads the reviewer picker question of
// runpr.md step 4 in both parsers. The question starts with "PR #<number>"
// like the merge question, so it must not set Merge; relayability is the
// single-select reading the picker also needs. The shape and relay
// assertions repeat TestParseScreenSamples, whose samples have no
// picker-shaped row.
func TestPickerQuestionRelayable(t *testing.T) {
	const text = "PR #123 の PR レビューをどのレビュアーに依頼しますか"
	pickerLabels := []string{"CodeRabbit", "Sourcery AI", "マージの質問に戻る"}

	claudeWant := claudeFruitSingle
	claudeWant.text = text
	claudeWant.labels = append(append([]string{}, pickerLabels...), claudeFreeTextLabel)
	claudeWant.relayable = pickerLabels

	openCodeWant := openCodeFruitSingle
	openCodeWant.text = text
	openCodeWant.labels = append(append([]string{}, pickerLabels...), "Type your own answer")
	openCodeWant.relayable = pickerLabels

	cases := []struct {
		name   string
		sample string
		plain  bool
		parse  func(string) Screen
		want   wantScreen
	}{
		{"claude", "claude-question-single.ansi", true, parseClaudeScreen, claudeWant},
		{"opencode", "opencode-question-single.ansi", false, parseOpenCodeScreen, openCodeWant},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			edited := readScreenSample(t, tc.sample)
			if tc.plain {
				edited = sgrSequence.ReplaceAllString(edited, "")
			}
			for _, e := range [][2]string{
				{"Which fruit do you prefer?", text},
				{"Apple", "CodeRabbit"},
				{"Banana", "Sourcery AI"},
				{"Cherry", "マージの質問に戻る"},
			} {
				if !strings.Contains(edited, e[0]) {
					t.Fatalf("the sample does not hold %q", e[0])
				}
				edited = strings.ReplaceAll(edited, e[0], e[1])
			}
			checkScreen(t, tc.parse(edited), tc.want)
		})
	}
}

func checkScreen(t *testing.T, got Screen, want wantScreen) {
	t.Helper()
	if got.Kind != want.kind {
		t.Fatalf("Kind = %v, want %v", got.Kind, want.kind)
	}
	if want.kind == ScreenPrompt {
		if got.Question != nil {
			t.Errorf("a prompt screen carries a question")
		}
		if got.Input != (InputLine{Empty: want.inputEmpty, Left: want.inputLeft}) {
			t.Errorf("Input = %+v, want empty %v left %q", got.Input, want.inputEmpty, want.inputLeft)
		}
		if got.OpenCodeModel != want.model || got.OpenCodeEffort != want.effort || got.NewSession != want.newSession {
			t.Errorf("model %q effort %q new session %v, want %q %q %v", got.OpenCodeModel, got.OpenCodeEffort, got.NewSession, want.model, want.effort, want.newSession)
		}
		if got.OpenCodeBackground != want.background {
			t.Errorf("OpenCodeBackground = %v, want %v", got.OpenCodeBackground, want.background)
		}
		return
	}
	q := got.Question
	if q == nil {
		t.Fatal("question screen without a question")
	}
	if q.Kind != want.question || q.Relay != want.relay || q.Merge != want.merge {
		t.Errorf("kind %v relay %v merge %v, want %v %v %v", q.Kind, q.Relay, q.Merge, want.question, want.relay, want.merge)
	}
	if q.Text != want.text {
		t.Errorf("Text = %q, want %q", q.Text, want.text)
	}
	if !reflect.DeepEqual(q.Tabs, want.tabs) {
		t.Errorf("Tabs = %q, want %q", q.Tabs, want.tabs)
	}
	if q.Cursor != want.cursor {
		t.Errorf("Cursor = %d, want %d", q.Cursor, want.cursor)
	}
	var labels, relayable []string
	for i, o := range q.Options {
		if o.Number != i+1 {
			t.Errorf("option %d has number %d", i+1, o.Number)
		}
		labels = append(labels, o.Label)
		if o.Relayable {
			relayable = append(relayable, o.Label)
		}
	}
	if !reflect.DeepEqual(labels, want.labels) {
		t.Errorf("labels = %q, want %q", labels, want.labels)
	}
	if !reflect.DeepEqual(relayable, want.relayable) {
		t.Errorf("relayable = %q, want %q", relayable, want.relayable)
	}
}

// TestOpenCodeCursorNeedsOneMark recolors the option numbers of an OpenCode
// question so that two options, or none, are drawn in the selection's color:
// the question still reads, with no cursor.
func TestOpenCodeCursorNeedsOneMark(t *testing.T) {
	t.Parallel()
	const (
		gray   = "\x1b[38;2;138;138;138m\x1b[48;2;250;250;250m"
		accent = "\x1b[38;2;59;125;216m\x1b[48;2;250;250;250m"
	)
	base := readScreenSample(t, "opencode-question-single.ansi")
	if q := parseOpenCodeScreen(base).Question; q == nil || q.Cursor != 1 {
		t.Fatalf("the sample reads as %+v, want the cursor on 1", q)
	}
	for name, tc := range map[string]struct {
		old, new string
		want     int
	}{
		"two marked":             {gray + "2.", accent + "2.", 0},
		"none marked":            {accent + "1.", gray + "1.", 0},
		"128 is not a mark":      {gray + "2.", "\x1b[38;2;128;128;128m\x1b[48;2;250;250;250m2.", 1},
		"another gray is a mark": {gray + "2.", "\x1b[38;2;127;127;127m\x1b[48;2;250;250;250m2.", 0},
	} {
		t.Run(name, func(t *testing.T) {
			if strings.Count(base, tc.old) != 1 {
				t.Fatalf("the sample does not hold %q once", tc.old)
			}
			got := parseOpenCodeScreen(strings.Replace(base, tc.old, tc.new, 1))
			if got.Question == nil || got.Question.Kind != QuestionSingle || got.Question.Cursor != tc.want {
				t.Errorf("question = %+v, want a single-select question with the cursor %d", got.Question, tc.want)
			}
		})
	}
}

// TestOpenCodeCursorSkipsQuestionText makes an OpenCode question's text
// read like its first option, drawn in a color that is not a placeholder
// color: the cursor is still read from the options alone.
func TestOpenCodeCursorSkipsQuestionText(t *testing.T) {
	t.Parallel()
	const old = "\x1b[38;2;26;26;26m\x1b[48;2;250;250;250mWhich fruit do you prefer?"
	base := readScreenSample(t, "opencode-question-single-cursor.ansi")
	if strings.Count(base, old) != 1 {
		t.Fatalf("the sample does not hold %q once", old)
	}
	edited := strings.Replace(base, old, "\x1b[38;2;26;26;26m\x1b[48;2;250;250;250m1. Apple"+strings.Repeat(" ", 18), 1)
	got := parseOpenCodeScreen(edited)
	if got.Question == nil || got.Question.Text != "1. Apple" || got.Question.Cursor != 3 {
		t.Errorf("question = %+v, want the text 1. Apple and the cursor on 3", got.Question)
	}
}

// TestClaudeCursorOnFreeText moves Claude Code's cursor mark from option 1 to
// the free-text option: a number a relay sends might then be typed as the
// answer, so the screen matches no shape.
func TestClaudeCursorOnFreeText(t *testing.T) {
	t.Parallel()
	base := plainSample(t, "claude-question-single.ansi")
	if q := parseClaudeScreen(base).Question; q == nil || q.Cursor != 1 {
		t.Fatalf("the plain sample reads as %+v, want the cursor on 1", q)
	}
	edits := [][2]string{{"❯ 1. Apple", "  1. Apple"}, {"    4. Type something else", "  ❯ 4. Type something else"}}
	for _, e := range edits {
		if strings.Count(base, e[0]) != 1 {
			t.Fatalf("the sample does not hold %q once", e[0])
		}
		base = strings.Replace(base, e[0], e[1], 1)
	}
	if got := parseClaudeScreen(base); got.Kind != ScreenUnmatched {
		t.Errorf("read as kind %v, question %+v", got.Kind, got.Question)
	}
}

func TestParseScreenOptionDescriptions(t *testing.T) {
	t.Parallel()
	fruitDesc := []string{"A red fruit", "A yellow fruit", "A small red fruit", ""}
	for _, c := range []struct {
		name  string
		parse func(string) Screen
		want  []string
	}{
		{"claude-question-single.ansi", parseClaudeScreen, fruitDesc},
		{"opencode-question-single.ansi", parseOpenCodeScreen, fruitDesc},
		// The rest of a wrapped name reads as the option's description.
		{"claude-question-wrapped-option.ansi", parseClaudeScreen, []string{
			"picnic can share together while sitting on the grass in the afternoon sun\n" +
				"This choice needs a sturdy basket, a few knives, several napkins, and\n" +
				"somebody who is willing to carry all of it from the station to the far side\n" +
				"of the park and back again",
			"Simple", "",
		}},
		{"claude-question-no-description.ansi", parseClaudeScreen, []string{"", "", "", ""}},
	} {
		got := c.parse(readScreenSample(t, c.name))
		if got.Question == nil {
			t.Fatalf("%s: no question", c.name)
		}
		var desc []string
		for _, o := range got.Question.Options {
			desc = append(desc, o.Description)
		}
		if !reflect.DeepEqual(desc, c.want) {
			t.Errorf("%s: descriptions = %q, want %q", c.name, desc, c.want)
		}
	}
}

// TestParseScreenRejectsNonMatching breaks one part of a sample at a time.
// Each base case is first checked to match, so a broken variant that does
// not match fails for the part the case changed.
func TestParseScreenRejectsNonMatching(t *testing.T) {
	t.Parallel()
	type mutation struct {
		name     string
		parse    func(string) Screen
		base     string
		old, new string
	}
	const cq, oq = "claude-question-single.ansi", "opencode-question-single.ansi"
	const wt, mq, tq = "claude-question-wrapped-text.ansi", "claude-question-multi.ansi", "claude-question-tabs.ansi"
	const rv = "claude-question-tabs-review.ansi"
	cases := []mutation{
		{"claude option number gap", parseClaudeScreen, cq, "    2. Banana", "    3. Banana"},
		{"claude two cursors", parseClaudeScreen, cq, "    2. Banana", "  ❯ 2. Banana"},
		{"claude no cursor", parseClaudeScreen, cq, "❯ 1. Apple", "  1. Apple"},
		{"claude no free-text option", parseClaudeScreen, cq, "4. Type something else", "4. Durian"},
		{"claude description under the free-text option", parseClaudeScreen, cq, "Type something else\r\n", "Type something else\r\n       more\r\n"},
		{"claude unknown line in options", parseClaudeScreen, cq, "       A yellow fruit", "      A yellow fruit"},
		{"claude no question text", parseClaudeScreen, cq, "  Which fruit do you prefer?\r\n", ""},
		{"claude no header", parseClaudeScreen, cq, "  Ask · Fruit", "  Fruit"},
		{"claude no blank line under the header", parseClaudeScreen, cq, "  Ask · Fruit\r\n\r\n", "  Ask · Fruit\r\n  extra\r\n"},
		{"claude no blank line above the footer", parseClaudeScreen, cq, "\r\n\r\n  ↑/↓", "\r\n  extra\r\n  ↑/↓"},
		{"claude unknown footer", parseClaudeScreen, cq, "esc to cancel", "esc to quit"},
		{"claude bar before a one-line question", parseClaudeScreen, cq, "  Which fruit", "  │ Which fruit"},
		{"claude two question lines without a bar", parseClaudeScreen, cq, "  Which fruit do you prefer?", "  Which fruit\r\n  do you prefer?"},
		{"claude one line of a wrapped question without its bar", parseClaudeScreen, wt, "  │ hold in", "  hold in"},
		{"claude multi-select with a tab header", parseClaudeScreen, mq, "  Ask · Colors", "  Ask  Colors   Fruit   Submit"},
		{"claude multi-select without submit", parseClaudeScreen, mq, "       Submit", "       Send"},
		{"claude tabbed question with a single header", parseClaudeScreen, tq, "  Ask  Fruit   Drink   Submit", "  Ask · Fruit"},
		{"claude tabbed question with one tab", parseClaudeScreen, tq, "  Ask  Fruit   Drink   Submit", "  Ask  Fruit   Submit"},
		{"claude tab bar without submit", parseClaudeScreen, tq, "   Submit", "   Send"},
		{"claude review without cancel", parseClaudeScreen, rv, "2. Cancel", "2. Stop"},
		{"claude review without submit", parseClaudeScreen, rv, "1. Submit answers", "1. Send answers"},
		{"claude review without a cursor", parseClaudeScreen, rv, "❯ 1. Submit", "  1. Submit"},
		{"claude review with two cursors", parseClaudeScreen, rv, "    2. Cancel", "  ❯ 2. Cancel"},
		{"claude review number gap", parseClaudeScreen, rv, "2. Cancel", "3. Cancel"},
		{"claude review with a third option", parseClaudeScreen, rv, "2. Cancel", "2. Cancel\r\n    3. More"},
		{"claude review with a barred answer", parseClaudeScreen, rv, "  Fruit:", "  │ Fruit:"},
		{"claude question text without its indent", parseClaudeScreen, cq, "  Which fruit", "Which fruit"},
		{"claude multi-select option without a box", parseClaudeScreen, mq, "2. [ ] Green", "2. Green"},
		{"claude over-indented description", parseClaudeScreen, cq, "       A yellow fruit", "        A yellow fruit"},
		{"claude option after the free-text option", parseClaudeScreen, cq, "4. Type something else", "4. Type something else\r\n    5. Type something else"},
		{"claude tab name with a stray space", parseClaudeScreen, tq, "Fruit   Drink", "Fruit    Drink"},
		{"claude tab with an empty name", parseClaudeScreen, tq, "Fruit   Drink", "Fruit      Drink"},
		{"claude permission without proceed line", parseClaudeScreen, "claude-permission.ansi", " Do you want to proceed?", " Proceed?"},
		{"claude permission with an unindented warning", parseClaudeScreen, "claude-permission-warning.ansi", " Contains brace", "Contains brace"},
		{"claude permission with a wrapped label left of its column", parseClaudeScreen, "claude-permission-wrapped.ansi", "      /Users/user", "     /Users/user"},
		{"claude permission with a wrapped label right of its column", parseClaudeScreen, "claude-permission-wrapped.ansi", "      /Users/user", "       /Users/user"},
		{"claude prompt with a line after the status line", parseClaudeScreen, "claude-idle.ansi", "auto mode on", "auto mode on\nunexpected"},
		{"opencode option number gap", parseOpenCodeScreen, oq, "2. Banana", "3. Banana"},
		{"opencode no free-text option", parseOpenCodeScreen, oq, "4. Type your own answer", "4. Durian"},
		{"opencode no questions title", parseOpenCodeScreen, oq, "┃  Questions", "┃  Question"},
		{"opencode unknown footer", parseOpenCodeScreen, oq, "esc dismiss", "esc close"},
		{"opencode description indent", parseOpenCodeScreen, oq, "     A yellow fruit", "      A yellow fruit"},
		{"opencode tab bar on single footer", parseOpenCodeScreen, oq, "┃  Which fruit do you prefer?", "┃  Fruit  Submit\n  ┃\n  ┃  Which fruit do you prefer?"},
		{"opencode prompt without bottom edge", parseOpenCodeScreen, "opencode-done.ansi", "╹▀▀▀▀", "x▀▀▀▀"},
		{"opencode status line without model", parseOpenCodeScreen, "opencode-done.ansi", "Build · DeepSeek V4.1 Flash 1017 OpenCode Go · high", "Build"},
		{"opencode status line with an empty model", parseOpenCodeScreen, "opencode-model-no-effort.ansi", "Build · DeepSeek V4 Pro OpenCode Go", "Build · · high"},
		{"opencode status line without agent", parseOpenCodeScreen, "opencode-model-no-effort.ansi", "Build · DeepSeek V4 Pro OpenCode Go", " · DeepSeek V4 Pro OpenCode Go"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base := plainSample(t, c.base)
			if !strings.Contains(base, c.old) {
				t.Fatalf("the sample does not hold %q", c.old)
			}
			if got := c.parse(base); got.Kind == ScreenUnmatched {
				t.Fatalf("the unbroken sample does not match")
			}
			broken := strings.Replace(base, c.old, c.new, 1)
			if got := c.parse(broken); got.Kind != ScreenUnmatched {
				t.Errorf("broken screen read as kind %v", got.Kind)
			}
		})
	}

	// The question screens of Claude Code 2.1.322 stay unread as a whole; more
	// than one check rejects each, so these test no single check.
	rule := strings.Repeat("─", 80)
	old := map[string][]string{
		"2.1.322 single": {
			rule, " ☐ Fruit", "Which fruit?", "❯ 1. Apple", "     Red", "  2. Type something.", rule,
			"  3. Chat about this", "", "Enter to select · ↑/↓ to navigate · Esc to cancel",
		},
		"2.1.322 multi-select": {
			rule, "←  ☐ Colors  ✔ Submit  →", "Which colors?", "❯ 1. [ ] Red", "         Warm",
			"  2. [ ] Type something", "     Submit", rule, "  3. Chat about this", "", "Enter to select · ↑/↓ to navigate · Esc to cancel",
		},
		"2.1.322 tabbed": {
			rule, "←  ☐ Fruit  ☐ Drink  ✔ Submit  →", "Which fruit?", "❯ 1. Apple", "     Red", "  2. Type something.",
			rule, "  3. Chat about this", "", "Enter to select · Tab/Arrow keys to navigate · Esc to cancel",
		},
		"2.1.322 review": {
			rule, "←  ☒ Fruit  ☒ Drink  ✔ Submit  →", "Review your answers", "Ready to submit your answers?", "",
			"❯ 1. Submit answers", "  2. Cancel",
		},
	}
	for name, lines := range old {
		t.Run(name, func(t *testing.T) {
			if got := parseClaudeScreen(strings.Join(lines, "\r\n")); got.Kind != ScreenUnmatched {
				t.Errorf("read as kind %v", got.Kind)
			}
		})
	}

	raw := map[string]string{
		"foreign escape sequence": strings.Replace(readScreenSample(t, cq), "Which fruit", "\x1b[2JWhich fruit", 1),
		"over the line cap":       strings.Repeat("x\r\n", screenMaxLines) + readScreenSample(t, cq),
		"over the byte cap":       strings.Repeat(strings.Repeat("x", 1024)+"\r\n", screenMaxBytes/1024) + readScreenSample(t, cq),
	}
	for name, screen := range raw {
		t.Run(name, func(t *testing.T) {
			if got := parseClaudeScreen(screen); got.Kind != ScreenUnmatched {
				t.Errorf("read as kind %v", got.Kind)
			}
		})
	}
}

// TestInputPlaceholderNeedsItsStyle checks that placeholder text counts as
// empty only in the style and form the agent draws it: the same text in
// another style or gray, a line mixing the set's grays, or text outside the
// placeholder form is unsent input.
func TestInputPlaceholderNeedsItsStyle(t *testing.T) {
	t.Parallel()
	claude := readScreenSample(t, "claude-idle.ansi")
	if got := parseClaudeScreen(claude); !got.Input.Empty {
		t.Fatalf("the sample's placeholder is not read as empty: %+v", got.Input)
	}
	if got := parseClaudeScreen(strings.Replace(claude, "\x1b[2m", "", 1)); got.Input.Empty || got.Input.Left == "" {
		t.Errorf("an undimmed placeholder was read as empty: %+v", got.Input)
	}
	openCode := readScreenSample(t, "opencode-after-new.ansi")
	v243 := readScreenSample(t, "opencode-after-new-v2.4.3.ansi")
	for name, c := range map[string]struct {
		base, old, replacement string
		empty                  bool
	}{
		"v2.2.6 placeholder":                    {base: openCode, empty: true},
		"v2.4.3 placeholder":                    {base: v243, empty: true},
		"v2.2.6 placeholder in the typed color": {base: openCode, old: "\x1b[38;2;138;138;138m\x1b[48;2;245;245;245mAsk", replacement: "\x1b[38;2;26;26;26m\x1b[48;2;245;245;245mAsk"},
		"v2.2.6 placeholder in another gray":    {base: openCode, old: "\x1b[38;2;138;138;138m\x1b[48;2;245;245;245mAsk", replacement: "\x1b[38;2;127;127;127m\x1b[48;2;245;245;245mAsk"},
		"v2.4.3 placeholder in the typed color": {base: v243, old: "\x1b[38;2;128;128;128m\x1b[48;2;238;238;238mAsk", replacement: "\x1b[38;2;26;26;26m\x1b[48;2;238;238;238mAsk"},
		"v2.4.3 placeholder mixed with 138":     {base: v243, old: "\x1b[38;2;128;128;128m\x1b[48;2;238;238;238mAsk", replacement: "\x1b[38;2;138;138;138m\x1b[48;2;238;238;238mAsk\x1b[0m\x1b[38;2;128;128;128m\x1b[48;2;238;238;238m"},
		"v2.4.3 placeholder not in the form":    {base: v243, old: `Ask anything… "Fix a TODO in the codebase"`, replacement: "Ask anything… rm -rf and push"},
	} {
		t.Run(name, func(t *testing.T) {
			screen := c.base
			if c.old != "" {
				if strings.Count(screen, c.old) != 1 {
					t.Fatalf("the sample does not hold %q once", c.old)
				}
				screen = strings.Replace(screen, c.old, c.replacement, 1)
			}
			if got := parseOpenCodeScreen(screen); got.Kind != ScreenPrompt || got.Input.Empty != c.empty {
				t.Errorf("read as kind %v input %+v, want empty %v", got.Kind, got.Input, c.empty)
			}
		})
	}
}

func TestOpenCodeNewSessionNeedsOnlyTheLogo(t *testing.T) {
	t.Parallel()
	screen := plainSample(t, "opencode-after-new.ansi")
	if !parseOpenCodeScreen(screen).NewSession {
		t.Fatal("the sample is not read as a new session")
	}
	withLine := strings.Replace(screen, "/update to install", "Earlier reply\n/update to install", 1)
	if got := parseOpenCodeScreen(withLine); got.Kind != ScreenPrompt || got.NewSession {
		t.Errorf("a screen with a conversation line read as kind %v new session %v", got.Kind, got.NewSession)
	}
	// Drop the last logo line and the update notice, so only blank lines
	// and part of the logo are left above the box.
	partLogo := strings.Replace(screen, "▀▀▀▀ █▀▀▀ ▀▀▀▀ ▀▀▀▀ ▀▀▀▀ ▀▀▀▀ ▀▀▀▀ ▀▀▀▀", "", 1)
	partLogo = regexp.MustCompile(`/update to install v[0-9.]+`).ReplaceAllString(partLogo, "")
	if !strings.Contains(screen, "/update to install v") || strings.Count(partLogo, "▀▀▀▀ █▀▀▀") != 0 {
		t.Fatal("the sample does not hold the last logo line and the update notice")
	}
	if got := parseOpenCodeScreen(partLogo); got.Kind != ScreenPrompt || got.NewSession {
		t.Errorf("a screen with part of the logo read as kind %v new session %v", got.Kind, got.NewSession)
	}
}

func TestReadRunprNext(t *testing.T) {
	t.Parallel()
	report := plainSample(t, "opencode-runpr-report.txt")
	if got := readRunprNext(report); got != (RunprNext{Kind: NextNone}) {
		t.Errorf("report sample: %+v, want none", got)
	}
	merge := plainSample(t, "claude-merge-question.ansi")
	if got := readRunprNext(merge); got != (RunprNext{Kind: NextCommand, Command: NextCommandMkarch, Task: taskID(t, "0123")}) {
		t.Errorf("merge question sample: %+v", got)
	}
	cases := map[string]struct {
		text string
		want RunprNext
	}{
		"no NEXT line":              {"done\n", RunprNext{Kind: NextAbsent}},
		"runplan in quotes":         {"- NEXT: `/runplan 0088`（要件 opus → Opus）", RunprNext{Kind: NextCommand, Command: NextCommandRunplan, Task: taskID(t, "0088")}},
		"mkplan":                    {"NEXT: /mkplan 0007", RunprNext{Kind: NextCommand, Command: NextCommandMkplan, Task: taskID(t, "0007")}},
		"agreeing lines":            {"NEXT: /mkplan 0007\n  - NEXT: `/mkplan 0007`（次）", RunprNext{Kind: NextCommand, Command: NextCommandMkplan, Task: taskID(t, "0007")}},
		"none with more text":       {"NEXT: なしではなく /runplan 0088", RunprNext{}},
		"task with a suffix":        {"NEXT: /runplan 0088abc", RunprNext{}},
		"unpaired backquote":        {"NEXT: `/runplan 0088", RunprNext{}},
		"disagreeing lines":         {"NEXT: /mkplan 0007\nNEXT: なし", RunprNext{}},
		"unknown command":           {"NEXT: /runpr 0012", RunprNext{}},
		"none alone":                {"NEXT: なし", RunprNext{Kind: NextNone}},
		"three-digit task":          {"NEXT: /runplan 088", RunprNext{}},
		"free text value":           {"NEXT: see above", RunprNext{}},
		"NEXT inside a line":        {"the NEXT: /mkplan 0007 line", RunprNext{Kind: NextAbsent}},
		"empty NEXT alone":          {"NEXT:", RunprNext{}},
		"empty NEXT after a value":  {"NEXT: /runplan 0088\nNEXT:", RunprNext{}},
		"empty NEXT before a value": {"NEXT:\nNEXT: /runplan 0088", RunprNext{}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := readRunprNext(c.text); got != c.want {
				t.Errorf("readRunprNext(%q) = %+v, want %+v", c.text, got, c.want)
			}
		})
	}
}

// TestInputEmptyNeedsThePlaceholderForm checks that styled text counts as an
// empty input only in the placeholder's whole form, on one line.
func TestInputEmptyNeedsThePlaceholderForm(t *testing.T) {
	t.Parallel()
	claude := readScreenSample(t, "claude-idle.ansi")
	const placeholder = `Try "refactor launch.ts"`
	if !strings.Contains(claude, placeholder) {
		t.Fatal("the sample does not hold the placeholder")
	}
	openCode := readScreenSample(t, "opencode-after-new.ansi")
	const ocPlaceholder = `Ask anything… "What is the tech stack of this project?"`
	if !strings.Contains(openCode, ocPlaceholder) {
		t.Fatal("the sample does not hold the placeholder")
	}
	cases := map[string]struct {
		parse  func(string) Screen
		screen string
	}{
		"claude dim text that is not the placeholder": {parseClaudeScreen, strings.Replace(claude, placeholder, "unsent", 1)},
		"claude dim placeholder with more text":       {parseClaudeScreen, strings.Replace(claude, placeholder, placeholder+" and more", 1)},
		"opencode gray text after the prefix":         {parseOpenCodeScreen, strings.Replace(openCode, ocPlaceholder, "Ask anything… rm -rf and push", 1)},
		// The dim state carries to the next line, so the typed line is dim too.
		"claude placeholder with a second line":        {parseClaudeScreen, strings.Replace(claude, placeholder, placeholder+"\r\n  typed text", 1)},
		"claude two-line text in the placeholder form": {parseClaudeScreen, strings.Replace(claude, placeholder, `Try "refactor`+"\r\n  "+`more"`, 1)},
		"opencode placeholder with a second line":      {parseOpenCodeScreen, strings.Replace(openCode, ocPlaceholder, ocPlaceholder+"\r\n    ┃  typed text", 1)},
		"claude full-width space":                      {parseClaudeScreen, strings.Replace(claude, "\x1b[2m"+placeholder, "\u3000", 1)},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := c.parse(c.screen)
			if got.Kind != ScreenPrompt || got.Input.Empty || got.Input.Left == "" {
				t.Errorf("read as kind %v input %+v, want unsent text", got.Kind, got.Input)
			}
		})
	}
}

// TestQuestionShapesNotSampled checks two shapes the samples did not show: an
// option numbered 10 or more, and a merge question wrapped across lines.
func TestQuestionShapesNotSampled(t *testing.T) {
	t.Parallel()
	// Drop the padding blanks so whole lines can be replaced.
	single := regexp.MustCompile(` +\r\n`).ReplaceAllString(plainSample(t, "opencode-question-single.ansi"), "\r\n")
	const freeTextLine = "  ┃  4. Type your own answer\r\n"
	head, rest, ok1 := strings.Cut(single, "  ┃  1. Apple")
	_, tail, ok2 := strings.Cut(rest, freeTextLine)
	if !ok1 || !ok2 {
		t.Fatal("the sample does not hold its options")
	}
	// withOptions replaces the sample's options by n options and the
	// free-text option numbered n+1.
	withOptions := func(n int) string {
		var options strings.Builder
		for k := 1; k <= n; k++ {
			fmt.Fprintf(&options, "  ┃  %d. Option %d\r\n", k, k)
		}
		fmt.Fprintf(&options, "  ┃  %d. Type your own answer\r\n", n+1)
		return head + options.String() + tail
	}
	if got := parseOpenCodeScreen(withOptions(8)); got.Kind != ScreenQuestion {
		t.Fatalf("options numbered up to 9 read as kind %v", got.Kind)
	}
	if got := parseOpenCodeScreen(withOptions(9)); got.Kind != ScreenUnmatched {
		t.Errorf("an option numbered 10 read as kind %v", got.Kind)
	}

	claude := plainSample(t, "claude-question-single.ansi")
	claudeHead, claudeRest, ok1 := strings.Cut(claude, "  ❯ 1. Apple")
	_, claudeTail, ok2 := strings.Cut(claudeRest, "4. Type something else")
	if !ok1 || !ok2 {
		t.Fatal("the sample does not hold its options")
	}
	claudeWith := func(n int) string {
		var options strings.Builder
		for k := 1; k <= n; k++ {
			mark := "  "
			if k == 1 {
				mark = "❯ "
			}
			fmt.Fprintf(&options, "  %s%d. Option %d\r\n", mark, k, k)
		}
		fmt.Fprintf(&options, "    %d. Type something else", n+1)
		return claudeHead + options.String() + claudeTail
	}
	if got := parseClaudeScreen(claudeWith(8)); got.Kind != ScreenQuestion {
		t.Fatalf("options numbered up to 9 read as kind %v", got.Kind)
	}
	if got := parseClaudeScreen(claudeWith(9)); got.Kind != ScreenUnmatched {
		t.Errorf("an option numbered 10 read as kind %v", got.Kind)
	}

	onlyFreeText := claudeHead + "  ❯ 1. Apple\r\n    2. Type something else" + claudeTail
	if got := parseClaudeScreen(onlyFreeText); got.Kind != ScreenQuestion {
		t.Fatalf("one option and the free-text option read as kind %v", got.Kind)
	}

	merge := plainSample(t, "claude-merge-question.ansi")
	if got := parseClaudeScreen(merge); got.Question == nil || !got.Question.Merge {
		t.Fatal("the sample does not hold the merge question")
	}
	// The question line, which the echoed prompt above it also holds.
	line := "  " + mergeText
	if strings.Count(merge, "\r\n"+line+"\r\n") != 1 {
		t.Fatalf("the sample does not hold the line %q once", line)
	}
	head, tail, ok := strings.Cut(mergeText, "要約と詳細")
	if !ok {
		t.Fatal("the merge question does not hold the text to wrap at")
	}
	for name, lines := range map[string]string{
		// Wrapped inside a word, and at a blank, which the terminal drops.
		"inside a word":         "  │ " + head + "要約と詳細\r\n  │ " + tail,
		"at a blank":            "  │ " + strings.Replace(mergeText, "（第 1 回", "（第\r\n  │ 1 回", 1),
		"followed by more text": "  │ " + mergeText + "\r\n  │ 補足の説明",
		"wrapped and followed":  "  │ " + head + "要約と\r\n  │ 詳細" + tail + "\r\n  │ 補足の説明",
		// Only the check of a one-line question can reject this one.
		"spaced differently": "  " + strings.Replace(mergeText, "PR #", "PR  #", 1),
	} {
		t.Run(name, func(t *testing.T) {
			wrapped := strings.Replace(merge, "\r\n"+line+"\r\n", "\r\n"+lines+"\r\n", 1)
			if got := parseClaudeScreen(wrapped); got.Kind != ScreenUnmatched {
				t.Errorf("read as kind %v", got.Kind)
			}
		})
	}
}

func TestParseANSIScreenBounds(t *testing.T) {
	t.Parallel()
	atCap := strings.Repeat("x\r\n", screenMaxLines)
	if _, err := parseANSIScreen(atCap); err != nil {
		t.Errorf("a screen of %d lines: %v", screenMaxLines, err)
	}
	if _, err := parseANSIScreen(atCap + "x"); !errors.Is(err, errScreenTooLarge) {
		t.Errorf("a screen of %d lines: %v, want errScreenTooLarge", screenMaxLines+1, err)
	}
	cases := map[string]struct {
		screen string
		target error
	}{
		"DEL":                 {"a\x7fb", errScreenEscape},
		"invalid UTF-8":       {"a\xffb", errScreenEncoding},
		"foreign escape":      {"\x1b[2Jx", errScreenEscape},
		"unknown SGR":         {"\x1b[58;5;1mx", errScreenSGR},
		"text over byte cap":  {strings.Repeat("x", screenMaxBytes), errScreenTooLarge},
		"C1 control":          {"a\u009bb", errScreenEscape},
		"color out of range":  {"\x1b[38;2;256;0;0mx", errScreenSGR},
		"short indexed color": {"\x1b[38;5mx", errScreenSGR},
		"unknown color mode":  {"\x1b[48;3;1mx", errScreenSGR},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseANSIScreen(c.screen); !errors.Is(err, c.target) {
				t.Errorf("error = %v, want %v", err, c.target)
			}
		})
	}
	// The byte cap counts text: one line of screenMaxBytes-1 bytes and its
	// line end is at the cap, and SGR sequences beyond the cap do not count.
	if _, err := parseANSIScreen(strings.Repeat("x", screenMaxBytes-1)); err != nil {
		t.Errorf("text at the byte cap: %v", err)
	}
	colored := strings.Repeat("\x1b[38;2;1;2;3mx", screenMaxBytes/len("\x1b[38;2;1;2;3m"))
	if len(colored) <= screenMaxBytes {
		t.Fatal("the colored screen is not over the cap in raw bytes")
	}
	if _, err := parseANSIScreen(colored); err != nil {
		t.Errorf("a screen over the cap only by its SGR sequences: %v", err)
	}
	// 48;2;1;2;3 consumes four fields, so its "2" does not set dim.
	lines, err := parseANSIScreen("\x1b[2ma\x1b[22mb\x1b[38;5;1;48;2;1;2;3mc")
	if err != nil {
		t.Fatal(err)
	}
	if c := lines[0].cells; !c[0].dim || c[1].dim || c[2].dim || c[2].fg.set {
		t.Errorf("cells = %+v, want dim only on the first", c)
	}
}

// TestReadModelSwitch reads the /model records of the sampled transcript and
// of variants: the last record decides, its model is a whole word of the
// display name, and a line that is not JSON makes the transcript unreadable.
func TestReadModelSwitch(t *testing.T) {
	t.Parallel()
	sample := readTestdata(t, "transcript/claude-clear-model.jsonl")
	if got := readModelSwitch(sample); got != (ModelSwitch{Kind: SwitchFound, Model: paneinput.ClaudeModelOpus}) {
		t.Errorf("the sample = %+v, want the last switch, to Opus", got)
	}
	lines := strings.Split(strings.TrimSpace(string(sample)), "\n")
	cases := []struct {
		name string
		text string
		want ModelSwitch
	}{
		{"up to the switch to Sonnet", strings.Join(lines[:len(lines)-3], "\n"), ModelSwitch{Kind: SwitchFound, Model: paneinput.ClaudeModelSonnet}},
		{"no switch", strings.Join(lines[:3], "\n"), ModelSwitch{Kind: SwitchNone}},
		{"a broken line", string(sample) + "{\"type\":", ModelSwitch{}},
		{"an empty transcript", "", ModelSwitch{Kind: SwitchNone}},
	}
	for _, c := range cases {
		if got := readModelSwitch([]byte(c.text)); got != c.want {
			t.Errorf("%s: readModelSwitch = %+v, want %+v", c.name, got, c.want)
		}
	}
	for name, want := range map[string]paneinput.ClaudeModel{
		"Opus 5.5":    paneinput.ClaudeModelOpus,
		"Sonnet 5.5":  paneinput.ClaudeModelSonnet,
		"opus":        paneinput.ClaudeModelOpus,
		"Opus Sonnet": paneinput.ClaudeModelUnknown,
		"Opus4.6":     paneinput.ClaudeModelUnknown,
		"Haiku 5.5":   paneinput.ClaudeModelUnknown,
	} {
		if got := routingModelOf(name); got != want {
			t.Errorf("routingModelOf(%q) = %d, want %d", name, got, want)
		}
	}
}

// TestReadLastHumanInput reads the last human input of the sampled
// transcript and of its prefixes: only a line Claude Code declares the
// human's counts, so a peer's message or a task notification after a command
// leaves the command the last input; a command is read in the sampled form
// alone; a line that is not JSON makes the transcript unreadable.
func TestReadLastHumanInput(t *testing.T) {
	t.Parallel()
	sample := strings.TrimSpace(string(readTestdata(t, "transcript/claude-human-input.jsonl")))
	lines := strings.Split(sample, "\n")
	queued := strings.Split(strings.TrimSpace(string(readTestdata(t, "transcript/claude-queued-input.jsonl"))), "\n")
	resumed := transcriptSample(t, "claude-auto-continuation.jsonl")
	command := HumanInput{Kind: HumanInputCommand, Name: "runplan", Args: "0088"}
	cases := []struct {
		name string
		text string
		want HumanInput
	}{
		{"the whole sample, ending in typed text", sample, HumanInput{Kind: HumanInputOther}},
		{"up to the lines after the command", strings.Join(lines[:len(lines)-1], "\n"), command},
		{"up to the command", strings.Join(lines[:3], "\n"), command},
		{"before any human line", strings.Join(lines[:2], "\n"), HumanInput{Kind: HumanInputNone}},
		{"a broken line", sample + "\n{\"type\":", HumanInput{}},
		{"two names that differ", strings.Replace(strings.Join(lines[:3], "\n"), "<command-message>runplan<", "<command-message>mkplan<", 1), HumanInput{Kind: HumanInputOther}},
		{"the command line without its human origin", strings.Replace(strings.Join(lines[:3], "\n"), `"origin":{"kind":"human"},`, "", 1), HumanInput{Kind: HumanInputNone}},
		{"a later line of an unsampled origin", strings.Join(lines[:3], "\n") + "\n" + strings.Replace(lines[len(lines)-1], `"kind":"human"`, `"kind":"scheduled"`, 1), HumanInput{}},
		{"a message the human typed while the agent worked", strings.Join(lines[:3], "\n") + "\n" + queued[2], HumanInput{Kind: HumanInputOther}},
		{"a peer's message and a task notification delivered while the agent worked", strings.Join(lines[:3], "\n") + "\n" + queued[0] + "\n" + queued[1], command},
		{"a queued command of an unsampled origin", strings.Join(lines[:3], "\n") + "\n" + strings.Replace(queued[2], `"kind":"human"`, `"kind":"coordinator"`, 1), HumanInput{}},
		{"a queued command without an origin", strings.Join(lines[:3], "\n") + "\n" + strings.Replace(queued[2], `"origin":{"kind":"human"},`, "", 1), HumanInput{}},
		{"a later human line repeating a member", strings.Join(lines[:3], "\n") + "\n" + strings.Replace(lines[len(lines)-1], `"type":"user",`, `"type":"user","type":"user",`, 1), HumanInput{}},
		{"an auto-continuation after the command", strings.Join(lines[:3], "\n") + "\n" + resumed[sampleLine(t, resumed, `"kind":"auto-continuation"`)], command},
	}
	for _, c := range cases {
		if got := readLastHumanInput([]byte(c.text)); got != c.want {
			t.Errorf("%s: readLastHumanInput = %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestReadLastHumanInputOfRunningSessions reads the sampled records of a
// command that is still running: the human's command stays the last human
// input however many lines the run adds after it.
func TestReadLastHumanInputOfRunningSessions(t *testing.T) {
	t.Parallel()
	running := string(readTestdata(t, "transcript/claude-running-command.jsonl"))
	afterAnswer := string(readTestdata(t, "transcript/claude-running-after-answer.jsonl"))
	if !strings.Contains(running, `"kind":"auto-continuation"`) {
		t.Fatal("the running-command sample no longer holds its auto-continuation line")
	}
	cases := []struct {
		name string
		text string
		want HumanInput
	}{
		{"a running command with a usage-limit continuation and a task notification after it", running, HumanInput{Kind: HumanInputCommand, Name: "runplan", Args: "0060"}},
		{"a running command after an answered question", afterAnswer, HumanInput{Kind: HumanInputCommand, Name: "runplan", Args: "0093"}},
		{"a continuation of an unsampled origin", strings.Replace(running, `"kind":"auto-continuation"`, `"kind":"scheduled"`, 1), HumanInput{}},
	}
	for _, c := range cases {
		if !strings.HasSuffix(c.text, "\n") && c.want.Kind != HumanInputUnreadable {
			t.Fatalf("%s: the sample does not end in a newline", c.name)
		}
		if got := readLastHumanInput([]byte(c.text)); got != c.want {
			t.Errorf("%s: readLastHumanInput = %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestReadRunningCommand reads every transcript sample and edited sessions:
// the last human input that is one of the six task commands is the command,
// with its argument kept only when it validates, and the later input says
// whether the human typed something after it, or, in a session with no task
// command, whether the human typed anything at all; a transcript that ends
// inside a line is never read without that line, and one readLastHumanInput
// cannot read decides nothing.
func TestReadRunningCommand(t *testing.T) {
	t.Parallel()
	type result struct {
		text    string
		dropped bool
		input   LaterInput
		why     RunningUnknown
	}
	noTaskEmpty := result{input: LaterInputNoTaskEmpty, why: RunningUnknownNotTaskCommand}
	noTaskInput := result{input: LaterInputNoTaskInput, why: RunningUnknownNotTaskCommand}
	unreadable := result{input: LaterInputUnreadable, why: RunningUnknownUnreadable}
	samples := map[string]result{
		"claude-answer-annotated.jsonl":             noTaskEmpty,
		"claude-answer-non-option.jsonl":            noTaskEmpty,
		"claude-answer-permission-accept.jsonl":     noTaskEmpty,
		"claude-answer-reject-plain-bash.jsonl":     noTaskEmpty,
		"claude-answer-reject-plain-question.jsonl": noTaskEmpty,
		"claude-answer-relayed.jsonl":               noTaskEmpty,
		"claude-answer-reject-text-bash.jsonl":      noTaskEmpty,
		"claude-answer-reject-text-question.jsonl":  noTaskEmpty,
		"claude-answer-select.jsonl":                noTaskEmpty,
		"claude-auto-continuation.jsonl":            noTaskEmpty,
		"claude-clear-model.jsonl":                  noTaskEmpty,
		"claude-command-report.jsonl":               {text: "/mkplan 0095", input: LaterInputAfter},
		"claude-compact.jsonl":                      noTaskEmpty,
		"claude-effort-session-only.jsonl":          noTaskEmpty,
		"claude-effort-switch.jsonl":                noTaskEmpty,
		"claude-human-input.jsonl":                  {text: "/runplan 0088", input: LaterInputAfter},
		"claude-queued-input.jsonl":                 noTaskInput,
		"claude-recap-notification.jsonl":           noTaskEmpty,
		"claude-running-after-answer.jsonl":         {text: "/runplan 0093", input: LaterInputNone},
		"claude-running-command.jsonl":              {text: "/runplan 0060", input: LaterInputNone},
		"claude-runpr-report.jsonl":                 {text: "/runpr 940", input: LaterInputNone},
		"claude-synthetic.jsonl":                    noTaskInput,
		"claude-tool-config-accept.jsonl":           noTaskEmpty,
	}
	files, err := filepath.Glob(filepath.Join("testdata", "transcript", "*.jsonl"))
	if err != nil || len(files) != len(samples) {
		t.Fatalf("transcript samples = %v, %v; want the %d named here", files, err, len(samples))
	}
	for _, f := range files {
		want, ok := samples[filepath.Base(f)]
		if !ok {
			t.Errorf("%s: no expected result", f)
			continue
		}
		shown, condition := readRunningCommand(readTestdata(t, "transcript/"+filepath.Base(f)))
		// No sample holds a /fixpr, so both sides read the same.
		for side, got := range map[string]runningSide{"shown": shown, "condition": condition} {
			if got := (result{got.cmd.Text(), got.dropped, got.input, got.why}); got != want {
				t.Errorf("%s: %s side = %+v, want %+v", filepath.Base(f), side, got, want)
			}
		}
	}
	head := modeLine("00000000-0000-4000-8000-000000000001")
	lines := func(ls ...string) string { return strings.Join(append([]string{head}, ls...), "\n") + "\n" }
	running := string(readTestdata(t, "transcript/claude-running-command.jsonl"))
	none := func(text string) result { return result{text: text, input: LaterInputNone} }
	after := func(text string) result { return result{text: text, input: LaterInputAfter} }
	cases := []struct {
		name string
		text string
		want result
	}{
		{"/mkreq", lines(commandLine("/mkreq 890")), none("/mkreq 890")},
		{"/mkarch", lines(commandLine("/mkarch 0093")), none("/mkarch 0093")},
		{"/mkplan", lines(commandLine("/mkplan 0093")), none("/mkplan 0093")},
		{"/runplan", lines(commandLine("/runplan 0093")), none("/runplan 0093")},
		{"/runpr", lines(commandLine("/runpr 926")), none("/runpr 926")},
		{"/mergemain", lines(commandLine("/mergemain 926")), none("/mergemain 926")},
		{"free text after /mergemain", lines(commandLine("/mergemain 926"), typedLine("why?")), after("/mergemain 926")},
		{"/mergemain after another task command", lines(commandLine("/runpr 926"), commandLine("/mergemain 926")), none("/mergemain 926")},
		{"a command of another name", lines(commandLine("/gh 926")), noTaskInput},
		{"a command named after a routing row", lines(commandLine("/runplan-takeover 0093")), noTaskInput},
		{"free text after a command", lines(commandLine("/runplan 0093"), typedLine("/runpr 926")), after("/runplan 0093")},
		{"another command after a command", lines(commandLine("/runplan 0093"), commandLine("/gh 926")), after("/runplan 0093")},
		{"a command after an earlier command and free text", lines(commandLine("/mkplan 0093"), typedLine("hello"), commandLine("/runplan 0093")), none("/runplan 0093")},
		{"free text only", lines(typedLine("/runpr 926")), noTaskInput},
		{"no human input", lines(), noTaskEmpty},
		{"an empty transcript", "", noTaskEmpty},
		{"a line that is not JSON", lines(commandLine("/runplan 0093"), `{"type":`), unreadable},
		{"a command whose last line is still being written", strings.TrimSuffix(running, "\n"), result{input: LaterInputUnreadable, why: RunningUnknownPartialLine}},
		{"a second argument", lines(commandLine("/runplan 0093 0094")), result{text: "/runplan", dropped: true, input: LaterInputNone}},
		{"a second argument with free text after it", lines(commandLine("/runplan 0093 0094"), typedLine("go on")), result{text: "/runplan", dropped: true, input: LaterInputAfter}},
		{"a /mergemain argument that is not a PR number", lines(commandLine("/mergemain main")), result{text: "/mergemain", dropped: true, input: LaterInputNone}},
		{"an empty argument element", lines(commandLine("/runpr")), none("/runpr")},
		// Claude Code writes a command typed without an argument with no
		// argument element, which is read as other input: a known limit.
		{"a command typed without an argument", lines(strings.Replace(commandLine("/runpr"), `\n<command-args></command-args>`, "", 1)), noTaskInput},
	}
	for _, c := range cases {
		shown, condition := readRunningCommand([]byte(c.text))
		// None of these holds a /fixpr, so both sides read the same.
		for side, got := range map[string]runningSide{"shown": shown, "condition": condition} {
			if got := (result{got.cmd.Text(), got.dropped, got.input, got.why}); got != c.want {
				t.Errorf("%s: %s side = %+v, want %+v", c.name, side, got, c.want)
			}
		}
	}
	// /fixpr is shown but is no task command: the condition side counts it
	// as a human input typed after the last task command, never as one.
	fixprCases := []struct {
		name  string
		text  string
		shown result
		cond  result
	}{
		{"/fixpr alone", lines(commandLine("/fixpr 926")), none("/fixpr 926"), noTaskInput},
		{"free text after /fixpr", lines(commandLine("/fixpr 926"), typedLine("why?")), after("/fixpr 926"), noTaskInput},
		{"/fixpr after /mergemain", lines(commandLine("/mergemain 926"), commandLine("/fixpr 926")), none("/fixpr 926"), after("/mergemain 926")},
		{"/mergemain after /fixpr", lines(commandLine("/fixpr 926"), commandLine("/mergemain 926")), none("/mergemain 926"), none("/mergemain 926")},
		{"/fixpr after /runplan", lines(commandLine("/runplan 0093"), commandLine("/fixpr 926")), none("/fixpr 926"), after("/runplan 0093")},
		{"a /fixpr argument that is not a PR number", lines(commandLine("/fixpr main")), result{text: "/fixpr", dropped: true, input: LaterInputNone}, noTaskInput},
	}
	for _, c := range fixprCases {
		shown, condition := readRunningCommand([]byte(c.text))
		if got := (result{shown.cmd.Text(), shown.dropped, shown.input, shown.why}); got != c.shown {
			t.Errorf("%s: shown side = %+v, want %+v", c.name, got, c.shown)
		}
		if got := (result{condition.cmd.Text(), condition.dropped, condition.input, condition.why}); got != c.cond {
			t.Errorf("%s: condition side = %+v, want %+v", c.name, got, c.cond)
		}
	}
}

// runprNoneLine is the NEXT line of the sampled OpenCode /runpr report.
const runprNoneLine = "     - NEXT: なし（タスク 0087 の最終 PR のため）。worktree は origin/"

// runprReportScreen returns the sampled OpenCode /runpr report with its PR
// number replaced by pr and, unless next is empty, its NEXT value replaced
// by next.
func runprReportScreen(t *testing.T, pr int, next string) string {
	t.Helper()
	screen := readScreenSample(t, "opencode-runpr-report.txt")
	if !strings.Contains(screen, runprNoneLine) {
		t.Fatal("the /runpr report sample no longer holds its NEXT line")
	}
	if next != "" {
		screen = strings.Replace(screen, runprNoneLine, "     - NEXT: "+next, 1)
	}
	return strings.ReplaceAll(screen, "867", strconv.Itoa(pr))
}

// noNextReport returns the sampled OpenCode /runpr report of pr with no
// NEXT line, which lets the automatic send go on and names no command.
func noNextReport(t *testing.T, pr int) string {
	t.Helper()
	screen := strings.Replace(runprReportScreen(t, pr, ""), runprNoneLine+"\n", "", 1)
	if strings.Contains(screen, "NEXT:") {
		t.Fatal("the edited report still has its NEXT line")
	}
	return screen
}

// clippedRunprReport returns the sampled OpenCode /runpr report of #42 with
// next as its NEXT ("" for no NEXT line), its start above the screen: the
// lines before its cleanup item are gone, and with them every mention of
// #42.
func clippedRunprReport(t *testing.T, next string) string {
	t.Helper()
	var screen string
	if next == "" {
		screen = noNextReport(t, 42)
	} else {
		screen = runprReportScreen(t, 42, next)
	}
	i := strings.Index(screen, "     - cleanup:")
	if i < 0 {
		t.Fatal("the /runpr report sample no longer holds its cleanup item")
	}
	clipped := strings.Replace(screen[i:], "#未記入 を #42 に", "#未記入 を記入", 1)
	report, ok := readRunprReport(paneinput.AgentOpenCode, clipped)
	if !ok || !report.HeadClipped || slices.Contains(report.PRs, 42) {
		t.Fatalf("the clipped report reads %+v, %v; want a clipped report not naming #42", report, ok)
	}
	return clipped
}

// claudeReportHeading is a heading line of the last message of the sampled
// Claude Code command report.
const claudeReportHeading = "記録したこと"

// claudeReportMention is the PR mention of the sampled Claude Code command
// report.
const claudeReportMention = "PR #867 に push しました"

// editClaudeReportSample returns the sampled Claude Code command report with
// the first from replaced by to, failing when the sample no longer holds
// from.
func editClaudeReportSample(t *testing.T, from, to string) string {
	t.Helper()
	screen := readScreenSample(t, "claude-command-report.ansi")
	if !strings.Contains(screen, from) {
		t.Fatalf("the report sample no longer holds %q", from)
	}
	return strings.Replace(screen, from, to, 1)
}

// claudeReportScreenNaming returns the sampled Claude Code command report
// with its PR number replaced by pr and its heading line replaced by a NEXT
// line giving next, so the screen alone shows a report naming both.
func claudeReportScreenNaming(t *testing.T, pr int, next string) string {
	t.Helper()
	screen := editClaudeReportSample(t, claudeReportHeading, "NEXT: "+next)
	return strings.ReplaceAll(screen, "867", strconv.Itoa(pr))
}

// claudeReportScreenNamingURL returns the sampled Claude Code command report
// with its PR mention replaced by url, so the screen alone shows a report
// naming that PR's URL, as a reader matching a PR by its URL would read it.
func claudeReportScreenNamingURL(t *testing.T, url string) string {
	t.Helper()
	return editClaudeReportSample(t, claudeReportMention, url+" に push しました")
}

// TestReadRunprReport reads the last report of the sampled OpenCode /runpr
// report, and checks that a screen whose last response is not in the sampled
// shape, or a pane of another agent, gives none.
func TestReadRunprReport(t *testing.T) {
	t.Parallel()
	report, ok := readRunprReport(paneinput.AgentOpenCode, readScreenSample(t, "opencode-runpr-report.txt"))
	if !ok || report.Next != (RunprNext{Kind: NextNone}) || !slices.Contains(report.PRs, 867) {
		t.Fatalf("OpenCode report = %+v, %v; want NEXT none naming #867", report, ok)
	}
	if slices.Contains(report.PRs, 86) || slices.Contains(report.PRs, 1013033322) {
		t.Errorf("OpenCode report PRs = %v; a number outside the last report or a part of one was read", report.PRs)
	}
	report, ok = readRunprReport(paneinput.AgentOpenCode, runprReportScreen(t, 42, "`/runplan 0088`（要件 opus → Opus）"))
	if !ok || report.Next != (RunprNext{Kind: NextCommand, Command: NextCommandRunplan, Task: taskID(t, "0088")}) || !slices.Contains(report.PRs, 42) {
		t.Errorf("edited OpenCode report = %+v, %v", report, ok)
	}
	spaced := strings.Replace(runprReportScreen(t, 42, ""), "PR #42 のマージまで", "PR #42 1 件のマージまで", 1)
	if report, ok := readRunprReport(paneinput.AgentOpenCode, spaced); !ok || !slices.Contains(report.PRs, 42) || slices.Contains(report.PRs, 421) {
		t.Errorf("a number after a space = %+v, %v; want #42 and not #421", report, ok)
	}
	// Only this line names #42; the sample's other mentions stay #867.
	split := strings.Replace(readScreenSample(t, "opencode-runpr-report.txt"), "     PR #867 のマージまで完了しました。\n", "     PR #42\n     1 件のマージまで完了しました。\n", 1)
	if report, ok := readRunprReport(paneinput.AgentOpenCode, split); !ok || !slices.Contains(report.PRs, 42) {
		t.Errorf("a number at a line end followed by a line of digits = %+v, %v; want #42", report, ok)
	}
	plain := readScreenSample(t, "opencode-runpr-report.txt")
	end := "     Build · DeepSeek V4.1 Flash 1017 · 31m 33s · 59.8 tok/s\n"
	if !strings.Contains(plain, end) {
		t.Fatal("the sample no longer holds its response end line")
	}
	thought := "     + Thought · 9.6s\n"
	i, j := strings.LastIndex(plain, thought), strings.Index(plain, end)
	if i < 0 || j < i {
		t.Fatal("the sample no longer holds its last thought line before the end line")
	}
	for name, screen := range map[string]string{
		"a response of a thought only": plain[:i+len(thought)] + plain[j:],
		"no end line":                  strings.Replace(plain, end, "", 1),
		"an unindented report line":    strings.Replace(plain, "     PR レビューと CI\n", "PR レビューと CI\n", 1),
		"the report under the input":   strings.Replace(plain, end, end+"  ┃\n", 1),
	} {
		if screen == plain {
			t.Fatalf("%s: the edit changed nothing", name)
		}
		if got, ok := readRunprReport(paneinput.AgentOpenCode, screen); ok {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
	for name, c := range map[string]struct {
		agent  paneinput.AgentKind
		sample string
	}{
		"an OpenCode screen read as Claude Code": {paneinput.AgentClaudeCode, "opencode-runpr-report.txt"},
		"an agent chief does not know":           {paneinput.AgentUnknown, "opencode-runpr-report.txt"},
	} {
		if got, ok := readRunprReport(c.agent, readScreenSample(t, c.sample)); ok {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}

// TestReadScreenNext checks that the NEXT lines of a whole ANSI screen are
// read, and that a screen the ANSI reader refuses gives none.
func TestReadScreenNext(t *testing.T) {
	t.Parallel()
	next, ok := readScreenNext(readScreenSample(t, "claude-merge-question.ansi"))
	if !ok || next != (RunprNext{Kind: NextCommand, Command: NextCommandMkarch, Task: taskID(t, "0123")}) {
		t.Errorf("merge question = %+v, %v", next, ok)
	}
	if next, ok := readScreenNext(readScreenSample(t, "claude-idle.ansi")); !ok || next.Kind != NextAbsent {
		t.Errorf("idle screen = %+v, %v; want no NEXT", next, ok)
	}
	if _, ok := readScreenNext("NEXT: /mkplan 0007\x1b[2J"); ok {
		t.Error("a screen with a non-SGR escape was read")
	}
}

// TestOpenCodeEffort checks effort extraction and malformed-status rejection
// through parseOpenCodeScreen across distinct status-line forms (the raw ANSI
// samples opencode-done.ansi and opencode-model-no-effort.ansi are pinned by
// TestParseScreenSamples).
func TestOpenCodeEffort(t *testing.T) {
	t.Parallel()
	plain := plainSample(t, "opencode-done.ansi")
	const origStatus = "Build · " + sampleModel + " · high"
	if !strings.Contains(plain, origStatus) {
		t.Fatal("opencode-done sample no longer holds its expected status line")
	}
	cases := []struct {
		name       string
		status     string
		wantKind   ScreenKind
		wantModel  string
		wantEffort string
	}{
		{"three separators keep middle model and trailing effort", "Build · Model · Part · high", ScreenPrompt, "Model · Part", "high"},
		{"single separator yields empty effort", "Build · DeepSeek V4 Pro OpenCode Go", ScreenPrompt, "DeepSeek V4 Pro OpenCode Go", ""},
		{"touching separators leave empty model", "Build ·  · high", ScreenUnmatched, "", ""},
		{"whitespace-only model between separators", "Build ·   · high", ScreenUnmatched, "", ""},
		{"trailing separator without effort", "Build · Model · ", ScreenUnmatched, "", ""},
		{"whitespace-only effort after a tab", "Build · Model · \t", ScreenUnmatched, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseOpenCodeScreen(strings.Replace(plain, origStatus, c.status, 1))
			if got.Kind != c.wantKind || got.OpenCodeModel != c.wantModel || got.OpenCodeEffort != c.wantEffort {
				t.Errorf("parseOpenCodeScreen(%q) = {Kind:%v Model:%q Effort:%q}; want {Kind:%v Model:%q Effort:%q}",
					c.status, got.Kind, got.OpenCodeModel, got.OpenCodeEffort, c.wantKind, c.wantModel, c.wantEffort)
			}
		})
	}
}

// TestOpenCodePathLineForms checks that a path line holding something
// between the path and the context size other than the sampled shell count
// reads as unreadable, never as no run left, and that a path with a single
// space still reads.
func TestOpenCodePathLineForms(t *testing.T) {
	t.Parallel()
	const shell = "1 shell · 22.1K (2%)"
	cases := []struct {
		name  string
		edits [][2]string
		want  BackgroundRuns
	}{
		{"the sampled shell count", nil, BackgroundRunsLeft},
		{"a plural count", [][2]string{{shell, "2 shells  22.1K (2%)"}}, BackgroundRunsUnreadable},
		{"a count without its separator", [][2]string{{shell, "1 shell  22.1K (2%)"}}, BackgroundRunsUnreadable},
		{"a count with another item", [][2]string{{shell, "1 shell · 1 subagent  22.1K (2%)"}}, BackgroundRunsUnreadable},
		{"another mark", [][2]string{{"↓ ", "◆ "}, {shell, "1 task  22.1K (2%)"}}, BackgroundRunsUnreadable},
		{"a path with a space", [][2]string{{"issue-1280:is", "issue 1280:is"}}, BackgroundRunsLeft},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			edited := readScreenSample(t, "opencode-background-shell.ansi")
			for _, e := range tc.edits {
				if strings.Count(edited, e[0]) != 1 {
					t.Fatalf("the sample does not hold %q once", e[0])
				}
				edited = strings.Replace(edited, e[0], e[1], 1)
			}
			got := parseOpenCodeScreen(edited)
			if got.Kind != ScreenPrompt || got.OpenCodeBackground != tc.want {
				t.Errorf("kind %v, background %v; want a prompt reading %v", got.Kind, got.OpenCodeBackground, tc.want)
			}
		})
	}
}
