//go:build test

package devguard

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/decide"
	"github.com/isseis/yt2column/internal/doctestutil"
	"github.com/isseis/yt2column/internal/fixprguard"
)

// TestDecideToolCallForm checks that the command documents build and run the
// decision tool only through origin/main's launcher: every line of a
// backquote-fenced block that names the tool (namesDecideTool) is the
// write-out or an approved run, and every code span that names it is a name
// alone. A tilde fence or a fence of four or more backquotes, which
// doctestutil.CodeTexts cannot read, is an error. Building or running the work tree's
// decide, or a decide on PATH, would let the branch under review change the
// decision, and an argument written into a run would put a value on the
// command line. _lib/decide-tool.md gives the three lines on consecutive lines,
// and its build-failure list gives a remedy for exactly the reasons the
// launcher reports, so a reason the launcher adds is not left without one.
// The state check is given only in decide-tool.md's The state check call:
// its first call resolves the reference once, and its later calls write the
// launcher out from that pinned commit, never from refs/remotes/origin/main,
// which a worker could move. A worktree-state run in any other place could
// resolve the reference again after a worker ran. The request-decision run
// follows a worker too, so pr-review-request.md's decision gives it only in
// the pinned form.
func TestDecideToolCallForm(t *testing.T) {
	t.Parallel()
	// allBlockLines gathers the code block lines of every command document,
	// for the count of the state check's forms below.
	var allBlockLines []string
	for _, rel := range doctestutil.CommandDocs(t, repositoryRoot) {
		doc := doctestutil.ReadDoc(t, filepath.Join(repositoryRoot, rel))
		// doctestutil.CodeTexts reads only backquote fences, so a tilde fence would hide
		// its lines from this check, and it closes a block opened with four
		// or more backquotes at an inner three-backquote line, so the lines
		// after that one would be read as prose; no command document uses
		// either.
		for line := range strings.SplitSeq(doc, "\n") {
			trimmed := strings.TrimLeft(line, " \t")
			if strings.HasPrefix(trimmed, "~~~") {
				t.Errorf("%s has a tilde-fenced code block, which this check cannot read: %q", rel, line)
			}
			if strings.HasPrefix(trimmed, "````") {
				t.Errorf("%s has a code block fenced with four or more backquotes, which this check cannot read: %q", rel, line)
			}
		}
		blockLines, spans := doctestutil.CodeTexts(doc)
		allBlockLines = append(allBlockLines, blockLines...)
		// isRun is the one reading of a run line both checks below use: an
		// approved run, or the general form in _lib/decide-tool.md.
		isRun := func(code string) bool {
			return slices.Contains(decideRuns, code) || (code == decideRunForm && rel == decideToolRel)
		}
		// Every write-out but the pinned ones, of The state check call and of
		// pr-review-request.md's decision, reads
		// the commit the reference line just before it resolved, and is
		// followed by a run, and every run follows a write-out: a write-out
		// after another line (git rev-parse HEAD, say) would build the
		// branch's own tool, and a run alone leaves where its launcher came
		// from unsaid. A pinned write-out and its pinned run stand as one
		// pair in the same way, so the run reads the launcher of the pinned
		// commit and not one written out elsewhere.
		pinnedRun := map[string]string{
			decideToolRel:      statePinnedRun,
			prReviewRequestRel: reviewRecordsRunRequest,
		}[rel]
		isPinned := func(code string) bool {
			return pinnedRun != "" && (code == pinnedShow || code == pinnedRun)
		}
		for i, code := range blockLines {
			if pinnedRun != "" && code == pinnedRun && (i < 1 || blockLines[i-1] != pinnedShow) {
				t.Errorf("%s runs the launcher without writing it out from the pinned commit on the line before: %q", rel, code)
			}
			if code == pinnedShow && (i+1 >= len(blockLines) || blockLines[i+1] != pinnedRun) {
				t.Errorf("%s writes out the launcher from the pinned commit without a run of it on the line after it", rel)
			}
			if isRun(code) && (i < 1 || blockLines[i-1] != decideShow) {
				t.Errorf("%s runs the launcher without writing it out on the line before: %q", rel, code)
			}
			if code != decideShow {
				continue
			}
			if i < 1 || blockLines[i-1] != decideRef {
				t.Errorf("%s writes out the launcher without %q on the line before it", rel, decideRef)
			}
			if i+1 >= len(blockLines) || !slices.Contains(append(slices.Clone(decideRuns), decideRunForm), blockLines[i+1]) {
				t.Errorf("%s writes out the launcher without a run of it on the line after it", rel)
			}
		}
		for i, code := range slices.Concat(blockLines, spans) {
			if !namesDecideTool(code) {
				continue
			}
			inBlock := i < len(blockLines)
			switch {
			case inBlock && (code == decideShow || isRun(code) || isPinned(code)):
			case !inBlock && slices.Contains(decideToolNames, code):
			default:
				t.Errorf("%s has %q, which neither names the decision tool nor writes out or runs origin/main's launcher in an approved form", rel, code)
			}
		}
	}

	doc := doctestutil.ReadDoc(t, decideToolPath)
	blockLines, _ := doctestutil.CodeTexts(headingSection("## The call")(t, doc))
	if i := slices.Index(blockLines, decideShow); i < 1 || i+1 >= len(blockLines) ||
		blockLines[i-1] != decideRef || blockLines[i+1] != decideRunForm {
		t.Errorf("decide-tool.md's The call has no code block lines %q, %q, %q in this order", decideRef, decideShow, decideRunForm)
	}

	// The state check call has exactly two code blocks: the first call, which
	// resolves refs/remotes/origin/main on the line before the write-out, and
	// the later calls, which write the launcher out from the pinned commit and
	// run it and do nothing else. Comparing whole blocks keeps a later call
	// from resolving the reference again, and keeps the lines of one call from
	// being split across blocks with prose between them.
	stateSection := headingSection("## The state check call")(t, doc)
	wantBlocks := [][]string{{decideRef, decideShow, stateRun}, {pinnedShow, statePinnedRun}}
	gotBlocks := doctestutil.FencedBlocks(stateSection)
	if len(gotBlocks) != len(wantBlocks) {
		t.Errorf("decide-tool.md's The state check call has %d code blocks, want %d", len(gotBlocks), len(wantBlocks))
	}
	for i, block := range gotBlocks[:min(len(gotBlocks), len(wantBlocks))] {
		if !block.Closed || !slices.Equal(block.Lines, wantBlocks[i]) {
			t.Errorf("decide-tool.md's The state check call has code block %d %q (closed %t), want %q", i+1, block.Lines, block.Closed, wantBlocks[i])
		}
	}
	stateBlockLines, _ := doctestutil.CodeTexts(stateSection)
	for _, form := range []string{stateRun, statePinnedRun} {
		equal := func(l string) bool { return l == form }
		inSection, all := countFunc(stateBlockLines, equal), countFunc(allBlockLines, equal)
		if inSection != 1 || all != 1 {
			t.Errorf("the command documents have %q %d times, %d of them in decide-tool.md's The state check call; want it there once and nowhere else", form, all, inSection)
		}
	}

	var want []string
	for _, m := range buildFailureReason.FindAllStringSubmatch(doctestutil.ReadDoc(t, launcherPath), -1) {
		reason := m[1] + m[2]
		if !slices.Contains(want, reason) {
			want = append(want, reason)
		}
	}
	var got []string
	for line := range strings.SplitSeq(headingSection("## A build failure")(t, doc), "\n") {
		if reason, _, ok := strings.Cut(strings.TrimPrefix(line, "- `"), "`: "); ok && strings.HasPrefix(line, "- `") {
			got = append(got, reason)
		}
	}
	slices.Sort(want)
	slices.Sort(got)
	if len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("decide-tool.md's A build failure gives remedies for %q, but the launcher reports %q", got, want)
	}
}

// TestReviewRecordsCallSite checks that each place that decides from the
// review records runs the review-records subcommand through origin/main's
// launcher: task-pr-handoff.md's Part B step 3 (its three modes),
// runplan.md's step 7.7 and B1, runpr.md's step 1 and step 3 (coverage and
// merge-gate), cross-check-review.md's validity decision, which the launch,
// checkpoint, and pre-push entries run, the merge-reference runs of its
// merge check and merge gate, and crosscheck.md's decision have the
// reading of the reference, the write-out, and the run on consecutive lines,
// so a renamed form does not pass by matching nothing, and each names
// _lib/decide-tool.md, which gives the reading of a build failure.
// pr-review-request.md's request-decision run follows a worker, so its
// decision's code blocks hold, in this order and nothing else, the reading of
// the reference and the write-out of the escalation file before the worker,
// and the write-out and the run from the pinned commit after it.
// The cross-check mode is run only by its own name, never by its
// compatibility alias fable: TestDecideToolCallForm accepts no other run.
func TestReviewRecordsCallSite(t *testing.T) {
	t.Parallel()
	for _, site := range []struct {
		name, path, run string
		section         func(*testing.T, string) string
	}{
		{"handoff step 3's unreviewed", handoffPath, reviewRecordsRunUnreviewed, handoffStep3},
		{"handoff step 3's cross-check-fixes", handoffPath, reviewRecordsRunFixes, handoffStep3},
		{"handoff step 3's coverage", handoffPath, reviewRecordsRunTaskDocs, handoffStep3},
		{"runplan.md's step 7.7", runplanPath, reviewRecordsRunAttempts, runplanStep77},
		{"runplan.md's B1", runplanPath, reviewRecordsRunAttempts, runplanB1},
		{"runpr.md's step 1", runprPath, reviewRecordsRunUnreviewed, headingSection(runprStep1)},
		{"runpr.md's step 3 coverage", runprPath, reviewRecordsRunCoverage, headingSection(runprStep3)},
		{"runpr.md's step 3 merge gate", runprPath, reviewRecordsRunMergeGate, headingSection(runprStep3)},
		{"cross-check-review.md's validity decision", crossCheckReviewPath, reviewRecordsRunCrossCheck, headingSection("## The validity decision")},
		{"cross-check-review.md's merge check", crossCheckReviewPath, reviewRecordsRunMergeRef, headingSection("## The merge check")},
		{"cross-check-review.md's merge gate", crossCheckReviewPath, reviewRecordsRunMergeRef, headingSection(mergeGateEntry)},
		{"crosscheck.md's decision", crosscheckPath, reviewRecordsRunRange, headingSection("## Procedure")},
	} {
		checkDecideCallSite(t, site.name, site.section(t, doctestutil.ReadDoc(t, site.path)), site.run)
	}
	decision := headingSection(requestDecision)(t, doctestutil.ReadDoc(t, prReviewRequestPath))
	lines, spans := doctestutil.CodeTexts(decision)
	if !slices.Contains(spans, decideToolRef) {
		t.Errorf("pr-review-request.md %q has no code span %q", requestDecision, decideToolRef)
	}
	// Comparing every line keeps a second reading of the reference, in any
	// form, from standing after the worker.
	want := []string{decideRef, escalationShow, pinnedShow, reviewRecordsRunRequest}
	if !slices.Equal(lines, want) {
		t.Errorf("pr-review-request.md %q has the code block lines %q, want exactly %q", requestDecision, lines, want)
	}
}

// TestRecordLinePrefixesDistinct checks that the record lines the
// cross-check partial review, the merge check, and the seen-range line add
// cannot be read as an existing record line or as one another: no new prefix
// equals an existing one or another new one, and neither starts with the
// other. The existing prefixes are those of local-cli-review.md step 7's
// table (the seen-range line aside), of the code blocks of high-review.md's
// "Record lines", which the decision tool's high-review subcommand and the
// local CLI review's readers read, and the legacy prefixes the readers still accept
// (legacyRecordPrefixes); the new ones are those of cross-check-review.md's
// "Record lines" table, the seen-range line, and those the tools that write
// the relay review's and the manual PR review decision's lines export, and the
// outcome line of pr-review-request.md's "The outcome record line".
func TestRecordLinePrefixesDistinct(t *testing.T) {
	t.Parallel()
	const seenPrefix = "Local CLI reviewed:"
	existing := map[string]struct{}{}
	var added []string
	for _, prefix := range tableLinePrefixes(t, "local-cli-review.md step 7", localReviewStep7(t)) {
		if prefix == seenPrefix {
			added = append(added, prefix)
			continue
		}
		existing[prefix] = struct{}{}
	}
	localCount := len(existing)
	high := doctestutil.RequireSection(t, "high-review.md", doctestutil.ReadDoc(t, highReviewPath), "## Record lines")
	blockLines, _ := doctestutil.CodeTexts(high)
	for _, line := range blockLines {
		existing[recordPrefix(t, "high-review.md \"Record lines\"", line)] = struct{}{}
	}
	highCount := len(existing) - localCount
	for _, prefix := range legacyRecordPrefixes {
		existing[prefix] = struct{}{}
	}
	crossCheck := doctestutil.RequireSection(t, "cross-check-review.md", doctestutil.ReadDoc(t, crossCheckReviewPath), "## Record lines")
	// The table's rows are of two families, the cross-check lines and the
	// merge check lines. The rows of one family may share a prefix (three
	// rows are "Cross-check review:"), so each distinct prefix is compared
	// once; the families give the lower bounds, so a merge check row moved
	// into the cross-check family's prefixes fails them.
	families := map[bool]map[string]struct{}{false: {}, true: {}}
	for _, prefix := range tableLinePrefixes(t, "cross-check-review.md \"Record lines\"", crossCheck) {
		families[strings.HasPrefix(prefix, mergeCheckFamily)][prefix] = struct{}{}
	}
	for _, family := range families {
		for prefix := range family {
			added = append(added, prefix)
		}
	}
	// The relay review's record line and the manual PR review decision's:
	// decide must count none of them.
	added = append(added, fixprguard.RelayRecordPrefix, decide.ManualReviewDecisionPrefix)
	// The outcome line's form is the one line of its section's code block.
	outcome, _ := doctestutil.CodeTexts(doctestutil.RequireSection(t, "pr-review-request.md", doctestutil.ReadDoc(t, prReviewRequestPath), requestOutcomeLine))
	if len(outcome) != 1 {
		t.Fatalf("pr-review-request.md %q gives %d code block lines, want the one form of the outcome line", requestOutcomeLine, len(outcome))
	}
	added = append(added, recordPrefix(t, "pr-review-request.md", outcome[0]))
	// The lower bounds keep a table the reading misses from passing with
	// nothing compared.
	if localCount < 3 || highCount < 2 || len(families[false]) < 5 || len(families[true]) < 3 ||
		!slices.Contains(added, seenPrefix) {
		t.Fatalf("read %d prefixes from local-cli-review.md step 7, %d more from high-review.md, %d cross-check and %d merge check prefixes from cross-check-review.md, and the seen-range line %v; want at least 3, 2, 5, 3, and true",
			localCount, highCount, len(families[false]), len(families[true]), slices.Contains(added, seenPrefix))
	}
	for i, n := range added {
		for e := range existing {
			if strings.HasPrefix(n, e) || strings.HasPrefix(e, n) {
				t.Errorf("the new record line prefix %q overlaps the existing prefix %q", n, e)
			}
		}
		for _, o := range added[i+1:] {
			if strings.HasPrefix(n, o) || strings.HasPrefix(o, n) {
				t.Errorf("the new record line prefixes %q and %q overlap", n, o)
			}
		}
	}
}

// TestRecordCommitsCheckMention checks that each section that makes a commit
// holding a cross-check, merge check, high-model review, or manual PR review
// line runs the mention check first: it holds the check's command or names
// local-cli-review.md step 7's "Mention check". Such a line carries the
// session's summaries of findings, which may hold the mention. A section that
// runs the check itself must hold the command at its "**Mention check.**"
// label, before its first git commit: it may name step 7 for another reason,
// so naming it proves nothing. The order is read from the plain text "git
// commit", so a form with options between the words (git -C <dir> commit) is
// left to the PR review.
func TestRecordCommitsCheckMention(t *testing.T) {
	t.Parallel()
	runplan := doctestutil.ReadDoc(t, runplanPath)
	var step78 string
	for line := range strings.Lines(runplan) {
		if strings.HasPrefix(line, "7.8. ") {
			step78 = line
		}
	}
	crossCheck := doctestutil.ReadDoc(t, crossCheckReviewPath)
	for _, site := range []struct{ name, text string }{
		{"local-cli-review.md step 7", localReviewStep7(t)},
		{"runplan.md step 7.8", step78},
		{"cross-check-review.md \"Record lines\"", doctestutil.RequireSection(t, "cross-check-review.md", crossCheck, "## Record lines")},
		{"cross-check-review.md \"The standalone path\"", doctestutil.RequireSection(t, "cross-check-review.md", crossCheck, "## The standalone path")},
		{"cross-check-review.md \"The merge check\"", doctestutil.RequireSection(t, "cross-check-review.md", crossCheck, "## The merge check")},
		{"cross-check-review.md \"Entry 5: merge gate\"", doctestutil.RequireSection(t, "cross-check-review.md", crossCheck, mergeGateEntry)},
		{"cross-check-review.md \"The handoff stop\"", doctestutil.RequireSection(t, "cross-check-review.md", crossCheck, "## The handoff stop")},
		{"high-review.md \"Record lines\"", doctestutil.RequireSection(t, "high-review.md", doctestutil.ReadDoc(t, highReviewPath), "## Record lines")},
	} {
		text := flat(site.text)
		if text == "" {
			t.Errorf("%s is missing", site.name)
			continue
		}
		if !strings.Contains(text, mentionCheckCommand) && !strings.Contains(text, flat(mentionCheckReference)) {
			t.Errorf("%s neither runs %s nor names %s", site.name, mentionCheckCommand, mentionCheckReference)
		}
	}
	for _, site := range []struct{ name, section string }{
		{"task-pr-handoff.md Part B step 2.8", handoffStep28(t, doctestutil.ReadDoc(t, handoffPath))},
		{"pr-review-request.md \"The outcome commit\"", doctestutil.RequireSection(t, "pr-review-request.md", doctestutil.ReadDoc(t, prReviewRequestPath), requestOutcomeCommit)},
	} {
		requireMentionCheck(t, site.name, site.section)
		check, commit := strings.Index(site.section, "**Mention check.**"), strings.Index(site.section, "git commit")
		if commit < 0 || check > commit {
			t.Errorf("%s has its first git commit at %d and its mention check at %d, want a commit after the check", site.name, commit, check)
		}
	}
}

// runplanStep77 and runplanB1 find runplan.md's step 7.7 and the B1 item of
// "Before the PR", the two sections that run the local CLI review.
var (
	runplanStep77 = itemSection("7.7. Local CLI review", "\n7.8. ")
	runplanB1     = itemSection("B1. **CLI safety net.**", "\nB2. ")
)

// handoffStep3 finds task-pr-handoff.md's Part B step 3, which writes the PR
// body.
var handoffStep3 = itemSection("3. Push and create the PR for the current branch.", "\n4. Run AFTER_CREATE")

// handoffStep28 finds task-pr-handoff.md's Part B step 2.8, which commits the
// decision record line.
var handoffStep28 = itemSection("2.8. Decide whether the PR needs", "\n3. Push and create the PR")

// crosscheckPath is the standalone cross-check command, which runs the
// review-range mode.
const crosscheckPath = "../../.claude/commands/crosscheck.md"

// The code block lines a command document may write a call of the decision
// tool in (_lib/decide-tool.md): the reading of origin/main's commit, by its
// full reference so a local branch named origin/main cannot stand in; the
// write-out of that commit's launcher to <launcher>, by the commit ID the
// reading printed and without replace refs; and the run of that copy, which
// builds decide from the same commit.
const (
	decideRef       = "git rev-parse --verify 'refs/remotes/origin/main^{commit}'"
	decideShow      = "git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>"
	decideRunPrefix = "bash <launcher> --run <command-run> <origin-main-commit> "
	decideRunForm   = decideRunPrefix + "<subcommand> <argument>..."
	// The pinned form writes the launcher out from a commit resolved before a
	// worker ran, and runs it, without resolving the reference again.
	pinnedShow         = "git --no-replace-objects show <pinned-commit>:.claude/commands/_lib/decide-launcher.sh > <launcher>"
	pinnedRunPrefix    = "bash <launcher> --run <command-run> <pinned-commit> "
	escalationShow     = "git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/pr-review-escalation.md > <escalation-file>"
	decideToolPath     = "../../.claude/commands/_lib/decide-tool.md"
	decideToolRel      = ".claude/commands/_lib/decide-tool.md"
	decideToolRef      = "_lib/decide-tool.md"
	launcherPath       = "../../.claude/commands/_lib/decide-launcher.sh"
	prReviewRequestRel = ".claude/commands/_lib/pr-review-request.md"
)

// The runs of the review-records subcommand the command documents make.
const (
	reviewRecordsRunCoverage   = decideRunPrefix + "review-records coverage <LAST_REVIEWED> <HEAD> <PLAN> <SIDE>"
	reviewRecordsRunMergeGate  = decideRunPrefix + "review-records merge-gate <LAST_REVIEWED> <HEAD> <PLAN> <SIDE>"
	reviewRecordsRunTaskDocs   = decideRunPrefix + "review-records coverage none <HEAD> <PLAN> <SIDE>"
	reviewRecordsRunAttempts   = decideRunPrefix + "review-records cli-attempts <HEAD>"
	reviewRecordsRunFixes      = decideRunPrefix + "review-records cross-check-fixes <HEAD>"
	reviewRecordsRunUnreviewed = decideRunPrefix + "review-records unreviewed <HEAD> <PLAN>"
	reviewRecordsRunCrossCheck = decideRunPrefix + "review-records cross-check <ENTRY> <HEAD> <PLAN> <SIDE>"
	reviewRecordsRunRange      = decideRunPrefix + "review-records review-range <HEAD> <PLAN> <SIDE>"
	reviewRecordsRunMergeRef   = decideRunPrefix + "review-records merge-reference <MERGE> <HEAD>"
	reviewRecordsRunRequest    = pinnedRunPrefix + "review-records request-decision <WORKER> <REPLY> <MODEL> <HEAD> <PLAN> <SIDE>"
)

// The state check's run before the launch, and its run from the pinned commit
// after it.
const (
	stateRun       = decideRunPrefix + "worktree-state"
	statePinnedRun = pinnedRunPrefix + "worktree-state"
)

// decideRuns are every run line a command document may write after resolving
// the reference: the runs of the subcommands but the pinned ones. The general form is approved only in
// _lib/decide-tool.md, which binds no subcommand or argument to it.
var decideRuns = []string{
	reviewRecordsRunCoverage, reviewRecordsRunTaskDocs, reviewRecordsRunUnreviewed,
	reviewRecordsRunAttempts, reviewRecordsRunFixes, reviewRecordsRunMergeGate,
	reviewRecordsRunCrossCheck, reviewRecordsRunRange, reviewRecordsRunMergeRef,
	highReviewDecisionRun, adrCandidatesRun, fixprRouteRun, relayInputsRun, stateRun,
}

// fixprRouteRun is the run of the fixpr-route subcommand on the PR facts file
// fixpr.md's Phase 0 wrote. The facts reach the tool only through that file,
// never on the command line.
const fixprRouteRun = decideRunPrefix + "fixpr-route <pr-facts-file>"

// TestFixprRouteCallSite checks that only fixpr.md runs the fixpr-route
// subcommand, and only once, and that its Phase 1, where the routing guidance is, has the
// reading of the reference, the write-out of origin/main's launcher, and the
// run on consecutive lines, and names _lib/decide-tool.md, which gives the
// reading of a build failure the guidance does not stop on.
func TestFixprRouteCallSite(t *testing.T) {
	t.Parallel()
	const caller = ".claude/commands/fixpr.md"
	for _, rel := range doctestutil.CommandDocs(t, repositoryRoot) {
		blockLines, _ := doctestutil.CodeTexts(doctestutil.ReadDoc(t, filepath.Join(repositoryRoot, rel)))
		if rel != caller && slices.Contains(blockLines, fixprRouteRun) {
			t.Errorf("%s runs the fixpr-route subcommand; only %s may", rel, caller)
		}
	}
	fixpr := doctestutil.ReadDoc(t, fixprPath)
	blockLines, _ := doctestutil.CodeTexts(fixpr)
	runs := 0
	for _, code := range blockLines {
		if code == fixprRouteRun {
			runs++
		}
	}
	if runs != 1 {
		t.Errorf("fixpr.md runs the fixpr-route subcommand %d times, want once", runs)
	}
	phase1 := doctestutil.RequireSection(t, "fixpr.md", fixpr, fixprPhase1)
	checkDecideCallSite(t, "fixpr.md's Phase 1", phase1, fixprRouteRun)
}

// relayInputsRun is the run of the relay-inputs subcommand on the branch's
// head. Its output goes to a scratchpad file the guard tool reads, so the
// redirection is part of the approved line.
const relayInputsRun = decideRunPrefix + "relay-inputs <HEAD> > <inputs-file>"

// TestRelayInputsCallSite checks that only relayreview.md runs the
// relay-inputs subcommand, and only once, and that its Material and
// questions section has the reading of the reference, the write-out of
// origin/main's launcher, and the run on consecutive lines, and names
// _lib/decide-tool.md, which gives the reading of a build failure.
func TestRelayInputsCallSite(t *testing.T) {
	t.Parallel()
	const caller = ".claude/commands/relayreview.md"
	for _, rel := range doctestutil.CommandDocs(t, repositoryRoot) {
		blockLines, _ := doctestutil.CodeTexts(doctestutil.ReadDoc(t, filepath.Join(repositoryRoot, rel)))
		if rel != caller && slices.Contains(blockLines, relayInputsRun) {
			t.Errorf("%s runs the relay-inputs subcommand; only %s may", rel, caller)
		}
	}
	doc := doctestutil.ReadDoc(t, relayreviewPath)
	blockLines, _ := doctestutil.CodeTexts(doc)
	if runs := countFunc(blockLines, func(l string) bool { return l == relayInputsRun }); runs != 1 {
		t.Errorf("relayreview.md runs the relay-inputs subcommand %d times, want once", runs)
	}
	section := doctestutil.RequireSection(t, "relayreview.md", doc, relayreviewMaterial)
	checkDecideCallSite(t, "relayreview.md's "+relayreviewMaterial, section, relayInputsRun)
}

// decideToolNames are the code spans that only name the decision tool, its
// launcher, its subcommands, or its files: a span that names one of them
// some other way could show a reader another way to build or run it.
var decideToolNames = []string{
	"decide", "<launcher>", "_lib/decide-launcher.sh", ".claude/commands/_lib/decide-launcher.sh",
	"cmd/decide", "internal/decide", "internal/decide/review_records.go",
	"internal/decide/high_review.go", "internal/decide/adr_candidates.go", "internal/decide/fixpr_route.go",
	"internal/decide/relay_inputs.go", "internal/decide/worktree_state.go",
	"${TMPDIR:-/tmp}/decide-launcher-cache-<uid>", "${TMPDIR:-/tmp}/decide-launcher-cache-<uid>/<command-run>",
	"decide-launcher: build failed: <reason>",
	"review-records", "review-records request-decision", "high-review", "adr-candidates", "fixpr-route",
	"relay-inputs", "worktree-state",
}

// namesDecideTool reports whether code names the decision tool: its
// launcher or the launcher's placeholder, its source directories, a
// subcommand as a word of its own, or a decide command as the first word.
func namesDecideTool(code string) bool {
	for _, part := range []string{"<launcher>", "decide-launcher", "cmd/decide", "internal/decide"} {
		if strings.Contains(code, part) {
			return true
		}
	}
	words := strings.Fields(code)
	if len(words) > 0 && (words[0] == "decide" || strings.HasSuffix(words[0], "/decide")) {
		return true
	}
	return slices.ContainsFunc(words, func(w string) bool {
		return w == "review-records" || w == "high-review" || w == "adr-candidates" || w == "fixpr-route" ||
			w == "relay-inputs" || w == "worktree-state"
	})
}

// buildFailureReason matches a launcher line that reports a build failure,
// through its fail_build function or by printing the line itself, and
// captures the reason. A reason the launcher reports in a third way would be
// missed here; TestDecideLauncherExitCodes runs each reason the launcher
// has.
var buildFailureReason = regexp.MustCompile(`\bfail_build ([a-z-]+)|'decide-launcher: build failed: ([a-z-]+)\\n'`)

// checkDecideCallSite checks that section has the three lines of the call
// with run as the third, on consecutive lines of a code block, and a code
// span naming _lib/decide-tool.md. A section may hold several calls, so
// every occurrence of run is looked at, not only the first write-out.
func checkDecideCallSite(t *testing.T, name, section, run string) {
	t.Helper()
	blockLines, spans := doctestutil.CodeTexts(section)
	found := false
	for i, line := range blockLines {
		if line == run && i >= 2 && blockLines[i-1] == decideShow && blockLines[i-2] == decideRef {
			found = true
		}
	}
	if !found {
		t.Errorf("%s has no code block lines %q, %q, %q in this order", name, decideRef, decideShow, run)
	}
	if !slices.Contains(spans, decideToolRef) {
		t.Errorf("%s has no code span %q", name, decideToolRef)
	}
}

// Paths of the other documents that define or write record lines.
const (
	highReviewPath = "../../.claude/commands/_lib/high-review.md"
	runplanPath    = "../../.claude/commands/runplan.md"
)

// recordPrefix is a record line's prefix: its text up to and including the
// first colon.
func recordPrefix(t *testing.T, where, line string) string {
	t.Helper()
	prefix, _, ok := strings.Cut(line, ":")
	if !ok {
		t.Fatalf("%s has the record line %q, which has no colon", where, line)
	}
	return prefix + ":"
}

// tableLinePrefixes returns the prefixes of the record lines named in the
// first column of the record-line tables in section, the tables whose
// header's first cell is "Line".
func tableLinePrefixes(t *testing.T, where, section string) []string {
	t.Helper()
	var prefixes []string
	inTable := false
	for row := range strings.Lines(section) {
		trimmed := strings.TrimSpace(row)
		if !strings.HasPrefix(trimmed, "|") {
			inTable = false
			continue
		}
		first, _, ok := strings.Cut(strings.TrimPrefix(trimmed, "| "), " | ")
		if first == "Line" {
			inTable = true
			continue
		}
		if !inTable || !ok || !strings.HasPrefix(first, "`") {
			continue
		}
		if line, found := doctestutil.FirstCodeSpan(first); found {
			prefixes = append(prefixes, recordPrefix(t, where, line))
		}
	}
	return prefixes
}

// legacyRecordPrefixes are the prefixes of the legacy record lines older
// branches wrote, which the readers still accept with the meaning of the new
// line (high-review.md's and cross-check-review.md's "Record lines"). A new
// prefix that overlaps one of them would be read as the legacy line. The
// list is kept by hand: it follows the legacy forms the "Record lines"
// sections name and the decision tool's review-records and high-review
// subcommands accept, and changes with them.
var legacyRecordPrefixes = []string{"Opus review:", "Fable review:", "Fable scope:", "Fable finding:"}

// mergeCheckFamily starts the prefix of every merge check line in
// cross-check-review.md's "Record lines".
const mergeCheckFamily = "Merge check"

// mentionCheckReference is how a section names the mention check that runs
// before a commit of record lines.
const mentionCheckReference = "`_lib/local-cli-review.md` step 7, \"Mention check\""
