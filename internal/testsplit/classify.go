package testsplit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// Reason says why both Go sides run regardless of the changed files.
// Its zero value is not a valid result; Classify always sets one.
type Reason string

// The reasons. Every one but ReasonNone runs both jobs.
const (
	ReasonUnspecified    Reason = ""
	ReasonNone           Reason = "none"               // classified from the paths
	ReasonDiffFailed     Reason = "diff_failed"        // git merge-base or diff failed, its output is malformed, or the diff is empty while the trees differ
	ReasonDiffTooLarge   Reason = "diff_too_large"     // the changed-path list exceeds the size or count limit
	ReasonTreeFailed     Reason = "tree_failed"        // git ls-tree of the base failed, is malformed, or exceeds the limit
	ReasonGoListFailed   Reason = "go_list_failed"     // a go list run failed or printed nothing
	ReasonGoListOutside  Reason = "go_list_outside"    // go list printed a directory outside the repository
	ReasonGoListTooLarge Reason = "go_list_too_large"  // a go list output exceeds the size or line limit
	ReasonTimeout        Reason = "timeout"            // a command or the whole run exceeded its time limit
	ReasonUndeclaredCmd  Reason = "undeclared_command" // a command under cmd/ is in no declaration
)

// ErrEmptyPackageList reports that a job has no package the host builds.
var ErrEmptyPackageList = errors.New("testsplit: the job's package list is empty")

var (
	// errGitOutput reports a git output this package does not accept.
	errGitOutput = errors.New("malformed git output")
	// errUndeclaredCommand reports a command under cmd/ in no declaration.
	errUndeclaredCommand = errors.New("command in no declaration")
)

// repoLimits bounds one run. Tests replace them to reach a bound with a
// small input.
type repoLimits struct {
	// maxListBytes and maxListEntries bound the changed-path list and the
	// base tree listing, each.
	maxListBytes   int
	maxListEntries int
	// commandTimeout bounds each git command; go list has its own bound in
	// listLimits.
	commandTimeout time.Duration
	// totalTimeout bounds a whole Classify or Packages call.
	totalTimeout time.Duration
}

const (
	defaultMaxListBytes   = 16 << 20
	defaultMaxListEntries = 100000
	defaultCommandTimeout = 60 * time.Second
	defaultTotalTimeout   = 5 * time.Minute
	gitWaitDelay          = 5 * time.Second
)

// defaultRepoLimits returns the production bounds.
func defaultRepoLimits() repoLimits {
	return repoLimits{
		maxListBytes:   defaultMaxListBytes,
		maxListEntries: defaultMaxListEntries,
		commandTimeout: defaultCommandTimeout,
		totalTimeout:   defaultTotalTimeout,
	}
}

// Repo classifies changes and lists job packages in one repository.
type Repo struct {
	git cmdrunner.Runner
	// lists computes the module's lists; NewRepo runs ComputeLists with the
	// repository's lister and roots. Tests that classify several diffs of one
	// working tree reuse one computation.
	lists  func(context.Context) (Lists, error)
	roots  Roots
	limits repoLimits
}

// NewRepo returns a Repo for the repository at root with the declared roots.
// environ is the environment git and go start from; the caller reads it and
// removes what the children must not see, so this package reads no
// environment of its own.
func NewRepo(root string, environ []string, roots Roots) (*Repo, error) {
	lister, err := NewLister(root, environ)
	if err != nil {
		return nil, err
	}
	limits := defaultRepoLimits()
	git := cmdrunner.NewOS(cmdrunner.Options{
		MaxOutput:      limits.maxListBytes,
		WaitDelay:      gitWaitDelay,
		Dir:            lister.root,
		Env:            environ,
		ProcessGroup:   true,
		GroupStopGrace: gitWaitDelay,
	})
	lists := func(ctx context.Context) (Lists, error) { return ComputeLists(ctx, lister, roots) }
	return &Repo{git: git, lists: lists, roots: roots, limits: limits}, nil
}

// Result is the outcome of one Classify call.
type Result struct {
	Jobs   Jobs
	Reason Reason
	// Decisions holds one decision per changed path, in diff order; it is
	// empty when Reason is not ReasonNone.
	Decisions []Decision
	// dirs holds the package directory lists; it is the zero value, which
	// marshals as empty, when Reason is not ReasonNone.
	dirs PackageDirs
	// detail is what the log adds after the three fixed lines on a failure.
	detail string
}

// fallback returns the result that runs both jobs for reason.
func fallback(reason Reason, err error) Result {
	return Result{Jobs: Jobs{Product: true, Dev: true}, Reason: reason, detail: failureDetail(err)}
}

// Classify classifies the change from the merge-base of base and HEAD to
// HEAD.
//
// Contract: every failure, malformed input, exceeded limit, or timeout runs
// both jobs with a declared Reason and no package directory list; nothing is
// repaired or skipped. An empty diff runs neither job only when the two trees
// are the same. The whole call is bounded by the total time limit and each
// command by its own.
func (r *Repo) Classify(ctx context.Context, base string) Result {
	ctx, cancel := context.WithTimeout(ctx, r.limits.totalTimeout)
	defer cancel()

	mergeBase, err := r.mergeBase(ctx, base)
	if err != nil {
		return fallback(gitReason(err, ReasonDiffFailed), err)
	}
	paths, reason, err := r.changedPaths(ctx, mergeBase)
	if err != nil {
		return fallback(gitReason(err, reason), err)
	}
	baseTree, err := r.baseTree(ctx, mergeBase)
	if err != nil {
		return fallback(gitReason(err, ReasonTreeFailed), err)
	}
	lists, err := r.lists(ctx)
	if err != nil {
		return fallback(goListReason(err), err)
	}
	if err := checkCommandsDeclared(lists.Head, r.roots); err != nil {
		return fallback(ReasonUndeclaredCmd, err)
	}
	dirs, err := ComputePackageDirs(lists.Head, baseTree)
	if err != nil {
		return fallback(ReasonTreeFailed, err)
	}
	jobs, decisions := lists.Triggers.Jobs(dirs, paths)
	return Result{Jobs: jobs, Reason: ReasonNone, Decisions: decisions, dirs: dirs}
}

// Packages returns the packages of side's job that goos builds, as package
// patterns, sorted.
//
// Contract: a go list failure, a timeout, and an empty list return an error,
// never a partial or empty list.
func (r *Repo) Packages(ctx context.Context, side Side, goos string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.limits.totalTimeout)
	defer cancel()
	lists, err := r.lists(ctx)
	if err != nil {
		return nil, err
	}
	patterns := lists.JobPatterns(side, goos)
	if len(patterns) == 0 {
		return nil, ErrEmptyPackageList
	}
	return patterns, nil
}

// PackagesFailureLine is the one standard-error line for a failed Packages
// call: its reason and, for a go list failure, the head of go list's
// standard error, quoted.
func PackagesFailureLine(err error) string {
	if errors.Is(err, ErrEmptyPackageList) {
		return "testsplit: the job's package list is empty"
	}
	return fmt.Sprintf("testsplit: %s: %s", goListReason(err), failureDetail(err))
}

// runGit runs git with cmdrunner.GitHardening under the command time limit.
func (r *Repo) runGit(ctx context.Context, args ...string) ([]byte, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, r.limits.commandTimeout)
	defer cancel()
	out, err := r.git.Run(cmdCtx, "git", append(cmdrunner.GitHardening(), args...)...)
	if err != nil && cmdCtx.Err() != nil {
		return nil, fmt.Errorf("%w: git %s: %w", ErrTimeout, strings.Join(args, " "), err)
	}
	return out, err
}

// gitReason returns ReasonTimeout for a git failure that a time limit
// caused and reason otherwise.
func gitReason(err error, reason Reason) Reason {
	if errors.Is(err, ErrTimeout) {
		return ReasonTimeout
	}
	return reason
}

// mergeBase returns the merge-base of base and HEAD as git printed it: one
// commit ID of lowercase hexadecimal digits.
func (r *Repo) mergeBase(ctx context.Context, base string) (string, error) {
	out, err := r.runGit(ctx, "merge-base", "--end-of-options", base, "HEAD")
	if err != nil {
		return "", err
	}
	return oneID("merge-base", out)
}

// isCommitID reports whether s is a full SHA-1 or SHA-256 object ID in
// lowercase hexadecimal.
func isCommitID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	return !strings.ContainsFunc(s, func(c rune) bool { return (c < '0' || c > '9') && (c < 'a' || c > 'f') })
}

// changedPaths returns the paths that differ between mergeBase and HEAD,
// both names of a rename included, unquoted. --ignore-submodules=none keeps a
// .gitmodules "ignore" setting the change may add from hiding a gitlink.
func (r *Repo) changedPaths(ctx context.Context, mergeBase string) ([]string, Reason, error) {
	out, err := r.runGit(ctx, "-c", "core.quotePath=false", "diff", "-z", "--no-renames", "--ignore-submodules=none", "--name-only", mergeBase, "HEAD", "--")
	if errors.Is(err, cmdrunner.ErrOutputTooLarge) {
		return nil, ReasonDiffTooLarge, err
	}
	if err != nil {
		return nil, ReasonDiffFailed, err
	}
	paths, err := r.parseNULList(out)
	if errors.Is(err, errListTooLarge) {
		return nil, ReasonDiffTooLarge, err
	}
	if err != nil {
		return nil, ReasonDiffFailed, err
	}
	if len(paths) > 0 {
		return paths, ReasonNone, nil
	}
	same, err := r.sameTrees(ctx, mergeBase)
	if err != nil {
		return nil, ReasonDiffFailed, err
	}
	if !same {
		return nil, ReasonDiffFailed, fmt.Errorf("%w: git diff printed no path while the trees differ", errGitOutput)
	}
	return nil, ReasonNone, nil
}

// sameTrees reports whether mergeBase and HEAD have the same tree.
func (r *Repo) sameTrees(ctx context.Context, mergeBase string) (bool, error) {
	out, err := r.runGit(ctx, "rev-parse", "--verify", mergeBase+"^{tree}")
	if err != nil {
		return false, err
	}
	baseTree, err := oneID("rev-parse", out)
	if err != nil {
		return false, err
	}
	out, err = r.runGit(ctx, "rev-parse", "--verify", "HEAD^{tree}")
	if err != nil {
		return false, err
	}
	headTree, err := oneID("rev-parse", out)
	if err != nil {
		return false, err
	}
	return baseTree == headTree, nil
}

// oneID reads the one object ID line git merge-base and git rev-parse
// --verify print; any other output is an error, so two malformed outputs can
// never compare equal.
func oneID(command string, out []byte) (string, error) {
	id, ok := strings.CutSuffix(string(out), "\n")
	if !ok || !isCommitID(id) {
		return "", fmt.Errorf("%w: git %s printed %q", errGitOutput, command, out)
	}
	return id, nil
}

// baseTree returns every file path of mergeBase's tree.
func (r *Repo) baseTree(ctx context.Context, mergeBase string) ([]string, error) {
	out, err := r.runGit(ctx, "ls-tree", "-r", "-z", "--name-only", "--full-tree", mergeBase)
	if err != nil {
		return nil, err
	}
	paths, err := r.parseNULList(out)
	if err != nil {
		return nil, err
	}
	return paths, nil
}

// errListTooLarge reports a NUL-separated list over the size or count limit.
var errListTooLarge = errors.New("list exceeds the limit")

// parseNULList splits a NUL-separated list as git prints it with -z.
//
// Contract: an empty output is an empty list. Any other output must end in
// NUL and hold no empty element; a path keeps every byte, control bytes
// included. An output over the size or count limit is rejected before it is
// split.
func (r *Repo) parseNULList(out []byte) ([]string, error) {
	if len(out) > r.limits.maxListBytes {
		return nil, fmt.Errorf("%w: %d bytes", errListTooLarge, len(out))
	}
	if len(out) == 0 {
		return nil, nil
	}
	if out[len(out)-1] != 0 {
		return nil, fmt.Errorf("%w: the list does not end in NUL", errGitOutput)
	}
	if n := bytes.Count(out, []byte{0}); n > r.limits.maxListEntries {
		return nil, fmt.Errorf("%w: %d entries", errListTooLarge, n)
	}
	parts := bytes.Split(out[:len(out)-1], []byte{0})
	paths := make([]string, 0, len(parts))
	for _, p := range parts {
		if len(p) == 0 {
			return nil, fmt.Errorf("%w: the list holds an empty path", errGitOutput)
		}
		paths = append(paths, string(p))
	}
	return paths, nil
}

// goListReason maps a ComputeLists error to its reason.
func goListReason(err error) Reason {
	switch {
	case errors.Is(err, ErrTimeout):
		return ReasonTimeout
	case errors.Is(err, ErrGoListOutside):
		return ReasonGoListOutside
	case errors.Is(err, ErrGoListTooLarge):
		return ReasonGoListTooLarge
	default:
		return ReasonGoListFailed
	}
}

// commandsDir is the directory whose packages are commands.
const commandsDir = "cmd/"

// checkCommandsDeclared fails when a HEAD package directory under cmd/ is
// not a declared root.
func checkCommandsDeclared(head []string, roots Roots) error {
	declared := make(map[string]struct{})
	for _, group := range [][]string{roots.Product, roots.ProductWasm, roots.DevCommands} {
		for _, root := range group {
			declared[strings.TrimPrefix(root, "./")+"/"] = struct{}{}
		}
	}
	for _, dir := range head {
		if !strings.HasPrefix(dir, commandsDir) {
			continue
		}
		if _, ok := declared[dir]; !ok {
			return fmt.Errorf("%w: %q", errUndeclaredCommand, dir)
		}
	}
	return nil
}

// maxDetailBytes bounds the failure detail the log and the packages failure
// line show.
const maxDetailBytes = 4 << 10

// failureDetail returns the quoted head of what explains err: go list's or
// git's standard error when the command ran and failed, the error text
// otherwise. The text is cut to maxDetailBytes before it is quoted, so a
// control byte or a "::" it holds cannot break or command the log.
func failureDetail(err error) string {
	if err == nil {
		return ""
	}
	text := []byte(err.Error())
	if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); ok && len(exitErr.Stderr) > 0 {
		text = exitErr.Stderr
	}
	if len(text) > maxDetailBytes {
		text = text[:maxDetailBytes]
	}
	return fmt.Sprintf("%q", text)
}
