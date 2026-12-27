package chief

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cachelock"
	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/privatefile"
)

// Protocol is the number of the command-line and output contract. The skill
// that drives the tool passes the same number with --protocol, so an old
// install is refused instead of misread.
const Protocol = 18

// errRecord reports a record that is not in the accepted form.
var errRecord = errors.New("unreadable record")

var (
	// ErrNoStateBase reports that the directory the state directory lives
	// under does not exist.
	ErrNoStateBase = errors.New("the base of the state directory does not exist")
	// ErrNotStarted reports a subcommand run before start took the lock.
	ErrNotStarted = errors.New("chief has not been started in this session")
	// ErrNotOwner reports a caller that is not the lock's owner.
	ErrNotOwner = errors.New("the caller does not own the chief lock")
	// ErrLockHeld reports a lock whose owner is another live chief.
	ErrLockHeld = errors.New("another chief holds the lock")
	// ErrLockUnverifiable reports that the lock's owner could not be
	// checked, so the lock is not taken.
	ErrLockUnverifiable = errors.New("the owner of the chief lock cannot be checked")
	// ErrNoSession reports a caller whose Herdr agent session is unknown.
	ErrNoSession = errors.New("the calling pane has no agent session")
	// ErrPaneMismatch reports a HERDR_PANE_ID that names a pane whose agent
	// works in another worktree than the caller: the environment was
	// inherited from another pane, so chief cannot tell its own workspace.
	ErrPaneMismatch = errors.New("HERDR_PANE_ID names a pane in another worktree than this process")
	// errWorkDir reports a working directory that could not be read; it is
	// a failure of the tool, not a refusal.
	errWorkDir = errors.New("the working directory cannot be read")
)

// Env is the part of the process environment the tool reads. The entry point
// fills it once; nothing below it reads the environment.
type Env struct {
	// PaneID is HERDR_PANE_ID: the pane chief runs in, empty outside Herdr.
	PaneID string
	// WorkDir is the process's working directory, which ResolveOwner checks
	// against the worktree of PaneID's agent. The entry point sets it.
	WorkDir string
	// XDGStateHome, Home, and ClaudeConfigDir are the variables of the same
	// names.
	XDGStateHome    string
	Home            string
	ClaudeConfigDir string
	// PPID is the tool's parent process, where the staff subcommands'
	// ancestry check starts. The entry point sets it from os.Getppid.
	PPID int64
	// PID is the tool's own process, which checkStaffCaller compares with the
	// pane's foreground process group. Zero, not set, passes no check.
	PID int64
}

// ReadEnv reads Env with lookup, which is os.LookupEnv in the entry point.
func ReadEnv(lookup func(string) (string, bool)) Env {
	get := func(name string) string {
		v, _ := lookup(name)
		return v
	}
	return Env{
		PaneID:          get("HERDR_PANE_ID"),
		XDGStateHome:    get("XDG_STATE_HOME"),
		Home:            get("HOME"),
		ClaudeConfigDir: get("CLAUDE_CONFIG_DIR"),
	}
}

// StateBase returns the directory the state directory lives under:
// XDG_STATE_HOME when it is an absolute path, else $HOME/.local/state, as the
// XDG specification says. It fails when neither gives an absolute path.
func StateBase(env Env) (string, error) {
	if filepath.IsAbs(env.XDGStateHome) {
		return env.XDGStateHome, nil
	}
	if filepath.IsAbs(env.Home) {
		return filepath.Join(env.Home, ".local", "state"), nil
	}
	return "", fmt.Errorf("%w: neither XDG_STATE_HOME nor HOME is an absolute path", ErrNoStateBase)
}

// recordLimit caps a record read. The largest record is a PR detail, whose
// text is capped at 64 KiB; JSON escapes a character into at most six
// bytes, so the cap leaves room for a text of only escaped characters.
const recordLimit = 512 << 10

// lockFile is the chief lock's file name; noticePrefix starts a notice
// record's.
const (
	lockFile     = "lock.json"
	noticePrefix = "notice-"
	recordSuffix = ".json"
)

// Store is the state directory: the records and the lock of chief. Every
// file in it is created and read with internal/privatefile.
type Store struct {
	dir string
	// betweenStaleReadAndLock runs after a lock was judged stale and before
	// the directory's exclusion is taken; the takeover tests use it to place
	// a live owner's lock in that gap. It is nil outside the tests.
	betweenStaleReadAndLock func()
	// beforeCreate runs before each record is created and fails the
	// creation when it returns an error; the send tests use it to see the
	// order of a send's records and to make one fail. It is nil outside the
	// tests.
	beforeCreate func(name string) error
}

// OpenStore creates the state directory $base/yt2column/chief when it is
// missing and returns it. A missing base is ErrNoStateBase: privatefile
// creates below an existing directory only.
func OpenStore(base string) (Store, error) {
	if err := privatefile.MkdirBelow(base, []string{"yt2column", "chief"}); err != nil {
		if errors.Is(err, privatefile.ErrBaseMissing) {
			return Store{}, fmt.Errorf("%w: %s", ErrNoStateBase, base)
		}
		return Store{}, err
	}
	return Store{dir: filepath.Join(base, "yt2column", "chief")}, nil
}

// Dir returns the resolved path of the state directory.
func (s Store) Dir() string { return s.dir }

// create writes a new record; a record of that name is never replaced.
func (s Store) create(name string, v any) error {
	if s.beforeCreate != nil {
		if err := s.beforeCreate(name); err != nil {
			return err
		}
	}
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = privatefile.Create(filepath.Join(s.dir, name), data)
	return err
}

// read reads a record into v. A record with a member the reader does not know
// is unreadable, never read in part.
func (s Store) read(name string, v any) error {
	data, err := privatefile.Read(filepath.Join(s.dir, name), recordLimit)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("record %s: %w", name, err)
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return fmt.Errorf("%w: record %s: trailing data", errRecord, name)
	}
	return nil
}

// Owner is who holds the chief lock: the pane chief runs in and the Herdr
// agent session of that pane.
type Owner struct {
	Pane    string `json:"pane"`
	Session string `json:"session"`
}

// lockRecord is the content of the lock file.
type lockRecord struct {
	Owner
	Started time.Time `json:"started"`
}

// ResolveOwner returns the caller's owner identity: its pane and the session
// Herdr holds for the pane. A pane without a session cannot own the lock,
// since the session is what tells a cleared chief session from the same one.
// Contract: HERDR_PANE_ID is trusted only when its pane's agent works in the
// caller's worktree. A process can inherit HERDR_PANE_ID from another pane
// (seen in the PR-7 live check after Herdr was restarted); chief would then
// take that pane's workspace for its own, leave it out of the table, and
// list its own workspace as a task workspace, so it is ErrPaneMismatch. A
// working directory that is not absolute (os.Getwd failed) is a failure,
// not a mismatch.
func ResolveOwner(ctx context.Context, cmds Commands, env Env) (Owner, error) {
	pane, err := ParsePaneID(env.PaneID)
	if err != nil {
		return Owner{}, err
	}
	agent, err := NewHerdr(cmds).Agent(ctx, pane)
	if err != nil {
		return Owner{}, err
	}
	if !filepath.IsAbs(env.WorkDir) {
		// The working directory could not be read (or was set wrong): a
		// failure of the tool, not an inherited HERDR_PANE_ID.
		return Owner{}, fmt.Errorf("%w (got %q)", errWorkDir, env.WorkDir)
	}
	own, err := CanonicalWorktree(ctx, cmds, env.WorkDir)
	if err != nil {
		return Owner{}, fmt.Errorf("read the working directory's worktree: %w", err)
	}
	panes, err := CanonicalWorktree(ctx, cmds, agent.Dir)
	if err != nil {
		return Owner{}, fmt.Errorf("read the worktree of pane %s: %w", pane, err)
	}
	if panes != own {
		return Owner{}, fmt.Errorf("%w: pane %s works in %s, this process in %s", ErrPaneMismatch, pane, agent.Dir, own)
	}
	if agent.Session == "" {
		return Owner{}, ErrNoSession
	}
	return Owner{Pane: pane.String(), Session: agent.Session}, nil
}

// StartResult says what Start did.
type StartResult struct {
	// TookOver is true when a stale lock was replaced.
	TookOver bool
	// CleanupError is why some finished session's record could not be
	// removed; the lock is taken regardless.
	CleanupError error
	// Removed counts the notice, round, observation, and history records
	// of finished sessions that were removed, with the names of no history
	// record's form that start with the history records' prefix.
	Removed int
	// Stopped counts the sends found without an end, each of which stopped
	// its workspace.
	Stopped int
	// RemovedSends counts the send and detail records removed.
	RemovedSends int
}

// Start takes the chief lock for caller and cleans up records of finished
// sessions. Contract: the lock is created, never overwritten; a lock whose
// owner is another live chief is ErrLockHeld; a stale lock is replaced only
// while the exclusion of the state directory is held, and it is judged stale
// again under that exclusion, so two chiefs that start at once cannot both
// win; Herdr unreadable is ErrLockUnverifiable. After the lock, every send
// left without an end becomes a stop of its workspace before any record is
// removed. A history record of the caller's session is never removed; a
// name that starts with the history records' prefix but is of no record's
// form is removed only when the start took over the lock of another session,
// since the history reader counts such a name as the current session's and
// the same session's start must not drop an event that names another task.
func (s Store) Start(ctx context.Context, herdr Herdr, caller Owner, now time.Time) (StartResult, error) {
	var res StartResult
	rec := lockRecord{Owner: caller, Started: now.UTC()}
	err := s.create(lockFile, rec)
	// malformed is true only when the lock of another session was taken
	// over: a lock this start created names no session before it (the lock
	// may have been removed by hand), and the same session may take over its
	// own lock from another pane.
	malformed := false
	switch {
	case err == nil:
	case errors.Is(err, privatefile.ErrExist):
		took, replaced, err := s.settleExistingLock(ctx, herdr, caller, rec)
		if err != nil {
			return res, err
		}
		res.TookOver, malformed = took, took && replaced != caller.Session
	default:
		return res, err
	}
	settled, settleErr := s.settleWorkspaces(now, caller.Session, malformed)
	res.Stopped, res.RemovedSends = settled.stopped, settled.removed
	removed, err := s.removeFinishedSessions(caller.Session)
	res.Removed = removed + settled.traces
	// A record that cannot be settled or removed does not undo the lock; it
	// is reported and left for the human.
	res.CleanupError = errors.Join(settleErr, err)
	return res, nil
}

// settleExistingLock handles a lock that already exists: the caller's own
// lock is kept, a live owner's lock refuses, a stale lock is taken over.
// replaced is the session of the lock taken over, "" when none was.
func (s Store) settleExistingLock(ctx context.Context, herdr Herdr, caller Owner, rec lockRecord) (took bool, replaced string, err error) {
	held, err := s.readLock()
	if err != nil {
		return false, "", err
	}
	if held.Owner == caller {
		return false, "", nil
	}
	live, err := ownerLive(ctx, herdr, held.Owner)
	if err != nil {
		return false, "", err
	}
	if live {
		return false, "", ErrLockHeld
	}
	if s.betweenStaleReadAndLock != nil {
		s.betweenStaleReadAndLock()
	}
	// The exclusion is held for the whole takeover, so the lock read and
	// judged below is the one that is replaced.
	excl, err := cachelock.Acquire(s.dir)
	if errors.Is(err, cachelock.ErrLocked) {
		return false, "", fmt.Errorf("%w: %w", ErrLockHeld, err)
	}
	if err != nil {
		return false, "", err
	}
	defer func() { _ = excl.Close() }()
	held, err = s.readLock()
	if err != nil {
		return false, "", err
	}
	if held.Owner != caller {
		live, err := ownerLive(ctx, herdr, held.Owner)
		if err != nil {
			return false, "", err
		}
		if live {
			return false, "", ErrLockHeld
		}
		if err := privatefile.Remove(filepath.Join(s.dir, lockFile)); err != nil {
			return false, "", err
		}
		if err := s.create(lockFile, rec); err != nil {
			if errors.Is(err, privatefile.ErrExist) {
				// Another chief created its lock first.
				return false, "", ErrLockHeld
			}
			return false, "", err
		}
		return true, held.Session, nil
	}
	return false, "", nil
}

// readLock reads the lock; a lock that cannot be read is not taken over,
// since its owner is unknown.
func (s Store) readLock() (lockRecord, error) {
	var rec lockRecord
	if err := s.read(lockFile, &rec); err != nil {
		return lockRecord{}, fmt.Errorf("%w: %w", ErrLockUnverifiable, err)
	}
	if rec.Pane == "" || rec.Session == "" {
		return lockRecord{}, fmt.Errorf("%w: the lock names no owner", ErrLockUnverifiable)
	}
	return rec, nil
}

// ownerLive reports whether the pane of owner exists in Herdr with the
// recorded session. A pane that is gone, or one with another session (after
// /clear), is not live. Herdr unreadable is an error, never "not live".
func ownerLive(ctx context.Context, herdr Herdr, owner Owner) (bool, error) {
	agents, err := herdr.Agents(ctx)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrLockUnverifiable, err)
	}
	for _, a := range agents {
		if a.Pane.String() == owner.Pane {
			return a.Session == owner.Session, nil
		}
	}
	return false, nil
}

// Require checks that start ran and caller is its owner, for every
// subcommand but start.
func (s Store) Require(caller Owner) error {
	var rec lockRecord
	err := s.read(lockFile, &rec)
	switch {
	case errors.Is(err, privatefile.ErrNotExist):
		return ErrNotStarted
	case err != nil:
		return fmt.Errorf("%w: %w", ErrLockUnverifiable, err)
	case rec.Owner != caller:
		return ErrNotOwner
	}
	return nil
}

// hashName returns the hex of the first 16 bytes of the SHA-256 of s, for a
// record's file name.
// Its form is the form of an item ID too (itemIDForm).
func hashName(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

// noticeName is the file name of the notice record of item in session.
func noticeName(session string, item ItemID) string {
	return noticePrefix + hashName(session) + "-" + hashName(string(item)) + recordSuffix
}

// noticeFileName is the exact form noticeName makes, so a file of another
// kind in the directory is never taken for a notice record.
var noticeFileName = regexp.MustCompile(`^notice-[0-9a-f]{32}-[0-9a-f]{32}\.json$`)

// noticeRecord is the content of a notice record.
type noticeRecord struct {
	Session   string    `json:"session"`
	Item      ItemID    `json:"item"`
	FirstSeen time.Time `json:"first_seen"`
	// Number is the item's number in the session's lists, 0 when none
	// could be given.
	Number int `json:"number"`
}

// Observe records that item was seen in session. It returns when the item
// was first seen and whether this call is the first. Contract: an existing
// record is never rewritten, so the first time stays; a record that cannot
// be created gives now and isNew true (the item is shown, possibly again,
// rather than lost), and a record that exists but cannot be read gives now
// and isNew false.
func (s Store) Observe(session string, item ItemID, now time.Time) (first time.Time, isNew bool, err error) {
	name := noticeName(session, item)
	var rec noticeRecord
	err = s.read(name, &rec)
	if err == nil {
		return rec.FirstSeen, false, nil
	}
	now = now.UTC()
	if !errors.Is(err, privatefile.ErrNotExist) {
		return now, false, err
	}
	// A number that cannot be found leaves the item unnumbered; it is still
	// shown and chosen by its label, and the failure is returned so the
	// round reports it.
	number, nerr := s.nextNoticeNumber(session)
	if nerr != nil {
		number = 0
		nerr = fmt.Errorf("number the item: %w", nerr)
	}
	if err := s.create(name, noticeRecord{Session: session, Item: item, FirstSeen: now.UTC(), Number: number}); err != nil {
		if errors.Is(err, privatefile.ErrExist) {
			// Another chief process made it first; read what it wrote.
			if rerr := s.read(name, &rec); rerr != nil {
				return now, false, rerr
			}
			return rec.FirstSeen, false, nil
		}
		return now, true, err
	}
	return now, true, nerr
}

// nextNoticeNumber returns the number for a new item of session: one above
// the highest number the session's notice records hold. Contract: a number
// is never given to two items of one session, as long as one round stamps
// its items at a time (the /chief definition runs one round at a time), and
// a number stays with its item for the session, after the item is gone too.
func (s Store) nextNoticeNumber(session string) (int, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, err
	}
	highest := 0
	for _, e := range entries {
		name := e.Name()
		if !noticeFileName.MatchString(name) || !strings.HasPrefix(name, noticePrefix+hashName(session)+"-") {
			continue
		}
		var rec noticeRecord
		if err := s.read(name, &rec); err != nil {
			return 0, err
		}
		highest = max(highest, rec.Number)
	}
	return highest + 1, nil
}

// NoticeNumber returns the number the notice record of item in session
// holds, 0 when it holds none.
func (s Store) NoticeNumber(session string, item ItemID) (int, error) {
	var rec noticeRecord
	if err := s.read(noticeName(session, item), &rec); err != nil {
		return 0, err
	}
	return rec.Number, nil
}

// sessionRecordKinds are the records kept per chief session, each with the
// exact form of its name and the prefix its session's hash follows. A
// session's records of these kinds are removed by the start of another.
var sessionRecordKinds = []struct {
	prefix string
	form   *regexp.Regexp
}{
	{noticePrefix, noticeFileName},
	{roundPrefix, roundFileName},
	{observePrefix, observeFileName},
}

// removeFinishedSessions removes the notice, round, and observation records
// of sessions other than session. A name of no such form, and a record of
// the current session, are left alone.
func (s Store) removeFinishedSessions(session string) (int, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, err
	}
	removed := 0
	var errs []error
	for _, e := range entries {
		name := e.Name()
		for _, kind := range sessionRecordKinds {
			if !kind.form.MatchString(name) || strings.HasPrefix(name, kind.prefix+hashName(session)+"-") {
				continue
			}
			if err := privatefile.Remove(filepath.Join(s.dir, name)); err != nil && !errors.Is(err, privatefile.ErrNotExist) {
				errs = append(errs, err)
				continue
			}
			removed++
		}
	}
	return removed, errors.Join(errs...)
}

// Worktree is a worktree path made canonical: absolute, with links resolved.
// Only CanonicalWorktree (for a worktree that exists) and TaskSpace.Worktree
// (for the one chief is about to make) make one, so a record keyed by a
// worktree cannot be looked up with a path that was never made canonical.
// The readers of a record that names its worktree (Created and the history
// reader) also make one from the record, and accept it only when its hash is
// the name of the directory that holds the record, so it is a path one of
// the two made.
type Worktree struct {
	path string
}

// String returns the path.
func (w Worktree) String() string { return w.path }

// CanonicalWorktree returns the worktree that contains dir as an absolute
// path with its symbolic links resolved. Contract: the same worktree reached
// through a link (macOS's /private among them) gives one path, so a record
// kept under its name is found again.
func CanonicalWorktree(ctx context.Context, cmds Commands, dir string) (Worktree, error) {
	out, err := cmds.git(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Worktree{}, err
	}
	top := strings.TrimSpace(string(out))
	if !filepath.IsAbs(top) {
		return Worktree{}, fmt.Errorf("%w: git rev-parse --show-toplevel gave %q", errGitOutput, top)
	}
	resolved, err := filepath.EvalSymlinks(top)
	if err != nil {
		return Worktree{}, err
	}
	return Worktree{path: resolved}, nil
}

// workspaceDirOf is the name of a worktree's directory: the hex SHA-256 of
// its canonical path.
func workspaceDirOf(w Worktree) string {
	sum := sha256.Sum256([]byte(w.path))
	return hex.EncodeToString(sum[:])
}

// WorkspaceDir returns the directory of the records of one worktree, creating
// it. The name is the hex SHA-256 of the canonical path, so a record and the
// exclusion kept in it follow the worktree and not the way it was reached.
func (s Store) WorkspaceDir(canonical Worktree) (string, error) {
	name := workspaceDirOf(canonical)
	if err := privatefile.MkdirBelow(s.dir, []string{name}); err != nil {
		return "", err
	}
	return filepath.Join(s.dir, name), nil
}

// ErrWorkspaceBusy reports that another send holds the workspace's
// exclusion, so nothing is sent to it now.
var ErrWorkspaceBusy = errors.New("another send holds the workspace")

// Record file names in a workspace's directory.
const (
	stopFile     = "stop.json"
	sendPrefix   = "send-"
	startSuffix  = "-start.json"
	endSuffix    = "-end.json"
	detailPrefix = "detail-"
	reportPrefix = "report-"
)

var (
	// sendFileName is a send record's name: the send's ID (the start time in
	// nanoseconds, then random hex, so names sort by time) and its half.
	sendFileName = regexp.MustCompile(`^send-([0-9]{20}-[0-9a-f]{16})-(start|end)\.json$`)
	// detailFileName is a PR detail record's name: the PR number and the
	// head commit.
	detailFileName = regexp.MustCompile(`^detail-([1-9][0-9]*)-([0-9a-f]{40})\.json$`)
	// reportFileName is a report record's name: the PR number and the head
	// commit.
	reportFileName = regexp.MustCompile(`^report-([1-9][0-9]*)-([0-9a-f]{40})\.json$`)
	// workspaceDirName is the name WorkspaceDir gives a worktree's
	// directory.
	workspaceDirName = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// detailMaxAge is how long a PR detail record or a report record is kept;
// start removes older ones.
const detailMaxAge = 14 * 24 * time.Hour

// WorkspaceRecords is the directory of one worktree's records: its sends,
// its stop, and its PR details.
type WorkspaceRecords struct {
	dir string
	// beforeCreate is the store's test hook, carried to the records.
	beforeCreate func(name string) error
}

// Records returns the records of a worktree, creating their directory.
func (s Store) Records(w Worktree) (WorkspaceRecords, error) {
	dir, err := s.WorkspaceDir(w)
	if err != nil {
		return WorkspaceRecords{}, err
	}
	return WorkspaceRecords{dir: dir, beforeCreate: s.beforeCreate}, nil
}

// existingRecords returns the records of a worktree without creating
// anything: ok is false when the worktree has no directory yet.
func (s Store) existingRecords(w Worktree) (WorkspaceRecords, bool, error) {
	dir := filepath.Join(s.dir, workspaceDirOf(w))
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return WorkspaceRecords{}, false, nil
	case err != nil:
		return WorkspaceRecords{}, false, err
	case !info.IsDir():
		return WorkspaceRecords{}, false, fmt.Errorf("%w: %s is not a directory", errRecord, dir)
	}
	return WorkspaceRecords{dir: dir, beforeCreate: s.beforeCreate}, true, nil
}

// absentRecords is the records of w whose directory existingRecords found
// missing: every record reads as absent, and nothing may be written to it.
func (s Store) absentRecords(w Worktree) WorkspaceRecords {
	return WorkspaceRecords{dir: filepath.Join(s.dir, workspaceDirOf(w)), beforeCreate: s.beforeCreate}
}

func (r WorkspaceRecords) store() Store { return Store{dir: r.dir, beforeCreate: r.beforeCreate} }

// HeldWorkspace is a worktree's records while its exclusion is held. Only
// Lock makes one, so a send record, a stop, or a release is written only
// under the exclusion.
type HeldWorkspace struct {
	WorkspaceRecords
	lock *cachelock.Lock
}

// Lock takes the worktree's exclusion without waiting. Contract: a held
// exclusion is ErrWorkspaceBusy and nothing else is done; the holder closes
// the result, which ends the exclusion.
func (r WorkspaceRecords) Lock() (*HeldWorkspace, error) {
	lock, err := cachelock.Acquire(r.dir)
	if errors.Is(err, cachelock.ErrLocked) {
		return nil, fmt.Errorf("%w: %w", ErrWorkspaceBusy, err)
	}
	if err != nil {
		return nil, err
	}
	return &HeldWorkspace{WorkspaceRecords: r, lock: lock}, nil
}

// Close ends the exclusion.
func (h *HeldWorkspace) Close() error { return h.lock.Close() }

// SendRecord is the start of one send: the pane, what is typed in order,
// and the agent and model it goes to.
type SendRecord struct {
	ID      string    `json:"id"`
	Pane    string    `json:"pane"`
	Input   string    `json:"input"`
	Command string    `json:"command"`
	Agent   string    `json:"agent"`
	Model   string    `json:"model"`
	Prompts []string  `json:"prompts"`
	Started time.Time `json:"started"`
	// Kind is the paneinput.CommandKind name of the command a command send
	// typed ("mkreq", "mkarch", "mkplan", "runplan", "runpr", "mergemain"),
	// and Arg its argument as typed. Only a command send writes them; they
	// are "" on a reset, a relay, and a record written before they existed.
	// The running command is read from them, never from Command's text.
	Kind string `json:"kind"`
	Arg  string `json:"arg"`
	// PR and Head are the pull request number and head commit a /mergemain
	// send targets. Only a /mergemain send writes them; they are omitted on
	// every other send.
	PR   int      `json:"pr,omitempty"`
	Head CommitID `json:"head,omitzero"`
	// Fixpr is why a /fixpr send went where it did: the class and the route
	// decided for the PR. Only a /fixpr send writes it; it is omitted on every
	// other send.
	Fixpr *FixprSendRecord `json:"fixpr,omitempty"`
}

// FixprSendRecord is the basis of one /fixpr send, kept so that a send to the
// DeepSeek service (the route of a plan PR of the requirement low) can be
// explained afterwards by the plan line that put the PR there. Its form is
// not part of the contract with /chief.
type FixprSendRecord struct {
	PR int `json:"pr"`
	// Head is H, the worktree's HEAD, and Main is C, the origin/main commit
	// the class and the routing table were read from.
	Head CommitID `json:"head"`
	Main CommitID `json:"main"`
	// Class is the class name (fixprroute.Class.String) and Row the routing
	// table row it names.
	Class string `json:"class"`
	Row   string `json:"row"`
	// PlanPath, PlanTarget, Value, and Written are set for a plan PR (and a
	// PR whose plan value is unreadable or absent): the plan, the marker
	// target, the requirement kind, and the value as written, sanitized.
	PlanPath   string `json:"plan_path,omitempty"`
	PlanTarget string `json:"plan_target,omitempty"`
	Value      string `json:"value,omitempty"`
	Written    string `json:"written,omitempty"`
	// Other is the OtherReason name of a class other PR.
	Other string `json:"other,omitempty"`
}

// check verifies that the record names a decided class and its own row.
func (f FixprSendRecord) check() error {
	class, ok := parseFixprClass(f.Class)
	switch {
	case f.PR <= 0 || f.Head.IsZero() || f.Main.IsZero():
		return fmt.Errorf("%w: fixpr basis lacks the PR, head, or main", errRecord)
	case !ok || class.RoutingRow() != f.Row:
		return fmt.Errorf("%w: fixpr basis names class %q and row %q", errRecord, f.Class, f.Row)
	}
	return nil
}

// sendEnd is the end of one send. Step is the last input step reached
// (recordStepName), nil when written without knowing how far the send got
// (Release, or a record written before Step existed).
type sendEnd struct {
	ID      string    `json:"id"`
	Outcome string    `json:"outcome"`
	Reason  string    `json:"reason"`
	Step    *string   `json:"step,omitempty"`
	Ended   time.Time `json:"ended"`
}

// StopRecord is why a workspace takes no input from chief until release:
// the reason, the tail of the pane's screen, and when.
type StopRecord struct {
	Reason string    `json:"reason"`
	Screen string    `json:"screen"`
	Send   string    `json:"send"`
	At     time.Time `json:"at"`
}

// unknownName is the output's name of any value that is not one of its
// kind's known values.
const unknownName = "unknown"

// noReportName is the output's name of a pane with no last report, the
// same in a send's reason and in what a check found on a pane.
const noReportName = "no_report"

// outcomeUnknown is the end a send gets when its own end was never written:
// whether it was sent cannot be told.
const outcomeUnknown = unknownName

// newSendID returns an ID for a send started at now; IDs sort by time.
func newSendID(now time.Time) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("%020d-%s", now.UnixNano(), hex.EncodeToString(b[:])), nil
}

// recordStepName names a SentStep for a send end record. StepUnknown has its
// own name ("none") so "nothing was typed" is written and stays distinct from
// an absent step member (Release).
func recordStepName(s SentStep) (string, bool) {
	switch s {
	case StepUnknown:
		return nameNone, true
	case StepClear, StepModel, StepEffort, StepNew, StepCommand, StepKey:
		return s.String(), true
	default:
		return "", false
	}
}

// parseRecordStep reads a step name from a send end record.
func parseRecordStep(name string) (SentStep, bool) {
	switch name {
	case nameNone:
		return StepUnknown, true
	case StepClear.String():
		return StepClear, true
	case StepModel.String():
		return StepModel, true
	case StepEffort.String():
		return StepEffort, true
	case StepNew.String():
		return StepNew, true
	case StepCommand.String():
		return StepCommand, true
	case StepKey.String():
		return StepKey, true
	default:
		return StepUnknown, false
	}
}

// BeginSend writes the start of a send before its first input and returns
// its ID. Contract: nothing may be typed when it fails, since a send with no
// start record could not be found if the tool stopped halfway; a /mergemain
// send must carry PR and Head, and no other send may carry them.
func (h *HeldWorkspace) BeginSend(rec SendRecord, now time.Time) (string, error) {
	if rec.Kind == paneinput.CommandMergemain.Name() {
		if rec.PR <= 0 || rec.Head.IsZero() {
			return "", fmt.Errorf("%w: mergemain send requires PR and head", errRecord)
		}
	} else if rec.PR != 0 || !rec.Head.IsZero() {
		return "", fmt.Errorf("%w: PR and head are only for mergemain sends", errRecord)
	}
	if (rec.Kind == paneinput.CommandFixpr.Name()) != (rec.Fixpr != nil) {
		return "", fmt.Errorf("%w: the fixpr basis goes with fixpr sends and only with them", errRecord)
	}
	if rec.Fixpr != nil {
		if err := rec.Fixpr.check(); err != nil {
			return "", err
		}
	}
	id, err := newSendID(now)
	if err != nil {
		return "", err
	}
	rec.ID = id
	rec.Started = now.UTC()
	if err := h.store().create(sendPrefix+id+startSuffix, rec); err != nil {
		return "", err
	}
	return id, nil
}

// EndSend writes the end of the send id with its outcome and the last input
// step reached.
func (h *HeldWorkspace) EndSend(id, outcome, reason string, step SentStep, now time.Time) error {
	name, ok := recordStepName(step)
	if !ok {
		return fmt.Errorf("%w: send step %d", errRecord, step)
	}
	return h.store().create(sendPrefix+id+endSuffix, sendEnd{ID: id, Outcome: outcome, Reason: reason, Step: &name, Ended: now.UTC()})
}

// Stop writes the workspace's stop. A stop that exists already is kept as it
// is: the first reason is the one the human needs.
func (h *HeldWorkspace) Stop(reason, screen, send string, now time.Time) error {
	err := h.store().create(stopFile, StopRecord{Reason: reason, Screen: screen, Send: send, At: now.UTC()})
	if errors.Is(err, privatefile.ErrExist) {
		return nil
	}
	return err
}

// Stopped returns the workspace's stop, or nil when it has none. A stop
// that cannot be read is an error, which the caller treats as stopped.
func (r WorkspaceRecords) Stopped() (*StopRecord, error) {
	var rec StopRecord
	err := r.store().read(stopFile, &rec)
	switch {
	case errors.Is(err, privatefile.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	}
	return &rec, nil
}

// sendFiles lists the IDs of the sends with a start record, oldest first,
// and the set of IDs with an end record.
func (r WorkspaceRecords) sendFiles() (starts []string, ends map[string]struct{}, err error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return nil, nil, err
	}
	ends = map[string]struct{}{}
	for _, e := range entries {
		m := sendFileName.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		if m[2] == partStart {
			starts = append(starts, m[1])
		} else {
			ends[m[1]] = struct{}{}
		}
	}
	return starts, ends, nil
}

// SettleUnfinished turns every send whose end was never written into a stop
// of the workspace and returns how many there were. The exclusion is held, so
// the process that wrote such a start has ended without its end: whether its
// input reached the pane cannot be told, and sending again could run the
// same command twice. The start record is kept, so the stop stays explained.
func (h *HeldWorkspace) SettleUnfinished(now time.Time) (int, error) {
	starts, ends, err := h.sendFiles()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range starts {
		if _, ok := ends[id]; ok {
			continue
		}
		n++
		if err := h.Stop("a send ended without its end record, so whether its input was sent is unknown", "", id, now); err != nil {
			return n, err
		}
	}
	return n, nil
}

// Release lifts the workspace's stop at the human's choice. Contract: every
// send without an end first gets an end saying its outcome is unknown, so
// the same start does not stop the workspace again; when one of those ends
// cannot be written, the stop is kept.
func (h *HeldWorkspace) Release(now time.Time) (bool, error) {
	starts, ends, err := h.sendFiles()
	if err != nil {
		return false, err
	}
	for _, id := range starts {
		if _, ok := ends[id]; ok {
			continue
		}
		// Release writes no step member: how far the unfinished send got is
		// unknown, and omitting step keeps it distinct from StepUnknown.
		if err := h.store().create(sendPrefix+id+endSuffix, sendEnd{ID: id, Outcome: outcomeUnknown, Reason: "released by the human", Ended: now.UTC()}); err != nil && !errors.Is(err, privatefile.ErrExist) {
			return false, err
		}
	}
	err = privatefile.Remove(filepath.Join(h.dir, stopFile))
	switch {
	case errors.Is(err, privatefile.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	}
	return true, nil
}

// readSendStart reads the start record of send id and verifies it names id,
// carries PR and Head when and only when its kind is mergemain, and carries
// a fixpr basis when and only when its kind is fixpr.
func (r WorkspaceRecords) readSendStart(id string) (SendRecord, error) {
	if !sendIDForm.MatchString(id) {
		return SendRecord{}, fmt.Errorf("%w: send ID %q", errRecord, id)
	}
	var rec SendRecord
	if err := r.store().read(sendPrefix+id+startSuffix, &rec); err != nil {
		return SendRecord{}, err
	}
	if rec.ID != id {
		// The send's end is found by the record's own ID, so a record
		// naming another send could borrow that send's end.
		return SendRecord{}, fmt.Errorf("%w: the start record of send %s names send %q", errRecord, id, rec.ID)
	}
	if rec.Kind == paneinput.CommandMergemain.Name() {
		if rec.PR <= 0 || rec.Head.IsZero() {
			return SendRecord{}, fmt.Errorf("%w: mergemain send %s lacks PR or head", errRecord, id)
		}
	} else if rec.PR != 0 || !rec.Head.IsZero() {
		return SendRecord{}, fmt.Errorf("%w: non-mergemain send %s carries PR or head", errRecord, id)
	}
	if rec.Kind == paneinput.CommandFixpr.Name() {
		if rec.Fixpr == nil {
			return SendRecord{}, fmt.Errorf("%w: fixpr send %s lacks its basis", errRecord, id)
		}
		if err := rec.Fixpr.check(); err != nil {
			return SendRecord{}, fmt.Errorf("send %s: %w", id, err)
		}
	} else if rec.Fixpr != nil {
		return SendRecord{}, fmt.Errorf("%w: non-fixpr send %s carries a fixpr basis", errRecord, id)
	}
	return rec, nil
}

// LastSend returns the newest send record to pane that is not a relay, or
// nil when there is none. It is used only to show what is running; it never
// decides a send. A relay is skipped: the key answers a question of the run
// an earlier command started, which goes on running.
func (r WorkspaceRecords) LastSend(pane string) (*SendRecord, error) {
	starts, _, err := r.sendFiles()
	if err != nil {
		return nil, err
	}
	for _, id := range slices.Backward(starts) {
		rec, err := r.readSendStart(id)
		if err != nil {
			return nil, err
		}
		if rec.Pane == pane && rec.Input != InputRelay.String() {
			return &rec, nil
		}
	}
	return nil, nil
}

// sendIDForm is the form of a send's ID, the part of its record names
// sendFileName matches.
var sendIDForm = regexp.MustCompile(`^[0-9]{20}-[0-9a-f]{16}$`)

// sendEnded returns the end of the send id, or nil when its end was never
// written. Contract: an ID not of the form BeginSend gives is an error, so a
// record's own ID never names a file outside the workspace's sends; an end
// record that cannot be read, or that names another send, is an error, never
// read as no end.
func (r WorkspaceRecords) sendEnded(id string) (*sendEnd, error) {
	if !sendIDForm.MatchString(id) {
		return nil, fmt.Errorf("%w: send ID %q", errRecord, id)
	}
	var end sendEnd
	err := r.store().read(sendPrefix+id+endSuffix, &end)
	switch {
	case errors.Is(err, privatefile.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case end.ID != id:
		return nil, fmt.Errorf("%w: the end record of send %s names send %q", errRecord, id, end.ID)
	}
	return &end, nil
}

// SentSince reports whether a send to the workspace started at t or later.
// A send's ID begins with its start time, so no record is read.
func (r WorkspaceRecords) SentSince(t time.Time) (bool, error) {
	starts, _, err := r.sendFiles()
	if err != nil {
		return false, err
	}
	since := fmt.Sprintf("%020d", t.UnixNano())
	return slices.ContainsFunc(starts, func(id string) bool { return id >= since }), nil
}

// SentCommandSince reports whether a send of the command line started at t
// or later.
func (r WorkspaceRecords) SentCommandSince(t time.Time, command string) (bool, error) {
	starts, _, err := r.sendFiles()
	if err != nil {
		return false, err
	}
	since := fmt.Sprintf("%020d", t.UnixNano())
	for _, id := range starts {
		if id < since {
			continue
		}
		var rec SendRecord
		if err := r.store().read(sendPrefix+id+startSuffix, &rec); err != nil {
			return false, err
		}
		if rec.Command == command {
			return true, nil
		}
	}
	return false, nil
}

// sendKeepAge is how long a finished send is kept: the automatic send reads
// the sends since the round that last saw a PR open, which is less than
// observeWindow plus carryWindow before the round that sends.
const sendKeepAge = observeWindow + carryWindow

// cleanup removes the sends whose start and end are both written and that
// started more than sendKeepAge before now, the PR details and report
// records older than detailMaxAge, and the old staff records
// (cleanupStaffRecords). A start without an end, a /mergemain send,
// and an unreadable start record (which may be a /mergemain send) are never
// removed.
func (h *HeldWorkspace) cleanup(now time.Time) (int, error) {
	starts, ends, err := h.sendFiles()
	if err != nil {
		return 0, err
	}
	removed := 0
	var errs []error
	remove := func(name string) {
		if err := privatefile.Remove(filepath.Join(h.dir, name)); err != nil && !errors.Is(err, privatefile.ErrNotExist) {
			errs = append(errs, err)
			return
		}
		removed++
	}
	keepFrom := fmt.Sprintf("%020d", now.Add(-sendKeepAge).UnixNano())
	for _, id := range starts {
		if _, ok := ends[id]; !ok || id >= keepFrom {
			continue
		}
		rec, err := h.readSendStart(id)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if rec.Kind == paneinput.CommandMergemain.Name() {
			continue
		}
		// The start goes first: an end left alone is harmless, while a
		// start left alone would stop the workspace at the next settle.
		before := removed
		remove(sendPrefix + id + startSuffix)
		if removed > before {
			remove(sendPrefix + id + endSuffix)
		}
	}
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		return removed, errors.Join(append(errs, err)...)
	}
	for _, e := range entries {
		if !detailFileName.MatchString(e.Name()) && !reportFileName.MatchString(e.Name()) {
			continue
		}
		var rec detailRecord
		if err := h.store().read(e.Name(), &rec); err != nil {
			errs = append(errs, err)
			continue
		}
		if now.Sub(rec.Saved) > detailMaxAge {
			remove(e.Name())
		}
	}
	n, err := h.removeOldSkips(now)
	removed += n
	if err != nil {
		errs = append(errs, err)
	}
	// The staff records are not counted: the count is of the sends and
	// details, as start's output says.
	if err := h.cleanupStaffRecords(now); err != nil {
		errs = append(errs, err)
	}
	return removed, errors.Join(errs...)
}

// settledWorkspaces counts what settleWorkspaces did: the sends found
// without an end, the send and detail records removed, and the history
// records removed.
type settledWorkspaces struct {
	stopped, removed, traces int
}

// settleWorkspaces turns the unfinished sends of every worktree into stops,
// then removes the finished sends and old details, and the history records
// of sessions other than session (with the names of no history record's form
// when malformed is true). A worktree whose exclusion is held is skipped: a
// send is under way there.
func (s Store) settleWorkspaces(now time.Time, session string, malformed bool) (settledWorkspaces, error) {
	var res settledWorkspaces
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return res, err
	}
	var errs []error
	for _, e := range entries {
		if !e.IsDir() || !workspaceDirName.MatchString(e.Name()) {
			continue
		}
		held, err := WorkspaceRecords{dir: filepath.Join(s.dir, e.Name()), beforeCreate: s.beforeCreate}.Lock()
		if errors.Is(err, ErrWorkspaceBusy) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		n, err := held.SettleUnfinished(now)
		res.stopped += n
		if err != nil {
			errs = append(errs, err)
		} else {
			// Only a settled workspace is cleaned: a send left unfinished
			// must become a stop before anything near it is removed.
			r, err := held.cleanup(now)
			res.removed += r
			if err != nil {
				errs = append(errs, err)
			}
			t, err := held.removeOtherTraces(session, malformed)
			res.traces += t
			if err != nil {
				errs = append(errs, err)
			}
		}
		if err := held.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return res, errors.Join(errs...)
}

// removeOtherTraces removes the history records of sessions other than
// session, and, when malformed is true, the names that start with
// tracePrefix but are of no history record's form. Contract: it needs the
// exclusion; a record of session is never removed; a record already gone is
// not an error.
func (h *HeldWorkspace) removeOtherTraces(session string, malformed bool) (int, error) {
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		return 0, err
	}
	own := tracePrefix + hashName(session) + "-"
	removed := 0
	var errs []error
	for _, e := range entries {
		name := e.Name()
		switch {
		case !strings.HasPrefix(name, tracePrefix):
			continue
		case traceFileName.MatchString(name):
			if strings.HasPrefix(name, own) {
				continue
			}
		case !malformed:
			continue
		}
		if err := privatefile.Remove(filepath.Join(h.dir, name)); err != nil && !errors.Is(err, privatefile.ErrNotExist) {
			errs = append(errs, err)
			continue
		}
		removed++
	}
	return removed, errors.Join(errs...)
}

// writeTrace writes one event of the worktree's history. Contract: it needs
// the exclusion; the event passes the reader's check and belongs to the
// worktree whose directory this is, or nothing is written; a record is
// created, never replaced, and the same event of the same round written
// before is no failure.
func (h *HeldWorkspace) writeTrace(e traceEvent) error {
	if err := e.check(); err != nil {
		return err
	}
	if workspaceDirOf(e.Worktree) != filepath.Base(h.dir) {
		return fmt.Errorf("%w: the event's worktree is not the one these records belong to", errRecord)
	}
	data, err := json.Marshal(e.file())
	if err != nil {
		return err
	}
	if len(data) > recordLimit {
		// The reader refuses a record over the limit.
		return fmt.Errorf("%w: the event is over the size of a record", errRecord)
	}
	err = h.store().create(e.name(), e.file())
	if errors.Is(err, privatefile.ErrExist) {
		return nil
	}
	return err
}

// The prefixes of the records of the rounds of `chief tick`, their
// observations, and the automatic sends.
const (
	roundPrefix    = "round-"
	observePrefix  = "observe-"
	autoSendPrefix = "autosend-"
)

var (
	// roundFileName is a round record's name: the hash of its session, then
	// the round's ID (its time in nanoseconds and random hex, so names sort
	// by time).
	roundFileName = regexp.MustCompile(`^round-([0-9a-f]{32})-([0-9]{20}-[0-9a-f]{16})\.json$`)
	// observeFileName is an observation record's name: the hash of its
	// session, its round's ID, and the hash of its worktree and PR.
	observeFileName = regexp.MustCompile(`^observe-([0-9a-f]{32})-([0-9]{20}-[0-9a-f]{16})-([0-9a-f]{32})\.json$`)
)

// Round is one round of `chief tick` in a chief session.
type Round struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

// roundRecord is the content of a round record.
type roundRecord struct {
	Session string    `json:"session"`
	ID      string    `json:"id"`
	At      time.Time `json:"at"`
}

// sessionRounds lists the IDs of session's round records, oldest first.
func (s Store) sessionRounds(session string) ([]string, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		m := roundFileName.FindStringSubmatch(e.Name())
		if m != nil && m[1] == hashName(session) {
			ids = append(ids, m[2])
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// RoundStart is a new round and the round before it.
type RoundStart struct {
	// Prev is the session's previous round, nil when it has none.
	Prev *Round
	Cur  Round
	// PruneErr is why some record of an older round could not be removed;
	// the round is begun regardless.
	PruneErr error
}

// BeginRound records a new round of session at now and returns it with the
// round before it. Contract: the previous round is the newest round record of
// the same session, read before the new one is created, and a round record
// that cannot be read is an error, never skipped: an older round taken for
// the previous one would let an observation outside the window count. The
// records of the session's rounds before the previous one are removed
// afterwards, since no later round reads them.
func (s Store) BeginRound(session string, now time.Time) (RoundStart, error) {
	var start RoundStart
	ids, err := s.sessionRounds(session)
	if err != nil {
		return RoundStart{}, err
	}
	if len(ids) > 0 {
		var rec roundRecord
		last := ids[len(ids)-1]
		if err := s.read(roundPrefix+hashName(session)+"-"+last+recordSuffix, &rec); err != nil {
			return RoundStart{}, err
		}
		if rec.Session != session || rec.ID != last {
			return RoundStart{}, fmt.Errorf("%w: round %s names another round", errRecord, last)
		}
		start.Prev = &Round{ID: rec.ID, At: rec.At}
	}
	if start.Prev != nil && !now.After(start.Prev.At) {
		return RoundStart{}, fmt.Errorf("%w: the clock is not after the previous round", errRecord)
	}
	id, err := newSendID(now)
	if err != nil {
		return RoundStart{}, err
	}
	start.Cur = Round{ID: id, At: now.UTC()}
	if err := s.create(roundPrefix+hashName(session)+"-"+id+recordSuffix, roundRecord{Session: session, ID: id, At: start.Cur.At}); err != nil {
		return RoundStart{}, err
	}
	if start.Prev != nil {
		start.PruneErr = s.pruneRounds(session, start.Prev.ID)
	}
	return start, nil
}

// pruneRounds removes session's round and observation records of the rounds
// before keep.
func (s Store) pruneRounds(session, keep string) error {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		round := ""
		if m := roundFileName.FindStringSubmatch(e.Name()); m != nil && m[1] == hashName(session) {
			round = m[2]
		} else if m := observeFileName.FindStringSubmatch(e.Name()); m != nil && m[1] == hashName(session) {
			round = m[2]
		}
		if round == "" || round >= keep {
			continue
		}
		if err := privatefile.Remove(filepath.Join(s.dir, e.Name())); err != nil && !errors.Is(err, privatefile.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Observation is what one round saw of one open PR in one workspace: the PR,
// the worktree, its task, and the PR's head branch. MergedSince is set on an
// observation carried into a round after the PR was seen merged: the time
// that was first seen, kept as it was through every carry. OpenAt is set
// with it: when the round that last saw the PR open began, kept likewise.
type Observation struct {
	Session     string     `json:"session"`
	Round       string     `json:"round"`
	PR          int        `json:"pr"`
	Worktree    string     `json:"worktree"`
	Task        string     `json:"task"`
	Branch      string     `json:"branch"`
	MergedSince *time.Time `json:"merged_since,omitempty"`
	OpenAt      *time.Time `json:"open_at,omitempty"`
}

// observeName is the file name of an observation of pr in worktree.
func observeName(session, round, worktree string, pr int) string {
	return observePrefix + hashName(session) + "-" + round + "-" + hashName(worktree+"\x00"+strconv.Itoa(pr)) + recordSuffix
}

// RecordObservation writes an observation. An observation of the same PR in
// the same worktree and round that exists already is kept as it is.
func (s Store) RecordObservation(o Observation) error {
	err := s.create(observeName(o.Session, o.Round, o.Worktree, o.PR), o)
	if errors.Is(err, privatefile.ErrExist) {
		return nil
	}
	return err
}

// Observations returns session's observations of round. Contract: a record
// that cannot be read, or that names another session or round than its file
// name, is not returned but reported in errs, so it never becomes a
// candidate for an automatic send.
func (s Store) Observations(session, round string) (obs []Observation, errs []error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, []error{err}
	}
	for _, e := range entries {
		m := observeFileName.FindStringSubmatch(e.Name())
		if m == nil || m[1] != hashName(session) || m[2] != round {
			continue
		}
		var o Observation
		if err := s.read(e.Name(), &o); err != nil {
			errs = append(errs, err)
			continue
		}
		if o.Session != session || o.Round != round || observeName(session, round, o.Worktree, o.PR) != e.Name() {
			errs = append(errs, fmt.Errorf("%w: observation %s names another round or PR", errRecord, e.Name()))
			continue
		}
		obs = append(obs, o)
	}
	return obs, errs
}

// autoSendRecord is the record of the automatic send after one merged PR.
type autoSendRecord struct {
	PR       int       `json:"pr"`
	Worktree string    `json:"worktree"`
	Task     string    `json:"task"`
	Command  string    `json:"command"`
	Round    string    `json:"round"`
	At       time.Time `json:"at"`
}

// autoSendName is the file name of the automatic-send record of pr.
func autoSendName(pr int) string {
	return autoSendPrefix + strconv.Itoa(pr) + recordSuffix
}

// AutoSent reports whether the automatic send after pr was recorded. A
// record that exists but cannot be read is an error, which the caller treats
// as recorded: nothing is sent when it cannot be told.
func (s Store) AutoSent(pr int) (bool, error) {
	var rec autoSendRecord
	err := s.read(autoSendName(pr), &rec)
	switch {
	case errors.Is(err, privatefile.ErrNotExist):
		return false, nil
	case err != nil:
		return true, err
	}
	return true, nil
}

// recordAutoSend writes the automatic-send record of rec.PR. Contract: a
// record that exists already fails with privatefile.ErrExist and is never
// replaced, so of two processes that try at once only one may send.
func (s Store) recordAutoSend(rec autoSendRecord) error {
	rec.At = rec.At.UTC()
	return s.create(autoSendName(rec.PR), rec)
}

func reportName(pr int, head string) string {
	return reportPrefix + strconv.Itoa(pr) + "-" + head + recordSuffix
}

// keptPaneReport returns the record kept for pr at head, the report record
// before the detail record; ok is false when neither is kept. Contract: only
// this function knows the order the two are read in; a report record that
// names another PR or head, or whose source is not a pane's report, is a
// record error, never read past to the detail record.
func (r WorkspaceRecords) keptPaneReport(pr int, head string) (detailRecord, bool, error) {
	var rec detailRecord
	err := r.store().read(reportName(pr, head), &rec)
	switch {
	case errors.Is(err, privatefile.ErrNotExist):
		return r.readDetail(pr, head)
	case err != nil:
		return detailRecord{}, false, err
	case rec.PR != pr || rec.Head != head:
		return detailRecord{}, false, fmt.Errorf("%w: report of PR %d at %s names another", errRecord, pr, head)
	case rec.Source != ReportFromPane.String():
		return detailRecord{}, false, fmt.Errorf("%w: report of PR %d at %s is not from a pane", errRecord, pr, head)
	}
	return rec, true, nil
}

// createdFile is the name of the record `create` keeps of the worktree it
// made, in that worktree's directory of records.
const createdFile = "created.json"

// CreatedRecord says that chief made the worktree at Worktree for Issue at
// Created. It names a worktree that may be offered for removal and the
// issue its task is looked for by; it never decides what is sent or to
// where. Only KeepCreated writes one and only Created returns one.
type CreatedRecord struct {
	Worktree Worktree
	Issue    paneinput.IssueNumber
	Created  time.Time
}

// createdJSON is the record as the file holds it.
type createdJSON struct {
	Worktree string    `json:"worktree"`
	Issue    string    `json:"issue"`
	Created  time.Time `json:"created"`
}

// KeepCreated writes the record of the worktree of space. Contract: it
// needs the exclusion, never replaces a record (an existing one is
// privatefile.ErrExist), and writes only into the directory of the
// worktree space names, so the record read later agrees with where it is
// kept.
func (h *HeldWorkspace) KeepCreated(space TaskSpace, now time.Time) error {
	tree, err := space.Worktree()
	if err != nil {
		return err
	}
	if workspaceDirOf(tree) != filepath.Base(h.dir) {
		return fmt.Errorf("%w: the task space's worktree is not the one these records belong to", errRecord)
	}
	return h.store().create(createdFile, createdJSON{Worktree: tree.path, Issue: space.Issue().String(), Created: now.UTC()})
}

// Created returns the record of the worktree these records belong to, or
// nil when there is none. Contract: a record is returned only when its
// file is in the accepted form (owner, mode, and members), its worktree is
// the one whose directory holds it, and that worktree is where a task of
// its issue is made under home; any other record is an error, which the
// caller reads as "not a candidate for removal".
func (r WorkspaceRecords) Created(home string) (*CreatedRecord, error) {
	var raw createdJSON
	err := r.store().read(createdFile, &raw)
	switch {
	case errors.Is(err, privatefile.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	}
	issue, err := paneinput.ParseIssueNumber(raw.Issue)
	if err != nil {
		return nil, fmt.Errorf("%w: the created record's issue: %w", errRecord, err)
	}
	if raw.Created.IsZero() {
		return nil, fmt.Errorf("%w: the created record has no time", errRecord)
	}
	tree := Worktree{path: raw.Worktree}
	if workspaceDirOf(tree) != filepath.Base(r.dir) {
		return nil, fmt.Errorf("%w: the created record's worktree is not the one of its directory", errRecord)
	}
	space, err := NewTaskSpace(home, issue)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errRecord, err)
	}
	want, err := space.Worktree()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errRecord, err)
	}
	if want != tree {
		return nil, fmt.Errorf("%w: the created record's worktree is not where its issue's task is made", errRecord)
	}
	return &CreatedRecord{Worktree: tree, Issue: issue, Created: raw.Created}, nil
}

// isRecordFile reports whether name is one of the records of a worktree's
// directory (a temporary file a failed create left is not one). The exclusion's file is not one: it is not a record.
// Every name that starts with tracePrefix is one, of a history record's form
// or not, since the history reader reads such a name as an unreadable record.
func isRecordFile(name string) bool {
	return name == stopFile || name == createdFile || name == staffPaneFile ||
		sendFileName.MatchString(name) || detailFileName.MatchString(name) || reportFileName.MatchString(name) ||
		skipFileName.MatchString(name) || strings.HasPrefix(name, tracePrefix)
}

// ClearRecords removes the worktree's records (its non-/mergemain sends,
// its stop, its staff pane record, its PR details and report records, its skip
// records, its history records, and its created record) and leaves the
// exclusion's file, every /mergemain send record pair, and any unreadable send
// start record (with its end record) so a recreated worktree at the same path
// keeps its resolution history. Contract: it needs the exclusion; the created
// record goes last, so a clear that stops halfway still names the worktree; a
// record already gone is not an error, any other failure is returned after
// the rest were tried.
func (h *HeldWorkspace) ClearRecords() error {
	entries, err := os.ReadDir(h.dir)
	if err != nil {
		return err
	}
	keepSend := map[string]struct{}{}
	starts, ends, err := h.sendFiles()
	if err != nil {
		return err
	}
	for _, id := range starts {
		rec, rerr := h.readSendStart(id)
		if rerr != nil || rec.Kind == paneinput.CommandMergemain.Name() {
			keepSend[id] = struct{}{}
		}
	}
	var errs []error
	remove := func(name string) bool {
		if err := privatefile.Remove(filepath.Join(h.dir, name)); err != nil && !errors.Is(err, privatefile.ErrNotExist) {
			errs = append(errs, err)
			return false
		}
		return true
	}
	for _, id := range starts {
		if _, keep := keepSend[id]; keep {
			continue
		}
		// Remove the start before its end so a failure never leaves an
		// unfinished start behind.
		if remove(sendPrefix + id + startSuffix) {
			if _, hasEnd := ends[id]; hasEnd {
				remove(sendPrefix + id + endSuffix)
			}
		}
	}
	for id := range ends {
		if _, keep := keepSend[id]; keep {
			continue
		}
		if slices.Contains(starts, id) {
			continue
		}
		remove(sendPrefix + id + endSuffix)
	}
	for _, e := range entries {
		name := e.Name()
		if !isRecordFile(name) || name == createdFile || sendFileName.MatchString(name) {
			continue
		}
		remove(name)
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	remove(createdFile)
	return errors.Join(errs...)
}

// creationDir is the directory below the state directory whose exclusion
// `create` and the automatic sends of `tick` take from each other. The
// chief lock's takeover already holds the exclusion of the state directory
// itself, and cachelock keeps one exclusion per directory, so this one needs
// a directory of its own. Its name is no worktree's (those are 64 hex
// digits), so settleWorkspaces never touches it.
const creationDir = "create"

// ErrCreationBusy reports that a creation or a tick's automatic sends hold
// the creation exclusion, so the other does not start now.
var ErrCreationBusy = errors.New("a creation or an automatic send is under way")

// CreationLock is the creation exclusion while it is held. Only
// LockCreation makes one.
type CreationLock struct {
	lock *cachelock.Lock
}

// LockCreation takes the creation exclusion without waiting. Contract: a
// held exclusion is ErrCreationBusy and nothing else is done; the holder
// closes the result, which ends the exclusion. Its directory is created
// below the state directory when missing.
func (s Store) LockCreation() (*CreationLock, error) {
	if err := privatefile.MkdirBelow(s.dir, []string{creationDir}); err != nil {
		return nil, err
	}
	lock, err := cachelock.Acquire(filepath.Join(s.dir, creationDir))
	if errors.Is(err, cachelock.ErrLocked) {
		// cachelock's message is about yt-dlp's cache, not this exclusion.
		return nil, ErrCreationBusy
	}
	if err != nil {
		return nil, err
	}
	return &CreationLock{lock: lock}, nil
}

// Close ends the exclusion.
func (l *CreationLock) Close() error { return l.lock.Close() }
