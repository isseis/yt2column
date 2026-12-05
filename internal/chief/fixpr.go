package chief

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/fixprroute"
	"github.com/isseis/yt2column/internal/planmarker"
)

// The command definitions the guard of /fixpr lives in: fixpr.md holds the
// guard, and it refers to the steps of runpr.md by name. A pane's agent reads
// them from the worktree, so a send is made only when both equal origin/main's.
var fixprDefinitionPaths = []string{".claude/commands/fixpr.md", ".claude/commands/runpr.md"}

// The English reason names of a /fixpr proposal that cannot be sent, besides
// the reasons the class decision (fixprroute.UndecidedReason.String) and the
// definition check (conflictReasonDefinitionDiffers and
// conflictReasonDefinitionMissing) name.
const (
	fixprReasonWorkTreeDirty       = "work_tree_dirty"
	fixprReasonThreadsUnreadable   = "threads_unreadable"
	fixprReasonNoUnresolvedThreads = "no_unresolved_threads"
	fixprReasonNotAwaitingReview   = "not_awaiting_review"
	fixprReasonNoSinglePane        = "no_single_pane"
	fixprReasonStopped             = nameStopped
	fixprReasonStaffActive         = nameStaffActive
	fixprReasonStaffUnreadable     = nameStaffUnreadable
	fixprReasonRouteUnreadable     = conflictReasonRouteUnreadable
	fixprReasonPRNotOpen           = "pr_not_open"
	fixprReasonPRChanged           = conflictReasonPRChanged
)

// fixprClasses are the five decided classes by their names, the form a send
// record keeps.
var fixprClasses = []fixprroute.Class{
	fixprroute.ClassDocuments,
	fixprroute.ClassHigh,
	fixprroute.ClassStandardHighReview,
	fixprroute.ClassLow,
	fixprroute.ClassOther,
}

// parseFixprClass returns the decided class whose name is name.
func parseFixprClass(name string) (fixprroute.Class, bool) {
	for _, c := range fixprClasses {
		if c.String() == name {
			return c, true
		}
	}
	return fixprroute.ClassUnknown, false
}

// FixprPlan is the plan line a decided class came from: the plan, the marker
// target, and the requirement read from origin/main's copy of the plan.
type FixprPlan struct {
	Path   string
	Target string
	Value  planmarker.Reading
}

// FixprReading is what is read about a PR for /fixpr, before the workspace's
// panes and stop. Contract: it comes only from readFixpr, so a decided class
// and an undecided reason never both hold, and a class's route is the row of
// the routing table read from the same origin/main commit.
type FixprReading struct {
	PR   int
	Head CommitID
	Main CommitID
	// Class is the decided class, ClassUnknown when none is decided, and
	// Undecided says why (UndecidedNone when a class is decided).
	Class     fixprroute.Class
	Other     fixprroute.OtherReason
	Undecided fixprroute.UndecidedReason
	Plan      *FixprPlan
	// Row is the routing table row of the class, "" with no class.
	Row string
	// route is the row's agent and model, valid when routeOK.
	route   paneinput.Route
	key     paneinput.RouteKey
	routeOK bool
	// definition is the comparison of fixpr.md and runpr.md at H and C, and
	// workTreeClean says the worktree has no change and no index flag that
	// hides one. Their zero values never allow a send.
	definition    mergemainDefState
	workTreeClean bool
	// definitionCompared is true when the comparison ran, so a definition
	// that was never compared is not reported as one that could not be read.
	definitionCompared bool
	// viewHead and viewBaseMain are the head commit and the base (main or
	// not) the PR's view named, with viewHead zero when no view was read.
	viewHead     CommitID
	viewBaseMain bool
	// Threads is the number of unresolved review threads, valid when
	// ThreadsErr is "".
	Threads    int
	ThreadsErr string
}

// readFixpr reads what the proposal and the send of /fixpr decide on, for the
// open PR pr of ws, whose `gh pr view` is view (nil when it could not be read
// or does not name pr). Contract: it runs only reads; origin/main is fetched
// first and resolved to one commit C, from which both the class and the
// routing table are read; a fetch that fails, a view that is not readable, or a
// git read that fails decides no class, and the other items are still read;
// the worktree's HEAD is H.
func readFixpr(ctx context.Context, deps Deps, git GitReader, tasks Tasks, chiefTree string, ws TaskWorkspace, pr OpenPR, view *prView) FixprReading {
	r := FixprReading{PR: pr.Number}
	prNumber, numErr := fixprguard.ParsePRNumber(strconv.Itoa(pr.Number))
	fetchErr := git.Fetch(ctx, chiefTree)
	runner := git.fixprGit(ws.Worktree)
	if view != nil {
		// Kept so the send can tell a PR that moved from a pinned mismatch of
		// the local worktree, which the proposal reports by its own reason.
		if head, err := ParseCommitID(view.HeadOID); err == nil {
			r.viewHead, r.viewBaseMain = head, view.BaseRef == mainBranch
		}
	}
	r.Undecided = r.decide(ctx, deps, runner, ws.Worktree, view, fetchErr)
	// Without both commits the paths would read as ":<path>", the index, so
	// no definition is read at all.
	if !r.Head.IsZero() && !r.Main.IsZero() {
		r.definitionCompared = true
		r.definition = compareDefinitions(ctx, tasks, ws.Worktree, r.Head.String(), r.Main.String(), fixprDefinitionPaths...)
	}
	r.workTreeClean = workTreeUnchanged(ctx, git, deps.Cmds, ws.Worktree)
	switch {
	case numErr != nil:
		r.ThreadsErr = numErr.Error()
	default:
		n, err := git.ReadUnresolvedThreads(ctx, chiefTree, prNumber)
		if err != nil {
			r.ThreadsErr = err.Error()
		} else {
			r.Threads = n
		}
	}
	return r
}

// decide fills the class, the plan line, the route, H, and C of r and returns
// the undecided reason (UndecidedNone when a class is decided).
func (r *FixprReading) decide(ctx context.Context, deps Deps, runner fixprGit, worktree string, view *prView, fetchErr error) fixprroute.UndecidedReason {
	if fetchErr != nil {
		return fixprroute.UndecidedFetch
	}
	mainID, err := fixprroute.ResolveOriginMain(ctx, runner)
	if err != nil {
		return gitFailure(err)
	}
	headID, err := fixprroute.ResolveHead(ctx, runner)
	if err != nil {
		return gitFailure(err)
	}
	// The chief types carry the same 40 digits; a form they refuse is a git
	// failure, never a guess.
	if r.Main, err = ParseCommitID(mainID.String()); err != nil {
		return fixprroute.UndecidedGit
	}
	if r.Head, err = ParseCommitID(headID.String()); err != nil {
		return fixprroute.UndecidedGit
	}
	if view == nil {
		return fixprroute.UndecidedPRView
	}
	facts, err := factsOfView(*view)
	if err != nil {
		return fixprroute.UndecidedPRView
	}
	result := fixprroute.Classify(ctx, runner, facts, headID, mainID)
	if reason := result.Undecided(); reason != fixprroute.UndecidedNone {
		return reason
	}
	r.Class, r.Other = result.Class(), result.Other()
	r.Row = r.Class.RoutingRow()
	if _, target, path, value, ok := result.Plan(); ok {
		r.Plan = &FixprPlan{Path: path, Target: target.String(), Value: value}
	}
	key, ok := fixprRoute(r.Class)
	if !ok {
		return fixprroute.UndecidedGit
	}
	r.key = key
	// The table is read from C itself, never from the ref, which a fetch of
	// another command may have moved since C was resolved.
	routing, err := ReadRoutingAt(ctx, deps.Cmds, worktree, mainID)
	if err == nil {
		var route paneinput.Route
		if route, err = routing.Route(key); err == nil {
			r.route, r.routeOK = route, true
		}
	}
	return fixprroute.UndecidedNone
}

// gitFailure maps a failed read of a commit to the reason it decides no class
// by.
func gitFailure(err error) fixprroute.UndecidedReason {
	if errors.Is(err, fixprroute.ErrOutputTooLarge) {
		return fixprroute.UndecidedTooLarge
	}
	return fixprroute.UndecidedGit
}

// factsOfView makes the PR facts of a `gh pr view`. An error wraps
// fixprroute.ErrPRFacts and errGHOutput: the output has a shape the decision
// does not accept.
func factsOfView(v prView) (fixprroute.PRFacts, error) {
	head, err := fixprroute.ParseCommitID(v.HeadOID)
	if err != nil {
		return fixprroute.PRFacts{}, errors.Join(errGHOutput, err)
	}
	facts, err := fixprroute.NewPRFacts(v.Number, v.URL, head, v.HeadRef, v.BaseRef)
	if err != nil {
		return fixprroute.PRFacts{}, errors.Join(errGHOutput, err)
	}
	return facts, nil
}

// workTreeUnchanged reports whether the worktree has no uncommitted change,
// no untracked file that is not ignored, and no index entry that hides a
// change from git status (skip-worktree or assume-unchanged). Contract: a
// failed read, and an index listing that is not entirely in the form `H <path>`
// (the tag of a plain cached entry), is a change: the safe answer is not
// clean.
func workTreeUnchanged(ctx context.Context, git GitReader, cmds Commands, worktree string) bool {
	clean, err := git.Clean(ctx, worktree)
	if err != nil || !clean {
		return false
	}
	out, err := cmds.git(ctx, worktree, "ls-files", "-v", "-z")
	if err != nil {
		return false
	}
	for entry := range bytes.SplitSeq(out, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		if len(entry) < 3 || entry[0] != 'H' || entry[1] != ' ' {
			return false
		}
	}
	return true
}

// FixprProposal is what chief offers for a /fixpr: the command with its
// route, the reasons it cannot be sent, and the identity of the proposal.
type FixprProposal struct {
	// Command is nil when the proposal cannot be sent.
	Command *paneinput.Command
	Text    string
	Agent   paneinput.AgentKind
	Model   string
	// Reasons are the conditions that do not hold, in the order of the
	// design's table; empty exactly when Command is not nil.
	Reasons []string
	// ID is the identity of the proposal, the item a send must be given.
	ID ItemID
	// ConversationLost is true when a send would clear a conversation the
	// human had in the Claude Code pane.
	ConversationLost bool
}

// fixprPaneFacts are what is read of the workspace for a proposal.
type fixprPaneFacts struct {
	workspace string
	// awaitingReview is true when the workspace's row, read as a send reads
	// it, is this PR awaiting review.
	awaitingReview bool
	// ws is the workspace with the agents read now.
	ws TaskWorkspace
	// stopped is true when the workspace is stopped, or its stop record
	// cannot be read.
	stopped bool
	// staffReason is fixprReasonStaffActive or fixprReasonStaffUnreadable when
	// staff records block sending on the workspace.
	staffReason string
	// laterInput is the human's input after the last condition task command
	// in the target Claude Code pane, read when the route is Claude Code.
	laterInput LaterInput
}

// propose builds the proposal of r for the workspace p reads. Contract: the
// command is made only when every condition of the design's table holds, and
// then from the PR number and the route of the class alone; the ID is made
// from the seven values that decide what a send would do, so a proposal that
// differs in any of them is another item.
func (r FixprReading) propose(p fixprPaneFacts) FixprProposal {
	out := FixprProposal{}
	var reasons []string
	switch {
	case r.Class == fixprroute.ClassUnknown:
		reasons = append(reasons, r.Undecided.String())
	case !r.routeOK:
		reasons = append(reasons, fixprReasonRouteUnreadable)
	}
	reasons = append(reasons, r.definitionReasons()...)
	if !r.workTreeClean {
		reasons = append(reasons, fixprReasonWorkTreeDirty)
	}
	switch {
	case r.ThreadsErr != "":
		reasons = append(reasons, fixprReasonThreadsUnreadable)
	case r.Threads < 1:
		reasons = append(reasons, fixprReasonNoUnresolvedThreads)
	}
	if !p.awaitingReview {
		reasons = append(reasons, fixprReasonNotAwaitingReview)
	}
	var target Agent
	if r.routeOK {
		var ok bool
		if target, _, ok = targetPane(p.ws, r.route.Agent()); !ok {
			reasons = append(reasons, fixprReasonNoSinglePane)
		}
	}
	if p.stopped {
		reasons = append(reasons, fixprReasonStopped)
	}
	if p.staffReason != "" {
		reasons = append(reasons, p.staffReason)
	}
	if r.routeOK {
		out.Agent = r.route.Agent()
		out.Model, _ = r.route.ModelText()
		out.ConversationLost = out.Agent == paneinput.AgentClaudeCode && (p.laterInput == LaterInputAfter || p.laterInput == LaterInputNoTaskInput)
	}
	out.ID = itemID("fixpr", p.workspace, strconv.Itoa(r.PR), r.Head.String(), r.Class.String(), agentLabel(out.Agent)+"\x01"+out.Model, target.Pane.String()+"\x01"+strconv.FormatBool(out.ConversationLost))
	if number, err := fixprguard.ParsePRNumber(strconv.Itoa(r.PR)); err == nil && r.routeOK {
		if cmd, err := paneinput.NewFixpr(number, r.key); err == nil {
			out.Text, _ = cmd.Text()
			if len(reasons) == 0 {
				out.Command = &cmd
			}
		}
	}
	out.Reasons = reasons
	return out
}

// definitionReasons returns the reasons the compared definitions of fixpr.md
// and runpr.md stop a send: none when they match or were not compared.
func (r FixprReading) definitionReasons() []string {
	switch {
	case !r.definitionCompared && r.Class == fixprroute.ClassUnknown:
		// No definition was compared: the undecided reason already says why,
		// and the definition was not unreadable.
		return nil
	case r.definition == mergemainDefSame:
		return nil
	case r.definition == mergemainDefDiffers:
		return []string{conflictReasonDefinitionDiffers}
	default:
		return []string{conflictReasonDefinitionMissing}
	}
}

// Problem joins the reasons for the output; "" when the proposal can be sent.
func (p FixprProposal) Problem() string { return strings.Join(p.Reasons, ", ") }

// basis is the record of why a /fixpr went where it did.
func (r FixprReading) basis() FixprSendRecord {
	b := FixprSendRecord{PR: r.PR, Head: r.Head, Main: r.Main, Class: r.Class.String(), Row: r.Row}
	if r.Other != fixprroute.OtherNone {
		b.Other = otherName(r.Other)
	}
	if r.Plan != nil {
		b.PlanPath, b.PlanTarget = Sanitize(r.Plan.Path), r.Plan.Target
		kind, written := fixprValue(r.Plan.Value)
		b.Value, b.Written = kind, written
	}
	return b
}

// The kinds of a requirement value for the output and the record.
const (
	fixprValueCanonical  = "canonical"
	fixprValueOld        = "old"
	fixprValueUnreadable = "unreadable"
	fixprValueAbsent     = "absent"
)

// fixprValue returns the kind of the requirement r and the text to show: the
// value for a canonical one, the value read as for an old one with the text as
// written in written, the sanitized written text for an unreadable one.
func fixprValue(r planmarker.Reading) (kind, written string) {
	text := Sanitize(string(r.Written()))
	switch planmarker.ClassifyRequirement(r) {
	case planmarker.RequirementCanonical:
		return fixprValueCanonical, text
	case planmarker.RequirementOld:
		return fixprValueOld, text
	case planmarker.RequirementAbsent:
		return fixprValueAbsent, ""
	default:
		return fixprValueUnreadable, text
	}
}

// otherName returns the name of an OtherReason for the output.
func otherName(o fixprroute.OtherReason) string {
	switch o {
	case fixprroute.OtherAnotherTask:
		return "another_task"
	case fixprroute.OtherNoPlanOnMain:
		return "no_plan_on_main"
	case fixprroute.OtherNotNextMarker:
		return "not_next_marker"
	case fixprroute.OtherValueUnreadable:
		return "value_unreadable"
	case fixprroute.OtherValueAbsent:
		return "value_absent"
	case fixprroute.OtherNoPlanLine:
		return "no_plan_line"
	default:
		return ""
	}
}

// FixprDetail is what `chief detail` shows about /fixpr for a PR: what was
// read and the proposal built from it.
type FixprDetail struct {
	Reading  FixprReading
	Proposal FixprProposal
}

// readFixprPanes reads the facts about the workspace's panes a proposal
// needs. Contract: the row's PR must be pr and the row awaiting review; the
// Claude Code pane's input after the last condition task command is read only
// when the class's route is Claude Code and the workspace has exactly one pane
// of it; stopped is the caller's reading of the workspace's stop.
func readFixprPanes(ctx context.Context, deps Deps, ws TaskWorkspace, r FixprReading, row Row, stopped bool) fixprPaneFacts {
	p := fixprPaneFacts{workspace: ws.Worktree, ws: ws, stopped: stopped}
	// A PR whose head or base moved since its view is not the one the
	// proposal was built on, as the send also finds.
	p.awaitingReview = row.State == StateAwaitingReview && row.PR != nil && row.PR.Number == r.PR && !prMovedSince(r, row)
	if r.routeOK && r.route.Agent() == paneinput.AgentClaudeCode {
		if target, _, ok := targetPane(ws, paneinput.AgentClaudeCode); ok {
			noSends := func(string) (lastCommand, error) { return lastCommand{}, nil }
			p.laterInput = runningOfPane(ctx, deps, target, noSends).cond.input
		}
	}
	return p
}

// workspaceStopped reports whether the workspace at tree is stopped, or its
// stop cannot be read, outside an exclusion (the display of `chief detail`).
func workspaceStopped(deps Deps, tree Worktree) bool {
	records, ok, err := deps.Store.existingRecords(tree)
	if err != nil {
		return true
	}
	if !ok {
		return false
	}
	stop, err := records.Stopped()
	return err != nil || stop != nil
}

// readDetailStaffState checks staff-active.json and staff-pane.json for ws,
// returning ws with any verified staff pane excluded from Agents and any
// blocking /fixpr reason (staff_active or staff_unreadable).
func readDetailStaffState(ctx context.Context, deps Deps, herdr Herdr, ws TaskWorkspace) (TaskWorkspace, string) {
	staffReason := ""
	if records, ok, err := deps.Store.existingRecords(ws.Tree); err != nil {
		staffReason = fixprReasonStaffUnreadable
	} else if ok {
		activeState, _, _ := records.StaffActive()
		switch activeState {
		case StaffActivePresent:
			staffReason = fixprReasonStaffActive
		case StaffActiveNone:
		default:
			staffReason = fixprReasonStaffUnreadable
		}
		paneCheck := checkStaffPane(ctx, herdr, &records, nil, ws.ID, ws.Agents, func() ([]listedPane, error) {
			return herdr.panes(ctx)
		})
		if paneCheck.BlocksSend() && staffReason == "" {
			staffReason = fixprReasonStaffUnreadable
		}
		ws.Agents = paneCheck.FilterAgents(ws.Agents)
	}
	return ws, staffReason
}

// collectFixpr reads what `chief detail` shows about /fixpr for the
// workspace's open PR. Contract: it runs only reads; the row is read as a send
// reads it, so the proposal is the one a send of the item would rebuild; loc.ws
// already has any verified staff pane excluded by readDetailStaffState.
func collectFixpr(ctx context.Context, deps Deps, loc located, pr OpenPR, view *prView, routing Routing, staffReason string) *FixprDetail {
	git, tasks, herdr := NewGitReader(deps.Cmds), NewTasks(deps.Cmds), NewHerdr(deps.Cmds)
	ws := loc.ws
	reading := readFixpr(ctx, deps, git, tasks, loc.chiefTree.String(), ws, pr, view)
	old, oldErr := readOldValues(ctx, tasks, loc.chiefTree.String())
	f := readWorkspace(ctx, herdr, git, tasks, ws)
	f.Routing = routing
	row := classifyWorkspace(ctx, git, tasks, f, old, oldErr)
	panes := readFixprPanes(ctx, deps, ws, reading, row, workspaceStopped(deps, loc.ws.Tree))
	panes.staffReason = staffReason
	return &FixprDetail{Reading: reading, Proposal: reading.propose(panes)}
}
