package chief

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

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
	gitBlobIDForm = regexp.MustCompile(`^[0-9a-f]{40}$`)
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
