package chief

import (
	"fmt"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/fixprroute"
)

// The staff workflow is declared here, in one place: its steps, the command
// each step sends and how it finds its routing table row, and the transition
// after each pair of a step and an outcome, the /fixpr cap included. The
// names carry Workflow, Assignment, or Staff so they are not taken for
// chief's SentStep, ActionOutcome, or a GitHub Actions workflow.

// WorkflowKind names a workflow. The zero value is no workflow.
type WorkflowKind int

const (
	// WorkflowUnknown is no workflow.
	WorkflowUnknown WorkflowKind = iota
	// WorkflowRunpr is the runpr workflow.
	WorkflowRunpr
)

// Name names the workflow in the records, "" for no workflow.
func (k WorkflowKind) Name() string {
	if k == WorkflowRunpr {
		return staffWorkflowRunpr
	}
	return ""
}

// WorkflowStep names a step of a workflow. The zero value is the point
// before the first step of a run, which the transition table also lists.
type WorkflowStep int

const (
	// WorkflowStepNone is the point before the first step.
	WorkflowStepNone WorkflowStep = iota
	// WorkflowStepRunpr sends the staff /runpr.
	WorkflowStepRunpr
	// WorkflowStepFixpr sends /fixpr.
	WorkflowStepFixpr
	// WorkflowStepRunprMergeGate sends the staff /runpr to the
	// runpr-merge-gate row after a step ended with
	// AssignmentOutcomeNoThreadsUnasked.
	WorkflowStepRunprMergeGate
)

// Name names the step in the records, "" for the point before the first
// step, which no assignment has.
func (s WorkflowStep) Name() string {
	switch s {
	case WorkflowStepRunpr:
		return "runpr"
	case WorkflowStepFixpr:
		return "fixpr"
	case WorkflowStepRunprMergeGate:
		return "runpr_merge_gate"
	default:
		return ""
	}
}

// parseWorkflowStep returns the step an assignment record names.
func parseWorkflowStep(name string) (WorkflowStep, bool) {
	for _, s := range []WorkflowStep{WorkflowStepRunpr, WorkflowStepFixpr, WorkflowStepRunprMergeGate} {
		if s.Name() == name {
			return s, true
		}
	}
	return WorkflowStepNone, false
}

// AssignmentOutcome is what the tool read after an assignment ended, from
// git and GitHub only. The zero value is unreadable.
type AssignmentOutcome int

const (
	// AssignmentOutcomeUnreadable is an outcome that could not be read.
	AssignmentOutcomeUnreadable AssignmentOutcome = iota
	// AssignmentOutcomeMerged is a merged PR.
	AssignmentOutcomeMerged
	// AssignmentOutcomeClosed is a PR closed without a merge.
	AssignmentOutcomeClosed
	// AssignmentOutcomeThreads is an open PR with one or more unresolved
	// review threads.
	AssignmentOutcomeThreads
	// AssignmentOutcomeNoThreads is an open PR with no unresolved thread.
	AssignmentOutcomeNoThreads
	// AssignmentOutcomeNoThreadsUnasked is an open PR with no unresolved
	// thread, after an assignment sent to an agent whose harness cannot
	// launch the merge gate's worker of either role, during which staff
	// wrote no wait record.
	AssignmentOutcomeNoThreadsUnasked
)

// Name names the outcome in the records.
func (o AssignmentOutcome) Name() string {
	switch o {
	case AssignmentOutcomeMerged:
		return "merged"
	case AssignmentOutcomeClosed:
		return "closed"
	case AssignmentOutcomeThreads:
		return "threads"
	case AssignmentOutcomeNoThreads:
		return "no_threads"
	case AssignmentOutcomeNoThreadsUnasked:
		return "no_threads_unasked"
	default:
		return "unreadable"
	}
}

// parseAssignmentOutcome returns the read outcome an assignment record
// names; "unreadable" is no outcome a record keeps.
func parseAssignmentOutcome(name string) (AssignmentOutcome, bool) {
	for _, o := range []AssignmentOutcome{AssignmentOutcomeMerged, AssignmentOutcomeClosed, AssignmentOutcomeThreads, AssignmentOutcomeNoThreads, AssignmentOutcomeNoThreadsUnasked} {
		if o.Name() == name {
			return o, true
		}
	}
	return AssignmentOutcomeUnreadable, false
}

// StaffStopReason is why the staff tool stopped a workflow. The zero value
// is unreadable, so a reason never set reads as a stop.
type StaffStopReason int

const (
	// StaffStopUnreadable is an external value that could not be read.
	StaffStopUnreadable StaffStopReason = iota
	// StaffStopRunprNoMerge is a /runpr that ended without a merge.
	StaffStopRunprNoMerge
	// StaffStopNoClass is a PR with no routing class.
	StaffStopNoClass
	// StaffStopDefinition is a definition that differs from the start or
	// from origin/main.
	StaffStopDefinition
	// StaffStopNoPane is a workspace with no single destination pane.
	StaffStopNoPane
	// StaffStopRoutingTable is a routing table that cannot be read.
	StaffStopRoutingTable
	// StaffStopModelOrEffort is a model or effort not confirmed or not
	// matching.
	StaffStopModelOrEffort
	// StaffStopHumanInput is a human input after the last command.
	StaffStopHumanInput
	// StaffStopUnknownSend is a send whose arrival is unknown.
	StaffStopUnknownSend
	// StaffStopThreadsLeft is unresolved threads left after /fixpr.
	StaffStopThreadsLeft
	// StaffStopFixprCap is a /fixpr past the cap.
	StaffStopFixprCap
	// StaffStopInputLeft is unsent text in the destination's input line.
	StaffStopInputLeft
	// StaffStopNotStarted is an assignment that did not start.
	StaffStopNotStarted
	// StaffStopTimeout is a wait that ran past its limit.
	StaffStopTimeout
	// StaffStopConflict is a PR with a merge conflict.
	StaffStopConflict
	// StaffStopDrift is a branch, HEAD, or base that left the start
	// conditions.
	StaffStopDrift
)

// staffStopNames names each stop reason in the records and the output.
var staffStopNames = map[StaffStopReason]string{
	StaffStopUnreadable:    "unreadable",
	StaffStopRunprNoMerge:  "runpr_no_merge",
	StaffStopNoClass:       "no_class",
	StaffStopDefinition:    "definition_changed",
	StaffStopNoPane:        "no_pane",
	StaffStopRoutingTable:  "routing_table",
	StaffStopModelOrEffort: "model_or_effort",
	StaffStopHumanInput:    "human_input",
	StaffStopUnknownSend:   "unknown_send",
	StaffStopThreadsLeft:   "threads_left",
	StaffStopFixprCap:      "fixpr_cap",
	StaffStopInputLeft:     "input_left",
	StaffStopNotStarted:    "not_started",
	StaffStopTimeout:       "timeout",
	StaffStopConflict:      "conflict",
	StaffStopDrift:         "drift",
}

// Name names the stop reason; a value outside the list reads as unreadable.
func (r StaffStopReason) Name() string {
	if name, ok := staffStopNames[r]; ok {
		return name
	}
	return staffStopNames[StaffStopUnreadable]
}

// parseStaffStopReason returns the stop reason a record names.
func parseStaffStopReason(name string) (StaffStopReason, bool) {
	for r, n := range staffStopNames {
		if n == name {
			return r, true
		}
	}
	return StaffStopUnreadable, false
}

// RouteSource says how a step finds its routing table row. The zero value
// finds none.
type RouteSource int

const (
	// RouteSourceUnknown finds no row.
	RouteSourceUnknown RouteSource = iota
	// RouteSourceRow is the fixed row of StepSpec.row.
	RouteSourceRow
	// RouteSourceClass is the row of the PR's routing class (fixprroute).
	RouteSourceClass
)

// StepSpec declares what one step sends, where it sends it, and how long an
// assignment of the step may take, without the time it stops on a question.
// Only runprWorkflow makes one (guardedTypes).
type StepSpec struct {
	command paneinput.CommandKind
	source  RouteSource
	row     paneinput.RouteKey // used only when source is RouteSourceRow
	wait    time.Duration
}

// errStaffWorkflow reports a step, a row, or a class the workflow cannot use:
// the workflow stops as unreadable, never guesses.
var errStaffWorkflow = fmt.Errorf("the staff workflow has no answer")

// RouteKey returns the routing table row the step sends by: its fixed row,
// or the row of class for a step routed by class. Contract: a class with no
// row, or a spec no declaration made, has none.
func (s StepSpec) RouteKey(class fixprroute.Class) (paneinput.RouteKey, error) {
	switch s.source {
	case RouteSourceRow:
		if s.row == paneinput.RouteUnknown {
			break
		}
		return s.row, nil
	case RouteSourceClass:
		if key, ok := fixprRoute(class); ok {
			return key, nil
		}
		return paneinput.RouteUnknown, fmt.Errorf("%w: class %q has no /fixpr row", errStaffWorkflow, class)
	}
	return paneinput.RouteUnknown, fmt.Errorf("%w: the step has no route", errStaffWorkflow)
}

// Command builds the step's command for pr, sent by route: the staff /runpr
// or /fixpr, from the types only. Contract: a spec of another command builds
// none.
func (s StepSpec) Command(pr fixprguard.PRNumber, route paneinput.RouteKey) (paneinput.Command, error) {
	switch s.command {
	case paneinput.CommandRunpr:
		return paneinput.NewStaffRunpr(pr, route)
	case paneinput.CommandFixpr:
		return paneinput.NewFixpr(pr, route)
	default:
		return paneinput.Command{}, fmt.Errorf("%w: the step sends command %d", errStaffWorkflow, int(s.command))
	}
}

// TransitionKind is what a transition does. The zero value stops the
// workflow as unreadable.
type TransitionKind int

const (
	// TransitionStop stops the workflow.
	TransitionStop TransitionKind = iota
	// TransitionNext sends the next step.
	TransitionNext
	// TransitionEnd ends the workflow.
	TransitionEnd
)

// Transition is what the workflow does after a step ends with an outcome.
// next is read only for TransitionNext and stop only for TransitionStop. A
// cap turns a TransitionNext into a stop when the run already holds capLimit
// assignments of the next step. Only runprWorkflow makes one (guardedTypes).
type Transition struct {
	kind     TransitionKind
	next     WorkflowStep
	stop     StaffStopReason
	capLimit int // 0: no cap
	capStop  StaffStopReason
}

// stepOutcome is the key of the transition table: a step and the outcome it
// ended with.
type stepOutcome struct {
	step    WorkflowStep
	outcome AssignmentOutcome
}

// stepDisplay is the name and content shown on a step's line of the list. The
// texts are the constants of staff_text.go. Only runprWorkflow makes one
// (guardedTypes).
type stepDisplay struct {
	step    WorkflowStep
	name    string
	content string
}

// StaffWorkflow declares the steps of one workflow and the transition for
// each pair of a step and an outcome, the start included as WorkflowStepNone.
// A pair the declaration does not list stops the workflow as unreadable.
// Only runprWorkflow makes one (guardedTypes).
type StaffWorkflow struct {
	kind  WorkflowKind
	steps map[WorkflowStep]StepSpec
	table map[stepOutcome]Transition
	// display lists every step once, in the order the list shows them.
	display []stepDisplay
}

// fixprCap is how many /fixpr assignments one run of the runpr workflow
// sends at most.
const fixprCap = 3

// The waits of each step's assignment, without the time stopped on a
// question: a /fixpr, a /runpr of the runpr row, and a /runpr of the
// runpr-merge-gate row, which adds the merge gate's worker, the build checks
// of its fixes, its record, and the CI of the new head to a /runpr.
const (
	staffFixprWait          = 60 * time.Minute
	staffRunprWait          = 120 * time.Minute
	staffRunprMergeGateWait = 240 * time.Minute
)

// runprWorkflow declares the runpr workflow: /fixpr while threads are left,
// the staff /runpr when none are, the staff /runpr to the runpr-merge-gate
// row once after a /runpr of the runpr row that ended with no thread and no
// question, and the end when the PR is merged or closed.
func runprWorkflow() StaffWorkflow {
	end := Transition{kind: TransitionEnd}
	toRunpr := Transition{kind: TransitionNext, next: WorkflowStepRunpr}
	toFixpr := Transition{kind: TransitionNext, next: WorkflowStepFixpr}
	toCappedFixpr := Transition{kind: TransitionNext, next: WorkflowStepFixpr, capLimit: fixprCap, capStop: StaffStopFixprCap}
	noMerge := Transition{kind: TransitionStop, stop: StaffStopRunprNoMerge}
	return StaffWorkflow{
		kind: WorkflowRunpr,
		steps: map[WorkflowStep]StepSpec{
			WorkflowStepRunpr:          {command: paneinput.CommandRunpr, source: RouteSourceRow, row: paneinput.RouteRunpr, wait: staffRunprWait},
			WorkflowStepFixpr:          {command: paneinput.CommandFixpr, source: RouteSourceClass, wait: staffFixprWait},
			WorkflowStepRunprMergeGate: {command: paneinput.CommandRunpr, source: RouteSourceRow, row: paneinput.RouteRunprMergeGate, wait: staffRunprMergeGateWait},
		},
		// The start lists no AssignmentOutcomeNoThreadsUnasked: with no
		// assignment it is never read, and a pair the table does not list
		// stops as unreadable. After the runpr-merge-gate step no outcome
		// leads to that step again.
		table: map[stepOutcome]Transition{
			{WorkflowStepNone, AssignmentOutcomeMerged}:                     end,
			{WorkflowStepNone, AssignmentOutcomeClosed}:                     end,
			{WorkflowStepNone, AssignmentOutcomeThreads}:                    toFixpr,
			{WorkflowStepNone, AssignmentOutcomeNoThreads}:                  toRunpr,
			{WorkflowStepFixpr, AssignmentOutcomeMerged}:                    end,
			{WorkflowStepFixpr, AssignmentOutcomeClosed}:                    end,
			{WorkflowStepFixpr, AssignmentOutcomeThreads}:                   {kind: TransitionStop, stop: StaffStopThreadsLeft},
			{WorkflowStepFixpr, AssignmentOutcomeNoThreads}:                 toRunpr,
			{WorkflowStepFixpr, AssignmentOutcomeNoThreadsUnasked}:          toRunpr,
			{WorkflowStepRunpr, AssignmentOutcomeMerged}:                    end,
			{WorkflowStepRunpr, AssignmentOutcomeClosed}:                    end,
			{WorkflowStepRunpr, AssignmentOutcomeThreads}:                   toCappedFixpr,
			{WorkflowStepRunpr, AssignmentOutcomeNoThreads}:                 noMerge,
			{WorkflowStepRunpr, AssignmentOutcomeNoThreadsUnasked}:          {kind: TransitionNext, next: WorkflowStepRunprMergeGate},
			{WorkflowStepRunprMergeGate, AssignmentOutcomeMerged}:           end,
			{WorkflowStepRunprMergeGate, AssignmentOutcomeClosed}:           end,
			{WorkflowStepRunprMergeGate, AssignmentOutcomeThreads}:          toCappedFixpr,
			{WorkflowStepRunprMergeGate, AssignmentOutcomeNoThreads}:        noMerge,
			{WorkflowStepRunprMergeGate, AssignmentOutcomeNoThreadsUnasked}: noMerge,
		},
		display: []stepDisplay{
			{step: WorkflowStepFixpr, name: staffStepFixprName, content: staffStepFixprContent},
			{step: WorkflowStepRunpr, name: staffStepRunprName, content: staffStepRunprContent},
			{step: WorkflowStepRunprMergeGate, name: staffStepRunprGateName, content: staffStepRunprGateContent},
		},
	}
}

// Kind returns the workflow's kind.
func (w StaffWorkflow) Kind() WorkflowKind { return w.kind }

// Step returns the declaration of step, and false for a step the workflow
// does not have.
func (w StaffWorkflow) Step(step WorkflowStep) (StepSpec, bool) {
	spec, ok := w.steps[step]
	return spec, ok
}

// WorkflowDecision is what the workflow does next: the kind, the next step
// for TransitionNext, and the reason for TransitionStop.
type WorkflowDecision struct {
	Kind TransitionKind
	Next WorkflowStep
	Stop StaffStopReason
}

// Decide returns what follows when step ended with outcome, in a run whose
// assignment records are done (WorkspaceRecords.Assignments; none before the
// first step). Contract: a pair the table does not list, a next step the
// workflow does not declare, an unreadable outcome, and an assignment whose
// step cannot be read stop as StaffStopUnreadable; a capped transition stops
// with its cap's reason when done already holds capLimit assignments of the
// next step, so the assignment past the cap is never sent. The count is read
// from the records each time and kept nowhere else.
func (w StaffWorkflow) Decide(step WorkflowStep, outcome AssignmentOutcome, done []Assignment) WorkflowDecision {
	t, ok := w.table[stepOutcome{step: step, outcome: outcome}]
	if !ok {
		return WorkflowDecision{Kind: TransitionStop, Stop: StaffStopUnreadable}
	}
	steps := make([]WorkflowStep, 0, len(done))
	for _, d := range done {
		s, ok := parseWorkflowStep(d.Start.Step)
		if !ok {
			return WorkflowDecision{Kind: TransitionStop, Stop: StaffStopUnreadable}
		}
		steps = append(steps, s)
	}
	switch t.kind {
	case TransitionEnd:
		return WorkflowDecision{Kind: TransitionEnd}
	case TransitionNext:
		if _, declared := w.steps[t.next]; !declared {
			return WorkflowDecision{Kind: TransitionStop, Stop: StaffStopUnreadable}
		}
		if t.capLimit > 0 {
			n := 0
			for _, s := range steps {
				if s == t.next {
					n++
				}
			}
			if n >= t.capLimit {
				return WorkflowDecision{Kind: TransitionStop, Stop: t.capStop}
			}
		}
		return WorkflowDecision{Kind: TransitionNext, Next: t.next}
	default:
		return WorkflowDecision{Kind: TransitionStop, Stop: t.stop}
	}
}
