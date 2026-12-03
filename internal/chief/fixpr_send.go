package chief

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/fixprroute"
	"github.com/isseis/yt2column/internal/planmarker"
)

// fixprSend is the send of /fixpr the human chose for a workspace: the
// workspace as Send read it under the exclusion.
type fixprSend struct {
	deps   Deps
	loc    located
	herdr  Herdr
	git    GitReader
	tasks  Tasks
	held   *HeldWorkspace
	facts  workspaceFacts
	row    Row
	old    planmarker.OldValues
	oldErr error
	item   ItemID
	base   ActionResult
}

// send sends /fixpr <PR> when the proposal rebuilt under the exclusion is the
// item the human chose and every condition of the proposal holds. Contract:
// it checks again, in this order, what the proposal read: that the row is the
// open PR awaiting review, the PR's view, origin/main (fetched) and the class
// and route read from one commit, the definitions and the worktree, the
// unresolved threads, and the panes and the stop; the item ID of the rebuilt
// proposal must be the chosen one, so a new head, class, route, pane, or
// conversation loss sends nothing; the command is built from the PR number of
// the row and the class's route alone; the pane's report is kept before the
// first input, and a failure to keep it does not stop the send; the send
// record carries the basis of the class.
func (m fixprSend) send(ctx context.Context) ActionResult {
	row := m.row
	if row.State != StateAwaitingReview || row.PR == nil {
		return notSent(m.base, NotSentNotOffered, "the workspace's PR is not awaiting review")
	}
	pr := *row.PR
	out, err := m.deps.Cmds.gh(ctx, m.loc.ws.Worktree, "pr", "view", strconv.Itoa(pr.Number), "--json", prViewFields)
	var view *prView
	if err == nil {
		v, perr := parsePRView(out)
		switch {
		case perr != nil || v.Number != pr.Number || v.URL != pr.URL:
			// An unreadable view decides no class; the send then reports it.
		case v.State != ghOpen:
			return notSent(m.base, NotSentConditions, "a condition of the chosen /fixpr does not hold: "+fixprReasonPRNotOpen)
		default:
			view = &v
		}
	}
	reading := readFixpr(ctx, m.deps, m.git, m.tasks, m.loc.chiefTree.String(), m.loc.ws, pr, view)
	// The agents and the git state are read after the fetch, which can take
	// long, so a pane that started working meanwhile is seen.
	ws := m.loc.ws
	agents, err := m.herdr.Agents(ctx)
	if err != nil {
		return notSent(m.base, NotSentUnreadable, "herdr agent list failed: "+err.Error())
	}
	ws.Agents = slices.DeleteFunc(agents, func(a Agent) bool { return a.Workspace != ws.ID })
	fresh := readWorkspace(ctx, m.herdr, m.git, m.tasks, ws)
	fresh.Routing = m.facts.Routing
	freshRow := classifyWorkspace(ctx, m.git, m.tasks, fresh, m.old, m.oldErr)
	// The list read just now names the PR's head and base on GitHub. A PR
	// pushed to, or retargeted, since the view is not the one the proposal
	// was built for.
	if prMovedSince(reading, freshRow) {
		return notSent(m.base, NotSentConditions, "a condition of the chosen /fixpr does not hold: "+fixprReasonPRChanged)
	}
	// The worktree and its HEAD are read once more, after everything slow, so
	// a change made while the threads and the panes were read stops the send.
	reading.workTreeClean = reading.workTreeClean && m.localStateUnchanged(ctx, reading, ws.Worktree)
	stop, stopErr := m.held.Stopped()
	panes := readFixprPanes(ctx, m.deps, ws, reading, freshRow, stopErr != nil || stop != nil)
	proposal := reading.propose(panes)
	base := m.base
	base.Command = proposal.Text
	base.Agent, base.Model = proposal.Agent, proposal.Model
	if proposal.ID != m.item {
		why := "the workspace no longer offers the chosen item"
		if reading.Undecided != fixprroute.UndecidedNone {
			why += " (no class decided: " + reading.Undecided.String() + ")"
		}
		return notSent(base, NotSentNotOffered, why)
	}
	if proposal.Command == nil {
		return notSent(base, NotSentConditions, "a condition of the chosen /fixpr does not hold: "+strings.Join(proposal.Reasons, ", "))
	}
	if _, err := fixprguard.ParsePRNumber(strconv.Itoa(pr.Number)); err != nil {
		return notSent(base, NotSentNotOffered, err.Error())
	}
	if reading.route.Agent() == paneinput.AgentClaudeCode {
		_ = keepPaneReport(m.deps, ws, pr)
	}
	writer, err := NewPaneWriter(m.deps.Cmds, m.loc.chiefPane, m.loc.chief.Workspace)
	if err != nil {
		return notSent(base, NotSentUnreadable, err.Error())
	}
	basis := reading.basis()
	sc := sendContext{deps: m.deps, herdr: m.herdr, writer: writer, held: m.held, ws: ws, fixpr: &basis}
	// The proposal warned about the conversation of this session only, so
	// the first check refuses a pane that has another one by then.
	if target, _, ok := targetPane(ws, paneinput.AgentClaudeCode); ok && reading.route.Agent() == paneinput.AgentClaudeCode {
		sc.fixprSession = target.Session
	}
	return sc.sendCommand(ctx, *proposal.Command, reading.route)
}

// prMovedSince reports whether the PR's row, read after the proposal's reads,
// names another head than the one the PR's view named, or another base (main
// or not). It compares the two GitHub readings, never the local worktree's
// HEAD: a worktree that never matched the PR is the proposal's head_mismatch,
// and a base that was never main is its base_not_main. A reading with no view
// has nothing to compare.
func prMovedSince(reading FixprReading, row Row) bool {
	return !reading.viewHead.IsZero() && row.PR != nil && (row.PR.Head != reading.viewHead || row.PR.BaseIsMain != reading.viewBaseMain)
}

// localStateUnchanged reports whether the worktree's HEAD is still the
// reading's head and the worktree holds no change, read once more after
// everything slow. A reading with no head decided has no local state to keep.
func (m fixprSend) localStateUnchanged(ctx context.Context, reading FixprReading, worktree string) bool {
	if !reading.Head.IsZero() {
		if out, err := m.deps.Cmds.git(ctx, worktree, "rev-parse", "HEAD"); err != nil || strings.TrimSpace(string(out)) != reading.Head.String() {
			return false
		}
	}
	return workTreeUnchanged(ctx, m.git, m.deps.Cmds, worktree)
}
