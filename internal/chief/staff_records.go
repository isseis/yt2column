package chief

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/isseis/yt2column/internal/cachelock"
	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/privatefile"
	"github.com/isseis/yt2column/internal/strictjson"
)

// Staff record file names, version, and accepted shapes.
const (
	staffActiveFile    = "staff-active.json"
	staffPaneFile      = "staff-pane.json"
	staffRecordVersion = 1
	staffWorkflowRunpr = "runpr"
)

var (
	// staffRunIDForm is the opaque run ID format (128-bit random hex).
	staffRunIDForm = regexp.MustCompile(`^[0-9a-f]{32}$`)
	// gitBlobIDForm is a 40-hex lowercase SHA-1 git blob object ID.
	gitBlobIDForm = commitID
)

// StaffStartDefs holds the git blob IDs of the definition files captured when
// staff started, compared before each assignment.
type StaffStartDefs struct {
	RunprMD      string
	FixprMD      string
	SettingsJSON string
}

// StaffActiveRecord is the parsed content of staff-active.json.
type StaffActiveRecord struct {
	Version   int
	Run       string
	Workflow  string
	PR        int
	Pane      PaneID
	PGID      int64
	StartDefs StaffStartDefs
	StartedAt time.Time
}

// StaffPaneRecord is the parsed content of staff-pane.json.
type StaffPaneRecord struct {
	Version   int
	Pane      PaneID
	PGID      int64
	WrittenAt time.Time
}

// StaffActiveState is what chief read about staff-active.json for a workspace.
// The zero value is StaffActiveUnreadable, which stops chief from sending.
type StaffActiveState int

const (
	// StaffActiveUnreadable means staff-active.json or the records directory
	// could not be read; chief sends nothing and marks the row needs-check.
	StaffActiveUnreadable StaffActiveState = iota
	// StaffActiveNone means no staff-active.json exists for the workspace.
	StaffActiveNone
	// StaffActivePresent means a valid staff-active.json exists for the
	// workspace.
	StaffActivePresent
)

// readStrictObject reads name from r's directory with privatefile.Read (owner,
// mode 0600, no symlink, recordLimit cap) and parses one strict JSON object
// (valid UTF-8, no unpaired surrogates, no trailing data).
func (r WorkspaceRecords) readStrictObject(name string) (strictjson.Object, error) {
	data, err := privatefile.Read(filepath.Join(r.dir, name), recordLimit)
	if err != nil {
		return strictjson.Object{}, err
	}
	obj, err := strictjson.ParseObject(data)
	if err != nil {
		return strictjson.Object{}, fmt.Errorf("%w: %s: %w", errRecord, name, err)
	}
	return obj, nil
}

// requiredRecordVersion checks that members["version"] is staffRecordVersion.
func requiredRecordVersion(members map[string]strictjson.Value, file string) error {
	val, err := strictjson.Required(members, "version")
	if err != nil {
		return fmt.Errorf("%w: %s: %w", errRecord, file, err)
	}
	v, err := val.AsNonNegativeInt64()
	if err != nil || v != staffRecordVersion {
		return fmt.Errorf("%w: %s: unsupported version", errRecord, file)
	}
	return nil
}

// requiredPositiveInt64 reads a strictly positive non-negative JSON integer.
func requiredPositiveInt64(members map[string]strictjson.Value, file, key string) (int64, error) {
	val, err := strictjson.Required(members, key)
	if err != nil {
		return 0, fmt.Errorf("%w: %s: %w", errRecord, file, err)
	}
	n, err := val.AsNonNegativeInt64()
	if err != nil || n == 0 {
		return 0, fmt.Errorf("%w: %s: %s must be a positive integer", errRecord, file, key)
	}
	return n, nil
}

// requiredTimestamp reads a non-zero RFC3339 timestamp string.
func requiredTimestamp(members map[string]strictjson.Value, file, key string) (time.Time, error) {
	s, err := strictjson.RequiredString(members, key)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: %s: %w", errRecord, file, err)
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.IsZero() {
		return time.Time{}, fmt.Errorf("%w: %s: invalid %s", errRecord, file, key)
	}
	return t, nil
}

// parseStartDefs parses the start_defs object of staff-active.json.
func parseStartDefs(members map[string]strictjson.Value) (StaffStartDefs, error) {
	val, err := strictjson.Required(members, "start_defs")
	if err != nil {
		return StaffStartDefs{}, fmt.Errorf("%w: %s: %w", errRecord, staffActiveFile, err)
	}
	obj, err := val.AsObject()
	if err != nil {
		return StaffStartDefs{}, fmt.Errorf("%w: %s: start_defs: %w", errRecord, staffActiveFile, err)
	}
	fields, err := obj.CollectOnly("runpr_md", "fixpr_md", "settings_json")
	if err != nil {
		return StaffStartDefs{}, fmt.Errorf("%w: %s: start_defs: %w", errRecord, staffActiveFile, err)
	}
	readBlob := func(key string) (string, error) {
		s, err := strictjson.RequiredString(fields, key)
		if err != nil || !gitBlobIDForm.MatchString(s) {
			return "", fmt.Errorf("%w: %s: start_defs.%s is not a git blob ID", errRecord, staffActiveFile, key)
		}
		return s, nil
	}
	runprMD, err := readBlob("runpr_md")
	if err != nil {
		return StaffStartDefs{}, err
	}
	fixprMD, err := readBlob("fixpr_md")
	if err != nil {
		return StaffStartDefs{}, err
	}
	settingsJSON, err := readBlob("settings_json")
	if err != nil {
		return StaffStartDefs{}, err
	}
	return StaffStartDefs{RunprMD: runprMD, FixprMD: fixprMD, SettingsJSON: settingsJSON}, nil
}

// StaffActive reads staff-active.json strictly. Contract: a missing file is
// StaffActiveNone; any unsafe file, size over recordLimit, invalid UTF-8,
// unpaired surrogate, unknown or duplicate member, trailing data, or invalid
// field value is StaffActiveUnreadable.
func (r WorkspaceRecords) StaffActive() (StaffActiveState, *StaffActiveRecord, error) {
	obj, err := r.readStrictObject(staffActiveFile)
	if errors.Is(err, privatefile.ErrNotExist) {
		return StaffActiveNone, nil, nil
	}
	if err != nil {
		return StaffActiveUnreadable, nil, err
	}
	rec, err := parseStaffActiveObject(obj)
	if err != nil {
		return StaffActiveUnreadable, nil, err
	}
	return StaffActivePresent, &rec, nil
}

func parseStaffActiveObject(obj strictjson.Object) (StaffActiveRecord, error) {
	fields, err := obj.CollectOnly("version", "run", "workflow", "pr", "pane", "pgid", "start_defs", "started_at")
	if err != nil {
		return StaffActiveRecord{}, fmt.Errorf("%w: %s: %w", errRecord, staffActiveFile, err)
	}
	if err := requiredRecordVersion(fields, staffActiveFile); err != nil {
		return StaffActiveRecord{}, err
	}
	run, err := strictjson.RequiredString(fields, "run")
	if err != nil || !staffRunIDForm.MatchString(run) {
		return StaffActiveRecord{}, fmt.Errorf("%w: %s: invalid run ID", errRecord, staffActiveFile)
	}
	workflow, err := strictjson.RequiredString(fields, "workflow")
	if err != nil || workflow != staffWorkflowRunpr {
		return StaffActiveRecord{}, fmt.Errorf("%w: %s: unknown workflow", errRecord, staffActiveFile)
	}
	pr64, err := requiredPositiveInt64(fields, staffActiveFile, "pr")
	if err != nil {
		return StaffActiveRecord{}, err
	}
	if _, err := fixprguard.ParsePRNumber(strconv.FormatInt(pr64, 10)); err != nil {
		return StaffActiveRecord{}, fmt.Errorf("%w: %s: invalid pr", errRecord, staffActiveFile)
	}
	paneStr, err := strictjson.RequiredString(fields, "pane")
	if err != nil {
		return StaffActiveRecord{}, fmt.Errorf("%w: %s: %w", errRecord, staffActiveFile, err)
	}
	pane, err := ParsePaneID(paneStr)
	if err != nil {
		return StaffActiveRecord{}, fmt.Errorf("%w: %s: invalid pane", errRecord, staffActiveFile)
	}
	pgid, err := requiredPositiveInt64(fields, staffActiveFile, "pgid")
	if err != nil {
		return StaffActiveRecord{}, err
	}
	defs, err := parseStartDefs(fields)
	if err != nil {
		return StaffActiveRecord{}, err
	}
	startedAt, err := requiredTimestamp(fields, staffActiveFile, "started_at")
	if err != nil {
		return StaffActiveRecord{}, err
	}
	return StaffActiveRecord{
		Version:   staffRecordVersion,
		Run:       run,
		Workflow:  workflow,
		PR:        int(pr64),
		Pane:      pane,
		PGID:      pgid,
		StartDefs: defs,
		StartedAt: startedAt,
	}, nil
}

// StaffPane reads staff-pane.json strictly. Contract: a missing file returns
// (nil, nil); any unsafe file, size over recordLimit, malformed JSON, unknown
// or duplicate member, or invalid field value returns a non-nil error.
func (r WorkspaceRecords) StaffPane() (*StaffPaneRecord, error) {
	obj, err := r.readStrictObject(staffPaneFile)
	if errors.Is(err, privatefile.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	fields, err := obj.CollectOnly("version", "pane", "pgid", "written_at")
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errRecord, staffPaneFile, err)
	}
	if err := requiredRecordVersion(fields, staffPaneFile); err != nil {
		return nil, err
	}
	paneStr, err := strictjson.RequiredString(fields, "pane")
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errRecord, staffPaneFile, err)
	}
	pane, err := ParsePaneID(paneStr)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: invalid pane", errRecord, staffPaneFile)
	}
	pgid, err := requiredPositiveInt64(fields, staffPaneFile, "pgid")
	if err != nil {
		return nil, err
	}
	writtenAt, err := requiredTimestamp(fields, staffPaneFile, "written_at")
	if err != nil {
		return nil, err
	}
	return &StaffPaneRecord{
		Version:   staffRecordVersion,
		Pane:      pane,
		PGID:      pgid,
		WrittenAt: writtenAt,
	}, nil
}

// RemoveStaffPane removes staff-pane.json under the workspace's exclusion. A
// file already gone is not an error.
func (h *HeldWorkspace) RemoveStaffPane() error {
	err := privatefile.Remove(filepath.Join(h.dir, staffPaneFile))
	if errors.Is(err, privatefile.ErrNotExist) {
		return nil
	}
	return err
}

// RemoveStaffActive removes staff-active.json under the workspace's
// exclusion. Contract: only the staff subcommands call it, after they read
// the record again under the same exclusion and found their own run with no
// assignment left without its end, and after the run's end record was
// written; a file already gone is not an error.
func (h *HeldWorkspace) RemoveStaffActive() error {
	err := privatefile.Remove(filepath.Join(h.dir, staffActiveFile))
	if errors.Is(err, privatefile.ErrNotExist) {
		return nil
	}
	return err
}

// StaffPaneStatus is the verified state of a workspace's recorded staff pane
// for Row and RowOutput. The zero value is StaffPaneStatusNone (no
// staff-pane.json record).
type StaffPaneStatus int

const (
	// StaffPaneStatusNone means the workspace has no staff-pane.json record.
	StaffPaneStatusNone StaffPaneStatus = iota
	// StaffPaneStatusMatch means the recorded staff pane exists with an agent
	// and its foreground process group matches the record.
	StaffPaneStatusMatch
	// StaffPaneStatusMissing means the recorded staff pane is not in Herdr's
	// pane list.
	StaffPaneStatusMissing
	// StaffPaneStatusNoAgent means the recorded staff pane exists with no
	// agent running in it.
	StaffPaneStatusNoAgent
	// StaffPaneStatusChanged means the recorded staff pane's foreground
	// process group differs from the record.
	StaffPaneStatusChanged
	// StaffPaneStatusUnreadable means the staff pane record or Herdr could
	// not be read, or the recorded pane belongs to another workspace.
	StaffPaneStatusUnreadable
)

// staffPaneStatusOf maps a StaffPaneCheckKind to Row's StaffPaneProcess.
func staffPaneStatusOf(kind StaffPaneCheckKind) StaffPaneStatus {
	switch kind {
	case StaffPaneNone:
		return StaffPaneStatusNone
	case StaffPaneExclude:
		return StaffPaneStatusMatch
	case StaffPaneMissing:
		return StaffPaneStatusMissing
	case StaffPaneNoAgent:
		return StaffPaneStatusNoAgent
	case StaffPaneProcessChanged:
		return StaffPaneStatusChanged
	default:
		return StaffPaneStatusUnreadable
	}
}

// BlocksSend reports whether a row with this staff pane status must suppress
// sendable choices and be treated as unreadable. Contract: only the four
// explicit safe statuses return false; StaffPaneStatusChanged,
// StaffPaneStatusUnreadable, and any unknown value fail closed (return true).
func (s StaffPaneStatus) BlocksSend() bool {
	switch s {
	case StaffPaneStatusNone, StaffPaneStatusMatch, StaffPaneStatusMissing, StaffPaneStatusNoAgent:
		return false
	default:
		return true
	}
}

// StaffPaneCheckKind is the outcome of verifying staff-pane.json against Herdr.
// The zero value is StaffPaneUnreadable, which fails closed and stops chief
// from sending to the workspace.
type StaffPaneCheckKind int

const (
	// StaffPaneUnreadable is a record or Herdr read that failed: chief sends
	// nothing to the workspace and marks the row needs-check, keeping the file.
	StaffPaneUnreadable StaffPaneCheckKind = iota
	// StaffPaneNone means no staff-pane.json exists for the workspace.
	StaffPaneNone
	// StaffPaneExclude means the recorded pane exists in Herdr with an agent
	// whose foreground process group matches the record: chief excludes the
	// pane from send/reset candidates and running-command reads.
	StaffPaneExclude
	// StaffPaneMissing means herdr pane list succeeded and did not list the
	// recorded pane: chief ignores the record (and deletes it under exclusion
	// on a send).
	StaffPaneMissing
	// StaffPaneNoAgent means the recorded pane exists in Herdr without an
	// agent: chief ignores the record and keeps it on disk.
	StaffPaneNoAgent
	// StaffPaneProcessChanged means the recorded pane has an agent whose
	// foreground process group differs from the record: chief sends nothing to
	// the workspace and marks the row needs-check.
	StaffPaneProcessChanged
)

// StaffPaneCheck is the verified result of checking staff-pane.json against
// Herdr. Only checkStaffPane makes one (guardedTypes). The zero value fails
// closed (BlocksSend reports true).
type StaffPaneCheck struct {
	kind   StaffPaneCheckKind
	pane   PaneID
	detail string
}

// Kind returns the check's outcome, StaffPaneUnreadable for the zero value.
func (c StaffPaneCheck) Kind() StaffPaneCheckKind { return c.kind }

// Pane returns the recorded pane ID, zero for StaffPaneNone or an unreadable
// record that could not be parsed.
func (c StaffPaneCheck) Pane() PaneID { return c.pane }

// Detail returns the English diagnostic when the check blocks sending.
func (c StaffPaneCheck) Detail() string { return c.detail }

// BlocksSend reports whether chief must refuse to send to the workspace and
// mark its row needs-check. Contract: only the four explicit safe outcomes
// return false; StaffPaneProcessChanged, StaffPaneUnreadable, and any value
// outside the known kinds return true.
func (c StaffPaneCheck) BlocksSend() bool {
	switch c.kind {
	case StaffPaneNone, StaffPaneExclude, StaffPaneMissing, StaffPaneNoAgent:
		return false
	default:
		return true
	}
}

// Excludes reports whether pane is the verified staff pane to exclude.
func (c StaffPaneCheck) Excludes(pane PaneID) bool {
	return c.kind == StaffPaneExclude && c.pane != (PaneID{}) && pane == c.pane
}

// FilterAgents returns agents without the verified staff pane, or agents
// unchanged when no pane is excluded.
func (c StaffPaneCheck) FilterAgents(agents []Agent) []Agent {
	if c.kind != StaffPaneExclude {
		return agents
	}
	out := make([]Agent, 0, len(agents))
	for _, a := range agents {
		if a.Pane == c.pane {
			continue
		}
		out = append(out, a)
	}
	return out
}

// checkStaffPane verifies a workspace's staff-pane.json against Herdr's pane
// list, agent list, and foreground process group. Contract: readPanes is
// called only when a readable staff-pane.json exists; a failed herdr pane list
// is never treated as a missing pane; a missing records directory (records ==
// nil with dirErr == nil) is StaffPaneNone; any unreadable record or Herdr
// failure returns StaffPaneUnreadable.
//
// Because callers read the agent list before panes and process-info (across a
// snapshot round or in readAgentsForSend), a staff agent exiting between those
// reads leaves inAgents true while process-info already reads the shell's PGID,
// yielding StaffPaneProcessChanged for one tick. That window is accepted
// because it fails closed (refusing to send and marking the row needs-check)
// and clears on the next tick once the agent list reflects the exit.
func checkStaffPane(ctx context.Context, herdr Herdr, records *WorkspaceRecords, dirErr error, wsID string, wsAgents []Agent, readPanes func() ([]listedPane, error)) StaffPaneCheck {
	if dirErr != nil {
		return StaffPaneCheck{kind: StaffPaneUnreadable, detail: "the workspace's records cannot be read: " + dirErr.Error()}
	}
	if records == nil {
		return StaffPaneCheck{kind: StaffPaneNone}
	}
	rec, err := records.StaffPane()
	if err != nil {
		return StaffPaneCheck{kind: StaffPaneUnreadable, detail: "the staff pane record cannot be read: " + err.Error()}
	}
	if rec == nil {
		return StaffPaneCheck{kind: StaffPaneNone}
	}
	if readPanes == nil {
		return StaffPaneCheck{kind: StaffPaneUnreadable, pane: rec.Pane, detail: "herdr pane list reader is unavailable"}
	}
	panes, err := readPanes()
	if err != nil {
		return StaffPaneCheck{kind: StaffPaneUnreadable, pane: rec.Pane, detail: "herdr pane list cannot be read: " + err.Error()}
	}
	idx := slices.IndexFunc(panes, func(p listedPane) bool { return p.ID == rec.Pane })
	if idx < 0 {
		return StaffPaneCheck{kind: StaffPaneMissing, pane: rec.Pane}
	}
	p := panes[idx]
	if p.Workspace != wsID {
		return StaffPaneCheck{kind: StaffPaneUnreadable, pane: rec.Pane, detail: "the recorded staff pane belongs to another workspace"}
	}
	inAgents := slices.ContainsFunc(wsAgents, func(a Agent) bool { return a.Pane == rec.Pane })
	if !p.HasAgent && !inAgents {
		return StaffPaneCheck{kind: StaffPaneNoAgent, pane: rec.Pane}
	}
	info, err := herdr.processes(ctx, rec.Pane)
	if err != nil {
		return StaffPaneCheck{kind: StaffPaneUnreadable, pane: rec.Pane, detail: "herdr pane process-info cannot be read: " + err.Error()}
	}
	if info.ForegroundGroup != rec.PGID {
		return StaffPaneCheck{
			kind:   StaffPaneProcessChanged,
			pane:   rec.Pane,
			detail: fmt.Sprintf("staff pane %s foreground process group changed (recorded %d, current %d); run staff-release in the staff pane or close and recreate it", rec.Pane, rec.PGID, info.ForegroundGroup),
		}
	}
	return StaffPaneCheck{kind: StaffPaneExclude, pane: rec.Pane}
}

// readAgentsForSend reads Herdr's current agent list for wsID under held,
// re-reads staff-active.json (refusing when active or unreadable), verifies
// staff-pane.json fresh against Herdr (never reusing a prior check), removes
// a stale staff-pane.json whose pane is gone from Herdr, refuses when
// staff-pane.json is unreadable or its foreground process group changed, and
// filters out the verified staff pane from the returned agent slice.
func readAgentsForSend(ctx context.Context, herdr Herdr, held *HeldWorkspace, wsID string) ([]Agent, NotSentReason, string) {
	agents, err := herdr.Agents(ctx)
	if err != nil {
		return nil, NotSentUnreadable, "herdr agent list failed: " + err.Error()
	}
	wsAgents := slices.DeleteFunc(agents, func(a Agent) bool { return a.Workspace != wsID })
	activeState, _, activeErr := held.StaffActive()
	switch activeState {
	case StaffActiveNone:
	case StaffActivePresent:
		return nil, NotSentStaffActive, "a staff workflow is active for this workspace"
	default:
		detail := "the staff active record cannot be read"
		if activeErr != nil {
			detail += ": " + activeErr.Error()
		}
		return nil, NotSentStaffUnreadable, detail
	}
	paneCheck := checkStaffPane(ctx, herdr, &held.WorkspaceRecords, nil, wsID, wsAgents, func() ([]listedPane, error) {
		return herdr.panes(ctx)
	})
	switch paneCheck.Kind() {
	case StaffPaneNone, StaffPaneExclude, StaffPaneNoAgent:
	case StaffPaneMissing:
		if err := held.RemoveStaffPane(); err != nil {
			return nil, NotSentStaffUnreadable, "the stale staff pane record cannot be removed: " + err.Error()
		}
	default:
		detail := paneCheck.Detail()
		if detail == "" {
			detail = "the staff pane record cannot be verified"
		}
		return nil, NotSentStaffUnreadable, detail
	}
	return paneCheck.FilterAgents(wsAgents), NotSentUnknown, ""
}

// The file names of the staff records other than staff-active.json and
// staff-pane.json. A run's records carry its run ID, and an assignment or a
// wait its number within the run, in decimal without a leading zero.
var (
	assignmentFileName = regexp.MustCompile(`^assign-([0-9a-f]{32})-([1-9][0-9]{0,8})-(start|end)\.json$`)
	staffWaitFileName  = regexp.MustCompile(`^staff-wait-([0-9a-f]{32})-([1-9][0-9]{0,8})\.json$`)
	staffRunEndName    = regexp.MustCompile(`^staff-end-([0-9a-f]{32})\.json$`)
)

// staffRecordMaxAge is how long chief's start keeps a finished staff record.
const staffRecordMaxAge = 14 * 24 * time.Hour

// The parts of an assignment record, in its file name.
const (
	partStart = "start"
	partEnd   = "end"
)

func assignmentFile(run string, seq int, part string) string {
	return fmt.Sprintf("assign-%s-%d-%s.json", run, seq, part)
}

func staffWaitFile(run string, seq int) string {
	return fmt.Sprintf("staff-wait-%s-%d.json", run, seq)
}

func staffRunEndFile(run string) string { return "staff-end-" + run + ".json" }

// The names a staff record keeps for a kind the code holds as a type.
const (
	assignmentResultOutcome  = "outcome"
	assignmentResultStopped  = "stopped"
	assignmentResultReleased = "released"
	staffNextEnd             = "end"
	staffNextStop            = "stop"
	staffWaitBeforeSend      = "before_send"
	staffWaitAssignmentEnd   = "assignment_end"
	staffRunEnded            = "ended"
	staffRunStopped          = "stopped"
	staffRunReleased         = "released"
	prStateOpen              = "open"
	prStateMerged            = "merged"
	prStateClosed            = "closed"
)

// validStaffValue reports whether s may be a branch name a staff record keeps
// from git: non-empty UTF-8 without a blank or a control character, so no
// newline is written or read back; a branch git accepts holds neither.
func validStaffValue(s string) bool {
	if s == "" || !utf8.ValidString(s) {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
}

// AssignmentStart is written before the first input of an assignment. The
// string fields that name a kind hold one of the names chief_architecture.md
// chapter 6 lists for that kind; none holds text from a screen, a report, or
// a PR's title, description, or threads.
type AssignmentStart struct {
	Version  int       `json:"version"`
	Run      string    `json:"run"`
	Seq      int       `json:"seq"`
	Workflow string    `json:"workflow"`
	Step     string    `json:"step"`
	Branch   string    `json:"branch"`
	PR       *int      `json:"pr"`
	Command  string    `json:"command"`
	Pane     string    `json:"pane"`
	Agent    string    `json:"agent"`
	Model    string    `json:"model"`
	Effort   string    `json:"effort"`
	Head     string    `json:"head"`
	Threads  int       `json:"threads"`
	Class    *string   `json:"class"`
	SentAt   time.Time `json:"sent_at"`
}

// AssignmentEnd is written when the assignment ended or the workflow
// stopped with the assignment's inputs settled.
type AssignmentEnd struct {
	Version int       `json:"version"`
	Run     string    `json:"run"`
	Seq     int       `json:"seq"`
	EndedAt time.Time `json:"ended_at"`
	Session *string   `json:"session"`
	Inputs  []string  `json:"inputs"`
	State   *string   `json:"state"`
	Head    *string   `json:"head"`
	Threads *int      `json:"threads"`
	Result  string    `json:"result"`
	Outcome *string   `json:"outcome"`
	Stop    *string   `json:"stop"`
	Next    *string   `json:"next"`
}

// Assignment is one assignment record: its start and, once written, its end.
type Assignment struct {
	Start AssignmentStart
	End   *AssignmentEnd
}

// StaffWait is the record of one waiting_human answer: the phase it waited
// in, the largest assignment number of the run when it was made, the
// assignment whose end it waited for with that assignment's session and
// inputs, and the time waited without the time stopped on a question.
type StaffWait struct {
	Version       int       `json:"version"`
	Run           string    `json:"run"`
	Seq           int       `json:"seq"`
	Phase         string    `json:"phase"`
	MaxAssignment int       `json:"max_assignment"`
	Assignment    *int      `json:"assignment"`
	Session       *string   `json:"session"`
	Inputs        []string  `json:"inputs"`
	WaitedMillis  int64     `json:"waited_ms"`
	CreatedAt     time.Time `json:"created_at"`
}

// StaffRunEnd is the record of how a run ended, written just before its
// staff-active record is removed, so a run that sent nothing keeps its
// reason too.
type StaffRunEnd struct {
	Version int       `json:"version"`
	Run     string    `json:"run"`
	PR      int       `json:"pr"`
	Result  string    `json:"result"`
	Stop    *string   `json:"stop"`
	At      time.Time `json:"at"`
}

// recordFault is a staff record that is not of its form.
func recordFault(file, format string, args ...any) error {
	return fmt.Errorf("%w: %s: %s", errRecord, file, fmt.Sprintf(format, args...))
}

// checkInputs checks the SentStep names of the inputs typed: staff types a
// reset, a model, an effort, and a command, never a key of a relay.
func checkInputs(file string, inputs []string) error {
	if inputs == nil {
		return recordFault(file, "inputs missing")
	}
	for _, in := range inputs {
		if s, ok := parseRecordStep(in); !ok || s == StepUnknown || s == StepKey {
			return recordFault(file, "unknown input")
		}
	}
	return nil
}

func (a AssignmentStart) check() error {
	file := assignmentFile(a.Run, a.Seq, partStart)
	if a.Version != staffRecordVersion || !staffRunIDForm.MatchString(a.Run) || a.Seq <= 0 {
		return recordFault(file, "version, run, or number")
	}
	if err := a.checkStep(file); err != nil {
		return err
	}
	if !validStaffValue(a.Branch) {
		return recordFault(file, "invalid branch")
	}
	if a.PR != nil {
		if _, err := fixprguard.ParsePRNumber(strconv.Itoa(*a.PR)); err != nil {
			return recordFault(file, "invalid pr")
		}
	}
	if _, err := ParsePaneID(a.Pane); err != nil {
		return recordFault(file, "invalid pane")
	}
	switch a.Agent {
	case agentLabel(paneinput.AgentClaudeCode):
		if _, err := paneinput.ParseClaudeModel(a.Model); err != nil {
			return recordFault(file, "invalid model")
		}
		if _, err := paneinput.ParseClaudeEffort(a.Effort); err != nil {
			return recordFault(file, "invalid effort")
		}
	case agentLabel(paneinput.AgentOpenCode):
		if _, err := paneinput.ParseOpenCodeModel(a.Model); err != nil {
			return recordFault(file, "invalid model")
		}
		if _, err := paneinput.ParseOpenCodeEffort(a.Effort); err != nil {
			return recordFault(file, "invalid effort")
		}
	default:
		return recordFault(file, "unknown agent")
	}
	if !commitID.MatchString(a.Head) || a.Threads < 0 {
		return recordFault(file, "invalid head or threads")
	}
	if a.SentAt.IsZero() {
		return recordFault(file, "no time")
	}
	return nil
}

// checkStep checks the workflow, the step, the command the step sends, and
// the class, which goes with the fixpr step and only with it.
func (a AssignmentStart) checkStep(file string) error {
	if a.Workflow != WorkflowRunpr.Name() {
		return recordFault(file, "unknown workflow")
	}
	step, ok := parseWorkflowStep(a.Step)
	if !ok {
		return recordFault(file, "unknown step")
	}
	spec, ok := runprWorkflow().Step(step)
	if !ok || a.Command != spec.command.Name() {
		return recordFault(file, "the command is not the step's")
	}
	if (step == WorkflowStepFixpr) != (a.Class != nil) {
		return recordFault(file, "the class goes with the fixpr step only")
	}
	if a.Class != nil {
		if _, ok := parseFixprClass(*a.Class); !ok {
			return recordFault(file, "unknown class")
		}
	}
	return nil
}

func (e AssignmentEnd) check() error {
	file := assignmentFile(e.Run, e.Seq, partEnd)
	if e.Version != staffRecordVersion || !staffRunIDForm.MatchString(e.Run) || e.Seq <= 0 || e.EndedAt.IsZero() {
		return recordFault(file, "version, run, number, or time")
	}
	if e.Session != nil && *e.Session == "" {
		return recordFault(file, "empty session")
	}
	if err := checkInputs(file, e.Inputs); err != nil {
		return err
	}
	if e.State != nil && *e.State != prStateOpen && *e.State != prStateMerged && *e.State != prStateClosed {
		return recordFault(file, "unknown state")
	}
	if (e.Head != nil && !commitID.MatchString(*e.Head)) || (e.Threads != nil && *e.Threads < 0) {
		return recordFault(file, "invalid head or threads")
	}
	return e.checkResult(file)
}

// checkResult checks the result with the outcome or the stop reason that
// goes with it, and the next step decided then.
func (e AssignmentEnd) checkResult(file string) error {
	if e.Next != nil {
		if _, ok := parseWorkflowStep(*e.Next); !ok && *e.Next != staffNextEnd && *e.Next != staffNextStop {
			return recordFault(file, "unknown next")
		}
	}
	switch e.Result {
	case assignmentResultOutcome:
		if e.Outcome == nil || e.Stop != nil {
			return recordFault(file, "an outcome end holds an outcome only")
		}
		if _, ok := parseAssignmentOutcome(*e.Outcome); !ok {
			return recordFault(file, "unknown outcome")
		}
	case assignmentResultStopped:
		if e.Stop == nil || e.Outcome != nil {
			return recordFault(file, "a stopped end holds a stop reason only")
		}
		if _, ok := parseStaffStopReason(*e.Stop); !ok {
			return recordFault(file, "unknown stop reason")
		}
	case assignmentResultReleased:
		if e.Outcome != nil || e.Stop != nil {
			return recordFault(file, "a released end holds neither")
		}
	default:
		return recordFault(file, "unknown result")
	}
	return nil
}

func (w StaffWait) check() error {
	file := staffWaitFile(w.Run, w.Seq)
	if w.Version != staffRecordVersion || !staffRunIDForm.MatchString(w.Run) || w.Seq <= 0 || w.CreatedAt.IsZero() {
		return recordFault(file, "version, run, number, or time")
	}
	if w.MaxAssignment < 0 || w.WaitedMillis < 0 {
		return recordFault(file, "negative number")
	}
	if err := checkInputs(file, w.Inputs); err != nil {
		return err
	}
	if w.Session != nil && *w.Session == "" {
		return recordFault(file, "empty session")
	}
	switch w.Phase {
	case staffWaitBeforeSend:
		if w.Assignment != nil || w.Session != nil || len(w.Inputs) != 0 {
			return recordFault(file, "a wait before a send holds no assignment")
		}
	case staffWaitAssignmentEnd:
		if w.Assignment == nil || *w.Assignment <= 0 || *w.Assignment > w.MaxAssignment {
			return recordFault(file, "a wait for an end names an assignment of the run")
		}
	default:
		return recordFault(file, "unknown phase")
	}
	return nil
}

func (e StaffRunEnd) check() error {
	file := staffRunEndFile(e.Run)
	if e.Version != staffRecordVersion || !staffRunIDForm.MatchString(e.Run) || e.At.IsZero() {
		return recordFault(file, "version, run, or time")
	}
	if _, err := fixprguard.ParsePRNumber(strconv.Itoa(e.PR)); err != nil {
		return recordFault(file, "invalid pr")
	}
	switch e.Result {
	case staffRunEnded, staffRunReleased:
		if e.Stop != nil {
			return recordFault(file, "only a stopped run holds a stop reason")
		}
	case staffRunStopped:
		if e.Stop == nil {
			return recordFault(file, "a stopped run holds its stop reason")
		}
		if _, ok := parseStaffStopReason(*e.Stop); !ok {
			return recordFault(file, "unknown stop reason")
		}
	default:
		return recordFault(file, "unknown result")
	}
	return nil
}

// createStaffRecord checks rec and writes it as name without overwriting:
// Contract: a record of another form is never written, and a name that
// exists already is privatefile.ErrExist with the old record kept.
func (h *HeldWorkspace) createStaffRecord(name string, rec interface{ check() error }) error {
	if err := rec.check(); err != nil {
		return err
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if len(data) > recordLimit {
		// The reader refuses a record over the limit.
		return recordFault(name, "over the size of a record")
	}
	return h.store().create(name, rec)
}

// CreateStaffActive writes staff-active.json. Contract: it never overwrites
// one that exists (privatefile.ErrExist), and writes only a record its
// strict reader reads back.
func (h *HeldWorkspace) CreateStaffActive(rec StaffActiveRecord) error {
	data := staffActiveJSON{
		Version: staffRecordVersion, Run: rec.Run, Workflow: rec.Workflow, PR: rec.PR,
		Pane: rec.Pane.String(), PGID: rec.PGID,
		StartDefs: staffStartDefsJSON{RunprMD: rec.StartDefs.RunprMD, FixprMD: rec.StartDefs.FixprMD, SettingsJSON: rec.StartDefs.SettingsJSON},
		StartedAt: rec.StartedAt.UTC(),
	}
	return h.createStaffRecord(staffActiveFile, data)
}

// staffActiveJSON is the written form of staff-active.json.
type staffActiveJSON struct {
	Version   int                `json:"version"`
	Run       string             `json:"run"`
	Workflow  string             `json:"workflow"`
	PR        int                `json:"pr"`
	Pane      string             `json:"pane"`
	PGID      int64              `json:"pgid"`
	StartDefs staffStartDefsJSON `json:"start_defs"`
	StartedAt time.Time          `json:"started_at"`
}

type staffStartDefsJSON struct {
	RunprMD      string `json:"runpr_md"`
	FixprMD      string `json:"fixpr_md"`
	SettingsJSON string `json:"settings_json"`
}

func (a staffActiveJSON) check() error {
	if a.Version != staffRecordVersion || !staffRunIDForm.MatchString(a.Run) || a.Workflow != staffWorkflowRunpr {
		return recordFault(staffActiveFile, "version, run, or workflow")
	}
	if _, err := fixprguard.ParsePRNumber(strconv.Itoa(a.PR)); err != nil {
		return recordFault(staffActiveFile, "invalid pr")
	}
	if _, err := ParsePaneID(a.Pane); err != nil || a.PGID <= 0 {
		return recordFault(staffActiveFile, "invalid pane or process group")
	}
	for _, blob := range []string{a.StartDefs.RunprMD, a.StartDefs.FixprMD, a.StartDefs.SettingsJSON} {
		if !gitBlobIDForm.MatchString(blob) {
			return recordFault(staffActiveFile, "a definition is not a git blob ID")
		}
	}
	if a.StartedAt.IsZero() {
		return recordFault(staffActiveFile, "no time")
	}
	return nil
}

// staffPaneJSON is the written form of staff-pane.json.
type staffPaneJSON struct {
	Version   int       `json:"version"`
	Pane      string    `json:"pane"`
	PGID      int64     `json:"pgid"`
	WrittenAt time.Time `json:"written_at"`
}

// ReplaceStaffPane writes staff-pane.json in place of the one there, if
// any, by renaming a new file over it under the workspace's exclusion (the
// same exclusion RemoveStaffPane and ClearRecords hold). Contract: there is
// no moment without a staff pane record, since a crash between a removal and
// a creation would let chief count the staff pane as a destination; a record
// of another form is never written; a symbolic link or a file another user
// owns in its place is refused and kept.
func (h *HeldWorkspace) ReplaceStaffPane(rec StaffPaneRecord) error {
	if _, err := ParsePaneID(rec.Pane.String()); err != nil || rec.PGID <= 0 || rec.WrittenAt.IsZero() {
		return recordFault(staffPaneFile, "invalid pane, process group, or time")
	}
	if h.beforeCreate != nil {
		if err := h.beforeCreate(staffPaneFile); err != nil {
			return err
		}
	}
	data, err := json.Marshal(staffPaneJSON{Version: staffRecordVersion, Pane: rec.Pane.String(), PGID: rec.PGID, WrittenAt: rec.WrittenAt.UTC()})
	if err != nil {
		return err
	}
	return privatefile.Replace(filepath.Join(h.dir, staffPaneFile), data)
}

// BeginAssignment writes the start of an assignment. Contract: it is written
// before the assignment's first input, so nothing may be typed when it
// fails; an assignment's start is never overwritten.
func (h *HeldWorkspace) BeginAssignment(rec AssignmentStart) error {
	return h.createStaffRecord(assignmentFile(rec.Run, rec.Seq, partStart), rec)
}

// EndAssignment writes the end of an assignment, never over one that exists.
func (h *HeldWorkspace) EndAssignment(rec AssignmentEnd) error {
	return h.createStaffRecord(assignmentFile(rec.Run, rec.Seq, partEnd), rec)
}

// CreateStaffWait writes a wait record, never over one that exists.
func (h *HeldWorkspace) CreateStaffWait(rec StaffWait) error {
	return h.createStaffRecord(staffWaitFile(rec.Run, rec.Seq), rec)
}

// CreateStaffRunEnd writes a run's end record, never over one that exists
// (privatefile.ErrExist: an earlier release wrote it already).
func (h *HeldWorkspace) CreateStaffRunEnd(rec StaffRunEnd) error {
	return h.createStaffRecord(staffRunEndFile(rec.Run), rec)
}

// readStaffRecord reads name strictly into the members keys lists. Every
// member is required (null where a field may be absent): a missing member is
// the zero strictjson.Value, which no staffFields reader accepts.
func (r WorkspaceRecords) readStaffRecord(name string, keys ...string) (map[string]strictjson.Value, error) {
	obj, err := r.readStrictObject(name)
	if err != nil {
		return nil, err
	}
	fields, err := obj.CollectOnly(keys...)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errRecord, name, err)
	}
	return fields, nil
}

// staffFields reads the members of a staff record by their kinds, keeping
// the first fault.
type staffFields struct {
	file   string
	fields map[string]strictjson.Value
	err    error
}

func (f *staffFields) fail(key string) {
	if f.err == nil {
		f.err = recordFault(f.file, "invalid %s", key)
	}
}

func (f *staffFields) str(key string) string {
	s, err := f.fields[key].AsString()
	if err != nil {
		f.fail(key)
	}
	return s
}

func (f *staffFields) optStr(key string) *string {
	if f.fields[key].IsNull() {
		return nil
	}
	s := f.str(key)
	return &s
}

func (f *staffFields) num(key string) int64 {
	n, err := f.fields[key].AsNonNegativeInt64()
	if err != nil {
		f.fail(key)
	}
	return n
}

func (f *staffFields) optInt(key string) *int {
	if f.fields[key].IsNull() {
		return nil
	}
	n := int(f.num(key))
	return &n
}

func (f *staffFields) when(key string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, f.str(key))
	if err != nil {
		f.fail(key)
	}
	return t
}

func (f *staffFields) steps(key string) []string {
	arr, err := f.fields[key].AsArray()
	if err != nil {
		f.fail(key)
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, v := range arr {
		s, err := v.AsString()
		if err != nil {
			f.fail(key)
		}
		out = append(out, s)
	}
	return out
}

// ReadAssignment reads the assignment seq of run strictly: its start, and
// its end when written. Contract: a missing start is privatefile.ErrNotExist;
// a record of another form, a member the reader does not know or sees twice,
// a string that is not UTF-8, or a start and an end of another run or
// number is unreadable (errRecord).
func (r WorkspaceRecords) ReadAssignment(run string, seq int) (Assignment, error) {
	name := assignmentFile(run, seq, partStart)
	fields, err := r.readStaffRecord(name, "version", "run", "seq", "workflow", "step", "branch", "pr", "command", "pane", "agent", "model", "effort", "head", "threads", "class", "sent_at")
	if err != nil {
		return Assignment{}, err
	}
	f := staffFields{file: name, fields: fields}
	start := AssignmentStart{
		Version: int(f.num("version")), Run: f.str("run"), Seq: int(f.num("seq")),
		Workflow: f.str("workflow"), Step: f.str("step"), Branch: f.str("branch"), PR: f.optInt("pr"),
		Command: f.str("command"), Pane: f.str("pane"), Agent: f.str("agent"), Model: f.str("model"),
		Effort: f.str("effort"), Head: f.str("head"), Threads: int(f.num("threads")), Class: f.optStr("class"),
		SentAt: f.when("sent_at"),
	}
	if f.err != nil {
		return Assignment{}, f.err
	}
	if err := start.check(); err != nil {
		return Assignment{}, err
	}
	if start.Run != run || start.Seq != seq {
		return Assignment{}, recordFault(name, "another run or number")
	}
	end, err := r.readAssignmentEnd(run, seq)
	if err != nil {
		return Assignment{}, err
	}
	return Assignment{Start: start, End: end}, nil
}

func (r WorkspaceRecords) readAssignmentEnd(run string, seq int) (*AssignmentEnd, error) {
	name := assignmentFile(run, seq, partEnd)
	fields, err := r.readStaffRecord(name, "version", "run", "seq", "ended_at", "session", "inputs", "state", "head", "threads", "result", "outcome", "stop", "next")
	if errors.Is(err, privatefile.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f := staffFields{file: name, fields: fields}
	end := AssignmentEnd{
		Version: int(f.num("version")), Run: f.str("run"), Seq: int(f.num("seq")), EndedAt: f.when("ended_at"),
		Session: f.optStr("session"), Inputs: f.steps("inputs"), State: f.optStr("state"), Head: f.optStr("head"),
		Threads: f.optInt("threads"), Result: f.str("result"), Outcome: f.optStr("outcome"), Stop: f.optStr("stop"),
		Next: f.optStr("next"),
	}
	if f.err != nil {
		return nil, f.err
	}
	if err := end.check(); err != nil {
		return nil, err
	}
	if end.Run != run || end.Seq != seq {
		return nil, recordFault(name, "another run or number")
	}
	return &end, nil
}

// runNumbers lists, in order, the numbers of run's records whose names
// match form (the run in its first group, the number in its second, and, for
// an assignment, only its start).
func (r WorkspaceRecords) runNumbers(run string, form *regexp.Regexp) ([]int, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, err
	}
	var seqs []int
	for _, e := range entries {
		m := form.FindStringSubmatch(e.Name())
		if m == nil || m[1] != run || (len(m) > 3 && m[3] != partStart) {
			continue
		}
		n, err := strconv.Atoi(m[2])
		if err != nil {
			return nil, recordFault(e.Name(), "number")
		}
		seqs = append(seqs, n)
	}
	slices.Sort(seqs)
	return seqs, nil
}

// Assignments reads every assignment of run strictly, in order of number.
// Contract: one unreadable record makes the whole list unreadable, never
// read in part, so a /fixpr is never counted short.
func (r WorkspaceRecords) Assignments(run string) ([]Assignment, error) {
	seqs, err := r.runNumbers(run, assignmentFileName)
	if err != nil {
		return nil, err
	}
	out := make([]Assignment, 0, len(seqs))
	for _, seq := range seqs {
		a, err := r.ReadAssignment(run, seq)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// StaffWaits reads every wait record of run strictly, in order of number,
// with the same contract as Assignments.
func (r WorkspaceRecords) StaffWaits(run string) ([]StaffWait, error) {
	seqs, err := r.runNumbers(run, staffWaitFileName)
	if err != nil {
		return nil, err
	}
	out := make([]StaffWait, 0, len(seqs))
	for _, seq := range seqs {
		name := staffWaitFile(run, seq)
		fields, err := r.readStaffRecord(name, "version", "run", "seq", "phase", "max_assignment", "assignment", "session", "inputs", "waited_ms", "created_at")
		if err != nil {
			return nil, err
		}
		f := staffFields{file: name, fields: fields}
		w := StaffWait{
			Version: int(f.num("version")), Run: f.str("run"), Seq: int(f.num("seq")), Phase: f.str("phase"),
			MaxAssignment: int(f.num("max_assignment")), Assignment: f.optInt("assignment"), Session: f.optStr("session"),
			Inputs: f.steps("inputs"), WaitedMillis: f.num("waited_ms"), CreatedAt: f.when("created_at"),
		}
		if f.err != nil {
			return nil, f.err
		}
		if err := w.check(); err != nil {
			return nil, err
		}
		if w.Run != run || w.Seq != seq {
			return nil, recordFault(name, "another run or number")
		}
		out = append(out, w)
	}
	return out, nil
}

// assignmentRuns lists, in order, the run IDs that have an assignment
// record (a start or an end) in the workspace's directory.
func (r WorkspaceRecords) assignmentRuns() ([]string, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, err
	}
	var runs []string
	for _, e := range entries {
		m := assignmentFileName.FindStringSubmatch(e.Name())
		if m == nil || slices.Contains(runs, m[1]) {
			continue
		}
		runs = append(runs, m[1])
	}
	slices.Sort(runs)
	return runs, nil
}

// allAssignments reads every assignment of every run strictly, run by run.
// Contract: one unreadable record makes the whole list unreadable, so an
// assignment without its end is never missed.
func (r WorkspaceRecords) allAssignments() ([]Assignment, error) {
	runs, err := r.assignmentRuns()
	if err != nil {
		return nil, err
	}
	var out []Assignment
	for _, run := range runs {
		as, err := r.Assignments(run)
		if err != nil {
			return nil, err
		}
		out = append(out, as...)
	}
	return out, nil
}

// staffNextDir is the directory below a worktree's records whose exclusion
// one staff-next call holds from its ancestry check to its end, and
// staff-release takes before it releases. cachelock keeps one exclusion per
// directory, and the worktree's own directory holds the worktree's
// exclusion, so this one needs a directory of its own; its name is no
// record's.
const staffNextDir = "staff-next"

// ErrStaffNextRunning reports that a staff-next call holds the staff
// exclusion of the worktree, so another staff-next or a staff-release does
// nothing now.
var ErrStaffNextRunning = errors.New("a staff-next call is running for this worktree")

// lockStaffNext takes the staff exclusion without waiting. Contract: a held
// exclusion is ErrStaffNextRunning and nothing else is done; the directory
// is created below the worktree's records when missing; the holder closes
// the result, and the exclusion also ends with the process.
func (r WorkspaceRecords) lockStaffNext() (*cachelock.Lock, error) {
	if err := privatefile.MkdirBelow(r.dir, []string{staffNextDir}); err != nil {
		return nil, err
	}
	lock, err := cachelock.Acquire(filepath.Join(r.dir, staffNextDir))
	if errors.Is(err, cachelock.ErrLocked) {
		return nil, ErrStaffNextRunning
	}
	if err != nil {
		return nil, err
	}
	return lock, nil
}

// ReadStaffRunEnd reads run's end record strictly, nil when none is written.
func (r WorkspaceRecords) ReadStaffRunEnd(run string) (*StaffRunEnd, error) {
	name := staffRunEndFile(run)
	fields, err := r.readStaffRecord(name, "version", "run", "pr", "result", "stop", "at")
	if errors.Is(err, privatefile.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f := staffFields{file: name, fields: fields}
	e := StaffRunEnd{Version: int(f.num("version")), Run: f.str("run"), PR: int(f.num("pr")), Result: f.str("result"), Stop: f.optStr("stop"), At: f.when("at")}
	if f.err != nil {
		return nil, f.err
	}
	if err := e.check(); err != nil {
		return nil, err
	}
	if e.Run != run {
		return nil, recordFault(name, "another run")
	}
	return &e, nil
}

// cleanupStaffRecords removes the staff records chief's start may remove:
// the assignments with an end, the waits, and the run ends written more
// than staffRecordMaxAge before now, of runs other than the active one.
// Contract: an assignment without an end, a record of the active run, the
// staff-active and staff-pane records are never removed; when the
// staff-active record cannot be read, nothing is removed; an assignment's
// start goes before its end, so a stop halfway never leaves a start without
// its end (an end alone is harmless, while a start alone would read as a
// send whose arrival is unknown); an unreadable record is kept and reported.
func (h *HeldWorkspace) cleanupStaffRecords(now time.Time) error {
	current, err := h.activeStaffRun()
	if err != nil {
		return fmt.Errorf("the staff records are kept: %w", err)
	}
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		return err
	}
	old := func(t time.Time) bool { return now.Sub(t) > staffRecordMaxAge }
	var errs []error
	remove := func(name string) bool {
		if err := privatefile.Remove(filepath.Join(h.dir, name)); err != nil && !errors.Is(err, privatefile.ErrNotExist) {
			errs = append(errs, err)
			return false
		}
		return true
	}
	waitRuns := map[string]struct{}{}
	for _, e := range entries {
		name := e.Name()
		if m := assignmentFileName.FindStringSubmatch(name); m != nil {
			if m[1] != current {
				if err := h.cleanupAssignment(m[1], m[2], m[3], old, remove); err != nil {
					errs = append(errs, err)
				}
			}
			continue
		}
		if m := staffWaitFileName.FindStringSubmatch(name); m != nil && m[1] != current {
			waitRuns[m[1]] = struct{}{}
			continue
		}
		if m := staffRunEndName.FindStringSubmatch(name); m != nil && m[1] != current {
			if err := h.cleanupRunEnd(m[1], old, remove); err != nil {
				errs = append(errs, err)
			}
		}
	}
	for _, run := range slices.Sorted(maps.Keys(waitRuns)) {
		waits, err := h.StaffWaits(run)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, w := range waits {
			if old(w.CreatedAt) {
				remove(staffWaitFile(run, w.Seq))
			}
		}
	}
	return errors.Join(errs...)
}

// activeStaffRun returns the run of the staff-active record, "" when there
// is none, and an error when it cannot be read.
func (r WorkspaceRecords) activeStaffRun() (string, error) {
	state, active, err := r.StaffActive()
	switch {
	case state == StaffActiveUnreadable && err == nil:
		return "", recordFault(staffActiveFile, "unreadable")
	case state == StaffActiveUnreadable:
		return "", err
	case active == nil:
		return "", nil
	default:
		return active.Run, nil
	}
}

// cleanupAssignment removes the assignment seqText of run when it has an end
// that old says is old, its start first; part is the file found. An end
// whose start is gone (a cleanup that stopped between the two) is removed
// alone when old. An unreadable assignment is kept and returned as an error.
func (h *HeldWorkspace) cleanupAssignment(run, seqText, part string, old func(time.Time) bool, remove func(string) bool) error {
	seq, err := strconv.Atoi(seqText)
	if err != nil {
		return recordFault(assignmentFile(run, 0, part), "number")
	}
	if part == partEnd {
		_, err := os.Lstat(filepath.Join(h.dir, assignmentFile(run, seq, partStart)))
		switch {
		case err == nil:
			return nil // the start's turn removes both
		case !errors.Is(err, fs.ErrNotExist):
			return err
		}
		end, err := h.readAssignmentEnd(run, seq)
		if err != nil {
			return err
		}
		if end != nil && old(end.EndedAt) {
			remove(assignmentFile(run, seq, partEnd))
		}
		return nil
	}
	a, err := h.ReadAssignment(run, seq)
	if err != nil {
		return err
	}
	if a.End == nil || !old(a.End.EndedAt) {
		return nil
	}
	if remove(assignmentFile(run, seq, partStart)) {
		remove(assignmentFile(run, seq, partEnd))
	}
	return nil
}

// cleanupRunEnd removes run's end record when old says it is old. An
// unreadable record is kept and returned as an error.
func (h *HeldWorkspace) cleanupRunEnd(run string, old func(time.Time) bool, remove func(string) bool) error {
	e, err := h.ReadStaffRunEnd(run)
	if err != nil {
		return err
	}
	if e != nil && old(e.At) {
		remove(staffRunEndFile(run))
	}
	return nil
}
