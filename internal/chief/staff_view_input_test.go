//go:build test

package chief

import (
	"errors"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/terminal"
	"github.com/isseis/yt2column/internal/terminal/testutil"
)

// fakeStaffTerm is a terminal whose next read returns next.
type fakeStaffTerm struct {
	next     string
	readErr  error
	size     terminal.Size
	entered  int
	restored int
	enterErr error
	onRead   func() // runs inside one read
	away     bool   // another process group has the terminal
}

func (f *fakeStaffTerm) EnterKeyMode() error { f.entered++; return f.enterErr }
func (f *fakeStaffTerm) Restore() error      { f.restored++; return nil }
func (f *fakeStaffTerm) ReadSize() (terminal.Size, error) {
	return f.size, nil
}

func (f *fakeStaffTerm) ForegroundGroup() (int, error) {
	if f.away {
		return 1, nil
	}
	return syscall.Getpgrp(), nil
}

func (f *fakeStaffTerm) ReadKeys(p []byte) (int, error) {
	if hook := f.onRead; hook != nil {
		f.onRead = nil
		hook()
	}
	n := copy(p, f.next)
	f.next = f.next[n:]
	return n, f.readErr
}

// spawnPlain runs f concurrently, without a supervisor.
func spawnPlain(f func()) { go f() }

// writeLog records every write; with err set every write fails. A test reads
// what a running view wrote with count.
type writeLog struct {
	mu      sync.Mutex
	writes  []string
	err     error
	onWrite func() // runs inside one write
}

func (w *writeLog) count(text string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Count(strings.Join(w.writes, ""), text)
}

func (w *writeLog) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	// Only the writer uses onWrite, which may block, so no lock is held.
	if hook := w.onWrite; hook != nil {
		w.onWrite = nil
		hook()
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.writes = append(w.writes, string(p))
	return len(p), nil
}

type staffViewHarness struct {
	view  *staffView
	term  *fakeStaffTerm
	out   *writeLog
	now   time.Time
	slept []time.Duration
}

func newStaffViewHarness(t *testing.T) *staffViewHarness {
	t.Helper()
	h := &staffViewHarness{term: &fakeStaffTerm{size: terminal.Size{Columns: 100, Rows: 40}}, out: &writeLog{}, now: staffTestNow}
	h.view = newStaffView(h.term, h.out, func() time.Time { return h.now }, func(d time.Duration) { h.slept = append(h.slept, d) })
	if err := h.view.open(); err != nil {
		t.Fatal(err)
	}
	return h
}

// read runs one turn of the loop whose read returns keys; "" is a read that
// found the queue empty.
func (h *staffViewHarness) read(keys ...string) {
	for _, k := range keys {
		h.term.next = k
		h.view.step()
	}
}

// answer returns the option of the answer waiting, 0 for none.
func (h *staffViewHarness) answer() int {
	select {
	case a := <-h.view.answers():
		return a.option
	default:
		return 0
	}
}

// shownQuestion is a harness whose question is on the screen with an empty queue.
func shownQuestion(t *testing.T) *staffViewHarness {
	t.Helper()
	h := newStaffViewHarness(t)
	h.view.ask(staffTestQuestion())
	h.read("")
	return h
}

// TestStaffInput: only the number of one option that may be relayed decides,
// and control sequences are dropped whole.
func TestStaffInput(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		keys []string
		want int
	}{
		"digit":                  {[]string{"1", "", "\r"}, 1},
		"newline as enter":       {[]string{"2", "", "\n"}, 2},
		"erase and retype":       {[]string{"1\x7f2", "", "\r"}, 2},
		"arrow is dropped":       {[]string{"1\x1b[B", "", "\r"}, 1},
		"digits in a sequence":   {[]string{"\x1b[1;2A1", "", "\r"}, 1},
		"split sequence":         {[]string{"\x1b", "[1", "A2", "", "\r"}, 2},
		"function key":           {[]string{"\x1bO12", "", "\r"}, 2},
		"ctrl-d":                 {[]string{"1\x04", "", "\r"}, 1},
		"two numbers":            {[]string{"1,3", "", "\r"}, 0},
		"retype after two":       {[]string{"1,3", "", "\r", "1", "", "\r"}, 1},
		"not an option":          {[]string{"7", "", "\r"}, 0},
		"free text option":       {[]string{"3", "", "\r", "1", "", "\r"}, 1},
		"enter alone":            {[]string{"\r"}, 0},
		"nothing without enter":  {[]string{"1", "", ""}, 0},
		"leading zero":           {[]string{"01", "", "\r"}, 0},
		"space around the digit": {[]string{" 1", "", "\r"}, 0},
	} {
		h := shownQuestion(t)
		h.read(tc.keys...)
		if got := h.answer(); got != tc.want {
			t.Errorf("%s: answer %d, want %d", name, got, tc.want)
		}
	}
}

// TestStaffInputNeedsShownLabel: an Enter that could have arrived before the
// option's label was written decides nothing.
func TestStaffInputNeedsShownLabel(t *testing.T) {
	t.Parallel()
	for name, keys := range map[string][]string{
		"queued before the label":  {"1", "\r"},
		"label of another number":  {"1", "", "\x7f2\r"},
		"queued behind a long run": {"1", "xx", "\x7f\x7f\r"},
	} {
		h := shownQuestion(t)
		h.read(keys...)
		if got := h.answer(); got != 0 {
			t.Errorf("%s: answer %d, want none", name, got)
		}
	}
	h := shownQuestion(t)
	h.read("1\r")
	if len(h.out.writes) == 0 || strings.Contains(h.out.writes[len(h.out.writes)-1], "→ 1.") {
		t.Fatal("the label was written before the Enter was read")
	}
	h.read("")
	assertHas(t, h.out.writes[len(h.out.writes)-1], "→ 1. Alpha")
	h.read("\r")
	if got := h.answer(); got != 1 {
		t.Errorf("answer %d after the label was shown, want 1", got)
	}
}

// TestStaffInputDiscarded: keys typed before a question was shown, for an
// earlier question, or while no answer is accepted, decide nothing.
func TestStaffInputDiscarded(t *testing.T) {
	t.Parallel()
	t.Run("a new question", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		h.read("1", "")
		next := staffTestQuestion()
		next.id = 2
		h.view.ask(next)
		h.read("\r", "", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("answer %d carried over to a new question", got)
		}
		h.now = h.now.Add(staffReplaceHold)
		h.read("2", "", "\r")
		select {
		case a := <-h.view.answers():
			if a != (staffAnswer{question: 2, option: 2}) {
				t.Errorf("answer %+v", a)
			}
		default:
			t.Error("the new question takes no answer")
		}
	})
	t.Run("just after a replacement", func(t *testing.T) {
		t.Parallel()
		for name, replace := range map[string]func(*staffView){
			"asked":                 func(*staffView) {},
			"withdrawn, then asked": func(v *staffView) { v.withdraw() },
		} {
			h := shownQuestion(t)
			replace(h.view)
			next := staffTestQuestion()
			next.id = 2
			h.view.ask(next)
			h.read("")
			h.now = h.now.Add(staffReplaceHold - time.Millisecond)
			h.read("1", "", "\r")
			if got := h.answer(); got != 0 {
				t.Errorf("%s: answer %d inside the hold", name, got)
			}
			h.now = h.now.Add(time.Millisecond)
			h.read("\r", "1", "", "\r")
			if got := h.answer(); got != 1 {
				t.Errorf("%s: answer %d after the hold, want 1", name, got)
			}
		}
	})
	t.Run("a slow write of a replacement", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		next := staffTestQuestion()
		next.id = 2
		next.question.Text = "Another one?" // so that the screen is written
		h.view.ask(next)
		// The hold counts from the end of the write, not from before it.
		h.out.onWrite = func() { h.now = h.now.Add(staffReplaceHold + time.Millisecond) }
		h.read("", "1", "", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("answer %d inside the hold after a slow write", got)
		}
	})
	t.Run("a withdrawn question", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		h.read("1", "")
		h.view.withdraw()
		h.read("\r", "", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("answer %d for a withdrawn question", got)
		}
	})
	t.Run("the same question redrawn", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		h.read("1", "")
		again := staffTestQuestion()
		again.remaining = 5
		h.view.ask(again)
		h.read("", "\r")
		if got := h.answer(); got != 1 {
			t.Errorf("answer %d, want the typed 1 kept", got)
		}
	})
	t.Run("not relayed", func(t *testing.T) {
		t.Parallel()
		h := newStaffViewHarness(t)
		q := staffTestQuestion()
		q.relayable = false
		h.view.ask(q)
		h.read("", "1", "", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("answer %d for a question that is not relayed", got)
		}
	})
	t.Run("too small, then large", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		h.term.size.Rows = 5
		h.read("", "1", "", "\r")
		h.term.size.Rows = 40
		h.read("\r", "", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("answer %d from keys typed while nothing was accepted", got)
		}
	})
	t.Run("typed, then too small", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		h.read("1", "")
		h.term.size.Rows = 5
		h.read("")
		h.term.size.Rows = 40
		h.read("", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("answer %d from keys typed before nothing was accepted", got)
		}
	})
	t.Run("a new question while the old one is on screen", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		next := staffTestQuestion()
		next.id = 2
		h.view.ask(next)
		// The keys are read after the hold has ended, so only the rule for
		// keys queued before the question was written drops them.
		h.term.onRead = func() { h.now = h.now.Add(staffReplaceHold) }
		h.read("2", "", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("answer %d from keys typed before the new question was written", got)
		}
	})
	t.Run("an answer not yet taken is replaced", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		h.read("1", "", "\r")
		next := staffTestQuestion()
		next.id = 2
		h.view.ask(next)
		h.read("")
		h.now = h.now.Add(staffReplaceHold)
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.read("1", "", "\r")
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the loop blocked on the answer not taken")
		}
		if got := <-h.view.answers(); got.question != 2 {
			t.Errorf("the answer is of question %d, want 2", got.question)
		}
	})
	t.Run("the question changes during a read", func(t *testing.T) {
		t.Parallel()
		for name, change := range map[string]func(*staffView){
			"replaced":  func(v *staffView) { q := staffTestQuestion(); q.id = 2; v.ask(q) },
			"withdrawn": func(v *staffView) { v.withdraw() },
			"not relayed": func(v *staffView) {
				q := staffTestQuestion()
				q.relayable = false
				v.ask(q)
			},
		} {
			h := shownQuestion(t)
			h.read("1", "")
			h.term.onRead = func() { change(h.view) }
			h.read("\r")
			if got := h.answer(); got != 0 {
				t.Errorf("%s: answer %d for a question no longer shown", name, got)
			}
		}
	})
	t.Run("the question changes under one number", func(t *testing.T) {
		t.Parallel()
		for name, change := range map[string]func(*staffQuestion){
			"label":  func(q *staffQuestion) { q.question.Options[0].Label = "Delete everything" },
			"text":   func(q *staffQuestion) { q.question.Text = "Delete it all?" },
			"notice": func(q *staffQuestion) { q.notice = staffNoticeLockBusy },
			"pane":   func(q *staffQuestion) { q.pane = PaneID{id: "w1-9"} },
			"agent":  func(q *staffQuestion) { q.agent = paneinput.AgentOpenCode },
		} {
			h := shownQuestion(t)
			h.read("1", "")
			changed := staffTestQuestion()
			change(&changed)
			h.view.ask(changed)
			h.read("\r", "", "\r")
			if got := h.answer(); got != 0 {
				t.Errorf("%s: answer %d typed before the question changed", name, got)
			}
		}
	})
	t.Run("asked again with a notice", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		h.read("1", "", "\r")
		if h.answer() != 1 {
			t.Fatal("no answer")
		}
		again := staffTestQuestion()
		again.id, again.notice = 2, staffNoticeLockBusy
		h.view.ask(again)
		h.read("")
		h.now = h.now.Add(staffReplaceHold)
		h.read("1", "", "\r")
		if got := h.answer(); got != 1 {
			t.Errorf("answer %d after the question was asked again, want 1", got)
		}
	})
	t.Run("a write that fails after the question was shown", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		h.read("1", "")
		h.out.err = errors.New("gone")
		next := staffTestQuestion()
		next.id = 2
		h.view.ask(next)
		h.read("", "1", "", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("answer %d to a question never written", got)
		}
	})
	t.Run("small, then large", func(t *testing.T) {
		t.Parallel()
		h := newStaffViewHarness(t)
		h.term.size.Rows = 5
		h.view.ask(staffTestQuestion())
		h.read("")
		h.term.size.Rows = 40
		h.read("1", "", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("answer %d from a key queued before the question fit", got)
		}
		h.read("1", "", "\r")
		if got := h.answer(); got != 1 {
			t.Errorf("answer %d once the screen is wide again, want 1", got)
		}
	})
	t.Run("after an answer", func(t *testing.T) {
		t.Parallel()
		h := shownQuestion(t)
		h.read("1", "", "\r")
		if h.answer() != 1 {
			t.Fatal("no answer")
		}
		h.read("", "2", "", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("a second answer %d to one question", got)
		}
	})
}

// TestStaffViewOpenFails: a terminal that cannot be set is restored, and
// finish then leaves it alone.
func TestStaffViewOpenFails(t *testing.T) {
	t.Parallel()
	term := &fakeStaffTerm{enterErr: errors.New("no terminal")}
	out := &writeLog{}
	view := newStaffView(term, out, func() time.Time { return staffTestNow }, func(time.Duration) {})
	if err := view.start(spawnPlain); !errors.Is(err, term.enterErr) {
		t.Fatalf("start: %v", err)
	}
	view.finish(staffEnding{})
	if term.restored != 1 || len(out.writes) != 1 || strings.Contains(out.writes[0], leaveAltScreen) {
		t.Errorf("restored %d, writes %q", term.restored, out.writes)
	}
}

// TestStaffViewRedraw: the screen is opened once, redrawn in one write when
// it changes or a second passes, and a read that returns at once is paced.
func TestStaffViewRedraw(t *testing.T) {
	t.Parallel()
	h := newStaffViewHarness(t)
	h.view.progress(staffTestProgress())
	h.read("")
	if len(h.out.writes) != 2 || h.out.writes[0] != enterAltScreen || h.term.entered != 1 {
		t.Fatalf("writes %q, entered %d", h.out.writes, h.term.entered)
	}
	assertHas(t, h.out.writes[1], cursorHome, "PR #1234", clearBelow)
	// Nothing is cleared after the last line, which may fill the width.
	if strings.HasSuffix(h.out.writes[1], clearBelow) {
		t.Errorf("the screen is cleared after the last line: %q", h.out.writes[1])
	}
	h.read("")
	if len(h.out.writes) != 2 {
		t.Errorf("an unchanged screen was redrawn: %d writes", len(h.out.writes))
	}
	h.now = h.now.Add(time.Second)
	h.read("")
	if len(h.out.writes) != 3 {
		t.Errorf("after a second: %d writes, want 3", len(h.out.writes))
	}
	h.view.progress(staffProgressState{pr: 9})
	h.read("")
	if len(h.out.writes) != 4 {
		t.Errorf("after a change: %d writes, want 4", len(h.out.writes))
	}
	for _, tc := range []struct {
		name string
		err  error
	}{{"no input", nil}, {"a failed read", errors.New("gone")}} {
		h.slept, h.term.readErr = nil, tc.err
		h.read("")
		if len(h.slept) != 1 || h.slept[0] != staffReadPause {
			t.Errorf("%s: slept %v, want one pause", tc.name, h.slept)
		}
	}
}

// TestStaffViewFinish: the alternate screen is left and the terminal restored
// before the last list, the result, and the record's fate are written.
func TestStaffViewFinish(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		end  staffEnding
		want []string
	}{
		"ended": {
			staffEnding{exit: StaffExitEnded, prState: PRStateMerged, record: staffRecordReleased},
			[]string{staffBeforeCheckName, "PR #1234 はマージされました", staffTextRecordDone},
		},
		"stopped": {
			staffEnding{exit: StaffExitStopped, stop: StaffStopConflict, record: staffRecordLeft, detail: "d\x1b[2J", remaining: []PaneID{{id: "w1-3"}}},
			[]string{staffBeforeCheckName, stopTexts[StaffStopConflict].reason, stopTexts[StaffStopConflict].remedy, `d\x1b[2J`, "w1-3", staffTextRecordKept},
		},
		"stopped with its own remedy": {
			staffEnding{exit: StaffExitStopped, stop: StaffStopNoPane, remedy: staffRemedyMergeGatePane, record: staffRecordReleased},
			[]string{"/runpr 1234 を自分で"},
		},
		"refused": {
			staffEnding{exit: StaffExitRefused, refusal: &staffRefusal{
				kind: staffRefusalStartConditions, failed: []StaffStartFailure{{Condition: 1, Reason: "pr_not_open"}},
				unchecked: []int{4, 5}, paths: []string{"/a/b"}, panes: []PaneID{{id: "w1-4"}}, detail: "gh failed",
			}, record: staffRecordNotCreated},
			[]string{staffTextEndRefused, "条件 1: PR が開いている（pr_not_open）", "4（", "5（", "/a/b", "w1-4", "gh failed"},
		},
		"closed": {
			staffEnding{exit: StaffExitEnded, prState: PRStateClosed},
			[]string{"PR #1234 はマージされずに閉じられました"},
		},
		"released": {
			staffEnding{exit: StaffExitReleased, record: staffRecordReleased, remaining: []PaneID{{id: "w1-5"}}},
			[]string{staffTextEndReleased, "w1-5", staffTextRecordDone},
		},
		"failure": {
			staffEnding{record: staffRecordNotCreated, detail: "boom"},
			[]string{staffTextEndFailure, "boom", staffTextRecordNone},
		},
	} {
		h := newStaffViewHarness(t)
		h.view.progress(staffTestProgress())
		h.read("")
		h.view.finish(tc.end)
		h.view.finish(tc.end)
		n := len(h.out.writes)
		if n < 2 || h.out.writes[n-2] != leaveAltScreen || h.term.restored != 1 {
			t.Fatalf("%s: the screen was not left once before the result: %q restored %d", name, h.out.writes, h.term.restored)
		}
		assertHas(t, h.out.writes[n-1], tc.want...)
	}
}

// frameSignal is a writeLog that reports the first frame written.
type frameSignal struct {
	writeLog
	drawn chan struct{}
}

func (w *frameSignal) Write(p []byte) (int, error) {
	n, err := w.writeLog.Write(p)
	if strings.HasPrefix(string(p), cursorHome) {
		select {
		case w.drawn <- struct{}{}:
		default:
		}
	}
	return n, err
}

// TestStaffViewLoop: a started view draws by itself, and finish ends the loop
// before it leaves the screen.
func TestStaffViewLoop(t *testing.T) {
	t.Parallel()
	term := &fakeStaffTerm{size: terminal.Size{Columns: 100, Rows: 40}}
	out := &frameSignal{drawn: make(chan struct{}, 1)}
	view := newStaffView(term, out, func() time.Time { return staffTestNow }, func(time.Duration) {})
	if err := view.start(spawnPlain); err != nil {
		t.Fatal(err)
	}
	select {
	case <-out.drawn:
	case <-time.After(10 * time.Second):
		t.Error("the loop drew nothing")
	}
	view.finish(staffEnding{exit: StaffExitReleased})
	n := len(out.writes)
	if n < 4 || out.writes[0] != enterAltScreen || !strings.HasPrefix(out.writes[1], cursorHome) || out.writes[n-2] != leaveAltScreen {
		t.Errorf("writes %q", out.writes)
	}
}

// TestStaffViewShowsStatus: a new status redraws the screen, keeps the input
// typed so far, and its removal takes the lines away.
func TestStaffViewShowsStatus(t *testing.T) {
	t.Parallel()
	h := shownQuestion(t)
	h.read("1")
	status := staffStatus{pr: PRStateOpen, threadsRead: true, ci: staffCIPassed}
	h.view.showStatus(&status)
	status.ci = staffCIFailed // the view keeps its own copy
	h.read("")
	last := func() string { return h.out.writes[len(h.out.writes)-1] }
	assertHas(t, last(), "CI: 成功")
	h.view.showStatus(nil)
	h.read("")
	if strings.Contains(last(), "CI: ") {
		t.Errorf("the status stays after its removal:\n%s", last())
	}
	h.read("", "\r")
	if got := h.answer(); got != 1 {
		t.Errorf("answer %d, want the input typed before the redraws", got)
	}
}

// TestStaffViewResume: after a suspension the screen is opened again without
// the question shown before, and an answer nobody took, or a number typed for
// that question, settles nothing.
func TestStaffViewResume(t *testing.T) {
	t.Parallel()
	for name, typed := range map[string][]string{
		"an answer nobody took": {"1", "", "\r"},
		"a number typed":        {"1", ""},
	} {
		h := shownQuestion(t)
		h.read(typed...)
		written := len(h.out.writes)
		h.view.resume()
		h.read("", "\r")
		if got := h.answer(); got != 0 {
			t.Errorf("%s: answered %d", name, got)
		}
		drawn := h.out.writes[written:]
		if len(drawn) < 2 || drawn[0] != enterAltScreen || strings.Contains(drawn[1], staffTextPrompt) {
			t.Errorf("%s: wrote %q", name, drawn)
		}
	}
}

// TestStaffViewInBackground: while another process group has the terminal the
// view neither writes, even when a redraw is due, nor reads, and paces itself.
func TestStaffViewInBackground(t *testing.T) {
	t.Parallel()
	h := shownQuestion(t)
	written := len(h.out.writes)
	h.slept = nil
	h.term.away = true
	h.now = h.now.Add(staffRedrawEvery)
	h.read("1")
	if len(h.out.writes) != written || h.term.next != "1" || len(h.slept) != 1 {
		t.Errorf("wrote %q, left %q, slept %v", h.out.writes[written:], h.term.next, h.slept)
	}
	h.term.away = false
	h.view.step()
	if len(h.out.writes) == written || h.term.next != "" {
		t.Errorf("back in the foreground: wrote %q, left %q", h.out.writes[written:], h.term.next)
	}
}

// TestStaffViewPause: a pause takes effect even when its caller gave up
// waiting for a loop stuck in a write, and a pause that must leave the
// alternate screen does so after one that did not.
func TestStaffViewPause(t *testing.T) {
	t.Parallel()
	start := func(out *writeLog) (*staffView, func(string) int) {
		view := newStaffView(&fakeStaffTerm{size: terminal.Size{Columns: 100, Rows: 40}}, out, time.Now, time.Sleep)
		if err := view.start(spawnPlain); err != nil {
			t.Fatal(err)
		}
		return view, out.count
	}
	t.Run("stuck in a write", func(t *testing.T) {
		t.Parallel()
		stuck, release := make(chan struct{}), make(chan struct{})
		view, count := start(&writeLog{onWrite: func() { close(stuck); <-release }})
		<-stuck
		view.pause(true, 0)
		close(release)
		terminaltestutil.WaitFor(t, "the original screen", func() bool { return count(leaveAltScreen) == 1 })
		view.resume()
		terminaltestutil.WaitFor(t, "the screen anew", func() bool { return count(enterAltScreen) == 2 })
		view.finish(staffEnding{})
	})
	t.Run("leaving later", func(t *testing.T) {
		t.Parallel()
		view, count := start(&writeLog{})
		terminaltestutil.WaitFor(t, "the screen", func() bool { return count(enterAltScreen) == 1 })
		view.pause(false, longLimit)
		if n := count(leaveAltScreen); n != 0 {
			t.Errorf("left the alternate screen %d times", n)
		}
		view.pause(true, longLimit)
		if n := count(leaveAltScreen); n != 1 {
			t.Errorf("left the alternate screen %d times", n)
		}
		view.finish(staffEnding{})
	})
	t.Run("a loop that ended", func(t *testing.T) {
		t.Parallel()
		term := &fakeStaffTerm{size: terminal.Size{Columns: 100, Rows: 40}, onRead: func() { panic("broken loop") }}
		view := newStaffView(term, &writeLog{}, time.Now, time.Sleep)
		if err := view.start(func(f func()) {
			go func() {
				defer func() { _ = recover() }()
				f()
			}()
		}); err != nil {
			t.Fatal(err)
		}
		<-view.done
		paused := make(chan struct{})
		go func() { view.pause(true, longLimit); close(paused) }()
		select {
		case <-paused:
		case <-time.After(longLimit / 2):
			t.Error("waited for a loop that panicked")
		}
	})
}
