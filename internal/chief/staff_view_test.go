//go:build test

package chief

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/terminal"
)

var staffTestNow = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

func staffTestProgress() staffProgressState {
	rows := initialStaffRows(runprWorkflow())
	rows[0].state = staffRowDone
	rows[0].elapsed = 5 * time.Second
	rows[1] = staffRow{
		name: rows[1].name, content: rows[1].content, state: staffRowRunning,
		rounds: 2, limit: rows[1].limit, elapsed: time.Minute, running: staffTestNow.Add(-30 * time.Second),
		agent: "OpenCode", model: "some-model", phase: staffPhaseAwaitEnd,
	}
	return staffProgressState{pr: 1234, started: staffTestNow.Add(-90 * time.Second), rows: rows}
}

func staffTestQuestion() staffQuestion {
	return staffQuestion{
		id: 1, pane: PaneID{id: "w1-2"}, agent: paneinput.AgentClaudeCode, relayable: true, remaining: 2,
		above: aboveText{state: abovePresent, lines: []string{"first line above", "second line above"}},
		question: Question{Text: "Which one?", Options: []Option{
			{Number: 1, Label: "Alpha", Description: "the first", Relayable: true},
			{Number: 2, Label: "Beta", Relayable: true},
			{Number: 3, Label: "Type something", Relayable: false},
		}},
	}
}

func staffTestFrame(s staffScreenState, cols, rows int) staffFrame {
	return buildStaffFrame(s, terminal.Size{Columns: cols, Rows: rows}, true, staffTestNow)
}

func lineWith(t *testing.T, lines []string, sub string) string {
	t.Helper()
	for _, l := range lines {
		if strings.Contains(l, sub) {
			return l
		}
	}
	t.Fatalf("no line holds %q:\n%s", sub, strings.Join(lines, "\n"))
	return ""
}

func assertHas(t *testing.T, text string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if !strings.Contains(text, s) {
			t.Errorf("%q is missing from:\n%s", s, text)
		}
	}
}

// TestStaffViewRows: each row shows its state by mark and word, the running
// row its cap, total time, destination, and phase.
func TestStaffViewRows(t *testing.T) {
	t.Parallel()
	got := staffTestFrame(staffScreenState{progress: staffTestProgress()}, 120, 40)
	all := strings.Join(got.lines, "\n")
	assertHas(t, got.lines[0], "PR #1234", "1:30")
	assertHas(t, lineWith(t, got.lines, staffBeforeCheckName), "✓ 済み", "0:05")
	assertHas(t, lineWith(t, got.lines, staffStepFixprContent), "> 処理中", "2 回目 / 上限 3", "1:30")
	assertHas(t, all, "送り先: OpenCode・some-model", "依頼の終わりの待ち")
	pending := lineWith(t, got.lines, staffStepRunprGateName)
	assertHas(t, pending, "- 未着手")
	if strings.Contains(pending, "0:00") {
		t.Errorf("a step never used shows a time: %q", pending)
	}
	if got.answerable {
		t.Error("a screen with no question accepts an answer")
	}
}

// TestStaffViewWidths: a narrow row drops the content, the destination, the
// time, the round, and last the name, and never the state's mark and word.
func TestStaffViewWidths(t *testing.T) {
	t.Parallel()
	row := staffRow{
		name: "stepname", content: "the content of the step", state: staffRowDone,
		rounds: 2, limit: 3, elapsed: 5 * time.Second, agent: "AgentName", model: "model",
	}
	parts := []string{"the content of the step", "AgentName", "0:05", "2 回目", "stepname"}
	full := unitWidth(rowLine(1, row, false, 8, 200, staffTestNow))
	dropped := 0
	for cols := full; cols >= 1; cols-- {
		line := rowLine(1, row, false, 8, cols, staffTestNow)
		if w := unitWidth(line); w > cols {
			t.Fatalf("width %d: the line takes %d columns: %q", cols, w, line)
		}
		n := 0
		for _, p := range parts {
			if strings.Contains(line, p) {
				break
			}
			n++
		}
		// The omissions only grow, and in the order of parts, while the
		// mark and word fit.
		if cols >= len("  x ")+stateWordWidth() {
			for i, p := range parts[n:] {
				if !strings.Contains(line, p) {
					t.Errorf("width %d: %q was dropped before %q: %q", cols, p, parts[n+i], line)
				}
			}
			if n < dropped {
				t.Errorf("width %d: a dropped part came back: %q", cols, line)
			}
			assertHas(t, line, "✓ 済み")
		}
		dropped = max(dropped, n)
	}
	if dropped != len(parts) {
		t.Errorf("only %d parts were ever dropped", dropped)
	}
	// At 80 columns the longest step name keeps its mark, word, round, and
	// time.
	long := staffRow{
		name: staffStepRunprGateName, content: staffStepRunprGateContent, state: staffRowWaitingHuman,
		rounds: 3, limit: 3, elapsed: 3 * time.Hour, agent: "Claude Code", model: "claude-opus-5-5",
	}
	line := rowLine(4, long, false, unitWidth(staffStepRunprGateName), 80, staffTestNow)
	assertHas(t, line, "? 人の答え待ち", staffStepRunprGateName, "3 回目 / 上限 3", "3:00:00")
}

// TestStaffViewQuestion: the question box names the pane, the agent, the
// other waiting workers, the options, and how a number and a free answer are
// given.
func TestStaffViewQuestion(t *testing.T) {
	t.Parallel()
	q := staffTestQuestion()
	q.notice = staffNoticeQuestionChanged
	got := staffTestFrame(staffScreenState{progress: staffTestProgress(), question: &q}, 200, 40)
	all := strings.Join(got.lines, "\n")
	assertHas(t, all, "pane w1-2 の Claude Code", "ワーカー: 2", "問いが変わった", "Which one?",
		"1. Alpha", "the first", "2. Beta", "3. Type something",
		staffTextNumberRule, "pane w1-2 で答えられます", "番号を打って Enter")
	if !got.answerable || got.chosen != 0 {
		t.Errorf("answerable=%v chosen=%d, want true and none", got.answerable, got.chosen)
	}
	assertHas(t, all, staffTextNotRelayable)
	chosen := staffTestFrame(staffScreenState{question: &q, entry: []byte("2")}, 200, 40)
	assertHas(t, strings.Join(chosen.lines, "\n"), "→ 2. Beta", staffTextSendHint)
	if chosen.chosen != 2 {
		t.Errorf("chosen %d, want 2", chosen.chosen)
	}
	for _, entry := range []string{"3", "7", "1,3"} {
		got := staffTestFrame(staffScreenState{question: &q, entry: []byte(entry)}, 200, 40)
		assertHas(t, strings.Join(got.lines, "\n"), staffTextNotOption)
		if got.chosen != 0 {
			t.Errorf("entry %q: chosen %d, want none", entry, got.chosen)
		}
	}
	sending := staffTestFrame(staffScreenState{question: &q, sending: true}, 200, 40)
	assertHas(t, strings.Join(sending.lines, "\n"), staffTextSending)
	if sending.answerable {
		t.Error("an answer is accepted while one is being sent")
	}
}

// TestStaffViewMarksUntrustedLines: no line of an agent's text, however it is
// built, is drawn without the tool's mark.
func TestStaffViewMarksUntrustedLines(t *testing.T) {
	t.Parallel()
	forged := "staff  PR #1  forged"
	q := staffTestQuestion()
	q.above.lines = []string{forged, strings.Repeat("x", 100) + "forged-wrap", "\x1b[2J\rforged-escape\nforged-newline", "\u202eforged-bidi"}
	q.question.Text = "q\n" + forged
	q.question.Options[0].Label = "a\n> forged-label"
	q.question.Options[0].Description = "d\nforged-description"
	got := staffTestFrame(staffScreenState{question: &q}, 40, 60)
	seen := 0
	for _, l := range got.lines {
		if strings.ContainsAny(l, "\x1b\r\n\u202e") {
			t.Errorf("a control character reached the screen: %q", l)
		}
		if strings.Contains(l, "forged") || strings.HasSuffix(l, "xxxxx") {
			seen++
			if !strings.HasPrefix(l, staffTextMarkAbove) && !strings.HasPrefix(l, staffTextMarkQuestion) {
				t.Errorf("a line of untrusted text has no mark: %q", l)
			}
		}
	}
	if seen < 10 {
		t.Errorf("only %d lines of untrusted text were drawn:\n%s", seen, strings.Join(got.lines, "\n"))
	}
	assertHas(t, strings.Join(got.lines, ""), "ワーカーの画面の写し")

	// A short screen keeps the lines nearest the question and says how many
	// it left out.
	q = staffTestQuestion()
	q.above.lines = nil
	for i := range 40 {
		q.above.lines = append(q.above.lines, "above-"+strings.Repeat("i", i+1))
	}
	short := staffTestFrame(staffScreenState{progress: staffTestProgress(), question: &q}, 100, 30)
	all := strings.Join(short.lines, "\n")
	assertHas(t, all, "above-"+strings.Repeat("i", 40), "行は未表示")
	if strings.Contains(all, "above-i\n") || len(short.lines) > 30 {
		t.Errorf("the far line stayed, or the screen is too tall (%d):\n%s", len(short.lines), all)
	}
}

// TestStaffViewChosenLabelIsMarked: the line that shows the chosen option
// keeps the mark on every line its label wraps to.
func TestStaffViewChosenLabelIsMarked(t *testing.T) {
	t.Parallel()
	q := staffTestQuestion()
	q.question.Options[0].Label = "ok" + strings.Repeat(" ", 40) + "forged" + strings.Repeat("y", 40)
	got := staffTestFrame(staffScreenState{question: &q, entry: []byte("1")}, 40, 60)
	if got.chosen != 1 {
		t.Fatalf("chosen %d", got.chosen)
	}
	start := 0
	for i, l := range got.lines {
		if strings.Contains(l, "→ 1.") {
			start = i
		}
	}
	marked := 0
	for _, l := range got.lines[start:] {
		if strings.Contains(l, "forged") || strings.Contains(l, "yyy") {
			marked++
			if !strings.HasPrefix(l, staffTextMarkQuestion) {
				t.Errorf("a line of the chosen label has no mark: %q", l)
			}
		}
	}
	if start == 0 || marked < 2 {
		t.Errorf("the label was not wrapped: %q", got.lines)
	}
}

// TestStaffViewAboveOmissionIsSaid: at every height that accepts an answer,
// the text above the question is shown or said to be left out.
func TestStaffViewAboveOmissionIsSaid(t *testing.T) {
	t.Parallel()
	q := staffTestQuestion()
	empty := q
	empty.above = aboveText{state: aboveEmpty}
	unread := q
	unread.above = aboveText{}
	for name, tc := range map[string]struct {
		q    staffQuestion
		want []string
	}{
		"present": {q, []string{"second line above", "行は未表示"}},
		"empty":   {empty, []string{"問いの上に見え"}},
		"unread":  {unread, []string{"問いの上の文は読"}},
	} {
		for _, cols := range []int{30, 100} {
			accepted := 0
			for rows := 1; rows <= 60; rows++ {
				got := staffTestFrame(staffScreenState{progress: staffTestProgress(), question: &tc.q}, cols, rows)
				if !got.answerable {
					continue
				}
				accepted++
				all := strings.Join(got.lines, "\n")
				if len(got.lines) > rows {
					t.Errorf("%s %dx%d: %d lines", name, cols, rows, len(got.lines))
				}
				said := false
				for _, w := range tc.want {
					said = said || strings.Contains(all, w)
				}
				if !said {
					t.Errorf("%s %dx%d: nothing about the text above:\n%s", name, cols, rows, all)
				}
			}
			if accepted == 0 {
				t.Errorf("%s: width %d never accepts an answer", name, cols)
			}
		}
	}
}

// TestStaffViewTypingKeepsFit: an entry never turns an answerable screen into
// one that is not.
func TestStaffViewTypingKeepsFit(t *testing.T) {
	t.Parallel()
	q := staffTestQuestion()
	for _, cols := range []int{20, 30, 80} {
		for rows := 1; rows <= 60; rows++ {
			before := staffTestFrame(staffScreenState{question: &q}, cols, rows).answerable
			for _, entry := range []string{"1", "7", "1,3"} {
				got := staffTestFrame(staffScreenState{question: &q, entry: []byte(entry)}, cols, rows)
				if got.answerable != before {
					t.Errorf("%dx%d entry %q: answerable %v, was %v", cols, rows, entry, got.answerable, before)
				}
				// What was typed is on a screen that takes an answer.
				if got.answerable && !strings.Contains(strings.Join(got.lines, ""), staffTextPrompt+entry) {
					t.Errorf("%dx%d entry %q is not shown:\n%s", cols, rows, entry, strings.Join(got.lines, "\n"))
				}
			}
		}
	}
}

// TestStaffViewEndingKeepsExternalText: text from outside cannot start a line
// that looks like staff's own.
func TestStaffViewEndingKeepsExternalText(t *testing.T) {
	t.Parallel()
	forged := "x\nforged-line"
	for _, end := range []staffEnding{
		{exit: StaffExitFailure, detail: forged},
		{exit: StaffExitRefused, refusal: &staffRefusal{
			detail: forged, paths: []string{forged},
			failed: []StaffStartFailure{{Condition: 1, Reason: forged}},
		}},
	} {
		got := endingLines(end, staffTestProgress(), 80, staffTestNow)
		seen := 0
		for _, l := range got {
			seen += strings.Count(l, "forged-line")
			if strings.HasPrefix(l, "forged-line") || strings.ContainsAny(l, "\n\r") {
				t.Errorf("external text made its own line: %q", l)
			}
		}
		want := 1
		if end.refusal != nil {
			want = 3 // the reason, the file, and the detail
		}
		if seen != want {
			t.Errorf("the text was shown %d times, want %d: %q", seen, want, got)
		}
	}
}

// TestStaffViewBlockedQuestion: a question that is not relayed shows why and
// where to answer, and accepts nothing.
func TestStaffViewBlockedQuestion(t *testing.T) {
	t.Parallel()
	for k := range relayBlockKindCount {
		q := staffTestQuestion()
		q.relayable, q.blocked = false, k
		got := staffTestFrame(staffScreenState{question: &q, entry: []byte("1")}, 200, 40)
		all := strings.Join(got.lines, "\n")
		assertHas(t, all, relayBlockTexts[k], "pane w1-2 で答えてください")
		if got.answerable || got.chosen != 0 || strings.Contains(all, "Alpha") {
			t.Errorf("block %d: answerable=%v chosen=%d:\n%s", k, got.answerable, got.chosen, all)
		}
	}
}

// TestStaffViewAmbiguousWidth: no line folds on a terminal that draws the
// East Asian ambiguous characters in two columns, so a question counted as
// shown whole is on the screen.
func TestStaffViewAmbiguousWidth(t *testing.T) {
	t.Parallel()
	const ambiguous = "…─│┃→"
	long := strings.Repeat("…─", 60)
	q := staffTestQuestion()
	q.above.lines = []string{long}
	q.question.Text = long
	q.question.Options[0].Label = long
	q.question.Options[0].Description = long
	for _, cols := range []int{20, 31, 80} {
		got := staffTestFrame(staffScreenState{progress: staffTestProgress(), question: &q, entry: []byte("1")}, cols, 200)
		if !got.answerable {
			t.Fatalf("width %d: no answer is accepted", cols)
		}
		for _, l := range got.lines {
			w := unitWidth(l)
			for _, r := range l {
				if strings.ContainsRune(ambiguous, r) {
					w++
				}
			}
			if w > cols {
				t.Errorf("width %d: the line folds at %d columns: %q", cols, w, l)
			}
		}
	}
}

// TestStaffViewTooSmall: a question that cannot be shown whole, or a size
// that cannot be read, accepts no answer.
func TestStaffViewTooSmall(t *testing.T) {
	t.Parallel()
	q := staffTestQuestion()
	state := staffScreenState{progress: staffTestProgress(), question: &q, entry: []byte("1")}
	q.notice = staffNoticeQuestionChanged
	small := staffTestFrame(state, 80, 8)
	all := strings.Join(small.lines, "\n")
	assertHas(t, all, "画面が小さく", "ワーカー: 2", "問いが変わった")
	if small.answerable || small.chosen != 0 || strings.Contains(all, "Alpha") {
		t.Errorf("a small screen: answerable=%v chosen=%d:\n%s", small.answerable, small.chosen, all)
	}
	if narrow := staffTestFrame(state, minQuestionColumn-1, 200); narrow.answerable {
		t.Error("a screen too narrow accepts an answer")
	}
	for name, got := range map[string]staffFrame{
		"unread": buildStaffFrame(state, terminal.Size{Columns: 200, Rows: 100}, false, staffTestNow),
		"zero":   buildStaffFrame(state, terminal.Size{}, true, staffTestNow),
	} {
		assertHas(t, strings.Join(got.lines, "\n"), "画面の大きさを読めない")
		if got.answerable || len(got.lines) > fallbackRows {
			t.Errorf("%s: answerable=%v, %d lines", name, got.answerable, len(got.lines))
		}
	}
	// The smallest screen that accepts an answer shows every option.
	for rows := 1; rows <= 40; rows++ {
		got := staffTestFrame(staffScreenState{question: &q}, 80, rows)
		if got.answerable {
			assertHas(t, strings.Join(got.lines, "\n"), "1. Alpha", "3. Type something", "番号を打って Enter")
			return
		}
	}
	t.Error("no height accepts an answer")
}

// TestStaffViewStatus: the status lines show each item or "unknown", follow
// the list, give way to the question, and go when there is no status.
func TestStaffViewStatus(t *testing.T) {
	t.Parallel()
	progress := staffTestProgress()
	read := &staffStatus{pr: PRStateOpen, threads: 2, threadsRead: true, ci: staffCIRunning}
	got := staffTestFrame(staffScreenState{progress: progress, status: read}, 100, 40)
	assertHas(t, got.lines[len(got.lines)-1], "PR の状態: 開いている", "未解決のスレッド: 2", "CI: 実行中")

	unread := staffTestFrame(staffScreenState{progress: progress, status: &staffStatus{}}, 100, 40)
	assertHas(t, unread.lines[len(unread.lines)-1], "PR の状態: 不明", "未解決のスレッド: 不明", "CI: 不明")

	none := staffTestFrame(staffScreenState{progress: progress}, 100, 40)
	if strings.Contains(strings.Join(none.lines, "\n"), "CI: ") {
		t.Errorf("a status with none to show:\n%s", strings.Join(none.lines, "\n"))
	}

	// A narrow screen keeps every item, on more lines.
	narrow := staffTestFrame(staffScreenState{progress: progress, status: read}, 30, 40)
	assertHas(t, strings.Join(narrow.lines, ""), "開いている", "未解決のスレッド: 2", "実行中")
	for _, l := range statusLines(read, 30) {
		if screenWidth(l) > 30 {
			t.Errorf("a status line is wider than the screen: %q", l)
		}
	}

	q := staffTestQuestion()
	state := staffScreenState{progress: progress, question: &q, status: read}
	roomy := staffTestFrame(state, 100, 60)
	all := strings.Join(roomy.lines, "\n")
	assertHas(t, all, "CI: 実行中")
	list, status, above := strings.Index(all, staffBeforeCheckName), strings.Index(all, "CI: 実行中"), strings.Index(all, "first line above")
	if !roomy.answerable || list < 0 || list > status || status > above {
		t.Errorf("the status is not between the list and the text above:\n%s", all)
	}
	// Without a question, and with one too tall to answer, only the fit check
	// keeps the status from pushing the list off the top.
	for _, question := range []*staffQuestion{&q, nil} {
		// Zero rows is an unreadable size, so the loop starts at one.
		for rows := 1; rows < 40; rows++ {
			short := staffTestFrame(staffScreenState{progress: progress, question: question, status: read}, 100, rows)
			full := staffTestFrame(staffScreenState{progress: progress, question: question}, 100, rows)
			at := fmt.Sprintf("at %d rows (question: %t)", rows, question != nil)
			if short.answerable != full.answerable {
				t.Errorf("%s the status changed whether the question is answerable", at)
			}
			if len(short.lines) > rows {
				t.Errorf("%s the screen has %d lines", at, len(short.lines))
			}
			// The status never takes the last line of the text above.
			if strings.Contains(strings.Join(full.lines, "\n"), "line above") && !strings.Contains(strings.Join(short.lines, "\n"), "line above") {
				t.Errorf("%s the status hides the whole text above", at)
			}
			// The status never pushes the list off the top.
			if short.lines[0] != full.lines[0] {
				t.Errorf("%s the screen starts with %q, want %q", at, short.lines[0], full.lines[0])
			}
		}
	}
}
