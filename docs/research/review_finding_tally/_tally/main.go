// Command tally counts what each review of the development flow found.
//
// It has three subcommands: fetch reads merged pull requests from GitHub and
// stores them outside the repository, run counts the stored material, and
// refspecs prints the refspecs that bring the pull requests' branch commits
// into the repository. It is run with "go run" only, by a person, for the
// research record in the parent directory; it is not a developer tool, and no
// procedure calls it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// Exit codes.
const (
	exitOK    = 0
	exitStop  = 1
	exitUsage = 2
)

// Sentinel errors. Each names the rule that stopped the run.
var (
	ErrBadSince         = errors.New("since: not an RFC 3339 time")
	ErrOutInWorktree    = errors.New("out: inside a work tree of this repository")
	ErrOutNotEmpty      = errors.New("out: exists and is not an empty directory")
	ErrOutWrite         = errors.New("out: cannot create or write")
	ErrWorktreeList     = errors.New("out: cannot list the work trees")
	ErrLimitReached     = errors.New("collection may be incomplete: limit reached or count differs from totalCount")
	ErrListIncomplete   = errors.New("list: a squash commit's PR is missing")
	ErrFetchFailed      = errors.New("fetch failed")
	ErrBadResponse      = errors.New("response is not UTF-8 JSON of the expected form")
	ErrBadStore         = errors.New("data: unknown version or field")
	ErrIncomplete       = errors.New("data: no completion marker")
	ErrMissingPR        = errors.New("data: a listed PR has no file")
	ErrOrigin           = errors.New("origin: not the fetched repository")
	ErrMissingCommit    = errors.New("repository: commit not found")
	ErrSinceBeforeFetch = errors.New("since: earlier than the fetched start")
	ErrBadTableRow      = errors.New("table: row does not match the form")
	ErrMapping          = errors.New("context: Harness model mapping unreadable")
	ErrAmbiguousID      = errors.New("finding ID is not unique")
	ErrPlanPR           = errors.New("plan PR: plan unreadable or matched twice")
	ErrGit              = errors.New("git failed")
	ErrInputRead        = errors.New("input: cannot read")
)

// StopError carries the stopping rule and the values that may be shown. It
// never carries text of the fetched material, gh's or git's standard error,
// or a GraphQL error's message, and neither does what it unwraps to.
type StopError struct {
	Rule       error  // one of the sentinel errors above
	PR         int    // 0 when no PR applies
	Collection string // the collection the rule stopped at
	Cause      string // ErrFetchFailed: a fetchCause; ErrGit: the subcommand and its exit code; ErrMissingCommit: what the commit is, when no PR has it; ErrOutNotEmpty, ErrOutWrite: what run found; ErrSinceBeforeFetch: what to do; ErrBadStore: what is missing, for a thread's review; ErrBadTableRow: that the header or the line below it is missing
	Flag       string // the flag of run that gave the file or directory at fault
	File       string // the table file; ErrOutInWorktree, ErrWorktreeList: the work tree; ErrBadStore, ErrOutWrite: the file; ErrOutNotEmpty: run's directory; ErrInputRead: the file or directory
	Lines      []int  // the offending row numbers of a table file
}

// Error returns the rule and the values that are set.
func (e *StopError) Error() string {
	parts := []string{e.Rule.Error()}
	if e.PR != 0 {
		parts = append(parts, "pr "+strconv.Itoa(e.PR))
	}
	for _, s := range []string{e.Collection, e.Flag, e.Cause} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if e.File != "" {
		parts = append(parts, strconv.Quote(e.File))
	}
	if len(e.Lines) > 0 {
		lines := make([]string, len(e.Lines))
		for i, n := range e.Lines {
			lines[i] = strconv.Itoa(n)
		}
		parts = append(parts, "lines "+strings.Join(lines, ", "))
	}
	return strings.Join(parts, ": ")
}

// Unwrap returns the rule.
func (e *StopError) Unwrap() error { return e.Rule }

// environment is what a subcommand uses of the outside world.
type environment struct {
	// dir is the directory git is called in; "" is the current directory.
	dir string
	// codeDir is the directory of this program's code, from the top level.
	codeDir string
	// switchCommit is the full ID of the commit that split the cross-check into
	// two roles.
	switchCommit string
	// gh runs the gh command.
	gh cmdrunner.Runner
	// now returns the current time.
	now    func() time.Time
	stdout io.Writer
	stderr io.Writer
	// beforeWrite, when set, may fail a step of writing the results in a test.
	beforeWrite func(step writeStep, file string) error
}

// tallyCodeDir is where this program lives in the repository.
const tallyCodeDir = "docs/research/review_finding_tally/_tally"

// roleSwitchCommit is the squash commit of #1235, which split the cross-check
// into the heavy and the light role.
const roleSwitchCommit = "b962a4d2bad4e086060f381e4d1d548f258c46d1"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := cli(ctx, environment{
		codeDir:      tallyCodeDir,
		switchCommit: roleSwitchCommit,
		gh:           newGHRunner(),
		now:          time.Now,
		stdout:       os.Stdout,
		stderr:       os.Stderr,
	}, os.Args[1:])
	stop()
	os.Exit(code)
}

// cli runs one subcommand and returns the exit code.
func cli(ctx context.Context, env environment, args []string) int {
	return report(env.stderr, dispatch(ctx, env, args))
}

// dispatch runs the subcommand args names.
func dispatch(ctx context.Context, env environment, args []string) error {
	if len(args) == 0 {
		return &usageError{message: "a subcommand is required: fetch, run, or refspecs"}
	}
	switch args[0] {
	case "fetch":
		return fetchCommand(ctx, env, args[1:])
	case "run":
		return runCommand(ctx, env, args[1:])
	case "refspecs":
		return refspecsCommand(ctx, env, args[1:])
	default:
		return &usageError{message: fmt.Sprintf("unknown subcommand %q: want fetch, run, or refspecs", args[0])}
	}
}

// report shows err, if any, on stderr and returns the exit code for it.
func report(stderr io.Writer, err error) int {
	if err == nil {
		return exitOK
	}
	if _, ok := errors.AsType[*usageError](err); ok {
		_, _ = fmt.Fprintf(stderr, "tally: usage: %v\n", err)
		return exitUsage
	}
	_, _ = fmt.Fprintf(stderr, "tally: %v\n", err)
	return exitStop
}

// usageError reports a mistake in the command line.
type usageError struct{ message string }

func (e *usageError) Error() string { return e.message }

// parseFlags parses args into fs, accepting no positional argument and
// requiring a value for each flag named in required.
func parseFlags(fs *flag.FlagSet, args []string, required ...string) error {
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return &usageError{message: fs.Name() + ": " + err.Error()}
	}
	if fs.NArg() > 0 {
		return &usageError{message: fmt.Sprintf("%s: unexpected argument %q", fs.Name(), fs.Arg(0))}
	}
	for _, name := range required {
		if fs.Lookup(name).Value.String() == "" {
			return &usageError{message: fmt.Sprintf("%s: --%s is required", fs.Name(), name)}
		}
	}
	return nil
}

// repoPattern is the owner/name form --repo takes.
var repoPattern = regexp.MustCompile(`^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)

func fetchCommand(ctx context.Context, env environment, args []string) error {
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	repo := fs.String("repo", "", "repository to read, as owner/name")
	since := fs.String("since", "", "read the PRs merged after this RFC 3339 time")
	out := fs.String("out", "", "directory to store the material in, outside every work tree")
	if err := parseFlags(fs, args, "repo", "since", "out"); err != nil {
		return err
	}
	if !repoPattern.MatchString(*repo) {
		return &usageError{message: "fetch: --repo is not owner/name"}
	}
	start, err := parseSince(*since)
	if err != nil {
		return err
	}
	return withGit(env.dir, func(git gitClient) error {
		root, err := prepareOut(ctx, git, *out)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		return fetch(ctx, ghClient{runner: env.gh}, *repo, start, env.now, root)
	})
}

// Defaults of the run subcommand: the _context.md on main, and the merge of
// #1182, the last PR of the task that made Sourcery AI a trusted reviewer.
const (
	defaultContextCommit = "origin/main"
	defaultSince         = "2026-11-26T07:16:49Z"
)

// contextFile is the document that holds the "Harness model mapping" table.
const contextFile = ".claude/commands/_context.md"

func runCommand(ctx context.Context, env environment, args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	data := fs.String("data", "", "directory fetch stored the material in")
	judgmentsFile := fs.String("judgments", "", "judgment table file")
	leaks := fs.String("leaks", "", "leak table file")
	contextCommit := fs.String("context-commit", defaultContextCommit, "commit to read _context.md from")
	since := fs.String("since", defaultSince, "compare the PRs merged after this RFC 3339 time")
	out := fs.String("out", "", "directory of the results to commit")
	work := fs.String("work", "", "directory of the work lists, outside every work tree")
	if err := parseFlags(fs, args, "data", "judgments", "leaks", "context-commit", "out", "work"); err != nil {
		return err
	}
	start, err := parseSince(*since)
	if err != nil {
		return err
	}
	return withTopLevel(ctx, env.dir, func(git gitClient, top string) error {
		// First, so that it is the code this process was built from.
		code, err := git.codeState(ctx, top, env.codeDir)
		if err != nil {
			return err
		}
		s, err := loadStore(*data)
		if err != nil {
			return err
		}
		if err := checkPopulationStart(start, s.Record); err != nil {
			return err
		}
		if err := git.checkOrigin(ctx, s.Record.Repo); err != nil {
			return err
		}
		in := inputs{Record: s.Record, PopulationStart: start, SwitchCommit: env.switchCommit, Code: code}
		judgmentTable, err := readInput("--judgments", *judgmentsFile, &in.Judgments)
		if err != nil {
			return err
		}
		leakTable, err := readInput("--leaks", *leaks, &in.Leaks)
		if err != nil {
			return err
		}
		if in.ContextCommit, err = git.resolveCommit(ctx, *contextCommit); err != nil {
			return err
		}
		contextDoc, err := git.readFile(ctx, in.ContextCommit, contextFile)
		if err != nil {
			return err
		}
		roles, err := newRoleReader(contextDoc)
		if err != nil {
			return err
		}
		if err := s.checkList(ctx, git); err != nil {
			return err
		}
		if err := s.checkCommits(ctx, git); err != nil {
			return err
		}
		if err := checkSwitchCommit(ctx, git, in.SwitchCommit); err != nil {
			return err
		}
		tallies, err := tallyPRs(ctx, git, in, roles, s)
		if err != nil {
			return err
		}
		judged, err := readJudgments("--judgments", *judgmentsFile, judgmentTable, findingsByID(tallies))
		if err != nil {
			return err
		}
		judgeFindings(tallies, judged)
		leakList := leakReport{}
		if leakList.rows, err = readLeaks("--leaks", *leaks, leakTable); err != nil {
			return err
		}
		if leakList.candidates, leakList.none, err = findLeakCandidates(ctx, git, s, judged, findingsByID(tallies)); err != nil {
			return err
		}
		return writeResults(ctx, git, env.beforeWrite, *out, *work, renderReport(in, tallies, judged, leakList))
	})
}

func refspecsCommand(ctx context.Context, env environment, args []string) error {
	fs := flag.NewFlagSet("refspecs", flag.ContinueOnError)
	data := fs.String("data", "", "directory fetch stored the material in")
	if err := parseFlags(fs, args, "data"); err != nil {
		return err
	}
	return withGit(env.dir, func(git gitClient) error {
		return refspecs(ctx, git, *data, env.stdout)
	})
}

// sincePattern is the RFC 3339 form, which always carries its offset. time.Parse
// alone also accepts values outside RFC 3339, such as a one-digit hour or the
// offsets +24:00 and +00:60.
var sincePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]([01]\d|2[0-3]):[0-5]\d)$`)

func parseSince(text string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, text)
	if err != nil || !sincePattern.MatchString(text) {
		return time.Time{}, &StopError{Rule: ErrBadSince}
	}
	return t.UTC(), nil
}
