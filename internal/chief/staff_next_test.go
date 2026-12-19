//go:build test

package chief

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/cmdrunner"
)

// These tests run staff-next and staff-release through what happens while
// a call waits: the time waited, a run or a caller that changes, a send that
// finds the decision changed under the exclusion, and a second assignment
// to the same Claude Code pane. Like the other staff tests, they run one at
// a time (staff_test.go says why).

// TestStaffNextEndWaitStartsAtSend checks that the time waited before the
// send counts against the before-send limit only: an assignment sent after
// a long wait for the agents still has its whole limit to end in.
func TestStaffNextEndWaitStartsAtSend(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	w.claude.Status = "working"
	deps := w.finish()
	w.start(deps)
	before := int((designBeforeSendWait - 5*time.Minute) / staffPollInterval)
	n := 0
	finish := w.finishAtPoll(w.claude, int(designFixprWait/staffPollInterval), func() { w.threads = []bool{true} })
	w.onSleep = func(now time.Time, d time.Duration) {
		if d == staffPollInterval && w.claude.Status == "working" && len(w.typed[w.claude.Pane]) == 0 {
			if n++; n == before {
				w.idle(w.claude)
			}
			return
		}
		finish(now, d)
	}
	out := staffNextOK(t, deps)
	if n != before {
		t.Fatalf("the call polled %d times before the send, want %d", n, before)
	}
	if out.Kind != StaffNextAssigned || out.Outcome != AssignmentOutcomeNoThreads {
		t.Errorf("an assignment that ended at its own limit after %d polls before the send: %+v", n, out)
	}
}

// TestStaffNextNoClass checks that a /fixpr whose class cannot be decided
// stops before any input and releases the worktree.
func TestStaffNextNoClass(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	run := w.active(deps).Run
	w.mu.Lock()
	// The PR view names another PR's URL, which fixprroute rejects.
	w.extra = map[string]any{"url": "https://github.com/isseis/yt2column/pull/43"}
	w.mu.Unlock()
	out := staffNextOK(t, deps)
	requireStop(t, w, deps, run, out, StaffStopNoClass, true)
	if len(w.rec.prompts()) != 0 {
		t.Errorf("prompts = %q", w.rec.prompts())
	}
}

// TestStaffNextHistoryDrift checks that a branch whose head no longer holds
// the head the last assignment started from stops before any input.
func TestStaffNextHistoryDrift(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	run := w.active(deps).Run
	w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true} })
	if out := staffNextOK(t, deps); out.Kind != StaffNextAssigned {
		t.Fatalf("the /fixpr call = %+v", out)
	}
	prompts := w.rec.prompts()
	// The branch is rewritten: its new head is not a descendant of the
	// head /fixpr started from.
	runGit(t, w.tree, w.gitEnv, "reset", "-q", "--hard", "HEAD~1")
	w.commit("feature", func() { writeRepoFile(t, w.tree, "docs/tasks/0001_test_task/01_requirements.md", "# rewritten\n") })
	out := staffNextOK(t, deps)
	requireStop(t, w, deps, run, out, StaffStopDrift, true)
	if out.Detail != staffHistory {
		t.Errorf("detail = %q, want %q", out.Detail, staffHistory)
	}
	if got := w.rec.prompts(); !slices.Equal(got, prompts) {
		t.Errorf("the stopped call typed %q", got[len(prompts):])
	}
}

// TestStaffNextChangeDuringWait checks that a call waiting for busy agents
// sends and writes nothing once the run it started on is gone or the
// caller is no longer the staff pane.
func TestStaffNextChangeDuringWait(t *testing.T) {
	cases := map[string]struct {
		change func(w *staffWorld, deps Deps)
		check  func(t *testing.T, out StaffNextOutcome, err error)
	}{
		"run replaced": {
			change: func(w *staffWorld, deps Deps) {
				writeStaffFile(w.t, w.records(deps), staffActiveFile, validStaffActiveJSON(staffPaneID, 900))
			},
			check: func(t *testing.T, out StaffNextOutcome, err error) {
				if err != nil || out.Kind != StaffNextStopped || out.Stop != StaffStopDrift || out.Detail != staffRunChanged || out.Released {
					t.Errorf("outcome = %+v, %v; want a drift stop for the run that changed", out, err)
				}
			},
		},
		"caller's process changed": {
			change: func(w *staffWorld, _ Deps) {
				w.rec.reply("herdr pane process-info --pane "+staffPaneID, processInfoOutput(staffPaneID, 800, 901, 901))
			},
			check: func(t *testing.T, _ StaffNextOutcome, err error) {
				if !refusedAs(err, AncestryProcessChanged) {
					t.Errorf("error = %v; want refused as process_changed", err)
				}
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			w.claude.Status = "working"
			deps := w.finish()
			w.start(deps)
			var before map[string]string
			polls := 0
			w.onSleep = func(_ time.Time, d time.Duration) {
				if d != staffPollInterval {
					return
				}
				if polls++; polls == 2 {
					tc.change(w, deps)
					before = w.stateFiles()
				}
			}
			out, err := StaffNext(context.Background(), deps)
			tc.check(t, out, err)
			if polls < 2 {
				t.Fatalf("the call waited %d polls; the change was never made", polls)
			}
			if polls > 2 {
				t.Errorf("the call waited %d polls; want it to end at the first read after the change", polls)
			}
			if len(w.rec.prompts()) != 0 {
				t.Errorf("prompts = %q", w.rec.prompts())
			}
			if after := w.stateFiles(); !maps.Equal(withoutStaffNext(before), withoutStaffNext(after)) {
				t.Error("the call changed the records after the change")
			}
		})
	}
}

// TestStaffNextDecisionChangedUnderExclusion checks that a decision read
// again under the worktree's exclusion that differs from the one waited for
// is not sent: the call decides again and sends what the PR asks for now.
func TestStaffNextDecisionChangedUnderExclusion(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	run := w.active(deps).Run
	reads := 0
	w.rec.replyFunc("gh "+strings.Join(threadsArgs(prNumber(t, "42"), ""), " "), func() reply {
		w.mu.Lock()
		defer w.mu.Unlock()
		// The first read finds a thread left; by the read under the
		// exclusion it is resolved.
		if reads++; reads == 1 {
			return reply{out: []byte(threadsAnswer(threadNodes(false), lastPage))}
		}
		return reply{out: []byte(threadsAnswer(threadNodes(true), lastPage))}
	})
	w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, func() { w.state = "MERGED" })
	out := staffNextOK(t, deps)
	if out.Kind != StaffNextEnded || out.Step != WorkflowStepRunpr {
		t.Fatalf("outcome = %+v; want /runpr sent and the workflow ended", out)
	}
	if want := []string{"w1:p2 /new", "w1:p2 /runpr 42 --staff"}; !slices.Equal(w.rec.prompts(), want) {
		t.Errorf("prompts = %q, want %q", w.rec.prompts(), want)
	}
	if as := w.assignments(deps, run); len(as) != 1 || as[0].Start.Step != WorkflowStepRunpr.Name() {
		t.Errorf("assignments = %+v; want the one /runpr", as)
	}
}

// TestStaffNextSecondAssignmentToSamePane checks the human input check of a
// Claude Code pane staff already sent to in this run: the inputs staff
// typed in its session let the next send go on, and a human's input after
// them stops it.
func TestStaffNextSecondAssignmentToSamePane(t *testing.T) {
	for _, human := range []bool{false, true} {
		t.Run(map[bool]string{false: "only staff", true: "human typed"}[human], func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			w.start(deps)
			run := w.active(deps).Run
			w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true} })
			if out := staffNextOK(t, deps); out.Kind != StaffNextAssigned || out.Step != WorkflowStepFixpr {
				t.Fatalf("the first /fixpr call = %+v", out)
			}
			w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, func() { w.threads = []bool{true, false} })
			if out := staffNextOK(t, deps); out.Kind != StaffNextAssigned || out.Outcome != AssignmentOutcomeThreads {
				t.Fatalf("the /runpr call = %+v", out)
			}
			if human {
				w.mu.Lock()
				w.appendTranscript(w.claude, typedLine("look at this first"))
				w.mu.Unlock()
			}
			prompts := w.rec.prompts()
			w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true, true} })
			out := staffNextOK(t, deps)
			if human {
				requireStop(t, w, deps, run, out, StaffStopHumanInput, true)
				if got := w.rec.prompts(); !slices.Equal(got, prompts) {
					t.Errorf("the stopped call typed %q", got[len(prompts):])
				}
				return
			}
			if out.Kind != StaffNextAssigned || out.Step != WorkflowStepFixpr || out.Assignment != 3 {
				t.Errorf("the second /fixpr call = %+v", out)
			}
		})
	}
}

// TestStaffNextResultUnreadable checks that an item of the assignment's end
// that cannot be read is kept as null and the run stops as unreadable.
func TestStaffNextResultUnreadable(t *testing.T) {
	for name, tc := range map[string]struct {
		fail func(w *staffWorld)
		// prRead is set when the PR itself was read.
		prRead bool
	}{
		"PR":      {fail: func(w *staffWorld) { w.viewErr = errors.New("offline") }},
		"threads": {fail: func(w *staffWorld) { w.threadsErr = errors.New("offline") }, prRead: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			w.start(deps)
			run := w.active(deps).Run
			w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() { tc.fail(w) })
			out := staffNextOK(t, deps)
			if out.Kind != StaffNextStopped || out.Stop != StaffStopUnreadable {
				t.Fatalf("outcome = %+v; want stopped unreadable", out)
			}
			as := w.assignments(deps, run)
			if len(as) != 1 || as[0].End == nil {
				t.Fatalf("assignments = %+v", as)
			}
			end := as[0].End
			if end.Threads != nil || end.Stop == nil || *end.Stop != StaffStopUnreadable.Name() || end.Outcome != nil {
				t.Errorf("end = %+v; want no threads, no outcome, and stopped unreadable", end)
			}
			if (end.State != nil) != tc.prRead || (end.Head != nil) != tc.prRead {
				t.Errorf("end state %v, head %v; want them read only when the PR was", end.State, end.Head)
			}
		})
	}
}

// TestStaffNextSecondQuestionCarriesTheWait checks that a second question
// on the same assignment writes a wait record that keeps the first one's
// session and inputs and the time waited in both.
func TestStaffNextSecondQuestionCarriesTheWait(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	run := w.active(deps).Run
	polls := 0
	w.onSleep = func(_ time.Time, d time.Duration) {
		if d == staffPollInterval && w.claude.Status == "working" {
			if polls++; polls == 3 {
				w.question(w.claude)
			}
		}
	}
	if out := staffNextOK(t, deps); out.Kind != StaffNextWaitingHuman {
		t.Fatalf("the first question = %+v", out)
	}
	polls = 0
	w.onSleep = func(_ time.Time, d time.Duration) {
		if d != staffPollInterval {
			return
		}
		switch polls++; polls {
		case 1:
			w.claude.Status, w.claude.Seq = "working", w.claude.Seq+1
		case 4:
			w.question(w.claude)
		}
	}
	if out := staffNextOK(t, deps); out.Kind != StaffNextWaitingHuman || out.Assignment != 1 {
		t.Fatalf("the second question = %+v", out)
	}
	waits, err := w.records(deps).StaffWaits(run)
	if err != nil || len(waits) != 2 {
		t.Fatalf("waits = %+v, %v", waits, err)
	}
	first, second := waits[0], waits[1]
	if second.Phase != staffWaitAssignmentEnd || second.Assignment == nil || *second.Assignment != 1 ||
		second.Session == nil || first.Session == nil || *second.Session != *first.Session || !slices.Equal(second.Inputs, first.Inputs) {
		t.Errorf("second wait = %+v; want the first's assignment, session, and inputs %+v", second, first)
	}
	// The second call waited three polls with the worker at work; the
	// poll during which the human answered is not counted.
	if want := first.WaitedMillis + 3*staffPollInterval.Milliseconds(); second.WaitedMillis != want {
		t.Errorf("second wait waited %d ms, want %d", second.WaitedMillis, want)
	}
}

// TestStaffReleaseEdges checks the releases TestStaffRelease does not
// reach: a records directory with no staff record, an unfinished
// assignment left without staff-active and the staff pane record, records
// changed while the caller is checked, a worktree exclusion held by a
// chief send, and one held across the longest fetch.
func TestStaffReleaseEdges(t *testing.T) {
	t.Run("no staff record", func(t *testing.T) {
		w := newStaffWorld(t)
		w.ps += "  840   700\n  980   840\n"
		w.shells = append(w.shells, fakePane{Pane: "w1:p8", Tab: "w1:t1", Workspace: "w1", Dir: w.tree})
		deps := w.finish()
		w.rec.reply("herdr pane process-info --pane w1:p8", processInfoOutput("w1:p8", 840, 840, 840))
		if err := w.lock(deps).Close(); err != nil {
			t.Fatal(err)
		}
		shell := deps
		shell.Env.PPID = 980
		if out, err := StaffRelease(context.Background(), shell); err != nil || out.Released || out.Reason != staffNothingToRelease {
			t.Errorf("with only the records directory: %+v, %v", out, err)
		}
	})
	t.Run("an unfinished assignment left", func(t *testing.T) {
		w := newStaffWorld(t)
		w.threads = []bool{false}
		w.ps += "  840   700\n  980   840\n"
		deps := w.finish()
		w.rec.reply("herdr pane process-info --pane w1:p8", processInfoOutput("w1:p8", 840, 840, 840))
		w.start(deps)
		run := w.active(deps).Run
		polls := 0
		w.onSleep = func(_ time.Time, d time.Duration) {
			if d == staffPollInterval && w.claude.Status == "working" {
				if polls++; polls == 2 {
					w.question(w.claude)
				}
			}
		}
		if out := staffNextOK(t, deps); out.Kind != StaffNextWaitingHuman {
			t.Fatalf("staff-next = %+v", out)
		}
		dir := w.records(deps).dir
		for _, name := range []string{staffActiveFile, staffPaneFile} {
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
		w.mu.Lock()
		w.idle(w.claude)
		w.panes = slices.DeleteFunc(w.panes, func(p *simPane) bool { return p == w.staff })
		w.shells = append(w.shells, fakePane{Pane: "w1:p8", Tab: "w1:t1", Workspace: "w1", Dir: w.tree})
		w.mu.Unlock()
		shell := deps
		shell.Env.PPID = 980
		if out, err := StaffRelease(context.Background(), shell); err != nil || !out.Released {
			t.Fatalf("from the shell: %+v, %v", out, err)
		}
		if as := w.assignments(deps, run); len(as) != 1 || as[0].End == nil || as[0].End.Result != assignmentResultReleased {
			t.Errorf("assignments = %+v; want the unfinished one ended as released", as)
		}
	})
	t.Run("records changed during the check", func(t *testing.T) {
		w := newStaffWorld(t)
		deps := w.finish()
		w.start(deps)
		lists := 0
		var changed map[string]string
		w.rec.replyFunc("herdr pane list", func() reply {
			w.mu.Lock()
			defer w.mu.Unlock()
			// The caller check's read: another run takes the worktree.
			if lists++; lists == 2 {
				writeStaffFile(w.t, w.records(deps), staffActiveFile, validStaffActiveJSON(staffPaneID, 900))
				changed = w.stateFiles()
			}
			return reply{out: paneListOutput(w.fakePanes())}
		})
		if out, err := StaffRelease(context.Background(), deps); err != nil || out.Released || out.Reason != staffRecordsChanged {
			t.Errorf("staff-release = %+v, %v; want records_changed", out, err)
		}
		if lists < 2 {
			t.Fatalf("herdr pane list was read %d times; the change was never made", lists)
		}
		if after := w.stateFiles(); !maps.Equal(withoutStaffNext(changed), withoutStaffNext(after)) {
			t.Error("the release that saw a change changed the records")
		}
	})
	t.Run("herdr cannot be read", func(t *testing.T) {
		w := newStaffWorld(t)
		deps := w.finish()
		w.start(deps)
		w.rec.replyFunc("herdr agent list", func() reply { return reply{err: errors.New("herdr is gone")} })
		if out, err := StaffRelease(context.Background(), deps); err != nil || out.Released || out.Reason != "herdr_unreadable" {
			t.Errorf("staff-release = %+v, %v; want herdr_unreadable", out, err)
		}
	})
	t.Run("chief send in progress", func(t *testing.T) {
		w := newStaffWorld(t)
		deps := w.finish()
		w.start(deps)
		held := w.lock(deps)
		t.Cleanup(func() { _ = held.Close() })
		before := w.stateFiles()
		if out, err := StaffRelease(context.Background(), deps); err != nil || out.Released || out.Reason != staffWorkspaceBusy {
			t.Errorf("staff-release = %+v, %v; want workspace_busy", out, err)
		}
		if after := w.stateFiles(); !maps.Equal(withoutStaffNext(before), withoutStaffNext(after)) {
			t.Error("the release under a chief send changed the records")
		}
	})
	t.Run("exclusion held across a fetch", func(t *testing.T) {
		w := newStaffWorld(t)
		deps := w.finish()
		w.start(deps)
		held := w.lock(deps)
		t.Cleanup(func() { _ = held.Close() })
		// chief's removal holds the exclusion across a fetch that runs to
		// its time limit.
		waits := 0
		w.onSleep = func(_ time.Time, d time.Duration) {
			if d != pollInterval {
				return
			}
			if waits++; time.Duration(waits)*pollInterval == gitFetchTimeout {
				_ = held.Close()
			}
		}
		if out, err := StaffRelease(context.Background(), deps); err != nil || !out.Released {
			t.Errorf("staff-release = %+v, %v; want it released once the removal let go", out, err)
		}
	})
}

// TestStaffNextCommandStartWait checks the wait for the command to start,
// whose limit the design sets at 60 seconds: a worker that starts it at the
// last read within the limit is waited for, and one that starts it one read
// later stops the call as not started.
func TestStaffNextCommandStartWait(t *testing.T) {
	limit := int(60 * time.Second / pollInterval)
	for _, tc := range []struct {
		name    string
		startAt int
		started bool
	}{{"at the limit", limit, true}, {"past the limit", limit + 1, false}} {
		t.Run(tc.name, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			typed, sleeps := false, 0
			prev := w.react
			w.react = func(p *simPane, text string) error {
				if strings.HasPrefix(text, "/fixpr ") {
					// The command waits in the pane until onSleep starts it.
					typed = true
					return nil
				}
				return prev(p, text)
			}
			w.onSleep = func(_ time.Time, d time.Duration) {
				switch {
				case !typed:
				case d == pollInterval && w.claude.Status != "working":
					if sleeps++; sleeps == tc.startAt {
						w.claude.Status, w.claude.Seq = "working", w.claude.Seq+1
						w.claude.screen = readScreenSample(w.t, "claude-working.ansi")
					}
				case d == staffPollInterval && w.claude.Status == "working":
					w.idle(w.claude)
					w.threads = []bool{true}
				}
			}
			w.start(deps)
			run := w.active(deps).Run
			out := staffNextOK(t, deps)
			if !tc.started {
				requireStop(t, w, deps, run, out, StaffStopNotStarted, false)
				return
			}
			if out.Kind != StaffNextAssigned || out.Outcome != AssignmentOutcomeNoThreads {
				t.Errorf("a command that started at the limit: %+v", out)
			}
		})
	}
}

// TestStaffNextKeepsPaneReport checks that a send to a Claude Code pane
// keeps the report the pane holds for the PR's head before /clear ends its
// session, as chief's sends do.
func TestStaffNextKeepsPaneReport(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.appendTranscript(w.claude, prURLRecordLine(staffPR, prURL), answerLine("m1", "PR 42 summary"))
	w.start(deps)
	w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true} })
	if out := staffNextOK(t, deps); out.Kind != StaffNextAssigned {
		t.Fatalf("outcome = %+v", out)
	}
	kept, ok, err := w.records(deps).keptPaneReport(staffPR, w.head)
	if err != nil || !ok || kept.Text != "PR 42 summary" {
		t.Errorf("kept report = %+v, %t, %v; want the pane's report of the session /clear ended", kept, ok, err)
	}
}

// TestStaffNextAfterRunEnd checks that a staff-next whose run already has
// its end, left with staff-active by a call that could not remove it, types
// nothing, keeps the end written, removes staff-active, and answers with the
// end's result.
func TestStaffNextAfterRunEnd(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result string
		stop   *StaffStopReason
		kind   StaffNextKind
		// want is the stop and detail answered, for a stop.
		want   StaffStopReason
		detail string
	}{
		{name: "stopped", result: staffRunStopped, stop: new(StaffStopDrift), kind: StaffNextStopped, want: StaffStopDrift},
		{name: "ended", result: staffRunEnded, kind: StaffNextEnded},
		{name: "released", result: staffRunReleased, kind: StaffNextStopped, want: StaffStopDrift, detail: staffRunChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newStaffWorld(t)
			deps := w.finish()
			w.start(deps)
			active := w.active(deps)
			held := w.lock(deps)
			end := StaffRunEnd{Version: staffRecordVersion, Run: active.Run, PR: active.PR, Result: tc.result, At: w.now().UTC()}
			if tc.stop != nil {
				name := tc.stop.Name()
				end.Stop = &name
			}
			if err := held.CreateStaffRunEnd(end); err != nil {
				t.Fatal(err)
			}
			if err := held.Close(); err != nil {
				t.Fatal(err)
			}
			out := staffNextOK(t, deps)
			if out.Kind != tc.kind || (tc.kind == StaffNextStopped && (out.Stop != tc.want || out.Detail != tc.detail)) {
				t.Errorf("outcome = %+v; want %v, stop %v %q", out, tc.kind, tc.want, tc.detail)
			}
			if got := w.rec.prompts(); len(got) != 0 {
				t.Errorf("typed %q after the run's end", got)
			}
			if got := w.runEnd(deps, active.Run); got.Result != tc.result || got.At != end.At {
				t.Errorf("run end = %+v; want the one written, %+v", got, end)
			}
			if state := w.activeState(deps); state != StaffActiveNone {
				t.Errorf("staff-active = %v; want removed", state)
			}
		})
	}
}

// TestStaffNextRecheckBeforeWrite checks that a caller whose staff pane
// changed process after the last check in a wait writes nothing: neither
// the run's end of a stop decided before any input nor the end of an
// assignment it waited for.
func TestStaffNextRecheckBeforeWrite(t *testing.T) {
	cases := map[string]struct {
		prepare func(w *staffWorld)
		sent    bool
	}{
		"stop before input": {
			prepare: func(w *staffWorld) {
				// The PR view names another PR's URL, which stops the
				// call with no class after the threads are read.
				w.extra = map[string]any{"url": "https://github.com/isseis/yt2column/pull/43"}
			},
		},
		"assignment's end": {
			prepare: func(w *staffWorld) {
				w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() {})
			},
			sent: true,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			w.start(deps)
			run := w.active(deps).Run
			w.mu.Lock()
			tc.prepare(w)
			w.mu.Unlock()
			// The read of the threads that comes right before the write
			// finds the staff pane running another process.
			w.rec.replyFunc("gh "+strings.Join(threadsArgs(prNumber(t, "42"), ""), " "), func() reply {
				if len(w.rec.prompts()) > 0 == tc.sent {
					w.rec.reply("herdr pane process-info --pane "+staffPaneID, processInfoOutput(staffPaneID, 800, 901, 901))
				}
				return reply{out: []byte(threadsAnswer(threadNodes(false), lastPage))}
			})
			_, err := StaffNext(context.Background(), deps)
			if !refusedAs(err, AncestryProcessChanged) {
				t.Errorf("error = %v; want refused as process_changed", err)
			}
			if state := w.activeState(deps); state != StaffActivePresent {
				t.Errorf("staff-active = %v; want it kept", state)
			}
			if end, err := w.records(deps).ReadStaffRunEnd(run); err != nil || end != nil {
				t.Errorf("run end = %+v, %v; want none", end, err)
			}
			as := w.assignments(deps, run)
			if sent := len(as) > 0; sent != tc.sent || (sent && as[0].End != nil) {
				t.Errorf("assignments = %+v; want sent %t with no end", as, tc.sent)
			}
		})
	}
}

// TestStaffNextWaitsForBackgroundRuns checks that a Claude Code worker that
// waits for input with a background run of its session left has not ended
// its assignment: the call goes on waiting until the run's notification is
// delivered and the turn that takes it in ends, and a transcript it cannot
// read keeps it waiting to the limit even once every run has ended.
func TestStaffNextWaitsForBackgroundRuns(t *testing.T) {
	cases := []struct {
		name  string
		later []string
		want  func(t *testing.T, out StaffNextOutcome, polls int)
	}{
		{
			name:  "notification delivered",
			later: []string{deliveredLine("b1"), answerLine("m2", "done"), turnEndLine()},
			want: func(t *testing.T, out StaffNextOutcome, polls int) {
				if out.Kind != StaffNextAssigned || out.Outcome != AssignmentOutcomeNoThreads {
					t.Errorf("outcome = %+v; want the assignment ended with no threads", out)
				}
				if polls != 6 {
					t.Errorf("the call read the end after %d polls; want 6, when the run's notification came", polls)
				}
			},
		},
		{
			name:  "transcript unreadable",
			later: []string{deliveredLine("b1"), answerLine("m2", "done"), turnEndLine(), `{"type":`},
			want: func(t *testing.T, out StaffNextOutcome, _ int) {
				if out.Kind != StaffNextStopped || out.Stop != StaffStopTimeout {
					t.Errorf("outcome = %+v; want a timeout", out)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			w.start(deps)
			run := w.active(deps).Run
			polls := 0
			w.onSleep = func(_ time.Time, d time.Duration) {
				if d != staffPollInterval || len(w.typed[w.claude.Pane]) == 0 {
					return
				}
				switch polls++; polls {
				case 2:
					// The worker ends its response while a command it
					// started runs in the background.
					w.appendTranscript(w.claude, bashStartLine("b1"))
					w.idle(w.claude)
					w.threads = []bool{true}
				case 6:
					w.appendTranscript(w.claude, tc.later...)
				}
			}
			out := staffNextOK(t, deps)
			tc.want(t, out, polls)
			if out.Kind == StaffNextStopped {
				if as := w.assignments(deps, run); len(as) != 1 || as[0].End != nil {
					t.Errorf("assignments = %+v; want the one sent, with no end", as)
				}
			}
		})
	}
}

// TestStaffNextSessionChanged checks that a worker whose session changes
// while staff waits for the assignment's end, as after a human's /clear,
// stops the workflow as human input with the records kept and nothing more
// typed.
func TestStaffNextSessionChanged(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	run := w.active(deps).Run
	polls := 0
	w.onSleep = func(_ time.Time, d time.Duration) {
		if d != staffPollInterval || len(w.typed[w.claude.Pane]) == 0 {
			return
		}
		if polls++; polls == 2 {
			w.claude.Session = "00000000-0000-4000-8000-0000000000ff"
			w.idle(w.claude)
		}
	}
	out := staffNextOK(t, deps)
	if out.Kind != StaffNextStopped || out.Stop != StaffStopHumanInput || out.Detail != staffSessionChanged || out.Released {
		t.Errorf("outcome = %+v; want a human_input stop for the changed session, not released", out)
	}
	if state := w.activeState(deps); state != StaffActivePresent {
		t.Errorf("staff-active = %v; want it kept", state)
	}
	if as := w.assignments(deps, run); len(as) != 1 || as[0].End != nil {
		t.Errorf("assignments = %+v; want the one sent, with no end", as)
	}
	if got := w.rec.prompts(); len(got) == 0 || got[len(got)-1] != w.claude.Pane+" /fixpr 42" {
		t.Errorf("prompts = %q; want nothing typed after /fixpr", got)
	}
}

// TestStaffNextWaitsForOpenCodeShell checks that an OpenCode worker that
// waits for input while its pane shows a background shell has not ended its
// assignment: the call reads the end only once the shell count is gone.
func TestStaffNextWaitsForOpenCodeShell(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{true}
	deps := w.finish()
	w.start(deps)
	polls := 0
	w.onSleep = func(_ time.Time, d time.Duration) {
		if d != staffPollInterval || len(w.typed[w.opencode.Pane]) == 0 {
			return
		}
		switch polls++; polls {
		case 2:
			w.idle(w.opencode)
			w.opencode.screen = readScreenSample(t, "opencode-background-shell.ansi")
			w.state = "MERGED"
		case 6:
			w.opencode.Seq++
			w.opencode.screen = readScreenSample(t, "opencode-background-ended.ansi")
		}
	}
	out := staffNextOK(t, deps)
	if out.Kind != StaffNextEnded || out.Step != WorkflowStepRunpr {
		t.Fatalf("outcome = %+v; want /runpr sent and the workflow ended", out)
	}
	if polls != 6 {
		t.Errorf("the call read the end after %d polls; want 6, when the shell ended", polls)
	}
}

// TestStaffNextEndRereadsTheAgent checks that a Claude Code worker whose
// state changes between the reading of its state and of its transcript, as
// when a background run's notification arrives, has not ended its
// assignment: a worker that starts working, one that waits again at a later
// state, and one in another session each leave the end unread at that poll.
func TestStaffNextEndRereadsTheAgent(t *testing.T) {
	const other = "00000000-0000-4000-8000-0000000000ee"
	cases := []struct {
		name string
		// race changes the worker as the reread sees it; w.mu is held.
		race  func(p *simPane)
		check func(t *testing.T, out StaffNextOutcome, polls int)
	}{
		{
			name: "starts working",
			race: func(p *simPane) { p.Status, p.Seq = "working", p.Seq+1 },
			check: func(t *testing.T, out StaffNextOutcome, polls int) {
				if out.Kind != StaffNextAssigned || out.Outcome != AssignmentOutcomeNoThreads || polls != 6 {
					t.Errorf("outcome = %+v after %d polls; want the end read at poll 6, when the agent waited again", out, polls)
				}
			},
		},
		{
			name: "waits at a later state",
			race: func(p *simPane) { p.Seq++ },
			check: func(t *testing.T, out StaffNextOutcome, polls int) {
				if out.Kind != StaffNextAssigned || out.Outcome != AssignmentOutcomeNoThreads || polls != 5 {
					t.Errorf("outcome = %+v after %d polls; want the end read at poll 5, the poll after the race", out, polls)
				}
			},
		},
		{
			name: "another session",
			race: func(p *simPane) { p.Session = other },
			check: func(t *testing.T, out StaffNextOutcome, _ int) {
				if out.Kind != StaffNextStopped || out.Stop != StaffStopHumanInput || out.Detail != staffSessionChanged {
					t.Errorf("outcome = %+v; want a human_input stop for the changed session", out)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			w.start(deps)
			polls, raced := 0, false
			w.rec.replyFunc("herdr agent get "+w.claude.Pane, func() reply {
				w.mu.Lock()
				defer w.mu.Unlock()
				if raced {
					raced = false
					tc.race(w.claude)
				}
				return reply{out: agentGetOutput(w.claude.fakeAgent)}
			})
			w.onSleep = func(_ time.Time, d time.Duration) {
				if d != staffPollInterval || len(w.typed[w.claude.Pane]) == 0 {
					return
				}
				switch polls++; polls {
				case 2:
					w.appendTranscript(w.claude, bashStartLine("b1"))
					w.idle(w.claude)
					w.threads = []bool{true}
				case 4:
					w.appendTranscript(w.claude, deliveredLine("b1"), answerLine("m2", "done"), turnEndLine())
					raced = true
				case 6:
					w.idle(w.claude)
				}
			}
			out := staffNextOK(t, deps)
			tc.check(t, out, polls)
		})
	}
}

// TestStaffNextWaitsForWorkersBackgroundRuns checks that staff types
// nothing while a worker that waits for input has a background run of its
// session left, as one of a command a human ran before the workflow started:
// the wait before the send (phase 7) waits until the run ends, the reading
// right before the send (phase 9) sees a run that started after phase 7,
// and a session with no conversation yet does not hold the send. Phase 7
// waits without reading the PR again: the PR is read once before the wait,
// once in phase 9, and once at the assignment's end, and twice more after a
// phase 9 that saw a run.
func TestStaffNextWaitsForWorkersBackgroundRuns(t *testing.T) {
	cases := []struct {
		name string
		// prepare runs before staff-next, and arm at phase 9's reading of
		// the PR, with w.mu held; settle runs at the third poll before the
		// send.
		prepare, arm, settle func(t *testing.T, w *staffWorld)
		// views is how many times staff-next reads the PR.
		views int
	}{
		{
			name: "a Claude Code run left",
			prepare: func(_ *testing.T, w *staffWorld) {
				w.setTranscript(w.claude, append([]string{commandLine("/runplan 0149")}, acceptedBashStartLines("b1")...)...)
			},
			settle: func(_ *testing.T, w *staffWorld) {
				w.appendTranscript(w.claude, deliveredLine("b1"), answerLine("m2", "done"), turnEndLine())
			},
			views: 3,
		},
		{
			name: "a Claude Code turn after a notification",
			prepare: func(_ *testing.T, w *staffWorld) {
				w.setTranscript(w.claude, append(append([]string{commandLine("/runplan 0149")}, acceptedBashStartLines("b1")...), deliveredLine("b1"))...)
			},
			settle: func(_ *testing.T, w *staffWorld) {
				w.appendTranscript(w.claude, answerLine("m2", "done"), turnEndLine())
			},
			views: 3,
		},
		{
			name: "an OpenCode shell left while staff sends to Claude Code",
			prepare: func(t *testing.T, w *staffWorld) {
				w.opencode.screen = readScreenSample(t, "opencode-background-shell.ansi")
			},
			settle: func(t *testing.T, w *staffWorld) {
				w.opencode.screen = readScreenSample(t, "opencode-background-ended.ansi")
			},
			views: 3,
		},
		{
			name: "a run started after phase 7",
			arm: func(_ *testing.T, w *staffWorld) {
				w.setTranscript(w.claude, append([]string{commandLine("/runplan 0149")}, acceptedBashStartLines("b1")...)...)
			},
			settle: func(_ *testing.T, w *staffWorld) {
				w.appendTranscript(w.claude, deliveredLine("b1"), answerLine("m2", "done"), turnEndLine())
			},
			views: 5,
		},
		{
			name:    "an OpenCode new session",
			prepare: func(t *testing.T, w *staffWorld) { w.opencode.screen = readScreenSample(t, "opencode-after-new.ansi") },
			views:   3,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			w.start(deps)
			w.mu.Lock()
			if tc.prepare != nil {
				tc.prepare(t, w)
			}
			w.mu.Unlock()
			views := 0
			w.rec.replyFunc("gh pr view 42 --json "+staffPRFields, func() reply {
				w.mu.Lock()
				if views++; views == 2 && tc.arm != nil {
					tc.arm(t, w)
				}
				w.mu.Unlock()
				return reply{out: w.prView()}
			})
			polls, typedAtSettle := 0, -1
			w.onSleep = func(_ time.Time, d time.Duration) {
				if d != staffPollInterval {
					return
				}
				if len(w.typed[w.claude.Pane]) > 0 {
					// The assignment ends at once with no threads left.
					if w.claude.Status == "working" {
						w.idle(w.claude)
						w.threads = []bool{true}
					}
					return
				}
				if polls++; polls == 3 && tc.settle != nil {
					typedAtSettle = len(w.rec.prompts())
					tc.settle(t, w)
				}
			}
			out := staffNextOK(t, deps)
			if out.Kind != StaffNextAssigned || out.Outcome != AssignmentOutcomeNoThreads {
				t.Fatalf("outcome = %+v; want the assignment sent and ended with no threads", out)
			}
			if views != tc.views {
				t.Errorf("the PR was read %d times; want %d", views, tc.views)
			}
			if tc.settle == nil {
				if polls != 0 {
					t.Errorf("the send waited %d polls; want none for a session with no run", polls)
				}
				return
			}
			if typedAtSettle != 0 {
				t.Errorf("%d inputs were typed before the run ended (poll %d); want none", typedAtSettle, polls)
			}
		})
	}
}

// TestStaffNextRecheckAfterPhase9Reads checks that a staff pane that runs
// another process by the time phase 9's readings are done makes the call
// write and type nothing: neither the send of an assignment nor the run's
// end of a PR merged meanwhile, whether the change comes during the reading
// of the PR or during the reading of the panes after it.
func TestStaffNextRecheckAfterPhase9Reads(t *testing.T) {
	cases := []struct {
		name   string
		merged bool
		// atAgents moves the change from the PR's reading to the next
		// reading of the agents.
		atAgents bool
	}{
		{name: "a send, during the PR's reading"},
		{name: "a run's end, during the PR's reading", merged: true},
		{name: "a send, during the agents' reading", atAgents: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			w.start(deps)
			run := w.active(deps).Run
			changeProcess := func() {
				w.rec.reply("herdr pane process-info --pane "+staffPaneID, processInfoOutput(staffPaneID, 800, 901, 901))
			}
			views, armed := 0, false
			w.rec.replyFunc("gh pr view 42 --json "+staffPRFields, func() reply {
				w.mu.Lock()
				if views++; views == 2 {
					if tc.merged {
						w.state = "MERGED"
					}
					if tc.atAgents {
						armed = true
					} else {
						changeProcess()
					}
				}
				w.mu.Unlock()
				return reply{out: w.prView()}
			})
			w.rec.replyFunc("herdr agent list", func() reply {
				w.mu.Lock()
				defer w.mu.Unlock()
				if armed {
					armed = false
					changeProcess()
				}
				agents := []fakeAgent{w.chief}
				for _, p := range w.panes {
					agents = append(agents, p.fakeAgent)
				}
				return reply{out: agentListOutput(agents)}
			})
			_, err := StaffNext(context.Background(), deps)
			if !refusedAs(err, AncestryProcessChanged) {
				t.Errorf("error = %v; want refused as process_changed", err)
			}
			if views < 2 {
				t.Fatalf("the PR was read %d times; phase 9 was never reached", views)
			}
			if got := w.rec.prompts(); len(got) != 0 {
				t.Errorf("typed %q", got)
			}
			if state := w.activeState(deps); state != StaffActivePresent {
				t.Errorf("staff-active = %v; want it kept", state)
			}
			if end, err := w.records(deps).ReadStaffRunEnd(run); err != nil || end != nil {
				t.Errorf("run end = %+v, %v; want none", end, err)
			}
			if as := w.assignments(deps, run); len(as) != 0 {
				t.Errorf("assignments = %+v; want none", as)
			}
		})
	}
}

// TestStaffNextSecondPaneAtPhase9 checks that a second pane of the
// destination's kind seen only by phase 9's reading under the exclusion
// does not end the run: the call goes back to phase 3, as design 3.10 phase
// 9 says, and sends once one pane is left.
func TestStaffNextSecondPaneAtPhase9(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	run := w.active(deps).Run
	views, armed, extra := 0, false, 0
	w.rec.replyFunc("gh pr view 42 --json "+staffPRFields, func() reply {
		w.mu.Lock()
		if views++; views == 2 {
			armed = true
		}
		w.mu.Unlock()
		return reply{out: w.prView()}
	})
	w.rec.replyFunc("herdr agent list", func() reply {
		w.mu.Lock()
		defer w.mu.Unlock()
		agents := []fakeAgent{w.chief}
		for _, p := range w.panes {
			agents = append(agents, p.fakeAgent)
		}
		if armed {
			armed = false
			extra++
			second := w.claude.fakeAgent
			second.Pane, second.Seq, second.Session = "w1:p8", 99, "00000000-0000-4000-8000-0000000000ff"
			agents = append(agents, second)
		}
		return reply{out: agentListOutput(agents)}
	})
	w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true} })
	out := staffNextOK(t, deps)
	if extra != 1 {
		t.Fatalf("the second pane was shown %d times; want once, at phase 9", extra)
	}
	if out.Kind == StaffNextStopped || out.Step != WorkflowStepFixpr {
		t.Fatalf("outcome = %+v; want /fixpr sent after going back, not a stop", out)
	}
	if want := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort medium", "w1:p1 /fixpr 42"}; !slices.Equal(w.rec.prompts(), want) {
		t.Errorf("prompts = %q, want %q", w.rec.prompts(), want)
	}
	if as := w.assignments(deps, run); len(as) != 1 {
		t.Errorf("assignments = %+v; want the one /fixpr", as)
	}
}

// TestStaffNextResumeWithHerdrUnreadable checks that a call that goes on
// from a waiting_human answer while Herdr's agent list cannot be read does
// not wait for the question to go forever: during an assignment it stops as
// unreadable, naming the failure's kind, with the records kept, and before a
// send it waits to the limit of the wait before a send.
func TestStaffNextResumeWithHerdrUnreadable(t *testing.T) {
	cases := []struct {
		name   string
		before bool
		check  func(t *testing.T, w *staffWorld, deps Deps, out StaffNextOutcome)
	}{
		{
			name: "during the assignment",
			check: func(t *testing.T, w *staffWorld, deps Deps, out StaffNextOutcome) {
				if out.Kind != StaffNextStopped || out.Stop != StaffStopUnreadable || out.Detail != staffHerdrFailed || out.Released {
					t.Errorf("outcome = %+v; want an unreadable stop with the records kept", out)
				}
				if state := w.activeState(deps); state != StaffActivePresent {
					t.Errorf("staff-active = %v; want it kept", state)
				}
			},
		},
		{
			name:   "before the send",
			before: true,
			check: func(t *testing.T, _ *staffWorld, _ Deps, out StaffNextOutcome) {
				if out.Kind != StaffNextStopped || out.Stop != StaffStopTimeout {
					t.Errorf("outcome = %+v; want a timeout", out)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newStaffWorld(t)
			w.threads = []bool{false}
			deps := w.finish()
			w.start(deps)
			if tc.before {
				w.mu.Lock()
				w.question(w.opencode)
				w.mu.Unlock()
			} else {
				polls := 0
				w.onSleep = func(_ time.Time, d time.Duration) {
					if d == staffPollInterval && w.claude.Status == "working" {
						if polls++; polls == 2 {
							w.question(w.claude)
						}
					}
				}
			}
			if out := staffNextOK(t, deps); out.Kind != StaffNextWaitingHuman {
				t.Fatalf("staff-next = %+v; want waiting_human", out)
			}
			w.rec.replyFunc("herdr agent list", func() reply { return reply{err: errors.New("herdr is gone")} })
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			sleeps := 0
			w.onSleep = func(time.Time, time.Duration) {
				if sleeps++; sleeps > 10000 {
					cancel()
				}
			}
			out, err := StaffNext(ctx, deps)
			if err != nil {
				t.Fatalf("StaffNext: %v after %d sleeps", err, sleeps)
			}
			tc.check(t, w, deps, out)
		})
	}
}

// TestStaffReleaseRecordedPaneInAnotherWorktree checks that staff-release
// refuses when the recorded staff pane's ID is listed for a pane that does
// not work in the worktree, as when the ID went to a pane of another
// worktree: the release would otherwise check that pane's workspace for
// agents still working.
func TestStaffReleaseRecordedPaneInAnotherWorktree(t *testing.T) {
	w := newStaffWorld(t)
	deps := w.finish()
	w.start(deps)
	before := w.stateFiles()
	w.mu.Lock()
	w.staff.Dir = t.TempDir()
	w.mu.Unlock()
	_, err := StaffRelease(context.Background(), deps)
	if !refusedAs(err, AncestryUnverifiable) {
		t.Errorf("error = %v; want refused as unverifiable", err)
	}
	if after := w.stateFiles(); !maps.Equal(before, after) {
		t.Error("the refused release changed the records")
	}
}

// herdrRounds injects Herdr read failures into the poll rounds of a wait. A
// round is the stretch between two poll sleeps of the wait, counted from the
// first one after the harness is armed, so round 0 holds the reads before it
// and every plan entry is for round 1 or later.
type herdrRounds struct {
	armed func() bool // reports whether the wait under test is polling
	round int
	// list maps a round to the error every `herdr agent list` read of it
	// fails with.
	list map[int]error
	// proc maps a round to the numbers (1 is the first) of the staff pane's
	// `herdr pane process-info` reads of it that fail.
	proc map[int][]int
	// shows maps a round to a change of the worker's entry in the list.
	shows map[int]func(*fakeAgent)
	// at maps a round to what happens as the round starts. It runs from
	// the world's onSleep, which holds w.mu, so it must not lock it.
	at      map[int]func()
	procOut []byte
	// listReads and procReads count the reads of each round.
	listReads, procReads map[int]int
}

// installHerdrRounds takes over the two reads and the world's onSleep.
func installHerdrRounds(w *staffWorld, h *herdrRounds) {
	h.procOut = processInfoOutput(staffPaneID, 800, 900, 900)
	h.listReads, h.procReads = map[int]int{}, map[int]int{}
	w.rec.replyFunc("herdr agent list", func() reply {
		w.mu.Lock()
		defer w.mu.Unlock()
		h.listReads[h.round]++
		if err := h.list[h.round]; err != nil {
			return reply{err: err}
		}
		agents := []fakeAgent{w.chief}
		for _, p := range w.panes {
			a := p.fakeAgent
			if change := h.shows[h.round]; change != nil && p == w.claude {
				change(&a)
			}
			agents = append(agents, a)
		}
		return reply{out: agentListOutput(agents)}
	})
	w.rec.replyFunc("herdr pane process-info --pane "+staffPaneID, func() reply {
		w.mu.Lock()
		defer w.mu.Unlock()
		h.procReads[h.round]++
		if slices.Contains(h.proc[h.round], h.procReads[h.round]) {
			return reply{err: errors.New("herdr pane process-info failed")}
		}
		return reply{out: h.procOut}
	})
	prev := w.onSleep
	w.onSleep = func(now time.Time, d time.Duration) {
		if d == staffPollInterval && h.armed() {
			h.round++
			if f := h.at[h.round]; f != nil {
				f()
			}
		}
		if prev != nil {
			prev(now, d)
		}
	}
}

// herdrWait is the wait a herdrPlan runs staff-next into.
type herdrWait int

const (
	waitForEnd      herdrWait = iota // phase 12: the assignment's end
	waitForIdle                      // phase 7: the agents to wait for input
	waitForNoAnswer                  // the question of an earlier call to go
)

func (k herdrWait) String() string {
	switch k {
	case waitForIdle:
		return "awaitIdle"
	case waitForNoAnswer:
		return "awaitNoQuestion"
	default:
		return "awaitEnd"
	}
}

// herdrPlan is one run of staff-next into a wait with Herdr reads failing.
type herdrPlan struct {
	wait herdrWait
	h    herdrRounds
	// change is what happens as a round starts, with the world and its Deps.
	change map[int]func(w *staffWorld, deps Deps, h *herdrRounds)
	// stay keeps the wait going: the worker never ends its command, or
	// becomes idle.
	stay bool
}

// herdrRun is the result of a herdrPlan.
type herdrRun struct {
	w    *staffWorld
	deps Deps
	h    *herdrRounds
	run  string
	out  StaffNextOutcome
	err  error
	// waitsBefore is how many wait records the run had before the call.
	waitsBefore int
	// promptsBefore is how many prompts had been typed before the call.
	promptsBefore int
	// stateBefore is the records before the call.
	stateBefore map[string]string
}

// herdrAnswerRound is the round in which the worker of a wait that the plan
// lets end becomes idle, after every failure of the plans.
const herdrAnswerRound = 6

// run runs the plan, building the world the wait needs.
func (p *herdrPlan) run(t *testing.T) *herdrRun {
	t.Helper()
	w := newStaffWorld(t)
	w.threads = []bool{false}
	if p.wait == waitForIdle {
		w.claude.Status = "working"
	}
	deps := w.finish()
	w.start(deps)
	r := &herdrRun{w: w, deps: deps, h: &p.h, run: w.active(deps).Run}
	endAfterTwoMinutes := w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true} })
	if p.stay {
		endAfterTwoMinutes = nil
	}
	if p.wait == waitForNoAnswer {
		// An earlier call stopped on a question; the call under test goes on
		// from its wait record.
		polls := 0
		w.onSleep = func(_ time.Time, d time.Duration) {
			if d == staffPollInterval && w.claude.Status == "working" {
				if polls++; polls == 2 {
					w.question(w.claude)
				}
			}
		}
		if out := staffNextOK(t, deps); out.Kind != StaffNextWaitingHuman {
			t.Fatalf("the call before the wait: %+v; want waiting_human", out)
		}
		w.onSleep = nil
	}
	if p.h.at == nil {
		p.h.at = map[int]func(){}
	}
	for round, f := range p.change {
		p.h.at[round] = func() { f(w, deps, &p.h) }
	}
	if !p.stay {
		switch p.wait {
		case waitForIdle:
			p.h.at[herdrAnswerRound] = func() { w.idle(w.claude) }
		case waitForNoAnswer:
			p.h.at[4] = func() { w.claude.Status, w.claude.Seq = "working", w.claude.Seq+1 }
			p.h.at[herdrAnswerRound] = func() { w.idle(w.claude); w.threads = []bool{true} }
		}
	}
	if p.wait == waitForEnd {
		p.h.armed = func() bool { return w.claude.Status == "working" && len(w.typed[w.claude.Pane]) > 0 }
	} else {
		p.h.armed = func() bool { return true }
	}
	w.onSleep = endAfterTwoMinutes
	if p.wait == waitForNoAnswer {
		w.onSleep = nil
	}
	installHerdrRounds(w, &p.h)
	r.waitsBefore, r.promptsBefore, r.stateBefore = len(r.waits(t)), len(w.rec.prompts()), w.stateFiles()
	r.out, r.err = StaffNext(context.Background(), deps)
	r.requireReached(t)
	return r
}

// requireReached requires that every failure the plan injects was reached,
// so a plan whose rounds never came cannot pass without testing anything.
func (r *herdrRun) requireReached(t *testing.T) {
	t.Helper()
	for round := range r.h.list {
		if r.h.listReads[round] == 0 {
			t.Errorf("the plan fails the agent list in round %d, which never read it", round)
		}
	}
	for round, reads := range r.h.proc {
		if r.h.procReads[round] < slices.Max(reads) {
			t.Errorf("the plan fails read %v of the staff pane in round %d, which made %d reads", reads, round, r.h.procReads[round])
		}
	}
}

// requireAssigned requires that the call went through its wait as if no read
// had failed: the assignment ended and the call reports its outcome.
func (r *herdrRun) requireAssigned(t *testing.T) {
	t.Helper()
	if r.err != nil || r.out.Kind != StaffNextAssigned || r.out.Outcome != AssignmentOutcomeNoThreads {
		t.Fatalf("outcome = %+v, %v; want the assignment ended with no thread left", r.out, r.err)
	}
}

// waits returns the wait records of the run.
func (r *herdrRun) waits(t *testing.T) []StaffWait {
	t.Helper()
	waits, err := r.w.records(r.deps).StaffWaits(r.run)
	if err != nil {
		t.Fatal(err)
	}
	return waits
}

// requireNoNewWaitRecord requires that the call wrote no wait record.
func (r *herdrRun) requireNoNewWaitRecord(t *testing.T) {
	t.Helper()
	if got := len(r.waits(t)); got != r.waitsBefore {
		t.Errorf("the call wrote %d wait records; want none", got-r.waitsBefore)
	}
}

// herdrErrors are errors of the four kinds of failure of a Herdr read, and
// the detail each is named by.
var herdrErrors = []struct {
	name   string
	err    error
	detail string
}{
	{"other", errors.New("herdr is gone"), "herdr_failed"},
	{"exit status", &cmdrunner.ExitError{Code: 1}, "herdr_exit_status"},
	{"timeout", errors.Join(context.DeadlineExceeded, &cmdrunner.ExitError{Code: -1}), "herdr_timeout"},
	{"output", fmt.Errorf("%w: no pane", errHerdrOutput), "herdr_output_unreadable"},
}

// TestStaffNextAwaitEndTransientListFailure checks that a wait for the
// assignment's end goes on when Herdr's agent list cannot be read in fewer
// than three rounds in a row, and ends as it does without a failure.
func TestStaffNextAwaitEndTransientListFailure(t *testing.T) {
	boom := errors.New("herdr is gone")
	cases := map[string]map[int]error{
		"one failure":  {1: boom},
		"two failures": {1: boom, 2: boom},
		// Failures with a successful round between never reach three in a row.
		"four failures with successes between": {1: boom, 2: boom, 4: boom, 5: boom},
	}
	for name, list := range cases {
		t.Run(name, func(t *testing.T) {
			p := &herdrPlan{wait: waitForEnd, h: herdrRounds{list: list}}
			r := p.run(t)
			r.requireAssigned(t)
			r.requireNoNewWaitRecord(t)
		})
	}
}

// TestStaffNextAwaitEndListFailsThreeTimes checks that a wait for the
// assignment's end stops as unreadable, with every record kept, when the
// agent list cannot be read in three rounds in a row, and that the detail
// names the kind of the last failure.
func TestStaffNextAwaitEndListFailsThreeTimes(t *testing.T) {
	boom := errors.New("herdr is gone")
	timeout := errors.Join(context.DeadlineExceeded, &cmdrunner.ExitError{Code: -1})
	exit := &cmdrunner.ExitError{Code: 1}
	var cases []struct {
		name   string
		list   map[int]error
		detail string
	}
	for _, e := range herdrErrors {
		cases = append(cases, struct {
			name   string
			list   map[int]error
			detail string
		}{e.name, map[int]error{1: e.err, 2: e.err, 3: e.err}, e.detail})
	}
	cases = append(cases, struct {
		name   string
		list   map[int]error
		detail string
	}{"the last kind is named", map[int]error{1: timeout, 2: boom, 3: exit}, "herdr_exit_status"})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &herdrPlan{wait: waitForEnd, h: herdrRounds{list: tc.list}}
			r := p.run(t)
			if r.err != nil {
				t.Fatalf("StaffNext: %v", r.err)
			}
			requireStop(t, r.w, r.deps, r.run, r.out, StaffStopUnreadable, false)
			if r.out.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", r.out.Detail, tc.detail)
			}
			if r.h.round != 3 {
				t.Errorf("the call stopped in round %d, want 3", r.h.round)
			}
			r.requireNoNewWaitRecord(t)
		})
	}
}

// TestStaffNextAwaitEndAlternatingFailures checks that the recheck's and the
// list's failures are counted together: the third in a row decides, and a
// successful round between ends the count.
func TestStaffNextAwaitEndAlternatingFailures(t *testing.T) {
	boom := errors.New("herdr is gone")
	timeout := errors.Join(context.DeadlineExceeded, &cmdrunner.ExitError{Code: -1})
	exit := &cmdrunner.ExitError{Code: 1}
	t.Run("recheck, list, recheck", func(t *testing.T) {
		p := &herdrPlan{wait: waitForEnd, h: herdrRounds{list: map[int]error{2: boom}, proc: map[int][]int{1: {1}, 3: {1}}}}
		r := p.run(t)
		if !refusedAs(r.err, AncestryUnverifiable) {
			t.Fatalf("outcome = %+v, %v; want refused as unverifiable", r.out, r.err)
		}
		if r.h.round != 3 {
			t.Errorf("the call refused in round %d, want 3", r.h.round)
		}
	})
	t.Run("list, recheck, list", func(t *testing.T) {
		p := &herdrPlan{wait: waitForEnd, h: herdrRounds{list: map[int]error{1: timeout, 3: exit}, proc: map[int][]int{2: {1}}}}
		r := p.run(t)
		if r.err != nil {
			t.Fatalf("StaffNext: %v", r.err)
		}
		requireStop(t, r.w, r.deps, r.run, r.out, StaffStopUnreadable, false)
		if r.out.Detail != "herdr_exit_status" || r.h.round != 3 {
			t.Errorf("detail %q in round %d; want herdr_exit_status in round 3", r.out.Detail, r.h.round)
		}
	})
	t.Run("a successful round between", func(t *testing.T) {
		p := &herdrPlan{wait: waitForEnd, h: herdrRounds{
			list: map[int]error{1: boom, 4: boom},
			proc: map[int][]int{2: {1}, 5: {1}},
		}}
		r := p.run(t)
		r.requireAssigned(t)
	})
}

// TestStaffNextAwaitEndFailuresAtLimit checks that rounds whose reads fail
// count toward the wait's limit, and that the third failure in a row is
// handled before the limit is checked.
func TestStaffNextAwaitEndFailuresAtLimit(t *testing.T) {
	boom := errors.New("herdr is gone")
	limit := int(designFixprWait / staffPollInterval)
	t.Run("two failures at the limit", func(t *testing.T) {
		p := &herdrPlan{wait: waitForEnd, stay: true, h: herdrRounds{list: map[int]error{limit - 1: boom, limit: boom}}}
		r := p.run(t)
		if r.err != nil {
			t.Fatalf("StaffNext: %v", r.err)
		}
		requireStop(t, r.w, r.deps, r.run, r.out, StaffStopTimeout, false)
		if r.h.round != limit {
			t.Errorf("the call timed out in round %d, want %d", r.h.round, limit)
		}
	})
	t.Run("the third failure is the limit's round", func(t *testing.T) {
		p := &herdrPlan{wait: waitForEnd, stay: true, h: herdrRounds{list: map[int]error{limit - 2: boom, limit - 1: boom, limit: boom}}}
		r := p.run(t)
		if r.err != nil {
			t.Fatalf("StaffNext: %v", r.err)
		}
		requireStop(t, r.w, r.deps, r.run, r.out, StaffStopUnreadable, false)
		if r.out.Detail != "herdr_failed" || r.h.round != limit {
			t.Errorf("detail %q in round %d; want herdr_failed in round %d", r.out.Detail, r.h.round, limit)
		}
	})
}

// herdrShowsQuestion makes the worker's entry in the agent list show a
// question.
func herdrShowsQuestion(a *fakeAgent) { a.Status = "blocked" }

// herdrShowsNoQuestion makes the worker's entry in the agent list show no
// question.
func herdrShowsNoQuestion(a *fakeAgent) { a.Status = "working" }

// TestStaffNextWaitsTolerateRecheckFailure checks, for each wait, that a
// caller recheck failing on a Herdr read in fewer than three rounds in a row
// decides nothing: the round reads no agent list and does not use one, and
// the call ends as it does without a failure.
func TestStaffNextWaitsTolerateRecheckFailure(t *testing.T) {
	for _, wait := range []herdrWait{waitForEnd, waitForIdle, waitForNoAnswer} {
		show := herdrShowsQuestion
		if wait == waitForNoAnswer {
			show = herdrShowsNoQuestion
		}
		cases := map[string]herdrRounds{
			"one failure": {proc: map[int][]int{1: {1}}, shows: map[int]func(*fakeAgent){1: show}},
			"two failures": {
				proc:  map[int][]int{1: {1}, 2: {1}},
				shows: map[int]func(*fakeAgent){1: show, 2: show},
			},
			"failures with a successful round between": {proc: map[int][]int{1: {1}, 2: {1}, 4: {1}, 5: {1}}},
		}
		for name, h := range cases {
			t.Run(wait.String()+"/"+name, func(t *testing.T) {
				p := &herdrPlan{wait: wait, h: h}
				r := p.run(t)
				r.requireAssigned(t)
				for round := range h.proc {
					if n := r.h.listReads[round]; n != 0 {
						t.Errorf("the agent list was read %d times in round %d, whose recheck failed", n, round)
					}
				}
			})
		}
	}
}

// TestStaffNextWaitsRefuseAfterThreeRecheckFailures checks that a caller
// recheck failing on a Herdr read in three rounds in a row refuses as before:
// not_staff_pane, unverifiable.
func TestStaffNextWaitsRefuseAfterThreeRecheckFailures(t *testing.T) {
	for _, wait := range []herdrWait{waitForEnd, waitForIdle, waitForNoAnswer} {
		t.Run(wait.String(), func(t *testing.T) {
			p := &herdrPlan{wait: wait, h: herdrRounds{proc: map[int][]int{1: {1}, 2: {1}, 3: {1}}}}
			r := p.run(t)
			if !refusedAs(r.err, AncestryUnverifiable) {
				t.Fatalf("outcome = %+v, %v; want refused as unverifiable", r.out, r.err)
			}
			if r.h.round != 3 {
				t.Errorf("the call refused in round %d, want 3", r.h.round)
			}
			r.requireNoNewWaitRecord(t)
			if r.w.activeState(r.deps) != StaffActivePresent {
				t.Error("the refusal removed staff-active")
			}
		})
	}
}

// TestStaffNextWaitsStopOnChangeAfterFailedRound checks that a recheck that
// finds a change, after one round whose read failed, ends the call in that
// round: a mismatch is not counted as a failure to wait out, so the call
// does not poll again.
func TestStaffNextWaitsStopOnChangeAfterFailedRound(t *testing.T) {
	changes := map[string]struct {
		change func(w *staffWorld, deps Deps, h *herdrRounds)
		check  func(t *testing.T, r *herdrRun)
	}{
		"process changed": {
			change: func(_ *staffWorld, _ Deps, h *herdrRounds) { h.procOut = processInfoOutput(staffPaneID, 800, 901, 901) },
			check: func(t *testing.T, r *herdrRun) {
				if !refusedAs(r.err, AncestryProcessChanged) {
					t.Errorf("outcome = %+v, %v; want refused as process_changed", r.out, r.err)
				}
			},
		},
		"run replaced": {
			change: func(w *staffWorld, deps Deps, _ *herdrRounds) {
				writeStaffFile(w.t, w.records(deps), staffActiveFile, validStaffActiveJSON(staffPaneID, 900))
			},
			check: func(t *testing.T, r *herdrRun) {
				if r.err != nil || r.out.Kind != StaffNextStopped || r.out.Stop != StaffStopDrift || r.out.Detail != staffRunChanged {
					t.Errorf("outcome = %+v, %v; want a drift stop for the run that changed", r.out, r.err)
				}
			},
		},
	}
	for _, wait := range []herdrWait{waitForEnd, waitForIdle, waitForNoAnswer} {
		for name, c := range changes {
			t.Run(wait.String()+"/"+name, func(t *testing.T) {
				p := &herdrPlan{wait: wait, stay: true, h: herdrRounds{proc: map[int][]int{1: {1}}}, change: map[int]func(*staffWorld, Deps, *herdrRounds){2: c.change}}
				r := p.run(t)
				c.check(t, r)
				if r.h.round != 2 {
					t.Errorf("the call ended in round %d, want 2", r.h.round)
				}
				r.requireNoNewWaitRecord(t)
				// The call that waits for the end sends the assignment first, so
				// only the other waits are checked for typing nothing.
				if got := r.w.rec.prompts(); wait != waitForEnd && len(got) != r.promptsBefore {
					t.Errorf("the call typed %q", got[r.promptsBefore:])
				}
			})
		}
	}
}

// TestStaffNextRecheckUnderExclusionRefusesOnOneFailure checks that the
// rechecks a wait makes under the worktree's exclusion, before it writes,
// refuse on one failed Herdr read, though the wait's own recheck of the same
// round passed or only failed once.
func TestStaffNextRecheckUnderExclusionRefusesOnOneFailure(t *testing.T) {
	t.Run("before the wait record of a question", func(t *testing.T) {
		// The round's own recheck passes (read 1); the question is shown, and
		// the recheck before the wait record (read 2) fails once.
		p := &herdrPlan{
			wait: waitForEnd, stay: true,
			h:      herdrRounds{proc: map[int][]int{3: {2}}},
			change: map[int]func(*staffWorld, Deps, *herdrRounds){3: func(w *staffWorld, _ Deps, _ *herdrRounds) { w.question(w.claude) }},
		}
		r := p.run(t)
		if !refusedAs(r.err, AncestryUnverifiable) {
			t.Fatalf("outcome = %+v, %v; want refused as unverifiable", r.out, r.err)
		}
		r.requireNoNewWaitRecord(t)
	})
	t.Run("before the record of a wait past its limit", func(t *testing.T) {
		// The round's own recheck fails (read 1) and the round is past the
		// wait's limit: the end of the wait rechecks under the exclusion
		// (read 2), which fails once too.
		limit := int(designBeforeSendWait / staffPollInterval)
		p := &herdrPlan{wait: waitForIdle, stay: true, h: herdrRounds{proc: map[int][]int{limit: {1, 2}}}}
		r := p.run(t)
		if !refusedAs(r.err, AncestryUnverifiable) {
			t.Fatalf("outcome = %+v, %v; want refused as unverifiable", r.out, r.err)
		}
		if r.h.round != limit {
			t.Errorf("the call refused in round %d, want %d", r.h.round, limit)
		}
		if after := r.w.stateFiles(); !maps.Equal(withoutStaffNext(r.stateBefore), withoutStaffNext(after)) {
			t.Error("the refused call changed the records")
		}
	})
}

// The tests below run the runpr workflow through the runpr_merge_gate step: the
// OpenCode /runpr ends with no question while the PR stays open with no
// thread, so staff sends /runpr to the Claude Code pane by the
// runpr-merge-gate row. Like the other staff tests, they run one at a time
// (staff_test.go says why).

// repositoryEffort returns the Effort cell of the repository's routing row
// rowName without its backquotes.
func repositoryEffort(t *testing.T, rowName string) string {
	t.Helper()
	cells := strings.Split(strings.TrimSuffix(repositoryRow(t, rowName), " |"), " | ")
	if len(cells) != 5 || len(cells[4]) < 2 || cells[4][0] != '`' || cells[4][len(cells[4])-1] != '`' {
		t.Fatalf("row %q has no Effort cell in a code span", rowName)
	}
	return cells[4][1 : len(cells[4])-1]
}

// editOriginContext commits an edit of _context.md on main and moves
// origin/main to it; the worktree stays on feature.
func (w *staffWorld) editOriginContext(old, replacement string) {
	w.t.Helper()
	w.commit("main", func() {
		doc := string(repoContext(w.t))
		if !strings.Contains(doc, old) {
			w.t.Fatalf("_context.md has no %q", old)
		}
		writeRepoFile(w.t, w.tree, ".claude/commands/_context.md", strings.Replace(doc, old, replacement, 1))
	})
}

// The real table's OpenCode row and the rows that make OpenCode launch the
// merge gate's workers of both roles; a second Claude Code cross-check row
// makes the table unreadable.
const (
	openCodeLowRow     = "| `OpenCode` | `low` | `none` | `DeepSeek V4.1 Flash OpenCode Go` | `-` |\n"
	openCodeLaunchRows = openCodeLowRow +
		"| `OpenCode` | `cross-check` | `agent` | `fable` | `claude-fable-*` |\n" +
		"| `OpenCode` | `cross-check-light` | `agent` | `opus` | `claude-opus-*` |\n"
	claudeCrossCheckRow = "| `Claude Code` | `cross-check` | `agent` | `fable` | `claude-fable-*` |\n"
)

// runOpenCodeRunpr starts the workflow on a PR with no thread and runs the
// first call: /runpr to the OpenCode pane, which ends after two minutes
// with the PR still open and no thread, so the call answers assigned and
// returns the run.
func runOpenCodeRunpr(t *testing.T, w *staffWorld, deps Deps) string {
	t.Helper()
	w.start(deps)
	run := w.active(deps).Run
	w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, nil)
	out := staffNextOK(t, deps)
	if out.Kind != StaffNextAssigned || out.Step != WorkflowStepRunpr || out.Outcome != AssignmentOutcomeNoThreadsUnasked {
		t.Fatalf("the OpenCode /runpr = %+v; want assigned with no_threads_unasked", out)
	}
	return run
}

// TestStaffNextMergeGateFlow checks the step's flow: the OpenCode /runpr's
// end records no_threads_unasked with runpr_merge_gate next; the next call
// sends /clear, /model, /effort, and the staff /runpr to the Claude Code
// pane with the runpr-merge-gate row's model and effort; and a /runpr there
// that ends with the PR open and no thread stops with runpr_no_merge.
func TestStaffNextMergeGateFlow(t *testing.T) {
	w := newStaffWorld(t)
	deps := w.finish()
	run := runOpenCodeRunpr(t, w, deps)
	as := w.assignments(deps, run)
	if len(as) != 1 || as[0].End == nil {
		t.Fatalf("assignments = %+v", as)
	}
	if e := as[0].End; e.Outcome == nil || *e.Outcome != "no_threads_unasked" || e.Next == nil || *e.Next != "runpr_merge_gate" {
		t.Errorf("the OpenCode /runpr's end = %+v", e)
	}
	model, effort := repositoryModel(t, "runpr-merge-gate"), repositoryEffort(t, "runpr-merge-gate")
	w.onSleep = w.finishAfter(w.claude, 2*time.Minute, nil)
	out := staffNextOK(t, deps)
	requireStop(t, w, deps, run, out, StaffStopRunprNoMerge, true)
	if out.Step != WorkflowStepRunprMergeGate || out.Pane != "w1:p1" || out.Agent != paneinput.AgentClaudeCode || out.Outcome != AssignmentOutcomeNoThreads {
		t.Errorf("the Claude Code /runpr = %+v", out)
	}
	want := []string{"w1:p2 /new", "w1:p2 /runpr 42 --staff", "w1:p1 /clear", "w1:p1 /model " + model, "w1:p1 /effort " + effort, "w1:p1 /runpr 42 --staff"}
	if got := w.rec.prompts(); !slices.Equal(got, want) {
		t.Errorf("prompts = %q, want %q", got, want)
	}
	as = w.assignments(deps, run)
	if len(as) != 2 || as[1].End == nil {
		t.Fatalf("assignments = %+v", as)
	}
	if s := as[1].Start; s.Step != "runpr_merge_gate" || s.Command != "runpr" || s.Agent != "claude_code" || s.Model != model || s.Effort != effort {
		t.Errorf("the Claude Code /runpr's start = %+v", s)
	}
	if e := as[1].End; e.Outcome == nil || *e.Outcome != "no_threads" || e.Next == nil || *e.Next != staffNextStop {
		t.Errorf("the Claude Code /runpr's end = %+v", e)
	}
}

// TestStaffNextMergeGateReadsOriginMain checks that the outcome reads the
// "Harness model mapping" table of origin/main, never of the worktree: a
// table on the PR's branch that makes OpenCode launch the merge gate's
// workers changes neither result's outcome nor decide's, so the call sends
// the step's /runpr; the same table on origin/main after the end was
// written makes the next call decide no_threads again and stop with
// runpr_no_merge, nothing sent.
func TestStaffNextMergeGateReadsOriginMain(t *testing.T) {
	launchRows := func(w *staffWorld) {
		doc := strings.Replace(string(repoContext(w.t)), openCodeLowRow, openCodeLaunchRows, 1)
		writeRepoFile(w.t, w.tree, ".claude/commands/_context.md", doc)
	}
	t.Run("the worktree", func(t *testing.T) {
		w := newStaffWorld(t)
		deps := w.finish()
		w.commit("feature", func() { launchRows(w) })
		run := runOpenCodeRunpr(t, w, deps)
		w.onSleep = w.finishAfter(w.claude, 2*time.Minute, nil)
		out := staffNextOK(t, deps)
		requireStop(t, w, deps, run, out, StaffStopRunprNoMerge, true)
		if out.Step != WorkflowStepRunprMergeGate || out.Pane != "w1:p1" {
			t.Errorf("outcome = %+v; want the step's /runpr sent", out)
		}
	})
	t.Run("origin/main", func(t *testing.T) {
		w := newStaffWorld(t)
		deps := w.finish()
		run := runOpenCodeRunpr(t, w, deps)
		w.editOriginContext(openCodeLowRow, openCodeLaunchRows)
		sent := len(w.rec.prompts())
		out := staffNextOK(t, deps)
		requireStop(t, w, deps, run, out, StaffStopRunprNoMerge, true)
		if out.Step != WorkflowStepNone {
			t.Errorf("outcome = %+v; want a stop before a send", out)
		}
		if got := w.rec.prompts(); len(got) != sent {
			t.Errorf("prompts = %q; the stop sent %q", got, got[sent:])
		}
	})
}

// TestStaffNextMergeGateUnreadable checks the stops when the outcome's
// inputs cannot be read: in decide, with the detail of what could not be
// read; in result, as unreadable with no detail.
func TestStaffNextMergeGateUnreadable(t *testing.T) {
	// The call reads the wait records before decide does (phase 2), so a
	// broken one reaches decide only when it appears in between: gh's read
	// of the PR, which decide makes before the outcome, writes it.
	badWait := func(w *staffWorld, deps Deps, run string) {
		path := filepath.Join(w.records(deps).dir, staffWaitFile(run, 1))
		w.rec.replyFunc("gh pr view 42 --json "+staffPRFields, func() reply {
			if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
				w.t.Error(err)
			}
			return reply{out: w.prView()}
		})
	}
	badTable := func(w *staffWorld, _ Deps, _ string) {
		w.editOriginContext(claudeCrossCheckRow, claudeCrossCheckRow+claudeCrossCheckRow)
	}
	for name, tc := range map[string]struct {
		breakIt func(w *staffWorld, deps Deps, run string)
		detail  string
	}{
		"decide: the table": {badTable, staffHarnessMapping},
		"decide: the waits": {badWait, staffRecordsUnreadable},
	} {
		t.Run(name, func(t *testing.T) {
			w := newStaffWorld(t)
			deps := w.finish()
			run := runOpenCodeRunpr(t, w, deps)
			tc.breakIt(w, deps, run)
			out := staffNextOK(t, deps)
			requireStop(t, w, deps, run, out, StaffStopUnreadable, true)
			if out.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", out.Detail, tc.detail)
			}
		})
	}
	// A wait record broken while the OpenCode /runpr runs is first read by
	// result, which stops with no detail.
	t.Run("result: the waits", func(t *testing.T) {
		w := newStaffWorld(t)
		deps := w.finish()
		w.start(deps)
		run := w.active(deps).Run
		path := filepath.Join(w.records(deps).dir, staffWaitFile(run, 1))
		w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, func() {
			if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
				t.Error(err)
			}
		})
		out := staffNextOK(t, deps)
		requireStop(t, w, deps, run, out, StaffStopUnreadable, true)
		if out.Detail != "" {
			t.Errorf("detail = %q; result's stop has none", out.Detail)
		}
	})
	// The run's first decide reads no table (no assignment yet), so a table
	// broken before it is first read by result.
	t.Run("result: the table", func(t *testing.T) {
		w := newStaffWorld(t)
		deps := w.finish()
		w.start(deps)
		run := w.active(deps).Run
		badTable(w, deps, run)
		w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, nil)
		out := staffNextOK(t, deps)
		requireStop(t, w, deps, run, out, StaffStopUnreadable, true)
		if out.Detail != "" {
			t.Errorf("detail = %q; result's stop has none", out.Detail)
		}
		if as := w.assignments(deps, run); len(as) != 1 || as[0].End == nil || as[0].End.Stop == nil || *as[0].End.Stop != "unreadable" {
			t.Errorf("assignments = %+v", as)
		}
	})
}

// TestStaffNextMergeGateNoPane checks phase 8 for the runpr_merge_gate step:
// with no Claude Code pane, and with two that stay, the call stops with
// no_pane and the step's own detail, nothing sent.
func TestStaffNextMergeGateNoPane(t *testing.T) {
	for name, edit := range map[string]func(w *staffWorld){
		"no pane": func(w *staffWorld) {
			w.panes = slices.DeleteFunc(w.panes, func(p *simPane) bool { return p == w.claude })
		},
		"two panes": func(w *staffWorld) {
			second := &simPane{fakeAgent: w.claude.fakeAgent, screen: w.claude.screen}
			second.Pane, second.Seq, second.Session = "w1:p8", 99, "00000000-0000-4000-8000-0000000000ff"
			w.panes = append(w.panes, second)
			w.byPane[second.Pane] = second
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newStaffWorld(t)
			deps := w.finish()
			run := runOpenCodeRunpr(t, w, deps)
			w.mu.Lock()
			edit(w)
			w.mu.Unlock()
			sent := len(w.rec.prompts())
			out := staffNextOK(t, deps)
			requireStop(t, w, deps, run, out, StaffStopNoPane, true)
			if out.Detail != staffMergeGatePaneAmbiguous {
				t.Errorf("detail = %q, want %q", out.Detail, staffMergeGatePaneAmbiguous)
			}
			if got := w.rec.prompts(); len(got) != sent {
				t.Errorf("the stop sent %q", got[sent:])
			}
		})
	}
}

// TestCheckedDestinationDetail checks the detail of checkedDestination's
// stop, which StaffNext does not reach (readyToSend checks the same list
// first): the runpr_merge_gate step has its own, the others the shared one.
func TestCheckedDestinationDetail(t *testing.T) {
	t.Parallel()
	routing, err := ParseRouting(repoContext(t))
	if err != nil {
		t.Fatal(err)
	}
	route, err := routing.Route(paneinput.RouteRunprMergeGate)
	if err != nil {
		t.Fatal(err)
	}
	n := &staffNext{staffCall: &staffCall{}}
	for step, want := range map[WorkflowStep]string{
		WorkflowStepRunprMergeGate: staffMergeGatePaneAmbiguous,
		WorkflowStepRunpr:          staffPaneAmbiguous,
		WorkflowStepFixpr:          staffPaneAmbiguous,
	} {
		_, reason, detail, ok := n.checkedDestination(context.Background(), nil, nil, staffPlan{step: step, route: route})
		if ok || reason != StaffStopNoPane || detail != want {
			t.Errorf("%s: %s, %q, %t; want no_pane, %q", step.Name(), reason.Name(), detail, ok, want)
		}
	}
}

// TestStaffNextMergeGateCarriesNoWorkerText runs the flow with the worker's
// text on every screen, in the transcript, and in the PR's title and body,
// and checks that no output and no record holds it.
func TestStaffNextMergeGateCarriesNoWorkerText(t *testing.T) {
	w := newStaffWorld(t)
	w.extra = map[string]any{"title": leakToken + " title", "body": leakToken + " body"}
	w.claude.screen = leakToken + "\n" + w.claude.screen
	w.opencode.screen = leakToken + "\n" + w.opencode.screen
	deps := w.finish()
	w.appendTranscript(w.claude, answerLine("msg_leak", leakToken+" report"))
	w.start(deps)
	w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, func() { w.opencode.screen = leakToken + "\n" + w.opencode.screen })
	first := staffNextOK(t, deps)
	w.onSleep = w.finishAfter(w.claude, 2*time.Minute, func() {
		w.claude.screen = leakToken + "\n" + w.claude.screen
		if err := w.writeTranscript(w.claude, w.claude.Session, answerLine("msg_leak2", leakToken+" no merge")); err != nil {
			t.Error(err)
		}
	})
	second := staffNextOK(t, deps)
	if first.Step != WorkflowStepRunpr || second.Step != WorkflowStepRunprMergeGate || second.Stop != StaffStopRunprNoMerge {
		t.Fatalf("outcomes = %+v, %+v; the test did not reach the step's stop", first, second)
	}
	for _, out := range []any{first.Output(), second.Output()} {
		data, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), leakToken) {
			t.Errorf("an output holds the worker's text: %s", data)
		}
	}
	for name, content := range w.stateFiles() {
		if strings.Contains(content, leakToken) {
			t.Errorf("record %s holds the worker's text", name)
		}
	}
}
