// Subcommand fixpr-route decides the routing class of a pull request for the
// recommendation /fixpr shows when it is run directly (.claude/commands/
// fixpr.md, Phase 1), with the rule of internal/fixprroute: the same rule the
// chief tool decides by, built from origin/main.
//
// Usage: decide fixpr-route <PR-facts-file>
//
// <PR-facts-file> holds the output of
// `gh pr view <number> --json number,url,headRefOid,headRefName,baseRefName`,
// which fixprroute.ParsePRView reads strictly. A relative path is resolved
// against the caller's working directory. The facts never reach a command
// line, so a branch name needs no quoting.
//
// Output on standard output, exit status 0, when the decision ran:
//
//	CLASS <class>                 documents, high, standard+high-review, low,
//	                              or other
//	ROW <row>                     the routing-table row, such as fixpr-high
//	OTHER <reason>                only for other: another_task,
//	                              no_plan_on_main, not_next_marker,
//	                              value_unreadable, value_absent, or
//	                              no_plan_line
//	VALUE <value>                 only when the URL line is bound to
//	                              origin/main's next PR marker: the
//	                              requirement read from origin/main, one of
//	                              "<canonical>", "<canonical> (from <old>)",
//	                              "unreadable <written>", "unreadable" (no
//	                              written text), or "absent"
//
// or, when no class is decided, the one line
//
//	UNDECIDED <reason>            git_failed, too_large, head_mismatch,
//	                              base_not_main, merge_bases, several_lines,
//	                              or plan_unreadable
//
// A written value is the text of origin/main's plan; a control character, a
// line or paragraph separator, a byte that is not UTF-8, and a backslash in it
// are written as an escape (\\, \xHH, \u+HHHH), so it stays one line.
//
// Contract:
//   - Inputs: the argument file, and git's object database of the repository
//     the tool runs in: HEAD, resolved once as H, and Invocation.OriginMain as
//     C, never re-reading refs/remotes/origin/main. Nothing is read from
//     standard input or os.Environ; of the caller's environment only PATH,
//     HOME, and TMPDIR are kept, and git's global and system configuration is
//     not read. Uncommitted changes of the work tree are not read.
//   - Every git argument and read cap is internal/fixprroute's; this file only
//     runs git and maps its failures (an output past the cap to
//     fixprroute.ErrOutputTooLarge, an exit status to the status).
//   - No class decided is a result, not a failure: it exits 0. A failure
//     resolving HEAD is UNDECIDED git_failed, or too_large when git's output
//     went past its cap.
//   - Each git call has a time limit of 30 seconds, as the chief tool's git
//     calls have; a call past it is UNDECIDED git_failed. git's standard
//     error has a cap of the same size as its standard output, and going
//     past it is too_large too.
//   - Failure (an argument count other than one, a file that cannot be read,
//     is not a regular file, or is larger than 64 KiB, PR facts of another
//     form, an Invocation.OriginMain that is not a full commit ID): nothing on
//     standard output, the reason prefixed with "fixpr-route: " on standard
//     error, and exit status 1. A failure writing standard output exits 1
//     too.
//   - It uses no network and writes no file.
//
// This subcommand moves no shell script: its contract is defined here and in
// the 0143 design (section 3.3), and the routing table it names a row of is
// .claude/commands/_context.md, "Command routing".

package decide

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/fixprroute"
	"github.com/isseis/yt2column/internal/planmarker"
)

const (
	fixprRouteStderrPrefix = "fixpr-route: "
	// fixprRouteMaxFacts caps the PR facts file: gh pr view's five members
	// take a few hundred bytes.
	fixprRouteMaxFacts = 64 << 10
	// fixprRouteWaitDelay bounds the wait for git's output pipes after its
	// context is done.
	fixprRouteWaitDelay = 5 * time.Second
	// fixprRouteGitTimeout bounds one git call, as gitTimeout of the chief
	// tool does.
	fixprRouteGitTimeout = 30 * time.Second
	// valueUnreadable starts the VALUE line of a value that cannot be read.
	valueUnreadable = "unreadable"
)

var errFixprRouteFacts = errors.New("decide: the PR facts file cannot be read")

func runFixprRoute(ctx context.Context, inv Invocation, args []string) (int, error) {
	fail := func(err error) (int, error) {
		_, _ = fmt.Fprintf(inv.Stderr, "%s%v\n", fixprRouteStderrPrefix, err)
		return exitFail, err
	}
	if len(args) != 1 {
		return fail(fmt.Errorf("%w: want one PR facts file, got %d arguments", errUsage, len(args)))
	}
	originMain, err := fixprroute.ParseCommitID(inv.OriginMain)
	if err != nil {
		return fail(fmt.Errorf("%w: origin/main: %w", errUsage, err))
	}
	raw, err := readFactsFile(inv.Dir, args[0])
	if err != nil {
		return fail(err)
	}
	pr, err := fixprroute.ParsePRView(raw)
	if err != nil {
		return fail(err)
	}
	c := classifyHead(ctx, fixprRouteGit{inv: inv}, pr, originMain)
	if _, err := io.WriteString(inv.Stdout, formatFixprRoute(c)); err != nil {
		_, _ = fmt.Fprintf(inv.Stderr, "%swrite the result: %v\n", fixprRouteStderrPrefix, err)
		return exitFail, err
	}
	return exitOK, nil
}

// classifyHead resolves HEAD once and classifies the PR at it: a failure to
// resolve HEAD is too_large when git's output went past its cap, and
// git_failed otherwise.
func classifyHead(ctx context.Context, git fixprroute.GitRunner, pr fixprroute.PRFacts, originMain fixprroute.CommitID) fixprroute.Classification {
	head, err := fixprroute.ResolveHead(ctx, git)
	switch {
	case errors.Is(err, fixprroute.ErrOutputTooLarge):
		return fixprroute.Undecided(fixprroute.UndecidedTooLarge)
	case err != nil:
		return fixprroute.Undecided(fixprroute.UndecidedGit)
	}
	return fixprroute.Classify(ctx, git, pr, head, originMain)
}

// readFactsFile reads the PR facts file at path, relative to dir when it is
// not absolute: a regular file of at most fixprRouteMaxFacts bytes.
func readFactsFile(dir, path string) ([]byte, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	// Check the kind before opening: opening a FIFO would wait for a writer.
	if info, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("%w: %w", errFixprRouteFacts, err)
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", errFixprRouteFacts)
	}
	f, err := os.Open(path) //nolint:gosec // the caller names the file it wrote
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errFixprRouteFacts, err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errFixprRouteFacts, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: not a regular file", errFixprRouteFacts)
	}
	raw, err := io.ReadAll(io.LimitReader(f, fixprRouteMaxFacts+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errFixprRouteFacts, err)
	}
	if len(raw) > fixprRouteMaxFacts {
		return nil, fmt.Errorf("%w: larger than %d bytes", errFixprRouteFacts, fixprRouteMaxFacts)
	}
	return raw, nil
}

// formatFixprRoute writes the output lines of a classification.
func formatFixprRoute(c fixprroute.Classification) string {
	if c.Class() == fixprroute.ClassUnknown {
		reason := c.Undecided().String()
		if reason == "" {
			reason = fixprroute.UndecidedGit.String()
		}
		return "UNDECIDED " + reason + "\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "CLASS %s\nROW %s\n", c.Class(), c.Class().RoutingRow())
	if c.Class() == fixprroute.ClassOther {
		fmt.Fprintf(&b, "OTHER %s\n", c.Other())
	}
	if _, _, _, value, ok := c.Plan(); ok {
		fmt.Fprintf(&b, "VALUE %s\n", formatValue(value))
	}
	return b.String()
}

// formatValue writes the requirement as read from origin/main.
func formatValue(r planmarker.Reading) string {
	written := r.Written()
	switch planmarker.ClassifyRequirement(r) {
	case planmarker.RequirementCanonical:
		v, _ := r.Value()
		return v
	case planmarker.RequirementOld:
		v, _ := r.Value()
		return v + " (from " + escapeValue(written) + ")"
	case planmarker.RequirementAbsent:
		return "absent"
	default:
		if len(written) == 0 {
			return valueUnreadable
		}
		return valueUnreadable + " " + escapeValue(written)
	}
}

// escapeValue keeps text on one line: a backslash is \\, a byte that is not
// UTF-8 or an ASCII control character is \xHH, and any other control or
// format character or a line or paragraph separator is \u+HHHH.
func escapeValue(text []byte) string {
	var b bytes.Buffer
	for len(text) > 0 {
		r, size := utf8.DecodeRune(text)
		switch {
		case r == utf8.RuneError && size <= 1, r < utf8.RuneSelf && (r < 0x20 || r == 0x7f):
			fmt.Fprintf(&b, `\x%02x`, text[0])
		case r == '\\':
			b.WriteString(`\\`)
		case unicode.IsControl(r), unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp):
			fmt.Fprintf(&b, `\u+%04X`, r)
		default:
			b.Write(text[:size])
		}
		text = text[size:]
	}
	return b.String()
}

// fixprRouteGit is the GitRunner of fixpr-route: git in the caller's working
// directory with the decision tool's environment and the hardening options,
// each call capped at the maxOutput fixprroute gives and stopped after
// timeout (fixprRouteGitTimeout when zero). It never reads git's output.
type fixprRouteGit struct {
	inv     Invocation
	timeout time.Duration
}

func (g fixprRouteGit) Git(ctx context.Context, args []string, maxOutput int) ([]byte, int, error) {
	if maxOutput <= 0 {
		return nil, 0, fmt.Errorf("%w: no output cap", errGit)
	}
	timeout := g.timeout
	if timeout == 0 {
		timeout = fixprRouteGitTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	runner := cmdrunner.NewOS(cmdrunner.Options{
		Dir:       g.inv.Dir,
		Env:       gitEnv(g.inv),
		MaxOutput: maxOutput,
		WaitDelay: fixprRouteWaitDelay,
	})
	full := append(cmdrunner.GitHardening(), "-c", cfgNoGraftAdvice)
	full = append(full, args...)
	out, err := runner.Run(ctx, "git", full...)
	switch {
	case err == nil:
		return out, 0, nil
	case ctx.Err() != nil:
		return nil, 0, err
	case errors.Is(err, cmdrunner.ErrOutputTooLarge):
		return nil, 0, fmt.Errorf("%w: %w", fixprroute.ErrOutputTooLarge, err)
	}
	// A git killed by a signal has no exit status (code -1): a failure.
	if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); ok && exitErr.Code >= 0 {
		return exitErr.Stdout, exitErr.Code, nil
	}
	return nil, 0, err
}
