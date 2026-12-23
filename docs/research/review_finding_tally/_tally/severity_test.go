//go:build test

package main

import (
	"maps"
	"strings"
	"testing"
)

func TestSeverityFromRecords(t *testing.T) {
	r := readMessages(t, strings.Join([]string{
		"Cross-check finding: a/b.go criterion=prior-docs kind=go severity=major local=none handling=fixed",
		"Cross-check finding: a/b.go criterion=prior-docs kind=go severity=unreadable local=none handling=invalid",
		"Merge check finding: a/b.go criterion=resolution severity=minor handling=fixed",
		"High review: done " + testRange + " (critical 1, major 2, minor 3)",
		"High review: kept a/b.go:1 (critical; rejected by human)",
		relayLine("necessary 1, optional 3, rejected 0, unverified 0, malformed 1; fixed F1"),
		"CodeRabbit local review: rejected",
	}, "\n"))
	for source, want := range map[Source]map[Severity]int{
		SourceCrossCheck: {SeverityMajor: 1, SeverityUnreadable: 1},
		SourceMergeCheck: {SeverityMinor: 1},
		SourceHighReview: {SeverityCritical: 1, SeverityMajor: 2, SeverityMinor: 3},
		SourceRelay:      {SeverityNone: 5},
		SourceLocalCLI:   {SeverityNone: 1},
	} {
		part := r.of(sourceRow{source: source})
		if got := severityCounts(part.Findings, part.Counts); !maps.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", source, got, want)
		}
	}
}

func TestSeverityFromTable(t *testing.T) {
	tallies := []prTally{{Records: prRecords{Findings: []Finding{
		{ID: "record", Source: SourceMergeCheck, Severity: SeverityMinor},
		{ID: "unreadable record", Source: SourceMergeCheck, Severity: SeverityUnreadable},
		{ID: "judged", Source: SourceHuman},
		{ID: "judged without a severity", Source: SourceHuman},
		{ID: "not judged", Source: SourceHuman},
	}}}}
	major := kindJudgment{Kind: JudgedA, Severity: SeverityMajor}
	judgeFindings(tallies, judgments{kinds: map[FindingID]kindJudgment{
		"record": major, "unreadable record": major, "judged": major, "judged without a severity": {Kind: JudgedA},
	}})
	want := map[Severity]int{SeverityMinor: 1, SeverityUnreadable: 1, SeverityMajor: 1, SeverityNone: 2}
	if got := severityCounts(tallies[0].Records.Findings, nil); !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
