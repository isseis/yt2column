package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/harnessmapping"
	"github.com/isseis/yt2column/internal/modelpattern"
)

// Source is what found a finding.
type Source string

// The sources, in the order the output lists them.
const (
	SourceSelf       Source = "self-review" // never recorded
	SourceLocalCLI   Source = "local-cli"
	SourceCrossCheck Source = "cross-check" // before the PR, and "after creation" records
	SourceMergeGate  Source = "merge-gate"
	SourceMergeCheck Source = "merge-check"
	SourceHighReview Source = "high-review"
	SourceRelay      Source = "relay"
	SourcePRReview   Source = "pr-review" // CodeRabbit and Sourcery AI threads
	SourceHuman      Source = "human"
)

// Handling is the outcome of handling a finding.
type Handling string

// The outcomes. HandlingUnknown is a finding whose material does not tell.
const (
	HandlingFixed    Handling = "fixed"
	HandlingRejected Handling = "rejected"
	HandlingDeferred Handling = "deferred"
	HandlingUnclear  Handling = "unclear"
	HandlingInvalid  Handling = "invalid" // not triaged
	HandlingUnknown  Handling = "unknown"
)

// RunState is what a PR shows for one source. A ReviewRun has one too, never
// RunStateNoRecord.
type RunState string

// The states.
const (
	RunStateNoRecord RunState = "no-record" // no material at all
	RunStateNotRun   RunState = "not-run"   // not-run records only, none with no-target
	RunStateNoTarget RunState = "no-target" // a no-target record, and no run record or finding
	RunStateRan      RunState = "ran"       // a run record or a finding
)

// Role is the cross-check role of a record.
type Role string

// The roles.
const (
	RoleHeavy   Role = "heavy"
	RoleLight   Role = "light"
	RoleUnknown Role = "unknown"
	RoleNone    Role = "" // not a cross-check record or finding
)

// Location is a finding's place: a path and an optional line range.
type Location struct {
	Path      string // "" when the path is unknown
	StartLine int    // 0 when the location has no line
	EndLine   int
	Reason    string // why Path is empty: one of the reason constants
}

// Reasons of a location without a path.
const (
	reasonNoPath     = "no-path"
	reasonNotInRange = "not-in-range"
	reasonUnreadable = "unreadable"
)

// ReviewRun is one record that a source ran, or did not run, on a PR.
//
// A PR has at most one ReviewRun of each automated reviewer, because the marks
// of a completed review do not tell how often the reviewer ran.
type ReviewRun struct {
	Source        Source
	Reviewer      Reviewer
	Role          Role
	AfterCreation bool // a cross-check record made after the PR was created
	State         RunState
}

// Finding is one finding: a record line or a review thread.
type Finding struct {
	PR            int
	ID            FindingID
	Stage         Stage
	At            time.Time // of the record's commit, or of the thread's creation
	Source        Source
	Reviewer      Reviewer
	Attribution   Attribution
	Role          Role
	AfterCreation bool // of a cross-check record made after the PR was created
	Location      Location
	Criterion     string // of a cross-check or merge check line
	Handling      Handling
	Severity      Severity // of the record line, or else of the judgment table
	Kind          Kind
	Earlier       EarlierState // set by judgeFindings
}

// CountRecord holds findings that a source only counted.
type CountRecord struct {
	Source   Source
	Handling map[Handling]int
	Severity map[Severity]int
}

// recordLine is the place of a line of a commit message.
type recordLine struct {
	Commit        string // the first 12 characters of the commit ID
	Line          int    // from 1
	Source        Source // told by the line's prefix and the rest of its commit
	AfterCreation bool   // of a cross-check line: after the PR was created
}

// prRecords is what the record lines of a PR's commits say.
type prRecords struct {
	Runs       []ReviewRun
	Findings   []Finding
	Counts     []CountRecord
	Unreadable []recordLine
	// KeptOver is the number of severities with more kept findings than the
	// done records count.
	KeptOver int
	// RelayOver is the number of relay runs that fixed more findings than they
	// judged necessary or optional.
	RelayOver int
}

// record is what one record line says. The zero value is a line to skip.
type record struct {
	run       *ReviewRun
	model     string // of run; "" when the record names none
	finding   *Finding
	mergeGate bool             // the merge-gate mark
	done      map[Severity]int // the counts of a high-model review
	relay     *relayCounts
}

// linePrefix gives the forms of the lines that start with one of prefixes, and
// the source they are material of. The merge gate's lines are cross-check lines
// here: only the rest of the commit tells them apart.
type linePrefix struct {
	prefixes []string
	source   Source
	forms    []lineForm
}

// lineForm is one form of the text after a prefix and a space. read gets the
// submatches; a nil read skips the line, and a false result means the line is
// not of the form after all.
type lineForm struct {
	pattern *regexp.Regexp
	read    func(m []string) (record, bool)
}

// formParts are the parts of a form, written as <name> in recordForms. Every
// value set is the one of the document that defines the record line.
var formParts = strings.NewReplacer(
	"<range>", `[0-9a-f]{12}\.\.[0-9a-f]{12}`,
	"<merge>", `[0-9a-f]{40}`,
	"<model>", `([!-'*+\--:<-~]+)`,
	"<handled>", `fixed [0-9]+, rejected [0-9]+, deferred [0-9]+, unclear [0-9]+, invalid [0-9]+`,
	"<cost>", `[0-9]+s, tokens (?:unknown|[0-9]+)`,
	"<n>", `([0-9]{1,9})`,
	"<location>", `(.+?)`,
	"<severity>", `(critical|major|minor|unreadable)`,
	"<handling>", `(fixed|rejected|deferred|unclear|invalid)`,
	"<notes>", `(?: \(.+\))?(?:: .+)?`,
	"<compared>", `(?:none|different|incomparable|same)`,
)

func form(pattern string, read func(m []string) (record, bool)) lineForm {
	return lineForm{pattern: regexp.MustCompile(`^(?:` + formParts.Replace(pattern) + `)$`), read: read}
}

// recordForms holds every prefix of a record line and every form after it. A
// line with a prefix of the table and none of its forms cannot be read. A new
// record line is added here, with the source it is material of.
var recordForms = []linePrefix{
	{[]string{"Cross-check review:", "Fable review:"}, SourceCrossCheck, []lineForm{
		form(`run <range> \(model <model>; <handled>; <cost>\)`, readRun(SourceCrossCheck, RunStateRan)),
		form(`not run <range> \(no-target(?:; model <model>; <cost>|; <cost>)?\)`, readRun(SourceCrossCheck, RunStateNoTarget)),
		form(`not run <range> \((?:unavailable|timeout|wrong-model|not-fable|unreadable|agent-cannot-call)(?:; <cost>)?\)`, readRun(SourceCrossCheck, RunStateNotRun)),
		form(`merge-gate`, func([]string) (record, bool) { return record{mergeGate: true}, true }),
		form(`checkpoint|handoff`, nil),
	}},
	{[]string{"Cross-check finding:", "Fable finding:"}, SourceCrossCheck, []lineForm{
		form(`<location> criterion=(trust-boundary|prior-docs|external-claim|undecided-choice|exclusion-error|resolution|main-reference|unreadable)`+
			` kind=(?:command|agent-config|task-doc|adr|go-test|go|extension-test|extension|script|doc|other|unreadable)`+
			` severity=<severity> local=(?:same|n/a|none) handling=<handling><notes>`, readFinding(SourceCrossCheck)),
	}},
	{[]string{"Cross-check scope:", "Fable scope:"}, SourceCrossCheck, []lineForm{form(`(?:in|out) .+`, nil)}},
	{[]string{"Cross-check fixes:", "Merge gate fixes:"}, SourceCrossCheck, []lineForm{form(`<range>`, nil)}},
	{[]string{"Merge check:"}, SourceMergeCheck, []lineForm{
		form(`run <merge> \(model <model>; <handled>; <cost>\)`, readRun(SourceMergeCheck, RunStateRan)),
		form(`not run <merge> \((?:unavailable|timeout|wrong-model|not-opus|unreadable|agent-cannot-call)(?:; <cost>)?\)`, readRun(SourceMergeCheck, RunStateNotRun)),
	}},
	{[]string{"Merge check finding:"}, SourceMergeCheck, []lineForm{
		form(`<location> criterion=(resolution|main-reference|exclusion-error|unreadable)`+
			` severity=<severity> handling=<handling><notes>`, readFinding(SourceMergeCheck)),
	}},
	{[]string{"Merge check scope:"}, SourceMergeCheck, []lineForm{form(`.+`, nil)}},
	{[]string{"High review:", "Opus review:"}, SourceHighReview, []lineForm{
		form(`done <range> \(critical <n>, major <n>, minor <n>\)`, readDone),
		form(`kept <location> \((critical|major); (rejected by human|decision change declined)\)(?: .+)?`, readKept),
	}},
	{[]string{"Relay review:"}, SourceRelay, []lineForm{
		form(`run <range> \(prompt relay-[0-9a-f]{16}; kind (?:code|docs|instructions)(?:\+(?:code|docs|instructions))*`+
			`; reviewer (?:Anthropic|Gemini|DeepSeek|OpenAI|Other); author <compared>; cross-check <compared>`+
			`; necessary <n>, optional <n>, rejected <n>, unverified <n>, malformed <n>; fixed (F[1-9][0-9]*(?:,F[1-9][0-9]*)*)\)`, readRelay),
	}},
	{[]string{"CodeRabbit local review:"}, SourceLocalCLI, []lineForm{
		form(`not run`, readRun(SourceLocalCLI, RunStateNotRun)),
		form(`(.*[^\s].*)`, readLocalFinding),
	}},
	{[]string{"Local CLI reviewed:"}, SourceLocalCLI, []lineForm{form(`<range> \(coderabbit\)`, readRun(SourceLocalCLI, RunStateRan))}},
	{[]string{"Local CLI review:"}, SourceLocalCLI, []lineForm{
		form(`not run <range> \(.*\)`, readRun(SourceLocalCLI, RunStateNotRun)),
		form(`attempt started`, nil),
	}},
}

// parseRecordLine reads a line of a commit message. isRecord reports whether it
// starts with a prefix of recordForms, whose source is source, and ok whether
// it could be read.
func parseRecordLine(line string) (r record, source Source, isRecord, ok bool) {
	for _, p := range recordForms {
		for _, prefix := range p.prefixes {
			rest, found := strings.CutPrefix(line, prefix)
			if !found {
				continue
			}
			rest, found = strings.CutPrefix(rest, " ")
			if !found || strings.ContainsAny(line, "\r\x00") {
				return record{}, p.source, true, false
			}
			for _, f := range p.forms {
				m := f.pattern.FindStringSubmatch(rest)
				if m == nil {
					continue
				}
				if f.read == nil {
					return record{}, p.source, true, true
				}
				r, ok = f.read(m)
				return r, p.source, true, ok
			}
			return record{}, p.source, true, false
		}
	}
	return record{}, "", false, false
}

// readRun reads a run or not-run record whose only submatch, if any, is the
// model ID.
func readRun(source Source, state RunState) func([]string) (record, bool) {
	return func(m []string) (record, bool) {
		r := record{run: &ReviewRun{Source: source, State: state}}
		if len(m) > 1 {
			r.model = m[1]
		}
		return r, true
	}
}

// readFinding reads a finding line: its location, criterion, severity, and
// handling.
func readFinding(source Source) func([]string) (record, bool) {
	return func(m []string) (record, bool) {
		location, ok := parseLocation(m[1])
		return record{finding: &Finding{Source: source, Location: location, Criterion: m[2], Severity: Severity(m[3]), Handling: Handling(m[4])}}, ok
	}
}

func readDone(m []string) (record, bool) {
	return record{
		run:  &ReviewRun{Source: SourceHighReview, State: RunStateRan},
		done: map[Severity]int{SeverityCritical: number(m[1]), SeverityMajor: number(m[2]), SeverityMinor: number(m[3])},
	}, true
}

// keptHandling maps the reason of a kept line to its handling.
var keptHandling = map[string]Handling{
	"rejected by human":        HandlingRejected,
	"decision change declined": HandlingDeferred,
}

// readKept reads a kept line, whose location is a path and one line.
func readKept(m []string) (record, bool) {
	location, ok := parseLocation(m[1])
	ok = ok && location.StartLine > 0 && location.StartLine == location.EndLine
	return record{finding: &Finding{
		Source: SourceHighReview, Location: location, Severity: Severity(m[2]), Handling: keptHandling[m[3]],
	}}, ok
}

// relayCounts are the counts of a relay review's record line.
type relayCounts struct {
	necessary, optional, rejected, unverified, malformed, fixed int
}

func readRelay(m []string) (record, bool) {
	return record{
		run: &ReviewRun{Source: SourceRelay, State: RunStateRan},
		relay: &relayCounts{
			necessary: number(m[1]), optional: number(m[2]), rejected: number(m[3]), unverified: number(m[4]),
			malformed: number(m[5]), fixed: strings.Count(m[6], ",") + 1,
		},
	}, true
}

// localHandlingWord finds the words of a local CLI review line that name a
// handling.
var localHandlingWord = regexp.MustCompile(`\b(?:rejected|deferred|unclear)\b`)

// localLocationWord finds the word of a local CLI review line that can be its
// location: the first one, or the one after a handling word that comes first.
// Parentheses and punctuation around it are not part of it.
var localLocationWord = regexp.MustCompile(`^\s*(?:(?:rejected|deferred|unclear)[:,]?\s+)?[(),:;]*([^\s]*?)[(),:;]*(?:\s|$)`)

// readLocalFinding reads a "CodeRabbit local review:" line, which has no fixed
// form. It tells the handling only when the line names exactly one. The
// location is a candidate until readRecords checks its path.
func readLocalFinding(m []string) (record, bool) {
	f := &Finding{Source: SourceLocalCLI, Handling: HandlingUnknown, Location: Location{Reason: reasonUnreadable}}
	words := localHandlingWord.FindAllString(m[1], -1)
	slices.Sort(words)
	if words = slices.Compact(words); len(words) == 1 {
		f.Handling = Handling(words[0])
	}
	if word := localLocationWord.FindStringSubmatch(m[1]); word != nil {
		if location, ok := parseLocation(word[1]); ok && location.StartLine > 0 {
			f.Location = location
		}
	}
	return record{finding: f}, true
}

// number converts digits that a form limits to nine.
func number(digits string) int {
	n, _ := strconv.Atoi(digits)
	return n
}

// locationPattern is a path with a line, a range of lines, a heading, or
// nothing after it.
var locationPattern = regexp.MustCompile(`^([^\s:#(][^\s:#]*)(?::([1-9][0-9]{0,8})(?:-([1-9][0-9]{0,8}))?|#.+)?$`)

// parseLocation reads the location of a record line. One line is a range that
// starts and ends there.
func parseLocation(text string) (Location, bool) {
	switch text {
	case "(not in range)":
		return Location{Reason: reasonNotInRange}, true
	case "(unreadable)":
		return Location{Reason: reasonUnreadable}, true
	}
	m := locationPattern.FindStringSubmatch(text)
	if m == nil {
		return Location{}, false
	}
	l := Location{Path: m[1], StartLine: number(m[2]), EndLine: number(m[3])}
	if m[3] == "" {
		l.EndLine = l.StartLine
	}
	return l, l.StartLine <= l.EndLine
}

// roleReader tells the cross-check role of a model ID.
type roleReader struct {
	heavy, light []modelpattern.Pattern
}

// newRoleReader reads the "Harness model mapping" table of _context.md. It uses
// the cross-check rows of every harness that can launch the role.
func newRoleReader(contextDoc []byte) (roleReader, error) {
	table, err := harnessmapping.Parse(contextDoc)
	if err != nil {
		return roleReader{}, &StopError{Rule: ErrMapping}
	}
	var r roleReader
	for _, row := range table.Rows() {
		if row.Launch == harnessmapping.LaunchNone {
			continue
		}
		switch row.Role {
		case harnessmapping.RoleCrossCheck:
			r.heavy = append(r.heavy, modelpattern.New(row.Pattern))
		case harnessmapping.RoleCrossCheckLight:
			r.light = append(r.light, modelpattern.New(row.Pattern))
		}
	}
	return r, nil
}

// role returns the role of model, which is "" for a record without one. It
// stops when the table gives the model both roles.
func (r roleReader) role(model string) (Role, error) {
	heavy, light := modelpattern.MatchesAny(model, r.heavy), modelpattern.MatchesAny(model, r.light)
	switch {
	case heavy && light:
		return RoleUnknown, &StopError{Rule: ErrMapping}
	case heavy:
		return RoleHeavy, nil
	case light:
		return RoleLight, nil
	default:
		return RoleUnknown, nil
	}
}

// commitIDLen is the length a commit ID is cut to in the output.
const commitIDLen = 12

// readRecords reads the record lines of the commits of an expected PR.
func readRecords(roles roleReader, pr prItem, m prMaterial) (prRecords, error) {
	changed := changedPaths(m.Files)
	var all prRecords
	done, reviewed := map[Severity]int{}, false
	for _, c := range m.Commits {
		records, unreadable := readMessage(pr.Number, c)
		late := c.CommittedAt.After(pr.CreatedAt)
		source, afterCreation := crossCheckSource(records, late)
		for _, l := range unreadable {
			if l.Source == SourceCrossCheck {
				l.Source, l.AfterCreation = source, afterCreation
			}
			all.Unreadable = append(all.Unreadable, l)
		}
		runs, findings, err := attribute(roles, records, source, afterCreation)
		if err != nil {
			return prRecords{}, &StopError{Rule: ErrMapping, PR: pr.Number}
		}
		all.Runs = append(all.Runs, runs...)
		for _, f := range findings {
			if _, ok := changed[f.Location.Path]; f.Source == SourceLocalCLI && !ok {
				f.Location = Location{Reason: reasonUnreadable}
			}
			f.Stage = recordStage(f.Source, late)
			all.Findings = append(all.Findings, f)
		}
		for _, r := range records {
			if r.done != nil {
				reviewed = true
				addCounts(done, r.done)
			}
			if r.relay != nil {
				count, over := r.relay.count()
				all.Counts = append(all.Counts, count)
				if over {
					all.RelayOver++
				}
			}
		}
	}
	if reviewed || slices.ContainsFunc(all.Findings, func(f Finding) bool { return f.Source == SourceHighReview }) {
		var count CountRecord
		count, all.KeptOver = highReviewCount(done, all.Findings)
		all.Counts = append(all.Counts, count)
	}
	return all, nil
}

// firstLine returns the text before the first LF, less one CR at its end.
func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return strings.TrimSuffix(line, "\r")
}

// readMessage reads the record lines of the message of a commit of PR number.
func readMessage(number int, c commitItem) (records []record, unreadable []recordLine) {
	line := 0
	for text := range strings.SplitSeq(c.Message, "\n") {
		line++
		r, source, isRecord, ok := parseRecordLine(text)
		switch {
		case ok:
			if r.finding != nil {
				r.finding.PR, r.finding.ID, r.finding.At = number, recordFindingID(number, c.OID, line), c.CommittedAt
			}
			records = append(records, r)
		case isRecord:
			unreadable = append(unreadable, recordLine{Commit: c.OID[:commitIDLen], Line: line, Source: source})
		}
	}
	return records, unreadable
}

// crossCheckSource returns the source of the cross-check lines of one commit and
// whether they count as made after the PR was created. The merge-gate mark
// anywhere in the commit makes them the merge gate's.
func crossCheckSource(records []record, afterCreation bool) (Source, bool) {
	if slices.ContainsFunc(records, func(r record) bool { return r.mergeGate }) {
		return SourceMergeGate, false
	}
	return SourceCrossCheck, afterCreation
}

// attribute returns the runs and the findings of one commit's records, with
// source, afterCreation, and the role set on the cross-check ones.
//
// Contract: a finding gets the role of the cross-check records of its commit
// that tell one, and RoleUnknown when they disagree or there is none.
func attribute(roles roleReader, records []record, source Source, afterCreation bool) ([]ReviewRun, []Finding, error) {
	var runs []ReviewRun
	var found []Role
	for _, r := range records {
		if r.run == nil {
			continue
		}
		run := *r.run
		if run.Source == SourceCrossCheck {
			run.Source, run.AfterCreation = source, afterCreation
			var err error
			if run.Role, err = roles.role(r.model); err != nil {
				return nil, nil, err
			}
			if run.State != RunStateNotRun && !slices.Contains(found, run.Role) {
				found = append(found, run.Role)
			}
		}
		runs = append(runs, run)
	}
	role := RoleUnknown
	if len(found) == 1 {
		role = found[0]
	}
	var findings []Finding
	for _, r := range records {
		if r.finding == nil {
			continue
		}
		f := *r.finding
		if f.Source == SourceCrossCheck {
			f.Source, f.AfterCreation, f.Role = source, afterCreation, role
		}
		findings = append(findings, f)
	}
	return runs, findings, nil
}

// count maps the counts of a relay review to handlings. A run that fixed more
// findings than it judged necessary or optional does not tell which handling
// its well-formed findings have; over reports it.
func (c relayCounts) count() (count CountRecord, over bool) {
	handling := map[Handling]int{HandlingInvalid: c.malformed}
	deferred := c.necessary + c.optional - c.fixed
	if deferred < 0 {
		handling[HandlingUnknown] = c.necessary + c.optional + c.rejected + c.unverified
	} else {
		handling[HandlingFixed] = c.fixed
		handling[HandlingRejected] = c.rejected
		handling[HandlingUnclear] = c.unverified
		handling[HandlingDeferred] = deferred
	}
	return CountRecord{Source: SourceRelay, Handling: handling}, deferred < 0
}

// highReviewCount returns the count of a PR's high-model reviews from the sum of
// its done records and its kept findings among findings. The findings left
// after the kept ones have an unknown handling: they need not all have been
// fixed. over is the number of severities with more kept findings than done
// ones, which count as none left.
func highReviewCount(done map[Severity]int, findings []Finding) (count CountRecord, over int) {
	left := map[Severity]int{}
	addCounts(left, done)
	for _, f := range findings {
		if f.Source == SourceHighReview {
			left[f.Severity]--
		}
	}
	unknown := 0
	for _, n := range left {
		if n < 0 {
			over++
		}
		unknown += max(n, 0)
	}
	return CountRecord{Source: SourceHighReview, Handling: map[Handling]int{HandlingUnknown: unknown}, Severity: done}, over
}

// addCounts adds from to to.
func addCounts[K comparable](to, from map[K]int) {
	for k, n := range from {
		to[k] += n
	}
}

// runState returns what one PR shows for one source, given the records and
// findings of that source.
func runState(runs []ReviewRun, findings []Finding) RunState {
	if len(findings) > 0 {
		return RunStateRan
	}
	for _, state := range []RunState{RunStateRan, RunStateNoTarget, RunStateNotRun} {
		if slices.ContainsFunc(runs, func(r ReviewRun) bool { return r.State == state }) {
			return state
		}
	}
	return RunStateNoRecord
}
