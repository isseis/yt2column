//go:build test

package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	testRange = "0123456789ab..cdef01234567"
	testRun   = "Cross-check review: run " + testRange + " (model claude-opus-5-5; fixed 1, rejected 0, deferred 0, unclear 0, invalid 0; 12s, tokens 500)"
)

// testRoles reads the roles from the copy of the table in testdata.
func testRoles(t *testing.T) roleReader {
	t.Helper()
	doc, err := os.ReadFile(filepath.Join("testdata", "context.md"))
	if err != nil {
		t.Fatal(err)
	}
	roles, err := newRoleReader(doc)
	if err != nil {
		t.Fatal(err)
	}
	return roles
}

// readMessages reads the records of a PR created on day 10 whose commits, one
// a day from day 9, have the messages. The PR changed a/b.go.
func readMessages(t *testing.T, messages ...string) prRecords {
	t.Helper()
	m := prMaterial{Files: []changedFile{{Path: "a/b.go"}}}
	for i, message := range messages {
		m.Commits = append(m.Commits, commitItem{OID: testOID, CommittedAt: at(9+i, 0), Message: message})
	}
	records, err := readRecords(testRoles(t), prItem{Number: 1, CreatedAt: at(10, 0)}, m)
	if err != nil {
		t.Fatal(err)
	}
	return records
}

// read returns the findings without what tells them apart from each other,
// which TestFindingID and TestCandidates check.
func read(findings []Finding) []Finding {
	findings = slices.Clone(findings)
	for i := range findings {
		f := &findings[i]
		f.PR, f.ID, f.Stage, f.At = 0, "", 0, time.Time{}
	}
	return findings
}

func TestRecordForms(t *testing.T) {
	type want struct {
		run        *ReviewRun
		finding    *Finding
		counted    bool
		noRecord   bool
		unreadable bool
	}
	run := func(source Source, state RunState, role Role) want {
		return want{run: &ReviewRun{Source: source, State: state, Role: role}}
	}
	finding := func(f Finding) want { return want{finding: &f} }
	const merge = "0123456789abcdef0123456789abcdef01234567"
	ab := Location{Path: "a/b.go", StartLine: 3, EndLine: 5}
	// An empty want is a line that is read and says nothing the tally counts.
	for line, tc := range map[string]want{
		testRun: run(SourceCrossCheck, RunStateRan, RoleLight),
		"Fable review: run " + testRange + " (model claude-fable-5-1; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 12s, tokens unknown)": run(SourceCrossCheck, RunStateRan, RoleHeavy),
		"Cross-check review: not run " + testRange + " (no-target; model claude-opus-5-5; 12s, tokens 500)":                                        run(SourceCrossCheck, RunStateNoTarget, RoleLight),
		"Cross-check review: not run " + testRange + " (no-target)":                                                                                run(SourceCrossCheck, RunStateNoTarget, RoleUnknown),
		"Cross-check review: not run " + testRange + " (timeout; 1800s, tokens unknown)":                                                           run(SourceCrossCheck, RunStateNotRun, RoleUnknown),
		"Cross-check review: not run " + testRange + " (agent-cannot-call)":                                                                        run(SourceCrossCheck, RunStateNotRun, RoleUnknown),
		"Fable review: not run " + testRange + " (not-fable; 5s, tokens 10)":                                                                       run(SourceCrossCheck, RunStateNotRun, RoleUnknown),
		"Cross-check review: checkpoint":                          {},
		"Fable review: checkpoint":                                {},
		"Cross-check review: handoff":                             {},
		"Cross-check review: merge-gate":                          {},
		"Cross-check scope: in a/b.go:3-5 (trust-boundary)":       {},
		"Cross-check scope: out a/b.go (unchanged)":               {},
		"Fable scope: in docs/a.md section 1 (prior-docs)":        {},
		"Cross-check fixes: " + testRange:                         {},
		"Merge gate fixes: " + testRange:                          {},
		"Merge check scope: a/b.go:3-5 (resolution)":              {},
		"Local CLI review: attempt started":                       {},
		"Implementation model: " + testRange + " claude-opus-5-5": {noRecord: true},
		"  Cross-check review: checkpoint":                        {noRecord: true},
		"See the Cross-check review: checkpoint line":             {noRecord: true},
		"Cross-check finding: a/b.go:3-5 criterion=prior-docs kind=go severity=major local=none handling=fixed":                          finding(Finding{Source: SourceCrossCheck, Role: RoleUnknown, Location: ab, Severity: SeverityMajor, Criterion: "prior-docs", Handling: HandlingFixed}),
		"Fable finding: a/b.go:3-5 criterion=exclusion-error kind=go severity=minor local=n/a handling=rejected (no reason): text = b":   finding(Finding{Source: SourceCrossCheck, Role: RoleUnknown, Location: ab, Severity: SeverityMinor, Criterion: "exclusion-error", Handling: HandlingRejected}),
		"Merge check: run " + merge + " (model claude-opus-5-5; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 12s, tokens 500)": run(SourceMergeCheck, RunStateRan, RoleNone),
		"Merge check: not run " + merge + " (not-opus)":                                                 run(SourceMergeCheck, RunStateNotRun, RoleNone),
		"Merge check finding: a/b.go:3-5 criterion=resolution severity=critical handling=unclear: text": finding(Finding{Source: SourceMergeCheck, Location: ab, Severity: SeverityCritical, Criterion: "resolution", Handling: HandlingUnclear}),
		"High review: done " + testRange + " (critical 0, major 2, minor 5)":                            {run: &ReviewRun{Source: SourceHighReview, State: RunStateRan}, counted: true},
		"Opus review: done " + testRange + " (critical 0, major 2, minor 5)":                            {run: &ReviewRun{Source: SourceHighReview, State: RunStateRan}, counted: true},
		"High review: kept a/b.go:42 (major; rejected by human) the retry count is bounded": {
			finding: &Finding{Source: SourceHighReview, Location: Location{Path: "a/b.go", StartLine: 42, EndLine: 42}, Severity: SeverityMajor, Handling: HandlingRejected}, counted: true,
		},
		"Relay review: run " + testRange + " (prompt relay-0123456789abcdef; kind code+docs; reviewer Gemini; author different; cross-check none; necessary 1, optional 1, rejected 0, unverified 0, malformed 0; fixed F1,F3)": {
			run: &ReviewRun{Source: SourceRelay, State: RunStateRan}, counted: true,
		},
		"CodeRabbit local review: not run":                                                               run(SourceLocalCLI, RunStateNotRun, RoleNone),
		"CodeRabbit local review: not run again, rejected":                                               finding(Finding{Source: SourceLocalCLI, Location: Location{Reason: reasonUnreadable}, Handling: HandlingRejected}),
		"Local CLI reviewed: " + testRange + " (coderabbit)":                                             run(SourceLocalCLI, RunStateRan, RoleNone),
		"Local CLI review: not run " + testRange + " (coderabbit: rate_limit)":                           run(SourceLocalCLI, RunStateNotRun, RoleNone),
		"Local CLI review: not run " + testRange + " (after the second attempt, reviewed by coderabbit)": run(SourceLocalCLI, RunStateNotRun, RoleNone),

		"Merge check: not run " + merge + " (timeout; 1800s, tokens unknown)":                                       run(SourceMergeCheck, RunStateNotRun, RoleNone),
		"Cross-check finding: a/b.go:3-5 criterion=main-reference kind=go severity=major local=none handling=fixed": finding(Finding{Source: SourceCrossCheck, Role: RoleUnknown, Location: ab, Severity: SeverityMajor, Criterion: "main-reference", Handling: HandlingFixed}),
		"High review: kept a/b.go:42-43 (major; rejected by human)":                                                 {unreadable: true},
		testRun + "\r":                                                                                          {unreadable: true},
		"CodeRabbit local review: rejected\r":                                                                   {unreadable: true},
		"CodeRabbit local review: rejected\x00":                                                                 {unreadable: true},
		"CodeRabbit local review: ":                                                                             {unreadable: true},
		"Cross-check review:checkpoint":                                                                         {unreadable: true},
		strings.Replace(testRun, "0123456789ab", "0123456789a", 1):                                              {unreadable: true},
		strings.Replace(testRun, "claude-opus-5-5", "claude opus", 1):                                           {unreadable: true},
		strings.Replace(testRun, "claude-opus-5-5", "claude,opus", 1):                                           {unreadable: true},
		"Cross-check review: not run " + testRange + " (not-opus)":                                              {unreadable: true},
		"Cross-check review: not run " + testRange + " (timeout; model claude-opus-5-5; 12s, tokens 500)":       {unreadable: true},
		"Cross-check finding: a/b.go criterion=other kind=go severity=major local=none handling=fixed":          {unreadable: true},
		"Cross-check finding: a/b.go:5-3 criterion=prior-docs kind=go severity=major local=none handling=fixed": {unreadable: true},
		"Merge check finding: a/b.go:5-3 criterion=resolution severity=major handling=fixed":                    {unreadable: true},
		"Merge check: not run " + merge + " (no-target)":                                                        {unreadable: true},
		"High review: kept a/b.go:42 (minor; rejected by human)":                                                {unreadable: true},
		"High review: kept a/b.go (major; rejected by human)":                                                   {unreadable: true},
		"Local CLI review: not run":                                                                             {unreadable: true},
	} {
		r := readMessages(t, "subject\n\n"+line)
		_, source, isRecord, ok := parseRecordLine(line)
		if isRecord == tc.noRecord || ok != (!tc.noRecord && !tc.unreadable) {
			t.Errorf("%q: a record: %v, read: %v", line, isRecord, ok)
		}
		var runs []ReviewRun
		if tc.run != nil {
			runs = []ReviewRun{*tc.run}
		}
		var findings []Finding
		if tc.finding != nil {
			findings = []Finding{*tc.finding}
		}
		var unreadable []recordLine
		if tc.unreadable {
			unreadable = []recordLine{{Commit: testOID[:12], Line: 3, Source: source}}
		}
		if !reflect.DeepEqual(r.Runs, runs) || !reflect.DeepEqual(read(r.Findings), findings) || !reflect.DeepEqual(r.Unreadable, unreadable) || (len(r.Counts) > 0) != tc.counted {
			t.Errorf("%q: got %+v", line, r)
		}
	}
}

// TestRecordValues checks the values TestRecordForms does not use.
func TestRecordValues(t *testing.T) {
	for form, values := range map[string]string{
		"Cross-check finding: a/b.go criterion=% kind=go severity=minor local=same handling=deferred":             "trust-boundary external-claim undecided-choice resolution unreadable",
		"Cross-check finding: a/b.go criterion=prior-docs kind=% severity=unreadable local=none handling=invalid": "command agent-config task-doc adr go-test extension-test extension script doc other unreadable",
		"Cross-check review: not run " + testRange + " (%)":                                                       "unavailable wrong-model unreadable",
		"Merge check finding: a/b.go criterion=% severity=minor handling=fixed":                                   "main-reference exclusion-error unreadable",
		"Merge check: not run " + testOID + " (%)":                                                                "unavailable wrong-model unreadable agent-cannot-call",
	} {
		for _, value := range strings.Fields(values) {
			line := strings.Replace(form, "%", value, 1)
			if _, _, _, ok := parseRecordLine(line); !ok {
				t.Errorf("%q cannot be read", line)
			}
		}
	}
}

func TestRecordLocation(t *testing.T) {
	for text, want := range map[string]Location{
		"a/b.go:3-5":     {Path: "a/b.go", StartLine: 3, EndLine: 5},
		"a/b.go:3":       {Path: "a/b.go", StartLine: 3, EndLine: 3},
		"a/b.go":         {Path: "a/b.go"},
		"a.md#Two words": {Path: "a.md"},
		"(not in range)": {Reason: reasonNotInRange},
		"(unreadable)":   {Reason: reasonUnreadable},
	} {
		if got, ok := parseLocation(text); !ok || got != want {
			t.Errorf("%q: got %+v, %v", text, got, ok)
		}
	}
	for _, text := range []string{"", "a/b.go:5-3", "a/b.go:0", "a/b.go:3,7", "a/b.go:3-", "a b.go", "a.md#", "(other)"} {
		if got, ok := parseLocation(text); ok {
			t.Errorf("%q was read as %+v", text, got)
		}
	}
	unknown, line3 := Location{Reason: reasonUnreadable}, Location{Path: "a/b.go", StartLine: 3, EndLine: 3}
	for text, want := range map[string]Location{
		"a/b.go:3 rejected":              line3,
		"a/b.go:3-5 rejected":            {Path: "a/b.go", StartLine: 3, EndLine: 5},
		"rejected a/b.go:3 text":         line3,
		"deferred: (a/b.go:3): text":     line3,
		"a/other.go:3 rejected":          unknown, // the PR did not change it
		"a/b.go rejected":                unknown, // no line
		"rejected the claim on a/b.go:3": unknown,
		"finding a/b.go:3 rejected":      unknown,
		"rejected":                       unknown,
	} {
		if got := readMessages(t, "CodeRabbit local review: "+text).Findings[0].Location; got != want {
			t.Errorf("%q: got %+v, want %+v", text, got, want)
		}
	}
}

func TestRecordRole(t *testing.T) {
	roles := testRoles(t)
	for model, want := range map[string]Role{
		"claude-fable-5-1":     RoleHeavy,
		"claude-opus-5-5-high": RoleLight,
		"claude-sonnet-5":      RoleUnknown,
		"":                     RoleUnknown,
		"-":                    RoleUnknown, // the pattern of the rows no harness can launch
	} {
		if got, err := roles.role(model); err != nil || got != want {
			t.Errorf("%q: got %q, %v, want %q", model, got, err, want)
		}
	}

	doc, err := os.ReadFile(filepath.Join("testdata", "context.md"))
	if err != nil {
		t.Fatal(err)
	}
	both, err := newRoleReader([]byte(strings.Replace(string(doc), "`claude-fable-*`", "`claude-*`", 1)))
	if err != nil {
		t.Fatal(err)
	}
	m := prMaterial{Commits: []commitItem{{OID: testOID, CommittedAt: at(9, 0), Message: testRun}}}
	_, err = readRecords(both, prItem{Number: 7, CreatedAt: at(10, 0)}, m)
	if stop, ok := errors.AsType[*StopError](err); !ok || stop.Rule != ErrMapping || stop.PR != 7 {
		t.Errorf("a model ID of both roles: got %v", err)
	}
	if _, err := newRoleReader([]byte("no table\n")); !errors.Is(err, ErrMapping) {
		t.Errorf("no table: got %v, want ErrMapping", err)
	}
}

// TestRecordSource checks the source, time, and role that the other lines of a
// commit give to its cross-check finding.
func TestRecordSource(t *testing.T) {
	const (
		finding = "Cross-check finding: a/b.go criterion=prior-docs kind=go severity=major local=none handling=fixed\nCross-check review: unreadable\n"
		gate    = "Cross-check review: merge-gate\n"
	)
	heavy := strings.Replace(testRun, "claude-opus-5-5", "claude-fable-5-1", 1)
	for name, tc := range map[string]struct {
		messages []string
		want     Finding
	}{
		"before creation":        {[]string{finding + testRun}, Finding{Source: SourceCrossCheck, Role: RoleLight}},
		"at creation":            {[]string{"", finding + testRun}, Finding{Source: SourceCrossCheck, Role: RoleLight}},
		"after creation":         {[]string{"", "", finding + testRun}, Finding{Source: SourceCrossCheck, Role: RoleLight, AfterCreation: true}},
		"merge gate":             {[]string{"", "", finding + testRun + "\n" + gate}, Finding{Source: SourceMergeGate, Role: RoleLight}},
		"run of another commit":  {[]string{finding, testRun}, Finding{Source: SourceCrossCheck, Role: RoleUnknown}},
		"runs of two roles":      {[]string{finding + testRun + "\n" + heavy}, Finding{Source: SourceCrossCheck, Role: RoleUnknown}},
		"not-run record besides": {[]string{finding + testRun + "\nCross-check review: not run " + testRange + " (timeout)"}, Finding{Source: SourceCrossCheck, Role: RoleLight}},
	} {
		tc.want.Location, tc.want.Criterion, tc.want.Severity, tc.want.Handling = Location{Path: "a/b.go"}, "prior-docs", SeverityMajor, HandlingFixed
		r := readMessages(t, tc.messages...)
		if got := read(r.Findings); len(got) != 1 || got[0] != tc.want {
			t.Errorf("%s: got %+v, want %+v", name, got, tc.want)
		}
		if got := r.Unreadable; len(got) != 1 || got[0].Source != tc.want.Source || got[0].AfterCreation != tc.want.AfterCreation {
			t.Errorf("%s: got the unreadable lines %+v", name, got)
		}
	}

	for source, prefixes := range map[Source][]string{
		SourceCrossCheck: {"Cross-check review:", "Fable review:", "Cross-check finding:", "Fable finding:", "Cross-check scope:", "Fable scope:", "Cross-check fixes:", "Merge gate fixes:"},
		SourceMergeCheck: {"Merge check:", "Merge check finding:", "Merge check scope:"},
		SourceHighReview: {"High review:", "Opus review:"},
		SourceRelay:      {"Relay review:"},
		SourceLocalCLI:   {"CodeRabbit local review:", "Local CLI reviewed:", "Local CLI review:"},
	} {
		for _, prefix := range prefixes {
			if got := readMessages(t, prefix).Unreadable; len(got) != 1 || got[0].Source != source {
				t.Errorf("%q alone: got %+v, want one unreadable line of %s", prefix, got, source)
			}
		}
	}
}

func relayLine(counts string) string {
	return "Relay review: run " + testRange + " (prompt relay-0123456789abcdef; kind code; reviewer Gemini; author same; cross-check incomparable; " + counts + ")"
}

func TestHandlingMapping(t *testing.T) {
	for text, want := range map[string]Handling{
		"rejected: text":               HandlingRejected,
		"text, deferred":               HandlingDeferred,
		"unclear, and still unclear":   HandlingUnclear,
		"rejected, the other deferred": HandlingUnknown,
		"fixed":                        HandlingUnknown,
		"unrejected":                   HandlingUnknown,
	} {
		if got := readMessages(t, "CodeRabbit local review: "+text).Findings[0].Handling; got != want {
			t.Errorf("local review %q: got %q, want %q", text, got, want)
		}
	}

	for name, tc := range map[string]struct {
		messages  []string
		counts    []CountRecord
		handling  []Handling // of the kept findings
		keptOver  int
		relayOver int
	}{
		"high review": {
			messages: []string{
				"High review: done " + testRange + " (critical 0, major 2, minor 5)\nHigh review: kept a/b.go:1 (major; rejected by human)",
				"High review: done " + testRange + " (critical 0, major 1, minor 0)\nOpus review: kept a/b.go:1 (critical; decision change declined)",
			},
			counts: []CountRecord{{
				Source: SourceHighReview, Handling: map[Handling]int{HandlingUnknown: 7},
				Severity: map[Severity]int{SeverityCritical: 0, SeverityMajor: 3, SeverityMinor: 5},
			}},
			handling: []Handling{HandlingRejected, HandlingDeferred},
			keptOver: 1,
		},
		"relay reviews": {
			messages: []string{
				relayLine("necessary 1, optional 3, rejected 5, unverified 6, malformed 7; fixed F1,F12"),
				relayLine("necessary 1, optional 0, rejected 2, unverified 3, malformed 4; fixed F1,F2"),
			},
			counts: []CountRecord{
				{Source: SourceRelay, Handling: map[Handling]int{HandlingFixed: 2, HandlingRejected: 5, HandlingDeferred: 2, HandlingUnclear: 6, HandlingInvalid: 7}},
				{Source: SourceRelay, Handling: map[Handling]int{HandlingUnknown: 6, HandlingInvalid: 4}},
			},
			relayOver: 1,
		},
	} {
		r := readMessages(t, tc.messages...)
		var handling []Handling
		for _, f := range r.Findings {
			handling = append(handling, f.Handling)
		}
		if !reflect.DeepEqual(r.Counts, tc.counts) || !slices.Equal(handling, tc.handling) || r.KeptOver != tc.keptOver || r.RelayOver != tc.relayOver {
			t.Errorf("%s: got %+v", name, r)
		}
	}
}

func TestRunState(t *testing.T) {
	record := func(states ...RunState) []ReviewRun {
		var runs []ReviewRun
		for _, s := range states {
			runs = append(runs, ReviewRun{State: s})
		}
		return runs
	}
	for _, tc := range []struct {
		runs     []ReviewRun
		findings []Finding
		want     RunState
	}{
		{nil, nil, RunStateNoRecord},
		{record(RunStateNotRun), nil, RunStateNotRun},
		{record(RunStateNotRun, RunStateNoTarget), nil, RunStateNoTarget},
		{record(RunStateNotRun, RunStateNoTarget, RunStateRan), nil, RunStateRan},
		{record(RunStateNoTarget), []Finding{{}}, RunStateRan},
	} {
		if got := runState(tc.runs, tc.findings); got != tc.want {
			t.Errorf("%v with %d findings: got %q, want %q", tc.runs, len(tc.findings), got, tc.want)
		}
	}

	// A PR on which every source that keeps records ran.
	r := readMessages(t, strings.Join([]string{
		testRun, "Local CLI reviewed: " + testRange + " (coderabbit)", "High review: done " + testRange + " (critical 0, major 0, minor 0)",
		relayLine("necessary 1, optional 0, rejected 0, unverified 0, malformed 0; fixed F1"),
	}, "\n"))
	got := map[Source]RunState{}
	for _, row := range sourceRows {
		if !row.afterCreation {
			got[row.source] = r.of(row).state()
		}
	}
	want := map[Source]RunState{
		SourceSelf: RunStateNoRecord, SourceLocalCLI: RunStateRan, SourceCrossCheck: RunStateRan, SourceMergeGate: RunStateNoRecord,
		SourceMergeCheck: RunStateNoRecord, SourceHighReview: RunStateRan, SourceRelay: RunStateRan, SourcePRReview: RunStateNoRecord, SourceHuman: RunStateNoRecord,
	}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
