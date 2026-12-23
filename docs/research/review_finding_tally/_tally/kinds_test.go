//go:build test

package main

import (
	"maps"
	"slices"
	"testing"
)

func TestKinds(t *testing.T) {
	f := newFixture(t)
	m := f.addPR(1, owner)
	m.Files = []changedFile{{Path: "a.go", ChangeType: "MODIFIED"}}
	want := map[FindingID]Kind{}
	add := func(kind Kind, line string, marks ...string) FindingID {
		message := line
		for _, mark := range marks {
			message += "\n" + mark
		}
		id := recordFindingID(1, f.addCommit(m, at(9, 0), message, nil), 1)
		want[id] = kind
		return id
	}
	cross := func(location, criterion string) string {
		return "Cross-check finding: " + location + " criterion=" + criterion + " kind=go severity=major local=none handling=fixed"
	}
	merge := func(location, criterion string) string {
		return "Merge check finding: " + location + " criterion=" + criterion + " severity=major handling=fixed"
	}
	const gate = "Cross-check review: merge-gate"
	for _, criterion := range []string{"trust-boundary", "external-claim", "undecided-choice", "resolution", "unreadable"} {
		add(KindAProvisional, cross("a.go:1", criterion))
	}
	add(KindAProvisional, cross("a.go:1", "trust-boundary"), gate)
	add(KindAProvisional, cross("a.go:1", "main-reference"))
	add(KindPending, cross("a.go:1", "main-reference"), gate)
	for _, criterion := range []string{"prior-docs", "exclusion-error"} {
		add(KindPending, cross("a.go:1", criterion))
		add(KindPending, cross("a.go:1", criterion), gate)
	}
	add(KindAProvisional, merge("a.go:1", "resolution"))
	add(KindPending, merge("a.go:1", "main-reference"))
	add(KindPending, merge("a.go:1", "exclusion-error"))
	add(KindPending, cross("(not in range)", "trust-boundary"))
	add(KindPending, cross("other.go:1", "trust-boundary"))
	add(KindAProvisional, "High review: kept a.go:1 (major; rejected by human)")
	add(KindPending, "High review: kept other.go:1 (major; rejected by human)")
	add(KindAProvisional, "CodeRabbit local review: rejected a.go:1")
	add(KindPending, "CodeRabbit local review: rejected")
	for id, author := range map[string]actor{"T1": owner, "T2": coderabbit} {
		first := comment(author, at(10, 5))
		m.Threads = append(m.Threads, threadItem{ID: id, Path: "a.go", Comments: []threadComment{first}})
		want[threadFindingID(1, id)] = KindPending
	}
	m.Reviews = []reviewItem{review(coderabbit, at(10, 5))}
	judged := judgments{kinds: map[FindingID]kindJudgment{}}
	for line, kind := range map[string]JudgedKind{
		cross("a.go:1", "trust-boundary"): JudgedC, // its location alone would tell a kind
		cross("a.go:1", "prior-docs"):     JudgedB,
		merge("a.go:1", "resolution"):     JudgedA,
	} {
		judged.kinds[add(Kind(kind), line+": judged")] = kindJudgment{Kind: kind}
	}

	tallies := tallyFixture(t, f)
	judgeFindings(tallies, judged)
	got := map[FindingID]Kind{}
	for _, finding := range tallies[0].Records.Findings {
		got[finding.ID] = finding.Kind
	}
	for id, kind := range want {
		if got[id] != kind {
			t.Errorf("%s: got %q, want %q", id, got[id], kind)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d findings, want %d", len(got), len(want))
	}
}

func TestAC24Later(t *testing.T) {
	f := newFixture(t)
	const kept = "High review: kept a.go:1 (critical; rejected by human)\n"
	judged := judgments{kinds: map[FindingID]kindJudgment{}}
	judge := func(id FindingID, kind JudgedKind, severity Severity) FindingID {
		judged.kinds[id] = kindJudgment{Kind: kind, Severity: severity}
		return id
	}
	// thread adds a late finding. Every PR below has a major one of kind b.
	thread := func(m *prMaterial, number int, id string, kind JudgedKind, severity Severity) FindingID {
		m.Threads = append(m.Threads, threadItem{ID: id, Path: "a.go", Comments: []threadComment{comment(owner, at(10, 5))}})
		return judge(threadFindingID(number, id), kind, severity)
	}
	added := func(path string) []changedFile {
		return []changedFile{{Path: "docs/tasks/0001_a_task/" + path, ChangeType: "ADDED"}}
	}

	m := f.addPR(1, owner) // a plan, merged before the switch
	m.Files = added(planFile)
	thread(m, 1, "T1", JudgedB, SeverityMajor)
	f.switchCommit = f.main

	m = f.addPR(2, owner)
	m.Files = added(planFile)
	want := map[FindingID]struct{}{
		thread(m, 2, "b", JudgedB, SeverityMajor):    {},
		thread(m, 2, "c", JudgedC, SeverityCritical): {},
	}
	thread(m, 2, "a", JudgedA, SeverityMajor)
	thread(m, 2, "minor", JudgedB, SeverityMinor)
	thread(m, 2, "none", JudgedB, SeverityNone)
	// Records of day 9 and, but for the kept one, of day 10.
	line := "Merge check finding: a.go:1 criterion=resolution severity=major handling=fixed\n"
	judge(recordFindingID(2, f.addCommit(m, at(9, 0), line, nil), 1), JudgedB, SeverityNone)
	late := f.addCommit(m, at(10, 5), line+kept, nil)
	want[judge(recordFindingID(2, late, 1), JudgedB, SeverityNone)] = struct{}{}
	judge(recordFindingID(2, late, 2), JudgedB, SeverityNone)

	m = f.addPR(410, owner) // an implementation, as the plan of its branch says
	want[thread(m, 410, "T3", JudgedB, SeverityMajor)] = struct{}{}
	f.addCommit(m, at(9, 0), "change", map[string]string{"docs/tasks/0001_a_task/" + planFile: planSample(t, "recorded.md")})

	m = f.addPR(4, owner)
	m.Files = added("01_requirements.md")
	thread(m, 4, "T4", JudgedB, SeverityMajor)
	thread(f.addPR(5, owner), 5, "T5", JudgedB, SeverityMajor) // of the kind "other"

	// The population starts before, or after, every merge.
	for _, day := range []int{1, 20} {
		tallies := tallySince(t, f, at(day, 0))
		if compared := tallies[1].Compared; compared != (day == 1) {
			t.Errorf("start on day %d: PR 2 compared: %v", day, compared)
		}
		judgeFindings(tallies, judged)
		got := map[FindingID]struct{}{}
		for _, finding := range lateLightFindings(tallies) {
			got[finding.ID] = struct{}{}
		}
		if !maps.Equal(got, want) {
			t.Errorf("start on day %d: got %q, want %q", day, slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
		}
	}
}
