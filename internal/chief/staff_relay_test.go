//go:build test && unix

package chief

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// relayWorld runs one staffRelay against simulated panes and a fake display.
// The human started the tool 950 in the shell 800 of pane w1:p9; w1:p1 and
// w1:p2 are the workers. The hooks run in the relay's goroutine.
type relayWorld struct {
	*sendWorld
	relay *staffRelay
	job   *staffJob
	// events are what happened, in order: "wait", "ask <id> <pane>",
	// "withdraw", and "key <pane> <key>".
	events []string
	asked  []staffQuestion
	// onAsk runs after each question shown, onPoll at the start of each wait.
	onAsk     func(q staffQuestion)
	onPoll    func(n int)
	polls     int
	answersCh chan staffAnswer
	// staffAgent is the agent Herdr reports in the staff pane.
	staffAgent string
}

// relayScreenRead is the command that reads the screen of w1:p1.
const relayScreenRead = "herdr agent read w1:p1 --source visible --lines 200 --format ansi"

// relayPolls is more polls than any test needs.
const relayPolls = 30

// newRelayWorld asks the question of sample in w1:p1, a pane of kind, unless
// sample is empty. w1:p2 is an idle Claude Code pane.
func newRelayWorld(t *testing.T, kind, sample string) *relayWorld {
	t.Helper()
	sw := newSendWorld(t)
	tree := sw.addTask(fakeWorkspace{ID: "w1", Label: "ws", Branch: taskBranch}, kind, "claude")
	if sample != "" {
		sw.ask(sw.firstPane(), sample)
	}
	deps := sw.finish()
	w := &relayWorld{sendWorld: sw, job: newStaffJob(longLimit), answersCh: make(chan staffAnswer, 8)}
	w.job.settle = 0
	w.rec.replyFunc("herdr pane list", func() reply {
		panes := []fakePane{{Pane: "w1:p9", Tab: "w1:t1", Workspace: "w1", Dir: tree, Agent: w.staffAgent}}
		for _, id := range []string{"w1:p1", "w1:p2"} {
			panes = append(panes, fakePane{Pane: id, Tab: "w1:t1", Workspace: "w1", Dir: tree, Agent: "claude"})
		}
		return reply{out: paneListOutput(panes)}
	})
	w.rec.reply("herdr pane process-info --pane w1:p9", processInfoOutput("w1:p9", 800, 950, 950))
	w.rec.reply("herdr pane process-info --pane w1:p1", processInfoOutput("w1:p1", 810, 910, 910))
	w.rec.reply("herdr pane process-info --pane w1:p2", processInfoOutput("w1:p2", 820, 820, 820))
	w.rec.reply("/bin/ps -A -o pid=,ppid=", []byte(callerPS))
	w.keyReact = func(p *simPane, key string) error {
		w.events = append(w.events, "key "+p.Pane+" "+key)
		return w.realKeyReact(p, key)
	}
	records, err := deps.Store.Records(Worktree{path: tree})
	if err != nil {
		t.Fatal(err)
	}
	writeStaffFile(t, records, staffActiveFile, validStaffActiveJSON("w1:p9", 950))
	caller := staffCaller{process: staffProcess{pane: PaneID{id: "w1:p9"}, pgid: 950}, workspace: "w1"}
	writer, err := NewStaffPaneWriter(deps.Cmds, caller, "w1")
	if err != nil {
		t.Fatal(err)
	}
	w.relay = &staffRelay{
		deps: deps, job: w.job, view: relayDisplay{w: w}, work: newStaffWork(), caller: caller, records: records, runID: testStaffRunID, writer: writer,
		ancestry: staffAncestry{herdr: NewHerdr(deps.Cmds), parents: psParents(deps.Cmds), ppid: 800, self: 950},
		tree:     Worktree{path: tree},
		recordWait: func(context.Context) error {
			w.events = append(w.events, "wait")
			return nil
		},
		after: w.after,
	}
	return w
}

// after ends a wait once every answer given so far was taken.
func (w *relayWorld) after(time.Duration) <-chan time.Time {
	if w.polls++; w.polls > relayPolls {
		w.job.halt(errInjected) // the test's expectation fails, not its time limit
	}
	if w.onPoll != nil {
		w.onPoll(w.polls)
	}
	ended := make(chan time.Time, 1)
	go func() {
		for len(w.answersCh) > 0 {
			time.Sleep(time.Millisecond)
		}
		ended <- time.Time{}
	}()
	return ended
}

// relayDisplay is the display of a relayWorld. Its staffFrontend is nil: the
// relay uses only the methods below.
type relayDisplay struct {
	staffFrontend
	w *relayWorld
}

func (d relayDisplay) ask(q staffQuestion) {
	w := d.w
	w.asked = append(w.asked, q)
	w.events = append(w.events, fmt.Sprintf("ask %d %s", q.id, q.pane))
	if w.onAsk != nil {
		w.onAsk(q)
	}
}
func (d relayDisplay) withdraw()                   { d.w.events = append(d.w.events, "withdraw") }
func (d relayDisplay) answers() <-chan staffAnswer { return d.w.answersCh }

// question makes pane show the question of sample.
func (w *relayWorld) question(pane, sample string) { w.ask(w.byPane[pane], sample) }

// leaves makes pane p work on, as after an answer typed in it.
func (w *relayWorld) leaves(pane string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.realKeyReact(w.byPane[pane], ""); err != nil {
		w.t.Error(err)
	}
}

// answerFirst answers option to the first question shown.
func (w *relayWorld) answerFirst(option int) {
	w.onAsk = func(q staffQuestion) {
		if q.id == 1 {
			w.answersCh <- staffAnswer{question: 1, option: option}
		}
	}
}

// run runs the relay and checks its end.
func (w *relayWorld) run(want staffRelayEndKind) staffRelayEnd {
	w.t.Helper()
	end := w.relay.run()
	if end.kind != want {
		w.t.Fatalf("end = %+v after %v; want kind %d", end, w.events, want)
	}
	return end
}

// shown returns the i-th question shown.
func (w *relayWorld) shown(i int) staffQuestion {
	w.t.Helper()
	if i >= len(w.asked) {
		w.t.Fatalf("%d questions were shown after %v, want more than %d", len(w.asked), w.events, i)
	}
	return w.asked[i]
}

// wantShown checks the numbers and the notices of the questions shown, one for
// each number.
func (w *relayWorld) wantShown(want map[int]staffNotice) {
	w.t.Helper()
	got := map[int]staffNotice{}
	for _, q := range w.asked {
		if was, ok := got[q.id]; ok && was != q.notice {
			w.t.Errorf("question %d was shown with notices %d and %d", q.id, was, q.notice)
		}
		got[q.id] = q.notice
	}
	if !maps.Equal(got, want) {
		w.t.Errorf("questions and notices = %v, want %v", got, want)
	}
}

// wantKeys checks the keys pressed.
func (w *relayWorld) wantKeys(want ...string) {
	w.t.Helper()
	if got := w.rec.keys(); !slices.Equal(got, want) {
		w.t.Errorf("keys = %q, want %q", got, want)
	}
}

// wantWork checks the work left in w1:p1; none when want is nil.
func (w *relayWorld) wantWork(want *staffWorkState) {
	w.t.Helper()
	got, ok := w.relay.work.panes[PaneID{id: "w1:p1"}]
	if ok != (want != nil) || ok && got.state != *want {
		w.t.Errorf("work = %+v, %v; want %v", got, ok, want)
	}
}

// TestStaffRelaySendsChosenOption checks one answer from the question to the
// return to the wait: the question and the text above it are shown, the key of
// the option is pressed once, the pane has work left, and no record changes.
func TestStaffRelaySendsChosenOption(t *testing.T) {
	t.Parallel()
	for kind, sample := range map[string]string{"claude": "claude-question-single.ansi", "opencode": "opencode-question-single.ansi"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, kind, sample)
			w.answerFirst(2)
			// Taking the exclusion for the first time makes its own file.
			w.locked(func(*HeldWorkspace) error { return nil })
			before := recordsSnapshot(t, w.relay.records)
			w.run(staffRelayNoQuestion)
			if want := []string{"wait", "ask 1 w1:p1", "key w1:p1 2", "withdraw", "withdraw"}; !slices.Equal(w.events, want) {
				t.Errorf("events = %q, want %q", w.events, want)
			}
			q := w.shown(0)
			if !q.relayable || q.question.Text == "" || len(q.question.Options) == 0 || q.remaining != 0 || q.notice != staffNoticeNone {
				t.Errorf("shown = %+v; want an answerable question", q)
			}
			if state, _ := q.above.displayRows(); state == aboveUnreadable {
				t.Error("the text above the question was not read")
			}
			w.wantWork(new(staffWorkStarted))
			if w.relay.work.panes[q.pane].sent.IsZero() {
				t.Error("the time of the key is not kept")
			}
			if after := recordsSnapshot(t, w.relay.records); !maps.Equal(before, after) {
				t.Error("a record changed")
			}
		})
	}
}

// TestStaffRelayWritesWaitFirst checks that nothing is shown when the wait
// record cannot be written, and that none is written without a question.
func TestStaffRelayWritesWaitFirst(t *testing.T) {
	t.Parallel()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	w.relay.recordWait = func(context.Context) error { return errInjected }
	if end := w.run(staffRelayFailed); !errors.Is(end.err, errInjected) {
		t.Errorf("err = %v, want the record's", end.err)
	}
	if len(w.asked) != 0 {
		t.Errorf("shown = %+v, want nothing", w.asked)
	}

	// Nobody is stopped on a question: nothing to record.
	w = newRelayWorld(t, "claude", "")
	w.run(staffRelayNoQuestion)
	if slices.Contains(w.events, "wait") {
		t.Error("a wait was recorded without a question")
	}
}

// TestStaffRelayRechecksCaller checks that an answer is not sent, and the
// relay ends, when the caller or the run cannot be confirmed right before the
// key, a single failed read included.
func TestStaffRelayRechecksCaller(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(w *relayWorld)
		want   staffRelayEndKind
		reason error
	}{
		"an agent in the staff pane": {func(w *relayWorld) { w.staffAgent = "claude" }, staffRelayCallerRefused, errNotStaffPane},
		"one failed read": {func(w *relayWorld) {
			failed := false
			w.rec.replyFunc("herdr pane process-info --pane w1:p9", func() reply {
				if !failed {
					failed = true
					return reply{err: errInjected}
				}
				return reply{out: processInfoOutput("w1:p9", 800, 950, 950)}
			})
		}, staffRelayCallerRefused, errNotStaffPane},
		"the run was released": {func(w *relayWorld) {
			w.locked(func(held *HeldWorkspace) error { return held.RemoveStaffActive() })
		}, staffRelayRunChanged, errStaffRunChanged},
		"an unreadable run": {func(w *relayWorld) {
			writeStaffFile(w.t, w.relay.records, staffActiveFile, []byte("{bad"))
		}, staffRelayRunChanged, errRecord},
		"another run": {func(w *relayWorld) { w.relay.runID = "another" }, staffRelayRunChanged, errStaffRunChanged},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, "claude", "claude-question-single.ansi")
			w.answerFirst(1)
			answer := w.onAsk
			w.onAsk = func(q staffQuestion) { c.change(w); answer(q) }
			if end := w.run(c.want); !errors.Is(end.err, c.reason) {
				t.Errorf("err = %v, want %v", end.err, c.reason)
			}
			w.wantKeys()
			w.wantWork(nil)
		})
	}
}

// locked runs do under the worktree's exclusion.
func (w *relayWorld) locked(do func(*HeldWorkspace) error) {
	held, err := w.relay.records.Lock()
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	if err := do(held); err != nil {
		w.t.Fatal(err)
	}
}

// TestStaffRelayInterruptedDuringKey suspends or stops the process while herdr
// presses the key: the relay ends with the pane's work unknown and presses
// nothing again, and the worktree's exclusion is free while it stands by.
func TestStaffRelayInterruptedDuringKey(t *testing.T) {
	t.Parallel()
	for name, interrupt := range map[string]func(w *relayWorld){
		"stopped": func(w *relayWorld) { w.job.halt(errStaffHumanStop) },
		"suspended": func(w *relayWorld) {
			w.job.hold()
			go func() {
				defer w.job.release()
				for !w.job.standsBy() {
					time.Sleep(time.Millisecond)
				}
				held, err := w.relay.records.Lock()
				if err != nil {
					w.t.Errorf("the exclusion while it stands by: %v", err)
					return
				}
				_ = held.Close()
			}()
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, "claude", "claude-question-single.ansi")
			w.answerFirst(1)
			w.keyReact = func(p *simPane, key string) error {
				interrupt(w)
				return w.realKeyReact(p, key)
			}
			if end := w.run(staffRelayInterrupted); !errors.Is(end.err, errStaffSendCut) {
				t.Errorf("err = %v, want errStaffSendCut", end.err)
			}
			w.wantKeys("w1:p1 1")
			w.wantWork(new(staffWorkUnknown))
		})
	}
}

// TestStaffRelaySuspendedBeforeKey suspends the process during the checks
// before the key, and later while the question waits: nothing was sent, and the
// question is shown again under a new number each time.
func TestStaffRelaySuspendedBeforeKey(t *testing.T) {
	t.Parallel()
	question := readScreenSample(t, "claude-question-single.ansi")
	for name, c := range map[string]struct{ line, out string }{
		"in the caller's check":            {"/bin/ps -A -o pid=,ppid=", callerPS},
		"in the last read of the question": {relayScreenRead, question},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkSuspendedBeforeKey(t, c.line, []byte(c.out))
		})
	}
}

// checkSuspendedBeforeKey suspends the process in the first run of line, which
// prints out, after an answer.
func checkSuspendedBeforeKey(t *testing.T, line string, out []byte) {
	t.Helper()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	w.answerFirst(1)
	answer := w.onAsk
	suspend := func() { w.job.hold(); w.job.release() }
	due := false
	w.onAsk = func(q staffQuestion) { due = q.id == 1; answer(q) }
	w.rec.replyFunc(line, func() reply {
		if due {
			due = false
			suspend()
			return reply{err: errInjected}
		}
		return reply{out: out}
	})
	w.onPoll = func(int) {
		switch w.asked[len(w.asked)-1].id {
		case 2:
			suspend()
		case 3:
			w.leaves("w1:p1")
		}
	}
	w.run(staffRelayNoQuestion)
	w.wantShown(map[int]staffNotice{1: staffNoticeNone, 2: staffNoticeNotSent, 3: staffNoticeNone})
	w.wantKeys()
	w.wantWork(nil)
}

// TestStaffRelayQuestionChanged checks the question that changed or went away
// before the key, and the one that changed while it waits for an answer.
func TestStaffRelayQuestionChanged(t *testing.T) {
	t.Parallel()
	const other = "claude-question-no-description.ansi"
	t.Run("changed before the key", func(t *testing.T) {
		t.Parallel()
		w := newRelayWorld(t, "claude", "claude-question-single.ansi")
		w.answerFirst(1)
		answer := w.onAsk
		w.onAsk = func(q staffQuestion) {
			if q.id == 1 {
				w.question("w1:p1", other)
				answer(q)
				return
			}
			w.leaves("w1:p1")
		}
		w.run(staffRelayNoQuestion)
		w.wantShown(map[int]staffNotice{1: staffNoticeNone, 2: staffNoticeQuestionChanged})
		if slices.Equal(w.shown(0).question.Options, w.shown(1).question.Options) {
			t.Error("the old question was shown again")
		}
		w.wantKeys()
		w.wantWork(nil)
	})
	t.Run("gone before the key", func(t *testing.T) {
		t.Parallel()
		w := newRelayWorld(t, "claude", "claude-question-single.ansi")
		w.answerFirst(1)
		answer := w.onAsk
		w.onAsk = func(q staffQuestion) { w.leaves("w1:p1"); answer(q) }
		w.run(staffRelayNoQuestion)
		if want := []string{"wait", "ask 1 w1:p1", "withdraw"}; !slices.Equal(w.events, want) {
			t.Errorf("events = %q, want %q", w.events, want)
		}
		w.wantKeys()
	})
	t.Run("a read before the key failed", func(t *testing.T) {
		t.Parallel()
		w := newRelayWorld(t, "claude", "claude-question-single.ansi")
		failing := false
		w.rec.replyFunc(relayScreenRead, func() reply {
			if failing {
				return reply{err: errInjected}
			}
			return reply{out: []byte(readScreenSample(t, "claude-question-single.ansi"))}
		})
		w.onAsk = func(q staffQuestion) {
			if q.id == 1 {
				failing = true
				w.answersCh <- staffAnswer{question: 1, option: 1}
				return
			}
			w.leaves("w1:p1")
		}
		w.onPoll = func(n int) {
			if n == 2 {
				failing = false
			}
		}
		w.run(staffRelayNoQuestion)
		w.wantShown(map[int]staffNotice{1: staffNoticeNone, 2: staffNoticeNotSent})
		w.wantKeys()
	})
}

// TestStaffRelayDropsOldAnswer checks that an answer to a question no longer
// shown is not used for the one that replaced it.
func TestStaffRelayDropsOldAnswer(t *testing.T) {
	t.Parallel()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	w.onAsk = func(q staffQuestion) {
		if q.id == 2 {
			w.answersCh <- staffAnswer{question: 1, option: 1}
		}
	}
	w.onPoll = func(n int) {
		switch n {
		case 1:
			w.question("w1:p1", "claude-question-no-description.ansi")
		case 3:
			w.leaves("w1:p1")
		}
	}
	w.run(staffRelayNoQuestion)
	w.wantShown(map[int]staffNotice{1: staffNoticeNone, 2: staffNoticeQuestionChanged})
	w.wantKeys()
}

// TestStaffRelayUnknownSend checks that a key that may have arrived ends the
// relay with the pane's work unknown, and is not pressed again.
func TestStaffRelayUnknownSend(t *testing.T) {
	t.Parallel()
	for name, react := range map[string]func(*simPane, string) error{
		"herdr failed":            func(*simPane, string) error { return errInjected },
		"the question never left": func(*simPane, string) error { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, "claude", "claude-question-single.ansi")
			w.answerFirst(1)
			w.keyReact = react
			if end := w.run(staffRelayUnknownSend); !errors.Is(end.err, errRelayUnknown) {
				t.Errorf("err = %v, want errRelayUnknown", end.err)
			}
			w.wantKeys("w1:p1 1")
			w.wantWork(new(staffWorkUnknown))
		})
	}
}

// TestStaffRelayNotSent checks the answers refused with nothing sent: one the
// worktree's exclusion held back, and an option that is not answered here. The
// question is shown again and takes another answer.
func TestStaffRelayNotSent(t *testing.T) {
	t.Parallel()
	t.Run("the exclusion is busy", func(t *testing.T) {
		t.Parallel()
		w := newRelayWorld(t, "claude", "claude-question-single.ansi")
		var held *HeldWorkspace
		w.onAsk = func(q staffQuestion) {
			var err error
			if q.id == 1 {
				held, err = w.relay.records.Lock()
			} else {
				err = held.Close()
			}
			if err != nil {
				t.Error(err)
			}
			w.answersCh <- staffAnswer{question: q.id, option: q.id}
		}
		w.run(staffRelayNoQuestion)
		w.wantShown(map[int]staffNotice{1: staffNoticeNone, 2: staffNoticeLockBusy})
		w.wantKeys("w1:p1 2")
	})
	t.Run("an option not in the question", func(t *testing.T) {
		t.Parallel()
		w := newRelayWorld(t, "claude", "claude-question-single.ansi")
		w.onAsk = func(q staffQuestion) {
			w.answersCh <- staffAnswer{question: q.id, option: map[int]int{1: 9, 2: 1}[q.id]}
		}
		w.run(staffRelayNoQuestion)
		w.wantShown(map[int]staffNotice{1: staffNoticeNone, 2: staffNoticeNotSent})
		w.wantKeys("w1:p1 1")
	})
}

// TestStaffRelayBlockedKinds checks each reason a question is not relayed: the
// reason and the pane are shown, an answer sends nothing, and the last two are
// told without reading the screen.
func TestStaffRelayBlockedKinds(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		sample string
		change func(p *simPane)
		want   relayBlockKind
		unread bool
	}{
		"permission":       {sample: "claude-permission-current.ansi", want: relayBlockPermissionPrompt},
		"several options":  {sample: "claude-question-multi.ansi", want: relayBlockMultiSelect},
		"tabs":             {sample: "claude-question-tabs.ansi", want: relayBlockTabbed},
		"no question read": {sample: "claude-working.ansi", want: relayBlockUnreadable},
		"another agent": {
			sample: "claude-question-single.ansi", want: relayBlockUnhandledAgent, unread: true,
			change: func(p *simPane) { p.Kind, p.Session = "codex", "" },
		},
		"outside the root": {
			sample: "claude-question-single.ansi", want: relayBlockOutsideRoot, unread: true,
			change: func(p *simPane) { p.Dir += "/docs" },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, "claude", c.sample)
			if c.change != nil {
				c.change(w.firstPane())
			}
			w.answerFirst(1)
			w.onPoll = func(n int) {
				if n == 2 {
					w.leaves("w1:p1")
				}
			}
			w.run(staffRelayNoQuestion)
			w.wantShown(map[int]staffNotice{1: staffNoticeNone})
			if q := w.shown(0); q.relayable || q.blocked != c.want || q.pane.String() != "w1:p1" {
				t.Errorf("shown = %+v; want blocked kind %d in w1:p1", q, c.want)
			}
			w.wantKeys()
			read := slices.ContainsFunc(w.rec.recorded(), func(run recordedCall) bool {
				return run.line() == relayScreenRead
			})
			if read == c.unread {
				t.Errorf("the screen was read: %v", read)
			}
		})
	}
}

// TestStaffRelayTwoQuestions checks that two workers' questions are shown one
// at a time with the number of the others, under one wait record, and that a
// question shown is not replaced by one of a pane before it.
func TestStaffRelayTwoQuestions(t *testing.T) {
	t.Parallel()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	w.question("w1:p2", "claude-question-single.ansi")
	w.onAsk = func(q staffQuestion) { w.answersCh <- staffAnswer{question: q.id, option: q.id} }
	w.run(staffRelayNoQuestion)
	want := []string{"wait", "ask 1 w1:p1", "key w1:p1 1", "withdraw", "ask 2 w1:p2", "key w1:p2 2", "withdraw", "withdraw"}
	if !slices.Equal(w.events, want) {
		t.Errorf("events = %q, want %q", w.events, want)
	}
	if w.shown(0).remaining != 1 || w.shown(1).remaining != 0 {
		t.Errorf("remaining = %d, %d; want 1, 0", w.shown(0).remaining, w.shown(1).remaining)
	}

	w = newRelayWorld(t, "claude", "")
	w.question("w1:p2", "claude-question-single.ansi")
	w.onPoll = func(n int) {
		switch n {
		case 1:
			w.question("w1:p1", "claude-question-single.ansi")
		case 2:
			w.leaves("w1:p1")
			w.leaves("w1:p2")
		}
	}
	w.run(staffRelayNoQuestion)
	if want := []string{"wait", "ask 1 w1:p2", "ask 1 w1:p2", "withdraw"}; !slices.Equal(w.events, want) {
		t.Errorf("events = %q, want %q", w.events, want)
	}
	if w.shown(1).remaining != 1 {
		t.Errorf("remaining = %d, want 1", w.shown(1).remaining)
	}
}

// TestStaffRelayRecordsEachWait checks that a question asked after the only one
// was answered is a wait of its own.
func TestStaffRelayRecordsEachWait(t *testing.T) {
	t.Parallel()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	w.onAsk = func(q staffQuestion) { w.answersCh <- staffAnswer{question: q.id, option: 1} }
	w.onPoll = func(n int) {
		if n == 2 {
			w.question("w1:p1", "claude-question-no-description.ansi")
		}
	}
	w.run(staffRelayNoQuestion)
	want := []string{"wait", "ask 1 w1:p1", "key w1:p1 1", "withdraw", "wait", "ask 2 w1:p1", "key w1:p1 1", "withdraw", "withdraw"}
	if !slices.Equal(w.events, want) {
		t.Errorf("events = %q, want %q", w.events, want)
	}
}

// TestStaffRelayRecordsWaitByStateAfterAnswer checks that whether the next
// question is a wait of its own is decided by Herdr's list read after the
// answer: not by the workers waiting when the question was shown, nor by the
// answered one still listed as stopped, and that a failed read records again.
func TestStaffRelayRecordsWaitByStateAfterAnswer(t *testing.T) {
	t.Parallel()
	const single, next = "claude-question-single.ansi", "claude-question-no-description.ansi"
	for name, c := range map[string]struct {
		// others is whether w1:p2 is on a question too; otherLeaves is whether it
		// leaves before the answer to w1:p1 is sent.
		others, otherLeaves bool
		// list replaces the first agent list read after the first key; nil keeps
		// the real one.
		list func(w *relayWorld) reply
		pane string // the pane of the second question
	}{
		"the other left before the answer": {others: true, otherLeaves: true, pane: "w1:p1"},
		"the answered one is still listed": {pane: "w1:p1", list: func(w *relayWorld) reply {
			p := w.firstPane().fakeAgent
			p.Status = "blocked"
			return reply{out: agentListOutput([]fakeAgent{p})}
		}},
		"the list cannot be read": {others: true, pane: "w1:p2", list: func(*relayWorld) reply { return reply{err: errInjected} }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, "claude", single)
			if c.others {
				w.question("w1:p2", single)
			}
			w.onAsk = func(q staffQuestion) {
				if q.id == 1 && c.otherLeaves {
					w.leaves("w1:p2")
				}
				w.answersCh <- staffAnswer{question: q.id, option: 1}
			}
			w.onPoll = func(n int) {
				if n == 2 && c.pane == "w1:p1" {
					w.question("w1:p1", next)
				}
			}
			replaced := c.list == nil
			w.rec.replyFunc("herdr agent list", func() reply {
				w.mu.Lock()
				defer w.mu.Unlock()
				if !replaced && slices.Contains(w.events, "key w1:p1 1") {
					replaced = true
					return c.list(w)
				}
				var agents []fakeAgent
				for _, p := range w.panes {
					agents = append(agents, p.fakeAgent)
				}
				return reply{out: agentListOutput(agents)}
			})
			w.run(staffRelayNoQuestion)
			want := []string{"wait", "ask 1 w1:p1", "key w1:p1 1", "withdraw", "wait", "ask 2 " + c.pane, "key " + c.pane + " 1", "withdraw", "withdraw"}
			if !slices.Equal(w.events, want) {
				t.Errorf("events = %q, want %q", w.events, want)
			}
			if got := w.shown(0).remaining > 0; got != c.others {
				t.Errorf("another question waited when the first was shown: %v, want %v", got, c.others)
			}
		})
	}
}

// TestStaffRelayHerdrFailures checks that the relay ends when Herdr fails
// staffHerdrReadAttempts times in a row, that fewer failures leave the question
// as shown, and that the reads a suspension ended are not counted.
func TestStaffRelayHerdrFailures(t *testing.T) {
	t.Parallel()
	const line = "herdr agent list"
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	list := func() reply {
		p := w.firstPane()
		w.mu.Lock()
		defer w.mu.Unlock()
		return reply{out: agentListOutput([]fakeAgent{p.fakeAgent})}
	}
	reads := 0
	// Read 1 works, 2 and 3 fail, 4 works, 5 to 8 are suspended, and from 9 on
	// all fail.
	w.rec.replyFunc(line, func() reply {
		switch reads++; {
		case reads == 1, reads == 4:
			return list()
		case reads >= 5 && reads <= 8:
			w.job.hold()
			w.job.release()
		}
		return reply{err: errInjected}
	})
	w.run(staffRelayHerdrFailed)
	if want := 8 + staffHerdrReadAttempts; reads != want {
		t.Errorf("the relay ended after %d reads, want %d", reads, want)
	}
	w.wantShown(map[int]staffNotice{1: staffNoticeNone})
}

// TestStaffRelayHerdrFailuresAroundAnswer checks that the failures before a
// sent answer are not counted with those after it.
func TestStaffRelayHerdrFailuresAroundAnswer(t *testing.T) {
	t.Parallel()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	w.onPoll = func(n int) {
		if n == staffHerdrReadAttempts {
			w.answersCh <- staffAnswer{question: 1, option: 1}
		}
	}
	reads := 0
	// Read 1 shows the question, 2 and 3 fail, 4 follows the key, and 5 fails.
	w.rec.replyFunc("herdr agent list", func() reply {
		if reads++; reads == 2 || reads == 3 || reads == 5 {
			return reply{err: errInjected}
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		return reply{out: agentListOutput([]fakeAgent{w.byPane["w1:p1"].fakeAgent})}
	})
	w.run(staffRelayNoQuestion)
	w.wantKeys("w1:p1 1")
	if reads != 6 {
		t.Errorf("Herdr's list was read %d times, want 6", reads)
	}
}

// TestStaffRelayNumbersAcrossRuns checks that an answer left untaken when the
// relay ended is not used for the first question of its next run.
func TestStaffRelayNumbersAcrossRuns(t *testing.T) {
	t.Parallel()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	w.onPoll = func(int) { w.leaves("w1:p1") }
	w.run(staffRelayNoQuestion)
	w.answersCh <- staffAnswer{question: 1, option: 1}
	w.question("w1:p1", "claude-question-single.ansi")
	w.run(staffRelayNoQuestion)
	w.wantShown(map[int]staffNotice{1: staffNoticeNone, 2: staffNoticeNone})
	w.wantKeys()
}

// TestStaffRelayReadsOnlyWorkers checks that a question in staff's own pane, or
// in another workspace at the same root, is neither read nor shown.
func TestStaffRelayReadsOnlyWorkers(t *testing.T) {
	t.Parallel()
	for name, other := range map[string]fakeAgent{
		"staff's own pane":  {Pane: "w1:p9", Workspace: "w1"},
		"another workspace": {Pane: "w2:p1", Workspace: "w2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, "claude", "")
			other.Kind, other.Status, other.Dir, other.Session = "claude", "blocked", w.relay.tree.String(), w.newSession()
			p := &simPane{fakeAgent: other, screen: readScreenSample(t, "claude-question-single.ansi")}
			w.panes = append(w.panes, p)
			w.servePane(p)
			w.run(staffRelayNoQuestion)
			if want := []string{"withdraw"}; !slices.Equal(w.events, want) {
				t.Errorf("events = %q, want %q", w.events, want)
			}
			if slices.ContainsFunc(w.rec.recorded(), func(c recordedCall) bool { return slices.Contains(c.args, other.Pane) }) {
				t.Errorf("herdr was called for pane %s", other.Pane)
			}
		})
	}
}

// TestStaffRelayWaitsAfterKey checks that a poll interval passes between the
// key and the next reading.
func TestStaffRelayWaitsAfterKey(t *testing.T) {
	t.Parallel()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	w.answerFirst(1)
	w.onPoll = func(n int) { w.events = append(w.events, fmt.Sprint("poll ", n)) }
	w.run(staffRelayNoQuestion)
	if want := []string{"wait", "ask 1 w1:p1", "poll 1", "key w1:p1 1", "withdraw", "poll 2", "withdraw"}; !slices.Equal(w.events, want) {
		t.Errorf("events = %q, want %q", w.events, want)
	}
}

// TestStaffRelaySuspendedAfterKey checks that a suspension during the wait
// after the key leaves the rest of the poll interval to wait, that the time
// suspended counts, and that a stop during it ends the relay.
func TestStaffRelaySuspendedAfterKey(t *testing.T) {
	t.Parallel()
	const waited = time.Second
	for name, c := range map[string]struct {
		interrupt func(w *relayWorld)
		waits     []time.Duration // the waits after the key
		want      staffRelayEndKind
	}{
		"a short suspension": {func(w *relayWorld) {
			w.job.hold()
			w.job.release()
		}, []time.Duration{staffPollInterval, staffPollInterval - waited}, staffRelayNoQuestion},
		"a suspension past the interval": {func(w *relayWorld) {
			w.job.hold()
			w.now = w.now.Add(staffPollInterval)
			w.job.release()
		}, []time.Duration{staffPollInterval}, staffRelayNoQuestion},
		"a stop": {func(w *relayWorld) { w.job.halt(errStaffHumanStop) }, []time.Duration{staffPollInterval}, staffRelayInterrupted},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, "claude", "claude-question-single.ansi")
			w.answerFirst(1)
			var waits []time.Duration
			w.relay.after = func(d time.Duration) <-chan time.Time {
				if len(w.rec.keys()) == 0 {
					return w.after(d)
				}
				if waits = append(waits, d); len(waits) > 1 {
					return w.after(d)
				}
				w.now = w.now.Add(waited)
				c.interrupt(w)
				return nil // the interruption alone ends this wait
			}
			w.run(c.want)
			if !slices.Equal(waits, c.waits) {
				t.Errorf("waits after the key = %v, want %v", waits, c.waits)
			}
		})
	}
}

// TestStaffRelayWriterRefuses checks that a key the writer refused leaves the
// pane's work as it was, and that no second answer is taken for the same
// showing of the question while Herdr cannot be read.
func TestStaffRelayWriterRefuses(t *testing.T) {
	t.Parallel()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	refused := 0
	w.relay.writer = keyWriterFunc(func(context.Context, Agent, paneinput.RelayKey) error {
		refused++
		return errWriteRefused
	})
	pane, sent := PaneID{id: "w1:p1"}, time.Unix(100, 0)
	w.relay.work.sending(pane)
	w.relay.work.sent(pane, sent)
	w.answerFirst(1)
	failing := false
	w.rec.replyFunc("herdr agent list", func() reply {
		if failing {
			return reply{err: errInjected}
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		return reply{out: agentListOutput([]fakeAgent{w.byPane["w1:p1"].fakeAgent})}
	})
	w.onPoll = func(n int) {
		switch n {
		case 1:
			failing = true
		case 2: // the reading after the refusal failed; the answer is repeated
			w.answersCh <- staffAnswer{question: 1, option: 1}
			failing = false
		case 3:
			w.leaves("w1:p1")
		}
	}
	w.run(staffRelayNoQuestion)
	w.wantShown(map[int]staffNotice{1: staffNoticeNone, 2: staffNoticeNotSent})
	if refused != 1 {
		t.Errorf("the writer was asked %d times, want 1", refused)
	}
	if got := w.relay.work.panes[pane]; got.state != staffWorkStarted || !got.sent.Equal(sent) {
		t.Errorf("work = %+v; want the earlier answer's", got)
	}
}

// TestStaffRelayWorkerChangedWhileRead checks that a worker that left its
// question, or is no longer the agent of the list, when its pane was read is
// not shown.
func TestStaffRelayWorkerChangedWhileRead(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(w *relayWorld){
		"left the question": func(w *relayWorld) { w.leaves("w1:p1") },
		// The next reading tells it as a question outside the root.
		"moved to another directory": func(w *relayWorld) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.byPane["w1:p1"].Dir += "/docs"
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, "claude", "claude-question-single.ansi")
			question := w.firstPane().screen
			w.rec.replyFunc(relayScreenRead, func() reply {
				change(w)
				return reply{out: []byte(question)}
			})
			w.run(staffRelayNoQuestion)
			if len(w.asked) != 0 {
				t.Errorf("shown = %+v, want nothing", w.asked)
			}
		})
	}
}

// TestStaffRelayNoticeOfNextQuestion checks that only a question that replaced
// one that could be answered, in the same pane, is told as changed, and that
// why an answer was not sent stays told when the question changed as well.
func TestStaffRelayNoticeOfNextQuestion(t *testing.T) {
	t.Parallel()
	const single, permission = "claude-question-single.ansi", "claude-permission-current.ansi"
	for name, c := range map[string]struct {
		sample string
		next   func(w *relayWorld)
		want   staffNotice
	}{
		"in another pane": {single, func(w *relayWorld) {
			w.leaves("w1:p1")
			w.question("w1:p2", single)
		}, staffNoticeNone},
		"after one not relayed": {permission, func(w *relayWorld) { w.question("w1:p1", permission) }, staffNoticeNone},
		"after a busy exclusion": {single, func(w *relayWorld) {
			held, err := w.relay.records.Lock()
			if err != nil {
				w.t.Error(err)
				return
			}
			w.t.Cleanup(func() { _ = held.Close() })
			w.question("w1:p1", "claude-question-no-description.ansi")
			w.answersCh <- staffAnswer{question: 1, option: 1}
		}, staffNoticeLockBusy},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRelayWorld(t, "claude", c.sample)
			w.onAsk = func(q staffQuestion) {
				if q.id == 1 {
					c.next(w)
					return
				}
				w.leaves(q.pane.String())
			}
			w.run(staffRelayNoQuestion)
			w.wantShown(map[int]staffNotice{1: staffNoticeNone, 2: c.want})
		})
	}
}

// TestStaffRelaySuspendedWhileRecording checks that a suspension that ended the
// wait record's writing is no failure, and that the record comes before the
// question all the same.
func TestStaffRelaySuspendedWhileRecording(t *testing.T) {
	t.Parallel()
	w := newRelayWorld(t, "claude", "claude-question-single.ansi")
	w.answerFirst(1)
	record, ended := w.relay.recordWait, false
	w.relay.recordWait = func(ctx context.Context) error {
		if !ended {
			ended = true
			w.job.hold()
			w.job.release()
			return ctx.Err()
		}
		return record(ctx)
	}
	w.run(staffRelayNoQuestion)
	if want := []string{"wait", "ask 1 w1:p1", "key w1:p1 1", "withdraw", "withdraw"}; !slices.Equal(w.events, want) {
		t.Errorf("events = %q, want %q", w.events, want)
	}
}
