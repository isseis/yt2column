//go:build test

package main

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestFindingID(t *testing.T) {
	f := newFixture(t)
	m := f.addPR(7, owner)
	message := "subject\n\nCross-check finding: a.go:1 criterion=prior-docs kind=go severity=major local=none handling=fixed"
	commit := f.addCommit(m, at(9, 0), message, nil)
	m.Threads = []threadItem{{ID: "PRRT_x", Comments: []threadComment{comment(owner, at(10, 5))}}}
	var got []FindingID
	for _, finding := range tallyFixture(t, f)[0].Records.Findings {
		got = append(got, finding.ID)
	}
	if want := []FindingID{FindingID("7:c" + commit[:12] + ":L3"), "7:tPRRT_x"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	// No real commits share 12 characters, so the function gets made-up ones.
	alike := prMaterial{Commits: []commitItem{{OID: testOID}, {OID: testOID[:12] + testOID[:28]}}}
	err := checkFindingIDs(7, alike)
	if stop, ok := errors.AsType[*StopError](err); !ok || stop.Rule != ErrAmbiguousID || stop.PR != 7 {
		t.Errorf("two commits with the same start: got %v", err)
	}
	alike.Commits[1].OID = testOID[:11] + "0" + testOID[:28]
	if err := checkFindingIDs(7, alike); err != nil {
		t.Errorf("two commits that differ in the last character shown: got %v", err)
	}
	m.Threads = append(m.Threads, m.Threads[0])
	checkRunStops(t, f, ErrAmbiguousID, 7)
}

func TestCandidates(t *testing.T) {
	lines := func(start, end int) Location { return Location{Path: "a.go", StartLine: start, EndLine: end} }
	for name, tc := range map[string]struct {
		a, b Location
		want bool
	}{
		"one line shared":     {lines(1, 3), lines(3, 5), true},
		"inside":              {lines(1, 9), lines(3, 5), true},
		"next to each other":  {lines(1, 3), lines(4, 5), false},
		"no line in one":      {lines(0, 0), lines(4, 5), true},
		"other file":          {lines(1, 3), Location{Path: "b.go", StartLine: 1, EndLine: 3}, false},
		"other file, no line": {lines(0, 0), Location{Path: "b.go"}, false},
		"no path in both":     {Location{Reason: reasonNoPath}, Location{Reason: reasonNoPath}, false},
	} {
		if tc.a.overlaps(tc.b) != tc.want || tc.b.overlaps(tc.a) != tc.want {
			t.Errorf("%s: want %v both ways", name, tc.want)
		}
	}

	// Every finding but one is on the same line, so only the order tells the
	// candidates.
	const (
		cross   = "Cross-check finding: a.go:1 criterion=prior-docs kind=go severity=major local=none handling=fixed\n"
		merge   = "Merge check finding: a.go:1 criterion=resolution severity=major handling=fixed\n"
		kept    = "High review: kept a.go:1 (major; rejected by human)\n"
		local   = "CodeRabbit local review: rejected a.go:1\n"
		gate    = "Cross-check review: merge-gate\n"
		counted = "High review: done " + testRange + " (critical 0, major 2, minor 1)\n"
	)
	f := newFixture(t)
	m := f.addPR(1, owner)
	m.Files = []changedFile{{Path: "a.go", ChangeType: "MODIFIED"}}
	names := map[FindingID]string{}
	add := func(name string, hour, line int, message string) {
		names[recordFindingID(1, f.addCommit(m, at(10, hour), message, nil), line)] = name
	}
	add("gate, early", -1, 2, gate+cross)
	add("cross-check at the creation", 0, 1, cross)
	add("merge check at the creation", 0, 1, merge)
	add("cross-check", 1, 1, cross)
	add("merge check", 2, 1, merge)
	add("gate", 3, 2, gate+cross)
	add("local, late", 9, 1, local)
	add("kept, late", 9, 2, counted+kept)
	thread := func(id string, hour, line int, authors ...actor) {
		item := threadItem{ID: id, Path: "a.go", OriginalLine: line}
		for _, a := range authors {
			item.Comments = append(item.Comments, comment(a, at(10, hour)))
		}
		m.Threads = append(m.Threads, item)
		names[threadFindingID(1, id)] = id
	}
	thread("T3", 3, 1, owner)
	thread("T4", 4, 1, owner)
	thread("other line", 5, 2, owner)
	thread("unexpected", 2, 1, owner, actor{Login: "stranger", Kind: "User"})

	all := tallyFixture(t, f)[0].Records.Findings
	got := map[string][]string{}
	for _, finding := range all {
		earlier := []string{}
		for _, c := range candidates(finding, all) {
			earlier = append(earlier, names[c.ID])
		}
		slices.Sort(earlier)
		got[names[finding.ID]] = earlier
	}
	first := []string{"cross-check at the creation", "kept, late", "local, late", "merge check at the creation"}
	after := func(more ...string) []string {
		all := slices.Concat(first, more)
		slices.Sort(all)
		return all
	}
	want := map[string][]string{
		"gate, early": after(),
		"cross-check": after("gate, early"),
		"merge check": after("gate, early", "cross-check"),
		"gate":        after("gate, early", "cross-check", "merge check"),
		"T3":          after("gate, early", "cross-check", "merge check"),
		"T4":          after("gate, early", "cross-check", "merge check", "gate", "T3"),
		"other line":  {},
	}
	for _, name := range first {
		want[name] = []string{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	for want, f := range map[string]Finding{
		reasonNoPath:     {Stage: StageAfterPR, Location: Location{Reason: reasonNoPath}},
		reasonUnreadable: {Location: Location{Reason: reasonUnreadable}},
		reasonNotInRange: {Location: Location{Reason: reasonNotInRange}},
		reasonFirstStage: {Location: lines(1, 1)},
		reasonNoOverlap:  {Stage: StageAfterPR, Location: lines(1, 1)},
	} {
		if got := noCandidateReason(f); got != want {
			t.Errorf("%+v: got %q, want %q", f, got, want)
		}
	}
}

func TestEarlierVerdicts(t *testing.T) {
	one, two := Finding{ID: "one"}, Finding{ID: "two"}
	for name, tc := range map[string]struct {
		candidates []Finding
		verdicts   map[FindingID]Verdict
		want       EarlierState
	}{
		"no candidate":                    {nil, nil, EarlierNotFound},
		"same as one that is none":        {nil, map[FindingID]Verdict{"other": VerdictSame}, EarlierFound},
		"different from one that is none": {[]Finding{one}, map[FindingID]Verdict{"other": VerdictDifferent}, EarlierUnjudged},
		"same as one, the other unjudged": {[]Finding{one, two}, map[FindingID]Verdict{"two": VerdictSame}, EarlierFound},
		"one unjudged":                    {[]Finding{one, two}, map[FindingID]Verdict{"one": VerdictDifferent}, EarlierUnjudged},
		"different from all":              {[]Finding{one, two}, map[FindingID]Verdict{"one": VerdictDifferent, "two": VerdictDifferent}, EarlierNotFound},
	} {
		if got := earlierState(tc.candidates, tc.verdicts); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}
