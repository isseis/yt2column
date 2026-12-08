//go:build test

package chief

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"
)

// The integration tests run whole staff workflows through the subcommands'
// entries, StaffStart, StaffNext, and StaffRelease, in a world of fake
// Herdr, git, gh, and ps that the ancestry check passes for the staff pane
// (its process 950 is under the pane's agent process 900), and check what a
// chief send sees of the worktree on the way. Like the other staff tests,
// they run one at a time (staff_test.go says why).

// chiefSendTo runs the part every chief send shares once it found the
// workspace: it takes the worktree's exclusion and settles it, the place a
// send re-reads staff-active. It returns the reason the send was refused, or
// NotSentUnknown when the send could go on.
func (w *staffWorld) chiefSendTo(deps Deps) NotSentReason {
	w.t.Helper()
	tree := mustTree(w.t, deps, w.tree)
	loc := &located{ws: TaskWorkspace{ID: "w1", Worktree: tree.String(), Tree: tree}, found: true}
	held, refused := holdWorkspace(context.Background(), deps, loc, ActionResult{Workspace: tree.String()})
	if refused != nil {
		return refused.Reason
	}
	if err := held.Close(); err != nil {
		w.t.Fatal(err)
	}
	return NotSentUnknown
}

// refusedAs reports whether err is an ancestry check's refusal of kind.
func refusedAs(err error, kind AncestryRefusal) bool {
	r, ok := ancestryRefusalOf(err)
	return ok && r == kind
}

// TestStaffIntegrationFixprRunprMerge runs a workflow from its start to the
// merge: /fixpr resolves the thread, /runpr --staff merges the PR, and the
// run ends. A chief send is refused as staff-active before each call and
// while a worker works, and goes on once the run ended.
func TestStaffIntegrationFixprRunprMerge(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	if got := w.chiefSendTo(deps); got != NotSentUnknown {
		t.Fatalf("a chief send before the start = %s; want it to go on", got.String())
	}
	w.start(deps)
	run := w.active(deps).Run
	if got := w.chiefSendTo(deps); got != NotSentStaffActive {
		t.Errorf("a chief send after the start = %s; want staff_active", got.String())
	}
	duringWork := NotSentUnknown
	finish := w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true} })
	w.onSleep = func(now time.Time, d time.Duration) {
		if d == staffPollInterval && w.claude.Status == "working" && duringWork == NotSentUnknown {
			// onSleep runs under w.mu, which the fake Herdr's replies
			// take: the chief send reads Herdr, so it runs without it.
			w.mu.Unlock()
			duringWork = w.chiefSendTo(deps)
			w.mu.Lock()
		}
		finish(now, d)
	}
	if out := staffNextOK(t, deps); out.Kind != StaffNextAssigned || out.Step != WorkflowStepFixpr || out.Outcome != AssignmentOutcomeNoThreads {
		t.Fatalf("the /fixpr call = %+v", out)
	}
	if duringWork != NotSentStaffActive {
		t.Errorf("a chief send while /fixpr works = %s; want staff_active", duringWork.String())
	}
	w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, func() { w.state = "MERGED" })
	out := staffNextOK(t, deps)
	if out.Kind != StaffNextEnded || out.Step != WorkflowStepRunpr || out.Outcome != AssignmentOutcomeMerged || !out.Released {
		t.Fatalf("the /runpr call = %+v", out)
	}
	want := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort medium", "w1:p1 /fixpr 42", "w1:p2 /new", "w1:p2 /runpr 42 --staff"}
	if got := w.rec.prompts(); !slices.Equal(got, want) {
		t.Errorf("prompts = %q, want %q", got, want)
	}
	if end := w.runEnd(deps, run); end.Result != staffRunEnded {
		t.Errorf("run end = %+v", end)
	}
	if got := w.chiefSendTo(deps); got != NotSentUnknown {
		t.Errorf("a chief send after the end = %s; want it to go on", got.String())
	}
}

// TestStaffIntegrationThreadsLeft runs a workflow whose /fixpr leaves a
// thread unresolved: the run stops and releases the worktree without
// sending /runpr, and a later staff-next types nothing.
func TestStaffIntegrationThreadsLeft(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	run := w.active(deps).Run
	w.onSleep = w.finishAfter(w.claude, 2*time.Minute, nil)
	out := staffNextOK(t, deps)
	requireStop(t, w, deps, run, out, StaffStopThreadsLeft, true)
	prompts := w.rec.prompts()
	if want := []string{"w1:p1 /clear", "w1:p1 /model opus", "w1:p1 /effort medium", "w1:p1 /fixpr 42"}; !slices.Equal(prompts, want) {
		t.Errorf("prompts = %q, want %q", prompts, want)
	}
	if got := w.chiefSendTo(deps); got != NotSentUnknown {
		t.Errorf("a chief send after the stop = %s; want it to go on", got.String())
	}
	if _, err := StaffNext(context.Background(), deps); !refusedAs(err, AncestryUnverifiable) {
		t.Errorf("staff-next after the stop = %v; want refused as unverifiable", err)
	}
	if got := w.rec.prompts(); !slices.Equal(got, prompts) {
		t.Errorf("staff-next after the stop typed %q", got[len(prompts):])
	}
}

// TestStaffIntegrationQuestionThenContinue runs a workflow whose /fixpr
// worker stops on a question: staff-next answers waiting_human, the next
// call waits for the human's answer without typing anything, and the
// workflow goes on to /runpr and the merge.
func TestStaffIntegrationQuestionThenContinue(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	polls := 0
	w.onSleep = func(_ time.Time, d time.Duration) {
		if d == staffPollInterval && w.claude.Status == "working" {
			if polls++; polls == 2 {
				w.question(w.claude)
			}
		}
	}
	out := staffNextOK(t, deps)
	if out.Kind != StaffNextWaitingHuman || !slices.Equal(out.WaitingPanes, []string{"w1:p1"}) {
		t.Fatalf("the call during the question = %+v", out)
	}
	asked := w.rec.prompts()
	polls = 0
	w.onSleep = func(_ time.Time, d time.Duration) {
		if d != staffPollInterval {
			return
		}
		polls++
		switch polls {
		case 3:
			w.claude.Status, w.claude.Seq = "working", w.claude.Seq+1
		case 5:
			w.idle(w.claude)
			w.threads = []bool{true}
		}
	}
	out = staffNextOK(t, deps)
	if out.Kind != StaffNextAssigned || out.Step != WorkflowStepFixpr || out.Outcome != AssignmentOutcomeNoThreads {
		t.Fatalf("the call after the answer = %+v", out)
	}
	if got := w.rec.prompts(); !slices.Equal(got, asked) {
		t.Errorf("the call after the answer typed %q", got[len(asked):])
	}
	w.onSleep = w.finishAfter(w.opencode, 2*time.Minute, func() { w.state = "MERGED" })
	if out := staffNextOK(t, deps); out.Kind != StaffNextEnded || out.Outcome != AssignmentOutcomeMerged {
		t.Fatalf("the /runpr call = %+v", out)
	}
}

// TestStaffIntegrationExclusionContention checks staff and a chief send
// taking the worktree's exclusion: a staff-start that cannot take it creates
// nothing, and a staff-next waits for a chief send that holds it, typing
// nothing until the chief send closes it.
func TestStaffIntegrationExclusionContention(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	held := w.lock(deps)
	before := w.stateFiles()
	out, err := StaffStart(context.Background(), deps, prNumber(t, "42"))
	if err != nil || out.Started || !slices.Equal(out.Failures, []StaffStartFailure{{staffCondNoChiefSend, staffWorkspaceBusy}}) {
		t.Fatalf("staff-start under the chief's exclusion = %+v, %v", out, err)
	}
	if got := withoutStaffNext(w.stateFiles()); !maps.Equal(got, withoutStaffNext(before)) {
		t.Errorf("staff-start under the chief's exclusion changed the records: %v", got)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	w.start(deps)
	held = w.lock(deps)
	waited := 0
	finish := w.finishAfter(w.claude, 2*time.Minute, func() { w.threads = []bool{true} })
	w.onSleep = func(now time.Time, d time.Duration) {
		if held != nil {
			if len(w.rec.prompts()) != 0 {
				t.Errorf("staff typed %q while the chief held the exclusion", w.rec.prompts())
			}
			if waited++; waited == 3 {
				if err := held.Close(); err != nil {
					t.Error(err)
				}
				held = nil
			}
			return
		}
		finish(now, d)
	}
	next := staffNextOK(t, deps)
	if next.Kind != StaffNextAssigned || next.Outcome != AssignmentOutcomeNoThreads {
		t.Fatalf("staff-next after the chief's exclusion = %+v", next)
	}
	if waited < 3 {
		t.Errorf("staff-next waited %d times for the exclusion; the test reached less than it claims", waited)
	}
}

// TestStaffIntegrationReleaseThenLeftoverNext checks that a staff-next left
// after the human released the workflow sends nothing and changes no
// record.
func TestStaffIntegrationReleaseThenLeftoverNext(t *testing.T) {
	w := newStaffWorld(t)
	w.threads = []bool{false}
	deps := w.finish()
	w.start(deps)
	rel, err := StaffRelease(context.Background(), deps)
	if err != nil || !rel.Released {
		t.Fatalf("staff-release = %+v, %v", rel, err)
	}
	before := w.stateFiles()
	_, err = StaffNext(context.Background(), deps)
	if !refusedAs(err, AncestryUnverifiable) {
		t.Errorf("the leftover staff-next = %v; want refused as unverifiable", err)
	}
	if got := w.rec.prompts(); len(got) != 0 {
		t.Errorf("the leftover staff-next typed %q", got)
	}
	if got := w.stateFiles(); !maps.Equal(got, before) {
		t.Errorf("the leftover staff-next changed the records")
	}
}
