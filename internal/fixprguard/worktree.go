package fixprguard

import (
	"context"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // git's object IDs are SHA-1 in a SHA-1 repository
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/gitstate"
)

const (
	makeCommand = "make"
	// makeTimeout bounds each make target.
	makeTimeout = 30 * time.Minute
	// commitTimeout is the default bound of finish's git commit, which runs
	// the pre-commit hooks (tests and lint). It is its own constant rather
	// than an alias of makeTimeout, so the two can change apart.
	commitTimeout = 30 * time.Minute
	// maxBuildOutputTail is how much of a failed target's output finish
	// returns.
	maxBuildOutputTail = 16 << 10
)

// The build check stages finish runs, in order. They are fixed here, never
// taken from an argument, so no -f, -C or other target can be passed.
const (
	StageFmt  = "fmt"
	StageTest = "test"
	StageLint = "lint"
)

// BuildCheckTargets returns the make targets finish runs, in order.
func BuildCheckTargets() []string { return []string{StageFmt, StageTest, StageLint} }

// CommitSubject is the subject of the commit finish makes. The round counting
// in the /fixpr document depends on it, so it is built only here.
func CommitSubject(pr PRNumber) string {
	return "fix: address PR #" + pr.String() + " review comments"
}

// Worktree guards the work tree and the git state of the repository at dir,
// which must be the top of the work tree. gitRun runs git and must use the
// environment cmdrunner.GitEnv returns, Dir matching dir (empty for
// CurrentDir), and an output cap, so truncated output cannot hide a change;
// listRun runs the listing of ignored files with the same environment, Dir and
// cap and must also set StderrIsFailure, since git skips an unreadable
// directory with only a warning on standard error; the other git calls cannot,
// since git add and git commit write there when they succeed. makeRun runs the
// build checks and needs no cap, since only the tail of a failed target's
// output is kept.
type Worktree struct {
	dir     WorktreeDir
	gitRun  cmdrunner.Runner
	listRun cmdrunner.Runner
	makeRun cmdrunner.Runner
	rand    io.Reader
	// commitLimit bounds git commit; NewWorktree sets it to commitTimeout,
	// and only tests in this package set another value.
	commitLimit time.Duration
}

// NewWorktree returns a Worktree that guards the work tree at dir. gitRun,
// listRun and makeRun must run their commands in dir (cmdrunner.Options.Dir);
// for CurrentDir that is the process's current directory (an empty Dir). It
// panics when dir is the zero value.
func NewWorktree(dir WorktreeDir, gitRun, listRun, makeRun cmdrunner.Runner) *Worktree {
	if !dir.usable() {
		panic("fixprguard: WorktreeDir is not set")
	}
	return &Worktree{dir: dir, gitRun: gitRun, listRun: listRun, makeRun: makeRun, rand: rand.Reader, commitLimit: commitTimeout}
}

// CheckClean fails with ErrDirtyWorkTree when there is any uncommitted change,
// an untracked file included, so a round never mixes earlier edits into what
// it judges and commits.
func (w *Worktree) CheckClean(ctx context.Context) error {
	out, err := w.git(ctx, "status", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return err
	}
	if len(out) != 0 {
		return ErrDirtyWorkTree
	}
	return nil
}

// Begin checks that the work tree is clean, takes the baseline, and writes
// the begin record file. The command runs the fork check between the first
// two, so it calls CheckClean, Baseline and WriteBeginRecord itself; Begin is
// the order without it.
func (w *Worktree) Begin(ctx context.Context) (Baseline, error) {
	if err := w.CheckClean(ctx); err != nil {
		return Baseline{}, err
	}
	base, err := w.Baseline(ctx)
	if err != nil {
		return Baseline{}, err
	}
	if err := w.WriteBeginRecord(ctx, base, base.Records()); err != nil {
		return Baseline{}, err
	}
	return base, nil
}

// ScopedChange is a changed path as inspect reports it. Path is empty when the
// path failed the path checks, which are never printed; Position (1-based,
// in path order) locates it instead. Added and Deleted are line counts unless
// Binary.
type ScopedChange struct {
	Position int        `json:"position"`
	Path     string     `json:"path,omitempty"`
	Kind     ChangeKind `json:"kind"`
	Added    int        `json:"added"`
	Deleted  int        `json:"deleted"`
	Binary   bool       `json:"binary"`
}

func scopedChanges(changes []change, keep func(change) bool) []ScopedChange {
	out := []ScopedChange{}
	for i, c := range changes {
		if !keep(c) {
			continue
		}
		s := ScopedChange{Position: i + 1, Kind: c.kind, Added: c.added, Deleted: c.deleted, Binary: c.binary}
		if validScopePath(c.path) {
			s.Path = c.path
		}
		out = append(out, s)
	}
	return out
}

// Inspection is the output of inspect. OutOfScope lists the changes outside
// the scope of the threads; when it is not empty the user is asked before
// finish runs.
type Inspection struct {
	Protocol   int            `json:"protocol"`
	JudgedSet  JudgedSetID    `json:"judgedSet"`
	Changes    int            `json:"changes"`
	OutOfScope []ScopedChange `json:"outOfScope"`
}

// Inspect compares the git state with the baseline (the push target branch
// included), lists every change against the baseline's commit, and judges
// each against the scope of threads. threads comes from GitHub.ThreadPaths,
// never from the caller's arguments. It changes nothing.
func (w *Worktree) Inspect(ctx context.Context, base Baseline, threads []ThreadPath) (Inspection, error) {
	if err := base.requireKind(baselineRound); err != nil {
		return Inspection{}, err
	}
	if _, err := w.compareState(ctx, base, base.Records(), headRule{kind: headIsCommit, commit: base.head}, checkWithRemote); err != nil {
		return Inspection{}, err
	}
	changes, err := w.changesAgainst(ctx, base)
	if err != nil {
		return Inspection{}, err
	}
	return Inspection{
		Protocol:   Protocol,
		JudgedSet:  judgedSetID(changes),
		Changes:    len(changes),
		OutOfScope: scopedChanges(changes, func(c change) bool { return !inScope(c.path, c.kind, threads) }),
	}, nil
}

// changesAgainst lists the changes against the tree of the baseline's commit.
func (w *Worktree) changesAgainst(ctx context.Context, base Baseline) ([]change, error) {
	tree, _, _, err := w.commitObject(ctx, base.head)
	if err != nil {
		return nil, err
	}
	return w.enumerateChanges(ctx, tree)
}

// JudgedSetError reports changes that differ from the judged set. Changes
// lists the changes found at the failed check, for the final report.
type JudgedSetError struct {
	Changes []ScopedChange
}

// Error names the rule only; the paths stay in Changes.
func (e *JudgedSetError) Error() string { return ErrJudgedSetChanged.Error() }

// Unwrap returns ErrJudgedSetChanged.
func (e *JudgedSetError) Unwrap() error { return ErrJudgedSetChanged }

func judgedSetChanged(changes []change) error {
	return &JudgedSetError{Changes: scopedChanges(changes, func(change) bool { return true })}
}

// BuildCheckError reports a failed build check stage with the tail of its
// output. The output comes from code the round may have changed, so it is
// fenced as untrusted text.
type BuildCheckError struct {
	Stage  string
	Output Block
}

// Error names the stage only.
func (e *BuildCheckError) Error() string { return ErrBuildChecksFailed.Error() + ": " + e.Stage }

// Unwrap returns ErrBuildChecksFailed.
func (e *BuildCheckError) Unwrap() error { return ErrBuildChecksFailed }

// CommitMessageKind declares the rules of the message of the commit finish
// makes. The zero value is a /fixpr round's; a value with no rules is refused.
type CommitMessageKind int

const (
	// CommitMessageRound is a round's message: the subject CommitSubject and, with a body file,
	// editorial correction lines only (checkCommitBody).
	CommitMessageRound CommitMessageKind = iota
	// CommitMessageRelay is a relay review's fix commit message: the subject
	// RelayCommitSubject and a body file of F<n> and editorial correction
	// lines (checkRelayCommitBody). Only RelayFinish makes such a request.
	CommitMessageRelay
)

// FinishRequest names the PR the commit subject refers to, the rules of the
// message (Message), and, optionally, the file holding the commit body. An
// empty BodyFile means the commit holds the fixed subject alone; a relay
// review's commit always has one.
type FinishRequest struct {
	PR       PRNumber
	BodyFile string
	Message  CommitMessageKind
	// relay names the prompt and the fixed findings of a relay review's
	// commit; only RelayFinish sets it, with Message CommitMessageRelay.
	relay relayCommit
}

// relayCommit is what a relay review's commit message is checked against:
// the prompt the subject names and the findings the body's F<n> lines name.
type relayCommit struct {
	prompt RelayPromptID
	fixes  []int
}

// stateGuard is what the state checks of finish compare with: the baseline,
// the record names a target file difference writes, and, for a relay review,
// the git state outside the baseline (extra, nil for a round) and the sorting
// of a difference before the commit into the relay stop kinds (sort, nil for
// a round). A difference after the commit is never sorted (checkUnsorted).
type stateGuard struct {
	base    Baseline
	records RecordNames
	extra   func(context.Context) error
	sort    func(error) error
}

// roundGuard is the guard of a /fixpr round.
func roundGuard(base Baseline) stateGuard {
	return stateGuard{base: base, records: base.Records()}
}

// check runs checkUnsorted and sorts a difference, when the guard sorts.
func (g stateGuard) check(ctx context.Context, w *Worktree) error {
	return g.sorted(g.checkUnsorted(ctx, w))
}

// checkUnsorted runs CheckState and then, when set, compares the state
// outside the baseline.
func (g stateGuard) checkUnsorted(ctx context.Context, w *Worktree) error {
	if err := w.CheckState(ctx, g.base, g.records); err != nil {
		return err
	}
	if g.extra != nil {
		return g.extra(ctx)
	}
	return nil
}

func (g stateGuard) sorted(err error) error {
	if err == nil || g.sort == nil {
		return err
	}
	return g.sort(err)
}

// FinishResult is the output of finish. Commit is set only when Committed.
type FinishResult struct {
	Protocol  int    `json:"protocol"`
	Committed bool   `json:"committed"`
	Commit    string `json:"commit,omitempty"`
}

// Finish runs the build checks and commits exactly the judged set, enforcing
// this order in one call: the strict check that the work tree is the judged
// set and the git state the baseline; make fmt; recording the formatted set
// (formatting may change content but not which paths changed); make test and
// make lint; the strict check that nothing changed since formatting; staging
// only the judged paths, taken literally; the check that the index holds
// exactly the formatted set, undoing the staging otherwise; the commit; and
// the check that the commit's tree is the formatted set. The git state is
// compared after every make target and after every git command that runs
// hooks. An empty judged set commits nothing.
//
// With a body file, the file is read and checked (readTextFile,
// checkPostText, checkCommitBody) before anything else touches the work tree,
// and a rejected file stops the run before any make target. The message is
// built in memory from the text that was checked, so a file rewritten during
// the build checks changes nothing, and git records it verbatim; the commit
// check then requires the stored message to be that text, so a commit-msg
// hook that rewrote it fails the run. Without a body file the commit and its
// checks are unchanged. Finish takes a /fixpr round's request only
// (CommitMessageRound); RelayFinish runs the same order for a relay review.
func (w *Worktree) Finish(ctx context.Context, base Baseline, judged JudgedSetID, req FinishRequest) (FinishResult, error) {
	if err := base.requireKind(baselineRound); err != nil {
		return FinishResult{}, err
	}
	if req.Message != CommitMessageRound {
		return FinishResult{}, fmt.Errorf("%w: commit message kind", ErrInvalidInput)
	}
	return w.finish(ctx, roundGuard(base), judged, req)
}

// finish is Finish's order under guard. A relay review's request
// (CommitMessageRelay) stops on an empty judged set instead of committing
// nothing: the fix it was called for is gone.
func (w *Worktree) finish(ctx context.Context, guard stateGuard, judged JudgedSetID, req FinishRequest) (FinishResult, error) {
	if _, err := ParseJudgedSetID(string(judged)); err != nil {
		return FinishResult{}, err
	}
	if !req.PR.usable() {
		return FinishResult{}, fmt.Errorf("%w: PR number", ErrInvalidInput)
	}
	message, err := commitMessage(req)
	if err != nil {
		return FinishResult{}, err
	}
	judgedChanges, err := w.checkedChanges(ctx, guard)
	if err != nil {
		return FinishResult{}, err
	}
	if judgedSetID(judgedChanges) != judged {
		return FinishResult{}, judgedSetChanged(judgedChanges)
	}
	if len(judgedChanges) == 0 {
		if req.Message == CommitMessageRelay {
			return FinishResult{}, fmt.Errorf("%w: no change to commit", ErrInvalidInput)
		}
		return FinishResult{Protocol: Protocol}, nil
	}
	// A change whose content has no digest (a nested repository, say) could
	// change after this check without changing the ID.
	if slices.ContainsFunc(judgedChanges, func(c change) bool { return c.kind != ChangeDelete && c.digest == "" }) {
		return FinishResult{}, judgedSetChanged(judgedChanges)
	}
	if err := w.runMake(ctx, StageFmt); err != nil {
		return FinishResult{}, err
	}
	formatted, err := w.checkedChanges(ctx, guard)
	if err != nil {
		return FinishResult{}, err
	}
	if !samePaths(judgedChanges, formatted) {
		return FinishResult{}, judgedSetChanged(formatted)
	}
	if err := w.runMake(ctx, StageTest); err != nil {
		return FinishResult{}, err
	}
	// make test may have rewritten the configuration; stop before make lint
	// runs git with it.
	if err := guard.check(ctx, w); err != nil {
		return FinishResult{}, err
	}
	if err := w.runMake(ctx, StageLint); err != nil {
		return FinishResult{}, err
	}
	checked, err := w.checkedChanges(ctx, guard)
	if err != nil {
		return FinishResult{}, err
	}
	if judgedSetID(checked) != judgedSetID(formatted) {
		return FinishResult{}, judgedSetChanged(checked)
	}
	if err := w.stage(ctx, guard, formatted); err != nil {
		return FinishResult{}, err
	}
	commit, err := w.commit(ctx, guard, formatted, req.PR, message)
	if err != nil {
		return FinishResult{}, err
	}
	return FinishResult{Protocol: Protocol, Committed: true, Commit: commit}, nil
}

// gitCommit is the git subcommand that records a commit.
const gitCommit = "commit"

// commit commits the staged set and checks the commit (checkCommit). With a
// pinned message it commits that text verbatim; otherwise the fixed subject
// alone, as finish always did. A failed commit undoes the staging.
func (w *Worktree) commit(ctx context.Context, guard stateGuard, staged []change, pr PRNumber, message finishMessage) (string, error) {
	args := []string{gitCommit, "-q", "-m", CommitSubject(pr)}
	if message.pinned {
		args = []string{gitCommit, "-q", "--cleanup=verbatim", "-m", message.text}
	}
	if _, err := w.gitWithin(ctx, w.commitLimit, "commit", args...); err != nil {
		return "", w.undoStage(ctx, guard, err)
	}
	return w.checkCommit(ctx, guard, staged, message)
}

// finishMessage is the message finish commits with a body file: text is the
// whole message and pinned says the stored message must equal it. Without a
// body file it is the zero value, and the stored message is not compared.
type finishMessage struct {
	text   string
	pinned bool
}

// commitMessage reads and checks the body file of req, when it names one, by
// the rules of req.Message, and builds the message: the fixed subject, an
// empty line, and the body ending in exactly one LF. git commit -m adds an LF
// only to text that does not end in one, so the stored message is this text.
// A relay review's request must name a body file and its relay values.
func commitMessage(req FinishRequest) (finishMessage, error) {
	switch req.Message {
	case CommitMessageRound:
		if req.BodyFile == "" {
			return finishMessage{}, nil
		}
		body, err := readTextFile(req.BodyFile)
		if err != nil {
			return finishMessage{}, err
		}
		if err := checkPostText(body); err != nil {
			return finishMessage{}, err
		}
		if err := checkCommitBody(body); err != nil {
			return finishMessage{}, err
		}
		return pinnedMessage(CommitSubject(req.PR), body), nil
	case CommitMessageRelay:
		if req.BodyFile == "" || !req.relay.prompt.usable() || len(req.relay.fixes) == 0 {
			return finishMessage{}, fmt.Errorf("%w: relay commit request", ErrInvalidInput)
		}
		body, err := readTextFile(req.BodyFile)
		if err != nil {
			return finishMessage{}, err
		}
		if err := checkRelayCommitBody(body, req.relay.fixes); err != nil {
			return finishMessage{}, err
		}
		return pinnedMessage(RelayCommitSubject(req.PR, req.relay.prompt), body), nil
	default:
		return finishMessage{}, fmt.Errorf("%w: commit message kind", ErrInvalidInput)
	}
}

// pinnedMessage is subject, an empty line, and body ending in one LF.
func pinnedMessage(subject, body string) finishMessage {
	return finishMessage{text: subject + "\n\n" + strings.TrimSuffix(body, "\n") + "\n", pinned: true}
}

// checkedChanges compares the git state with the guard's baseline (without
// the push target branch, which finish does not touch) and lists the changes
// against the baseline's commit.
func (w *Worktree) checkedChanges(ctx context.Context, guard stateGuard) ([]change, error) {
	base := guard.base
	if _, err := w.compareStateWith(ctx, base, guard.records, guard.extra, headRule{kind: headIsCommit, commit: base.head}, checkLocal); err != nil {
		return nil, guard.sorted(err)
	}
	return w.changesAgainst(ctx, base)
}

// samePaths reports whether a and b change the same paths with the same kinds
// and modes; contents may differ.
func samePaths(a, b []change) bool {
	return slices.EqualFunc(a, b, func(x, y change) bool {
		return x.path == y.path && x.kind == y.kind && x.mode == y.mode
	})
}

// runMake runs one fixed make target under makeTimeout. A target that exits
// unsuccessfully, a timeout included, keeps only the stage and the fenced
// tail of its output; one that did not run keeps the stage only.
func (w *Worktree) runMake(ctx context.Context, stage string) error {
	ctx, cancel := context.WithTimeout(ctx, makeTimeout)
	defer cancel()
	_, err := w.makeRun.Run(ctx, makeCommand, stage)
	if err == nil {
		return nil
	}
	exitErr, ok := errors.AsType[*cmdrunner.ExitError](err)
	if !ok {
		return fmt.Errorf("%w: %s did not run", ErrBuildChecksFailed, stage)
	}
	output := slices.Concat(exitErr.Stdout, exitErr.Stderr)
	block, err := Fence(output[max(0, len(output)-maxBuildOutputTail):], w.rand)
	if err != nil {
		return fmt.Errorf("%w: %s output not fenced", ErrBuildChecksFailed, stage)
	}
	return &BuildCheckError{Stage: stage, Output: block}
}

func changePaths(changes []change) []string {
	paths := make([]string, len(changes))
	for i, c := range changes {
		paths[i] = c.path
	}
	return paths
}

// stage adds exactly the paths of want with pathspec magic and globbing off,
// then, after comparing the git state again (git add can run a
// post-index-change hook), checks that the index differs from HEAD by want
// alone and that no unstaged or untracked change remains. On a mismatch it
// undoes the staging. The caller has just compared the git state.
func (w *Worktree) stage(ctx context.Context, guard stateGuard, want []change) error {
	if _, err := w.git(ctx, "add", append([]string{"--literal-pathspecs", "add", "--"}, changePaths(want)...)...); err != nil {
		return w.undoStage(ctx, guard, err)
	}
	if err := guard.check(ctx, w); err != nil {
		return err
	}
	if err := w.checkStaged(ctx, want); err != nil {
		return w.undoStage(ctx, guard, err)
	}
	return nil
}

// checkStaged checks that the index differs from HEAD in exactly the paths of
// want and matches the work tree everywhere, with nothing untracked left.
func (w *Worktree) checkStaged(ctx context.Context, want []change) error {
	cached, err := w.git(ctx, "diff --cached", "diff", "--cached", "--name-only", "--no-renames", "-z", "HEAD", "--")
	if err != nil {
		return err
	}
	staged := splitNUL(cached)
	slices.Sort(staged)
	if !slices.Equal(staged, changePaths(want)) {
		return judgedSetChanged(want)
	}
	unstaged, err := w.git(ctx, "diff", "diff", "--name-only", "--no-renames", "--no-ext-diff", "--no-textconv", "-z", "--")
	if err != nil {
		return err
	}
	untracked, err := w.git(ctx, "ls-files", "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	if len(unstaged) != 0 || len(untracked) != 0 {
		return judgedSetChanged(want)
	}
	return nil
}

// undoStage resets the index to HEAD, leaving the work tree as it is, after
// cause stopped the staging or the commit. Hooks may have run since the last
// comparison, so the git state is compared first; if the comparison fails
// (a change, or git failing to answer), no further git runs and the staging
// is left for the user to inspect.
func (w *Worktree) undoStage(ctx context.Context, guard stateGuard, cause error) error {
	if err := guard.check(ctx, w); err != nil {
		return errors.Join(err, cause)
	}
	_, err := w.git(ctx, "reset", "reset", "-q", "--")
	return errors.Join(cause, err)
}

// checkCommit checks the commit just made, first comparing the git state
// again since the commit ran hooks. The commit must be HEAD on the
// baseline's branch with the baseline's commit as its only parent, and its
// tree, read from the objects as stored, must differ from the baseline's tree
// in exactly want: each path with want's kind and mode and a blob whose
// content is the work tree's, still the content want was judged with. A hook
// that rewrote the index or the work tree, a filter that changed what was
// stored, and a replaced object all fail here, and no SHA is returned. When
// message is pinned, the stored message must also be its text; a commit whose
// message differs is not the commit finish made, as a wrong parent is not.
// A difference of HEAD or the branch here is a GitStateError of that part,
// which a relay review reports as git-state-changed too: the commit hooks ran
// in between, and the commit is to be examined, not the prompt made again.
func (w *Worktree) checkCommit(ctx context.Context, guard stateGuard, want []change, message finishMessage) (string, error) {
	base := guard.base
	if err := guard.checkUnsorted(ctx, w); err != nil {
		return "", err
	}
	commit, branch, err := w.headState(ctx)
	if err != nil {
		return "", err
	}
	if err := checkBranch(base, branch); err != nil {
		return "", err
	}
	tree, parents, stored, err := w.commitObject(ctx, commit)
	if err != nil {
		return "", err
	}
	if !slices.Equal(parents, []string{base.head}) || (message.pinned && stored != message.text) {
		return "", &GitStateError{Parts: []string{PartHead}}
	}
	baseTree, _, _, err := w.commitObject(ctx, base.head)
	if err != nil {
		return "", err
	}
	out, err := w.git(ctx, "diff-tree", "diff-tree", "-r", "-z", "--raw", "--no-abbrev", "--no-renames", baseTree, tree, "--")
	if err != nil {
		return "", err
	}
	records, err := parseRawRecords(out)
	if err != nil {
		return "", err
	}
	if len(records) != len(want) {
		return "", judgedSetChanged(want)
	}
	byPath := make(map[string]rawRecord, len(records))
	for _, r := range records {
		byPath[r.path] = r
	}
	for _, c := range want {
		r, ok := byPath[c.path]
		if !ok || !committedAs(w.dir, r, c) {
			return "", judgedSetChanged(want)
		}
	}
	return commit, nil
}

// committedAs reports whether a diff-tree record stores change c: a deletion
// for a deletion, and otherwise c's mode and a blob of the work tree's
// content, which must still have c's digest.
func committedAs(dir WorktreeDir, r rawRecord, c change) bool {
	if c.kind == ChangeDelete {
		return r.status == 'D'
	}
	if r.status == 'D' || r.newMode != c.mode {
		return false
	}
	blob, digest, err := blobOf(dir, c.path, c.mode, len(r.newOID))
	return err == nil && digest == c.digest && blob == r.newOID
}

// blobOf returns the git blob ID (SHA-1 or SHA-256 by oidLength) of a work
// tree path as git would store it unfiltered, and the digest examine records
// for it: the content of a regular file, the target of a symbolic link.
func blobOf(dir WorktreeDir, p, mode string, oidLength int) (blob, digest string, err error) {
	var newHash func() hash.Hash
	switch oidLength {
	case sha1OIDLength:
		newHash = sha1.New
	case sha256OIDLength:
		newHash = sha256.New
	default:
		return "", "", fmt.Errorf("%w: object ID length", ErrGitFailed)
	}
	osPath := dir.joinName(p)
	if mode == modeSymlink {
		target, err := os.Readlink(osPath)
		if err != nil {
			return "", "", err
		}
		return objectID(newHash(), []byte(target)), digestString(target), nil
	}
	f, err := openRegular(osPath, false)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", "", err
	}
	object, content := newHash(), sha256.New()
	_, _ = fmt.Fprintf(object, "blob %d\x00", info.Size())
	n, err := io.Copy(io.MultiWriter(object, content), f)
	if err != nil || n != info.Size() {
		return "", "", fmt.Errorf("%w: read a committed path", ErrGitFailed)
	}
	return hex.EncodeToString(object.Sum(nil)), hex.EncodeToString(content.Sum(nil)), nil
}

// objectID hashes data as a git blob.
func objectID(h hash.Hash, data []byte) string {
	_, _ = fmt.Fprintf(h, "blob %d\x00", len(data))
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// ReviewState is the output of review-check: the git state matches the
// baseline, HEAD is on the baseline's branch, and HEAD is the baseline's
// commit or continues in one line from it.
type ReviewState struct {
	Protocol int    `json:"protocol"`
	Base     string `json:"base"`    // the baseline's commit
	Head     string `json:"head"`    // the HEAD commit that was checked
	Commits  int    `json:"commits"` // commits after the baseline's commit
}

// checkMergeGateInput refuses, before any git runs, a baseline of another
// kind than the merge gate's and a run away from the top of a work tree
// (checkTopDir).
func checkMergeGateInput(dir WorktreeDir, base Baseline) error {
	if err := base.requireKind(baselineMergeGate); err != nil {
		return err
	}
	return checkTopDir(dir)
}

// checkTopDir refuses a run away from the top of a work tree (no .git in
// dir) as invalid input. A .git that exists in another shape is left to
// CheckState, which reports it as a config change: rewriting it changes the
// state compared.
func checkTopDir(dir WorktreeDir) error {
	if _, err := os.Lstat(dir.joinName(".git")); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: not at the top of a work tree", ErrInvalidInput)
	}
	return nil
}

// PushResult is the output of push.
type PushResult struct {
	Protocol int    `json:"protocol"`
	Pushed   bool   `json:"pushed"`
	Commit   string `json:"commit"`
}

// Push sends commit, the SHA finish returned, after checking right before it:
// the hooks, configuration and info match the baseline; HEAD is commit on the
// baseline's branch and its only parent is the baseline's commit; and the
// push target branch still has the baseline's OID. It pushes with an explicit
// refspec and without tags or submodules, so no configured refspec or push
// option decides what is sent. The check is of one moment; a process that
// rewrites the hooks between the check and the push is not stopped.
func (w *Worktree) Push(ctx context.Context, base Baseline, commit string) (PushResult, error) {
	if err := base.requireKind(baselineRound); err != nil {
		return PushResult{}, err
	}
	if !gitstate.ValidObjectID(commit) {
		return PushResult{}, fmt.Errorf("%w: commit", ErrInvalidInput)
	}
	state, err := w.compareState(ctx, base, base.Records(), headRule{kind: headIsCommit, commit: commit}, checkWithRemote)
	if err != nil {
		return PushResult{}, err
	}
	target := state.target
	if _, parents, _, err := w.commitObject(ctx, commit); err != nil {
		return PushResult{}, err
	} else if !slices.Equal(parents, []string{base.head}) {
		return PushResult{}, &GitStateError{Parts: []string{PartHead}}
	}
	if err := w.pushCommit(ctx, target, commit); err != nil {
		return PushResult{}, err
	}
	return PushResult{Protocol: Protocol, Pushed: true, Commit: commit}, nil
}

// pushCommit sends commit, an OID already checked, to the target branch with
// an explicit refspec and without tags or submodules, so no configured
// refspec or push option decides what is sent. Its failure names the rule
// push, which tells a failed push from a failed check.
func (w *Worktree) pushCommit(ctx context.Context, target pushTarget, commit string) error {
	refspec := commit + ":" + headsPrefix + target.branch
	_, err := w.git(ctx, "push", "push", "-q", "--no-follow-tags", "--recurse-submodules=no", "--", target.remote, refspec)
	return err
}

// ReviewBegin checks that the work tree is clean, takes review-begin's
// baseline (MergeGateBaseline, which stops when HEAD is not the push target's
// OID), and writes its own begin record file. The command runs the fork check
// between the first two, so it calls CheckClean, MergeGateBaseline and
// WriteBeginRecord itself; ReviewBegin is the order without it.
func (w *Worktree) ReviewBegin(ctx context.Context) (Baseline, error) {
	if err := w.CheckClean(ctx); err != nil {
		return Baseline{}, err
	}
	base, err := w.MergeGateBaseline(ctx)
	if err != nil {
		return Baseline{}, err
	}
	if err := w.WriteBeginRecord(ctx, base, base.Records()); err != nil {
		return Baseline{}, err
	}
	return base, nil
}

// CheckAfterBaseline compares the git state with review-begin's baseline in
// compareState's order, with HEAD the baseline's commit or a line of
// single-parent commits from it. It reads no push target and changes nothing
// but the ignored stop record.
func (w *Worktree) CheckAfterBaseline(ctx context.Context, base Baseline) (ReviewState, error) {
	if err := checkMergeGateInput(w.dir, base); err != nil {
		return ReviewState{}, err
	}
	state, err := w.compareState(ctx, base, base.Records(), headRule{kind: headFollowsBaseline, commit: base.head}, checkLocal)
	if err != nil {
		return ReviewState{}, err
	}
	return ReviewState{Protocol: Protocol, Base: base.head, Head: state.head, Commits: state.commits}, nil
}

// PushAfterBaseline checks as CheckAfterBaseline does and that the push
// target branch is still at the baseline's commit (nobody moved it since
// review-begin), then pushes the checked HEAD OID, never the symbolic HEAD. It
// refuses, after the check and without pushing, when no commit follows the
// baseline's commit. The check is of one moment; a process that rewrites the
// configuration or the hooks between the check and the push is not stopped.
func (w *Worktree) PushAfterBaseline(ctx context.Context, base Baseline) (PushResult, error) {
	if err := checkMergeGateInput(w.dir, base); err != nil {
		return PushResult{}, err
	}
	state, err := w.compareState(ctx, base, base.Records(), headRule{kind: headFollowsBaseline, commit: base.head}, checkWithRemote)
	if err != nil {
		return PushResult{}, err
	}
	if state.commits == 0 {
		return PushResult{}, fmt.Errorf("%w: no commit after the baseline's commit", ErrInvalidInput)
	}
	if err := w.pushCommit(ctx, state.target, state.head); err != nil {
		return PushResult{}, err
	}
	return PushResult{Protocol: Protocol, Pushed: true, Commit: state.head}, nil
}
