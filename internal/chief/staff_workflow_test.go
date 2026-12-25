//go:build test

package chief

import (
	"errors"
	"testing"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/fixprroute"
)

var allAssignmentOutcomes = []AssignmentOutcome{AssignmentOutcomeUnreadable, AssignmentOutcomeMerged, AssignmentOutcomeClosed, AssignmentOutcomeThreads, AssignmentOutcomeNoThreads, AssignmentOutcomeNoThreadsUnasked}

// TestRunprWorkflowTransitions checks every pair of a step and an outcome of
// the runpr workflow against the transition table of the design, and that a
// pair the table does not list (an unreadable outcome, a step the workflow
// does not have) stops as unreadable.
func TestRunprWorkflowTransitions(t *testing.T) {
	t.Parallel()
	w := runprWorkflow()
	end := WorkflowDecision{Kind: TransitionEnd}
	next := func(s WorkflowStep) WorkflowDecision { return WorkflowDecision{Kind: TransitionNext, Next: s} }
	stop := func(r StaffStopReason) WorkflowDecision { return WorkflowDecision{Kind: TransitionStop, Stop: r} }
	unreadable := stop(StaffStopUnreadable)
	// The start has no no_threads_unasked, which needs an assignment; after
	// the runpr-merge-gate step no outcome leads to that step again.
	want := map[WorkflowStep]map[AssignmentOutcome]WorkflowDecision{
		WorkflowStepNone: {
			AssignmentOutcomeMerged: end, AssignmentOutcomeClosed: end,
			AssignmentOutcomeThreads: next(WorkflowStepFixpr), AssignmentOutcomeNoThreads: next(WorkflowStepRunpr),
			AssignmentOutcomeNoThreadsUnasked: unreadable,
			AssignmentOutcomeUnreadable:       unreadable,
		},
		WorkflowStepFixpr: {
			AssignmentOutcomeMerged: end, AssignmentOutcomeClosed: end,
			AssignmentOutcomeThreads: stop(StaffStopThreadsLeft), AssignmentOutcomeNoThreads: next(WorkflowStepRunpr),
			AssignmentOutcomeNoThreadsUnasked: next(WorkflowStepRunpr),
			AssignmentOutcomeUnreadable:       unreadable,
		},
		WorkflowStepRunpr: {
			AssignmentOutcomeMerged: end, AssignmentOutcomeClosed: end,
			AssignmentOutcomeThreads: next(WorkflowStepFixpr), AssignmentOutcomeNoThreads: stop(StaffStopRunprNoMerge),
			AssignmentOutcomeNoThreadsUnasked: next(WorkflowStepRunprMergeGate),
			AssignmentOutcomeUnreadable:       unreadable,
		},
		WorkflowStepRunprMergeGate: {
			AssignmentOutcomeMerged: end, AssignmentOutcomeClosed: end,
			AssignmentOutcomeThreads: next(WorkflowStepFixpr), AssignmentOutcomeNoThreads: stop(StaffStopRunprNoMerge),
			AssignmentOutcomeNoThreadsUnasked: stop(StaffStopRunprNoMerge),
			AssignmentOutcomeUnreadable:       unreadable,
		},
		WorkflowStep(99): {
			AssignmentOutcomeMerged: unreadable, AssignmentOutcomeClosed: unreadable,
			AssignmentOutcomeThreads: unreadable, AssignmentOutcomeNoThreads: unreadable,
			AssignmentOutcomeNoThreadsUnasked: unreadable,
			AssignmentOutcomeUnreadable:       unreadable,
		},
	}
	for step, outcomes := range want {
		for _, outcome := range allAssignmentOutcomes {
			if got := w.Decide(step, outcome, nil); got != outcomes[outcome] {
				t.Errorf("Decide(%d, %s) = %+v, want %+v", step, outcome.Name(), got, outcomes[outcome])
			}
		}
	}
	if got := w.Decide(WorkflowStepRunpr, AssignmentOutcome(99), nil); got != unreadable {
		t.Errorf("an outcome outside the range: %+v, want unreadable", got)
	}
	if got := (StaffWorkflow{}).Decide(WorkflowStepNone, AssignmentOutcomeThreads, nil); got != unreadable {
		t.Errorf("a workflow no declaration made: %+v, want unreadable", got)
	}
}

// TestStepDisplayListsEveryStep: the display list names every declared step once,
// each with a name and content.
func TestStepDisplayListsEveryStep(t *testing.T) {
	t.Parallel()
	w := runprWorkflow()
	seen := map[WorkflowStep]int{}
	for _, d := range w.display {
		seen[d.step]++
		if d.name == "" || d.content == "" {
			t.Errorf("step %d is shown without a name or content", d.step)
		}
	}
	for step := range w.steps {
		if seen[step] != 1 {
			t.Errorf("step %d is listed %d times, want once", step, seen[step])
		}
		delete(seen, step)
	}
	if len(seen) != 0 {
		t.Errorf("the list shows steps the workflow does not declare: %v", seen)
	}
}

// TestRunprWorkflowFixprCap checks the /fixpr cap, counted from the run's
// assignment records as written and read back: the third /fixpr is still
// sent and the fourth is not, after the runpr step and after the
// runpr-merge-gate step alike; only fixpr assignments count, so neither the
// runpr nor the runpr-merge-gate assignments do; and an assignment whose
// step cannot be read stops the run.
func TestRunprWorkflowFixprCap(t *testing.T) {
	t.Parallel()
	w := runprWorkflow()
	// records writes fixprs pairs of a fixpr and a runpr assignment, then
	// reads the run's assignments back.
	records := func(t *testing.T, fixprs int, extra ...WorkflowStep) []Assignment {
		t.Helper()
		held := heldStaffRecords(t)
		var steps []WorkflowStep
		for range fixprs {
			steps = append(steps, WorkflowStepFixpr, WorkflowStepRunpr)
		}
		for i, s := range append(steps, extra...) {
			if err := held.BeginAssignment(validAssignmentStart(testStaffRunID, i+1, s)); err != nil {
				t.Fatal(err)
			}
		}
		done, err := held.Assignments(testStaffRunID)
		if err != nil {
			t.Fatal(err)
		}
		return done
	}
	for _, from := range []WorkflowStep{WorkflowStepRunpr, WorkflowStepRunprMergeGate} {
		for fixprs, want := range map[int]WorkflowDecision{
			0: {Kind: TransitionNext, Next: WorkflowStepFixpr},
			2: {Kind: TransitionNext, Next: WorkflowStepFixpr},
			3: {Kind: TransitionStop, Stop: StaffStopFixprCap},
			4: {Kind: TransitionStop, Stop: StaffStopFixprCap},
		} {
			if got := w.Decide(from, AssignmentOutcomeThreads, records(t, fixprs, from)); got != want {
				t.Errorf("%s after %d /fixpr: %+v, want %+v", from.Name(), fixprs, got, want)
			}
		}
	}
	many := records(t, 0, WorkflowStepRunpr, WorkflowStepRunpr, WorkflowStepRunpr, WorkflowStepRunpr)
	if got := w.Decide(WorkflowStepRunpr, AssignmentOutcomeThreads, many); got.Kind != TransitionNext {
		t.Errorf("after four /runpr: %+v, want the fixpr step", got)
	}
	gates := records(t, 0, WorkflowStepRunpr, WorkflowStepRunprMergeGate, WorkflowStepRunpr, WorkflowStepRunprMergeGate,
		WorkflowStepRunpr, WorkflowStepRunprMergeGate, WorkflowStepRunpr, WorkflowStepRunprMergeGate)
	if got := w.Decide(WorkflowStepRunprMergeGate, AssignmentOutcomeThreads, gates); got.Kind != TransitionNext {
		t.Errorf("after four runpr-merge-gate assignments: %+v, want the fixpr step", got)
	}
	// The cap holds only for the transition that declares it.
	if got := w.Decide(WorkflowStepNone, AssignmentOutcomeThreads, records(t, 3)); got.Kind != TransitionNext {
		t.Errorf("the start after three /fixpr: %+v, want the fixpr step", got)
	}
	bad := records(t, 1)
	bad[0].Start.Step = "mergemain"
	for _, from := range []WorkflowStep{WorkflowStepRunpr, WorkflowStepFixpr} {
		outcome := AssignmentOutcomeThreads
		if from == WorkflowStepFixpr {
			outcome = AssignmentOutcomeNoThreads
		}
		if got := w.Decide(from, outcome, bad); got != (WorkflowDecision{Kind: TransitionStop, Stop: StaffStopUnreadable}) {
			t.Errorf("after %s with an assignment of an unreadable step: %+v, want unreadable", from.Name(), got)
		}
	}
}

// TestRunprWorkflowRoutes checks what each step sends and by which row: the
// staff /runpr by the runpr row, the staff /runpr of the runpr-merge-gate
// step by its own row, /fixpr by the row of the PR's class, and no row for a
// class without one or a step no declaration made.
func TestRunprWorkflowRoutes(t *testing.T) {
	t.Parallel()
	w := runprWorkflow()
	pr, err := fixprguard.ParsePRNumber("1280")
	if err != nil {
		t.Fatal(err)
	}
	runpr, ok := w.Step(WorkflowStepRunpr)
	if !ok {
		t.Fatal("no runpr step")
	}
	key, err := runpr.RouteKey(fixprroute.ClassUnknown)
	if err != nil || key != paneinput.RouteRunpr {
		t.Errorf("runpr row = %d, %v; want the runpr row", key, err)
	}
	cmd, err := runpr.Command(pr, key)
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := cmd.Text(); text != "/runpr 1280 --staff" || cmd.Route() != paneinput.RouteRunpr {
		t.Errorf("runpr sends %q by row %d", text, cmd.Route())
	}
	gate, ok := w.Step(WorkflowStepRunprMergeGate)
	if !ok {
		t.Fatal("no runpr_merge_gate step")
	}
	key, err = gate.RouteKey(fixprroute.ClassUnknown)
	if err != nil || key != paneinput.RouteRunprMergeGate {
		t.Errorf("runpr_merge_gate row = %d, %v; want the runpr-merge-gate row", key, err)
	}
	cmd, err = gate.Command(pr, key)
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := cmd.Text(); text != "/runpr 1280 --staff" || cmd.Route() != paneinput.RouteRunprMergeGate {
		t.Errorf("runpr_merge_gate sends %q by row %d", text, cmd.Route())
	}
	fixpr, ok := w.Step(WorkflowStepFixpr)
	if !ok {
		t.Fatal("no fixpr step")
	}
	// The class's row is fixprRoute's (TestFixprRouteMapsClassesToKeys); one
	// class shows the step takes it.
	for class, want := range map[fixprroute.Class]paneinput.RouteKey{
		fixprroute.ClassLow: paneinput.RouteFixprLow,
	} {
		key, err := fixpr.RouteKey(class)
		if err != nil || key != want {
			t.Errorf("class %s: row %d, %v; want %d", class, key, err, want)
			continue
		}
		cmd, err := fixpr.Command(pr, key)
		if err != nil || cmd.Route() != want {
			t.Errorf("class %s: command %+v, %v", class, cmd, err)
		}
		if text, _ := cmd.Text(); text != "/fixpr 1280" {
			t.Errorf("fixpr sends %q", text)
		}
	}
	for _, class := range []fixprroute.Class{fixprroute.ClassUnknown} {
		if _, err := fixpr.RouteKey(class); !errors.Is(err, errStaffWorkflow) {
			t.Errorf("class %d: error = %v, want errStaffWorkflow", class, err)
		}
	}
	if _, ok := w.Step(WorkflowStepNone); ok {
		t.Error("the point before the first step has a declaration")
	}
	if _, err := (StepSpec{}).RouteKey(fixprroute.ClassHigh); !errors.Is(err, errStaffWorkflow) {
		t.Errorf("a spec no declaration made: %v, want errStaffWorkflow", err)
	}
	if _, err := (StepSpec{}).Command(pr, paneinput.RouteRunpr); !errors.Is(err, errStaffWorkflow) {
		t.Errorf("a spec no declaration made: %v, want errStaffWorkflow", err)
	}
	if w.Kind().Name() != staffWorkflowRunpr || WorkflowUnknown.Name() != "" {
		t.Errorf("workflow kind %d names %q", w.Kind(), w.Kind().Name())
	}
}

// TestStaffWorkflowNamesReadBack checks that each step, outcome, and stop
// reason name reads back as its value, and that the names are distinct.
func TestStaffWorkflowNamesReadBack(t *testing.T) {
	t.Parallel()
	for _, s := range []WorkflowStep{WorkflowStepRunpr, WorkflowStepFixpr, WorkflowStepRunprMergeGate} {
		if got, ok := parseWorkflowStep(s.Name()); !ok || got != s {
			t.Errorf("step %q reads back as %d, %v", s.Name(), got, ok)
		}
	}
	if _, ok := parseWorkflowStep(""); ok {
		t.Error("the empty step name read as a step")
	}
	for _, o := range allAssignmentOutcomes[1:] {
		if got, ok := parseAssignmentOutcome(o.Name()); !ok || got != o {
			t.Errorf("outcome %q reads back as %d, %v", o.Name(), got, ok)
		}
	}
	if _, ok := parseAssignmentOutcome(AssignmentOutcomeUnreadable.Name()); ok {
		t.Error("the unreadable outcome read as a kept outcome")
	}
	seen := map[string]struct{}{}
	for r := StaffStopUnreadable; r <= StaffStopDrift; r++ {
		name := r.Name()
		if _, dup := seen[name]; dup {
			t.Errorf("stop reason name %q is used twice", name)
		}
		seen[name] = struct{}{}
		if got, ok := parseStaffStopReason(name); !ok || got != r {
			t.Errorf("stop reason %q reads back as %d, %v", name, got, ok)
		}
	}
	if StaffStopReason(99).Name() != StaffStopUnreadable.Name() {
		t.Error("a stop reason outside the range does not read as unreadable")
	}
	if _, ok := parseStaffStopReason("other"); ok {
		t.Error("an unknown stop reason name read as one")
	}
}
