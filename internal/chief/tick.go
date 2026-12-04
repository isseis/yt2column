package chief

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// TickOutcome is what `chief tick` did: the snapshot of the round, read
// before any send, the merged PRs an automatic send was considered for, and
// the conflict rows an automatic /mergemain send was considered for.
type TickOutcome struct {
	Snapshot      Snapshot
	AutoSends     []AutoSendResult
	ConflictSends []ConflictSendResult
}

// Tick is one round of chief's wait (the design, 3.1.1 and 3.7): it records
// the round, records an observation of every open PR of a task workspace,
// writes the session's history of each worktree, makes the rows from it,
// and considers each PR the previous round of this session saw open for an
// automatic send. The round is recorded with the time its
// reading began, so a send made by hand while the reading runs counts as made
// since this round. Contract: only a PR the previous round saw open, when
// that round is less than observeWindow before this one, can be sent
// automatically; a round that cannot be recorded, or a previous round that
// cannot be read, makes no observation and sends nothing; a round that
// cannot take the creation exclusion sends nothing and carries every PR it
// would have sent; every merged PR that is not sent is shown as a proposal
// with the conditions that did not hold; a round that cannot be recorded
// writes no history, and the rows go by the history already written.
func Tick(ctx context.Context, deps Deps, owner Owner) (TickOutcome, error) {
	// The round's time is taken before the reading it covers starts, so a
	// command the human sends by hand while the workspaces are read counts as
	// sent since this round, and the round that sends next sees it.
	at := deps.Now()
	view, err := readFacts(ctx, deps)
	if err != nil {
		// No round is recorded: a round that read nothing would become the
		// next tick's previous round and drop every observation before it.
		return TickOutcome{}, err
	}
	// The table sources are read before the round is recorded, so both
	// snapshots below lay out the same table.
	src := readTableSources(ctx, deps, view)
	start, roundErr := deps.Store.BeginRound(owner.Session, at)
	if roundErr != nil {
		view.problems = append(view.problems, "the round cannot be recorded, so nothing is observed or sent automatically: "+roundErr.Error())
		// Nothing is written; the rows go by the history written so far.
		buildRows(ctx, deps, &view, deps.Store.readTraces(owner.Session), nil)
		return TickOutcome{Snapshot: finishSnapshot(deps, owner, view, src, nil)}, nil
	}
	if start.PruneErr != nil {
		view.problems = append(view.problems, "a record of an older round cannot be removed: "+start.PruneErr.Error())
	}
	open := recordObservations(deps, &view, owner, start.Cur.ID)
	var prev []Observation
	var prevAt time.Time
	if start.Prev != nil && start.Cur.At.Sub(start.Prev.At) < observeWindow {
		prevAt = start.Prev.At
		var errs []error
		prev, errs = deps.Store.Observations(owner.Session, start.Prev.ID)
		for _, err := range errs {
			view.problems = append(view.problems, "an observation of the previous round cannot be read: "+err.Error())
		}
	}
	// The history is written before the rows are made, so the round that
	// reads a merge already shows the task it identifies; the creation
	// exclusion is not needed for it.
	unread, problems := writeHistory(ctx, deps, &view, owner, start.Cur.ID)
	view.problems = append(view.problems, problems...)
	buildRows(ctx, deps, &view, deps.Store.readTraces(owner.Session), unread)
	// The creation exclusion is held from before the first automatic send
	// until the last one ends, so `create` never starts between a send's
	// check and its input.
	creation, lockErr := deps.Store.LockCreation()
	if lockErr != nil {
		view.problems = append(view.problems, "the creation exclusion cannot be taken, so nothing is sent automatically this round: "+lockErr.Error())
	}
	a := &autoSender{deps: deps, view: &view, owner: owner, round: start.Cur, prevAt: prevAt, herdr: NewHerdr(deps.Cmds), git: NewGitReader(deps.Cmds), tasks: NewTasks(deps.Cmds), noSend: lockErr}
	results := a.run(ctx, prev, open)
	autoSent := map[string]struct{}{}
	for _, r := range results {
		if slices.ContainsFunc(r.Actions, typedInput) {
			autoSent[r.Workspace] = struct{}{}
		}
	}
	cs := &conflictSender{a: a, autoSent: autoSent}
	conflictResults := cs.run(ctx)
	if creation != nil {
		if err := creation.Close(); err != nil {
			view.problems = append(view.problems, "the creation exclusion cannot be released: "+err.Error())
		}
	}
	extra := applyAutoSends(&view, deps.Store, results)
	applyConflictSends(&view, deps.Store, conflictResults)
	return TickOutcome{Snapshot: finishSnapshot(deps, owner, view, src, extra), AutoSends: results, ConflictSends: conflictResults}, nil
}

// recordObservations records an observation of every open PR of a feature
// branch of a task workspace for the round, and returns those PRs. Contract:
// it reads the facts the round read, never the rows, so it observes what it
// did before the rows were made later in the round; a worktree on main is
// not observed, whatever its history.
func recordObservations(deps Deps, view *roundView, owner Owner, round string) map[observedPR]struct{} {
	open := map[observedPR]struct{}{}
	for _, f := range view.facts {
		if f.PR == nil || f.Task.IsZero() || f.Head != headBranch {
			continue
		}
		open[observedPR{f.Workspace, f.PR.Number}] = struct{}{}
		obs := Observation{Session: owner.Session, Round: round, PR: f.PR.Number, Worktree: f.Workspace, Task: f.Task.String(), Branch: f.Branch}
		if err := deps.Store.RecordObservation(obs); err != nil {
			view.problems = append(view.problems, "the observation of #"+strconv.Itoa(f.PR.Number)+" cannot be recorded: "+err.Error())
		}
	}
	return open
}

// applyAutoSends updates the rows of the workspaces an automatic send went
// to, read before it, and returns the proposals of the PRs not sent. A row
// sent to is running the proposal's command with the model sent; a row
// whose send failed after an input needs a check. No row an automatic send
// concerns stays idle. Contract: the running command is made from the
// proposal's declared command, never from the text sent or from a
// transcript; the stop of every workspace an input was typed into is read
// again from store, so a stop the send made shows in this round, and a stop
// that cannot be read again marks the row StopUnreadable and is named in
// the round's problems.
func applyAutoSends(view *roundView, store Store, results []AutoSendResult) []PendingItem {
	var extra []PendingItem
	for _, r := range results {
		var sent *ActionResult
		if len(r.Actions) > 0 && r.Actions[0].Input == InputCommand {
			sent = &r.Actions[0]
		}
		i := slices.IndexFunc(view.rows, func(row Row) bool { return row.Workspace == r.Workspace })
		var row *Row
		if i >= 0 {
			row = &view.rows[i]
			// An automatic send or its proposal is something to look at, so
			// the workspace is no longer idle.
			row.Idle = false
		}
		switch {
		case sent != nil && sent.Outcome == OutcomeSent && row != nil:
			row.State, row.Next, row.Takeover, row.Unreadable = StateRunning, nil, nil, nil
			// A pane the send typed into has no skipped reset left.
			row.Resets = slices.DeleteFunc(row.Resets, func(it ResetItem) bool {
				return slices.ContainsFunc(r.Actions, func(a ActionResult) bool {
					return a.Pane == it.Pane.String() && (a.Outcome == OutcomeSent || a.Outcome == OutcomeSentThenFailed)
				})
			})
			row.Running, row.RunningUnknown = sentRunning(r.Proposal, sent.Model)
		case sent != nil && sent.Outcome == OutcomeSentThenFailed && row != nil:
			row.State, row.Next, row.Takeover = StateNeedsCheck, nil, nil
			row.Unreadable = []string{"the automatic send failed after an input, so the workspace is stopped until release"}
		case r.Proposal != nil:
			applyMidTickStaffBlock(row, sent)
			if !suppressesAutoSendFallback(row, sent) {
				extra = append(extra, PendingItem{ID: proposalID(r.Workspace, r.Proposal), Kind: PendingProposal, Workspace: r.Workspace, Label: r.Label, Proposal: r.Proposal, Reasons: r.Reasons})
			}
		default:
			applyMidTickStaffBlock(row, sent)
		}
		if row != nil && slices.ContainsFunc(r.Actions, typedInput) {
			if err := rereadStop(view, i, store); err != nil {
				view.problems = append(view.problems, "the stop of "+r.Workspace+" cannot be read again after the automatic send: "+err.Error())
			}
		}
	}
	return extra
}

// suppressesAutoSendFallback reports whether an unsent automatic-send proposal
// must not be added to Pending because staff is active or its records could
// not be read.
func suppressesAutoSendFallback(row *Row, sent *ActionResult) bool {
	if sent != nil && (sent.Reason == NotSentStaffActive || sent.Reason == NotSentStaffUnreadable) {
		return true
	}
	return row != nil && row.suppressesSendItems()
}

// applyMidTickStaffBlock updates row when an automatic send was blocked by
// staff records that appeared or became unreadable after buildRows.
func applyMidTickStaffBlock(row *Row, action *ActionResult) {
	if row == nil || action == nil || action.Outcome != OutcomeNotSent {
		return
	}
	switch action.Reason {
	case NotSentStaffActive:
		row.StaffActive = true
		row.Idle = false
		for i := range row.Questions {
			row.Questions[i].Check = ""
		}
	case NotSentStaffUnreadable:
		if row.StaffUnreadable || row.StaffPaneProcess == StaffPaneStatusChanged || row.StaffPaneProcess == StaffPaneStatusUnreadable {
			return
		}
		row.StaffUnreadable = true
		markRowNeedsCheck(row, action.Detail)
	}
}

// applyConflictSends updates the rows of the workspaces an automatic
// /mergemain send considered: a sent row becomes running /mergemain with the
// sent model, a row whose send failed after an input needs a check and
// rereads its stop, and a row not sent records the unmet condition reasons.
func applyConflictSends(view *roundView, store Store, results []ConflictSendResult) {
	for _, r := range results {
		i := r.rowIndex
		if i < 0 || i >= len(view.rows) || view.rows[i].Workspace != r.Workspace {
			i = slices.IndexFunc(view.rows, func(row Row) bool { return row.Workspace == r.Workspace })
		}
		if i < 0 {
			continue
		}
		row := &view.rows[i]
		switch {
		case r.Action != nil && r.Action.Outcome == OutcomeSent:
			row.Idle = false
			row.State, row.Conflict, row.ConflictReasons, row.Next, row.Takeover, row.Unreadable = StateRunning, ConflictRecordsUnreadable, nil, nil, nil, nil
			row.Resets = slices.DeleteFunc(row.Resets, func(it ResetItem) bool {
				return it.Pane.String() == r.Action.Pane
			})
			row.Running, row.RunningUnknown = sentMergemainRunning(r.PR, r.Action.Model)
		case r.Action != nil && r.Action.Outcome == OutcomeSentThenFailed:
			row.Idle = false
			row.State, row.ConflictReasons, row.Next, row.Takeover = StateNeedsCheck, nil, nil, nil
			row.Unreadable = []string{"the conflict resolution send failed after an input, so the workspace is stopped until release"}
		default:
			applyMidTickStaffBlock(row, r.Action)
			row.ConflictReasons = slices.Clone(r.Reasons)
			if r.Action != nil {
				staleOffer(row, r.Reasons)
			}
			if r.Action != nil && r.Action.Outcome == OutcomeNotSent && row.PR != nil && i < len(view.found) {
				if records, ok, err := store.existingRecords(view.found[i].Tree); err != nil {
					row.Conflict = ConflictRecordsUnreadable
				} else if ok {
					row.Conflict = conflictPhaseOf(records, *row.PR)
				}
			}
		}
		if r.Action != nil {
			if err := rereadStop(view, i, store); err != nil {
				view.problems = append(view.problems, "the stop of "+r.Workspace+" cannot be read again after the conflict send: "+err.Error())
			}
		}
	}
}

// staleOffer replaces the offer of a row an automatic send attempt touched:
// the attempt may have made a record or a stop since the offer was read, so
// the offer no longer holds. The human sees why the attempt did not send, and
// a send the human chooses re-checks everything anyway.
func staleOffer(row *Row, reasons []string) {
	if row.Offer == nil {
		return
	}
	why := slices.Clone(reasons)
	if len(why) == 0 {
		why = []string{conflictReasonSentSince}
	}
	row.Offer = &ConflictOffer{Reasons: why, ConversationLost: row.Offer.ConversationLost}
}

// sentMergemainRunning is the running command of a row an automatic
// /mergemain send started, with the model sent.
func sentMergemainRunning(pr int, model string) (*RunningShown, RunningUnknown) {
	cmd, dropped, err := newRunningCommand(paneinput.CommandMergemain, strconv.Itoa(pr))
	if err != nil || dropped {
		return nil, RunningUnknownNoSentCommand
	}
	return &RunningShown{Command: cmd, Model: model}, RunningUnknownNone
}

// sentRunning is the running command of a row an automatic send sent the
// proposal's command to, with the model sent; nil when the proposal names no
// command chief can show.
func sentRunning(proposal *Next, model string) (*RunningShown, RunningUnknown) {
	if proposal == nil || proposal.Command == nil {
		return nil, RunningUnknownNoSentCommand
	}
	kind, arg, err := proposal.Command.Parts()
	if err != nil {
		return nil, RunningUnknownNoSentCommand
	}
	cmd, dropped, err := newRunningCommand(kind, arg)
	if err != nil || dropped {
		return nil, RunningUnknownNoSentCommand
	}
	return &RunningShown{Command: cmd, Model: model}, RunningUnknownNone
}

// typedInput reports whether an action may have typed an input into its
// pane: every outcome but the two that typed nothing.
func typedInput(a ActionResult) bool {
	return a.Outcome != OutcomeNotSent && a.Outcome != OutcomeRecordedNotSent
}

// errNoRoundWorktree reports a row whose worktree the round did not find.
var errNoRoundWorktree = errors.New("the round has no worktree for the row")

// rereadStop reads the stop of the workspace of the round's row i again.
// A workspace the round did not find, or whose stop cannot be read, is
// StopUnreadable.
func rereadStop(view *roundView, i int, store Store) error {
	row := &view.rows[i]
	if i >= len(view.found) || view.found[i].Worktree != row.Workspace {
		row.StopUnreadable = true
		return errNoRoundWorktree
	}
	records, ok, err := store.existingRecords(view.found[i].Tree)
	if err != nil {
		row.StopUnreadable = true
		return err
	}
	if !ok {
		return nil
	}
	stop, err := records.Stopped()
	if err != nil {
		row.StopUnreadable = true
		return err
	}
	if stop != nil {
		row.Stopped = stop
	}
	return nil
}
