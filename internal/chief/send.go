package chief

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// InputKind is what one action typed into a pane. The zero value is no
// input.
type InputKind int

const (
	// InputUnknown is no input.
	InputUnknown InputKind = iota
	// InputCommand is a task command with the inputs before it.
	InputCommand
	// InputReset is the /clear or /new that empties a pane.
	InputReset
	// InputRelay is the key that answers a question with the human's
	// option.
	InputRelay
)

// String names the input kind for the output.
func (k InputKind) String() string {
	switch k {
	case InputCommand:
		return "command"
	case InputReset:
		return "reset"
	case InputRelay:
		return "relay"
	default:
		return unknownName
	}
}

// ActionOutcome separates "nothing was sent" from "sent, then failed". The
// zero value is OutcomeUnknown, which is shown and treated as sent-then-
// failed, never as nothing sent.
type ActionOutcome int

const (
	// OutcomeUnknown is an outcome no step set.
	OutcomeUnknown ActionOutcome = iota
	// OutcomeSent is every input sent and confirmed.
	OutcomeSent
	// OutcomeNotSent is nothing typed into the pane.
	OutcomeNotSent
	// OutcomeSentThenFailed is an input typed, then a step failed; the
	// workspace is stopped until release.
	OutcomeSentThenFailed
	// OutcomeRecordedNotSent is an automatic send whose record was written
	// and then nothing was typed: the merge's automatic send is used up.
	OutcomeRecordedNotSent
)

// String names the outcome for the output and the records.
func (o ActionOutcome) String() string {
	switch o {
	case OutcomeSent:
		return "sent"
	case OutcomeNotSent:
		return "not_sent"
	case OutcomeSentThenFailed:
		return "sent_then_failed"
	case OutcomeRecordedNotSent:
		return "recorded_not_sent"
	default:
		return outcomeUnknown
	}
}

// NotSentReason says why nothing was sent, or which check failed after an
// input. The zero value is NotSentUnknown and is never read as permission to
// send.
type NotSentReason int

const (
	// NotSentUnknown is a reason no step set.
	NotSentUnknown NotSentReason = iota
	// NotSentNotAccepting is a pane that is not idle or done, or that shows
	// a question.
	NotSentNotAccepting
	// NotSentInputLeft is unsent text in the pane's input line.
	NotSentInputLeft
	// NotSentModelMismatch is an OpenCode pane of another model, or a Claude
	// Code pane that switched to another model.
	NotSentModelMismatch
	// NotSentNoTranscript is a Claude Code pane whose session or transcript
	// is unknown, or whose model switch could not be confirmed.
	NotSentNoTranscript
	// NotSentPaneAmbiguous is zero or several panes of the route's agent.
	NotSentPaneAmbiguous
	// NotSentUnreadable is something the tool could not read: a screen of no
	// known shape, the routing table, Herdr, or a record.
	NotSentUnreadable
	// NotSentStopped is a workspace stopped until release.
	NotSentStopped
	// NotSentBusy is a workspace another send holds.
	NotSentBusy
	// NotSentNotOffered is a command the tool does not offer for the
	// workspace now: another next command, no open PR of that number, no
	// takeover, or a task already present for /mkreq.
	NotSentNotOffered
	// NotSentNoWorkspace is a --workspace that is no current task
	// workspace.
	NotSentNoWorkspace
	// NotSentSamePane is a reset candidate that is the pane /runpr went to.
	NotSentSamePane
	// NotSentNoReport is a reset candidate with no report to reset by: the
	// PR detail kept none from it, or its last report (from a Claude Code
	// pane's transcript, or an OpenCode pane's screen) is absent or does not
	// name the PR.
	NotSentNoReport
	// NotSentPaneChanged is a reset candidate whose state changed since the
	// PR detail kept its report.
	NotSentPaneChanged
	// NotSentNoStep is an input that did not finish: /clear kept the
	// session, /new showed no new session, or the command did not start.
	NotSentNoStep
	// NotSentPathUnsupported is a Claude Code pane whose working directory
	// holds a character the transcript rule does not cover, such as "_".
	NotSentPathUnsupported
	// NotSentOtherInput is a reset candidate whose session's last human
	// input is not the command that created the PR: the human went on in
	// that pane after it.
	NotSentOtherInput
	// NotSentCheckMismatch is a relay whose check value no pane's question
	// gives now (the question changed, was answered, or the agent moved), or
	// a chosen reset whose check value no reset item gives now (the pane
	// changed, was sent to, or the item was used).
	NotSentCheckMismatch
	// NotSentNotRelayable is a relay to a question chief does not relay: a
	// multi-select, tabbed, or permission question.
	NotSentNotRelayable
	// NotSentBadOption is a relay of an option number the question does not
	// have, or of an option that is not relayed (free text).
	NotSentBadOption
	// NotSentAutoSendRecord is an automatic send whose record could not be
	// written, or existed already: the merge's automatic send is not made.
	NotSentAutoSendRecord
	// NotSentConditions is an automatic send whose conditions no longer held
	// once the workspace's exclusion was taken.
	NotSentConditions
	// NotSentStaffActive is a workspace where a staff workflow is active.
	NotSentStaffActive
	// NotSentStaffUnreadable is a workspace whose staff record cannot be read
	// or whose recorded staff pane has a mismatched process group.
	NotSentStaffUnreadable
	// NotSentEffortMismatch is an OpenCode pane of another reasoning effort, or
	// a Claude Code pane that switched to another effort.
	NotSentEffortMismatch
	// NotSentHalted is a send the caller's sendGate stopped, whose checks and
	// records did not fail. With nothing sent, the caller starts again from its
	// checks; after an input may have been typed, it sends nothing more.
	NotSentHalted
)

// String names the reason for the output.
func (r NotSentReason) String() string {
	names := map[NotSentReason]string{
		NotSentNotAccepting:    "not_accepting",
		NotSentInputLeft:       "input_left",
		NotSentModelMismatch:   "model_mismatch",
		NotSentNoTranscript:    "no_transcript",
		NotSentPaneAmbiguous:   "pane_ambiguous",
		NotSentUnreadable:      nameUnreadable,
		NotSentStopped:         nameStopped,
		NotSentBusy:            nameBusy,
		NotSentNotOffered:      "not_offered",
		NotSentNoWorkspace:     "no_workspace",
		NotSentSamePane:        "same_pane",
		NotSentNoReport:        noReportName,
		NotSentPaneChanged:     "pane_changed",
		NotSentNoStep:          "step_not_finished",
		NotSentOtherInput:      "other_input",
		NotSentPathUnsupported: namePathUnsupported,
		NotSentCheckMismatch:   "check_mismatch",
		NotSentNotRelayable:    "not_relayable",
		NotSentBadOption:       "bad_option",
		NotSentAutoSendRecord:  "auto_send_record",
		NotSentConditions:      "conditions",
		NotSentStaffActive:     nameStaffActive,
		NotSentStaffUnreadable: nameStaffUnreadable,
		NotSentEffortMismatch:  "effort_mismatch",
		NotSentHalted:          "halted",
	}
	if name, ok := names[r]; ok {
		return name
	}
	return unknownName
}

// SentStep is the last input typed before a failure. The zero value is no
// input.
type SentStep int

const (
	// StepUnknown is no input.
	StepUnknown SentStep = iota
	// StepClear is Claude Code's /clear.
	StepClear
	// StepModel is Claude Code's /model.
	StepModel
	// StepEffort is Claude Code's /effort.
	StepEffort
	// StepNew is OpenCode's /new.
	StepNew
	// StepCommand is the task command.
	StepCommand
	// StepKey is the key of a relay.
	StepKey
)

// String names the step for the output.
func (s SentStep) String() string {
	switch s {
	case StepClear:
		return "clear"
	case StepModel:
		return "model"
	case StepEffort:
		return "effort"
	case StepNew:
		return "new"
	case StepCommand:
		return "command"
	case StepKey:
		return "key"
	default:
		return ""
	}
}

// ActionResult is one send or reset, for the report: where it went, what it
// typed, and how it ended.
type ActionResult struct {
	Workspace string
	Pane      string
	Input     InputKind
	// Command is the command line, or the reset line, typed or meant.
	Command string
	Agent   paneinput.AgentKind
	Model   string
	Outcome ActionOutcome
	Reason  NotSentReason
	// Step is the last input typed, for OutcomeSentThenFailed.
	Step SentStep
	// Detail says in English what the reason was about.
	Detail string
	// Left is the unsent text of the input line, for NotSentInputLeft.
	Left string
	// Panes lists the workspace's panes, for NotSentPaneAmbiguous.
	Panes []string
	// Status and Screen are the pane's status and the tail of its screen
	// after a failure.
	Status AgentStatus
	Screen string
}

// The waits after an input. Herdr reports no completion of /clear, /model,
// or /new and the start of a command shows only in the agent's status, so
// the tool reads again at pollInterval up to pollAttempts times (15 seconds).
const (
	pollInterval          = 500 * time.Millisecond
	pollAttempts          = 30
	chiefCommandStartWait = pollAttempts * pollInterval
)

// sendRecorder writes the records of one send: chief's send record and
// stop, or staff's assignment record. The send path and the relay call it and
// write no record themselves. For a relay, the "input" is its one key: fail
// runs when the key may have reached the pane, end when the agent left the
// question, and typed is never called.
type sendRecorder interface {
	// begin runs after the check before the first input passed and before
	// that input; an error sends nothing.
	begin(ctx context.Context) error
	// abort runs when the send stopped after begin and before the first
	// input was typed (the writer refused it, for example).
	abort(ctx context.Context, reason NotSentReason, detail string) error
	// typed runs after an input was confirmed, with the agent session the
	// pane had then.
	typed(ctx context.Context, step SentStep, session string) error
	// fail runs when the send stopped after its first input: attempted is
	// the input whose confirmation failed or whose write may have reached
	// the pane, last is the last input confirmed before it, and f is the
	// failure.
	fail(ctx context.Context, attempted, last SentStep, f *checkFailure) error
	// end runs when the command was typed and confirmed to start. staff's
	// recorder writes no assignment end here: stage 12 writes it.
	end(ctx context.Context, last SentStep) error
}

// sendGate lets a caller stop a send or a relay between its inputs. *staffJob
// implements it; chief passes none, and its sends run to their end. The caller
// also cancels the context of the reads and waits when it stops a send; the
// herdr call that types an input never sees that and runs to its own limit.
type sendGate interface {
	// beginSend runs before the last check and the start record; false means
	// that nothing may be recorded or sent. It may wait, so what was read
	// before it is old.
	beginSend(ctx context.Context) bool
	// cut reports, after that, that no more input may be typed.
	cut() bool
}

// promptWriter types a prompt into a task pane. PaneWriter, chiefPromptWriter,
// and StaffPaneWriter implement it.
type promptWriter interface {
	Prompt(ctx context.Context, target Agent, p paneinput.Prompt) error
}

// sendOptions configures one execution of the send path: its recorder,
// prompt writer, command-start wait, and whether effort is switched (Claude
// Code) or matched (OpenCode). Chief leaves checkEffort false so its inputs
// and failure reasons stay unchanged.
type sendOptions struct {
	recorder         sendRecorder
	writer           promptWriter
	commandStartWait time.Duration
	checkEffort      bool
}

// chiefSendRecorder writes chief's send start/end records and workspace stop.
// Contract: on failure after an input, Stop is always written before EndSend;
// if Stop fails, EndSend is not written so the unfinished start stops the
// workspace at the next settle.
type chiefSendRecorder struct {
	held  *HeldWorkspace
	now   func() time.Time
	build func() (SendRecord, error)
	id    string
	// endDetail is the reason the end record of a sent send holds, when set:
	// a relay says what it saw.
	endDetail string
}

func (r *chiefSendRecorder) begin(_ context.Context) error {
	rec, err := r.build()
	if err != nil {
		return err
	}
	id, err := r.held.BeginSend(rec, r.now())
	if err != nil {
		return fmt.Errorf("the send record cannot be written: %w", err)
	}
	r.id = id
	return nil
}

func (r *chiefSendRecorder) abort(_ context.Context, _ NotSentReason, detail string) error {
	if err := r.held.EndSend(r.id, OutcomeNotSent.String(), detail, StepUnknown, r.now()); err != nil {
		return fmt.Errorf("the end record cannot be written, so the workspace will stop: %w", err)
	}
	return nil
}

func (*chiefSendRecorder) typed(context.Context, SentStep, string) error { return nil }

func (r *chiefSendRecorder) fail(_ context.Context, attempted, last SentStep, f *checkFailure) error {
	reason := stopReason(last, f)
	if err := r.held.Stop(reason, f.screen, r.id, r.now()); err != nil {
		return fmt.Errorf("the stop record cannot be written: %w", err)
	}
	if err := r.held.EndSend(r.id, OutcomeSentThenFailed.String(), reason, attempted, r.now()); err != nil {
		return fmt.Errorf("the end record cannot be written: %w", err)
	}
	return nil
}

// stopReason names the last input confirmed before a failure in the stop
// record; a send stopped before any input was confirmed says so rather than
// leaving the step blank.
func stopReason(last SentStep, f *checkFailure) string {
	at := "with no input confirmed"
	if last != StepUnknown {
		at = "after " + last.String()
	}
	return fmt.Sprintf("%s: %s: %s", at, f.reason, f.detail)
}

func (r *chiefSendRecorder) end(_ context.Context, last SentStep) error {
	if err := r.held.EndSend(r.id, OutcomeSent.String(), r.endDetail, last, r.now()); err != nil {
		// The start without an end would stop the workspace at the next
		// settle; stop it now so the record and the result agree.
		said := "sent, but"
		if r.endDetail != "" {
			said = r.endDetail + ";"
		}
		wrapped := fmt.Errorf("%s the end record cannot be written, so the workspace is stopped: %w", said, err)
		_ = r.held.Stop(wrapped.Error(), "", r.id, r.now())
		return wrapped
	}
	return nil
}

// chiefPromptWriter wraps PaneWriter and removes the pane's skipped-reset
// records right after the first input succeeds, before waiting for it.
type chiefPromptWriter struct {
	writer PaneWriter
	held   *HeldWorkspace
	typed  bool
}

func (w *chiefPromptWriter) Prompt(ctx context.Context, target Agent, p paneinput.Prompt) error {
	if err := w.writer.Prompt(ctx, target, p); err != nil {
		return err
	}
	if !w.typed {
		w.typed = true
		// A reset skipped for this pane is outdated once an input reached
		// it; a record left behind only waits for start's cleanup, so a
		// failure here does not change the send.
		_ = w.held.removePaneSkips(target.Pane)
	}
	return nil
}

// step is one input of a send and the check that it finished.
type step struct {
	kind   SentStep
	prompt paneinput.Prompt
}

// sendContext is what one send or reset works with: the readers, the writer,
// the held workspace, and the clock.
type sendContext struct {
	deps   Deps
	herdr  Herdr
	writer PaneWriter
	held   *HeldWorkspace
	ws     TaskWorkspace
	// mergemainPR and mergemainHead are the PR and head commit for a
	// /mergemain send; both must be set when sending CommandMergemain and
	// zero for every other send.
	mergemainPR   int
	mergemainHead CommitID
	// fixpr is the basis of a /fixpr send; it must be set when sending
	// CommandFixpr and nil for every other send.
	fixpr *FixprSendRecord
	// fixprSession is the agent session of the Claude Code pane the /fixpr
	// proposal was built for; when set, the check before the first input
	// asks that the pane still has it, so a conversation started since is
	// not cleared unwarned. Set only with fixpr, and by staff for every
	// send to a Claude Code pane, whose human input it checked in that
	// session.
	fixprSession string
	// beforeBegin, when set, runs once the check before the first input
	// passed and before the send record is written; an error sends nothing
	// and is reported with the reason returned. The automatic send checks
	// chief's owner and writes its own record there.
	beforeBegin func() (NotSentReason, error)
	// gate, when set, is asked before the start record and before each input
	// whether to stop.
	gate sendGate
}

// halted reports whether the gate stopped the send. A read or wait that fails
// then failed only because its context ended.
func (s sendContext) halted(ctx context.Context) bool {
	return s.gate != nil && (s.gate.cut() || ctx.Err() != nil)
}

// mayBegin asks the gate whether the send may begin. The target is checked
// after it, never only before.
func (s sendContext) mayBegin(ctx context.Context) bool {
	return s.gate == nil || s.gate.beginSend(ctx)
}

// inputContext returns the context of the herdr call that types an input: with
// a gate, one that ending ctx does not end, so a stop never leaves an input
// half typed.
func (s sendContext) inputContext(ctx context.Context) context.Context {
	if s.gate == nil {
		return ctx
	}
	return context.WithoutCancel(ctx)
}

// The details of a halted send.
const (
	haltedBeforeRecord = "stopped before the send was recorded"
	haltedDuringSend   = "stopped before the send was confirmed"
)

// haltedFailure is the failure of a send stopped after its start record, with
// agent as it was last read.
func haltedFailure(agent Agent) *checkFailure {
	return &checkFailure{reason: NotSentHalted, detail: haltedDuringSend, agent: agent}
}

// paneCheck is what the check before an input asks for besides a pane that
// accepts input with an empty input line.
type paneCheck struct {
	// transcript asks that the location of a Claude Code pane's transcript
	// can be found: before the first input of a command.
	transcript bool
	// model asks that an OpenCode pane shows the route's model: before the
	// first input and before the command after /new.
	model paneinput.OpenCodeModel
	// effort, when set, asks that an OpenCode pane shows the route's reasoning
	// effort (including "-" for no effort): before the first input and before
	// the command after /new, only when the caller enabled effort checking.
	effort paneinput.OpenCodeEffort
	// session, when set, asks that the pane still has this agent session:
	// the one the previous input left, so a session changed by anyone else
	// between two inputs stops the send.
	session string
	// seq, when set, asks that the pane's state has not changed since it
	// was read: a reset sends only to the pane whose report it just read.
	seq *int64
}

// checkFailure is a failed check: its reason, what it was about, and the
// pane's state then.
type checkFailure struct {
	reason NotSentReason
	detail string
	left   string
	agent  Agent
	screen string
}

// checkPane reads the pane again and checks that it accepts input now.
// Contract: every reading is fresh (the agent from `herdr agent get`, the
// screen from `herdr agent read`); a pane that moved, changed agent, or
// cannot be read fails; it returns the agent as read, for the wait after the
// input.
func (s sendContext) checkPane(ctx context.Context, target Agent, check paneCheck) (Agent, *checkFailure) {
	a, err := s.herdr.Agent(ctx, target.Pane)
	if err != nil {
		return target, &checkFailure{reason: NotSentUnreadable, detail: "herdr agent get failed: " + err.Error(), agent: target}
	}
	if !sameAgent(a, target) {
		return a, &checkFailure{reason: NotSentUnreadable, detail: "the pane is no longer the same agent of the workspace", agent: a}
	}
	if check.session != "" && a.Session != check.session {
		return a, &checkFailure{reason: NotSentPaneChanged, detail: "the pane's agent session changed", agent: a}
	}
	if check.seq != nil && a.StateChangeSeq != *check.seq {
		return a, &checkFailure{reason: NotSentPaneChanged, detail: "the pane's state changed since it was read", agent: a}
	}
	raw, err := s.herdr.Screen(ctx, a.Pane, ScreenVisible)
	if err != nil {
		return a, &checkFailure{reason: NotSentUnreadable, detail: "herdr agent read failed: " + err.Error(), agent: a}
	}
	summary := screenSummary(raw)
	fail := func(reason NotSentReason, detail string) (Agent, *checkFailure) {
		return a, &checkFailure{reason: reason, detail: detail, agent: a, screen: summary}
	}
	if a.Status != AgentIdle && a.Status != AgentDone {
		return fail(NotSentNotAccepting, "the agent is not idle or done")
	}
	screen := readScreen(a.Kind, raw)
	switch screen.Kind {
	case ScreenPrompt:
	case ScreenQuestion:
		return fail(NotSentNotAccepting, "the pane shows a question")
	default:
		return fail(NotSentUnreadable, "the screen matches no known shape")
	}
	if !screen.Input.Empty {
		f := &checkFailure{reason: NotSentInputLeft, detail: "the input line holds unsent text", left: screen.Input.Left, agent: a, screen: summary}
		return a, f
	}
	if check.transcript {
		// Only the location is checked: a session nobody has typed into yet
		// has no transcript file, and /clear starts a new session whose
		// transcript the /model check reads.
		if _, err := transcriptPath(s.deps.Env, a.Dir, a.Session); err != nil {
			return fail(transcriptFailure(err))
		}
	}
	if check.model != (paneinput.OpenCodeModel{}) && !check.model.Matches(screen.OpenCodeModel) {
		return fail(NotSentModelMismatch, fmt.Sprintf("the pane shows model %q, not %q; switch it in the pane, then send again", screen.OpenCodeModel, check.model.String()))
	}
	if check.effort != (paneinput.OpenCodeEffort{}) && !check.effort.Matches(screen.OpenCodeEffort) {
		return fail(NotSentEffortMismatch, fmt.Sprintf("the pane shows effort %q, not %q; switch it in the pane, then send again", screen.OpenCodeEffort, check.effort.String()))
	}
	return a, nil
}

// targetPane returns the one agent of kind in the workspace that works in
// its worktree. Contract: zero or several such agents is no target, so a
// pane the human may be talking to is never chosen among several; a pane
// whose directory is not the worktree's root is never one; chief's own
// workspace is never a task workspace, so its panes are never among them.
func targetPane(ws TaskWorkspace, kind paneinput.AgentKind) (Agent, []string, bool) {
	var found []Agent
	var panes []string
	for _, a := range ws.Agents {
		panes = append(panes, a.Pane.String()+" "+agentLabel(a.Kind))
		if a.Kind == kind && kind != paneinput.AgentUnknown && inWorktree(a.Dir, ws.Worktree) {
			found = append(found, a)
		}
	}
	if len(found) != 1 {
		return Agent{}, panes, false
	}
	return found[0], panes, true
}

// sameAgent reports whether a fresh reading of a pane is still the agent it
// was: the same workspace, agent, and working directory.
func sameAgent(a, was Agent) bool {
	return a.Workspace == was.Workspace && a.Kind == was.Kind && a.Dir == was.Dir
}

// inWorktree reports whether dir, its links resolved, is the worktree's root.
// A directory below the root is not accepted: another worktree may be nested
// there, and telling it apart would take git in a directory chosen by the
// pane.
func inWorktree(dir, worktree string) bool {
	resolved, err := filepath.EvalSymlinks(dir)
	return err == nil && worktree != "" && resolved == worktree
}

// sendCommand sends cmd by route to the workspace: the agent's reset, its
// model, and the command, each after its check (the design, 3.1.3).
// Contract: when a check fails before the first input nothing is typed and
// the result is OutcomeNotSent; once an input is typed, a failure is never
// retried: the workspace is stopped and the result is
// OutcomeSentThenFailed; the start record is written before the first input
// and the end record after the last.
func (s sendContext) sendCommand(ctx context.Context, cmd paneinput.Command, route paneinput.Route) ActionResult {
	res, target, steps, first, ok := s.prepareCommandSend(cmd, route, false)
	if !ok {
		return res
	}
	return s.chiefRun(ctx, res, target, steps, first, route, &cmd)
}

// sendCommandWith sends cmd by route to the workspace using caller-supplied
// sendOptions (recorder, prompt writer, command-start wait, and effort check).
func (s sendContext) sendCommandWith(ctx context.Context, cmd paneinput.Command, route paneinput.Route, opts sendOptions) ActionResult {
	res, target, steps, first, ok := s.prepareCommandSend(cmd, route, opts.checkEffort)
	if !ok {
		return res
	}
	return s.run(ctx, res, target, steps, first, route, opts)
}

// prepareCommandSend validates target, command, and route, and assembles the
// input sequence and initial check for a command send.
func (s sendContext) prepareCommandSend(cmd paneinput.Command, route paneinput.Route, checkEffort bool) (res ActionResult, target Agent, steps []step, first paneCheck, ok bool) {
	text, _ := cmd.Text()
	model, _ := route.ModelText()
	res = ActionResult{Workspace: s.ws.Worktree, Input: InputCommand, Command: text, Agent: route.Agent(), Model: model}
	target, panes, found := targetPane(s.ws, route.Agent())
	if !found {
		res.Outcome, res.Reason, res.Panes = OutcomeNotSent, NotSentPaneAmbiguous, panes
		res.Detail = "the workspace has no single pane of the route's agent"
		return res, Agent{}, nil, paneCheck{}, false
	}
	res.Pane = target.Pane.String()
	typeCmd, err := paneinput.TypeCommand(cmd)
	if err != nil {
		return notSent(res, NotSentUnreadable, "the command cannot be typed: "+err.Error()), Agent{}, nil, paneCheck{}, false
	}
	if cmd.Route() == paneinput.RouteMergemain && route.Agent() != paneinput.AgentClaudeCode {
		return notSent(res, NotSentUnreadable, "/mergemain can only be sent to Claude Code"), Agent{}, nil, paneCheck{}, false
	}
	switch route.Agent() {
	case paneinput.AgentClaudeCode:
		switchModel, err := paneinput.SwitchModel(route.ClaudeModel())
		if err != nil {
			return notSent(res, NotSentUnreadable, "the route's model cannot be typed: "+err.Error()), Agent{}, nil, paneCheck{}, false
		}
		steps = []step{{StepClear, paneinput.ClearSession()}, {StepModel, switchModel}}
		if checkEffort {
			switchEffort, err := paneinput.SwitchEffort(route.ClaudeEffort())
			if err != nil {
				return notSent(res, NotSentUnreadable, "the route's effort cannot be typed: "+err.Error()), Agent{}, nil, paneCheck{}, false
			}
			steps = append(steps, step{StepEffort, switchEffort})
		}
		steps = append(steps, step{StepCommand, typeCmd})
		first.transcript = true
		first.session = s.fixprSession
	case paneinput.AgentOpenCode:
		steps = []step{{StepNew, paneinput.NewSession()}, {StepCommand, typeCmd}}
		first.model = route.OpenCodeModel()
		if checkEffort {
			first.effort = route.OpenCodeEffort()
		}
	default:
		return notSent(res, NotSentUnreadable, "the route has no agent"), Agent{}, nil, paneCheck{}, false
	}
	return res, target, steps, first, true
}

// chiefRun executes run with chief's recorder, prompt writer, and default
// command-start wait.
func (s sendContext) chiefRun(ctx context.Context, res ActionResult, target Agent, steps []step, first paneCheck, route paneinput.Route, cmd *paneinput.Command) ActionResult {
	rec := &chiefSendRecorder{
		held:  s.held,
		now:   s.deps.Now,
		build: func() (SendRecord, error) { return s.buildSendRecord(res, steps, cmd) },
	}
	writer := &chiefPromptWriter{writer: s.writer, held: s.held}
	return s.run(ctx, res, target, steps, first, route, sendOptions{
		recorder:         rec,
		writer:           writer,
		commandStartWait: chiefCommandStartWait,
	})
}

// buildSendRecord assembles the start record for a command or reset send,
// attaching PR and Head when sending /mergemain and the basis when sending
// /fixpr.
func (s sendContext) buildSendRecord(res ActionResult, steps []step, cmd *paneinput.Command) (SendRecord, error) {
	var prompts []string
	for _, st := range steps {
		line, err := st.prompt.Text()
		if err != nil {
			return SendRecord{}, fmt.Errorf("an input cannot be typed: %w", err)
		}
		prompts = append(prompts, line)
	}
	rec := SendRecord{Pane: res.Pane, Input: res.Input.String(), Command: res.Command, Agent: agentLabel(res.Agent), Model: res.Model, Prompts: prompts}
	if cmd == nil {
		return rec, nil
	}
	kind, arg, err := cmd.Parts()
	if err != nil {
		return SendRecord{}, fmt.Errorf("the command cannot be typed: %w", err)
	}
	rec.Kind, rec.Arg = kind.Name(), arg
	if kind == paneinput.CommandMergemain {
		if s.mergemainPR <= 0 || s.mergemainHead.IsZero() || strconv.Itoa(s.mergemainPR) != arg {
			return SendRecord{}, fmt.Errorf("%w: the /mergemain send lacks the PR number or head commit", errRecord)
		}
		rec.PR, rec.Head = s.mergemainPR, s.mergemainHead
	}
	if kind == paneinput.CommandFixpr {
		if s.fixpr == nil || strconv.Itoa(s.fixpr.PR) != arg {
			return SendRecord{}, fmt.Errorf("%w: the /fixpr send lacks its basis or names another PR", errRecord)
		}
		basis := *s.fixpr
		rec.Fixpr = &basis
	}
	return rec, nil
}

// notSent fills a result for nothing typed.
func notSent(res ActionResult, reason NotSentReason, detail string) ActionResult {
	res.Outcome, res.Reason, res.Detail = OutcomeNotSent, reason, detail
	return res
}

// validateSendOptions checks that opts has both writers and a valid
// commandStartWait when steps contains StepCommand.
func validateSendOptions(steps []step, opts sendOptions) (string, bool) {
	if opts.recorder == nil || opts.writer == nil {
		return "send options lack a recorder or prompt writer", false
	}
	if hasCommandStep(steps) {
		if _, ok := commandStartAttempts(opts.commandStartWait); !ok {
			return "command start wait must be positive", false
		}
	}
	return "", true
}

// run types steps into target after checking it before each, waiting for
// each to finish. Every record write goes through opts.recorder and every
// pane input through opts.writer. A send the gate stops ends with
// NotSentHalted: before the start record as not sent, with nothing recorded,
// and after it as sent then failed, with nothing more typed and the start left
// without an end. A first input the writer refuses reached nothing and is not
// sent with the recorder's abort, whether the gate stopped the send or not.
func (s sendContext) run(ctx context.Context, res ActionResult, target Agent, steps []step, first paneCheck, route paneinput.Route, opts sendOptions) ActionResult {
	if detail, ok := validateSendOptions(steps, opts); !ok {
		return notSent(res, NotSentUnreadable, detail)
	}
	agent, res, ok := s.start(ctx, res, target, first, opts)
	if !ok {
		return res
	}
	var failed *checkFailure
	last := StepUnknown
	for i, st := range steps {
		if last != StepUnknown {
			check := paneCheck{session: agent.Session}
			if st.kind == StepCommand && route.Agent() == paneinput.AgentOpenCode {
				check.model = route.OpenCodeModel()
				if opts.checkEffort {
					check.effort = route.OpenCodeEffort()
				}
			}
			agent, failed = s.checkPane(ctx, agent, check)
			if failed != nil {
				return s.fail(ctx, opts.recorder, res, last, last, failed)
			}
		}
		// The /effort record must be one written after this input, so the
		// transcript's position is taken before the input is typed; a record
		// from earlier in the session is not this switch.
		var effortFrom int64
		if st.kind == StepEffort {
			pos, err := transcriptPosition(ctx, s.deps.Sleep, s.deps.Env, agent.Dir, agent.Session)
			if err != nil {
				return s.fail(ctx, opts.recorder, res, last, last, &checkFailure{reason: NotSentNoTranscript, detail: err.Error(), agent: agent})
			}
			effortFrom = pos
		}
		if s.halted(ctx) {
			return s.fail(ctx, opts.recorder, res, last, last, haltedFailure(agent))
		}
		if failedRes, ok := s.prompt(ctx, opts, res, agent, st, last); !ok {
			return failedRes
		}
		agent, failed = s.await(ctx, agent, st, route, opts, effortFrom)
		if failed != nil {
			return s.fail(ctx, opts.recorder, res, st.kind, last, failed)
		}
		if err := opts.recorder.typed(ctx, st.kind, agent.Session); err != nil {
			return s.fail(ctx, opts.recorder, res, st.kind, st.kind, &checkFailure{reason: NotSentUnreadable, detail: err.Error(), agent: agent})
		}
		if i+1 < len(steps) {
			// The agent the step's wait returned stays the one the next
			// check compares with, so a session that changes during this
			// wait still stops the send there.
			_, failed = s.awaitAccepting(ctx, agent, st.kind)
			if failed != nil {
				return s.fail(ctx, opts.recorder, res, st.kind, st.kind, failed)
			}
		}
		last = st.kind
	}
	if s.halted(ctx) {
		return s.fail(ctx, opts.recorder, res, last, last, haltedFailure(agent))
	}
	res.Outcome = OutcomeSent
	if err := opts.recorder.end(ctx, last); err != nil {
		res.Detail = err.Error()
	}
	return res
}

// start checks target before the first input and records the start of the
// send. It returns the agent as checked, or false with the result of a send
// that typed and recorded nothing.
func (s sendContext) start(ctx context.Context, res ActionResult, target Agent, first paneCheck, opts sendOptions) (Agent, ActionResult, bool) {
	if !s.mayBegin(ctx) {
		return Agent{}, notSent(res, NotSentHalted, haltedBeforeRecord), false
	}
	agent, failed := s.checkPane(ctx, target, first)
	if s.halted(ctx) {
		return Agent{}, notSent(res, NotSentHalted, haltedBeforeRecord), false
	}
	if failed != nil {
		res = notSent(res, failed.reason, failed.detail)
		res.Left, res.Status = failed.left, failed.agent.Status
		return Agent{}, res, false
	}
	if s.beforeBegin != nil {
		if reason, err := s.beforeBegin(); err != nil {
			return Agent{}, notSent(res, reason, err.Error()), false
		}
	}
	if err := opts.recorder.begin(ctx); err != nil {
		return Agent{}, notSent(res, NotSentUnreadable, err.Error()), false
	}
	return agent, res, true
}

// prompt types st into agent, the step after last, and returns false with
// the result when it failed. A refusal of the writer before the first input
// reached nothing and ends the send as not sent; any other failure counts
// as typed.
func (s sendContext) prompt(ctx context.Context, opts sendOptions, res ActionResult, agent Agent, st step, last SentStep) (ActionResult, bool) {
	if err := opts.writer.Prompt(s.inputContext(ctx), agent, st.prompt); err != nil {
		if errors.Is(err, errWriteRefused) {
			if last == StepUnknown {
				// The writer refused before running herdr: nothing reached
				// the pane.
				res = notSent(res, NotSentUnreadable, err.Error())
				if aerr := opts.recorder.abort(ctx, NotSentUnreadable, err.Error()); aerr != nil {
					res.Detail += "; " + aerr.Error()
				}
				return res, false
			}
			// The writer refused before running herdr for st, so only the
			// previously completed step last was typed.
			return s.fail(ctx, opts.recorder, res, last, last, &checkFailure{reason: NotSentUnreadable, detail: err.Error(), agent: agent}), false
		}
		// Herdr may have typed the input before it failed, so a failed
		// write counts as typed; the last input confirmed before it stays
		// the step the stop record names.
		return s.fail(ctx, opts.recorder, res, st.kind, last, &checkFailure{reason: NotSentUnreadable, detail: "herdr agent prompt failed: " + err.Error(), agent: agent}), false
	}
	return res, true
}

// fail records a failure after an input through rec and fills res. attempted
// is the input the failure was about, which the result and the end record
// name; last is the last input confirmed before it, which the stop record
// names. A failure of a halted send is the stop, not a failure of its own: rec
// is told nothing.
func (s sendContext) fail(ctx context.Context, rec sendRecorder, res ActionResult, attempted, last SentStep, f *checkFailure) ActionResult {
	if s.halted(ctx) {
		return sentThenFailed(res, attempted, haltedFailure(f.agent))
	}
	res = sentThenFailed(res, attempted, f)
	if err := rec.fail(ctx, attempted, last, f); err != nil {
		res.Detail += "; " + err.Error()
	}
	return res
}

// sentThenFailed fills res with the failure f of the input attempted.
func sentThenFailed(res ActionResult, attempted SentStep, f *checkFailure) ActionResult {
	res.Outcome, res.Reason, res.Step, res.Detail = OutcomeSentThenFailed, f.reason, attempted, f.detail
	res.Left, res.Status, res.Screen = f.left, f.agent.Status, f.screen
	return res
}

// hasCommandStep reports whether steps includes StepCommand.
func hasCommandStep(steps []step) bool {
	return slices.ContainsFunc(steps, func(st step) bool { return st.kind == StepCommand })
}

// commandStartAttempts converts a command-start wait duration into poll
// attempts at pollInterval, rounding up without integer overflow. A
// non-positive wait fails closed.
func commandStartAttempts(wait time.Duration) (int, bool) {
	if wait <= 0 {
		return 0, false
	}
	attempts := wait / pollInterval
	if wait%pollInterval != 0 {
		attempts++
	}
	if attempts > math.MaxInt {
		return 0, false
	}
	return int(attempts), true
}

// await waits until the input of st finished: /clear gave the pane a new
// session, /model is recorded in the new session's transcript with the
// route's model, /effort is recorded after the transcript position
// transcriptFrom, /new shows a new session, and the command made the agent
// start. Contract: a wait that runs out is a failure, never success.
func (s sendContext) await(ctx context.Context, before Agent, st step, route paneinput.Route, opts sendOptions, transcriptFrom int64) (Agent, *checkFailure) {
	switch st.kind {
	case StepClear:
		return s.poll(ctx, before, NotSentNoStep, "the session did not change after /clear", func(a Agent, _ string) bool {
			return a.Session != "" && a.Session != before.Session
		})
	case StepNew:
		return s.poll(ctx, before, NotSentNoStep, "the pane shows no new session after /new", func(a Agent, raw string) bool {
			return readScreen(a.Kind, raw).NewSession
		})
	case StepModel:
		return s.awaitModel(ctx, before, route.ClaudeModel())
	case StepEffort:
		return s.awaitEffort(ctx, before, route.ClaudeEffort(), transcriptFrom)
	case StepCommand:
		attempts, ok := commandStartAttempts(opts.commandStartWait)
		if !ok {
			return before, &checkFailure{reason: NotSentUnreadable, detail: "command start wait must be positive", agent: before}
		}
		// Only the agent's status shows that the command started: a changed
		// state_change_seq alone does not, since a command typed but not
		// submitted can sit in the input line while the state changes for
		// another reason.
		return s.pollWith(ctx, before, attempts, NotSentNoStep, "the agent did not start the command", func(a Agent, _ string) bool {
			return a.Status == AgentWorking || a.Status == AgentBlocked
		})
	default:
		return before, &checkFailure{reason: NotSentUnreadable, detail: "an input of no known kind", agent: before}
	}
}

// awaitAccepting waits after the input of kind, which finished, until the
// pane accepts the next input as checkPane requires: the agent idle or done
// and the screen a prompt. Herdr can report working for a while after /clear
// gave the pane a new session, while the screen already shows the empty
// prompt. Contract: the wait ends on the same conditions the check before
// the next input asks, so a pane that only lags is not stopped; a wait that
// runs out is a failure, never success.
func (s sendContext) awaitAccepting(ctx context.Context, before Agent, kind SentStep) (Agent, *checkFailure) {
	why := fmt.Sprintf("the agent did not become idle or done with a prompt after %s", kind)
	return s.poll(ctx, before, NotSentNotAccepting, why, func(a Agent, raw string) bool {
		return (a.Status == AgentIdle || a.Status == AgentDone) && readScreen(a.Kind, raw).Kind == ScreenPrompt
	})
}

// poll reads the pane until done holds, up to pollAttempts times. A wait
// that runs out fails with reason and why as its detail.
func (s sendContext) poll(ctx context.Context, before Agent, reason NotSentReason, why string, done func(Agent, string) bool) (Agent, *checkFailure) {
	return s.pollWith(ctx, before, pollAttempts, reason, why, done)
}

// pollWith reads the pane until done holds, up to attempts times. A wait
// that runs out fails with reason and why as its detail.
func (s sendContext) pollWith(ctx context.Context, before Agent, attempts int, reason NotSentReason, why string, done func(Agent, string) bool) (Agent, *checkFailure) {
	last := before
	var raw string
	for range attempts {
		if err := s.deps.Sleep(ctx, pollInterval); err != nil {
			return last, &checkFailure{reason: NotSentNoStep, detail: err.Error(), agent: last}
		}
		a, err := s.herdr.Agent(ctx, before.Pane)
		if err != nil {
			continue
		}
		if !sameAgent(a, before) {
			return a, &checkFailure{reason: NotSentUnreadable, detail: "the pane is no longer the same agent of the workspace", agent: a}
		}
		last = a
		raw, err = s.herdr.Screen(ctx, a.Pane, ScreenVisible)
		if err != nil {
			continue
		}
		if done(a, raw) {
			return a, nil
		}
	}
	summary := screenSummary(raw)
	return last, &checkFailure{reason: reason, detail: why, agent: last, screen: summary}
}

// awaitModel reads the new session's transcript until its /model record
// names want, up to transcriptReads times. A record of another model fails
// at once: the pane runs another model than the route's.
func (s sendContext) awaitModel(ctx context.Context, before Agent, want paneinput.ClaudeModel) (Agent, *checkFailure) {
	return s.awaitTranscriptSwitch(
		ctx, before, 0,
		"no /model record in the transcript",
		NotSentModelMismatch, "the transcript records a switch to another model",
		func(data []byte) (SwitchKind, bool) {
			got := readModelSwitch(data)
			return got.Kind, want != paneinput.ClaudeModelUnknown && got.Model == want
		},
	)
}

// awaitEffort reads the new session's transcript until its /effort record
// names want, up to transcriptReads times. Only the records written after
// transcriptFrom count, so an /effort of an earlier input of the session is
// not read as this switch. A record of another effort fails at once: the
// pane switched to another effort than the route's.
func (s sendContext) awaitEffort(ctx context.Context, before Agent, want paneinput.ClaudeEffort, transcriptFrom int64) (Agent, *checkFailure) {
	return s.awaitTranscriptSwitch(
		ctx, before, transcriptFrom,
		"no /effort record in the transcript",
		NotSentEffortMismatch, "the transcript records a switch to another effort",
		func(data []byte) (SwitchKind, bool) {
			got := readEffortSwitch(data)
			return got.Kind, want != paneinput.ClaudeEffortUnknown && got.Effort == want
		},
	)
}

// awaitTranscriptSwitch rereads the new session's transcript until check
// reports SwitchFound (succeeding on match or failing immediately with
// mismatchReason) or retries run out (NotSentNoTranscript). check reads only
// the records after transcriptFrom; a transcript shorter than it cannot hold
// the record and is read again.
func (s sendContext) awaitTranscriptSwitch(
	ctx context.Context,
	before Agent,
	transcriptFrom int64,
	noRecordDetail string,
	mismatchReason NotSentReason,
	mismatchDetail string,
	check func([]byte) (SwitchKind, bool),
) (Agent, *checkFailure) {
	path, err := transcriptPath(s.deps.Env, before.Dir, before.Session)
	if err != nil {
		return before, &checkFailure{reason: NotSentNoTranscript, detail: err.Error(), agent: before}
	}
	why := noRecordDetail
	for range transcriptReads {
		if err := s.deps.Sleep(ctx, transcriptInterval); err != nil {
			return before, &checkFailure{reason: NotSentNoTranscript, detail: err.Error(), agent: before}
		}
		data, err := readTranscript(path, transcriptLimit)
		if err != nil {
			why = err.Error()
			continue
		}
		if transcriptFrom > int64(len(data)) {
			why = whyTranscriptLine
			continue
		}
		kind, matched := check(data[transcriptFrom:])
		switch {
		case kind == SwitchFound && matched:
			return before, nil
		case kind == SwitchFound:
			return before, &checkFailure{reason: mismatchReason, detail: mismatchDetail, agent: before}
		case kind == SwitchUnreadable:
			why = whyTranscriptLine
		}
	}
	return before, &checkFailure{reason: NotSentNoTranscript, detail: why, agent: before}
}

// errNoChiefPane reports a chief pane Herdr does not list.
var errNoChiefPane = errors.New("the chief pane is not among Herdr's agents")

// chiefWorkspaceOf returns the workspace chief's pane is in.
func chiefWorkspaceOf(agents []Agent, chiefPane PaneID) (Agent, error) {
	i := slices.IndexFunc(agents, func(a Agent) bool { return a.Pane == chiefPane })
	if i < 0 {
		return Agent{}, fmt.Errorf("%w: %s", errNoChiefPane, chiefPane)
	}
	return agents[i], nil
}
