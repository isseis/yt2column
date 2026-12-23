package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Names of the files run writes: the results to commit, and the work lists.
const (
	summaryFile    = "summary.md"
	perPRFile      = "per_pr.md"
	candidatesFile = "candidates.md"
	toJudgeFile    = "pending.md"
	unreadableFile = "unreadable.md"
	leakFile       = "leak_candidates.md"
)

// inputs identify what a run read. Every file run writes starts with them, so
// files of two different runs can be told apart.
type inputs struct {
	Record          fetchRecord
	PopulationStart time.Time // of the comparison
	ContextCommit   string
	SwitchCommit    string // the commit that split the cross-check into two roles
	Code            codeState
	Judgments       string // SHA-256 of the judgment table
	Leaks           string // SHA-256 of the leak table
}

// readInput returns the content of the file flag gave, and sets digest to its
// SHA-256.
func readInput(flag, path string, digest *string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &StopError{Rule: ErrInputRead, Flag: flag, File: path}
	}
	sum := sha256.Sum256(data)
	*digest = hex.EncodeToString(sum[:])
	return data, nil
}

func (in inputs) lines() string {
	code, changes := "none", "none"
	if in.Code.Commit != "" {
		code = in.Code.Commit
	}
	if in.Code.Digest != "" {
		changes = "sha256 " + in.Code.Digest
	}
	var b strings.Builder
	for _, line := range [][2]string{
		{"Repository", in.Record.Repo},
		{"Fetched PRs merged after", utc(in.Record.Since)},
		{"Fetched at", utc(in.Record.FetchedAt)},
		{"Compared PRs merged after", utc(in.PopulationStart)},
		{"_context.md commit", in.ContextCommit},
		{"Commit that split the cross-check roles", in.SwitchCommit},
		{"Tally code commit", code},
		{"Tally code changes after the commit", changes},
		{"judgments.md", "sha256 " + in.Judgments},
		{"leaks.md", "sha256 " + in.Leaks},
	} {
		b.WriteString("- " + line[0] + ": " + line[1] + "\n")
	}
	return b.String()
}

func utc(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// prTally is what run reads of one PR.
type prTally struct {
	Number            int
	Unexpected        bool
	UnexpectedThreads int
	Records           prRecords // with the findings of the threads added
	Signals           map[Reviewer]reviewSignals
	Kind              PRKind
	// Group, AfterSwitch, and Compared are set for a task PR only.
	Group       Group
	AfterSwitch bool // merged after the cross-check was split into two roles
	Compared    bool // in the population of the group comparison, and of nothing else
}

// tallyPRs reads the records and threads of every PR of the store, in the
// order of the PR numbers.
func tallyPRs(ctx context.Context, git gitClient, in inputs, roles roleReader, s store) ([]prTally, error) {
	var tallies []prTally
	for _, pr := range slices.SortedFunc(slices.Values(s.PRs), func(a, b prItem) int { return cmp.Compare(a.Number, b.Number) }) {
		m := s.Files[pr.Number].Material
		if m == nil {
			tallies = append(tallies, prTally{Number: pr.Number, Unexpected: true})
			continue
		}
		if err := checkFindingIDs(pr.Number, *m); err != nil {
			return nil, err
		}
		records, err := readRecords(roles, pr, *m)
		if err != nil {
			return nil, err
		}
		signals := map[Reviewer]reviewSignals{}
		for _, reviewer := range reviewers {
			signal := readSignals(reviewer, s.Record.Owner, pr, *m)
			if signal.Completed || signal.Automatic {
				records.Runs = append(records.Runs, ReviewRun{Source: SourcePRReview, Reviewer: reviewer, State: RunStateRan})
			}
			signals[reviewer] = signal
		}
		threads, unexpected, err := readThreads(ctx, git, s.Record.Owner, pr, *m, signals)
		if err != nil {
			return nil, err
		}
		records.Findings = append(records.Findings, threads...)
		changed := changedPaths(m.Files)
		for i, f := range records.Findings {
			records.Findings[i].Kind = unjudgedKind(f, changed)
		}
		tally := prTally{Number: pr.Number, UnexpectedThreads: unexpected, Records: records, Signals: signals}
		if tally.Kind, err = prKind(ctx, git, s.Record.Repo, pr, m.Files); err != nil {
			return nil, err
		}
		if tally.Kind != PRKindNone {
			tally.Group = groupOf(records.Runs)
			tally.Compared = pr.MergedAt.After(in.PopulationStart)
			if tally.AfterSwitch, err = afterSwitch(ctx, git, in.SwitchCommit, pr.MergeCommit); err != nil {
				return nil, atPR(err, pr.Number)
			}
		}
		tallies = append(tallies, tally)
	}
	return tallies, nil
}

// findingsByID returns every finding the judgment table may name. A finding
// known only from a count, and one of an unexpected thread or PR, has no ID.
func findingsByID(tallies []prTally) map[FindingID]Finding {
	known := map[FindingID]Finding{}
	for _, t := range tallies {
		for _, f := range t.Records.Findings {
			known[f.ID] = f
		}
	}
	return known
}

// sourceRow is a row of the tables by source. The cross-check records made
// after the PR was created and each reviewer have a row of their own.
type sourceRow struct {
	source        Source
	reviewer      Reviewer
	afterCreation bool
}

// row returns the row that counts f.
func (f Finding) row() sourceRow {
	return sourceRow{source: f.Source, reviewer: f.Reviewer, afterCreation: f.AfterCreation}
}

func (r sourceRow) label() string {
	if r.afterCreation {
		return string(r.source) + " (after creation)"
	}
	if r.reviewer != ReviewerNone {
		return string(r.source) + " (" + string(r.reviewer) + ")"
	}
	return string(r.source)
}

// sourceRows are the rows in the order the output lists them.
var sourceRows = []sourceRow{
	{source: SourceSelf},
	{source: SourceLocalCLI},
	{source: SourceCrossCheck},
	{source: SourceCrossCheck, afterCreation: true},
	{source: SourceMergeGate},
	{source: SourceMergeCheck},
	{source: SourceHighReview},
	{source: SourceRelay},
	{source: SourcePRReview, reviewer: ReviewerCodeRabbit},
	{source: SourcePRReview, reviewer: ReviewerSourcery},
	{source: SourceHuman},
}

// handlings are the columns of the outcomes, in the order of the output.
var handlings = []Handling{HandlingFixed, HandlingRejected, HandlingDeferred, HandlingUnclear, HandlingInvalid, HandlingUnknown}

// unrecorded holds, by source, the outcomes its material never tells. They are
// shown as no-record, not as 0.
var unrecorded = map[Source][]Handling{
	SourceSelf:       handlings,
	SourceLocalCLI:   {HandlingFixed, HandlingInvalid},
	SourceHighReview: {HandlingFixed, HandlingUnclear, HandlingInvalid},
	SourcePRReview:   {HandlingUnclear, HandlingInvalid},
	SourceHuman:      {HandlingUnclear, HandlingInvalid},
}

// recordsRuns reports whether the material of s holds a record of each run.
func recordsRuns(s Source) bool {
	return s != SourceSelf && s != SourcePRReview && s != SourceHuman
}

// of returns the runs, findings, and counts of one row.
func (r prRecords) of(row sourceRow) prRecords {
	var part prRecords
	for _, run := range r.Runs {
		if run.Source == row.source && run.Reviewer == row.reviewer && run.AfterCreation == row.afterCreation {
			part.Runs = append(part.Runs, run)
		}
	}
	for _, f := range r.Findings {
		if f.row() == row {
			part.Findings = append(part.Findings, f)
		}
	}
	for _, c := range r.Counts {
		if c.Source == row.source && !row.afterCreation {
			part.Counts = append(part.Counts, c)
		}
	}
	for _, l := range r.Unreadable {
		if l.Source == row.source && l.AfterCreation == row.afterCreation {
			part.Unreadable = append(part.Unreadable, l)
		}
	}
	return part
}

// withRole returns the runs and findings of one role.
func (r prRecords) withRole(role Role) prRecords {
	return prRecords{
		Runs:     slices.DeleteFunc(slices.Clone(r.Runs), func(run ReviewRun) bool { return run.Role != role }),
		Findings: slices.DeleteFunc(slices.Clone(r.Findings), func(f Finding) bool { return f.Role != role }),
	}
}

func (r prRecords) state() RunState { return runState(r.Runs, r.Findings) }

// runs counts the run records of one state.
func (r prRecords) runs(state RunState) int {
	n := 0
	for _, run := range r.Runs {
		if run.State == state {
			n++
		}
	}
	return n
}

// handled counts the findings by outcome.
func (r prRecords) handled() map[Handling]int {
	n := map[Handling]int{}
	for _, f := range r.Findings {
		n[f.Handling]++
	}
	for _, c := range r.Counts {
		addCounts(n, c.Handling)
	}
	return n
}

// counted returns the number of findings known only from a count.
func (r prRecords) counted() int {
	n := 0
	for _, c := range r.Counts {
		for _, count := range c.Handling {
			n += count
		}
	}
	return n
}

// noLocation counts the findings whose path is unknown, those known only from
// a count included.
func (r prRecords) noLocation() int {
	n := r.counted()
	for _, f := range r.Findings {
		if f.Location.Path == "" {
			n++
		}
	}
	return n
}

// notCounted fills a cell of a PR whose state says that there is no count.
const notCounted = "-"

// handlingCells returns the cells of the outcomes, their total, and the
// findings without a location for the row source of a table.
func (r prRecords) handlingCells(source Source) []string {
	if source == SourceSelf {
		return slices.Repeat([]string{string(RunStateNoRecord)}, len(handlings)+2)
	}
	var cells []string
	total, counts := 0, r.handled()
	for _, h := range handlings {
		total += counts[h]
		if slices.Contains(unrecorded[source], h) {
			cells = append(cells, string(RunStateNoRecord))
		} else {
			cells = append(cells, strconv.Itoa(counts[h]))
		}
	}
	noLocation := strconv.Itoa(r.noLocation())
	if source == SourceRelay { // its record only counts the findings
		noLocation = string(RunStateNoRecord)
	}
	return append(cells, strconv.Itoa(total), noLocation)
}

// unreadableCell returns the number of record lines of the row source that
// could not be read.
func (r prRecords) unreadableCell(source Source) string {
	if !recordsRuns(source) {
		return string(RunStateNoRecord)
	}
	return strconv.Itoa(len(r.Unreadable))
}

const unreadableHeader = "unreadable lines"

func handlingHeader(before ...string) []string {
	for _, h := range handlings {
		before = append(before, string(h))
	}
	return append(before, "total", "no location")
}

// resultFile is a file run writes.
type resultFile struct {
	name    string
	content string
	work    bool // a work list, not a result to commit
}

// renderReport returns every file run writes. The content depends only on its
// arguments.
func renderReport(in inputs, tallies []prTally, judged judgments, leaks leakReport) []resultFile {
	page := func(title string, sections ...string) string {
		return "# " + title + "\n\n" + in.lines() + "\n" + strings.Join(sections, "\n")
	}
	return []resultFile{
		{name: summaryFile, content: page("Review finding tally: summary",
			sourceSection(tallies), roleSection(tallies), severitySection(tallies), kindSection(tallies), lateLightSection(tallies, leaks.rows), earlierSection(tallies),
			populationSection(tallies), comparisonSection(tallies), leakSection(tallies, leaks), otherSection(tallies))},
		{name: perPRFile, content: page("Review finding tally: by PR", prSourceSection(tallies), prOtherSection(tallies))},
		{name: candidatesFile, work: true, content: page("Review finding tally: candidates", candidateSection(tallies), noCandidateSection(tallies))},
		{name: toJudgeFile, work: true, content: page("Review finding tally: pending judgments", pendingCandidateSection(tallies, judged), pendingKindSection(tallies))},
		{name: leakFile, work: true, content: page("Review finding tally: leak candidates", leakCandidateSection(leaks), noLeakCandidateSection(leaks))},
		{name: unreadableFile, work: true, content: page("Review finding tally: unreadable record lines", unreadableSection(tallies))},
	}
}

// merge joins the records of every PR.
func merge(tallies []prTally) prRecords {
	var all prRecords
	for _, t := range tallies {
		all.Runs = append(all.Runs, t.Records.Runs...)
		all.Findings = append(all.Findings, t.Records.Findings...)
		all.Counts = append(all.Counts, t.Records.Counts...)
		all.Unreadable = append(all.Unreadable, t.Records.Unreadable...)
		all.KeptOver += t.Records.KeptOver
		all.RelayOver += t.Records.RelayOver
	}
	return all
}

func sourceSection(tallies []prTally) string {
	all := merge(tallies)
	states := []RunState{RunStateRan, RunStateNoTarget, RunStateNotRun, RunStateNoRecord}
	header := append(handlingHeader("source", "run records"), unreadableHeader)
	for _, state := range states {
		header = append(header, "PRs "+string(state))
	}
	var rows [][]string
	for _, row := range sourceRows {
		part := all.of(row)
		runs := string(RunStateNoRecord)
		if recordsRuns(row.source) {
			runs = strconv.Itoa(part.runs(RunStateRan))
		}
		cells := append([]string{row.label(), runs}, part.handlingCells(row.source)...)
		cells = append(cells, part.unreadableCell(row.source))
		prs := map[RunState]int{}
		for _, t := range tallies {
			if !t.Unexpected {
				prs[t.Records.of(row).state()]++
			}
		}
		for _, state := range states {
			cells = append(cells, strconv.Itoa(prs[state]))
		}
		rows = append(rows, cells)
	}
	return section("Findings by source", table(header, rows),
		"no-record in a cell: the source's material never tells this value. PRs no-record: PRs without material of the source that could be read. unknown: the material does not tell how the finding was handled.",
		"run records counts the runs that left a record line. A relay review that fixed nothing leaves none.",
		"no location counts the findings known only from a high-review count too.",
	)
}

func roleSection(tallies []prTally) string {
	all := merge(tallies)
	var rows [][]string
	for _, row := range sourceRows {
		if row.source != SourceCrossCheck && row.source != SourceMergeGate {
			continue
		}
		for _, role := range []Role{RoleHeavy, RoleLight, RoleUnknown} {
			part := all.of(row).withRole(role)
			rows = append(rows, append([]string{
				row.label(), string(role),
				strconv.Itoa(part.runs(RunStateRan)), strconv.Itoa(part.runs(RunStateNoTarget)), strconv.Itoa(part.runs(RunStateNotRun)),
			}, part.handlingCells(row.source)...))
		}
	}
	return section("Cross-check findings by role",
		table(handlingHeader("source", "role", "run records", "no-target records", "not-run records"), rows))
}

func severitySection(tallies []prTally) string {
	all := merge(tallies)
	severities := []Severity{SeverityCritical, SeverityMajor, SeverityMinor, SeverityUnreadable, SeverityNone}
	var rows [][]string
	for _, row := range sourceRows {
		part := all.of(row)
		counts := severityCounts(part.Findings, part.Counts)
		cells := []string{row.label()}
		for _, severity := range severities {
			if row.source == SourceSelf {
				cells = append(cells, string(RunStateNoRecord))
			} else {
				cells = append(cells, strconv.Itoa(counts[severity]))
			}
		}
		rows = append(rows, cells)
	}
	return section("Severity by source", table([]string{"source", "critical", "major", "minor", "unreadable", "n/a"}, rows),
		"high-review counts the findings of the done records; its kept findings are among them. The severity of a finding whose record line has none is the one of the judgment table.")
}

// countTable returns the number of findings of each source in each of columns,
// as column tells it. Its last column counts the findings known only from a
// count, for which nothing can tell.
func countTable[T ~string](tallies []prTally, columns []T, column func(f Finding) T) string {
	all := merge(tallies)
	header := []string{"source"}
	for _, c := range columns {
		header = append(header, string(c))
	}
	header = append(header, string(KindNotApplicable))
	var rows [][]string
	for _, row := range sourceRows {
		if row.source == SourceSelf {
			rows = append(rows, append([]string{row.label()}, slices.Repeat([]string{string(RunStateNoRecord)}, len(columns)+1)...))
			continue
		}
		part := all.of(row)
		counts := map[T]int{}
		for _, f := range part.Findings {
			counts[column(f)]++
		}
		cells := []string{row.label()}
		for _, c := range columns {
			cells = append(cells, strconv.Itoa(counts[c]))
		}
		rows = append(rows, append(cells, strconv.Itoa(part.counted())))
	}
	return table(header, rows)
}

func kindSection(tallies []prTally) string {
	kinds := []Kind{KindAProvisional, KindAJudged, KindB, KindC, KindPending}
	return section("Findings by kind", countTable(tallies, kinds, func(f Finding) Kind { return f.Kind }),
		"a: a mismatch within the PR's own changes. b: a conflict with a document of another task or a decision record. c: an effect on something outside the changes.",
		"a-provisional is told by the location alone, so b and c are lower bounds. pending: the kind takes a judgment, and the judgment table has none.",
		"n/a counts the findings known only from a count.")
}

// lateRows are the rows of the sources that make findings after the PR was
// created.
var lateRows = []sourceRow{
	{source: SourceCrossCheck, afterCreation: true},
	{source: SourceMergeGate},
	{source: SourceMergeCheck},
	{source: SourcePRReview, reviewer: ReviewerCodeRabbit},
	{source: SourcePRReview, reviewer: ReviewerSourcery},
	{source: SourceHuman},
}

func lateLightSection(tallies []prTally, leaks []leakRow) string {
	late := prRecords{Findings: lateLightFindings(tallies)}
	var rows [][]string
	add := func(label string, findings []Finding) {
		counts := map[Kind]int{}
		for _, f := range findings {
			counts[f.Kind]++
		}
		rows = append(rows, []string{label, strconv.Itoa(counts[KindB]), strconv.Itoa(counts[KindC])})
	}
	for _, row := range lateRows {
		add(row.label(), late.of(row).Findings)
	}
	leaked := map[Kind]int{}
	for _, l := range lateLeaks(tallies, leaks) {
		leaked[Kind(l.Kind)]++
	}
	rows = append(rows, []string{"leak table", strconv.Itoa(leaked[KindB]), strconv.Itoa(leaked[KindC])})
	total := map[Kind]int{KindB: leaked[KindB], KindC: leaked[KindC]}
	for _, f := range late.Findings {
		total[f.Kind]++
	}
	rows = append(rows, []string{"total", strconv.Itoa(total[KindB]), strconv.Itoa(total[KindC])})
	return section("Late findings on light-side PRs", table([]string{"source", string(KindB), string(KindC)}, rows),
		"The findings of kind b or c, major or critical, made after the PR was created, on the plan and implementation PRs merged after the cross-check was split into two roles, compared or not. leak table counts the leaks of the table on such a PR, and may repeat a finding counted in another row. A row of the leak table without a severity is not counted. Apart from such repeats, the counts are lower bounds: the severity of a review thread is known only from the judgment table.")
}

func earlierSection(tallies []prTally) string {
	return section("Findings an earlier review had found", countTable(tallies, earlierStates, func(f Finding) EarlierState { return f.Earlier }),
		"unjudged: no earlier finding is judged the same problem, and a candidate has no judgment. not found earlier includes the findings without a candidate, and so every finding made before the PR was created: those have no order among them.",
		"n/a counts the findings known only from a count.")
}

// findingCells returns the cells that identify a finding.
func findingCells(f Finding) []string {
	return []string{string(f.ID), f.row().label(), f.Location.String()}
}

// eachFinding calls add with every finding and its candidates, in the order of
// the output.
func eachFinding(tallies []prTally, add func(f Finding, candidates []Finding)) {
	for _, t := range tallies {
		findings := t.Records.ordered()
		for _, f := range findings {
			add(f, candidates(f, findings))
		}
	}
}

var candidateHeader = []string{"PR", "finding", "source", "location", "candidate", "candidate source", "candidate location"}

func candidateSection(tallies []prTally) string {
	var rows [][]string
	eachFinding(tallies, func(f Finding, candidates []Finding) {
		for _, c := range candidates {
			rows = append(rows, slices.Concat([]string{strconv.Itoa(f.PR)}, findingCells(f), findingCells(c)))
		}
	})
	return section("Candidates", table(candidateHeader, rows),
		"A candidate is an earlier finding of the same PR on the same lines, or in the same file when one of the two has no line.")
}

func noCandidateSection(tallies []prTally) string {
	var rows [][]string
	eachFinding(tallies, func(f Finding, candidates []Finding) {
		if len(candidates) == 0 {
			rows = append(rows, slices.Concat([]string{strconv.Itoa(f.PR)}, findingCells(f), []string{noCandidateReason(f)}))
		}
	})
	return section("Findings without a candidate", table([]string{"PR", "finding", "source", "location", "reason"}, rows),
		"first-stage: made before the PR was created, so no finding is earlier. no-overlap: no earlier finding is on the same lines. The other reasons tell why the location names no file.")
}

func pendingCandidateSection(tallies []prTally, judged judgments) string {
	var rows [][]string
	eachFinding(tallies, func(f Finding, candidates []Finding) {
		for _, c := range candidates {
			if _, ok := judged.verdicts[f.ID][c.ID]; !ok {
				rows = append(rows, slices.Concat([]string{strconv.Itoa(f.PR)}, findingCells(f), findingCells(c)))
			}
		}
	})
	return section("Candidates without a judgment", table(candidateHeader, rows))
}

func pendingKindSection(tallies []prTally) string {
	var rows [][]string
	for _, t := range tallies {
		for _, f := range t.Records.ordered() {
			if f.Kind == KindPending {
				rows = append(rows, append([]string{strconv.Itoa(f.PR)}, findingCells(f)...))
			}
		}
	}
	return section("Findings without a kind", table([]string{"PR", "finding", "source", "location"}, rows))
}

// The groups and the kinds of the comparison, in the order of the output.
var (
	groups  = []Group{GroupHeavy, GroupLight, GroupUnknownRole, GroupNoRun}
	prKinds = []PRKind{PRKindTaskDocs, PRKindPlan, PRKindImpl, PRKindOther}
)

// eachCell calls f with the PRs of the population of every group and kind.
func eachCell(tallies []prTally, f func(group Group, kind PRKind, prs []prTally)) {
	for _, group := range groups {
		for _, kind := range prKinds {
			f(group, kind, slices.DeleteFunc(slices.Clone(tallies), func(t prTally) bool {
				return !t.Compared || t.Kind != kind || t.Group != group
			}))
		}
	}
}

func populationSection(tallies []prTally) string {
	header := []string{"group", "kind", "PRs"}
	for _, reviewer := range reviewers {
		for _, column := range []string{"requested", "not completed", "not requested", "automatic"} {
			header = append(header, string(reviewer)+" "+column)
		}
	}
	var rows [][]string
	eachCell(tallies, func(group Group, kind PRKind, prs []prTally) {
		cells := []string{string(group), string(kind), strconv.Itoa(len(prs))}
		for _, reviewer := range reviewers {
			requested, notCompleted, automatic := 0, 0, 0
			for _, t := range prs {
				s := t.Signals[reviewer]
				if s.requested() {
					requested++
					if !s.Completed {
						notCompleted++
					}
				}
				if s.Automatic {
					automatic++
				}
			}
			for _, n := range []int{requested, notCompleted, len(prs) - requested, automatic} {
				cells = append(cells, strconv.Itoa(n))
			}
		}
		rows = append(rows, cells)
	})
	return section("PRs by group and kind", table(header, rows),
		"not completed counts the PRs among the requested ones on which no requested review completed. automatic counts the PRs with an automatic review, requested or not.")
}

func comparisonSection(tallies []prTally) string {
	header := append(handlingHeader("group", "kind", "reviewer", "completed PRs"),
		"fixed per PR", "fixed and not found earlier", "fixed and not found earlier per PR", "fixed and unjudged", "automatic findings", "findings of not completed PRs")
	var rows [][]string
	eachCell(tallies, func(group Group, kind PRKind, prs []prTally) {
		for _, reviewer := range reviewers {
			var requested prRecords // of the PRs with a completed requested review
			completed, automatic, notCompleted := 0, 0, 0
			for _, t := range prs {
				done := t.Signals[reviewer].Completed
				if done {
					completed++
				}
				for _, f := range t.Records.of(sourceRow{source: SourcePRReview, reviewer: reviewer}).Findings {
					switch {
					case f.Attribution == AttributionAutomatic:
						automatic++
					case done:
						requested.Findings = append(requested.Findings, f)
					default:
						notCompleted++
					}
				}
			}
			perPR := func(n int) string {
				if completed == 0 {
					return notCounted
				}
				return strconv.FormatFloat(float64(n)/float64(completed), 'f', 2, 64)
			}
			fixed, byState := 0, map[EarlierState]int{}
			for _, f := range requested.Findings {
				if f.Handling == HandlingFixed {
					fixed++
					byState[f.Earlier]++
				}
			}
			added, unjudged := byState[EarlierNotFound], byState[EarlierUnjudged]
			cells := append([]string{string(group), string(kind), string(reviewer), strconv.Itoa(completed)}, requested.handlingCells(SourcePRReview)...)
			rows = append(rows, append(cells, perPR(fixed), strconv.Itoa(added), perPR(added), strconv.Itoa(unjudged), strconv.Itoa(automatic), strconv.Itoa(notCompleted)))
		}
	})
	return section("Requested review findings by group and kind", table(header, rows),
		"The outcomes, the total, and fixed per PR count only the findings of requested reviews on the completed PRs: those on which a requested review completed.",
		"fixed and not found earlier leaves out the findings an earlier review had found and the unjudged ones. Together with fixed and unjudged it is the upper bound of what the reviews added.")
}

// leakReport is what run read and found about leaks.
type leakReport struct {
	rows       []leakRow
	candidates []leakCandidate
	none       []noLeakCandidate
}

func leakSection(tallies []prTally, leaks leakReport) string {
	type cell struct {
		side  LeakSide
		route LeakRoute
	}
	counts := map[cell]map[JudgedKind]int{}
	notLeak := 0
	for _, l := range leaks.rows {
		if l.Status == StatusNotLeak {
			notLeak++
			continue
		}
		key := cell{sideOf(l.LeakedPR, tallies), l.Route}
		if counts[key] == nil {
			counts[key] = map[JudgedKind]int{}
		}
		counts[key][l.Kind]++
	}
	kinds := []JudgedKind{JudgedA, JudgedB, JudgedC}
	var rows [][]string
	for _, side := range leakSides {
		for _, route := range leakRoutes {
			row := []string{string(side), string(route)}
			total := 0
			for _, kind := range kinds {
				n := counts[cell{side, route}][kind]
				total += n
				row = append(row, strconv.Itoa(n))
			}
			rows = append(rows, append(row, strconv.Itoa(total)))
		}
	}
	var candidateRows [][]string
	for _, trace := range traces {
		checked, unchecked := 0, 0
		for _, c := range leaks.candidates {
			switch {
			case c.Trace != trace:
			case confirmed(c, leaks.rows):
				checked++
			default:
				unchecked++
			}
		}
		candidateRows = append(candidateRows, []string{string(trace), strconv.Itoa(checked), strconv.Itoa(unchecked)})
	}
	return section("Leaks", table([]string{"side", "route", string(JudgedA), string(JudgedB), string(JudgedC), "total"}, rows),
		"The side is that of the leaked PR, from the role of its cross-check before it was created. neither: no role, not a task PR, or a PR outside the fetched period.",
	) + "\n" + section("Leak candidates", table([]string{"trace", "checked", "unchecked"}, candidateRows),
		"checked: a row of the leak table names the leaked PR and the PR that found it. unchecked candidates are not counted as leaks. Findings of one PR that point to the same leaked PR give one candidate. A pair of PRs both traces give is counted once for each.",
		"Rows of the leak table judged not a leak: "+strconv.Itoa(notLeak)+".",
	)
}

func leakCandidateSection(leaks leakReport) string {
	var rows [][]string
	for _, c := range leaks.candidates {
		state := "unchecked"
		if confirmed(c, leaks.rows) {
			state = "checked"
		}
		rows = append(rows, []string{strconv.Itoa(c.Leaked), strconv.Itoa(c.Found), string(c.Trace), state})
	}
	return section("Leak candidates", table([]string{"leaked PR", "found by PR", "trace", "state"}, rows),
		"fix-pr: the fix PR removed or rewrote lines the leaked PR last changed. b-finding: the leaked PR changed the document a finding of the finding PR conflicts with last before it.")
}

func noLeakCandidateSection(leaks leakReport) string {
	var rows [][]string
	for _, n := range leaks.none {
		rows = append(rows, []string{strconv.Itoa(n.Found), string(n.Trace), n.Subject, n.Reason})
	}
	return section("Traces without a candidate", table([]string{"found by PR", "trace", "path or finding", "reason"}, rows),
		"new-file, binary, added-only: the change has no earlier lines to read. no-conflict-path: the judgment names no document. no-period-change: no PR of the period changed the document before the finding's PR.")
}

func otherSection(tallies []prTally) string {
	all := merge(tallies)
	unexpectedPRs, outsidePRs, unexpectedThreads, otherCheckRuns := 0, 0, 0, 0
	for _, t := range tallies {
		unexpectedThreads += t.UnexpectedThreads
		for _, reviewer := range reviewers {
			otherCheckRuns += t.Signals[reviewer].OtherCheckRuns
		}
		switch {
		case t.Unexpected:
			unexpectedPRs++
		case !t.Compared:
			outsidePRs++
		}
	}
	return section("Other counts", table([]string{"count", "value"}, [][]string{
		{"PRs in the store", strconv.Itoa(len(tallies))},
		{"unexpected PRs", strconv.Itoa(unexpectedPRs)},
		{"PRs outside the compared ones", strconv.Itoa(outsidePRs)},
		{"unexpected threads", strconv.Itoa(unexpectedThreads)},
		{"unreadable record lines", strconv.Itoa(len(all.Unreadable))},
		{"cross-check records after creation", strconv.Itoa(len(all.of(sourceRow{source: SourceCrossCheck, afterCreation: true}).Runs))},
		{"completed CodeRabbit check runs that are not a completed review", strconv.Itoa(otherCheckRuns)},
		{"high-review severities with more kept than done findings", strconv.Itoa(all.KeptOver)},
		{"relay runs that fixed more than they judged necessary or optional", strconv.Itoa(all.RelayOver)},
	}),
		"The counts after the first three rows are of every expected PR, compared or not. The cross-check records are the readable ones, whether the review ran or not.")
}

func prSourceSection(tallies []prTally) string {
	var rows [][]string
	for _, t := range tallies {
		if t.Unexpected {
			continue
		}
		for _, row := range sourceRows {
			part := t.Records.of(row)
			state := part.state()
			if row.afterCreation && state == RunStateNoRecord && len(part.Unreadable) == 0 {
				continue
			}
			cells := part.handlingCells(row.source)
			if state != RunStateRan {
				cells = slices.Repeat([]string{notCounted}, len(cells))
			}
			cells = append(cells, part.unreadableCell(row.source))
			rows = append(rows, append([]string{strconv.Itoa(t.Number), row.label(), string(state)}, cells...))
		}
	}
	return section("Findings by PR and source", table(append(handlingHeader("PR", "source", "state"), unreadableHeader), rows),
		"The state tells why a row has no counts. A row for the records after creation is there only when the PR has one.")
}

func prOtherSection(tallies []prTally) string {
	var rows [][]string
	for _, t := range tallies {
		kind := "expected"
		if t.Unexpected {
			kind = "unexpected"
		}
		rows = append(rows, []string{
			strconv.Itoa(t.Number), kind, strconv.Itoa(len(t.Records.Unreadable)), strconv.Itoa(t.UnexpectedThreads),
			strconv.Itoa(t.Records.KeptOver), strconv.Itoa(t.Records.RelayOver),
		})
	}
	return section("Other counts by PR",
		table([]string{"PR", "kind", unreadableHeader, "unexpected threads", "kept over done", "relay runs over"}, rows))
}

func unreadableSection(tallies []prTally) string {
	var rows [][]string
	for _, t := range tallies {
		for _, l := range t.Records.Unreadable {
			rows = append(rows, []string{strconv.Itoa(t.Number), l.Commit, strconv.Itoa(l.Line)})
		}
	}
	return section("Unreadable record lines", table([]string{"PR", "commit", "message line"}, rows))
}

func section(title, body string, notes ...string) string {
	text := "## " + title + "\n\n" + body
	for _, note := range notes {
		text += "\n" + note + "\n"
	}
	return text
}

// table returns a Markdown table.
func table(header []string, rows [][]string) string {
	var b strings.Builder
	line := func(cells []string) {
		b.WriteString("|")
		for _, cell := range cells {
			b.WriteString(" " + escapeCell(cell) + " |")
		}
		b.WriteString("\n")
	}
	line(header)
	b.WriteString(strings.Repeat("|---", len(header)) + "|\n")
	for _, row := range rows {
		line(row)
	}
	return b.String()
}

// escapeCell keeps a value inside its table cell: it escapes "|" and shows a
// control character as its code.
func escapeCell(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r == '|':
			b.WriteString(`\|`)
		case unicode.IsControl(r):
			_, _ = fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// writeStep is a step of writing one file.
type writeStep int

// The steps.
const (
	stepTemp   writeStep = iota // writing its temporary file
	stepRename                  // giving it its name
)

// writeResults replaces the files of an earlier run in the directory out and,
// for the work lists, work.
//
// Contract: it changes nothing unless each directory is new, empty, or holds
// only files run writes, and work is outside every work tree. It also stops when
// one directory is inside the other or is the same. When it stops, it leaves no
// empty directory behind that it created: the next run would reject a directory
// that holds one. The files get their names only after all of them are written,
// so an earlier failure leaves the earlier results as they were. A failure among
// the renames can mix the two, and its error says so.
func writeResults(ctx context.Context, git gitClient, before func(writeStep, string) error, out, work string, files []resultFile) error {
	if before == nil {
		before = func(writeStep, string) error { return nil }
	}
	trees, err := listWorktrees(ctx, git)
	if err != nil {
		return err
	}
	// The results are committed, so out may be inside a work tree.
	dirs := []*resultDir{{path: out}, {path: work, trees: trees, work: true}}
	defer func() {
		// The later directory can be inside the earlier one, never around it.
		for _, d := range slices.Backward(dirs) {
			d.close()
		}
	}()
	for _, d := range dirs {
		if err := d.check(files); err != nil {
			return d.named(err)
		}
	}
	for _, d := range dirs {
		if err := d.open(); err != nil {
			return d.named(err)
		}
	}
	if err := checkSeparate(dirs[0].path, dirs[1].path); err != nil {
		return err
	}
	for _, d := range dirs {
		if err := d.writeTemps(files, before); err != nil {
			return d.named(err)
		}
	}
	renamed := false
	for _, d := range dirs {
		for i, f := range d.pending {
			if before(stepRename, f.name) != nil || d.root.Rename(f.temp, f.name) != nil {
				d.pending = d.pending[i:]
				stop := &StopError{Rule: ErrOutWrite, File: d.file(f.name)}
				if renamed {
					stop.Cause = "old and new results are mixed; run again"
				}
				return d.named(stop)
			}
			renamed = true
		}
		d.pending = nil
	}
	return nil
}

// resultDir is a directory run writes files to.
type resultDir struct {
	path    string
	trees   []worktree // the work trees it must be outside
	work    bool
	created bool // open made it
	root    *os.Root
	pending []pendingFile
}

// named adds the flag that gave the directory to a stop, and the directory to
// one that names no file.
func (d *resultDir) named(err error) error {
	if stop, ok := errors.AsType[*StopError](err); ok {
		stop.Flag = "--out"
		if d.work {
			stop.Flag = "--work"
		}
		if stop.File == "" {
			stop.File = d.path
		}
	}
	return err
}

// file returns the path of a file in the directory. It does not use
// filepath.Join, for the reason absolute gives.
func (d *resultDir) file(name string) string {
	return d.path + string(filepath.Separator) + name
}

// checkSeparate stops when one of two directories is the other or inside it,
// however they are spelled.
func checkSeparate(a, b string) error {
	for _, pair := range [][2]string{{a, b}, {b, a}} {
		outer, err := statWorktrees(pair[:1])
		if err != nil || checkOutside(pair[1], outer) != nil {
			return &StopError{Rule: ErrOutWrite, Cause: "--out and --work must be separate directories", File: b}
		}
	}
	return nil
}

// pendingFile is a written file that does not have its name yet.
type pendingFile struct{ name, temp string }

// check stops unless the directory is outside trees and holds nothing but the
// files run writes to it and its temporary files. It changes nothing.
func (d *resultDir) check(files []resultFile) error {
	var err error
	if d.path, err = absolute(d.path); err != nil {
		return err
	}
	if err := checkNewOutside(d.path, d.trees); err != nil {
		return err
	}
	entries, err := os.ReadDir(d.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &StopError{Rule: ErrOutNotEmpty, Cause: "not a readable directory", File: d.path}
	}
	for _, e := range entries {
		known := strings.HasPrefix(e.Name(), tempPrefix) || slices.ContainsFunc(files, func(f resultFile) bool {
			return f.work == d.work && f.name == e.Name()
		})
		if !known || !e.Type().IsRegular() {
			return &StopError{Rule: ErrOutNotEmpty, Cause: "holds something run did not write", File: d.path}
		}
	}
	return nil
}

// open creates the directory when it does not exist, and removes the temporary
// files an earlier run left.
func (d *resultDir) open() error {
	stop := &StopError{Rule: ErrOutWrite, File: d.path}
	var err error
	if d.created, err = createDir(d.path, d.trees); err != nil {
		return err
	}
	if d.root, err = os.OpenRoot(d.path); err != nil {
		return stop
	}
	entries, err := os.ReadDir(d.path)
	if err != nil {
		return stop
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempPrefix) && d.root.Remove(e.Name()) != nil {
			return stop
		}
	}
	return nil
}

func (d *resultDir) writeTemps(files []resultFile, before func(writeStep, string) error) error {
	for _, f := range files {
		if f.work != d.work {
			continue
		}
		if before(stepTemp, f.name) != nil {
			return &StopError{Rule: ErrOutWrite, File: d.file(f.name)}
		}
		temp, err := writeTemp(d.root, []byte(f.content))
		if err != nil {
			return &StopError{Rule: ErrOutWrite, File: d.file(f.name)}
		}
		d.pending = append(d.pending, pendingFile{name: f.name, temp: temp})
	}
	return nil
}

// close removes the temporary files that got no name, and the directory if open
// created it and it is empty.
func (d *resultDir) close() {
	if d.root != nil {
		for _, f := range d.pending {
			_ = d.root.Remove(f.temp)
		}
		_ = d.root.Close()
	}
	if d.created {
		_ = os.Remove(d.path) // fails when it holds a file
	}
}
