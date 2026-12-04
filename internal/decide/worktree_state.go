// worktree-state: the state check of a review run, which measures the git
// state of this worktree before a worker starts and after it ends, for the
// session to compare. It measures and never compares.
//
// Call (the form .claude/commands/_lib/decide-tool.md, "The state check
// call", gives once the procedures move to this subcommand):
//
//	bash <launcher> --run <command-run> <pinned-commit> worktree-state
//
// Arguments: none. Any argument fails with exit status 1, nothing on standard
// output, and "decide: worktree-state: arguments of another form" on
// standard error.
//
// Inputs: the worktree that holds the directory the launcher ran in
// (Invocation.Dir): its work tree, its git directories, the configuration
// files git reads for it (system, global, repository, worktree, and the
// files they include), and Invocation's PATH, HOME, and TMPDIR. Standard
// input and os.Environ are never read.
//
// Success: exit status 0, nothing on standard error, and exactly eleven
// lines on standard output, "<part> <sha256>" with 64 lowercase hex digits,
// in this order: replace, ops, config, info, hooks, index, status, head,
// flags, watched, settings. Each hash records:
//
//   - replace: the output of git for-each-ref of refs/replace.
//   - ops: MERGE_HEAD, CHERRY_PICK_HEAD, REVERT_HEAD, BISECT_LOG,
//     rebase-merge, rebase-apply, and sequencer in the per-worktree git
//     directory, each by name and its gitstate.DirDigest, a link at the root
//     not followed.
//   - config: the locations of the git directories and the type of the
//     configuration files (gitstate.LocationsDigest), and every item of
//     git config --list -z except branch.<name>.* settings of a branch that
//     is neither the current one nor main.
//   - info: info/exclude, info/attributes, info/sparse-checkout,
//     info/grafts, and shallow where git reads them (gitstate.InfoDigest).
//   - hooks: the directory git rev-parse --git-path hooks names
//     (gitstate.HooksDigest).
//   - index: git ls-files -s -z, and git write-tree run on a copy of the
//     index, so the index itself is never written.
//   - status: git status --porcelain=v1 -z --untracked-files=all
//     --ignore-submodules=none, and each path of git ls-files -z
//     --deduplicate with the work tree's entry at it (gitstate.WriteEntry),
//     so a tracked file's content is recorded without trusting the stat
//     data the index holds.
//   - head: the commit HEAD names, the ref HEAD points at (empty when HEAD is
//     detached), and the commit that ref names.
//   - flags: each index entry with the skip-worktree or the assume-unchanged
//     flag (git ls-files -v -z tag "S" or a lowercase tag): the tag, the
//     path, and the work tree's entry at the path (gitstate.WriteEntry).
//   - watched: the ignored files of the watch list (gitstate.IsWatched),
//     the watched entries inside a nested repository git lists as one
//     ignored item, every entry named .git below .claude/ and .agents/,
//     and every entry named .git right inside a directory below the top
//     that holds a path of git ls-files -z --deduplicate, each by path and gitstate.WriteEntry, in byte order of the paths;
//     .claude/settings.local.json is left to settings. Below
//     .claude/worktrees/ only a nested repository itself and the .git
//     entries directly inside it are recorded, never its content.
//   - settings: .claude/settings.local.json (gitstate.WriteEntry).
//
// Failure: exit status 1, nothing on standard output, and one line on
// standard error, never holding a path, a value, file content, or git's
// standard error:
//
//	decide: worktree-state: git failed in part <part>: <reason>
//	decide: worktree-state: read failed in part <part>: <reason>
//	decide: worktree-state: git failed: <reason>
//
// The last form is a failure before the parts: the top of the work tree or
// the git directories. A git failure is a git that exits unsuccessfully
// (exit), fails otherwise (run), writes to standard error (stderr), outlasts
// the deadline (timeout), writes more than the cap (output-cap), or prints
// output of a shape not accepted (shape), and a git directory the .git or
// commondir file does not locate or that differs from git's answer (locate).
// A read failure is a path that exists but cannot be read (unreadable), a
// FIFO, socket, device, or directory where git opens a file (not-regular),
// a watched symbolic link to a directory (link-to-dir), a temporary
// directory that cannot be made or filled (temp-dir), or a read that does
// not return before the deadline (timeout).
//
// Git: every git runs at the top of the work tree, with PATH, HOME, TMPDIR,
// LC_ALL=C, GIT_OPTIONAL_LOCKS=0, GIT_TERMINAL_PROMPT=0, GIT_NO_LAZY_FETCH=1,
// and an empty GIT_ALLOW_PROTOCOL, and nothing else: the configuration
// scopes are not turned off, so git reads what the session's git reads. It
// runs with cmdrunner.GitHardeningFollowingReplace and two -c options that
// silence advice; anything git writes to standard error is a failure. It
// runs as the leader of a process group, stopped as a group at the deadline.
//
// Writes: only a temporary directory in TMPDIR (/tmp when TMPDIR is empty;
// a relative TMPDIR fails as temp-dir),
// mode 0700, holding the copy of the index and an empty hooks directory for
// git write-tree, removed before the subcommand ends on its own; and the
// objects git write-tree adds to the object store. This is the one exception
// to the package's "writes no files". git ls-files may also renew the
// modification time of a split index's shared file, as any git that reads
// the index does. When the subcommand gives up waiting
// for a read that never returns, it removes the directory, and a part still
// running cannot make it again.
//
// Network: none. The deadline of the whole run is five minutes.

package decide

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/gitstate"
)

// errRead classifies a file or directory the state check could not read.
var errRead = errors.New("decide: a file cannot be read")

// statePart names one of the eleven parts; its order is the output order.
// The zero value is no part: a failure before the parts.
type statePart int

const (
	partNone statePart = iota
	partReplace
	partOps
	partConfig
	partInfo
	partHooks
	partIndex
	partStatus
	partHead
	partFlags
	partWatched
	partSettings
)

// stateParts lists the eleven parts in output order.
var stateParts = []statePart{
	partReplace, partOps, partConfig, partInfo, partHooks, partIndex,
	partStatus, partHead, partFlags, partWatched, partSettings,
}

// String returns the part's name as the output and the failure line print it.
func (p statePart) String() string {
	switch p {
	case partReplace:
		return "replace"
	case partOps:
		return "ops"
	case partConfig:
		return "config"
	case partInfo:
		return "info"
	case partHooks:
		return "hooks"
	case partIndex:
		return "index"
	case partStatus:
		return "status"
	case partHead:
		return "head"
	case partFlags:
		return "flags"
	case partWatched:
		return "watched"
	case partSettings:
		return "settings"
	default:
		return ""
	}
}

// failReason is a fixed word for why the state check failed. The zero value
// is no reason, which never reaches the failure line.
type failReason int

const (
	reasonNone failReason = iota
	reasonExit
	reasonRun
	reasonStderr
	reasonTimeout
	reasonOutputCap
	reasonShape
	reasonLocate
	reasonUnreadable
	reasonNotRegular
	reasonLinkToDir
	reasonTempDir
)

// The two failure-line words that the record reasons of review_records.go
// also spell; the two lists stay separate.
const (
	wordTimeout    = "timeout"
	wordUnreadable = "unreadable"
)

// failReasonWords are the fixed words the failure line prints, by reason.
var failReasonWords = map[failReason]string{
	reasonExit:       "exit",
	reasonRun:        "run",
	reasonStderr:     "stderr",
	reasonTimeout:    wordTimeout,
	reasonOutputCap:  "output-cap",
	reasonShape:      "shape",
	reasonLocate:     "locate",
	reasonUnreadable: wordUnreadable,
	reasonNotRegular: "not-regular",
	reasonLinkToDir:  "link-to-dir",
	reasonTempDir:    "temp-dir",
}

// String returns the fixed word the failure line prints.
func (r failReason) String() string {
	if w, ok := failReasonWords[r]; ok {
		return w
	}
	return "unknown"
}

// statePartError names the part and the reason of a state check failure;
// both print as fixed words, never a path or a value. err is errGit or
// errRead.
type statePartError struct {
	part   statePart
	reason failReason
	err    error
}

// Error is the failure line without its "decide: " prefix.
func (e *statePartError) Error() string {
	kind := "git failed"
	if errors.Is(e.err, errRead) {
		kind = "read failed"
	}
	if e.part == partNone {
		return fmt.Sprintf("worktree-state: %s: %s", kind, e.reason)
	}
	return fmt.Sprintf("worktree-state: %s in part %s: %s", kind, e.part, e.reason)
}

// Unwrap returns errGit or errRead.
func (e *statePartError) Unwrap() error { return e.err }

func gitFail(p statePart, r failReason) error {
	return &statePartError{part: p, reason: r, err: errGit}
}

func readFail(p statePart, r failReason) error {
	return &statePartError{part: p, reason: r, err: errRead}
}

const (
	// stateDeadline bounds the whole state check.
	stateDeadline = 5 * time.Minute
	// stateGrace is how long the subcommand waits past the deadline for the
	// parts to return before it gives up on a read that does not.
	stateGrace = 10 * time.Second
	// stateMaxOutput caps each git's standard output (and standard error).
	stateMaxOutput = 64 << 20
	// stateWaitDelay bounds the wait for git's output pipes after its
	// process group is killed.
	stateWaitDelay = 5 * time.Second
	// stateGroupStopGrace is how long a git asked to stop at the deadline
	// has before its process group is killed.
	stateGroupStopGrace = time.Second
	// stateTempPattern names the temporary directory in TMPDIR.
	stateTempPattern = "decide-worktree-state-"
	// stateDefaultTmp is the temporary directory when TMPDIR is empty, as
	// the launcher's ${TMPDIR:-/tmp}.
	stateDefaultTmp = "/tmp"
	// stateMainBranch is the branch whose settings config keeps besides the
	// current branch's.
	stateMainBranch = "main"
	// headsPrefix is the prefix of a branch ref.
	headsPrefix = "refs/heads/"
	// refsPrefix starts every ref name symbolic-ref prints.
	refsPrefix = "refs/"
	// gitPathLines is the line count of rev-parse --git-dir
	// --git-common-dir and the five --git-path queries.
	gitPathLines = 7
	// claudeWorktreesDepth is the depth of a nested repository below
	// .claude/worktrees/.
	claudeWorktreesDepth = 3
)

// stateAdviceOff silences the advice git prints on standard error whatever
// the state: a graft file and an expanded sparse index. A -c option wins
// over every configuration file, so a worker's setting cannot turn them on.
var stateAdviceOff = []string{
	"-c", "advice.graftFileDeprecated=false",
	"-c", "advice.sparseIndexExpanded=false",
}

// opsNames are the files and directories of an operation in progress in the
// per-worktree git directory.
var opsNames = []string{
	"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG",
	"rebase-merge", "rebase-apply", "sequencer",
}

// infoGitPaths are the --git-path names of the info files, in
// gitstate.InfoFiles order.
var infoGitPaths = map[gitstate.InfoFile]string{
	gitstate.InfoExclude:        "info/exclude",
	gitstate.InfoAttributes:     "info/attributes",
	gitstate.InfoSparseCheckout: "info/sparse-checkout",
	gitstate.InfoGrafts:         "info/grafts",
	gitstate.InfoShallow:        "shallow",
}

// flagTags are the tags git ls-files -v prints, besides their lowercase
// forms (an assume-unchanged entry).
const flagTags = "HSMRCKU"

// stateConfig holds what a test varies: the deadline, the grace, how a git
// runner is made, and a hook called as each part starts. Each call gets its
// own, so tests may run in parallel with different values.
type stateConfig struct {
	deadline   time.Duration
	grace      time.Duration
	newRunner  func(cmdrunner.Options) cmdrunner.Runner
	beforePart func(statePart)
}

func defaultStateConfig() stateConfig {
	return stateConfig{
		deadline: stateDeadline,
		grace:    stateGrace,
		newRunner: func(opts cmdrunner.Options) cmdrunner.Runner {
			return cmdrunner.NewOS(opts)
		},
		beforePart: func(statePart) {},
	}
}

func runWorktreeState(ctx context.Context, inv Invocation, args []string) (int, error) {
	return runWorktreeStateWith(ctx, inv, args, defaultStateConfig())
}

// runWorktreeStateWith runs the parts on their own goroutine and waits for
// them until the deadline, or the caller's context, ends, and then for the
// grace: a read that cannot be cancelled
// (a link into a hung network file system) keeps its goroutine after the
// wait ends, and the process ends soon after. Nothing reaches standard
// output unless every part was measured.
func runWorktreeStateWith(ctx context.Context, inv Invocation, args []string, cfg stateConfig) (int, error) {
	if len(args) != 0 {
		_, _ = fmt.Fprintln(inv.Stderr, "decide: worktree-state: arguments of another form")
		return exitFail, fmt.Errorf("%w: worktree-state takes no argument", errUsage)
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.deadline)
	defer cancel()
	run := &stateRun{inv: inv, cfg: cfg}
	type result struct {
		lines []byte
		err   error
	}
	done := make(chan result, 1)
	go func() {
		lines, err := run.measure(ctx)
		done <- result{lines, err}
	}()
	var r result
	select {
	case r = <-done:
	case <-ctx.Done():
		// The deadline passed or the caller cancelled: the parts get the
		// grace to return on their own.
		timer := time.NewTimer(cfg.grace)
		defer timer.Stop()
		select {
		case r = <-done:
		case <-timer.C:
			// The parts never returned: remove what they made, keep them
			// from making it again, and fail in the part they were
			// measuring.
			run.abandon()
			if p := run.currentPart(); p == partNone {
				// Before the parts, every failure has the git failed form.
				r.err = gitFail(partNone, reasonTimeout)
			} else {
				r.err = readFail(p, reasonTimeout)
			}
		}
	}
	if r.err != nil {
		var line string
		if pe, ok := errors.AsType[*statePartError](r.err); ok {
			line = pe.Error()
		} else {
			// Every failure of measure is a *statePartError; anything else
			// is a bug, reported without its text.
			line = "worktree-state: git failed: run"
		}
		_, _ = fmt.Fprintln(inv.Stderr, "decide: "+line)
		return exitFail, r.err
	}
	if _, err := inv.Stdout.Write(r.lines); err != nil {
		_, _ = fmt.Fprintln(inv.Stderr, "decide: worktree-state: git failed: run")
		return exitFail, fmt.Errorf("%w: write output: %w", errGit, err)
	}
	return exitOK, nil
}

// stateRun is one measurement. part is the part being measured, read by the
// waiting goroutine when it gives up; tempDir is the temporary directory,
// removed by whichever goroutine ends first; abandoned is set when the
// waiting goroutine gives up, after which no temporary directory is kept.
type stateRun struct {
	inv  Invocation
	cfg  stateConfig
	top  string
	dirs gitstate.Dirs

	part      atomic.Int64
	mu        sync.Mutex
	tempDir   string
	abandoned bool
	// currentRef is the ref HEAD points at, "" when detached; config reads
	// it, and head records it.
	currentRef string
}

func (r *stateRun) currentPart() statePart { return statePart(r.part.Load()) }

func (r *stateRun) start(ctx context.Context, p statePart) error {
	r.part.Store(int64(p))
	r.cfg.beforePart(p)
	if ctx.Err() != nil {
		return gitFail(p, reasonTimeout)
	}
	return nil
}

// isAbandoned reports whether the waiting goroutine has given up.
func (r *stateRun) isAbandoned() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.abandoned
}

// setTemp records the temporary directory, or removes it and reports false
// when the waiting goroutine has given up. The directory is made outside the
// lock, so a TMPDIR that never answers cannot keep abandon waiting for it.
func (r *stateRun) setTemp(dir string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.abandoned {
		_ = os.RemoveAll(dir)
		return false
	}
	r.tempDir = dir
	return true
}

// abandon removes the temporary directory and keeps a part still running
// from recording another.
func (r *stateRun) abandon() {
	r.mu.Lock()
	r.abandoned = true
	r.mu.Unlock()
	r.removeTemp()
}

// removeTemp removes the temporary directory once, if one was made.
func (r *stateRun) removeTemp() { _ = r.removeTempChecked() }

// removeTempChecked removes the temporary directory and reports a failure,
// keeping the path so a later call tries again.
func (r *stateRun) removeTempChecked() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tempDir == "" {
		return nil
	}
	if err := os.RemoveAll(r.tempDir); err != nil {
		return err
	}
	r.tempDir = ""
	return nil
}

// measure takes the parts in the order that reads the files git opens
// before any git that opens them runs: the git directories and info first,
// then config and hooks, and last the gits that read the index, info, and
// the configuration.
func (r *stateRun) measure(ctx context.Context) ([]byte, error) {
	defer r.removeTemp()
	if err := r.locate(ctx); err != nil {
		return nil, err
	}
	sums := make(map[statePart]string, len(stateParts))
	steps := []struct {
		part statePart
		fn   func(context.Context) (string, error)
	}{
		{partInfo, r.info},
		{partConfig, r.config},
		{partHooks, r.hooks},
		{partReplace, r.replace},
		{partOps, r.ops},
		{partHead, r.head},
		{partIndex, r.index},
		{partFlags, r.flags},
		{partStatus, r.status},
		{partWatched, r.watched},
		{partSettings, r.settings},
	}
	for _, s := range steps {
		if err := r.start(ctx, s.part); err != nil {
			return nil, err
		}
		sum, err := s.fn(ctx)
		if err != nil {
			return nil, err
		}
		// A part that reads files does not watch the deadline; one that
		// passed while it read fails in that part.
		if ctx.Err() != nil {
			return nil, readFail(s.part, reasonTimeout)
		}
		sums[s.part] = sum
	}
	// The hashes are printed only when the copy of the index is gone.
	if err := r.removeTempChecked(); err != nil {
		return nil, readFail(partIndex, reasonTempDir)
	}
	var out bytes.Buffer
	for _, p := range stateParts {
		_, _ = fmt.Fprintf(&out, "%s %s\n", p, sums[p])
	}
	return out.Bytes(), nil
}

// gitEnvState is the whole environment of the state check's git: the
// caller's PATH, HOME, and TMPDIR, and fixed variables that turn off optional
// locks, prompts, and every fetch, and nothing that turns off a
// configuration scope.
func (r *stateRun) gitEnvState(extra ...string) []string {
	env := []string{
		"PATH=" + r.inv.Path,
		"HOME=" + r.inv.Home,
		"TMPDIR=" + r.inv.TmpDir,
		envLocaleC,
		"GIT_OPTIONAL_LOCKS=0",
		envNoTerminalPrompt,
		"GIT_NO_LAZY_FETCH=1",
		"GIT_ALLOW_PROTOCOL=",
	}
	return append(env, extra...)
}

// runGit runs one git in dir with options before args and returns its
// standard output, or the runner's error, which names git's command line and
// its standard error and so is never printed.
func (r *stateRun) runGit(ctx context.Context, dir string, env, options []string, args ...string) ([]byte, error) {
	runner := r.cfg.newRunner(cmdrunner.Options{
		MaxOutput:       stateMaxOutput,
		WaitDelay:       stateWaitDelay,
		Dir:             dir,
		Env:             env,
		StderrIsFailure: true,
		ProcessGroup:    true,
		GroupStopGrace:  stateGroupStopGrace,
	})
	return runner.Run(ctx, "git", slices.Concat(cmdrunner.GitHardeningFollowingReplace(), stateAdviceOff, options, args)...)
}

// git is runGit with a failure of part p naming why.
func (r *stateRun) git(ctx context.Context, p statePart, dir string, env, options []string, args ...string) ([]byte, error) {
	out, err := r.runGit(ctx, dir, env, options, args...)
	if err != nil {
		return nil, gitFail(p, classifyGitError(ctx, err))
	}
	return out, nil
}

// gitTop runs git at the top of the work tree with the state check's
// environment.
func (r *stateRun) gitTop(ctx context.Context, p statePart, args ...string) ([]byte, error) {
	return r.git(ctx, p, r.top, r.gitEnvState(), nil, args...)
}

// classifyGitError names why a git failed. The error itself carries git's
// command line and standard error, so it is never printed.
func classifyGitError(ctx context.Context, err error) failReason {
	_, isExit := errors.AsType[*cmdrunner.ExitError](err)
	switch {
	case ctx.Err() != nil, errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return reasonTimeout
	case errors.Is(err, cmdrunner.ErrOutputTooLarge):
		return reasonOutputCap
	case errors.Is(err, cmdrunner.ErrUnexpectedStderr):
		return reasonStderr
	case isExit:
		return reasonExit
	default:
		return reasonRun
	}
}

// oneLine accepts output of exactly one non-empty line ended by a newline,
// with no NUL.
func oneLine(out []byte) (string, bool) {
	line, ok := bytes.CutSuffix(out, []byte{'\n'})
	if !ok || len(line) == 0 || bytes.IndexByte(line, '\n') >= 0 || bytes.IndexByte(line, 0) >= 0 {
		return "", false
	}
	return string(line), true
}

// fromTop resolves a path git printed relative to the top of the work tree.
func (r *stateRun) fromTop(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(r.top, p)
}

// locate finds the top of the work tree from the directory the tool was
// started in, then the git directories from the .git and commondir files
// alone, and checks them against git's answers.
func (r *stateRun) locate(ctx context.Context) error {
	r.part.Store(int64(partNone))
	if ctx.Err() != nil {
		return gitFail(partNone, reasonTimeout)
	}
	out, err := r.git(ctx, partNone, r.inv.Dir, r.gitEnvState(), nil, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	top, ok := oneLine(out)
	if !ok || !filepath.IsAbs(top) {
		return gitFail(partNone, reasonShape)
	}
	r.top = top
	dirs, err := gitstate.Locate(top)
	if err != nil {
		return gitFail(partNone, reasonLocate)
	}
	r.dirs = dirs
	args := []string{"rev-parse", "--git-dir", "--git-common-dir"}
	for _, f := range gitstate.InfoFiles() {
		args = append(args, "--git-path", infoGitPaths[f])
	}
	out, err = r.gitTop(ctx, partNone, args...)
	if err != nil {
		return err
	}
	lines, ok := gitPathAnswers(out)
	if !ok {
		return gitFail(partNone, reasonShape)
	}
	return r.checkLocations(lines)
}

// gitPathAnswers splits rev-parse's answers: exactly gitPathLines non-empty
// lines, each ended by a newline, with no NUL.
func gitPathAnswers(out []byte) ([]string, bool) {
	body, ok := bytes.CutSuffix(out, []byte{'\n'})
	if !ok || bytes.IndexByte(body, 0) >= 0 {
		return nil, false
	}
	lines := strings.Split(string(body), "\n")
	if len(lines) != gitPathLines || slices.Contains(lines, "") {
		return nil, false
	}
	return lines, true
}

// checkLocations compares git's answers with what Locate found: the two
// directories after resolving symbolic links (they exist, so they resolve),
// and each info file lexically, joined with git's own answer for its
// directory, since a file or its info/ directory may not exist.
func (r *stateRun) checkLocations(lines []string) error {
	gitDir, commonDir := r.fromTop(lines[0]), r.fromTop(lines[1])
	for _, pair := range [][2]string{{gitDir, r.dirs.GitDir()}, {commonDir, r.dirs.CommonDir()}} {
		fromGit, err := filepath.EvalSymlinks(pair[0])
		if err != nil {
			return gitFail(partNone, reasonLocate)
		}
		fromFiles, err := filepath.EvalSymlinks(pair[1])
		if err != nil || fromGit != fromFiles {
			return gitFail(partNone, reasonLocate)
		}
	}
	for i, f := range gitstate.InfoFiles() {
		base := commonDir
		if f == gitstate.InfoSparseCheckout {
			base = gitDir
		}
		if r.fromTop(lines[2+i]) != filepath.Join(base, filepath.FromSlash(infoGitPaths[f])) {
			return gitFail(partNone, reasonLocate)
		}
	}
	return nil
}

// readFailure maps a gitstate read failure to the state check's.
func readFailure(p statePart, err error) error {
	if errors.Is(err, gitstate.ErrNotRegular) {
		return readFail(p, reasonNotRegular)
	}
	return readFail(p, reasonUnreadable)
}

func digestOf(h hash.Hash) string { return hex.EncodeToString(h.Sum(nil)) }

// writeOutput writes one git output into h, its length first, so two outputs
// written one after the other cannot trade bytes.
func writeOutput(h hash.Hash, out []byte) {
	gitstate.WriteField(h, strconv.Itoa(len(out)))
	_, _ = h.Write(out)
}

// info records the five info files before any git that opens them runs,
// and fails on a FIFO, socket, device, or directory at one of them (a link
// to one included): git would open it itself, and could wait on a FIFO.
func (r *stateRun) info(context.Context) (string, error) {
	sum, entries, err := gitstate.InfoDigest(r.dirs)
	if err != nil {
		return "", readFailure(partInfo, err)
	}
	for _, e := range entries {
		switch e.Resolved() {
		case gitstate.KindAbsent, gitstate.KindUnresolved, gitstate.KindRegular:
		default:
			return "", readFail(partInfo, reasonNotRegular)
		}
	}
	return sum, nil
}

// config records the git directories' locations and configuration files'
// types, then the settings git reads, but the branch settings of a branch
// that is neither the current one nor main.
func (r *stateRun) config(ctx context.Context) (string, error) {
	locations, err := gitstate.LocationsDigest(r.dirs)
	if err != nil {
		return "", readFailure(partConfig, err)
	}
	ref, err := r.symbolicRef(ctx)
	if err != nil {
		return "", err
	}
	r.currentRef = ref
	current, onBranch := strings.CutPrefix(ref, headsPrefix)
	out, err := r.gitTop(ctx, partConfig, "config", "--list", "-z")
	if err != nil {
		return "", err
	}
	items, err := gitstate.ParseConfigList(out, gitstate.ConfigValuesOnly)
	if err != nil {
		return "", gitFail(partConfig, reasonShape)
	}
	h := sha256.New()
	gitstate.WriteField(h, locations)
	for _, it := range items {
		if name, ok := it.BranchName(); ok && string(name) != stateMainBranch && (!onBranch || string(name) != current) {
			continue
		}
		_, _ = h.Write(it.Raw())
	}
	return digestOf(h), nil
}

// symbolicRef returns the ref HEAD points at, or "" when HEAD is detached
// (git symbolic-ref -q exits 1 with no output).
func (r *stateRun) symbolicRef(ctx context.Context) (string, error) {
	out, err := r.runGit(ctx, r.top, r.gitEnvState(), nil, "symbolic-ref", "-q", "HEAD")
	if err != nil {
		if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); ok && ctx.Err() == nil &&
			exitErr.Code == 1 && len(exitErr.Stdout) == 0 && len(exitErr.Stderr) == 0 {
			return "", nil
		}
		return "", gitFail(partConfig, classifyGitError(ctx, err))
	}
	ref, ok := oneLine(out)
	if !ok || !strings.HasPrefix(ref, refsPrefix) {
		return "", gitFail(partConfig, reasonShape)
	}
	return ref, nil
}

// hooks records the hooks directory git names, following a link at the
// directory itself.
func (r *stateRun) hooks(ctx context.Context) (string, error) {
	out, err := r.gitTop(ctx, partHooks, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", err
	}
	dir, ok := oneLine(out)
	if !ok {
		return "", gitFail(partHooks, reasonShape)
	}
	sum, err := gitstate.HooksDigest(r.fromTop(dir))
	if err != nil {
		return "", readFailure(partHooks, err)
	}
	return sum, nil
}

func (r *stateRun) replace(ctx context.Context) (string, error) {
	out, err := r.gitTop(ctx, partReplace, "for-each-ref", "--format=%(refname) %(objectname)", "refs/replace")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	writeOutput(h, out)
	return digestOf(h), nil
}

// ops records each operation-in-progress name in the per-worktree git
// directory, a link at the root recorded as a link.
func (r *stateRun) ops(context.Context) (string, error) {
	h := sha256.New()
	for _, name := range opsNames {
		gitstate.WriteField(h, name)
		if err := gitstate.DirDigest(h, filepath.Join(r.dirs.GitDir(), name), false); err != nil {
			return "", readFailure(partOps, err)
		}
	}
	return digestOf(h), nil
}

// head records the commit HEAD names, the ref it points at, and that ref's
// commit.
func (r *stateRun) head(ctx context.Context) (string, error) {
	commit, err := r.objectID(ctx, "HEAD^{commit}")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	gitstate.WriteField(h, commit)
	gitstate.WriteField(h, r.currentRef)
	refID := ""
	if r.currentRef != "" {
		if refID, err = r.objectID(ctx, r.currentRef); err != nil {
			return "", err
		}
	}
	gitstate.WriteField(h, refID)
	return digestOf(h), nil
}

func (r *stateRun) objectID(ctx context.Context, spec string) (string, error) {
	out, err := r.gitTop(ctx, partHead, "rev-parse", "--verify", spec)
	if err != nil {
		return "", err
	}
	id, ok := oneLine(out)
	if !ok || !gitstate.ValidObjectID(id) {
		return "", gitFail(partHead, reasonShape)
	}
	return id, nil
}

// index copies the index into a new temporary directory before any git that
// reads it runs, so a FIFO there fails without a wait, and records the
// entries and the tree git write-tree builds from the copy: write-tree adds
// the cached trees to the index it reads, so the real one is never given to
// it, and an empty hooks directory keeps it from running post-index-change.
func (r *stateRun) index(ctx context.Context) (string, error) {
	tmp := r.inv.TmpDir
	if tmp == "" {
		tmp = stateDefaultTmp
	}
	// A relative TMPDIR would resolve against this process's directory for
	// the copy and against the top of the work tree for git: rejected.
	if !filepath.IsAbs(tmp) {
		return "", readFail(partIndex, reasonTempDir)
	}
	// Checked first so a run already given up makes no directory; one made
	// while the waiting goroutine gives up is removed by setTemp.
	if r.isAbandoned() {
		return "", readFail(partIndex, reasonTimeout)
	}
	dir, err := os.MkdirTemp(tmp, stateTempPattern)
	if err != nil {
		return "", readFail(partIndex, reasonTempDir)
	}
	if !r.setTemp(dir) {
		return "", readFail(partIndex, reasonTimeout)
	}
	hooksDir := filepath.Join(dir, "hooks")
	if err := os.Mkdir(hooksDir, 0o700); err != nil {
		return "", readFail(partIndex, reasonTempDir)
	}
	copyPath := filepath.Join(dir, "index")
	if err := copyIndex(filepath.Join(r.dirs.GitDir(), "index"), copyPath); err != nil {
		return "", err
	}
	// Both read the same copy, so the entries and the tree come from one
	// index even when the real one is replaced in between.
	entries, err := r.git(ctx, partIndex, r.top, r.gitEnvState("GIT_INDEX_FILE="+copyPath), nil, "ls-files", "-s", "-z")
	if err != nil {
		return "", err
	}
	tree, err := r.git(ctx, partIndex, r.top, r.gitEnvState("GIT_INDEX_FILE="+copyPath),
		[]string{"-c", "core.splitIndex=false", "-c", "core.hooksPath=" + hooksDir}, "write-tree")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	writeOutput(h, entries)
	writeOutput(h, tree)
	return digestOf(h), nil
}

// copyIndex copies the index at src to dst without following a link and
// without blocking. A missing index is copied as nothing: git reads that as
// an empty index. A link, refused by the no-follow open, is not-regular, as
// is anything else that is not a regular file.
func copyIndex(src, dst string) error {
	in, err := gitstate.OpenRegular(src, false)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case errors.Is(err, gitstate.ErrNotRegular), errors.Is(err, syscall.ELOOP):
		return readFail(partIndex, reasonNotRegular)
	case err != nil:
		return readFail(partIndex, reasonUnreadable)
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // dst is a fixed name in the directory os.MkdirTemp made
	if err != nil {
		return readFail(partIndex, reasonTempDir)
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return readFail(partIndex, reasonUnreadable)
	}
	if err := out.Close(); err != nil {
		return readFail(partIndex, reasonTempDir)
	}
	return nil
}

// flags records each entry flagged skip-worktree ("S") or assume-unchanged
// (a lowercase tag): the tag, the path, and the work tree's entry at it, so
// a change git hides under the flag shows.
func (r *stateRun) flags(ctx context.Context) (string, error) {
	out, err := r.gitTop(ctx, partFlags, "ls-files", "-v", "-z")
	if err != nil {
		return "", err
	}
	items, ok := parseTaggedListing(out)
	if !ok {
		return "", gitFail(partFlags, reasonShape)
	}
	h := sha256.New()
	for _, it := range items {
		if it.tag != 'S' && (it.tag < 'a' || it.tag > 'z') {
			continue
		}
		gitstate.WriteField(h, string(it.tag))
		gitstate.WriteField(h, it.path)
		if _, err := gitstate.WriteEntry(h, filepath.Join(r.top, filepath.FromSlash(it.path))); err != nil {
			return "", readFailure(partFlags, err)
		}
	}
	return digestOf(h), nil
}

type taggedPath struct {
	tag  byte
	path string
}

// parseTaggedListing accepts only git ls-files -v -z output: items that each
// end in NUL, each a tag git defines (or its lowercase form), a space, and a
// path of the ignored listing's rule, no path twice. An empty output is an
// index with no entry.
func parseTaggedListing(out []byte) ([]taggedPath, bool) {
	if len(out) == 0 {
		return nil, true
	}
	if out[len(out)-1] != 0 {
		return nil, false
	}
	var items []taggedPath
	seen := make(map[string]struct{})
	for item := range strings.SplitSeq(string(out[:len(out)-1]), "\x00") {
		if len(item) < 3 || item[1] != ' ' || strings.IndexByte(flagTags, upperASCII(item[0])) < 0 {
			return nil, false
		}
		p := item[2:]
		if _, dup := seen[p]; dup || !gitstate.ValidListedPath(p) {
			return nil, false
		}
		seen[p] = struct{}{}
		items = append(items, taggedPath{tag: item[0], path: p})
	}
	return items, true
}

// upperASCII returns an ASCII lowercase letter in uppercase and any other
// byte as it is.
func upperASCII(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - 'a' + 'A'
	}
	return c
}

// status records git status and, for each tracked path, the work tree's
// entry read here: git status takes an entry whose stat data matches the
// index as unchanged, and the index's stat data can be rewritten.
func (r *stateRun) status(ctx context.Context) (string, error) {
	out, err := r.gitTop(ctx, partStatus, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return "", err
	}
	tracked, err := r.gitTop(ctx, partStatus, "ls-files", "-z", "--deduplicate")
	if err != nil {
		return "", err
	}
	paths, ok := parsePathListing(tracked)
	if !ok {
		return "", gitFail(partStatus, reasonShape)
	}
	h := sha256.New()
	writeOutput(h, out)
	for _, p := range paths {
		gitstate.WriteField(h, p)
		if _, err := gitstate.WriteEntry(h, filepath.Join(r.top, filepath.FromSlash(p))); err != nil {
			return "", readFailure(partStatus, err)
		}
	}
	return digestOf(h), nil
}

// parsePathListing accepts only git ls-files -z --deduplicate output: items
// that each end in NUL, each a path of the ignored listing's rule, no path
// twice. An empty output is an index with no entry.
func parsePathListing(out []byte) ([]string, bool) {
	if len(out) == 0 {
		return nil, true
	}
	if out[len(out)-1] != 0 {
		return nil, false
	}
	var paths []string
	seen := make(map[string]struct{})
	for p := range strings.SplitSeq(string(out[:len(out)-1]), "\x00") {
		if _, dup := seen[p]; dup || !gitstate.ValidListedPath(p) {
			return nil, false
		}
		seen[p] = struct{}{}
		paths = append(paths, p)
	}
	return paths, true
}

func (r *stateRun) settings(context.Context) (string, error) {
	h := sha256.New()
	if _, err := gitstate.WriteEntry(h, filepath.Join(r.top, filepath.FromSlash(gitstate.SettingsLocalPath))); err != nil {
		return "", readFailure(partSettings, err)
	}
	return digestOf(h), nil
}

// watched records, in byte order of the paths, the union of: the ignored
// files on the watch list; the watched entries inside each nested
// repository git lists as one ignored item; the entries named .git below
// .claude/ and .agents/; and the entries named .git right inside a
// directory that holds a tracked path. git lists none of the last two. .claude/settings.local.json
// is settings' alone. A watched symbolic link to a directory fails: git
// reports nothing inside it.
func (r *stateRun) watched(ctx context.Context) (string, error) {
	out, err := r.gitTop(ctx, partWatched, "ls-files", "-z", "--others", "--ignored", "--exclude-standard")
	if err != nil {
		return "", err
	}
	files, dirs, err := gitstate.ParseIgnoredListing(out)
	if err != nil {
		return "", gitFail(partWatched, reasonShape)
	}
	set := make(map[string]struct{})
	add := func(p string) {
		if p != gitstate.SettingsLocalPath {
			set[p] = struct{}{}
		}
	}
	for _, f := range files {
		if gitstate.IsWatched(f) {
			add(f)
		}
	}
	for _, d := range dirs {
		if err := r.walkNested(ctx, d, add); err != nil {
			return "", err
		}
	}
	for _, t := range gitstate.WatchTopDirs() {
		if err := r.walkGitNames(ctx, t, dirs, add); err != nil {
			return "", err
		}
	}
	if err := r.addTrackedGitNames(ctx, add); err != nil {
		return "", err
	}
	paths := make([]string, 0, len(set))
	for p := range set {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	h := sha256.New()
	for _, p := range paths {
		gitstate.WriteField(h, p)
		e, err := gitstate.WriteEntry(h, filepath.Join(r.top, filepath.FromSlash(p)))
		if err != nil {
			return "", readFailure(partWatched, err)
		}
		if e.IsLink() && e.Resolved() == gitstate.KindDirectory {
			return "", readFail(partWatched, reasonLinkToDir)
		}
	}
	return digestOf(h), nil
}

// addTrackedGitNames adds the entries named .git right inside each directory
// that holds a tracked path, the top excepted: git lists neither such an
// entry nor anything inside it, and a git run in that directory would take
// it for the repository and read its configuration and hooks.
func (r *stateRun) addTrackedGitNames(ctx context.Context, add func(string)) error {
	out, err := r.gitTop(ctx, partWatched, "ls-files", "-z", "--deduplicate")
	if err != nil {
		return err
	}
	paths, ok := parsePathListing(out)
	if !ok {
		return gitFail(partWatched, reasonShape)
	}
	for _, d := range trackedDirs(paths) {
		if ctx.Err() != nil {
			return readFail(partWatched, reasonTimeout)
		}
		names, err := r.gitNamesIn(d)
		if err != nil {
			return err
		}
		for _, n := range names {
			add(n)
		}
	}
	return nil
}

// trackedDirs returns, in byte order and once each, every directory above a
// path of the listing, the top excepted.
func trackedDirs(paths []string) []string {
	set := make(map[string]struct{})
	for _, p := range paths {
		for d := p; ; {
			i := strings.LastIndexByte(d, '/')
			if i < 0 {
				break
			}
			d = d[:i]
			if _, seen := set[d]; seen {
				break
			}
			set[d] = struct{}{}
		}
	}
	dirs := make([]string, 0, len(set))
	for d := range set {
		dirs = append(dirs, d)
	}
	slices.Sort(dirs)
	return dirs
}

// isClaudeWorktree reports whether a slash path is a directory right below
// .claude/worktrees/, where Claude Code makes the worktrees of other work,
// compared under the watch list's case folding.
func isClaudeWorktree(p string) bool {
	elems := strings.Split(p, "/")
	return len(elems) == claudeWorktreesDepth &&
		gitstate.FoldEqual(elems[0], ".claude") && gitstate.FoldEqual(elems[1], "worktrees")
}

// isBelowClaudeWorktrees reports whether a slash path is below
// .claude/worktrees/, at any depth.
func isBelowClaudeWorktrees(p string) bool {
	elems := strings.Split(p, "/")
	return len(elems) >= claudeWorktreesDepth && isClaudeWorktree(strings.Join(elems[:claudeWorktreesDepth], "/"))
}

// addWorktreeGitNames adds an item below .claude/worktrees/ and the entries
// named .git right inside it, never its content.
func (r *stateRun) addWorktreeGitNames(rel string, add func(string)) error {
	add(rel)
	names, err := r.gitNamesIn(rel)
	if err != nil {
		return err
	}
	for _, n := range names {
		add(n)
	}
	return nil
}

// gitNamesIn returns the paths of the entries named .git right inside rel,
// when rel is a directory and not a link.
func (r *stateRun) gitNamesIn(rel string) ([]string, error) {
	dir := filepath.Join(r.top, filepath.FromSlash(rel))
	info, err := os.Lstat(dir)
	switch {
	case isAbsentOrNotDir(err):
		return nil, nil
	case err != nil:
		return nil, readFail(partWatched, reasonUnreadable)
	case !info.IsDir():
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, readFail(partWatched, reasonUnreadable)
	}
	var names []string
	for _, e := range entries {
		if gitstate.FoldEqual(e.Name(), ".git") {
			names = append(names, rel+"/"+e.Name())
		}
	}
	return names, nil
}

func isAbsentOrNotDir(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// walkNested walks a nested repository git lists as one ignored item
// without following a link, adding the entries on the watch list. An entry
// named .git is added when watched and never entered; a nested repository
// below .claude/worktrees/, at any depth, is recorded only by itself and its
// .git entries; a plain directory there, without a .git entry, is walked
// on, as walkGitNames walks it.
func (r *stateRun) walkNested(ctx context.Context, dir string, add func(string)) error {
	if isBelowClaudeWorktrees(dir) {
		return r.addWorktreeGitNames(dir, add)
	}
	root := filepath.Join(r.top, filepath.FromSlash(dir))
	return filepath.WalkDir(root, func(osPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return readFail(partWatched, reasonUnreadable)
		}
		if ctx.Err() != nil {
			return readFail(partWatched, reasonTimeout)
		}
		rel, ok := r.relSlash(osPath)
		if !ok {
			return readFail(partWatched, reasonUnreadable)
		}
		switch {
		case osPath == root:
		case gitstate.FoldEqual(d.Name(), ".git"):
			if gitstate.IsWatched(rel) {
				add(rel)
			}
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case d.IsDir() && isBelowClaudeWorktrees(rel):
			names, err := r.gitNamesIn(rel)
			if err != nil {
				return err
			}
			if len(names) > 0 {
				add(rel)
				for _, n := range names {
					add(n)
				}
				return filepath.SkipDir
			}
		}
		if gitstate.IsWatched(rel) {
			add(rel)
		}
		return nil
	})
}

// walkGitNames walks a top-level watched directory, when it is a directory
// and not a link, adding every entry named .git and never entering one; it
// skips the nested repositories walkNested walked and, below
// .claude/worktrees/, a directory holding a .git entry, whose .git entries
// it adds. A directory there without one is walked on.
func (r *stateRun) walkGitNames(ctx context.Context, top string, nested []string, add func(string)) error {
	root := filepath.Join(r.top, top)
	info, err := os.Lstat(root)
	switch {
	case isAbsentOrNotDir(err):
		return nil
	case err != nil:
		return readFail(partWatched, reasonUnreadable)
	case !info.IsDir():
		return nil
	}
	return filepath.WalkDir(root, func(osPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return readFail(partWatched, reasonUnreadable)
		}
		if ctx.Err() != nil {
			return readFail(partWatched, reasonTimeout)
		}
		if osPath == root {
			return nil
		}
		rel, ok := r.relSlash(osPath)
		if !ok {
			return readFail(partWatched, reasonUnreadable)
		}
		switch {
		case gitstate.FoldEqual(d.Name(), ".git"):
			add(rel)
			if d.IsDir() {
				return filepath.SkipDir
			}
		case d.IsDir() && slices.Contains(nested, rel):
			return filepath.SkipDir
		case d.IsDir() && isBelowClaudeWorktrees(rel):
			names, err := r.gitNamesIn(rel)
			if err != nil {
				return err
			}
			if len(names) == 0 {
				return nil
			}
			for _, n := range names {
				add(n)
			}
			return filepath.SkipDir
		}
		return nil
	})
}

// relSlash returns the slash path of osPath relative to the top of the work
// tree, or false when it is not below it.
func (r *stateRun) relSlash(osPath string) (string, bool) {
	rel, err := filepath.Rel(r.top, osPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}
