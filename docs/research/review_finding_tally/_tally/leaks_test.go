//go:build test

package main

import (
	"slices"
	"strings"
	"testing"
)

func TestLeakCandidates(t *testing.T) {
	f := newFixture(t)
	// The files before the period, and a direct push of one line.
	f.push(at(2, 0), map[string]string{
		"a.go": "a1\na2\na3\na4\na5\n", "gone.go": "g\n", "moved.go": "m1\nm2\nm3\n", "old.go": "o\n",
		"bin": "\x00x", "docs/renamed_from.md": "r\nr\nr\n", "grown.go": "g1\n",
	})
	f.land(1, "feat(0001): line 1", map[string]string{"a.go": "A1\na2\na3\na4\na5\n", "docs/d.md": "d\n", "docs/renamed_from.md": "R\nr\nr\n"})
	f.land(2, "feat(0001): gone", map[string]string{"gone.go": "G\n", "docs/d.md": "d2\n"})
	f.land(5, "feat(0001): moved", map[string]string{"moved.go": "M1\nm2\nm3\n"})
	f.land(6, "feat(0001): line 5", map[string]string{"a.go": "A1\na2\na3\na4\nA5\n"})
	f.push(at(3, 0), map[string]string{"a.go": "A1\na2\na3\nA4\nA5\n"})
	// A rename that is no PR of the period.
	f.push(at(3, 1), map[string]string{"docs/renamed_from.md": "", "docs/renamed_to.md": "R\nr\nr\n"})
	// A change of docs/d.md after PR 2 that is no PR.
	f.push(at(3, 2), map[string]string{"docs/d.md": "pushed\n"})
	f.land(3, "fix(0001): rewrite", map[string]string{
		// Line 1 rewritten, a line added after line 3.
		"a.go": "x1\na2\na3\nadded\nA4\nA5\n", "gone.go": "", "moved.go": "", "new.go": "M1\nm2\nx3\n",
		"bin": "\x00y", "docs/d.md": "d3\n", "grown.go": "g1\ng2\n",
	})
	// Line 5 is of PR 6, and the fix has no scope. Line 4 is of the direct push.
	f.land(4, "fix: a pushed line", map[string]string{"a.go": "x1\na2\na3\nadded\nx4\nx5\n", "old.go": "p\n"})
	// A PR without material is neither a leaked PR nor a fix PR.
	f.land(9, "fix(0001): unexpected", map[string]string{"a.go": "q1\na2\na3\nadded\nx4\nx5\n", "docs/e.md": "e\n"})
	unexpected := f.store.Files[9]
	unexpected.Material = nil
	f.store.Files[9] = unexpected
	f.land(7, "feat(0001): the line of PR 6", map[string]string{"a.go": "q1\na2\na3\nadded\nx4\nz5\n"})
	f.land(8, "fixes: not a fix", map[string]string{"a.go": "y1\na2\na3\nadded\nx4\nz5\n", "docs/d.md": "d4\n"})
	testGit(t, f.repo, "config", "log.follow", "true")

	const (
		b, same, older, followed, unnamed, kindC FindingID = "3:tb", "3:tb2", "3:tc0", "3:tf", "3:tu", "3:tk"
		glob                                     FindingID = "3:tg"
	)
	judged := judgments{kinds: map[FindingID]kindJudgment{
		b:        {Kind: JudgedB, ConflictPath: "docs/d.md"},
		same:     {Kind: JudgedB, ConflictPath: "docs/d.md"},
		older:    {Kind: JudgedB, ConflictPath: "docs/other.md"},
		followed: {Kind: JudgedB, ConflictPath: "docs/renamed_to.md"},
		unnamed:  {Kind: JudgedB},
		kindC:    {Kind: JudgedC},
		glob:     {Kind: JudgedB, ConflictPath: "docs/*.md"},
	}}
	known := map[FindingID]Finding{}
	for id := range judged.kinds {
		known[id] = Finding{ID: id, PR: 3}
	}
	err := withGit(f.repo, func(git gitClient) error {
		candidates, none, err := findLeakCandidates(t.Context(), git, f.store, judged, known)
		want := []leakCandidate{
			{Leaked: 1, Found: 3, Trace: TraceFixPR},
			{Leaked: 2, Found: 3, Trace: TraceFinding},
			{Leaked: 2, Found: 3, Trace: TraceFixPR},
			{Leaked: 5, Found: 3, Trace: TraceFixPR},
			{Leaked: 6, Found: 4, Trace: TraceFixPR},
		}
		if !slices.Equal(candidates, want) {
			t.Errorf("candidates: got %+v, want %+v", candidates, want)
		}
		wantNone := []noLeakCandidate{
			{Found: 3, Trace: TraceFinding, Subject: string(older), Reason: reasonNoChange},
			{Found: 3, Trace: TraceFinding, Subject: string(followed), Reason: reasonNoChange},
			{Found: 3, Trace: TraceFinding, Subject: string(glob), Reason: reasonNoChange},
			{Found: 3, Trace: TraceFinding, Subject: string(unnamed), Reason: reasonNoConflictAt},
			{Found: 3, Trace: TraceFixPR, Subject: "a.go", Reason: reasonAddedOnly},
			{Found: 3, Trace: TraceFixPR, Subject: "bin", Reason: reasonBinary},
			{Found: 3, Trace: TraceFixPR, Subject: "grown.go", Reason: reasonAddedOnly},
			{Found: 3, Trace: TraceFixPR, Subject: "new.go", Reason: reasonNewFile},
		}
		if !slices.Equal(none, wantNone) {
			t.Errorf("without a candidate: got %+v, want %+v", none, wantNone)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLeakCandidateTypeChange(t *testing.T) {
	f := newFixture(t)
	f.land(1, "feat(0001): a file", map[string]string{"link": "a\n"})
	blob := strings.TrimSpace(testGit(t, f.repo, "rev-parse", f.main+":link"))
	testGit(t, f.repo, "read-tree", f.main)
	testGit(t, f.repo, "update-index", "--cacheinfo", "120000,"+blob+",link")
	tree := strings.TrimSpace(testGit(t, f.repo, "write-tree"))
	merge := f.squashTree(at(12, 0), "fix(0001): a link (#2)", tree)
	err := withGit(f.repo, func(git gitClient) error {
		search := leakSearch{
			git: git, periodPRs: map[string]int{f.store.PRs[0].MergeCommit: 1},
			found: map[leakCandidate]struct{}{}, none: map[noLeakCandidate]struct{}{},
		}
		err := search.fixPR(t.Context(), 2, merge)
		if len(search.found) != 1 || len(search.none) != 0 {
			t.Errorf("got %v and %v, want the candidate alone", search.found, search.none)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLeakTally(t *testing.T) {
	tallies := []prTally{
		{Number: 1, Group: GroupHeavy},
		{Number: 2, Group: GroupLight},
		{Number: 3, Group: GroupNoRun},
		{Number: 4, Group: GroupUnknownRole},
		{Number: 5}, // not a task PR
	}
	row := func(status LeakStatus, pr int, route LeakRoute, kind JudgedKind, ref int) leakRow {
		return leakRow{Status: status, LeakedPR: pr, Route: route, Kind: kind, Ref: ref}
	}
	leaks := leakReport{
		rows: []leakRow{
			row(StatusLeak, 1, RouteNextTask, JudgedB, 10), row(StatusLeak, 1, RouteNextTask, JudgedC, 11),
			row(StatusLeak, 2, RoutePRReview, JudgedA, 12), row(StatusLeak, 3, RouteOther, JudgedB, 13),
			row(StatusLeak, 4, RouteOther, JudgedB, 14), row(StatusLeak, 5, RouteOther, JudgedB, 15),
			row(StatusLeak, 999, RouteOther, JudgedB, 16), row(StatusNotLeak, 1, RouteHumanReview, JudgedA, 17),
		},
		candidates: []leakCandidate{
			{Leaked: 1, Found: 10, Trace: TraceFixPR},
			{Leaked: 1, Found: 17, Trace: TraceFixPR}, // checked and judged not a leak
			{Leaked: 1, Found: 12, Trace: TraceFixPR}, // the PR and the finder of different rows
			{Leaked: 2, Found: 12, Trace: TraceFinding},
			{Leaked: 2, Found: 10, Trace: TraceFinding},
			{Leaked: 3, Found: 9, Trace: TraceFinding},
		},
	}
	candidateRows := leakCandidateSection(leaks)
	for _, line := range []string{
		"| 1 | 10 | fix-pr | checked |",
		"| 1 | 12 | fix-pr | unchecked |",
	} {
		if !strings.Contains(candidateRows, line) {
			t.Errorf("no %q in:\n%s", line, candidateRows)
		}
	}
	got := leakSection(tallies, leaks)
	// The other rows of the table are all 0.
	for _, line := range []string{
		"| heavy | next-task | 0 | 1 | 1 | 2 |",
		"| light | pr-review | 1 | 0 | 0 | 1 |",
		"| neither | other | 0 | 4 | 0 | 4 |",
		"| heavy | human-review | 0 | 0 | 0 | 0 |",
		"| fix-pr | 2 | 1 |",
		"| b-finding | 1 | 2 |",
		"judged not a leak: 1.",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("no %q in:\n%s", line, got)
		}
	}
}

func TestAC24Leaks(t *testing.T) {
	tallies := []prTally{
		{Number: 1, Kind: PRKindPlan, AfterSwitch: true},
		{Number: 2, Kind: PRKindImpl, AfterSwitch: true},
		{Number: 3, Kind: PRKindImpl},
		{Number: 4, Kind: PRKindTaskDocs, AfterSwitch: true},
		{Number: 5, AfterSwitch: true},
	}
	row := func(status LeakStatus, pr int, severity Severity, kind JudgedKind) leakRow {
		return leakRow{Status: status, LeakedPR: pr, Severity: severity, Kind: kind}
	}
	want := []leakRow{row(StatusLeak, 1, SeverityMajor, JudgedB), row(StatusLeak, 2, SeverityCritical, JudgedC), row(StatusLeak, 2, SeverityMajor, JudgedC)}
	leaks := append(slices.Clone(want),
		row(StatusNotLeak, 1, SeverityMajor, JudgedB),
		row(StatusLeak, 1, SeverityMinor, JudgedB),
		row(StatusLeak, 1, SeverityNone, JudgedB),
		row(StatusLeak, 1, SeverityMajor, JudgedA),
		row(StatusLeak, 3, SeverityMajor, JudgedB),   // before the switch
		row(StatusLeak, 4, SeverityMajor, JudgedB),   // a document PR
		row(StatusLeak, 5, SeverityMajor, JudgedB),   // not a task PR
		row(StatusLeak, 999, SeverityMajor, JudgedB), // outside the period
	)
	if got := lateLeaks(tallies, leaks); !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	for _, line := range []string{"| leak table | 1 | 2 |", "| total | 1 | 2 |"} {
		if got := lateLightSection(tallies, leaks); !strings.Contains(got, line) {
			t.Errorf("no %q in:\n%s", line, got)
		}
	}
}
