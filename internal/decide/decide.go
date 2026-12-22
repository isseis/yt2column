// Package decide implements the deterministic decision subcommands run from
// the resolved origin/main commit by .claude/commands/_lib/decide-launcher.sh.
//
// Three subcommands (high-review, review-records, adr-candidates) moved shell
// scripts into Go: each preserves the exact argument, stdout, stderr-prefix,
// and exit-status contract of the script it replaces. fixpr-route and
// relay-inputs are new subcommands with no script before them; their contracts
// are the comments at the top of fixpr_route.go and relay_inputs.go.
// worktree-state is not a decision but the state check's
// measurement of this worktree's git state; its contract is the comment at
// the top of worktree_state.go. Every subcommand operates on raw bytes, never
// reads os.Environ or standard input, writes no files, and connects to no
// network. There are two exceptions to "writes no files": worktree-state's
// temporary directory in TMPDIR, which holds a copy of the index for git
// write-tree and is removed before it ends on its own, and the objects that
// write-tree adds; and the temporary object directory in TMPDIR to which
// review-records' merge computation (the coverage, merge-gate, and
// request-decision modes) has git merge-tree write its objects, removed
// before the mode ends, so the repository gains nothing.
package decide

import (
	"context"
	"errors"
	"fmt"
	"io"
)

const (
	exitOK   = 0
	exitFail = 1
)

// Package-internal sentinel errors for unit tests to classify failure kinds
// with errors.Is. Callers outside the package observe only stdout, stderr, and
// exit status (0 or 1).
var (
	errUsage      = errors.New("decide: arguments of another form")
	errGit        = errors.New("decide: a git step failed")
	errContextDoc = errors.New("decide: origin/main's _context.md is missing or malformed")
	errPlan       = errors.New("decide: the plan cannot be read")
	errTmpDir     = errors.New("decide: the temporary directory cannot be used")
	errMergeRef   = errors.New("decide: the merge's references cannot be judged")
)

// Invocation is one run of the decision tool, as the launcher starts it.
type Invocation struct {
	OriginMain string   // resolved origin/main commit (40 lowercase hex)
	Args       []string // subcommand and its arguments
	Dir        string   // working directory the tool was started in
	Path       string   // caller's PATH
	Home       string   // caller's HOME
	TmpDir     string   // caller's TMPDIR
	Stdout     io.Writer
	Stderr     io.Writer

	// startBatch starts the object batch of a run; nil starts git cat-file
	// --batch. Tests set it to watch or replace the batch.
	startBatch batchStarter
}

// Run runs one subcommand and returns the exit status, 0 or 1. It writes no
// file (but worktree-state's temporary directory and the objects its git
// write-tree adds, and review-records' temporary object directory of the
// merge computation), never reads standard input or os.Environ, and connects
// to no network.
func Run(ctx context.Context, inv Invocation) int {
	code, _ := runWithErr(ctx, inv)
	return code
}

func runWithErr(ctx context.Context, inv Invocation) (int, error) {
	if inv.Stdout == nil {
		inv.Stdout = io.Discard
	}
	if inv.Stderr == nil {
		inv.Stderr = io.Discard
	}
	if len(inv.Args) == 0 {
		err := fmt.Errorf("%w: missing subcommand", errUsage)
		_, _ = fmt.Fprintln(inv.Stderr, "decide: missing subcommand")
		return exitFail, err
	}
	switch inv.Args[0] {
	case "high-review":
		return runHighReview(ctx, inv, inv.Args[1:])
	case "adr-candidates":
		return runADRCandidates(ctx, inv, inv.Args[1:])
	case "review-records":
		return runReviewRecords(ctx, inv, inv.Args[1:])
	case "fixpr-route":
		return runFixprRoute(ctx, inv, inv.Args[1:])
	case "relay-inputs":
		return runRelayInputs(ctx, inv, inv.Args[1:])
	case "worktree-state":
		return runWorktreeState(ctx, inv, inv.Args[1:])
	default:
		err := fmt.Errorf("%w: unknown subcommand %q", errUsage, inv.Args[0])
		_, _ = fmt.Fprintf(inv.Stderr, "decide: unknown subcommand %q\n", inv.Args[0])
		return exitFail, err
	}
}
