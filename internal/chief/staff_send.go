package chief

import (
	"context"
	"fmt"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// StaffPaneWriter types into the worker panes of staff's own workspace.
// Contract: it takes a paneinput.Prompt or a paneinput.RelayKey and never a
// string, so a question is answered only by the number of an option; and it
// refuses the staff pane and every pane of another workspace. Only
// NewStaffPaneWriter makes one (guardedTypes).
type StaffPaneWriter struct {
	cmds      Commands
	staffPane PaneID
	workspace string
}

// NewStaffPaneWriter returns the writer for the staff whose pane the
// ancestry check identified as caller, in workspace. Both must be known:
// without them the staff pane and the other workspaces could not be told
// apart from the worker panes. A caller that passed only by a shell pane
// (staff-release after the staff pane is gone) gets none: it never sends.
func NewStaffPaneWriter(cmds Commands, caller staffCaller, workspace string) (StaffPaneWriter, error) {
	pane := caller.Process().pane
	if pane.id == "" || caller.ViaShell() || !workspaceIDForm.MatchString(workspace) {
		return StaffPaneWriter{}, fmt.Errorf("%w: staff's pane or workspace is unknown", errWriteRefused)
	}
	return StaffPaneWriter{cmds: cmds, staffPane: pane, workspace: workspace}, nil
}

// Prompt types p into target's pane with `herdr agent prompt`, which submits
// it. target is the agent as Herdr reported it just before.
func (w StaffPaneWriter) Prompt(ctx context.Context, target Agent, p paneinput.Prompt) error {
	if err := w.refuse(target); err != nil {
		return err
	}
	text, err := p.Text()
	if err != nil {
		return fmt.Errorf("%w: %w", errWriteRefused, err)
	}
	_, err = w.cmds.herdr(ctx, herdrAgent, "prompt", target.Pane.id, text)
	return err
}

// SendKeys presses k in target's pane with `herdr agent send-keys`. It refuses
// the same panes as Prompt.
func (w StaffPaneWriter) SendKeys(ctx context.Context, target Agent, k paneinput.RelayKey) error {
	if err := w.refuse(target); err != nil {
		return err
	}
	key, err := k.Key()
	if err != nil {
		return fmt.Errorf("%w: %w", errWriteRefused, err)
	}
	_, err = w.cmds.herdr(ctx, herdrAgent, "send-keys", target.Pane.id, key)
	return err
}

// refuse returns errWriteRefused for a writer no constructor made and for a
// target that is no worker pane of staff's workspace.
func (w StaffPaneWriter) refuse(target Agent) error {
	if w.staffPane.id == "" {
		return fmt.Errorf("%w: the writer was not made by NewStaffPaneWriter", errWriteRefused)
	}
	if target.Pane.id == "" || target.Pane == w.staffPane || target.Workspace != w.workspace {
		return fmt.Errorf("%w: pane %q of workspace %q", errWriteRefused, target.Pane.id, target.Workspace)
	}
	return nil
}

// staffSendProgress is what one assignment's send changes as it goes: the
// inputs typed and confirmed, in order, and the agent session the pane had
// after /clear or /new was confirmed. It is kept apart from the guarded
// recorder, whose fields only its constructor sets.
type staffSendProgress struct {
	inputs  []SentStep
	session string
	// begun is set once begin wrote the assignment's start.
	begun bool
}

// staffSendRecorder writes staff's assignment record of one send. Contract:
// begin writes the assignment's start before the first input, so a send
// whose start cannot be written types nothing; abort, before the first
// input, writes the assignment's end as stopped; nothing else writes: not
// fail, since whether the input that failed reached the pane is unknown and
// the start without an end keeps the run from sending again, and not end,
// since stage 12 writes the end after reading the outcome. It never writes
// chief's send records or stop.json. Only newStaffSendRecorder makes one
// (guardedTypes).
type staffSendRecorder struct {
	held     *HeldWorkspace
	start    AssignmentStart
	now      func() time.Time
	progress *staffSendProgress
}

// newStaffSendRecorder returns the recorder of the assignment start
// describes; begin stamps the time it is sent.
func newStaffSendRecorder(held *HeldWorkspace, start AssignmentStart, now func() time.Time) (*staffSendRecorder, error) {
	if held == nil || now == nil {
		return nil, fmt.Errorf("%w: the staff recorder needs the held records and a clock", errRecord)
	}
	return &staffSendRecorder{held: held, start: start, now: now, progress: &staffSendProgress{}}, nil
}

func (r *staffSendRecorder) begin(_ context.Context) error {
	rec := r.start
	rec.SentAt = r.now().UTC()
	if err := r.held.BeginAssignment(rec); err != nil {
		return fmt.Errorf("the assignment record cannot be written: %w", err)
	}
	r.progress.begun = true
	return nil
}

func (r *staffSendRecorder) abort(_ context.Context, reason NotSentReason, _ string) error {
	stop := staffStopOfNotSent(reason).Name()
	end := AssignmentEnd{
		Version: staffRecordVersion, Run: r.start.Run, Seq: r.start.Seq, EndedAt: r.now().UTC(),
		Inputs: []string{}, Result: assignmentResultStopped, Stop: &stop, Next: new(staffNextStop),
	}
	if err := r.held.EndAssignment(end); err != nil {
		return fmt.Errorf("the assignment's end cannot be written, so the run cannot send again: %w", err)
	}
	return nil
}

func (r *staffSendRecorder) typed(_ context.Context, step SentStep, session string) error {
	r.progress.inputs = append(r.progress.inputs, step)
	if step == StepClear || step == StepNew {
		r.progress.session = session
	}
	return nil
}

func (*staffSendRecorder) fail(context.Context, SentStep, SentStep, *checkFailure) error { return nil }

func (*staffSendRecorder) end(context.Context, SentStep) error { return nil }

// StaffPaneWriter and staffSendRecorder are what the send and relay paths take.
var (
	_ promptWriter   = (*StaffPaneWriter)(nil)
	_ relayKeyWriter = (*StaffPaneWriter)(nil)
	_ sendRecorder   = (*staffSendRecorder)(nil)
)

// Inputs returns the names of the inputs typed and confirmed, in order, the
// form an assignment's end keeps.
func (r *staffSendRecorder) Inputs() []string {
	out := make([]string, 0, len(r.progress.inputs))
	for _, s := range r.progress.inputs {
		out = append(out, s.String())
	}
	return out
}

// Begun reports whether begin wrote the assignment's start.
func (r *staffSendRecorder) Begun() bool { return r.progress.begun }

// Session returns the agent session the pane had after /clear or /new was
// confirmed, and false when neither was.
func (r *staffSendRecorder) Session() (string, bool) {
	return r.progress.session, r.progress.session != ""
}

// staffStopOfNotSent names the stop of a send refused before its first
// input. Contract: a reason without a stop of its own is unreadable.
func staffStopOfNotSent(reason NotSentReason) StaffStopReason {
	switch reason {
	case NotSentInputLeft:
		return StaffStopInputLeft
	case NotSentModelMismatch, NotSentEffortMismatch:
		return StaffStopModelOrEffort
	case NotSentPaneAmbiguous:
		return StaffStopNoPane
	default:
		return StaffStopUnreadable
	}
}
