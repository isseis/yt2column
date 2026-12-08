package chief

import (
	"fmt"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// The types below are the JSON the tool prints. Every string that came from
// outside (a label, a question, a PR title, a problem text) is passed through
// Sanitize on the way in, so a terminal that shows the output cannot be
// rewritten by it.

// SnapshotOutput is the output of `chief snapshot`.
type SnapshotOutput struct {
	Protocol int             `json:"protocol"`
	StateDir string          `json:"state_dir"`
	Rows     []RowOutput     `json:"rows"`
	Pending  []PendingOutput `json:"pending"`
	// NewNotices lists the items not announced before in this session.
	NewNotices []ItemID `json:"new_notices"`
	Problems   []string `json:"problems"`
	// Baseline is the value `chief wait --since` takes.
	Baseline WaitBaseline `json:"baseline"`
	// Table is the status table, one line per element, which /chief pastes
	// in a code block unchanged.
	Table []string `json:"table"`
	// TableUnreadable names the table sources that could not be read and
	// the question panes shown by their pane IDs, for investigation; /chief
	// does not show it. Its wording is not part of the output's contract;
	// it is empty when every source was read and every question pane was
	// shown by its tab's label.
	TableUnreadable []string `json:"table_unreadable"`
}

// RowOutput is one row of the status table.
type RowOutput struct {
	Workspace  string           `json:"workspace"`
	Label      string           `json:"label"`
	Task       string           `json:"task"`
	State      string           `json:"state"`
	Urgency    string           `json:"urgency"`
	Turn       string           `json:"turn"`
	Position   PositionOutput   `json:"position"`
	Next       *NextOutput      `json:"next"`
	Takeover   *NextOutput      `json:"takeover"`
	Unreadable []string         `json:"unreadable"`
	Questions  []QuestionOutput `json:"questions"`
	PR         *PROutput        `json:"pr"`
	// Conflict is the resolution of a conflict row, null on any other row.
	Conflict *ConflictOutput `json:"conflict"`
	// Running is null when no command is decided.
	Running *RunningOutput `json:"running"`
	// RunningUnknown is why a running row shows no command, "" otherwise.
	RunningUnknown string `json:"running_unknown"`
	// Idle is true for a row left over or not yet used. It is for
	// diagnosis; /chief does not show it in the table.
	Idle    bool        `json:"idle"`
	Stopped *StopOutput `json:"stopped"`
	// ProposesRemoval marks the row of a finished task whose workspace
	// chief made and proposes to remove; the removal item says more.
	ProposesRemoval bool `json:"proposes_removal"`
	// StaffActive is true when staff-active.json is present for the workspace.
	StaffActive bool `json:"staff_active"`
	// StaffPaneProcess is the verified state of the workspace's staff-pane.json
	// record ("", "match", "missing", "no_agent", "changed", or "unreadable").
	StaffPaneProcess string `json:"staff_pane_process"`
}

// PositionOutput is a row's position: the document and the progress.
type PositionOutput struct {
	Document string `json:"document"`
	// PlanPR is N of PR-N when Document is "plan_pr", 0 otherwise.
	PlanPR   int    `json:"plan_pr"`
	Progress string `json:"progress"`
}

// NextOutput is a command offered for a workspace.
type NextOutput struct {
	// Command is the command line, such as "/runplan 0088". A /mkreq has no
	// issue number: the human names it.
	Command string `json:"command"`
	// Request is the --command value `chief send` takes to send this
	// command; a /mkreq is sent with the issue number the human names.
	Request string `json:"request"`
	// Sendable is true when the command can be sent with the agent and model
	// shown; false means Problem says why not.
	Sendable bool   `json:"sendable"`
	Agent    string `json:"agent"`
	Model    string `json:"model"`
	Problem  string `json:"problem"`
}

// QuestionOutput is one agent's question.
type QuestionOutput struct {
	Pane      string `json:"pane"`
	Agent     string `json:"agent"`
	Kind      string `json:"kind"`
	Merge     bool   `json:"merge"`
	Relayable bool   `json:"relayable"`
	// Check is the value `chief relay --check` takes for this question,
	// absent when the question is not relayed.
	Check   CheckValue     `json:"check,omitempty"`
	Text    string         `json:"text"`
	Options []OptionOutput `json:"options"`
	Tabs    []string       `json:"tabs"`
}

// OptionOutput is one option of a question.
type OptionOutput struct {
	Number      int    `json:"number"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// PROutput is an open pull request.
type PROutput struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	// Head is the PR's head commit, "" when none was read.
	Head string `json:"head"`
}

// ConflictOutput is how far the resolution of a conflict row has gone, and
// the automatic conflict-resolution conditions that did not hold in this
// round.
type ConflictOutput struct {
	// Phase is the phase's name (conflictPhaseName).
	Phase string `json:"phase"`
	// Reasons are the condition names that did not hold when a tick
	// considered an automatic /mergemain send for this row, empty otherwise.
	Reasons []string `json:"reasons"`
}

// ConflictItemOutput is what a conflict item offers the human.
type ConflictItemOutput struct {
	// Phase is the phase's name (conflictPhaseName).
	Phase string `json:"phase"`
	// CanSend is true when /mergemain can be sent by the human's choice now.
	CanSend bool `json:"can_send"`
	// Reasons are the conditions that did not hold, empty when CanSend.
	Reasons []string `json:"reasons"`
	// ConversationLost is true when sending clears a conversation the
	// human had in the pane after the task's last command.
	ConversationLost bool `json:"conversation_lost"`
}

// conflictItemOutput converts a conflict item.
func conflictItemOutput(c *ConflictItem) *ConflictItemOutput {
	if c == nil {
		return nil
	}
	return &ConflictItemOutput{Phase: conflictPhaseName(c.Phase), CanSend: c.Offer.CanSend, Reasons: sanitizeAll(c.Offer.Reasons), ConversationLost: c.Offer.ConversationLost}
}

// PendingOutput is one item waiting on the human.
type PendingOutput struct {
	ID        ItemID          `json:"id"`
	Kind      string          `json:"kind"`
	Workspace string          `json:"workspace"`
	Label     string          `json:"label"`
	Question  *QuestionOutput `json:"question"`
	PR        *PROutput       `json:"pr"`
	Proposal  *NextOutput     `json:"proposal"`
	// Reset is a skipped reset offered to the human, set on a reset item.
	Reset *ResetOutput `json:"reset"`
	// Removal is the proposed removal, set on a removal item.
	Removal *RemovalOutput `json:"removal"`
	// Reasons are the conditions of the automatic send that did not hold
	// for a proposal after a merge.
	Reasons []string `json:"reasons"`
	// Conflict is the offer of a conflict item, null on any other item.
	Conflict *ConflictItemOutput `json:"conflict"`
	// ReviewSkippable is set on a review item whose PR detail was gathered
	// for the current head and judged the review skippable.
	ReviewSkippable bool      `json:"review_skippable"`
	FirstSeen       time.Time `json:"first_seen"`
	New             bool      `json:"new"`
	// Number is the item's number in this session's lists, kept for the
	// session and never reused; 0 when none could be given.
	Number int `json:"number"`
}

// ResetOutput is a skipped reset offered to the human: the pane, its agent,
// the input that empties it, the scene it was skipped in, the command that
// ran in the pane, and the value `chief reset --check` takes for it.
type ResetOutput struct {
	Pane    string     `json:"pane"`
	Agent   string     `json:"agent"`
	Input   string     `json:"input"`
	Scene   string     `json:"scene"`
	Command string     `json:"command"`
	Check   CheckValue `json:"check"`
}

// resetOutput converts a reset item.
func resetOutput(it *ResetItem) *ResetOutput {
	if it == nil {
		return nil
	}
	input := ""
	if st, ok := resetPrompt(it.Agent); ok {
		input, _ = st.prompt.Text()
	}
	return &ResetOutput{Pane: Sanitize(it.Pane.String()), Agent: agentLabel(it.Agent), Input: input, Scene: it.Scene.String(), Command: Sanitize(it.Command.text()), Check: it.Check}
}

// RemovalOutput is a proposed removal: the workspace chief made, its
// label, the issue it was made for and that issue's task, how many panes
// closing it closes, and the checks as the round read them.
type RemovalOutput struct {
	Workspace string               `json:"workspace"`
	Label     string               `json:"label"`
	Issue     string               `json:"issue"`
	Task      string               `json:"task"`
	Panes     int                  `json:"panes"`
	Checks    []RemovalCheckOutput `json:"checks"`
}

// RemovalCheckOutput is one check before a removal: check is the spelling
// of what a check that does not pass found, and unreadable names what could
// not be read.
type RemovalCheckOutput struct {
	Check      string   `json:"check"`
	Passed     bool     `json:"passed"`
	Unreadable []string `json:"unreadable"`
}

// removalOutput converts a removal proposal. Lists are never nil.
func removalOutput(p *RemovalProposal) *RemovalOutput {
	if p == nil {
		return nil
	}
	return &RemovalOutput{Workspace: Sanitize(p.Workspace), Label: Sanitize(p.Label), Issue: p.Issue.String(), Task: p.Task.String(), Panes: p.Panes, Checks: checkOutputs(p.Checks)}
}

// checkOutputs converts removal checks; the list is never nil.
func checkOutputs(checks []CheckResult) []RemovalCheckOutput {
	out := []RemovalCheckOutput{}
	for _, c := range checks {
		out = append(out, RemovalCheckOutput{Check: c.Check.String(), Passed: c.Passed, Unreadable: sanitizeAll(c.Unreadable)})
	}
	return out
}

// questionKindName names a question shape for the output.
func questionKindName(k QuestionKind) string {
	switch k {
	case QuestionSingle:
		return "single_select"
	case QuestionMulti:
		return "multi_select"
	case QuestionTabs:
		return "tabs"
	case QuestionPermission:
		return "permission"
	default:
		return unknownName
	}
}

func sanitizeAll(texts []string) []string {
	out := make([]string, len(texts))
	for i, t := range texts {
		out[i] = Sanitize(t)
	}
	return out
}

func nextOutput(n *Next) *NextOutput {
	if n == nil {
		return nil
	}
	return &NextOutput{
		Command:  n.Text,
		Request:  requestNames[n.Kind],
		Sendable: n.Command != nil,
		Agent:    agentLabel(n.Agent),
		Model:    Sanitize(n.Model),
		Problem:  Sanitize(n.Problem),
	}
}

func questionOutput(q QuestionItem) QuestionOutput {
	out := QuestionOutput{
		Pane:      q.Pane,
		Agent:     agentLabel(q.Agent),
		Kind:      questionKindName(q.Question.Kind),
		Merge:     q.Question.Merge,
		Relayable: q.Check != "",
		Check:     q.Check,
		Text:      Sanitize(q.Question.Text),
		Options:   []OptionOutput{},
		Tabs:      sanitizeAll(q.Question.Tabs),
	}
	for _, o := range q.Question.Options {
		out.Options = append(out.Options, OptionOutput{Number: o.Number, Label: Sanitize(o.Label), Description: Sanitize(o.Description)})
	}
	return out
}

func prOutput(p *OpenPR) *PROutput {
	if p == nil {
		return nil
	}
	return &PROutput{Number: p.Number, Title: Sanitize(p.Title), URL: Sanitize(p.URL), Head: p.Head.String()}
}

// Output converts a snapshot into the JSON types. Lists are never nil, so
// the output holds [] and not null.
func (s Snapshot) Output() SnapshotOutput {
	out := SnapshotOutput{
		Protocol:   Protocol,
		StateDir:   s.StateDir,
		Rows:       []RowOutput{},
		Pending:    []PendingOutput{},
		NewNotices: []ItemID{},
		Problems:   sanitizeAll(s.Problems),
		Baseline:   s.Baseline,
		// The table and its notes were sanitized as they were made; a second
		// Sanitize would double every backslash of their escapes.
		Table:           append([]string{}, s.Table...),
		TableUnreadable: append([]string{}, s.TableUnreadable...),
	}
	for _, r := range s.Rows {
		row := RowOutput{
			Workspace:        r.Workspace,
			Label:            Sanitize(r.Label),
			Task:             r.Task,
			State:            r.State.String(),
			Urgency:          urgencyName(r.Urgency),
			Turn:             turnName(r.Turn),
			Position:         positionOutput(r.Position),
			Next:             nextOutput(r.Next),
			Takeover:         nextOutput(r.Takeover),
			Unreadable:       sanitizeAll(r.Unreadable),
			Questions:        []QuestionOutput{},
			PR:               prOutput(r.PR),
			Running:          runningOutput(r.Running),
			RunningUnknown:   runningUnknownName(r.RunningUnknown),
			Idle:             r.Idle,
			ProposesRemoval:  r.RemovalRow,
			StaffActive:      r.StaffActive,
			StaffPaneProcess: staffPaneProcessName(r.StaffPaneProcess),
		}
		if r.State == StateConflict {
			row.Conflict = &ConflictOutput{Phase: conflictPhaseName(r.Conflict), Reasons: sanitizeAll(r.ConflictReasons)}
		}
		if r.Stopped != nil {
			row.Stopped = &StopOutput{Reason: Sanitize(r.Stopped.Reason), Screen: Sanitize(r.Stopped.Screen), At: r.Stopped.At}
		}
		if r.StopUnreadable {
			if row.Stopped == nil {
				row.Stopped = &StopOutput{}
			}
			row.Stopped.Unreadable = true
		}
		for _, q := range r.Questions {
			row.Questions = append(row.Questions, questionOutput(q))
		}
		out.Rows = append(out.Rows, row)
	}
	for _, p := range s.Pending {
		item := PendingOutput{
			ID:              p.ID,
			Kind:            p.Kind.String(),
			Workspace:       p.Workspace,
			Label:           Sanitize(p.Label),
			PR:              prOutput(p.PR),
			Proposal:        nextOutput(p.Proposal),
			Reset:           resetOutput(p.Reset),
			Removal:         removalOutput(p.Removal),
			Conflict:        conflictItemOutput(p.Conflict),
			Reasons:         sanitizeAll(p.Reasons),
			ReviewSkippable: p.ReviewSkippable,
			FirstSeen:       p.FirstSeen,
			Number:          p.Number,
			New:             p.New,
		}
		if p.Question != nil {
			q := questionOutput(*p.Question)
			item.Question = &q
		}
		out.Pending = append(out.Pending, item)
		if p.New {
			out.NewNotices = append(out.NewNotices, p.ID)
		}
	}
	return out
}

// RunningOutput is the running command of a running row and, when the
// conditions of the model hold, the model of chief's send record (""
// otherwise). It never comes from a screen.
type RunningOutput struct {
	// Command is the command line, such as "/runplan 0093", or the name
	// alone, such as "/runpr", when it had no argument of the accepted form.
	Command string `json:"command"`
	// LaterInput is true when the human typed something after the command.
	LaterInput bool   `json:"later_input"`
	Model      string `json:"model"`
}

// StopOutput is a workspace's stop: why, what its pane showed, and when.
// Unreadable is true when the stop record could not be read; Reason,
// Screen, and At are then empty unless a stop was read before.
type StopOutput struct {
	Reason     string    `json:"reason"`
	Screen     string    `json:"screen"`
	At         time.Time `json:"at"`
	Unreadable bool      `json:"unreadable"`
}

// The names the output gives values of more than one type.
const (
	nameNeedsCheck      = "needs_check"
	nameNone            = "none"
	nameUnreadable      = "unreadable"
	namePathUnsupported = "unsupported_path"
	nameBusy            = "busy"
	nameStopped         = "stopped"
	nameChanged         = "changed"
	nameStaffActive     = "staff_active"
	nameStaffUnreadable = "staff_unreadable"
)

// runningOutput converts a running command for the output. The command line
// is built from the validated kind and argument only, so no text of a
// transcript or a send record reaches it.
func runningOutput(r *RunningShown) *RunningOutput {
	if r == nil {
		return nil
	}
	return &RunningOutput{Command: r.Command.Text(), LaterInput: r.Later, Model: Sanitize(r.Model)}
}

func positionOutput(p Position) PositionOutput {
	out := PositionOutput{Document: positionDocumentName(p.Document), Progress: progressName(p.Progress)}
	if p.Document == PositionDocPlanPR {
		out.PlanPR = p.PlanPR
	}
	return out
}

// urgencyName names an urgency for the output.
func urgencyName(u Urgency) string {
	switch u {
	case UrgencyNow:
		return "now"
	case UrgencyLater:
		return "later"
	case UrgencyWait:
		return "wait"
	default:
		return unknownName
	}
}

// turnName names a turn for the output.
func turnName(t Turn) string {
	switch t {
	case TurnHuman:
		return "human"
	case TurnAI:
		return "ai"
	case TurnNone:
		return nameNone
	default:
		return unknownName
	}
}

// positionDocumentName names the document of a position for the output.
func positionDocumentName(d PositionDocument) string {
	switch d {
	case PositionDocNeedsCheck:
		return nameNeedsCheck
	case PositionDocNoTask:
		return "no_task"
	case PositionDocRequirements:
		return "requirements"
	case PositionDocArchitecture:
		return "architecture"
	case PositionDocPlan:
		return "plan"
	case PositionDocPlanPR:
		return "plan_pr"
	case PositionDocNone:
		return nameNone
	default:
		return unknownName
	}
}

// progressName names the progress of a position for the output.
func progressName(p Progress) string {
	switch p {
	case ProgressNeedsCheck:
		return nameNeedsCheck
	case ProgressAwaitingCreation:
		return "awaiting_creation"
	case ProgressCreating:
		return "creating"
	case ProgressRunprRunning:
		return "runpr_running"
	case ProgressRunning:
		return "running"
	case ProgressMergeConfirmation:
		return "merge_confirmation"
	case ProgressQuestion:
		return "question"
	case ProgressAwaitingReview:
		return "awaiting_review"
	case ProgressTaskDone:
		return "task_done"
	case ProgressConflict:
		return nameConflict
	case ProgressConflictUnresolved:
		return "conflict_unresolved"
	case ProgressResolving:
		return "resolving"
	default:
		return unknownName
	}
}

// runningUnknownName names why no running command is decided for the
// output, "" for a decided command.
func runningUnknownName(u RunningUnknown) string {
	switch u {
	case RunningUnknownNone:
		return ""
	case RunningUnknownNoSession:
		return "no_session"
	case RunningUnknownUnsupportedPath:
		return namePathUnsupported
	case RunningUnknownUnreadable:
		return nameUnreadable
	case RunningUnknownOverCap:
		return "over_cap"
	case RunningUnknownPartialLine:
		return "partial_line"
	case RunningUnknownNotTaskCommand:
		return "not_task_command"
	case RunningUnknownNoSentCommand:
		return "no_sent_command"
	case RunningUnknownPanesDisagree:
		return "panes_disagree"
	case RunningUnknownStaffOnly:
		return "staff_pane_only"
	default:
		return unknownName
	}
}

// staffPaneProcessName names a StaffPaneStatus value for the output, "" when
// no staff-pane.json record exists.
func staffPaneProcessName(p StaffPaneStatus) string {
	switch p {
	case StaffPaneStatusNone:
		return ""
	case StaffPaneStatusMatch:
		return "match"
	case StaffPaneStatusMissing:
		return "missing"
	case StaffPaneStatusNoAgent:
		return "no_agent"
	case StaffPaneStatusChanged:
		return nameChanged
	case StaffPaneStatusUnreadable:
		return nameUnreadable
	default:
		return unknownName
	}
}

// ActionOutput is one send or reset.
type ActionOutput struct {
	Workspace string   `json:"workspace"`
	Pane      string   `json:"pane"`
	Input     string   `json:"input"`
	Command   string   `json:"command"`
	Agent     string   `json:"agent"`
	Model     string   `json:"model"`
	Outcome   string   `json:"outcome"`
	Reason    string   `json:"reason"`
	Step      string   `json:"step"`
	Detail    string   `json:"detail"`
	Left      string   `json:"left"`
	Panes     []string `json:"panes"`
	Status    string   `json:"status"`
	Screen    string   `json:"screen"`
}

// SendOutput is the output of `chief send`.
type SendOutput struct {
	Protocol int            `json:"protocol"`
	Actions  []ActionOutput `json:"actions"`
}

// CheckOutput is one CI job, its bucket as gh gave it.
type CheckOutput struct {
	Name     string `json:"name"`
	Workflow string `json:"workflow"`
	State    string `json:"state"`
	Bucket   string `json:"bucket"`
}

// ReviewOutput is one PR review's author and state.
type ReviewOutput struct {
	Author string `json:"author"`
	State  string `json:"state"`
}

// DetailOutput is the output of `chief detail`. An item that could not be
// read is null with its *_error set.
type DetailOutput struct {
	Protocol     int            `json:"protocol"`
	Problem      string         `json:"problem"`
	Workspace    string         `json:"workspace"`
	Label        string         `json:"label"`
	Task         string         `json:"task"`
	PR           *PROutput      `json:"pr"`
	Size         *SizeOutput    `json:"size"`
	Reviews      []ReviewOutput `json:"reviews"`
	ViewError    string         `json:"view_error"`
	Checks       []CheckOutput  `json:"checks"`
	ChecksError  string         `json:"checks_error"`
	ReportSource string         `json:"report_source"`
	Report       string         `json:"report"`
	ReportCut    bool           `json:"report_truncated"`
	// ReportInheritedFrom is the earlier head (40 digits) whose pane report
	// Report is, when a /mergemain merge commit took the head from it, and
	// empty when Report is of the PR's own head.
	ReportInheritedFrom string `json:"report_inherited_from"`
	// DescriptionReason is why no pane's report is shown, null when one is
	// or when a kept detail was used without the panes being read again.
	DescriptionReason *DescriptionReasonOutput `json:"description_reason"`
	RecordError       string                   `json:"record_error"`
	Skippable         bool                     `json:"review_skippable"`
	Runpr             *NextOutput              `json:"runpr"`
	// Fixpr is what was read for /fixpr: the PR's class, where its requirement
	// value came from, the unresolved threads, and the proposal.
	Fixpr *FixprOutput `json:"fixpr"`
}

// FixprOutput is what `chief detail` shows about /fixpr for a PR. Class is
// documents, high, standard+high-review, low, or other, and "" when no class
// is decided (UndecidedReason says why). Value is non-null only when the
// PR's line in a plan was bound to origin/main's next marker.
type FixprOutput struct {
	Class           string            `json:"class"`
	Value           *FixprValueOutput `json:"value"`
	OtherReason     string            `json:"other_reason"`
	UndecidedReason string            `json:"undecided_reason"`
	// UnresolvedThreads is null when the threads could not be read, and
	// ThreadsError says why.
	UnresolvedThreads *int                 `json:"unresolved_threads"`
	ThreadsError      string               `json:"threads_error"`
	Proposal          *FixprProposalOutput `json:"proposal"`
}

// FixprValueOutput is the implementation model requirement read from
// origin/main's copy of the plan. Kind is canonical, old, unreadable, or
// absent; Value is the value read (canonical or old), and Written is the text
// as written in the plan, sanitized (old and unreadable only).
type FixprValueOutput struct {
	Kind    string `json:"kind"`
	Value   string `json:"value"`
	Written string `json:"written"`
}

// FixprProposalOutput is the /fixpr proposal: the NextOutput elements with the
// item to choose and whether sending clears a conversation. Request is always
// "fixpr".
type FixprProposalOutput struct {
	Command          string `json:"command"`
	Request          string `json:"request"`
	Sendable         bool   `json:"sendable"`
	Agent            string `json:"agent"`
	Model            string `json:"model"`
	Problem          string `json:"problem"`
	ID               string `json:"id"`
	ConversationLost bool   `json:"conversation_lost"`
}

func fixprOutput(d *FixprDetail) *FixprOutput {
	if d == nil {
		return nil
	}
	r := d.Reading
	out := &FixprOutput{
		Class:           r.Class.String(),
		OtherReason:     otherName(r.Other),
		UndecidedReason: r.Undecided.String(),
		ThreadsError:    Sanitize(r.ThreadsErr),
	}
	if r.ThreadsErr == "" {
		n := r.Threads
		out.UnresolvedThreads = &n
	}
	if r.Plan != nil {
		kind, written := fixprValue(r.Plan.Value)
		v := &FixprValueOutput{Kind: kind}
		if value, ok := r.Plan.Value.Value(); ok {
			v.Value = value
		}
		if kind == fixprValueOld || kind == fixprValueUnreadable {
			v.Written = written
		}
		out.Value = v
	}
	p := d.Proposal
	out.Proposal = &FixprProposalOutput{
		Command:          p.Text,
		Request:          nameFixpr,
		Sendable:         p.Command != nil,
		Agent:            agentLabel(p.Agent),
		Model:            Sanitize(p.Model),
		Problem:          p.Problem(),
		ID:               string(p.ID),
		ConversationLost: p.ConversationLost,
	}
	return out
}

// DescriptionReasonOutput is why a PR detail shows no pane's report:
// no_claude_pane, no_candidate (no Claude Code pane's last report has a PR
// record naming the PR), or several_candidates, with what was found on each
// Claude Code pane.
type DescriptionReasonOutput struct {
	Reason string                  `json:"reason"`
	Panes  []DescriptionPaneOutput `json:"panes"`
}

// DescriptionPaneOutput is what a PR detail found on one Claude Code pane:
// unreadable, no_report, not_named, or candidate, with why it is unreadable
// or has no report and the transcript's path.
type DescriptionPaneOutput struct {
	Pane   string `json:"pane"`
	Result string `json:"result"`
	Detail string `json:"detail"`
}

// SizeOutput is a PR's size.
type SizeOutput struct {
	ChangedFiles int `json:"changed_files"`
	Additions    int `json:"additions"`
	Deletions    int `json:"deletions"`
	Commits      int `json:"commits"`
	// CommitsAtLeast is true when Commits is gh's cap: the PR has that many
	// or more, and CommitsNote says where the total is.
	CommitsAtLeast bool   `json:"commits_at_least"`
	CommitsNote    string `json:"commits_note"`
}

// ReleaseOutput is the output of `chief release`.
type ReleaseOutput struct {
	Protocol int    `json:"protocol"`
	Released bool   `json:"released"`
	Problem  string `json:"problem"`
}

// statusName names an agent status for the output.
func statusName(s AgentStatus) string {
	for name, v := range agentStatuses {
		if v == s {
			return name
		}
	}
	return unknownName
}

// Output converts a send's results into the JSON types.
func (o SendOutcome) Output() SendOutput {
	out := SendOutput{Protocol: Protocol, Actions: []ActionOutput{}}
	for _, a := range o.Actions {
		out.Actions = append(out.Actions, actionOutput(a))
	}
	return out
}

func actionOutput(a ActionResult) ActionOutput {
	status := ""
	if a.Status != AgentStatusUnknown {
		status = statusName(a.Status)
	}
	return ActionOutput{
		Workspace: Sanitize(a.Workspace),
		Pane:      Sanitize(a.Pane),
		Input:     a.Input.String(),
		Command:   Sanitize(a.Command),
		Agent:     agentLabel(a.Agent),
		Model:     Sanitize(a.Model),
		Outcome:   a.Outcome.String(),
		Reason:    reasonName(a),
		Step:      a.Step.String(),
		Detail:    Sanitize(a.Detail),
		Left:      Sanitize(a.Left),
		Panes:     sanitizeAll(a.Panes),
		Status:    status,
		Screen:    Sanitize(a.Screen),
	}
}

// reasonName is the reason of a result that did not send everything; a sent
// result has none.
func reasonName(a ActionResult) string {
	if a.Outcome == OutcomeSent {
		return ""
	}
	return a.Reason.String()
}

// Output converts a detail into the JSON types.
func (o DetailOutcome) Output() DetailOutput {
	out := DetailOutput{Protocol: Protocol, Problem: Sanitize(o.Problem), Reviews: []ReviewOutput{}, Checks: []CheckOutput{}}
	d := o.Detail
	if d == nil {
		return out
	}
	out.Workspace, out.Label, out.Task = Sanitize(d.Workspace), Sanitize(d.Label), d.Task
	out.PR = prOutput(&d.PR)
	if d.View != nil && out.PR != nil {
		// The view was read after the list, so a push in between makes its
		// head the PR's current one, the head the report was read for.
		out.PR.Head = d.View.HeadOID
	}
	out.ViewError, out.ChecksError, out.RecordError = Sanitize(d.ViewErr), Sanitize(d.ChecksErr), Sanitize(d.RecordErr)
	if d.View != nil {
		out.Size = &SizeOutput{ChangedFiles: d.View.ChangedFiles, Additions: d.View.Additions, Deletions: d.View.Deletions, Commits: d.View.Commits}
		if d.View.CommitsCapped {
			out.Size.CommitsAtLeast = true
			out.Size.CommitsNote = fmt.Sprintf("gh returns at most %d commits, so the PR has %d or more; the total is on the PR's page on GitHub (gh pr view %d --web)", ghCommitsCap, ghCommitsCap, d.PR.Number)
		}
		for _, r := range d.View.Reviews {
			out.Reviews = append(out.Reviews, ReviewOutput{Author: Sanitize(r.Author), State: Sanitize(r.State)})
		}
	}
	if d.ChecksErr != "" {
		out.Checks = nil
	}
	for _, c := range d.Checks {
		out.Checks = append(out.Checks, CheckOutput{Name: Sanitize(c.Name), Workflow: Sanitize(c.Workflow), State: Sanitize(c.State), Bucket: Sanitize(c.Bucket)})
	}
	if d.ViewErr != "" {
		out.Reviews = nil
	}
	out.ReportSource, out.Report, out.ReportCut = d.Report.String(), Sanitize(d.ReportText), d.ReportTruncated
	out.ReportInheritedFrom = d.ReportInheritedFrom.String()
	if d.DescriptionReason != DescriptionReasonNone {
		reason := &DescriptionReasonOutput{Reason: d.DescriptionReason.String(), Panes: []DescriptionPaneOutput{}}
		for _, p := range d.ReportPanes {
			reason.Panes = append(reason.Panes, DescriptionPaneOutput{Pane: Sanitize(p.Pane), Result: p.Kind.String(), Detail: Sanitize(p.Detail)})
		}
		out.DescriptionReason = reason
	}
	out.Skippable = d.ReviewSkippable
	out.Runpr = nextOutput(d.Runpr)
	out.Fixpr = fixprOutput(d.Fixpr)
	return out
}

// Output converts a release into the JSON type.
func (o ReleaseOutcome) Output() ReleaseOutput {
	return ReleaseOutput{Protocol: Protocol, Released: o.Released, Problem: Sanitize(o.Problem)}
}

// TickOutput is the output of `chief tick`: the snapshot's members, the
// merged PRs an automatic send was considered for, and the conflict rows an
// automatic /mergemain send was considered for.
type TickOutput struct {
	SnapshotOutput
	AutoSends     []AutoSendOutput     `json:"auto_sends"`
	ConflictSends []ConflictSendOutput `json:"conflict_sends"`
}

// ConflictSendOutput is one conflict row an automatic /mergemain send was
// considered for: workspace, label, PR, head, the conditions that did not
// hold, and the send action when one was attempted.
type ConflictSendOutput struct {
	Workspace string        `json:"workspace"`
	Label     string        `json:"label"`
	PR        int           `json:"pr"`
	Head      string        `json:"head"`
	Reasons   []string      `json:"reasons"`
	Action    *ActionOutput `json:"action"`
}

// AutoSendOutput is one merged PR an automatic send was considered for. An
// empty Reasons with a sent command action is an automatic send.
type AutoSendOutput struct {
	Workspace string         `json:"workspace"`
	Label     string         `json:"label"`
	PR        int            `json:"pr"`
	Task      string         `json:"task"`
	Proposal  *NextOutput    `json:"proposal"`
	Reasons   []string       `json:"reasons"`
	Actions   []ActionOutput `json:"actions"`
	// ReportChecks are the Claude Code panes the NEXT check let pass, read
	// again under the workspace's exclusion, each with what it found.
	ReportChecks []ReportCheckOutput `json:"report_checks"`
}

// ReportCheckOutput is what the NEXT check found on one Claude Code pane:
// agreed (its last report's NEXT names the command), no_report (with why,
// and the transcript's path), or no_next (no line names NEXT).
type ReportCheckOutput struct {
	Pane   string `json:"pane"`
	Result string `json:"result"`
	Detail string `json:"detail"`
}

// Output converts a tick into the JSON types. Lists are never nil.
func (o TickOutcome) Output() TickOutput {
	out := TickOutput{SnapshotOutput: o.Snapshot.Output(), AutoSends: []AutoSendOutput{}, ConflictSends: []ConflictSendOutput{}}
	for _, r := range o.AutoSends {
		a := AutoSendOutput{Workspace: Sanitize(r.Workspace), Label: Sanitize(r.Label), PR: r.PR, Task: Sanitize(r.Task), Proposal: nextOutput(r.Proposal), Reasons: sanitizeAll(r.Reasons), Actions: []ActionOutput{}, ReportChecks: []ReportCheckOutput{}}
		for _, act := range r.Actions {
			a.Actions = append(a.Actions, actionOutput(act))
		}
		for _, c := range r.ReportChecks {
			a.ReportChecks = append(a.ReportChecks, ReportCheckOutput{Pane: Sanitize(c.Pane), Result: c.Kind.String(), Detail: Sanitize(c.Detail)})
		}
		out.AutoSends = append(out.AutoSends, a)
	}
	for _, r := range o.ConflictSends {
		c := ConflictSendOutput{Workspace: Sanitize(r.Workspace), Label: Sanitize(r.Label), PR: r.PR, Head: r.Head.String(), Reasons: sanitizeAll(r.Reasons)}
		if r.Action != nil {
			act := actionOutput(*r.Action)
			c.Action = &act
		}
		out.ConflictSends = append(out.ConflictSends, c)
	}
	return out
}

// WaitOutput is the output of `chief wait` when something changed.
type WaitOutput struct {
	Protocol int          `json:"protocol"`
	Outcome  string       `json:"outcome"`
	Baseline WaitBaseline `json:"baseline"`
}

// Output converts a wait into the JSON type.
func (o WaitOutcome) Output() WaitOutput {
	return WaitOutput{Protocol: Protocol, Outcome: "changed", Baseline: o.Baseline}
}

// MadeOutput is one thing a creation made; label is a workspace's label
// and empty for every other kind.
type MadeOutput struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Label string `json:"label"`
}

// madeOutputs converts what was made or left; the list is never nil.
func madeOutputs(made []Made) []MadeOutput {
	out := []MadeOutput{}
	for _, m := range made {
		out = append(out, MadeOutput{Kind: m.Kind.String(), ID: Sanitize(m.ID), Label: Sanitize(m.Label)})
	}
	return out
}

// CreateOutput is the output of `chief create`. result is refused
// (create_refusal set), stopped (stage and made set), or made (made set, with mkreq the
// result of the /mkreq send).
type CreateOutput struct {
	Protocol int    `json:"protocol"`
	Result   string `json:"result"`
	Issue    string `json:"issue"`
	Title    string `json:"title"`
	TitleCut bool   `json:"title_truncated"`
	Refusal  string `json:"create_refusal"`
	// Existing names what is already at the path.
	Existing  []string      `json:"existing"`
	Made      []MadeOutput  `json:"made"`
	Stage     string        `json:"stage"`
	Failure   string        `json:"failure"`
	Workspace string        `json:"workspace"`
	Label     string        `json:"label"`
	Mkreq     *ActionOutput `json:"mkreq"`
}

// notReadyReason is the reason of a /mkreq not sent because Claude Code did
// not take input after its start. Only `chief create` gives it.
const notReadyReason = "agent_not_ready"

// Output converts a creation into the JSON type. Lists are never nil; mkreq
// is null unless every stage passed.
func (o CreateOutcome) Output() CreateOutput {
	out := CreateOutput{
		Protocol: Protocol, Result: o.Result.String(), Issue: o.Issue.String(),
		// The title is already made visible and cut (Issue.Title).
		Title: o.Title, TitleCut: o.TitleCut, Refusal: o.Refusal.String(),
		Existing: sanitizeAll(o.Existing), Made: madeOutputs(o.Made), Stage: o.Stage.String(), Failure: Sanitize(o.Failure),
		Workspace: Sanitize(o.Workspace), Label: Sanitize(o.Label),
	}
	switch {
	case o.NotReady != nil:
		command := ""
		if cmd, err := paneinput.NewMkreq(o.Issue); err == nil {
			command, _ = cmd.Text()
		}
		out.Mkreq = &ActionOutput{
			Workspace: Sanitize(o.Workspace), Pane: Sanitize(o.NotReady.Pane.String()), Input: InputCommand.String(),
			Command: command, Agent: agentLabel(paneinput.AgentClaudeCode),
			Outcome: OutcomeNotSent.String(), Reason: notReadyReason, Status: statusName(o.NotReady.Status),
			Detail: Sanitize(o.NotReady.Code + ": " + o.NotReady.Message), Panes: []string{},
		}
	case o.Mkreq != nil:
		a := actionOutput(*o.Mkreq)
		out.Mkreq = &a
	}
	return out
}

// TargetOutput is a workspace /mkreq can go to.
type TargetOutput struct {
	Workspace string `json:"workspace"`
	Label     string `json:"label"`
}

// TargetsOutput is the output of `chief targets`: title is the issue's
// title when GitHub answered with an issue; refusal is issue_form for a
// number of another form, or a creation's refusal of an issue that is not
// open or has the draft label; and workspaces the task workspaces whose row
// offers /mkreq.
type TargetsOutput struct {
	Protocol   int            `json:"protocol"`
	Issue      string         `json:"issue"`
	Title      string         `json:"title"`
	TitleCut   bool           `json:"title_truncated"`
	Refusal    string         `json:"refusal"`
	Failure    string         `json:"failure"`
	Workspaces []TargetOutput `json:"workspaces"`
}

// Output converts the targets into the JSON type. Lists are never nil.
func (o TargetsOutcome) Output() TargetsOutput {
	// The title is already made visible and cut (Issue.Title).
	out := TargetsOutput{Protocol: Protocol, Issue: o.Issue.String(), Title: o.Title, TitleCut: o.TitleCut, Refusal: o.Refusal.String(), Failure: Sanitize(o.Failure), Workspaces: []TargetOutput{}}
	for _, w := range o.Workspaces {
		out.Workspaces = append(out.Workspaces, TargetOutput{Workspace: Sanitize(w.Workspace), Label: Sanitize(w.Label)})
	}
	return out
}

// RemoveOutput is the output of `chief remove`. result is refused
// (remove_refusal set, with checks when they ran), stopped (stage and left
// set), or removed.
type RemoveOutput struct {
	Protocol  int                  `json:"protocol"`
	Result    string               `json:"result"`
	Workspace string               `json:"workspace"`
	Label     string               `json:"label"`
	Refusal   string               `json:"remove_refusal"`
	Checks    []RemovalCheckOutput `json:"checks"`
	Stage     string               `json:"stage"`
	Left      []MadeOutput         `json:"left"`
	Failure   string               `json:"failure"`
}

// Output converts a removal into the JSON type. Lists are never nil.
func (o RemoveOutcome) Output() RemoveOutput {
	out := RemoveOutput{
		Protocol: Protocol, Result: o.Result.String(), Workspace: Sanitize(o.Workspace), Label: Sanitize(o.Label),
		Refusal: o.Refusal.String(), Checks: checkOutputs(o.Checks), Stage: o.Stage.String(), Left: madeOutputs(o.Left), Failure: Sanitize(o.Failure),
	}
	return out
}

// StaffStartOutput is the output of `chief staff-start`. It holds fixed
// names, numbers, and the routing table's staff pattern only: never a
// worker's text or a PR's title or description.
type StaffStartOutput struct {
	Protocol int `json:"protocol"`
	// Outcome is "started" or "not_started".
	Outcome  string                    `json:"outcome"`
	PR       int                       `json:"pr"`
	Failures []StaffStartFailureOutput `json:"failures"`
	// StaffModelPattern is the staff row's model ID pattern of the routing
	// table, "" when the table was not read.
	StaffModelPattern string `json:"staff_model_pattern"`
}

// StaffStartFailureOutput is one start condition that did not hold: its
// number in the requirements' list (0 for a check outside it) and its
// reason's name.
type StaffStartFailureOutput struct {
	Condition int    `json:"condition"`
	Reason    string `json:"reason"`
}

// Output converts a staff-start outcome into the JSON type.
func (o StaffStartOutcome) Output() StaffStartOutput {
	out := StaffStartOutput{Protocol: Protocol, Outcome: "not_started", PR: o.PR, Failures: []StaffStartFailureOutput{}, StaffModelPattern: o.StaffModelPattern}
	if o.Started {
		out.Outcome = "started"
	}
	for _, f := range o.Failures {
		out.Failures = append(out.Failures, StaffStartFailureOutput(f))
	}
	return out
}

// StaffNextOutput is the output of `chief staff-next`. Every string is a
// fixed name, an ID, or a value of the routing table: never a worker's
// text or a PR's title, description, or review text.
type StaffNextOutput struct {
	Protocol int `json:"protocol"`
	// Kind is assigned, waiting_human, ended, or stopped.
	Kind string `json:"kind"`
	// Step, Pane, Agent, Model, Effort, and Assignment describe the
	// assignment sent or waited on ("" and 0 when there is none).
	Step       string `json:"step"`
	Pane       string `json:"pane"`
	Agent      string `json:"agent"`
	Model      string `json:"model"`
	Effort     string `json:"effort"`
	Assignment int    `json:"assignment"`
	// Outcome is the ended assignment's result, null when none was read.
	Outcome *string `json:"outcome"`
	// PRState, Head, and Threads are the PR as last read.
	PRState string `json:"pr_state"`
	Head    string `json:"head"`
	Threads *int   `json:"threads"`
	// Stop and Detail say why a stopped call stopped ("" otherwise).
	Stop   string `json:"stop"`
	Detail string `json:"detail"`
	// WaitingPanes are the panes stopped on a question.
	WaitingPanes []string `json:"waiting_panes"`
	// Released reports whether the call removed staff-active.
	Released bool `json:"released"`
}

// Output converts a staff-next outcome into the JSON type.
func (o StaffNextOutcome) Output() StaffNextOutput {
	out := StaffNextOutput{
		Protocol: Protocol, Kind: o.Kind.Name(), Step: o.Step.Name(), Pane: o.Pane, Agent: agentLabel(o.Agent),
		Model: o.Model, Effort: o.Effort, Assignment: o.Assignment, PRState: o.PRState, Head: o.Head,
		Threads: o.Threads, Detail: o.Detail, WaitingPanes: []string{}, Released: o.Released,
	}
	if o.Outcome != AssignmentOutcomeUnreadable {
		name := o.Outcome.Name()
		out.Outcome = &name
	}
	if o.Kind == StaffNextStopped {
		out.Stop = o.Stop.Name()
	}
	out.WaitingPanes = append(out.WaitingPanes, o.WaitingPanes...)
	return out
}

// StaffReleaseOutput is the output of `chief staff-release`.
type StaffReleaseOutput struct {
	Protocol int  `json:"protocol"`
	Released bool `json:"released"`
	// Reason names why it did not release ("" when it did).
	Reason string `json:"reason"`
	// Panes are the agents that did not wait for input.
	Panes []string `json:"panes"`
}

// Output converts a staff-release outcome into the JSON type.
func (o StaffReleaseOutcome) Output() StaffReleaseOutput {
	out := StaffReleaseOutput{Protocol: Protocol, Released: o.Released, Reason: o.Reason, Panes: []string{}}
	out.Panes = append(out.Panes, o.Panes...)
	return out
}
