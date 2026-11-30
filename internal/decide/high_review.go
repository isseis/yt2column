// Subcommand high-review decides whether /runplan runs the high-model review
// before it opens a PR (entry 1 of .claude/commands/_lib/high-review.md).
//
// Usage: decide high-review <PLAN> <TARGET> <BASE>
//
//   PLAN    the plan's repository-relative path,
//           docs/tasks/<task-dir>/03_implementation_plan.md
//   TARGET  N of the PR's PR-N marker, or "single" for a plan without PR
//           markers
//   BASE    $(git merge-base origin/main HEAD)
//
// Output, on standard output:
//   RUN                  run the high-model review
//   NONE <reason>        do not run it; <reason> is value-low, value-absent,
//                        or all-high
//   SKIP <done-line>     skip it: <done-line> is the "High review: done" (or
//                        legacy "Opus review: done") record line that covers
//                        the branch, followed by one line
//                        "<12-hex-id> <subject>" for each commit after its END,
//                        oldest first
//
// Contract: every failure (a git error, an unreadable plan, a bad argument,
// missing or malformed origin/main:.claude/commands/_context.md, two places
// that could hold the value) prints RUN, writes the reason with prefix
// "high-review-decision: " to standard error, and exits 0. When in doubt, the
// decision falls on the side that runs the review. The subcommand reads git's
// object database only (no work tree file), uses Invocation.OriginMain as
// origin/main without re-reading refs/remotes/origin/main, ignores replace
// refs and grafts, touches no network, and changes nothing.
//
// The rules this subcommand executes are defined elsewhere, and those
// definitions win over this file:
//   - where the value is, how it is read, the old-value table, and the
//     Harness model mapping table: .claude/commands/_context.md, "PR marker
//     conventions" and "Harness model mapping" (both read from OriginMain's
//     copy of that file, never held here);
//   - the record-line forms, the excludable commits, and the decision steps:
//     .claude/commands/_lib/high-review.md, "Record lines" and "Entry 1".

package decide

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/isseis/yt2column/internal/planmarker"
)

const (
	highReviewArgCount     = 3
	contextDocRepoPath     = ".claude/commands/_context.md"
	readmeEnPath           = "README.en.md"
	planPathPrefix         = "docs/tasks/"
	planPathSuffix         = "/03_implementation_plan.md"
	shortCommitLen         = 12
	highReviewStderrPrefix = "high-review-decision: "
	highReviewRunOut       = "RUN\n"
)

var highReviewGitOverrides = []string{
	"-c", "core.attributesFile=/dev/null",
	"-c", "core.quotePath=true",
	"-c", "diff.relative=false",
	"-c", "diff.noprefix=false",
	"-c", "log.showSignature=false",
	"-c", "advice.graftFileDeprecated=false",
	"-c", "i18n.logOutputEncoding=UTF-8",
}

type requirementClass int

const (
	reqUnreadable requirementClass = iota
	reqAbsent
	reqLow
	reqHigh
	reqStandardReview
)

func (r requirementClass) needsReview() bool {
	return r == reqHigh || r == reqStandardReview || r == reqUnreadable
}

func runHighReview(ctx context.Context, inv Invocation, args []string) (int, error) {
	out, err := evalHighReview(ctx, inv, args)
	if err != nil {
		_, _ = fmt.Fprintf(inv.Stderr, "%s%s\n", highReviewStderrPrefix, errMsg(err))
		_, _ = fmt.Fprintln(inv.Stdout, "RUN")
		return exitOK, err
	}
	_, _ = fmt.Fprint(inv.Stdout, out)
	return exitOK, nil
}

func errMsg(err error) string {
	for _, sentinel := range []error{errUsage, errGit, errContextDoc, errPlan} {
		if msg, ok := strings.CutPrefix(err.Error(), sentinel.Error()+": "); ok {
			return msg
		}
	}
	return err.Error()
}

func evalHighReview(ctx context.Context, inv Invocation, args []string) (string, error) {
	if len(args) != highReviewArgCount {
		return "", fmt.Errorf("%w: expected %d arguments, got %d", errUsage, highReviewArgCount, len(args))
	}
	planPath, targetArg, baseArg := args[0], args[1], args[2]
	if !isPlanPath(planPath) {
		return "", fmt.Errorf("%w: PLAN is not docs/tasks/<task-dir>/03_implementation_plan.md", errUsage)
	}
	target, err := planmarker.ParseTarget(targetArg)
	if err != nil {
		return "", fmt.Errorf("%w: TARGET is neither a PR number nor single", errUsage)
	}
	g, om, headID, base, err := initHighReviewGit(ctx, inv, baseArg)
	if err != nil {
		return "", err
	}

	contextDoc, highPatterns, err := loadHighReviewContext(ctx, g, om)
	if err != nil {
		return "", err
	}

	earlyOut, needs, err := classifyPlans(ctx, g, om, headID, planPath, target, contextDoc)
	if err != nil || !needs {
		return earlyOut, err
	}

	commits, err := g.revList(ctx, base+".."+headID)
	if err != nil {
		return "", err
	}

	skipOut, skipped, err := checkDoneRecord(ctx, g, commits, base, headID, planPath)
	if err != nil || skipped {
		return skipOut, err
	}

	return checkAllHighCoverage(ctx, g, commits, planPath, highPatterns)
}

func initHighReviewGit(ctx context.Context, inv Invocation, baseArg string) (g gitClient, om, headID, base string, err error) {
	env := gitEnv(inv)
	probe := newGitClient(inv.Dir, env, highReviewGitOverrides)
	top, err := probe.topLevel(ctx)
	if err != nil {
		return gitClient{}, "", "", "", fmt.Errorf("%w: not in a git work tree", errGit)
	}
	g = newGitClient(top, env, highReviewGitOverrides)
	if !isHex40(inv.OriginMain) {
		return gitClient{}, "", "", "", fmt.Errorf("%w: origin/main names no commit", errGit)
	}
	om, err = g.verifyCommit(ctx, inv.OriginMain)
	if err != nil {
		return gitClient{}, "", "", "", fmt.Errorf("%w: origin/main names no commit", errGit)
	}
	headID, err = g.verifyCommit(ctx, "HEAD")
	if err != nil {
		return gitClient{}, "", "", "", fmt.Errorf("%w: HEAD names no commit", errGit)
	}
	base, err = g.verifyCommit(ctx, baseArg)
	if err != nil {
		return gitClient{}, "", "", "", fmt.Errorf("%w: BASE names no commit", errGit)
	}
	mb, err := g.mergeBase(ctx, om, headID)
	if err != nil {
		return gitClient{}, "", "", "", fmt.Errorf("%w: origin/main and HEAD have no merge-base", errGit)
	}
	if base != mb {
		return gitClient{}, "", "", "", fmt.Errorf("%w: BASE is not the merge-base of origin/main and HEAD", errUsage)
	}
	return g, om, headID, base, nil
}

func loadHighReviewContext(ctx context.Context, g gitClient, om string) ([]byte, []modelPattern, error) {
	exists, mode, err := g.checkRegularFile(ctx, om, contextDocRepoPath)
	if err != nil {
		if errors.Is(err, errPlan) {
			return nil, nil, fmt.Errorf("%w: origin/main:%s is not a regular file (mode %s)", errContextDoc, contextDocRepoPath, mode)
		}
		return nil, nil, fmt.Errorf("%w: cannot read origin/main:%s", errContextDoc, contextDocRepoPath)
	}
	if !exists {
		return nil, nil, fmt.Errorf("%w: cannot read origin/main:%s", errContextDoc, contextDocRepoPath)
	}
	contextDoc, err := g.catFileBlob(ctx, om, contextDocRepoPath)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: cannot read origin/main:%s", errContextDoc, contextDocRepoPath)
	}
	mapping, err := parseHarnessMapping(contextDoc)
	if err != nil {
		return nil, nil, err
	}
	highPatterns, err := mapping.highAgentPatterns()
	if err != nil {
		return nil, nil, err
	}
	return contextDoc, highPatterns, nil
}

func classifyPlans(ctx context.Context, g gitClient, om, headID, planPath string, target planmarker.Target, contextDoc []byte) (earlyOut string, needs bool, err error) {
	oldValues := planmarker.ParseOldValues(contextDoc)
	headClass, err := readPlanClass(ctx, g, headID, "HEAD", planPath, target, oldValues, true)
	if err != nil {
		return "", false, err
	}
	omClass, err := readPlanClass(ctx, g, om, "origin/main", planPath, target, oldValues, false)
	if err != nil {
		return "", false, err
	}
	if !headClass.needsReview() && !omClass.needsReview() {
		if headClass == reqLow || omClass == reqLow {
			return "NONE value-low\n", false, nil
		}
		return "NONE value-absent\n", false, nil
	}
	return "", true, nil
}

func readPlanClass(ctx context.Context, g gitClient, rev, label, planPath string, target planmarker.Target, old planmarker.OldValues, required bool) (requirementClass, error) {
	exists, mode, err := g.checkRegularFile(ctx, rev, planPath)
	if err != nil {
		if errors.Is(err, errPlan) {
			return reqUnreadable, fmt.Errorf("%w: PLAN at %s is not a regular file (mode %s)", errPlan, label, mode)
		}
		return reqUnreadable, fmt.Errorf("%w: cannot inspect %s tree for PLAN", errGit, label)
	}
	if !exists {
		if required {
			return reqUnreadable, fmt.Errorf("%w: cannot read PLAN at %s", errPlan, label)
		}
		return reqAbsent, nil
	}
	blob, err := g.catFileBlob(ctx, rev, planPath)
	if err != nil {
		return reqUnreadable, fmt.Errorf("%w: cannot read PLAN at %s", errGit, label)
	}
	reading := planmarker.ReadRequirement(blob, target, old)
	switch reading.Place() {
	case planmarker.PlaceNoSection:
		if required && !target.IsSingle() {
			return reqUnreadable, fmt.Errorf("%w: %s's plan has no PR-%s marker", errPlan, label, target.Number())
		}
		return reqAbsent, nil
	case planmarker.PlaceMultiple:
		return reqUnreadable, fmt.Errorf("%w: %s's plan has more than one place for the value", errPlan, label)
	case planmarker.PlaceAbsent:
		return reqAbsent, nil
	case planmarker.PlaceValue:
		val, ok := reading.Value()
		if !ok {
			return reqUnreadable, nil
		}
		switch val {
		case planmarker.ValueHigh:
			return reqHigh, nil
		case planmarker.ValueStandardHighReview:
			return reqStandardReview, nil
		case planmarker.ValueLow:
			return reqLow, nil
		default:
			return reqUnreadable, nil
		}
	default:
		return reqUnreadable, fmt.Errorf("%w: unexpected plan reading place", errPlan)
	}
}

func findLastDoneRecord(ctx context.Context, g gitClient, commits []string) (doneLine []byte, start12, end12 string, err error) {
	for _, c := range commits {
		_, lines, readErr := g.readCommit(ctx, c)
		if readErr != nil {
			return nil, "", "", fmt.Errorf("%w: cannot read commit %s", errGit, c)
		}
		for _, line := range lines {
			if s, e, ok := parseDoneRecordLine(line); ok {
				doneLine, start12, end12 = line, s, e
			}
		}
		if len(doneLine) > 0 {
			return doneLine, start12, end12, nil
		}
	}
	return nil, "", "", nil
}

func checkDoneRecord(ctx context.Context, g gitClient, commits []string, base, headID, planPath string) (string, bool, error) {
	doneLine, start12, end12, err := findLastDoneRecord(ctx, g, commits)
	if err != nil || len(doneLine) == 0 {
		return "", false, err
	}
	startID, okStart, err := resolveShortCommit(ctx, g, start12)
	if err != nil || !okStart {
		return "", false, err
	}
	endID, okEnd, err := resolveShortCommit(ctx, g, end12)
	if err != nil || !okEnd {
		return "", false, err
	}
	startAnc, err := g.isAncestor(ctx, startID, base)
	if err != nil || !startAnc {
		return "", false, err
	}
	endAnc, err := g.isAncestor(ctx, endID, headID)
	if err != nil || !endAnc {
		return "", false, err
	}
	after, err := g.revList(ctx, "--reverse", endID+".."+headID)
	if err != nil {
		return "", false, err
	}
	for _, c := range after {
		excl, err := isExcludableCommit(ctx, g, c, planPath)
		if err != nil {
			return "", false, err
		}
		if !excl {
			return "", false, nil
		}
	}
	return formatSkipOutput(ctx, g, doneLine, after)
}

func formatSkipOutput(ctx context.Context, g gitClient, doneLine []byte, after []string) (string, bool, error) {
	var out strings.Builder
	out.WriteString("SKIP ")
	out.Write(doneLine)
	out.WriteByte('\n')
	for _, c := range after {
		subject, err := g.run(ctx, "log", "-1", "--no-show-signature", "--format=%s", c)
		if err != nil {
			return "", false, fmt.Errorf("%w: git log failed", errGit)
		}
		out.WriteString(c[:shortCommitLen])
		out.WriteByte(' ')
		out.Write(bytes.TrimSuffix(subject, []byte("\n")))
		out.WriteByte('\n')
	}
	return out.String(), true, nil
}

func collectImplCoverage(ctx context.Context, g gitClient, commits []string, highPatterns []modelPattern) (covered, tainted map[string]struct{}, parentCounts map[string]int, err error) {
	covered = map[string]struct{}{}
	tainted = map[string]struct{}{}
	parentCounts = make(map[string]int, len(commits))
	for _, c := range commits {
		parents, lines, readErr := g.readCommit(ctx, c)
		if readErr != nil {
			return nil, nil, nil, fmt.Errorf("%w: cannot read commit %s", errGit, c)
		}
		parentCounts[c] = parents
		for _, line := range lines {
			if err := recordImplLine(ctx, g, line, highPatterns, covered, tainted); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	return covered, tainted, parentCounts, nil
}

func recordImplLine(ctx context.Context, g gitClient, line []byte, highPatterns []modelPattern, covered, tainted map[string]struct{}) error {
	start12, end12, ids, ok := parseImplRecordLine(line)
	if !ok {
		return nil
	}
	startID, okStart, err := resolveShortCommit(ctx, g, start12)
	if err != nil || !okStart {
		return err
	}
	endID, okEnd, err := resolveShortCommit(ctx, g, end12)
	if err != nil || !okEnd {
		return err
	}
	allHigh := true
	for _, id := range ids {
		if !matchesAnyPattern(id, highPatterns) {
			allHigh = false
			break
		}
	}
	rangeCommits, err := g.revList(ctx, startID+".."+endID)
	if err != nil {
		return err
	}
	for _, r := range rangeCommits {
		if allHigh {
			covered[r] = struct{}{}
		} else {
			tainted[r] = struct{}{}
		}
	}
	return nil
}

func checkAllHighCoverage(ctx context.Context, g gitClient, commits []string, planPath string, highPatterns []modelPattern) (string, error) {
	covered, tainted, parentCounts, err := collectImplCoverage(ctx, g, commits, highPatterns)
	if err != nil {
		return "", err
	}
	for _, c := range commits {
		if parentCounts[c] != 1 {
			return highReviewRunOut, nil
		}
		excl, err := commitOnlyTouchesPlanOrReadme(ctx, g, c, planPath)
		if err != nil {
			return "", err
		}
		if excl {
			continue
		}
		if _, ok := covered[c]; !ok {
			return highReviewRunOut, nil
		}
		if _, bad := tainted[c]; bad {
			return highReviewRunOut, nil
		}
	}
	return "NONE all-high\n", nil
}

// resolveShortCommit resolves a 12-hex commit OID prefix via --disambiguate
// so a local branch or tag sharing a 12-hex name cannot hijack a record. An
// unknown or ambiguous commit prefix returns ("", false, nil) so a stale record
// line is ignored, while any git failure fails closed as errGit.
func resolveShortCommit(ctx context.Context, g gitClient, prefix string) (string, bool, error) {
	out, err := g.run(ctx, "rev-parse", "--disambiguate="+prefix)
	if err != nil {
		return "", false, fmt.Errorf("%w: rev-parse --disambiguate=%s: %w", errGit, prefix, err)
	}
	var commitID string
	for line := range bytes.SplitSeq(bytes.TrimSuffix(out, []byte("\n")), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		cand := string(line)
		if !isHex40(cand) {
			return "", false, fmt.Errorf("%w: unexpected rev-parse --disambiguate output %q", errGit, cand)
		}
		typ, err := g.run(ctx, "cat-file", "-t", cand)
		if err != nil {
			return "", false, fmt.Errorf("%w: cat-file -t %s: %w", errGit, cand, err)
		}
		if string(bytes.TrimSuffix(typ, []byte("\n"))) != "commit" {
			continue
		}
		if commitID != "" {
			return "", false, nil
		}
		commitID = cand
	}
	if commitID == "" {
		return "", false, nil
	}
	return commitID, true, nil
}

func isExcludableCommit(ctx context.Context, g gitClient, commitID, planPath string) (bool, error) {
	parents, _, err := g.readCommit(ctx, commitID)
	if err != nil {
		return false, fmt.Errorf("%w: cannot read commit %s", errGit, commitID)
	}
	if parents != 1 {
		return false, nil
	}
	return commitOnlyTouchesPlanOrReadme(ctx, g, commitID, planPath)
}

func commitOnlyTouchesPlanOrReadme(ctx context.Context, g gitClient, commitID, planPath string) (bool, error) {
	out, err := g.run(ctx, "diff-tree", "-z", "--no-commit-id", "--name-only", "-r", "--no-renames", commitID)
	if err != nil {
		return false, fmt.Errorf("%w: git diff-tree failed for %s", errGit, commitID)
	}
	for _, p := range splitNullTerminated(out) {
		if string(p) != planPath && string(p) != readmeEnPath {
			return false, nil
		}
	}
	return true, nil
}

func isPlanPath(p string) bool {
	rest, ok := strings.CutPrefix(p, planPathPrefix)
	if !ok {
		return false
	}
	mid, ok := strings.CutSuffix(rest, planPathSuffix)
	if !ok {
		return false
	}
	return len(mid) > 0 && !strings.Contains(mid, "/")
}

func isHex12(b []byte) bool {
	if len(b) != shortCommitLen {
		return false
	}
	for _, c := range b {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// parseDoneRecordLine parses:
// ^(High|Opus) review: done ([0-9a-f]{12})\.\.([0-9a-f]{12}) \(critical [0-9]+, major [0-9]+, minor [0-9]+\)$
// on raw bytes so trailing CR or invalid UTF-8 never matches.
func parseDoneRecordLine(line []byte) (start12, end12 string, ok bool) {
	rest, matched := bytes.CutPrefix(line, []byte("High review: done "))
	if !matched {
		rest, matched = bytes.CutPrefix(line, []byte("Opus review: done "))
		if !matched {
			return "", "", false
		}
	}
	if len(rest) < shortCommitLen+2+shortCommitLen+1 {
		return "", "", false
	}
	s := rest[:shortCommitLen]
	if !isHex12(s) || rest[shortCommitLen] != '.' || rest[shortCommitLen+1] != '.' {
		return "", "", false
	}
	e := rest[shortCommitLen+2 : shortCommitLen*2+2]
	if !isHex12(e) {
		return "", "", false
	}
	tail := rest[shortCommitLen*2+2:]
	tail, matched = bytes.CutPrefix(tail, []byte(" (critical "))
	if !matched {
		return "", "", false
	}
	tail, matched = consumeDigits(tail)
	if !matched {
		return "", "", false
	}
	tail, matched = bytes.CutPrefix(tail, []byte(", major "))
	if !matched {
		return "", "", false
	}
	tail, matched = consumeDigits(tail)
	if !matched {
		return "", "", false
	}
	tail, matched = bytes.CutPrefix(tail, []byte(", minor "))
	if !matched {
		return "", "", false
	}
	tail, matched = consumeDigits(tail)
	if !matched || !bytes.Equal(tail, []byte(")")) {
		return "", "", false
	}
	return string(s), string(e), true
}

// parseImplRecordLine parses:
// ^Implementation model: ([0-9a-f]{12})\.\.([0-9a-f]{12}) (<id>(, <id>)*)$
// where <id> is one or more printable ASCII bytes other than space and comma.
func parseImplRecordLine(line []byte) (start12, end12 string, ids []string, ok bool) {
	rest, matched := bytes.CutPrefix(line, []byte("Implementation model: "))
	if !matched || len(rest) < shortCommitLen+2+shortCommitLen+2 {
		return "", "", nil, false
	}
	s := rest[:shortCommitLen]
	if !isHex12(s) || rest[shortCommitLen] != '.' || rest[shortCommitLen+1] != '.' {
		return "", "", nil, false
	}
	e := rest[shortCommitLen+2 : shortCommitLen*2+2]
	if !isHex12(e) || rest[shortCommitLen*2+2] != ' ' {
		return "", "", nil, false
	}
	idList := rest[shortCommitLen*2+3:]
	if len(idList) == 0 {
		return "", "", nil, false
	}
	for part := range bytes.SplitSeq(idList, []byte(", ")) {
		if !isModelIDToken(part) {
			return "", "", nil, false
		}
		ids = append(ids, string(part))
	}
	return string(s), string(e), ids, true
}

func isModelIDToken(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c <= asciiPrintableMin || c > asciiPrintableMax || c == ',' {
			return false
		}
	}
	return true
}

func consumeDigits(b []byte) ([]byte, bool) {
	i := 0
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		i++
	}
	return b[i:], i > 0
}
