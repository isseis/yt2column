package chief

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/fixprroute"
	"github.com/isseis/yt2column/internal/harnessmapping"
	"github.com/isseis/yt2column/internal/privatefile"
	"github.com/isseis/yt2column/internal/strictjson"
)

// The waits of the staff subcommands (the wait for an assignment of each
// step to end is the step's declaration, runprWorkflow): how long staff-next
// waits for the agents other than staff to wait for input before a send,
// and for the command it typed to start; how often it reads the panes
// meanwhile; how often a failed `git fetch` is tried again, and after how
// long; and how long a record write waits for the worktree's exclusion.
const (
	staffBeforeSendWait   = 30 * time.Minute
	staffCommandStartWait = 60 * time.Second
	staffPollInterval     = 5 * time.Second
	staffFetchAttempts    = 3
	staffFetchRetryWait   = 5 * time.Second
	// staffHerdrReadAttempts is how many consecutive poll rounds of a wait
	// may fail on a Herdr read before the wait stops: the rounds before it
	// decide nothing and go on to the next round. Like staffFetchAttempts,
	// it counts attempts, so the third consecutive failure stops.
	staffHerdrReadAttempts = 3
	// staffLockWait is how long a record write waits for the worktree's
	// exclusion, tried pollInterval apart: a chief send that holds it
	// refuses at once on staff-active, but chief's removal of a workspace
	// holds it across a `git fetch`, which may run for gitFetchTimeout, so
	// a write after a long wait for the assignment's end is not lost to it.
	staffLockWait = gitFetchTimeout + time.Minute
)

// staffPRFields are the members staff reads of `gh pr view`: none is a PR's
// title, description, or review text.
const staffPRFields = "number,url,state,baseRefName,headRefOid,headRefName,isCrossRepository,mergeable"

// The definitions whose blobs at H staff-start records and staff-next
// compares before each assignment, in the order of StaffStartDefs.
const (
	staffRunprDef    = ".claude/commands/runpr.md"
	staffFixprDef    = ".claude/commands/fixpr.md"
	staffSettingsDef = ".claude/settings.json"
)

// The names of the start checks that failed, for StaffStartFailure, and of
// the details of a stop, for StaffNextOutcome. Each is a fixed name: an
// output never carries a worker's text or a PR's.
const (
	staffNotClaude         = "staff_pane_not_claude"
	staffFetchFailed       = "fetch_failed"
	staffGitUnreadable     = "git_unreadable"
	staffRoutingUnreadable = "routing_unreadable"
	staffRowNotClaude      = "staff_row_not_claude"
	staffPRUnreadable      = "pr_unreadable"
	staffPRNotOpen         = "pr_not_open"
	staffBaseNotMain       = "base_not_main"
	staffCrossRepository   = "cross_repository"
	staffBranchUnreadable  = "branch_unreadable"
	staffBranchMismatch    = "branch_mismatch"
	staffHeadUnreadable    = "head_unreadable"
	staffHeadMismatch      = "head_mismatch"
	staffWorkTreeDirty     = fixprReasonWorkTreeDirty
	staffActiveExists      = nameStaffActive
	staffActiveUnreadable  = nameStaffUnreadable
	staffUnfinished        = "unfinished_assignment"
	staffRecordsUnreadable = "records_unreadable"
	staffChiefStopped      = nameStopped
	staffChiefUnfinished   = "unfinished_send"
	staffWorkspaceBusy     = "workspace_busy"
	staffDefsUnreadable    = "definitions_unreadable"
	staffDefsChanged       = "start_definitions_differ"
	staffThreadsUnreadable = fixprReasonThreadsUnreadable
	staffHistory           = "history"
	staffRunChanged        = "run_changed"
	staffPaneAmbiguous     = "pane_ambiguous"
	// staffMergeGatePaneAmbiguous is staffPaneAmbiguous for the
	// runpr_merge_gate step, so the human is told to run /runpr in Claude
	// Code instead.
	staffMergeGatePaneAmbiguous = "merge_gate_pane_ambiguous"
	staffHarnessMapping         = "harness_mapping_unreadable"
	staffPaneGone               = "pane_gone"
	staffSessionChanged         = "session_changed"
	staffHerdrUnreadable        = "herdr_unreadable"
	staffTranscript             = "transcript_unreadable"
	staffAgentsNotWaiting       = "agents_not_waiting"
	staffRecordsChanged         = "records_changed"
	staffNothingToRelease       = "nothing_to_release"
	staffCommandUnbuildable     = "command_unbuildable"
)

// staffHerdrUnreadable is the reason staff-release gives when Herdr cannot
// be read; the waits of staff-next name the kind of the failed read instead
// (herdrFailure), with the details below.
const (
	staffHerdrFailed           = "herdr_failed"
	staffHerdrExitStatus       = "herdr_exit_status"
	staffHerdrTimeout          = "herdr_timeout"
	staffHerdrOutputUnreadable = "herdr_output_unreadable"
)

// errStaffRunChanged reports that the staff-active record no longer names
// the run of this staff-next call: a release or a new start came between.
var errStaffRunChanged = errors.New("the staff-active record names another run or none")

// StaffRefusal returns the not_staff_pane detail of err: the kind of the
// ancestry check's refusal, and false for any other error.
func StaffRefusal(err error) (string, bool) {
	r, ok := ancestryRefusalOf(err)
	if !ok {
		return "", false
	}
	return r.String(), true
}

// staffCall is what one call of a staff subcommand reads with: the
// worktree the tool runs in and the readers of Herdr, git, and the OS.
type staffCall struct {
	deps  Deps
	herdr Herdr
	git   GitReader
	tasks Tasks
	anc   staffAncestry
	tree  Worktree
}

// newStaffCall resolves the worktree of the tool's working directory and
// makes the readers. It reads git once and writes nothing.
func newStaffCall(ctx context.Context, deps Deps) (*staffCall, error) {
	tree, err := CanonicalWorktree(ctx, deps.Cmds, deps.Env.WorkDir)
	if err != nil {
		return nil, err
	}
	herdr := NewHerdr(deps.Cmds)
	return &staffCall{
		deps:  deps,
		herdr: herdr,
		git:   NewGitReader(deps.Cmds),
		tasks: NewTasks(deps.Cmds),
		anc:   staffAncestry{herdr: herdr, parents: deps.parentReader(), ppid: deps.Env.PPID, self: deps.Env.PID},
		tree:  tree,
	}, nil
}

// worktreePanes returns the panes whose working directory is the worktree's
// root.
func (c *staffCall) worktreePanes(panes []listedPane) []listedPane {
	return slices.DeleteFunc(slices.Clone(panes), func(p listedPane) bool { return !inWorktree(p.Dir, c.tree.String()) })
}

// fetch runs `git fetch origin main` in the worktree, trying again
// staffFetchRetryWait apart up to staffFetchAttempts times in all: a fetch
// of chief or of a worker can hold origin/main's lock for a moment.
func (c *staffCall) fetch(ctx context.Context) error {
	var err error
	for attempt := range staffFetchAttempts {
		if attempt > 0 {
			if serr := c.deps.Sleep(ctx, staffFetchRetryWait); serr != nil {
				return serr
			}
		}
		if err = c.git.Fetch(ctx, c.tree.String()); err == nil {
			return nil
		}
	}
	return err
}

// staffPRView is what staff reads of a PR.
type staffPRView struct {
	Number  int
	URL     string
	State   PRState
	HeadRef string
	BaseRef string
	pr      OpenPR
}

// readPR reads pr's view in the worktree.
func (c *staffCall) readPR(ctx context.Context, pr fixprguard.PRNumber) (staffPRView, error) {
	return readStaffPRView(ctx, c.deps.Cmds, c.tree.String(), pr)
}

// readStaffPRView reads pr's view with gh run in dir.
func readStaffPRView(ctx context.Context, cmds Commands, dir string, pr fixprguard.PRNumber) (staffPRView, error) {
	out, err := cmds.gh(ctx, dir, "pr", "view", pr.String(), "--json", staffPRFields)
	if err != nil {
		return staffPRView{}, err
	}
	return parseStaffPRView(out, prNumberInt(pr))
}

// parseStaffPRView reads `gh pr view --json staffPRFields`. Contract: every
// member is read in full or the whole output is rejected; the number must be
// the one asked for; the state is one of the three GitHub names; the head,
// base, cross-repository flag, and mergeable value are read as the PR list
// reads them.
func parseStaffPRView(out []byte, number int) (staffPRView, error) {
	object, err := strictjson.ParseObject(out)
	if err != nil {
		return staffPRView{}, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	fields, err := object.Collect(strings.Split(staffPRFields, ",")...)
	if err != nil {
		return staffPRView{}, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	numberValue, err := strictjson.Required(fields, "number")
	if err != nil {
		return staffPRView{}, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	n, err := numberValue.AsNonNegativeInt64()
	if err != nil || n != int64(number) {
		return staffPRView{}, fmt.Errorf("%w: the view is not of PR %d", errGHOutput, number)
	}
	v := staffPRView{Number: number}
	strs := map[string]*string{"url": &v.URL, "headRefName": &v.HeadRef, "baseRefName": &v.BaseRef}
	for key, dst := range strs {
		if *dst, err = strictjson.RequiredString(fields, key); err != nil {
			return staffPRView{}, fmt.Errorf("%w: %w", errGHOutput, err)
		}
	}
	state, err := strictjson.RequiredString(fields, "state")
	if err != nil {
		return staffPRView{}, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	var ok bool
	if v.State, ok = prStates[state]; !ok {
		return staffPRView{}, fmt.Errorf("%w: state %q", errGHOutput, state)
	}
	v.pr = OpenPR{Number: number, URL: v.URL}
	if err := prConflictValues(fields, &v.pr); err != nil {
		return staffPRView{}, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	return v, nil
}

// prStateName names a PR state as the staff records keep it.
func prStateName(s PRState) string {
	switch s {
	case PRStateOpen:
		return prStateOpen
	case PRStateMerged:
		return prStateMerged
	case PRStateClosed:
		return prStateClosed
	default:
		return ""
	}
}

// prNumberInt returns pr as an int; ParsePRNumber bounds it to nine digits.
func prNumberInt(pr fixprguard.PRNumber) int {
	n, _ := strconv.Atoi(pr.String())
	return n
}

// startDefs reads the blob IDs of the start definitions at head. Contract:
// each must be one blob ID git names for the path at that commit, read from
// git's object store, never from the work tree.
func (c *staffCall) startDefs(ctx context.Context, head CommitID) (StaffStartDefs, error) {
	var ids [3]string
	for i, path := range []string{staffRunprDef, staffFixprDef, staffSettingsDef} {
		out, err := c.deps.Cmds.git(ctx, c.tree.String(), "rev-parse", "--verify", "--quiet", head.String()+":"+path)
		if err != nil {
			return StaffStartDefs{}, err
		}
		line, ok := strings.CutSuffix(string(out), "\n")
		if !ok || !gitBlobIDForm.MatchString(line) {
			return StaffStartDefs{}, fmt.Errorf("%w: rev-parse of %s", errGitOutput, path)
		}
		ids[i] = line
	}
	return StaffStartDefs{RunprMD: ids[0], FixprMD: ids[1], SettingsJSON: ids[2]}, nil
}

// lockWorkspace takes the worktree's exclusion, trying again pollInterval
// apart while another holder has it, for up to staffLockWait.
func (c *staffCall) lockWorkspace(ctx context.Context, records WorkspaceRecords) (*HeldWorkspace, error) {
	for attempt := 1; ; attempt++ {
		held, err := records.Lock()
		if err == nil {
			return held, nil
		}
		if !errors.Is(err, ErrWorkspaceBusy) || attempt >= int(staffLockWait/pollInterval) {
			return nil, err
		}
		if err := c.deps.Sleep(ctx, pollInterval); err != nil {
			return nil, err
		}
	}
}

// newStaffRunID returns a fresh random run ID; it only ties records together.
func newStaffRunID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// The numbers of the start conditions in the requirements' list of nine,
// and staffCondOther for a check outside them.
const (
	staffCondOther = iota
	staffCondPROpen
	staffCondBaseMain
	staffCondSameRepository
	staffCondBranch
	staffCondHead
	staffCondWorkTree
	staffCondNoActive
	staffCondNoUnfinished
	staffCondNoChiefSend
	staffCondCount // the number of conditions, not a condition
)

// StaffStartFailure is one start check that did not hold: its number in the
// requirements' list of nine conditions, 0 for a check outside them, and
// its fixed name.
type StaffStartFailure struct {
	Condition int
	Reason    string
}

// StaffStartOutcome is what staff-start did: whether the workflow started,
// the checks that failed when it did not, the PR, and the model ID pattern
// of the routing table's staff row.
type StaffStartOutcome struct {
	Started           bool
	PR                int
	Failures          []StaffStartFailure
	StaffModelPattern string
}

// StaffStart checks the start conditions for pr and, when they all hold,
// makes the worktree staff-active (the design, 3.4). Contract: the ancestry
// check runs first and its refusal writes nothing, not even a directory; the
// checks run in the design's order and the first step that fails returns its
// failures with nothing written; staff-active is created under the
// worktree's exclusion, never over one that exists, and the staff pane
// record is replaced after it.
func StaffStart(ctx context.Context, deps Deps, pr fixprguard.PRNumber) (StaffStartOutcome, error) {
	c, err := newStaffCall(ctx, deps)
	if err != nil {
		return StaffStartOutcome{}, err
	}
	out := StaffStartOutcome{PR: prNumberInt(pr)}
	fail := func(condition int, reason string) (StaffStartOutcome, error) {
		out.Failures = append(out.Failures, StaffStartFailure{Condition: condition, Reason: reason})
		return out, nil
	}
	panes, err := c.herdr.panes(ctx)
	if err != nil {
		return out, refuseAncestry(AncestryUnverifiable, "herdr pane list: %v", err)
	}
	candidates := c.worktreePanes(panes)
	caller, err := identifyStaffCaller(ctx, c.anc, candidates)
	if err != nil {
		return out, err
	}
	i := slices.IndexFunc(candidates, func(p listedPane) bool { return p.ID == caller.Process().pane })
	if i < 0 || !candidates[i].HasAgent || candidates[i].Kind != paneinput.AgentClaudeCode {
		return fail(staffCondOther, staffNotClaude)
	}
	if err := c.fetch(ctx); err != nil {
		return fail(staffCondOther, staffFetchFailed)
	}
	mainID, err := fixprroute.ResolveOriginMain(ctx, c.git.fixprGit(c.tree.String()))
	if err != nil {
		return fail(staffCondOther, staffGitUnreadable)
	}
	routing, err := ReadRoutingAt(ctx, deps.Cmds, c.tree.String(), mainID)
	if err != nil {
		return fail(staffCondOther, staffRoutingUnreadable)
	}
	staff, err := routing.Staff()
	if err != nil {
		return fail(staffCondOther, staffRoutingUnreadable)
	}
	out.StaffModelPattern = staff.PatternText()
	if staff.Agent() != paneinput.AgentClaudeCode {
		return fail(staffCondOther, staffRowNotClaude)
	}
	view, err := c.readPR(ctx, pr)
	if err != nil {
		return fail(staffCondOther, staffPRUnreadable)
	}
	head, failures := c.checkPRAndWorktree(ctx, view)
	if head == nil {
		out.Failures = failures
		return out, nil
	}
	return c.createActive(ctx, out, caller, pr, *head)
}

// checkPRAndWorktree checks the start conditions on the PR, the branch, the
// HEAD, and the work tree, in order: the PR's three are checked together,
// and each later one only after every earlier one held. It returns HEAD when
// they all hold.
func (c *staffCall) checkPRAndWorktree(ctx context.Context, view staffPRView) (*CommitID, []StaffStartFailure) {
	var failures []StaffStartFailure
	add := func(condition int, reason string) {
		failures = append(failures, StaffStartFailure{Condition: condition, Reason: reason})
	}
	if view.State != PRStateOpen {
		add(staffCondPROpen, staffPRNotOpen)
	}
	if !view.pr.BaseIsMain {
		add(staffCondBaseMain, staffBaseNotMain)
	}
	if view.pr.CrossRepository {
		add(staffCondSameRepository, staffCrossRepository)
	}
	if len(failures) > 0 {
		return nil, failures
	}
	tree := c.tree.String()
	one := func(condition int, reason string) (*CommitID, []StaffStartFailure) {
		add(condition, reason)
		return nil, failures
	}
	branch, err := c.git.Branch(ctx, tree)
	switch {
	case err != nil:
		return one(staffCondBranch, staffBranchUnreadable)
	case branch != view.HeadRef:
		return one(staffCondBranch, staffBranchMismatch)
	}
	headText, err := c.git.Head(ctx, tree)
	if err != nil {
		return one(staffCondHead, staffHeadUnreadable)
	}
	head, err := ParseCommitID(headText)
	switch {
	case err != nil:
		return one(staffCondHead, staffHeadUnreadable)
	case head != view.pr.Head:
		return one(staffCondHead, staffHeadMismatch)
	}
	if !workTreeUnchanged(ctx, c.git, c.deps.Cmds, tree) {
		return one(staffCondWorkTree, staffWorkTreeDirty)
	}
	return &head, nil
}

// createActive runs the checks of staff-start that need the worktree's
// exclusion, and creates staff-active and the staff pane record under it.
func (c *staffCall) createActive(ctx context.Context, out StaffStartOutcome, caller staffCaller, pr fixprguard.PRNumber, head CommitID) (StaffStartOutcome, error) {
	fail := func(condition int, reason string) (StaffStartOutcome, error) {
		out.Failures = append(out.Failures, StaffStartFailure{Condition: condition, Reason: reason})
		return out, nil
	}
	records, err := c.deps.Store.Records(c.tree)
	if err != nil {
		return out, err
	}
	held, err := records.Lock()
	if errors.Is(err, ErrWorkspaceBusy) {
		return fail(staffCondNoChiefSend, staffWorkspaceBusy)
	}
	if err != nil {
		return out, err
	}
	defer func() { _ = held.Close() }()
	switch state, _, _ := held.StaffActive(); state {
	case StaffActiveNone:
	case StaffActivePresent:
		return fail(staffCondNoActive, staffActiveExists)
	default:
		return fail(staffCondNoActive, staffActiveUnreadable)
	}
	all, err := held.allAssignments()
	if err != nil {
		return fail(staffCondNoUnfinished, staffRecordsUnreadable)
	}
	if slices.ContainsFunc(all, func(a Assignment) bool { return a.End == nil }) {
		return fail(staffCondNoUnfinished, staffUnfinished)
	}
	if reason, ok := chiefSendsSettled(held); !ok {
		return fail(staffCondNoChiefSend, reason)
	}
	defs, err := c.startDefs(ctx, head)
	if err != nil {
		return fail(staffCondOther, staffDefsUnreadable)
	}
	run, err := newStaffRunID()
	if err != nil {
		return out, err
	}
	now := c.deps.Now().UTC()
	process := caller.Process()
	err = held.CreateStaffActive(StaffActiveRecord{
		Version: staffRecordVersion, Run: run, Workflow: staffWorkflowRunpr, PR: prNumberInt(pr),
		Pane: process.pane, PGID: process.pgid, StartDefs: defs, StartedAt: now,
	})
	if errors.Is(err, privatefile.ErrExist) {
		return fail(staffCondNoActive, staffActiveExists)
	}
	if err != nil {
		return out, err
	}
	if err := held.ReplaceStaffPane(StaffPaneRecord{Version: staffRecordVersion, Pane: process.pane, PGID: process.pgid, WrittenAt: now}); err != nil {
		return out, err
	}
	out.Started = true
	return out, nil
}

// chiefSendsSettled reports whether chief has neither stopped the worktree
// nor left a send without its end, and the reason's name when it has (or
// the records cannot be read).
func chiefSendsSettled(held *HeldWorkspace) (string, bool) {
	if stop, err := held.Stopped(); err != nil || stop != nil {
		return staffChiefStopped, false
	}
	starts, ends, err := held.sendFiles()
	if err != nil {
		return staffRecordsUnreadable, false
	}
	for _, id := range starts {
		if _, ok := ends[id]; !ok {
			return staffChiefUnfinished, false
		}
	}
	return "", true
}

// StaffNextKind is what one staff-next call ended with. The zero value is
// a stop.
type StaffNextKind int

const (
	// StaffNextStopped stopped the workflow.
	StaffNextStopped StaffNextKind = iota
	// StaffNextAssigned sent an assignment that ended; the next call goes on.
	StaffNextAssigned
	// StaffNextWaitingHuman found an agent stopped on a question; the next
	// call waits for it to go.
	StaffNextWaitingHuman
	// StaffNextEnded ended the workflow: the PR was merged or closed.
	StaffNextEnded
)

// Name names the kind for the output.
func (k StaffNextKind) Name() string {
	switch k {
	case StaffNextAssigned:
		return "assigned"
	case StaffNextWaitingHuman:
		return "waiting_human"
	case StaffNextEnded:
		return "ended"
	default:
		return "stopped"
	}
}

// StaffNextOutcome is what one staff-next call did. Every string is a fixed
// name, an ID, or a value of the routing table: none is a worker's text or
// a PR's title, description, or review text.
type StaffNextOutcome struct {
	Kind StaffNextKind
	// Step, Pane, Agent, Model, Effort, and Assignment describe the
	// assignment sent or waited on; Assignment is 0 when there is none.
	Step       WorkflowStep
	Pane       string
	Agent      paneinput.AgentKind
	Model      string
	Effort     string
	Assignment int
	// Outcome is the assignment's result, set by an assigned call.
	Outcome AssignmentOutcome
	// PRState, Head, and Threads are the PR as last read ("" and nil when
	// not read).
	PRState string
	Head    string
	Threads *int
	// Stop and Detail say why a stopped call stopped.
	Stop   StaffStopReason
	Detail string
	// WaitingPanes are the panes stopped on a question.
	WaitingPanes []string
	// Released reports whether the call removed staff-active.
	Released bool
}

// staffNext is one staff-next call once its caller passed the ancestry
// check and it holds the staff exclusion.
type staffNext struct {
	*staffCall
	records WorkspaceRecords
	active  StaffActiveRecord
	caller  staffCaller
	wsID    string
	pr      fixprguard.PRNumber
	// waited is the time the current wait has waited so far, the time
	// stopped on a question left out, carried over a waiting_human answer
	// by the wait record. The wait before a send and the wait for the
	// assignment's end are counted apart, each against its own limit.
	waited time.Duration
	// herdrFails counts the consecutive failed Herdr reads of the poll
	// rounds of the wait this call is in.
	herdrFails herdrStreak
}

// StaffNext takes the next step of the worktree's workflow (the design,
// 3.10). Contract: before the ancestry check passes, and when it cannot be
// verified, nothing is read past the records and nothing is written or
// created; it holds the staff exclusion from then on, so two calls never
// send; at most one assignment is sent; once an input of it was typed and
// before its end is confirmed, every stop leaves staff-active and the
// assignment's start as they are.
func StaffNext(ctx context.Context, deps Deps) (StaffNextOutcome, error) {
	c, err := newStaffCall(ctx, deps)
	if err != nil {
		return StaffNextOutcome{}, err
	}
	records, ok, err := deps.Store.existingRecords(c.tree)
	switch {
	case err != nil:
		return StaffNextOutcome{}, refuseAncestry(AncestryUnverifiable, "the worktree's records cannot be read: %v", err)
	case !ok:
		return StaffNextOutcome{}, refuseAncestry(AncestryUnverifiable, "%v", errNoStaffActive)
	}
	caller, active, err := checkStaffNextCaller(ctx, c.anc, records)
	if err != nil {
		return StaffNextOutcome{}, asStaffRefusal(err)
	}
	wsID, err := c.callerWorkspace(ctx, caller)
	if err != nil {
		return StaffNextOutcome{}, err
	}
	pr, err := fixprguard.ParsePRNumber(strconv.Itoa(active.PR))
	if err != nil {
		return StaffNextOutcome{}, refuseAncestry(AncestryUnverifiable, "%v", err)
	}
	lock, err := records.lockStaffNext()
	if err != nil {
		return StaffNextOutcome{}, err
	}
	defer func() { _ = lock.Close() }()
	n := &staffNext{staffCall: c, records: records, active: *active, caller: caller, wsID: wsID, pr: pr}
	return n.run(ctx)
}

// asStaffRefusal makes err a refusal of the ancestry check: a missing or
// unreadable staff-active record leaves nothing to verify the caller
// against.
func asStaffRefusal(err error) error {
	if _, ok := ancestryRefusalOf(err); ok {
		return err
	}
	return refuseAncestry(AncestryUnverifiable, "%v", err)
}

// callerWorkspace returns the workspace of the caller's pane, which must
// work in the worktree's root.
func (c *staffCall) callerWorkspace(ctx context.Context, caller staffCaller) (string, error) {
	panes, err := c.herdr.panes(ctx)
	if err != nil {
		return "", refuseAncestry(AncestryUnverifiable, "herdr pane list: %v", err)
	}
	i := slices.IndexFunc(panes, func(p listedPane) bool { return p.ID == caller.Process().pane })
	if i < 0 || !inWorktree(panes[i].Dir, c.tree.String()) {
		return "", refuseAncestry(AncestryUnverifiable, "the staff pane does not work in this worktree")
	}
	return panes[i].Workspace, nil
}

// recheckCaller runs the ancestry check again and checks that staff-active
// still names this call's run.
func (n *staffNext) recheckCaller(ctx context.Context, records WorkspaceRecords) error {
	_, active, err := checkStaffNextCaller(ctx, n.anc, records)
	switch {
	case errors.Is(err, errNoStaffActive):
		return errStaffRunChanged
	case err != nil:
		return asStaffRefusal(err)
	case active.Run != n.active.Run:
		return errStaffRunChanged
	}
	return nil
}

// recheckFailed turns a failed recheck into what the call returns: a run
// that changed ends the call with nothing written, and a refusal is the
// call's refusal.
func (n *staffNext) recheckFailed(err error) (StaffNextOutcome, error) {
	if errors.Is(err, errStaffRunChanged) {
		return n.keep(StaffStopDrift, staffRunChanged), nil
	}
	return StaffNextOutcome{}, err
}

// pollCaller runs the caller recheck of one poll round of a wait. Contract:
// it returns retry=true when the recheck failed on a Herdr read and the
// consecutive failures have not reached staffHerdrReadAttempts: that round
// decides nothing and sends nothing, and the wait goes on to its next round.
// Every other failure, a mismatch, a changed run, an unreadable record or
// process list, and the failure that reaches the limit, is returned as it
// is. It never resets the count: the wait resets it where every Herdr read
// of a round succeeded. The rechecks under the worktree's exclusion do not
// go through it: one failure of those refuses.
func (n *staffNext) pollCaller(ctx context.Context) (retry bool, err error) {
	err = n.recheckCaller(ctx, n.records)
	switch {
	case err == nil:
		return false, nil
	case herdrReadRefusal(err) && !n.herdrFails.fail():
		return true, nil
	default:
		return false, err
	}
}

// keep is a stop that writes nothing and leaves every record as it is.
func (n *staffNext) keep(reason StaffStopReason, detail string) StaffNextOutcome {
	return StaffNextOutcome{Kind: StaffNextStopped, Stop: reason, Detail: detail}
}

// sleep waits one poll and counts the time it took.
func (n *staffNext) sleep(ctx context.Context) error {
	before := n.deps.Now()
	err := n.deps.Sleep(ctx, staffPollInterval)
	n.waited += n.deps.Now().Sub(before)
	return err
}

// workerAgents reads the workspace's agents other than the staff pane.
func (n *staffNext) workerAgents(ctx context.Context) ([]Agent, error) {
	agents, err := n.herdr.Agents(ctx)
	if err != nil {
		return nil, err
	}
	staff := n.caller.Process().pane
	return slices.DeleteFunc(agents, func(a Agent) bool { return a.Workspace != n.wsID || a.Pane == staff }), nil
}

// blockedPanes returns the panes of agents stopped on a question.
func blockedPanes(agents []Agent) []string {
	var out []string
	for _, a := range agents {
		if a.Status == AgentBlocked {
			out = append(out, a.Pane.String())
		}
	}
	return out
}

// allWaiting reports whether every agent waits for input.
func allWaiting(agents []Agent) bool {
	return !slices.ContainsFunc(agents, func(a Agent) bool { return a.Status != AgentIdle && a.Status != AgentDone })
}

// resumableStaffWait returns the wait record a call goes on from: the run's last
// one, made when the run's largest assignment number was what it is now,
// and, for a wait on an assignment's end, on an assignment still without
// its end. Any other is nil.
func resumableStaffWait(assigns []Assignment, waits []StaffWait) *StaffWait {
	if len(waits) == 0 {
		return nil
	}
	w := waits[len(waits)-1]
	last := 0
	if len(assigns) > 0 {
		last = assigns[len(assigns)-1].Start.Seq
	}
	if w.MaxAssignment != last {
		return nil
	}
	if w.Phase == staffWaitAssignmentEnd {
		i := slices.IndexFunc(assigns, func(a Assignment) bool { return a.Start.Seq == *w.Assignment })
		if i < 0 || assigns[i].End != nil {
			return nil
		}
	}
	return &w
}

// staffProgress is what an assignment's send typed: the inputs confirmed,
// in order, and the session after /clear or /new.
type staffProgress struct {
	session *string
	inputs  []string
}

// run is phase 2 and what follows: it stops on an assignment whose arrival
// is unknown, goes on from a waiting_human answer, or starts the phases
// before a send.
func (n *staffNext) run(ctx context.Context) (StaffNextOutcome, error) {
	end, err := n.records.ReadStaffRunEnd(n.active.Run)
	if err != nil {
		return n.keep(StaffStopUnreadable, staffRecordsUnreadable), nil
	}
	if end != nil {
		return n.endedRun(ctx, *end)
	}
	assigns, err := n.records.Assignments(n.active.Run)
	if err != nil {
		return n.keep(StaffStopUnreadable, staffRecordsUnreadable), nil
	}
	waits, err := n.records.StaffWaits(n.active.Run)
	if err != nil {
		return n.keep(StaffStopUnreadable, staffRecordsUnreadable), nil
	}
	wait := resumableStaffWait(assigns, waits)
	var last *Assignment
	if len(assigns) > 0 {
		last = &assigns[len(assigns)-1]
	}
	if last != nil && last.End == nil && (wait == nil || wait.Phase != staffWaitAssignmentEnd || *wait.Assignment != last.Start.Seq) {
		return n.keep(StaffStopUnknownSend, staffUnfinished), nil
	}
	if wait != nil {
		n.waited = time.Duration(wait.WaitedMillis) * time.Millisecond
		if err := n.awaitNoQuestion(ctx); err != nil {
			return n.recheckFailed(err)
		}
		if wait.Phase == staffWaitAssignmentEnd {
			return n.awaitEnd(ctx, last.Start, staffProgress{session: wait.Session, inputs: wait.Inputs})
		}
	}
	return n.beforeSend(ctx)
}

// endedRun answers a run whose end an earlier call wrote but whose
// staff-active it did not remove. Contract: it sends nothing; it removes
// staff-active again as a stop or an end would, keeping the end already
// written, and answers with that end's result and stop.
func (n *staffNext) endedRun(ctx context.Context, end StaffRunEnd) (StaffNextOutcome, error) {
	switch end.Result {
	case staffRunEnded:
		return n.finishBeforeInput(ctx, staffDecision{}, StaffNextEnded)
	case staffRunReleased:
		// A human released the run: this call's run is no longer the one
		// that works, as when staff-active names another run.
		return n.finishBeforeInput(ctx, staffDecision{stop: StaffStopDrift, detail: staffRunChanged}, StaffNextStopped)
	}
	reason := StaffStopUnreadable
	for r, name := range staffStopNames {
		if end.Stop != nil && *end.Stop == name {
			reason = r
		}
	}
	return n.finishBeforeInput(ctx, staffDecision{stop: reason}, StaffNextStopped)
}

// awaitNoQuestion waits, with no limit, until no agent of the workspace but
// staff is stopped on a question, checking the caller at each read. A list
// of the agents that cannot be read ends the wait too: the phase that
// follows reads the agents again and stops, or waits to its limit, on the
// same failure, and neither sends without a reading. A caller recheck that
// fails on a Herdr read fewer than staffHerdrReadAttempts times in a row
// (pollCaller) decides nothing in its round: the list is not read, so the
// wait does not end on it, and it goes on to the next round.
func (n *staffNext) awaitNoQuestion(ctx context.Context) error {
	for {
		retry, err := n.pollCaller(ctx)
		if err != nil {
			return err
		}
		if !retry {
			n.herdrFails.reset()
			agents, err := n.workerAgents(ctx)
			if err != nil || len(blockedPanes(agents)) == 0 {
				return nil
			}
		}
		if err := n.deps.Sleep(ctx, staffPollInterval); err != nil {
			return err
		}
	}
}

// staffPlan is what phases 3 to 6 decided to send.
type staffPlan struct {
	main, head CommitID
	branch     string
	threads    int
	step       WorkflowStep
	key        paneinput.RouteKey
	route      paneinput.Route
	class      fixprroute.Class
	cmd        paneinput.Command
	view       staffPRView
}

// same reports whether p decides the same send as q.
func (p staffPlan) same(q staffPlan) bool {
	pm, _ := p.route.ModelText()
	qm, _ := q.route.ModelText()
	pe, _ := p.route.EffortText()
	qe, _ := q.route.EffortText()
	return p.main == q.main && p.head == q.head && p.branch == q.branch && p.threads == q.threads &&
		p.step == q.step && p.key == q.key && p.class == q.class &&
		p.route.Agent() == q.route.Agent() && pm == qm && pe == qe
}

// staffDecision is what phases 3 to 6 decided: to send the plan, to end, or
// to stop, with the PR as read.
type staffDecision struct {
	kind    TransitionKind
	plan    staffPlan
	stop    StaffStopReason
	detail  string
	state   string
	head    string
	threads *int
}

// outcome fills the outcome of kind with the stop and the PR d holds.
func (d staffDecision) outcome(kind StaffNextKind) StaffNextOutcome {
	return StaffNextOutcome{Kind: kind, Stop: d.stop, Detail: d.detail, PRState: d.state, Head: d.head, Threads: d.threads}
}

// decide runs phases 3 to 6: it reads the state, decides the next step,
// finds its route, and checks the definitions and the worktree. Contract: it
// only reads; a value it cannot read stops as unreadable; a merged or closed
// PR is decided without the worktree's checks.
func (n *staffNext) decide(ctx context.Context) staffDecision {
	d := staffDecision{kind: TransitionStop}
	stop := func(r StaffStopReason, detail string) staffDecision {
		d.kind, d.stop, d.detail = TransitionStop, r, detail
		return d
	}
	assigns, err := n.records.Assignments(n.active.Run)
	if err != nil {
		return stop(StaffStopUnreadable, staffRecordsUnreadable)
	}
	if err := n.fetch(ctx); err != nil {
		return stop(StaffStopUnreadable, staffFetchFailed)
	}
	tree := n.tree.String()
	runner := n.git.fixprGit(tree)
	mainID, err := fixprroute.ResolveOriginMain(ctx, runner)
	if err != nil {
		return stop(StaffStopUnreadable, staffGitUnreadable)
	}
	headID, err := fixprroute.ResolveHead(ctx, runner)
	if err != nil {
		return stop(StaffStopUnreadable, staffGitUnreadable)
	}
	var plan staffPlan
	if plan.main, err = ParseCommitID(mainID.String()); err != nil {
		return stop(StaffStopUnreadable, staffGitUnreadable)
	}
	if plan.head, err = ParseCommitID(headID.String()); err != nil {
		return stop(StaffStopUnreadable, staffGitUnreadable)
	}
	view, err := n.readPR(ctx, n.pr)
	if err != nil {
		return stop(StaffStopUnreadable, staffPRUnreadable)
	}
	plan.view = view
	d.state, d.head = prStateName(view.State), view.pr.Head.String()
	var outcome AssignmentOutcome
	switch view.State {
	case PRStateMerged:
		outcome = AssignmentOutcomeMerged
	case PRStateClosed:
		outcome = AssignmentOutcomeClosed
	default:
		threads, err := n.git.ReadUnresolvedThreads(ctx, tree, n.pr)
		if err != nil {
			return stop(StaffStopUnreadable, staffThreadsUnreadable)
		}
		d.threads, plan.threads = &threads, threads
		if reason, detail, ok := n.startConditionsHold(ctx, view, plan.head, assigns); !ok {
			return stop(reason, detail)
		}
		plan.branch = view.HeadRef
		outcome, err = openPROutcome(threads, assigns, outcomeSources{
			mapping: func() (harnessmapping.Table, error) {
				return ReadHarnessMappingAt(ctx, n.deps.Cmds, tree, mainID)
			},
			waits: func() ([]StaffWait, error) { return n.records.StaffWaits(n.active.Run) },
		})
		switch {
		case errors.Is(err, errOutcomeMapping):
			return stop(StaffStopUnreadable, staffHarnessMapping)
		case err != nil:
			return stop(StaffStopUnreadable, staffRecordsUnreadable)
		}
	}
	step := WorkflowStepNone
	if len(assigns) > 0 {
		step, _ = parseWorkflowStep(assigns[len(assigns)-1].Start.Step)
	}
	decision := runprWorkflow().Decide(step, outcome, assigns)
	switch decision.Kind {
	case TransitionEnd:
		d.kind = TransitionEnd
		return d
	case TransitionStop:
		return stop(decision.Stop, "")
	}
	plan.step = decision.Next
	if reason, detail, ok := n.route(ctx, &plan, mainID, headID); !ok {
		return stop(reason, detail)
	}
	if reason, detail, ok := n.guard(ctx, plan); !ok {
		return stop(reason, detail)
	}
	d.kind, d.plan = TransitionNext, plan
	return d
}

// startConditionsHold checks an open PR against the conditions staff
// started on: its base is main, its head is this repository's branch that
// the worktree is on, the worktree's HEAD is its head and descends from the
// head the last assignment was sent at, and it has no merge conflict.
func (n *staffNext) startConditionsHold(ctx context.Context, view staffPRView, head CommitID, assigns []Assignment) (StaffStopReason, string, bool) {
	tree := n.tree.String()
	switch {
	case !view.pr.BaseIsMain:
		return StaffStopDrift, staffBaseNotMain, false
	case view.pr.CrossRepository:
		return StaffStopDrift, staffCrossRepository, false
	}
	branch, err := n.git.Branch(ctx, tree)
	switch {
	case err != nil:
		return StaffStopUnreadable, staffBranchUnreadable, false
	case branch != view.HeadRef:
		return StaffStopDrift, staffBranchMismatch, false
	case head != view.pr.Head:
		return StaffStopDrift, staffHeadMismatch, false
	}
	if len(assigns) > 0 {
		prev := assigns[len(assigns)-1].Start.Head
		ok, err := n.git.IsAncestor(ctx, tree, prev, head.String())
		switch {
		case err != nil:
			return StaffStopUnreadable, staffGitUnreadable, false
		case !ok:
			return StaffStopDrift, staffHistory, false
		}
	}
	if view.pr.Mergeable == MergeableConflicting {
		return StaffStopConflict, "", false
	}
	return 0, "", true
}

// route runs phase 5: the step's row of C's routing table, by the class
// fixprroute decides for a step routed by class, and the command.
func (n *staffNext) route(ctx context.Context, plan *staffPlan, mainID, headID fixprroute.CommitID) (StaffStopReason, string, bool) {
	spec, ok := runprWorkflow().Step(plan.step)
	if !ok {
		return StaffStopUnreadable, "", false
	}
	routing, err := ReadRoutingAt(ctx, n.deps.Cmds, n.tree.String(), mainID)
	if err != nil {
		return StaffStopRoutingTable, staffRoutingUnreadable, false
	}
	plan.class = fixprroute.ClassUnknown
	if spec.source == RouteSourceClass {
		facts, err := fixprroute.NewPRFacts(plan.view.Number, plan.view.URL, headID, plan.view.HeadRef, plan.view.BaseRef)
		if err != nil {
			return StaffStopNoClass, fixprroute.UndecidedPRView.String(), false
		}
		result := fixprroute.Classify(ctx, n.git.fixprGit(n.tree.String()), facts, headID, mainID)
		if u := result.Undecided(); u != fixprroute.UndecidedNone {
			return StaffStopNoClass, u.String(), false
		}
		plan.class = result.Class()
	}
	if plan.key, err = spec.RouteKey(plan.class); err != nil {
		return StaffStopNoClass, "", false
	}
	if plan.route, err = routing.Route(plan.key); err != nil {
		return StaffStopRoutingTable, staffRoutingUnreadable, false
	}
	if plan.cmd, err = spec.Command(n.pr, plan.key); err != nil {
		return StaffStopUnreadable, staffCommandUnbuildable, false
	}
	return 0, "", true
}

// guard runs phase 6: the start definitions at H are the ones staff started
// with; for /fixpr, fixpr.md and runpr.md at H are C's; and the worktree
// holds no change and no index flag that hides one.
func (n *staffNext) guard(ctx context.Context, plan staffPlan) (StaffStopReason, string, bool) {
	defs, err := n.startDefs(ctx, plan.head)
	switch {
	case err != nil:
		return StaffStopDefinition, staffDefsUnreadable, false
	case defs != n.active.StartDefs:
		return StaffStopDefinition, staffDefsChanged, false
	}
	if plan.step == WorkflowStepFixpr {
		switch compareDefinitions(ctx, n.tasks, n.tree.String(), plan.head.String(), plan.main.String(), fixprDefinitionPaths...) {
		case mergemainDefSame:
		case mergemainDefDiffers:
			return StaffStopDefinition, conflictReasonDefinitionDiffers, false
		default:
			return StaffStopDefinition, conflictReasonDefinitionMissing, false
		}
	}
	if !workTreeUnchanged(ctx, n.git, n.deps.Cmds, n.tree.String()) {
		return StaffStopDefinition, staffWorkTreeDirty, false
	}
	return 0, "", true
}

// beforeSend runs phases 3 to 9 until a send is made or the call ends.
// Contract: the time waited, read again after a phase 9 that found a change
// or a busy exclusion included, counts towards staffBeforeSendWait.
func (n *staffNext) beforeSend(ctx context.Context) (StaffNextOutcome, error) {
	for {
		d := n.decide(ctx)
		switch d.kind {
		case TransitionEnd:
			return n.finishBeforeInput(ctx, d, StaffNextEnded)
		case TransitionStop:
			return n.finishBeforeInput(ctx, d, StaffNextStopped)
		}
		out, agents, err := n.awaitIdle(ctx)
		if err != nil {
			return n.recheckFailed(err)
		}
		if out != nil {
			return *out, nil
		}
		if _, ok := destination(agents, d.plan.route.Agent(), n.tree.String()); !ok {
			d.stop, d.detail = StaffStopNoPane, paneAmbiguousDetail(d.plan.step)
			return n.finishBeforeInput(ctx, d, StaffNextStopped)
		}
		res, retry, err := n.send(ctx, d.plan)
		if err != nil || !retry {
			return res, err
		}
		if n.waited >= staffBeforeSendWait {
			d.stop, d.detail = StaffStopTimeout, ""
			return n.finishBeforeInput(ctx, d, StaffNextStopped)
		}
		if err := n.sleep(ctx); err != nil {
			return StaffNextOutcome{}, err
		}
	}
}

// paneAmbiguousDetail is the detail of a no_pane stop for step: the
// runpr_merge_gate step has its own, so the human knows the /runpr can be
// run in Claude Code by hand.
func paneAmbiguousDetail(step WorkflowStep) string {
	if step == WorkflowStepRunprMergeGate {
		return staffMergeGatePaneAmbiguous
	}
	return staffPaneAmbiguous
}

// destination returns the one agent of kind that works in the worktree's
// root among agents, which hold no staff pane.
func destination(agents []Agent, kind paneinput.AgentKind, tree string) (Agent, bool) {
	var found []Agent
	for _, a := range agents {
		if a.Kind == kind && kind != paneinput.AgentUnknown && inWorktree(a.Dir, tree) {
			found = append(found, a)
		}
	}
	if len(found) != 1 {
		return Agent{}, false
	}
	return found[0], true
}

// awaitIdle runs phase 7: it waits until every agent but staff waits for
// input, and returns them. A question is a waiting_human answer, a wait
// past staffBeforeSendWait a stop. A caller recheck that fails on a Herdr
// read fewer than staffHerdrReadAttempts times in a row (pollCaller)
// decides nothing in its round: the list is not read, and only the limit
// below can end the round, as it can any round.
func (n *staffNext) awaitIdle(ctx context.Context) (*StaffNextOutcome, []Agent, error) {
	for {
		retry, err := n.pollCaller(ctx)
		if err != nil {
			return nil, nil, err
		}
		if !retry {
			n.herdrFails.reset()
			agents, err := n.workerAgents(ctx)
			if err == nil {
				if blocked := blockedPanes(agents); len(blocked) > 0 {
					out, err := n.waitHuman(ctx, staffWaitBeforeSend, nil, staffProgress{}, blocked)
					return &out, nil, err
				}
				if allWaiting(agents) && n.noBackgroundRuns(ctx, agents) {
					return nil, agents, nil
				}
			}
		}
		if n.waited >= staffBeforeSendWait {
			out, err := n.finishBeforeInput(ctx, staffDecision{stop: StaffStopTimeout}, StaffNextStopped)
			return &out, nil, err
		}
		if err := n.sleep(ctx); err != nil {
			return nil, nil, err
		}
	}
}

// finishBeforeInput ends the call before any input of an assignment was
// typed: it ends the run, removing staff-active, when no assignment of the
// run is left without its end (finishRun), under the worktree's exclusion.
// A busy exclusion leaves the records as they are, and so does a caller
// that no longer passes the ancestry check under it.
func (n *staffNext) finishBeforeInput(ctx context.Context, d staffDecision, kind StaffNextKind) (StaffNextOutcome, error) {
	held, err := n.lockWorkspace(ctx, n.records)
	if errors.Is(err, ErrWorkspaceBusy) {
		return d.outcome(kind), nil
	}
	if err != nil {
		return StaffNextOutcome{}, err
	}
	defer func() { _ = held.Close() }()
	if err := n.recheckCaller(ctx, held.WorkspaceRecords); err != nil {
		return n.recheckFailed(err)
	}
	return n.finishHeld(held, d, kind)
}

// finishHeld is finishBeforeInput with the exclusion held.
func (n *staffNext) finishHeld(held *HeldWorkspace, d staffDecision, kind StaffNextKind) (StaffNextOutcome, error) {
	out := d.outcome(kind)
	result, stop := staffRunEnded, (*StaffStopReason)(nil)
	if kind == StaffNextStopped {
		result, stop = staffRunStopped, &d.stop
	}
	released, err := n.finishRun(held, result, stop)
	out.Released = released
	return out, err
}

// finishRun writes the run's end and removes staff-active. Contract: it does
// so only when staff-active, read again under the exclusion held, names this
// call's run and no assignment of the run is without its end; otherwise it
// writes nothing and reports false. A run end written by an earlier attempt
// is kept.
func (n *staffNext) finishRun(held *HeldWorkspace, result string, stop *StaffStopReason) (bool, error) {
	state, active, err := held.StaffActive()
	if err != nil || state != StaffActivePresent || active.Run != n.active.Run {
		return false, nil
	}
	assigns, err := held.Assignments(n.active.Run)
	if err != nil || slices.ContainsFunc(assigns, func(a Assignment) bool { return a.End == nil }) {
		return false, nil
	}
	if err := finishStaffRun(held, *active, result, stop, n.deps.Now()); err != nil {
		return false, err
	}
	return true, nil
}

// finishStaffRun writes active's run end and then removes staff-active, so a
// run removed always keeps its reason.
func finishStaffRun(held *HeldWorkspace, active StaffActiveRecord, result string, stop *StaffStopReason, now time.Time) error {
	rec := StaffRunEnd{Version: staffRecordVersion, Run: active.Run, PR: active.PR, Result: result, At: now.UTC()}
	if stop != nil {
		name := stop.Name()
		rec.Stop = &name
	}
	if err := held.CreateStaffRunEnd(rec); err != nil && !errors.Is(err, privatefile.ErrExist) {
		return err
	}
	return held.RemoveStaffActive()
}

// waitHuman writes the wait record of a waiting_human answer and returns
// the answer. assignment, session, and inputs are those of the assignment
// whose end was waited for, nil and empty before a send. A caller that no
// longer passes the ancestry check under the exclusion writes nothing.
func (n *staffNext) waitHuman(ctx context.Context, phase string, assignment *int, prog staffProgress, blocked []string) (StaffNextOutcome, error) {
	held, err := n.lockWorkspace(ctx, n.records)
	if err != nil {
		return StaffNextOutcome{}, fmt.Errorf("the wait record cannot be written: %w", err)
	}
	defer func() { _ = held.Close() }()
	if err := n.recheckCaller(ctx, held.WorkspaceRecords); err != nil {
		return n.recheckFailed(err)
	}
	assigns, err := held.Assignments(n.active.Run)
	if err != nil {
		return StaffNextOutcome{}, err
	}
	waits, err := held.StaffWaits(n.active.Run)
	if err != nil {
		return StaffNextOutcome{}, err
	}
	seq, last := 1, 0
	if len(waits) > 0 {
		seq = waits[len(waits)-1].Seq + 1
	}
	if len(assigns) > 0 {
		last = assigns[len(assigns)-1].Start.Seq
	}
	inputs := prog.inputs
	if inputs == nil {
		inputs = []string{}
	}
	w := StaffWait{
		Version: staffRecordVersion, Run: n.active.Run, Seq: seq, Phase: phase, MaxAssignment: last,
		Assignment: assignment, Session: prog.session, Inputs: inputs,
		WaitedMillis: n.waited.Milliseconds(), CreatedAt: n.deps.Now().UTC(),
	}
	if err := held.CreateStaffWait(w); err != nil {
		return StaffNextOutcome{}, fmt.Errorf("the wait record cannot be written: %w", err)
	}
	out := StaffNextOutcome{Kind: StaffNextWaitingHuman, WaitingPanes: blocked}
	if assignment != nil {
		out.Assignment = *assignment
	}
	return out, nil
}

// send runs phase 9 under the worktree's exclusion and, when the command
// started, phases 11 and 12. retry is true, with nothing typed and nothing
// written, when the exclusion is busy or a reading changed since phases 3
// to 8 read it.
func (n *staffNext) send(ctx context.Context, plan staffPlan) (StaffNextOutcome, bool, error) {
	held, err := n.records.Lock()
	if errors.Is(err, ErrWorkspaceBusy) {
		return StaffNextOutcome{}, true, nil
	}
	if err != nil {
		return StaffNextOutcome{}, false, err
	}
	open := true
	release := func() {
		if open {
			_ = held.Close()
			open = false
		}
	}
	defer release()
	if err := n.recheckCaller(ctx, held.WorkspaceRecords); err != nil {
		out, err := n.recheckFailed(err)
		return out, false, err
	}
	stopHeld := func(d staffDecision, reason StaffStopReason, detail string) (StaffNextOutcome, bool, error) {
		d.stop, d.detail = reason, detail
		out, err := n.finishHeld(held, d, StaffNextStopped)
		return out, false, err
	}
	base := staffDecision{state: prStateName(plan.view.State), head: plan.view.pr.Head.String(), threads: &plan.threads}
	if reason, ok := chiefSendsSettled(held); !ok {
		return stopHeld(base, StaffStopUnknownSend, reason)
	}
	d := n.decide(ctx)
	// The readings of phases 3 to 6 and of the panes below can take as
	// long as their limits: the caller is checked again after them, right
	// before what the call writes or types.
	if err := n.recheckCaller(ctx, held.WorkspaceRecords); err != nil {
		out, err := n.recheckFailed(err)
		return out, false, err
	}
	switch d.kind {
	case TransitionEnd:
		out, err := n.finishHeld(held, d, StaffNextEnded)
		return out, false, err
	case TransitionStop:
		return stopHeld(d, d.stop, d.detail)
	}
	if !d.plan.same(plan) {
		return StaffNextOutcome{}, true, nil
	}
	agents, ok := n.readyToSend(ctx, plan)
	if !ok {
		return StaffNextOutcome{}, true, nil
	}
	dest, reason, detail, ok := n.checkedDestination(ctx, held, agents, plan)
	if err := n.recheckCaller(ctx, held.WorkspaceRecords); err != nil {
		out, err := n.recheckFailed(err)
		return out, false, err
	}
	if !ok {
		return stopHeld(d, reason, detail)
	}
	start, err := n.assignmentStart(held, plan, dest)
	if err != nil {
		return stopHeld(d, StaffStopUnreadable, staffRecordsUnreadable)
	}
	ws := TaskWorkspace{ID: n.wsID, Worktree: n.tree.String(), Tree: n.tree, Agents: agents}
	if plan.route.Agent() == paneinput.AgentClaudeCode {
		// A report that cannot be kept is a lost nicety, not a reason to
		// stop the workflow.
		_ = keepPaneReport(n.deps, ws, plan.view.pr)
	}
	writer, err := NewStaffPaneWriter(n.deps.Cmds, n.caller, n.wsID)
	if err != nil {
		return stopHeld(d, StaffStopUnreadable, NotSentUnreadable.String())
	}
	rec, err := newStaffSendRecorder(held, start, n.deps.Now)
	if err != nil {
		return StaffNextOutcome{}, false, err
	}
	sc := sendContext{deps: n.deps, herdr: n.herdr, held: held, ws: ws}
	if plan.route.Agent() == paneinput.AgentClaudeCode {
		// The human input was checked in dest's session: the send clears
		// that session only, never one started since.
		sc.fixprSession = dest.Session
	}
	res := sc.sendCommandWith(ctx, plan.cmd, plan.route, sendOptions{recorder: rec, writer: writer, commandStartWait: staffCommandStartWait, checkEffort: true})
	out := StaffNextOutcome{
		Step: plan.step, Pane: dest.Pane.String(), Agent: plan.route.Agent(), Model: start.Model, Effort: start.Effort,
		Assignment: start.Seq, PRState: d.state, Head: d.head, Threads: d.threads,
	}
	return n.afterSend(ctx, held, release, rec, start, d, out, res)
}

// readyToSend reads phase 7's and phase 8's conditions again under the
// exclusion (phase 9): every agent but staff waits for input with no
// background run left, and the destination's kind has exactly one pane. It
// returns the agents, or false when a condition changed since it was read,
// in which case the call goes back to phase 3, as design 3.10 phase 9 says,
// rather than ending the run.
func (n *staffNext) readyToSend(ctx context.Context, plan staffPlan) ([]Agent, bool) {
	agents, err := n.workerAgents(ctx)
	if err != nil || !allWaiting(agents) || !n.noBackgroundRuns(ctx, agents) {
		return nil, false
	}
	if _, one := destination(agents, plan.route.Agent(), n.tree.String()); !one {
		return nil, false
	}
	return agents, true
}

// checkedDestination returns the one destination pane of plan among agents
// and checks it for human input (phase 8 and phase 9's reading of it), or
// the reason the send stops.
func (n *staffNext) checkedDestination(ctx context.Context, held *HeldWorkspace, agents []Agent, plan staffPlan) (Agent, StaffStopReason, string, bool) {
	dest, ok := destination(agents, plan.route.Agent(), n.tree.String())
	if !ok {
		return Agent{}, StaffStopNoPane, paneAmbiguousDetail(plan.step), false
	}
	reason, detail, ok := n.humanInputChecked(ctx, held.WorkspaceRecords, dest)
	return dest, reason, detail, ok
}

// afterSend goes on from what the send of start did: a command that started
// is waited on outside the worktree's exclusion (release ends it); a send
// refused before its first input because the pane did not accept input yet
// is tried again; a send refused otherwise stops and, with no assignment
// left open, ends the run; a send that failed after an input stops with
// every record left as it is.
func (n *staffNext) afterSend(ctx context.Context, held *HeldWorkspace, release func(), rec *staffSendRecorder, start AssignmentStart, d staffDecision, out StaffNextOutcome, res ActionResult) (StaffNextOutcome, bool, error) {
	switch res.Outcome {
	case OutcomeSent:
		release()
		session, hasSession := rec.Session()
		prog := staffProgress{inputs: rec.Inputs()}
		if hasSession {
			prog.session = &session
		}
		// The wait for the end starts here: the time waited before the
		// send counts against the before-send limit only.
		n.waited = 0
		ended, err := n.awaitEnd(ctx, start, prog)
		return ended, false, err
	case OutcomeNotSent:
		if !rec.Begun() && (res.Reason == NotSentNotAccepting || res.Reason == NotSentPaneChanged) {
			return StaffNextOutcome{}, true, nil
		}
		reason := staffStopOfNotSent(res.Reason)
		finished, err := n.finishHeld(held, staffDecision{stop: reason, detail: res.Reason.String(), state: d.state, head: d.head, threads: d.threads}, StaffNextStopped)
		finished.Step, finished.Pane, finished.Agent, finished.Model, finished.Effort = out.Step, out.Pane, out.Agent, out.Model, out.Effort
		if rec.Begun() {
			finished.Assignment = start.Seq
		}
		return finished, false, err
	default:
		out.Kind, out.Stop, out.Detail = StaffNextStopped, staffStopOfFailed(res), res.Reason.String()
		return out, false, nil
	}
}

// staffStopOfFailed names the stop of a send that failed after an input was
// typed: a model or an effort not confirmed, a command that did not start,
// and otherwise a send whose arrival is unknown.
func staffStopOfFailed(res ActionResult) StaffStopReason {
	switch {
	case res.Reason == NotSentModelMismatch || res.Reason == NotSentEffortMismatch || res.Reason == NotSentNoTranscript:
		return StaffStopModelOrEffort
	case res.Step == StepCommand && res.Reason == NotSentNoStep:
		return StaffStopNotStarted
	default:
		return StaffStopUnknownSend
	}
}

// assignmentStart builds the start record of the next assignment of the
// run, numbered after the run's last one.
func (n *staffNext) assignmentStart(held *HeldWorkspace, plan staffPlan, dest Agent) (AssignmentStart, error) {
	assigns, err := held.Assignments(n.active.Run)
	if err != nil {
		return AssignmentStart{}, err
	}
	seq := 1
	if len(assigns) > 0 {
		seq = assigns[len(assigns)-1].Start.Seq + 1
	}
	model, err := plan.route.ModelText()
	if err != nil {
		return AssignmentStart{}, err
	}
	effort, err := plan.route.EffortText()
	if err != nil {
		return AssignmentStart{}, err
	}
	kind, _, err := plan.cmd.Parts()
	if err != nil {
		return AssignmentStart{}, err
	}
	pr := prNumberInt(n.pr)
	start := AssignmentStart{
		Version: staffRecordVersion, Run: n.active.Run, Seq: seq, Workflow: WorkflowRunpr.Name(), Step: plan.step.Name(),
		Branch: plan.branch, PR: &pr, Command: kind.Name(), Pane: dest.Pane.String(), Agent: agentLabel(plan.route.Agent()),
		Model: model, Effort: effort, Head: plan.head.String(), Threads: plan.threads,
	}
	if plan.step == WorkflowStepFixpr {
		class := plan.class.String()
		start.Class = &class
	}
	return start, nil
}

// humanInputChecked runs the human input check of phase 9 on the
// destination: a Claude Code pane whose session is the one staff's last
// assignment to the pane confirmed must hold only that assignment's command
// as human input; any other session must hold no human input after its last
// task command. An OpenCode pane is not read.
func (n *staffNext) humanInputChecked(ctx context.Context, records WorkspaceRecords, dest Agent) (StaffStopReason, string, bool) {
	if dest.Kind != paneinput.AgentClaudeCode {
		return 0, "", true
	}
	path, err := transcriptPath(n.deps.Env, dest.Dir, dest.Session)
	if err != nil {
		return StaffStopUnreadable, staffTranscript, false
	}
	data, err := readCompleteTranscript(ctx, n.deps.Sleep, path, sessionTranscriptLimit)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return 0, "", true
	case err != nil:
		return StaffStopUnreadable, staffTranscript, false
	}
	start, err := lastAssignmentOfSession(records, dest.Pane, dest.Session)
	if err != nil {
		return StaffStopUnreadable, staffRecordsUnreadable, false
	}
	if start != nil {
		kind, arg, err := assignmentCommand(*start)
		if err != nil {
			return StaffStopUnreadable, staffRecordsUnreadable, false
		}
		switch matchStaffSessionInputs(data, kind, arg) {
		case StaffSessionInputOnlyStaff:
			return 0, "", true
		case StaffSessionInputOther:
			return StaffStopHumanInput, "", false
		default:
			return StaffStopUnreadable, staffTranscript, false
		}
	}
	switch readStaffRunningCommand(data).input {
	case LaterInputNone, LaterInputNoTaskEmpty, LaterInputNoTranscript:
		return 0, "", true
	case LaterInputAfter, LaterInputNoTaskInput:
		return StaffStopHumanInput, "", false
	default:
		return StaffStopUnreadable, staffTranscript, false
	}
}

// lastAssignmentOfSession returns the start of the latest assignment of any
// run sent to pane whose end recorded session as the session /clear gave
// it, or nil when there is none.
func lastAssignmentOfSession(records WorkspaceRecords, pane PaneID, session string) (*AssignmentStart, error) {
	all, err := records.allAssignments()
	if err != nil {
		return nil, err
	}
	var found *AssignmentStart
	for i, a := range all {
		if a.End == nil || a.End.Session == nil || *a.End.Session != session || a.Start.Pane != pane.String() {
			continue
		}
		if found == nil || a.Start.SentAt.After(found.SentAt) {
			found = &all[i].Start
		}
	}
	return found, nil
}

// assignmentCommand rebuilds, from an assignment's start, the command staff
// typed: its kind and argument.
func assignmentCommand(start AssignmentStart) (paneinput.CommandKind, string, error) {
	step, ok := parseWorkflowStep(start.Step)
	if !ok {
		return paneinput.CommandUnknown, "", fmt.Errorf("%w: step %q", errRecord, start.Step)
	}
	spec, ok := runprWorkflow().Step(step)
	if !ok || start.PR == nil {
		return paneinput.CommandUnknown, "", fmt.Errorf("%w: step or PR", errRecord)
	}
	class := fixprroute.ClassUnknown
	if start.Class != nil {
		if class, ok = parseFixprClass(*start.Class); !ok {
			return paneinput.CommandUnknown, "", fmt.Errorf("%w: class", errRecord)
		}
	}
	key, err := spec.RouteKey(class)
	if err != nil {
		return paneinput.CommandUnknown, "", err
	}
	pr, err := fixprguard.ParsePRNumber(strconv.Itoa(*start.PR))
	if err != nil {
		return paneinput.CommandUnknown, "", err
	}
	cmd, err := spec.Command(pr, key)
	if err != nil {
		return paneinput.CommandUnknown, "", err
	}
	return cmd.Parts()
}

// awaitEnd runs phase 11 for the assignment start, then phase 12. Contract:
// it never reads the worktree's branch or HEAD; a question is a
// waiting_human answer whose wait record keeps prog; a wait past the step's
// limit, a pane gone, and a Herdr list that cannot be read in
// staffHerdrReadAttempts poll rounds in a row stop with every record left as
// it is. A round whose caller recheck failed on a Herdr read
// (pollCaller), or whose list read failed, before that limit decides
// nothing: it reads no list (or uses none), writes nothing, and goes on to
// the limit check and the next round.
func (n *staffNext) awaitEnd(ctx context.Context, start AssignmentStart, prog staffProgress) (StaffNextOutcome, error) {
	step, _ := parseWorkflowStep(start.Step)
	// The step's declared wait; a step the workflow does not declare has
	// none, so its wait stops at the first limit check.
	spec, _ := runprWorkflow().Step(step)
	limit := spec.wait
	described := func(o StaffNextOutcome) StaffNextOutcome {
		o.Step, o.Pane, o.Assignment, o.Model, o.Effort = step, start.Pane, start.Seq, start.Model, start.Effort
		o.Agent = agentKindOf(start.Agent)
		return o
	}
	for {
		retry, err := n.pollCaller(ctx)
		if err != nil {
			out, err := n.recheckFailed(err)
			return described(out), err
		}
		if !retry {
			agents, err := n.workerAgents(ctx)
			if err != nil {
				// The round decides nothing from a list it could not read; the
				// third failure in a row stops with the kind of this one.
				n.herdrFails.last = herdrFailureOf(err)
				if n.herdrFails.fail() {
					return described(n.keep(StaffStopUnreadable, n.herdrFails.last.detail())), nil
				}
			} else {
				n.herdrFails.reset()
				if blocked := blockedPanes(agents); len(blocked) > 0 {
					seq := start.Seq
					out, err := n.waitHuman(ctx, staffWaitAssignmentEnd, &seq, prog, blocked)
					return described(out), err
				}
				i := slices.IndexFunc(agents, func(a Agent) bool { return a.Pane.String() == start.Pane })
				if i < 0 {
					return described(n.keep(StaffStopUnreadable, staffPaneGone)), nil
				}
				dest := agents[i]
				if prog.session != nil && dest.Session != *prog.session {
					return described(n.keep(StaffStopHumanInput, staffSessionChanged)), nil
				}
				if (dest.Status == AgentIdle || dest.Status == AgentDone) && n.backgroundSettled(ctx, dest) && n.stillWaiting(ctx, dest) {
					break
				}
			}
		}
		if n.waited >= limit {
			return described(n.keep(StaffStopTimeout, "")), nil
		}
		if err := n.sleep(ctx); err != nil {
			return StaffNextOutcome{}, err
		}
	}
	out, err := n.result(ctx, step, start, prog)
	return described(out), err
}

// backgroundSettled reports whether the destination agent, waiting for
// input, has no background run of its session left. Contract: a Claude Code
// session counts as settled only when its transcript reads
// BackgroundRunsNone, and an OpenCode session only when its pane shows a
// prompt screen whose path line reads BackgroundRunsNone; anything missing
// or unreadable, a run left, or another agent is not settled, so the wait
// goes on to its limit.
func (n *staffNext) backgroundSettled(ctx context.Context, dest Agent) bool {
	switch dest.Kind {
	case paneinput.AgentClaudeCode, paneinput.AgentOpenCode:
		runs, _ := n.backgroundOf(ctx, dest)
		return runs == BackgroundRunsNone
	default:
		return false
	}
}

// noBackgroundRuns reports whether no agent of agents, all waiting for
// input, has a background run of its session left, before a send (phases 7
// and 9). Contract: a Claude Code or OpenCode agent counts as settled when
// its session reads BackgroundRunsNone or has no conversation yet (no
// transcript, or OpenCode's new session screen); one whose session is
// unreadable or has a run left is not, so the wait before a send goes on to
// its limit. An agent of another kind, whose runs cannot be read and to
// which staff never sends, counts by its state alone.
func (n *staffNext) noBackgroundRuns(ctx context.Context, agents []Agent) bool {
	for _, a := range agents {
		switch a.Kind {
		case paneinput.AgentClaudeCode, paneinput.AgentOpenCode:
			if runs, fresh := n.backgroundOf(ctx, a); !fresh && runs != BackgroundRunsNone {
				return false
			}
		}
	}
	return true
}

// backgroundOf reads the background runs of a Claude Code or OpenCode
// agent's session, and whether the session has no conversation yet: a
// Claude Code session without a transcript, or an OpenCode pane showing a
// new session. A reading that fails is BackgroundRunsUnreadable.
func (n *staffNext) backgroundOf(ctx context.Context, a Agent) (BackgroundRuns, bool) {
	if a.Kind == paneinput.AgentOpenCode {
		raw, err := n.herdr.Screen(ctx, a.Pane, ScreenVisible)
		if err != nil {
			return BackgroundRunsUnreadable, false
		}
		screen := readScreen(a.Kind, raw)
		if screen.Kind != ScreenPrompt {
			return BackgroundRunsUnreadable, false
		}
		return screen.OpenCodeBackground, screen.NewSession
	}
	path, err := transcriptPath(n.deps.Env, a.Dir, a.Session)
	if err != nil {
		return BackgroundRunsUnreadable, false
	}
	data, err := readCompleteTranscript(ctx, n.deps.Sleep, path, sessionTranscriptLimit)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return BackgroundRunsUnreadable, true
	case err != nil:
		return BackgroundRunsUnreadable, false
	}
	return readBackgroundRuns(data), false
}

// stillWaiting reads the destination agent again after its background runs
// were read as settled. Contract: the end stands only when the agent is
// still the same session waiting for input at the same state; a run's end
// notification that made the agent start working between the readings, or
// a reading that fails, leaves the end unread for the next poll.
func (n *staffNext) stillWaiting(ctx context.Context, dest Agent) bool {
	a, err := n.herdr.Agent(ctx, dest.Pane)
	if err != nil {
		return false
	}
	return a.Session == dest.Session && a.StateChangeSeq == dest.StateChangeSeq && (a.Status == AgentIdle || a.Status == AgentDone)
}

// agentKindOf returns the agent kind an assignment record names.
func agentKindOf(label string) paneinput.AgentKind {
	for _, k := range []paneinput.AgentKind{paneinput.AgentClaudeCode, paneinput.AgentOpenCode} {
		if agentLabel(k) == label {
			return k
		}
	}
	return paneinput.AgentUnknown
}

// harnessOfAgent is the Harness cell of the "Harness model mapping" table
// for each agent staff sends to. staff never sends to Antigravity, so it has
// no entry.
var harnessOfAgent = map[paneinput.AgentKind]string{
	paneinput.AgentClaudeCode: agentCellClaudeCode,
	paneinput.AgentOpenCode:   agentCellOpenCode,
}

// The merge gate's roles, whose worker the agent of an assignment must be
// able to launch for a /runpr there to run the merge gate.
var mergeGateRoles = []harnessmapping.Role{harnessmapping.RoleCrossCheck, harnessmapping.RoleCrossCheckLight}

// errOutcomeMapping and errOutcomeRecords report what openPROutcome could
// not read: the Harness model mapping table, or the run's records (an
// assignment's agent of no harness, or the wait records).
var (
	errOutcomeMapping = errors.New("the Harness model mapping table cannot be read")
	errOutcomeRecords = errors.New("the staff records cannot be read for the outcome")
)

// outcomeSources reads what openPROutcome needs only for an open PR with no
// thread after an assignment: origin/main's Harness model mapping table and
// the run's wait records.
type outcomeSources struct {
	mapping func() (harnessmapping.Table, error)
	waits   func() ([]StaffWait, error)
}

// openPROutcome decides the outcome of an open PR with threads unresolved
// threads, after the run's assignments assigns. Contract: decide and result
// both call it, so they decide alike from the same inputs.
//   - threads > 0 is AssignmentOutcomeThreads;
//   - no assignment (the start of a run), or a last assignment sent to an
//     agent whose harness can launch the merge gate's worker of both roles
//     (each role's row is in the table and its Launch is not none), is
//     AssignmentOutcomeNoThreads;
//   - otherwise, a wait record of the assignment_end phase for the last
//     assignment's number (staff stopped on a question during it) is
//     AssignmentOutcomeNoThreads, and none is
//     AssignmentOutcomeNoThreadsUnasked.
//
// A table that cannot be read is errOutcomeMapping; an agent of no harness
// and wait records that cannot be read are errOutcomeRecords. The worker's
// report is never read.
func openPROutcome(threads int, assigns []Assignment, src outcomeSources) (AssignmentOutcome, error) {
	if threads > 0 {
		return AssignmentOutcomeThreads, nil
	}
	if len(assigns) == 0 {
		return AssignmentOutcomeNoThreads, nil
	}
	last := assigns[len(assigns)-1].Start
	harness, ok := harnessOfAgent[agentKindOf(last.Agent)]
	if !ok {
		return AssignmentOutcomeUnreadable, fmt.Errorf("%w: the agent of assignment %d", errOutcomeRecords, last.Seq)
	}
	table, err := src.mapping()
	if err != nil {
		return AssignmentOutcomeUnreadable, fmt.Errorf("%w: %w", errOutcomeMapping, err)
	}
	launchesBoth := true
	for _, role := range mergeGateRoles {
		if row, ok := table.Find(harness, role); !ok || row.Launch == harnessmapping.LaunchNone {
			launchesBoth = false
		}
	}
	if launchesBoth {
		return AssignmentOutcomeNoThreads, nil
	}
	waits, err := src.waits()
	if err != nil {
		return AssignmentOutcomeUnreadable, fmt.Errorf("%w: %w", errOutcomeRecords, err)
	}
	for _, w := range waits {
		if w.Phase == staffWaitAssignmentEnd && w.Assignment != nil && *w.Assignment == last.Seq {
			return AssignmentOutcomeNoThreads, nil
		}
	}
	return AssignmentOutcomeNoThreadsUnasked, nil
}

// result runs phase 12: it reads the PR, decides the outcome and what the
// workflow does next, writes the assignment's end, and ends or stops the
// run when the workflow says so. Contract: an item it cannot read is kept
// as null in the end, and an outcome it cannot read stops as unreadable; a
// caller that no longer passes the ancestry check under the exclusion
// writes nothing.
func (n *staffNext) result(ctx context.Context, step WorkflowStep, start AssignmentStart, prog staffProgress) (StaffNextOutcome, error) {
	out := StaffNextOutcome{}
	inputs := prog.inputs
	if inputs == nil {
		inputs = []string{}
	}
	end := AssignmentEnd{Version: staffRecordVersion, Run: start.Run, Seq: start.Seq, Session: prog.session, Inputs: inputs}
	outcome := AssignmentOutcomeUnreadable
	// openThreads is the unresolved thread count of a PR read as open; the
	// outcome of an open PR is decided under the exclusion, from the
	// assignments read there.
	var openThreads *int
	if view, err := n.readPR(ctx, n.pr); err == nil {
		state, head := prStateName(view.State), view.pr.Head.String()
		end.State, end.Head = &state, &head
		out.PRState, out.Head = state, head
		switch view.State {
		case PRStateMerged:
			outcome = AssignmentOutcomeMerged
		case PRStateClosed:
			outcome = AssignmentOutcomeClosed
		default:
			if threads, err := n.git.ReadUnresolvedThreads(ctx, n.tree.String(), n.pr); err == nil {
				end.Threads, out.Threads = &threads, &threads
				openThreads = &threads
			}
		}
	}
	held, err := n.lockWorkspace(ctx, n.records)
	if err != nil {
		return StaffNextOutcome{}, fmt.Errorf("the assignment's end cannot be written: %w", err)
	}
	defer func() { _ = held.Close() }()
	if err := n.recheckCaller(ctx, held.WorkspaceRecords); err != nil {
		return n.recheckFailed(err)
	}
	assigns, err := held.Assignments(n.active.Run)
	switch {
	case err != nil:
		outcome = AssignmentOutcomeUnreadable
	case openThreads != nil:
		// origin/main is not fetched here: the table is read from the
		// commit refs/remotes/origin/main resolves to now, and decide reads
		// it again after its fetch before anything is sent.
		tree := n.tree.String()
		if outcome, err = openPROutcome(*openThreads, assigns, outcomeSources{
			mapping: func() (harnessmapping.Table, error) {
				mainID, err := fixprroute.ResolveOriginMain(ctx, n.git.fixprGit(tree))
				if err != nil {
					return harnessmapping.Table{}, err
				}
				return ReadHarnessMappingAt(ctx, n.deps.Cmds, tree, mainID)
			},
			waits: func() ([]StaffWait, error) { return held.StaffWaits(n.active.Run) },
		}); err != nil {
			outcome = AssignmentOutcomeUnreadable
		}
	}
	decision := runprWorkflow().Decide(step, outcome, assigns)
	if outcome == AssignmentOutcomeUnreadable {
		decision = WorkflowDecision{Kind: TransitionStop, Stop: StaffStopUnreadable}
		stop := StaffStopUnreadable.Name()
		end.Result, end.Stop = assignmentResultStopped, &stop
	} else {
		name := outcome.Name()
		end.Result, end.Outcome = assignmentResultOutcome, &name
		out.Outcome = outcome
	}
	next := staffNextStop
	switch decision.Kind {
	case TransitionNext:
		next = decision.Next.Name()
	case TransitionEnd:
		next = staffNextEnd
	}
	end.Next = &next
	end.EndedAt = n.deps.Now().UTC()
	if err := held.EndAssignment(end); err != nil {
		return StaffNextOutcome{}, fmt.Errorf("the assignment's end cannot be written: %w", err)
	}
	d := staffDecision{state: out.PRState, head: out.Head, threads: out.Threads, stop: decision.Stop}
	var finished StaffNextOutcome
	switch decision.Kind {
	case TransitionNext:
		out.Kind = StaffNextAssigned
		return out, nil
	case TransitionEnd:
		finished, err = n.finishHeld(held, d, StaffNextEnded)
	default:
		finished, err = n.finishHeld(held, d, StaffNextStopped)
	}
	finished.Outcome = out.Outcome
	return finished, err
}

// StaffReleaseOutcome is what staff-release did: whether it released the
// worktree, why not when it did not, and the panes that kept it from doing
// so.
type StaffReleaseOutcome struct {
	Released bool
	Reason   string
	Panes    []string
}

// staffRecordsRead is what staff-release read of staff-active and the staff
// pane record, compared again under the worktree's exclusion.
type staffRecordsRead struct {
	state    StaffActiveState
	run      string
	hasPane  bool
	pane     PaneID
	panePGID int64
}

// readStaffRecords reads staff-active and the staff pane record; either one
// unreadable is an error.
func readStaffRecords(records WorkspaceRecords) (staffRecordsRead, error) {
	state, active, err := records.StaffActive()
	if state == StaffActiveUnreadable {
		if err == nil {
			err = fmt.Errorf("%w: %s", errRecord, staffActiveFile)
		}
		return staffRecordsRead{}, err
	}
	read := staffRecordsRead{state: state}
	if active != nil {
		read.run = active.Run
	}
	paneRec, err := records.StaffPane()
	if err != nil {
		return staffRecordsRead{}, err
	}
	if paneRec != nil {
		read.hasPane, read.pane, read.panePGID = true, paneRec.Pane, paneRec.PGID
	}
	return read, nil
}

// StaffRelease releases the worktree from staff (the design, 3.9).
// Contract: the ancestry check runs first and its refusal writes nothing; a
// worktree with no staff record to release is answered nothing_to_release
// after it, with nothing created; it releases only while it holds the staff
// exclusion, every agent but the caller waits for input, and the records
// read again under the worktree's exclusion are the ones read before; it
// writes the staff pane record first, then the ends of the assignments left
// without one and the run's end, and removes staff-active last.
func StaffRelease(ctx context.Context, deps Deps) (StaffReleaseOutcome, error) {
	c, err := newStaffCall(ctx, deps)
	if err != nil {
		return StaffReleaseOutcome{}, err
	}
	records, ok, err := deps.Store.existingRecords(c.tree)
	if err != nil {
		return StaffReleaseOutcome{}, refuseAncestry(AncestryUnverifiable, "the worktree's records cannot be read: %v", err)
	}
	// The records are read before the caller is checked against them, and
	// releaseHeld compares them with those it reads under the worktree's
	// exclusion: a run started or released in between is never released
	// by a check of another run's pane. A worktree without a records
	// directory is read as the empty directory it would be, so its caller
	// is checked all the same and nothing is created.
	before, nothing := staffRecordsRead{}, true
	if ok {
		if before, nothing, err = readReleasable(records); err != nil {
			return StaffReleaseOutcome{}, refuseAncestry(AncestryUnverifiable, "%v", err)
		}
	} else {
		records = deps.Store.absentRecords(c.tree)
	}
	panes, err := c.herdr.panes(ctx)
	if err != nil {
		return StaffReleaseOutcome{}, refuseAncestry(AncestryUnverifiable, "herdr pane list: %v", err)
	}
	wsID, err := c.releaseWorkspace(records, panes)
	if err != nil {
		return StaffReleaseOutcome{}, err
	}
	caller, err := checkStaffReleaseCaller(ctx, c.anc, records, wsID)
	if err != nil {
		return StaffReleaseOutcome{}, asStaffRefusal(err)
	}
	if nothing {
		return StaffReleaseOutcome{Reason: staffNothingToRelease}, nil
	}
	lock, err := records.lockStaffNext()
	if err != nil {
		return StaffReleaseOutcome{}, err
	}
	defer func() { _ = lock.Close() }()
	agents, err := c.herdr.Agents(ctx)
	if err != nil {
		return StaffReleaseOutcome{Reason: staffHerdrUnreadable}, nil
	}
	if busy := notWaiting(agents, wsID, caller.Process().pane); len(busy) > 0 {
		return StaffReleaseOutcome{Reason: staffAgentsNotWaiting, Panes: busy}, nil
	}
	held, err := c.lockWorkspace(ctx, records)
	if errors.Is(err, ErrWorkspaceBusy) {
		return StaffReleaseOutcome{Reason: staffWorkspaceBusy}, nil
	}
	if err != nil {
		return StaffReleaseOutcome{}, err
	}
	defer func() { _ = held.Close() }()
	return c.releaseHeld(held, before, caller)
}

// notWaiting returns the agents of the workspace wsID, other than the one in
// pane, that do not wait for input.
func notWaiting(agents []Agent, wsID string, pane PaneID) []string {
	var busy []string
	for _, a := range agents {
		if a.Workspace == wsID && a.Pane != pane && a.Status != AgentIdle && a.Status != AgentDone {
			busy = append(busy, a.Pane.String())
		}
	}
	return busy
}

// readReleasable reads the staff records staff-release checks the caller
// against, and whether there is nothing to release: no staff-active, no
// staff pane record, and no assignment without its end.
func readReleasable(records WorkspaceRecords) (staffRecordsRead, bool, error) {
	read, err := readStaffRecords(records)
	if err != nil || read.state != StaffActiveNone || read.hasPane {
		return read, false, err
	}
	all, err := records.allAssignments()
	if err != nil {
		return read, false, err
	}
	return read, !slices.ContainsFunc(all, func(a Assignment) bool { return a.End == nil }), nil
}

// releaseHeld is the part of staff-release under the worktree's exclusion.
func (c *staffCall) releaseHeld(held *HeldWorkspace, before staffRecordsRead, caller staffCaller) (StaffReleaseOutcome, error) {
	now := c.deps.Now()
	after, err := readStaffRecords(held.WorkspaceRecords)
	if err != nil || after != before {
		return StaffReleaseOutcome{Reason: staffRecordsChanged}, nil
	}
	if caller.ViaShell() {
		err = held.RemoveStaffPane()
	} else {
		process := caller.Process()
		err = held.ReplaceStaffPane(StaffPaneRecord{Version: staffRecordVersion, Pane: process.pane, PGID: process.pgid, WrittenAt: now.UTC()})
	}
	if err != nil {
		return StaffReleaseOutcome{}, err
	}
	if err := closeUnfinishedAssignments(held, now); err != nil {
		return StaffReleaseOutcome{}, err
	}
	if before.state == StaffActivePresent {
		_, active, err := held.StaffActive()
		if err != nil || active == nil {
			return StaffReleaseOutcome{}, fmt.Errorf("%w: %s", errRecord, staffActiveFile)
		}
		if err := finishStaffRun(held, *active, staffRunReleased, nil, now); err != nil {
			return StaffReleaseOutcome{}, err
		}
	}
	return StaffReleaseOutcome{Released: true}, nil
}

// closeUnfinishedAssignments writes a released end for every assignment of
// any run without one, with the session and inputs of the valid wait record
// that waited on its end, when there is one.
func closeUnfinishedAssignments(held *HeldWorkspace, now time.Time) error {
	runs, err := held.assignmentRuns()
	if err != nil {
		return err
	}
	for _, run := range runs {
		assigns, err := held.Assignments(run)
		if err != nil {
			return err
		}
		waits, err := held.StaffWaits(run)
		if err != nil {
			return err
		}
		wait := resumableStaffWait(assigns, waits)
		for _, a := range assigns {
			if a.End != nil {
				continue
			}
			end := AssignmentEnd{Version: staffRecordVersion, Run: run, Seq: a.Start.Seq, EndedAt: now.UTC(), Inputs: []string{}, Result: assignmentResultReleased}
			if wait != nil && wait.Phase == staffWaitAssignmentEnd && *wait.Assignment == a.Start.Seq {
				end.Session, end.Inputs = wait.Session, wait.Inputs
			}
			if err := held.EndAssignment(end); err != nil && !errors.Is(err, privatefile.ErrExist) {
				return err
			}
		}
	}
	return nil
}

// releaseWorkspace returns the workspace staff-release works on: the
// recorded staff pane's, when Herdr lists that pane, else the one workspace
// whose panes work in the worktree's root. A listed recorded pane that does
// not work in the worktree's root, as when its ID was given to a pane of
// another worktree, is refused, as staff-next refuses it.
func (c *staffCall) releaseWorkspace(records WorkspaceRecords, panes []listedPane) (string, error) {
	recorded, err := recordedStaffPane(records)
	if err != nil {
		return "", refuseAncestry(AncestryUnverifiable, "%v", err)
	}
	if i := slices.IndexFunc(panes, func(p listedPane) bool { return recorded != (PaneID{}) && p.ID == recorded }); i >= 0 {
		if !inWorktree(panes[i].Dir, c.tree.String()) {
			return "", refuseAncestry(AncestryUnverifiable, "the recorded staff pane %s does not work in this worktree", recorded)
		}
		return panes[i].Workspace, nil
	}
	var ws []string
	for _, p := range c.worktreePanes(panes) {
		if !slices.Contains(ws, p.Workspace) {
			ws = append(ws, p.Workspace)
		}
	}
	if len(ws) != 1 {
		return "", refuseAncestry(AncestryUnverifiable, "%d workspaces work in this worktree", len(ws))
	}
	return ws[0], nil
}

// herdrFailure is the kind of a failed Herdr read, for the detail of a stop.
// The zero value assumes least about the failure.
type herdrFailure int

const (
	herdrFailureOther            herdrFailure = iota // none of the others
	herdrFailureExitStatus                           // herdr exited unsuccessfully
	herdrFailureTimeout                              // the read passed herdrTimeout
	herdrFailureOutputUnreadable                     // the output is not of a known shape
)

// herdrFailureOf classifies err, a failed Herdr read's error, by error type
// and sentinel only, never by the error's text. The checks run in order: a
// command stopped by its time limit returns the context error joined with
// an *cmdrunner.ExitError, so the timeout is looked for before the exit
// status; a command stopped by cancellation or a signal has exit code -1
// (and a canceled context), which is not herdr's own exit status.
func herdrFailureOf(err error) herdrFailure {
	if errors.Is(err, context.DeadlineExceeded) {
		return herdrFailureTimeout
	}
	if exit, ok := errors.AsType[*cmdrunner.ExitError](err); ok && exit.Code > 0 && !errors.Is(err, context.Canceled) {
		return herdrFailureExitStatus
	}
	if errors.Is(err, errHerdrOutput) || errors.Is(err, cmdrunner.ErrOutputTooLarge) {
		return herdrFailureOutputUnreadable
	}
	return herdrFailureOther
}

// detail returns the fixed detail name of the kind. A detail is never the
// output or the error text of herdr.
func (f herdrFailure) detail() string {
	switch f {
	case herdrFailureExitStatus:
		return staffHerdrExitStatus
	case herdrFailureTimeout:
		return staffHerdrTimeout
	case herdrFailureOutputUnreadable:
		return staffHerdrOutputUnreadable
	default:
		return staffHerdrFailed
	}
}

// herdrStreak counts the consecutive poll rounds of one staff-next call
// whose Herdr reads failed. It starts at zero for each call and is not
// carried in any record.
type herdrStreak struct {
	n    int
	last herdrFailure // the kind of the last failed list read
}

// fail counts one failed round and reports whether the streak reached
// staffHerdrReadAttempts.
func (s *herdrStreak) fail() bool {
	s.n++
	return s.n >= staffHerdrReadAttempts
}

// reset ends the streak: every Herdr read of the round succeeded.
func (s *herdrStreak) reset() { s.n = 0 }
