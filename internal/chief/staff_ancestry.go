package chief

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"syscall"
)

// The ancestry check decides whether a staff subcommand was called by the
// staff pane's own process: it reads the tool's parent chain from one process
// list of the OS and compares it with the processes Herdr reports for a pane.
// Contract: it reads only values the OS and Herdr declare (process IDs and
// pane IDs), never the caller's environment (HERDR_PANE_ID, PATH), and it
// writes and removes nothing, whether it passes, refuses, or cannot read a
// value.

// AncestryRefusal is why the ancestry check refused a caller, the detail of
// not_staff_pane. The zero value is unverifiable, so an unset reason refuses.
type AncestryRefusal int

const (
	// AncestryUnverifiable is a value the check needs that cannot be read:
	// the process list, Herdr's processes of a pane, or a parent chain that
	// does not reach PID 1 or 0.
	AncestryUnverifiable AncestryRefusal = iota
	// AncestryNotAncestor is a staff pane whose process is not an ancestor of
	// the tool.
	AncestryNotAncestor
	// AncestryProcessChanged is a staff pane whose foreground process group
	// is not the recorded one.
	AncestryProcessChanged
	// AncestryAgentPane is a caller in a pane where Herdr reports an agent.
	AncestryAgentPane
	// AncestryNotForeground is a caller that does not lead its pane's
	// foreground process group.
	AncestryNotForeground
	// AncestryWorkspaceCount is a worktree whose root the panes of no workspace,
	// or of more than one, work in.
	AncestryWorkspaceCount
)

// String names the refusal for the output.
func (r AncestryRefusal) String() string {
	switch r {
	case AncestryNotAncestor:
		return "not_ancestor"
	case AncestryProcessChanged:
		return "process_changed"
	case AncestryAgentPane:
		return "agent_pane"
	case AncestryNotForeground:
		return "not_foreground"
	case AncestryWorkspaceCount:
		return "workspace_count"
	default:
		return "unverifiable"
	}
}

// errNotStaffPane is the refusal of the ancestry check; an *ancestryError
// wraps it with the refusal's kind.
var errNotStaffPane = errors.New("the caller is not the staff pane's process")

// ancestryError is a refusal of the ancestry check with its kind and an
// English detail. It wraps errNotStaffPane.
type ancestryError struct {
	refusal AncestryRefusal
	detail  string
	// herdrRead marks a refusal that came from a failed Herdr read. Only
	// staffAncestry.processes sets it; it is not part of the error's text
	// or of the refusal's kind.
	herdrRead bool
}

func (e *ancestryError) Error() string {
	return fmt.Sprintf("%v: %s: %s", errNotStaffPane, e.refusal, e.detail)
}

func (e *ancestryError) Unwrap() error { return errNotStaffPane }

// refuseAncestry returns the refusal of kind r with detail.
func refuseAncestry(r AncestryRefusal, format string, args ...any) error {
	return &ancestryError{refusal: r, detail: fmt.Sprintf(format, args...)}
}

// herdrReadRefusal reports whether err is an ancestry refusal that came
// from a failed Herdr read, which a wait's poll round may tolerate.
func herdrReadRefusal(err error) bool {
	e, ok := errors.AsType[*ancestryError](err)
	return ok && e.herdrRead
}

// ancestryRefusalOf returns the kind of an ancestry check's refusal, and
// false for an error that is none.
func ancestryRefusalOf(err error) (AncestryRefusal, bool) {
	if e, ok := errors.AsType[*ancestryError](err); ok {
		return e.refusal, true
	}
	return AncestryUnverifiable, false
}

// errNoStaffActive reports a staff-next call in a workspace with no
// staff-active record: there is no staff pane to check the caller against.
var errNoStaffActive = errors.New("no staff workflow is active for the workspace")

// parentTable maps each process ID to its parent's ID, as one listing of the
// processes read them.
type parentTable map[int64]int64

// parentReader reads the parent table of the running processes once.
type parentReader func(ctx context.Context) (parentTable, error)

// psParents returns the reader that runs the fixed absolute ps through cmds:
// macOS's default.
func psParents(cmds Commands) parentReader {
	return func(ctx context.Context) (parentTable, error) {
		out, err := cmds.ps(ctx)
		if err != nil {
			return nil, err
		}
		return parsePSParents(out)
	}
}

// psLine is a line of `ps -A -o pid=,ppid=`: the blanks ps puts before a
// right-aligned column, and two decimal numbers separated by blanks.
var psLine = regexp.MustCompile(`^ *(0|[1-9][0-9]{0,18}) +(0|[1-9][0-9]{0,18})$`)

// errProcessList reports a process list of a shape the reader does not
// accept.
var errProcessList = errors.New("the process list cannot be read")

// parsePSParents reads the output of `ps -A -o pid=,ppid=`. Contract: every
// line, the last one ending in a newline, is psLine and names a process not
// named before; any other output, an empty one included, is unreadable and
// nothing of it is read.
func parsePSParents(out []byte) (parentTable, error) {
	body, ok := bytes.CutSuffix(out, []byte("\n"))
	if !ok || len(body) == 0 {
		return nil, fmt.Errorf("%w: ps output is empty or does not end in a newline", errProcessList)
	}
	table := parentTable{}
	for i, line := range bytes.Split(body, []byte("\n")) {
		m := psLine.FindSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("%w: ps line %d", errProcessList, i+1)
		}
		if err := table.add(string(m[1]), string(m[2])); err != nil {
			return nil, fmt.Errorf("ps line %d: %w", i+1, err)
		}
	}
	return table, nil
}

// add puts the process pid with parent ppid, both decimal, into t.
func (t parentTable) add(pid, ppid string) error {
	p, err := strconv.ParseInt(pid, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: process ID %q", errProcessList, pid)
	}
	pp, err := strconv.ParseInt(ppid, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: parent ID %q", errProcessList, ppid)
	}
	if _, dup := t[p]; dup {
		return fmt.Errorf("%w: process %d listed twice", errProcessList, p)
	}
	t[p] = pp
	return nil
}

// procParents returns the reader of the /proc file system fsys, rooted at
// /proc: Linux's default, which runs no command.
func procParents(fsys fs.FS) parentReader {
	return func(context.Context) (parentTable, error) {
		return readProcParents(fsys)
	}
}

// procPIDName is the name of a process's directory in /proc.
var procPIDName = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

// procPPidLine is the parent's line of /proc/<pid>/status.
var procPPidLine = regexp.MustCompile(`^PPid:\t(0|[1-9][0-9]{0,18})$`)

// procStatusLimit caps the read of one status file, which is a few KiB.
const procStatusLimit = 64 << 10

// readProcParents lists the processes of fsys once and reads each one's
// parent from its status file. Contract: only a name of procPIDName is read;
// a process whose status is gone after the listing (it ended), or hidden
// from this user (hidepid), is left out of the table, so a walk that reaches
// it fails as a parent not listed; a status file with no PPid: line, more than one, or one of
// another form is unreadable, and so is any other failure.
func readProcParents(fsys fs.FS) (parentTable, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errProcessList, err)
	}
	table := parentTable{}
	for _, e := range entries {
		if !procPIDName.MatchString(e.Name()) {
			continue
		}
		ppid, ended, err := readProcPPid(fsys, e.Name())
		if err != nil {
			return nil, err
		}
		if ended {
			continue
		}
		if err := table.add(e.Name(), ppid); err != nil {
			return nil, err
		}
	}
	return table, nil
}

// readProcPPid returns the parent's ID from the status file of process pid,
// or ended when the file is gone or the process ended while it was read.
func readProcPPid(fsys fs.FS, pid string) (ppid string, ended bool, err error) {
	f, err := fsys.Open(path.Join(pid, "status"))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		// Ended, or another user's process that hidepid hides.
		return "", true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("%w: process %s: %w", errProcessList, pid, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, procStatusLimit+1))
	if errors.Is(err, syscall.ESRCH) {
		// The process was reaped between the open and the read.
		return "", true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("%w: process %s: %w", errProcessList, pid, err)
	}
	if len(data) > procStatusLimit {
		return "", false, fmt.Errorf("%w: process %s: status is too large", errProcessList, pid)
	}
	found := 0
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if !bytes.HasPrefix(line, []byte("PPid:")) {
			continue
		}
		found++
		m := procPPidLine.FindSubmatch(line)
		if m == nil {
			return "", false, fmt.Errorf("%w: process %s: PPid line", errProcessList, pid)
		}
		ppid = string(m[1])
	}
	if found != 1 {
		return "", false, fmt.Errorf("%w: process %s has %d PPid lines", errProcessList, pid, found)
	}
	return ppid, false, nil
}

// ancestorsOf returns from and its ancestors, walking up the parents until
// PID 1 or 0, neither of which is included. Contract: a process the table
// does not list, or one reached twice, makes the chain unreadable, never cut
// short.
func (t parentTable) ancestorsOf(from int64) (map[int64]struct{}, error) {
	seen := map[int64]struct{}{}
	for pid := from; pid > 1; {
		if _, loop := seen[pid]; loop {
			return nil, fmt.Errorf("%w: the parent chain of %d loops at %d", errProcessList, from, pid)
		}
		seen[pid] = struct{}{}
		parent, ok := t[pid]
		if !ok {
			return nil, fmt.Errorf("%w: process %d is not in the list", errProcessList, pid)
		}
		pid = parent
	}
	return seen, nil
}

// staffProcess identifies the agent process of the staff pane: the pane and
// the foreground process group Herdr reported for it when the record was
// written.
type staffProcess struct {
	pane PaneID
	pgid int64
}

// staffCaller is a caller the ancestry check passed: the process of the pane
// it was found in. viaShell marks a caller passed as the shell of a pane
// with no agent (staff-release after the staff pane is gone), which is never
// recorded as the staff pane. workspace is the Herdr workspace of the pane,
// which only checkStaffCaller sets. Only the checks make one (guardedTypes).
type staffCaller struct {
	process   staffProcess
	viaShell  bool
	workspace string
}

// Process returns the pane the caller was found in and its foreground process
// group as Herdr reported it during the check.
func (c staffCaller) Process() staffProcess { return c.process }

// ViaShell reports whether the caller passed as a shell pane's.
func (c staffCaller) ViaShell() bool { return c.viaShell }

// staffAncestry is what the ancestry check reads: Herdr, the OS's parent
// table, and the tool's parent process and own process, which the entry point
// takes from the OS.
type staffAncestry struct {
	herdr   Herdr
	parents parentReader
	ppid    int64
	self    int64
}

// ancestors reads the parent table once and returns the tool's parent chain.
func (a staffAncestry) ancestors(ctx context.Context) (map[int64]struct{}, error) {
	if a.parents == nil {
		return nil, refuseAncestry(AncestryUnverifiable, "no process list reader")
	}
	table, err := a.parents(ctx)
	if err != nil {
		return nil, refuseAncestry(AncestryUnverifiable, "%v", err)
	}
	chain, err := table.ancestorsOf(a.ppid)
	if err != nil {
		return nil, refuseAncestry(AncestryUnverifiable, "%v", err)
	}
	return chain, nil
}

// processes reads Herdr's processes of pane, an unreadable answer refusing.
func (a staffAncestry) processes(ctx context.Context, pane PaneID) (processInfo, error) {
	info, err := a.herdr.processes(ctx, pane)
	if err != nil {
		return processInfo{}, &ancestryError{
			refusal:   AncestryUnverifiable,
			detail:    fmt.Sprintf("herdr pane process-info of %s: %v", pane, err),
			herdrRead: true,
		}
	}
	return info, nil
}

// checkStaffCaller checks that the human started the tool directly in the shell
// of a pane that works on tree, and returns that pane. Contract: it passes only
// when all of these hold, and a value that cannot be read refuses:
//   - the panes that work in tree's root are in exactly one workspace (a pane
//     whose directory cannot be resolved, a deleted one for example, does not
//     work there);
//   - in that workspace, exactly one pane's shell is an ancestor of the tool;
//   - Herdr reports no agent in that pane;
//   - the tool leads that pane's foreground process group.
//
// The last one refuses the child of an agent Herdr does not report. An agent
// leads the foreground group itself, whether its child shares that group, has
// one of its own, or runs on another terminal.
func checkStaffCaller(ctx context.Context, a staffAncestry, tree Worktree) (staffCaller, error) {
	if a.self <= 0 {
		return staffCaller{}, refuseAncestry(AncestryUnverifiable, "the tool's own process ID is unknown")
	}
	panes, err := a.herdr.panes(ctx)
	if err != nil {
		return staffCaller{}, refuseAncestry(AncestryUnverifiable, "herdr pane list: %v", err)
	}
	workspaces := map[string]struct{}{}
	for _, p := range panes {
		if inWorktree(p.Dir, tree.String()) {
			workspaces[p.Workspace] = struct{}{}
		}
	}
	if len(workspaces) != 1 {
		return staffCaller{}, refuseAncestry(AncestryWorkspaceCount, "panes of %d workspaces work in the root of %s, want exactly one workspace", len(workspaces), tree)
	}
	chain, err := a.ancestors(ctx)
	if err != nil {
		return staffCaller{}, err
	}
	var found []listedPane
	var foreground int64
	for _, p := range panes {
		if _, ok := workspaces[p.Workspace]; !ok {
			continue
		}
		info, err := a.processes(ctx, p.ID)
		if err != nil {
			return staffCaller{}, err
		}
		if inChain(chain, info.ShellPID) {
			found, foreground = append(found, p), info.ForegroundGroup
		}
	}
	switch len(found) {
	case 0:
		return staffCaller{}, refuseAncestry(AncestryNotAncestor, "no pane's shell of the workspace is an ancestor of the tool")
	case 1:
	default:
		return staffCaller{}, refuseAncestry(AncestryUnverifiable, "the shells of %d panes of the workspace are ancestors of the tool", len(found))
	}
	pane := found[0]
	if pane.HasAgent {
		return staffCaller{}, refuseAncestry(AncestryAgentPane, "herdr reports an agent in pane %s", pane.ID)
	}
	if foreground != a.self {
		return staffCaller{}, refuseAncestry(AncestryNotForeground, "the foreground process group of pane %s is %d, not the tool's %d", pane.ID, foreground, a.self)
	}
	return staffCaller{process: staffProcess{pane: pane.ID, pgid: foreground}, workspace: pane.Workspace}, nil
}

// recheckStaffCaller is checkStaffCaller right before an input is sent.
// Contract: it passes only when the caller is still in the pane was names. A
// single failed read refuses too, so nothing is sent on a value not read.
func recheckStaffCaller(ctx context.Context, a staffAncestry, tree Worktree, was staffCaller) error {
	now, err := checkStaffCaller(ctx, a, tree)
	if err != nil {
		return err
	}
	if now != was {
		return refuseAncestry(AncestryNotAncestor, "the tool now runs in pane %s of workspace %s, not in pane %s of workspace %s",
			now.process.pane, now.workspace, was.process.pane, was.workspace)
	}
	return nil
}

// identifyStaffCaller finds, for staff-start, the pane among candidates whose
// shell or foreground process group is an ancestor of the tool. Contract:
// exactly one candidate must match, and the caller is that pane with the
// foreground process group Herdr reported for it; none is not_ancestor, and
// more than one is unverifiable.
func identifyStaffCaller(ctx context.Context, a staffAncestry, candidates []listedPane) (staffCaller, error) {
	chain, err := a.ancestors(ctx)
	if err != nil {
		return staffCaller{}, err
	}
	var found []staffProcess
	for _, p := range candidates {
		info, err := a.processes(ctx, p.ID)
		if err != nil {
			return staffCaller{}, err
		}
		if inChain(chain, info.ShellPID) || inChain(chain, info.ForegroundGroup) {
			found = append(found, staffProcess{pane: p.ID, pgid: info.ForegroundGroup})
		}
	}
	switch len(found) {
	case 0:
		return staffCaller{}, refuseAncestry(AncestryNotAncestor, "no pane of the workspace is an ancestor of the tool")
	case 1:
		return staffCaller{process: found[0]}, nil
	default:
		return staffCaller{}, refuseAncestry(AncestryUnverifiable, "%d panes of the workspace are ancestors of the tool", len(found))
	}
}

// checkStaffNextCaller checks, for staff-next, the caller against the staff
// pane of the workspace's staff-active record and returns the record.
// Contract: it passes only when the recorded pane's foreground process group
// is still the recorded one and that process is an ancestor of the tool; a
// changed group is process_changed, a process that is no ancestor is
// not_ancestor. A missing record is errNoStaffActive and an unreadable one
// its read error; neither is a pass.
func checkStaffNextCaller(ctx context.Context, a staffAncestry, records WorkspaceRecords) (staffCaller, *StaffActiveRecord, error) {
	state, rec, err := records.StaffActive()
	switch state {
	case StaffActivePresent:
	case StaffActiveNone:
		return staffCaller{}, nil, errNoStaffActive
	default:
		if err == nil {
			err = fmt.Errorf("%w: %s", errRecord, staffActiveFile)
		}
		return staffCaller{}, nil, err
	}
	info, err := a.processes(ctx, rec.Pane)
	if err != nil {
		return staffCaller{}, nil, err
	}
	if info.ForegroundGroup != rec.PGID {
		return staffCaller{}, nil, refuseAncestry(AncestryProcessChanged, "staff pane %s runs process group %d, not the recorded %d", rec.Pane, info.ForegroundGroup, rec.PGID)
	}
	chain, err := a.ancestors(ctx)
	if err != nil {
		return staffCaller{}, nil, err
	}
	if !inChain(chain, rec.PGID) {
		return staffCaller{}, nil, refuseAncestry(AncestryNotAncestor, "the staff pane's process %d is not an ancestor of the tool", rec.PGID)
	}
	return staffCaller{process: staffProcess{pane: rec.Pane, pgid: rec.PGID}}, rec, nil
}

// checkStaffReleaseCaller checks, for staff-release, the caller against the
// recorded staff pane of workspace wsID: the staff-active record's pane, or
// the staff pane record's when no workflow is active. Contract: when that
// pane is in Herdr's pane list, it passes when the pane's shell or its
// current foreground process group is an ancestor of the tool, whatever
// process the record names, and the caller is that pane with its current
// group; when the pane is gone from the list, or neither record exists, it
// passes only when the shell of exactly one pane of wsID with no agent is an
// ancestor, and the caller is marked viaShell. A recorded pane of another
// workspace is unverifiable, and an unreadable record is its read error.
func checkStaffReleaseCaller(ctx context.Context, a staffAncestry, records WorkspaceRecords, wsID string) (staffCaller, error) {
	recorded, err := recordedStaffPane(records)
	if err != nil {
		return staffCaller{}, err
	}
	panes, err := a.herdr.panes(ctx)
	if err != nil {
		return staffCaller{}, refuseAncestry(AncestryUnverifiable, "herdr pane list: %v", err)
	}
	chain, err := a.ancestors(ctx)
	if err != nil {
		return staffCaller{}, err
	}
	for _, p := range panes {
		if recorded == (PaneID{}) || p.ID != recorded {
			continue
		}
		if p.Workspace != wsID {
			return staffCaller{}, refuseAncestry(AncestryUnverifiable, "the recorded staff pane %s belongs to another workspace", recorded)
		}
		info, err := a.processes(ctx, p.ID)
		if err != nil {
			return staffCaller{}, err
		}
		if !inChain(chain, info.ShellPID) && !inChain(chain, info.ForegroundGroup) {
			return staffCaller{}, refuseAncestry(AncestryNotAncestor, "the recorded staff pane %s is not an ancestor of the tool", recorded)
		}
		return staffCaller{process: staffProcess{pane: p.ID, pgid: info.ForegroundGroup}}, nil
	}
	found, err := shellPanesInChain(ctx, a, panes, chain, wsID)
	if err != nil {
		return staffCaller{}, err
	}
	switch len(found) {
	case 0:
		return staffCaller{}, refuseAncestry(AncestryNotAncestor, "the staff pane is gone and no shell pane of the workspace is an ancestor of the tool")
	case 1:
		return staffCaller{process: found[0], viaShell: true}, nil
	default:
		return staffCaller{}, refuseAncestry(AncestryUnverifiable, "%d shell panes of the workspace are ancestors of the tool", len(found))
	}
}

// recordedStaffPane returns the staff pane the records name: the
// staff-active record's, else the staff pane record's, else none. An
// unreadable record is its read error.
func recordedStaffPane(records WorkspaceRecords) (PaneID, error) {
	state, active, err := records.StaffActive()
	if state == StaffActiveUnreadable {
		if err == nil {
			err = fmt.Errorf("%w: %s", errRecord, staffActiveFile)
		}
		return PaneID{}, err
	}
	if active != nil {
		return active.Pane, nil
	}
	paneRec, err := records.StaffPane()
	if err != nil || paneRec == nil {
		return PaneID{}, err
	}
	return paneRec.Pane, nil
}

// shellPanesInChain returns the panes of wsID with no agent whose shell is
// in chain, with their foreground groups.
func shellPanesInChain(ctx context.Context, a staffAncestry, panes []listedPane, chain map[int64]struct{}, wsID string) ([]staffProcess, error) {
	var found []staffProcess
	for _, p := range panes {
		if p.Workspace != wsID || p.HasAgent {
			continue
		}
		info, err := a.processes(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		if inChain(chain, info.ShellPID) {
			found = append(found, staffProcess{pane: p.ID, pgid: info.ForegroundGroup})
		}
	}
	return found, nil
}

// inChain reports whether pid, a positive process ID, is in chain.
func inChain(chain map[int64]struct{}, pid int64) bool {
	if pid <= 0 {
		return false
	}
	_, ok := chain[pid]
	return ok
}
