package main

import (
	"cmp"
	"context"
	"maps"
	"regexp"
	"slices"
)

// Trace is the sign a leak candidate was found by.
type Trace string

// The traces: a fix PR that changed lines of an earlier PR, and a finding judged
// to conflict with a document.
const (
	TraceFixPR   Trace = "fix-pr"
	TraceFinding Trace = "b-finding"
)

var traces = []Trace{TraceFixPR, TraceFinding}

// Reasons of a trace without a candidate.
const (
	reasonNewFile      = "new-file"
	reasonBinary       = "binary"
	reasonAddedOnly    = "added-only"
	reasonNoChange     = "no-period-change"
	reasonNoConflictAt = "no-conflict-path"
)

// leakCandidate is a PR suspected of a leak and the PR that found it.
type leakCandidate struct {
	Leaked, Found int
	Trace         Trace
}

// noLeakCandidate is a part of a trace that gives no candidate. Subject is the
// path of a fix PR, or the ID of a finding.
type noLeakCandidate struct {
	Found   int
	Trace   Trace
	Subject string
	Reason  string
}

// fixTitle is the form of the title of a fix PR.
var fixTitle = regexp.MustCompile(`^fix(\([a-z0-9-]+\))?: [^ ]`)

type leakSearch struct {
	git gitClient
	// periodPRs holds the PRs of the period by their squash commit.
	periodPRs map[string]int
	found     map[leakCandidate]struct{}
	none      map[noLeakCandidate]struct{}
}

// findLeakCandidates returns the leak candidates of the store's PRs, and the
// parts of the traces without one, each without repeats and in order.
//
// Contract: a candidate is a PR of the period, and only its squash commit makes
// it one; an older commit or a direct push to main is no candidate.
func findLeakCandidates(ctx context.Context, git gitClient, s store, judged judgments, known map[FindingID]Finding) ([]leakCandidate, []noLeakCandidate, error) {
	search := leakSearch{git: git, periodPRs: map[string]int{}, found: map[leakCandidate]struct{}{}, none: map[noLeakCandidate]struct{}{}}
	merges := map[int]string{}
	var fixes []int
	for _, pr := range s.PRs {
		if s.Files[pr.Number].Material == nil {
			continue
		}
		search.periodPRs[pr.MergeCommit] = pr.Number
		merges[pr.Number] = pr.MergeCommit
		if fixTitle.MatchString(pr.Title) {
			fixes = append(fixes, pr.Number)
		}
	}
	for _, number := range slices.Sorted(slices.Values(fixes)) {
		if err := search.fixPR(ctx, number, merges[number]); err != nil {
			return nil, nil, atPR(err, number)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(judged.kinds)) {
		judgment := judged.kinds[id]
		if judgment.Kind != JudgedB {
			continue
		}
		number := known[id].PR
		if err := search.conflict(ctx, id, number, merges[number], judgment.ConflictPath); err != nil {
			return nil, nil, atPR(err, number)
		}
	}
	candidates := slices.SortedFunc(maps.Keys(search.found), func(a, b leakCandidate) int {
		return cmp.Or(cmp.Compare(a.Found, b.Found), cmp.Compare(a.Leaked, b.Leaked), cmp.Compare(a.Trace, b.Trace))
	})
	none := slices.SortedFunc(maps.Keys(search.none), func(a, b noLeakCandidate) int {
		return cmp.Or(cmp.Compare(a.Found, b.Found), cmp.Compare(a.Trace, b.Trace), cmp.Compare(a.Subject, b.Subject), cmp.Compare(a.Reason, b.Reason))
	})
	return candidates, none, nil
}

// fixPR adds the PRs whose lines the fix PR number, merged as merge, removed or
// rewrote.
func (s leakSearch) fixPR(ctx context.Context, number int, merge string) error {
	changes, err := s.git.fileChanges(ctx, merge)
	if err != nil {
		return err
	}
	without := func(path, reason string) {
		s.none[noLeakCandidate{Found: number, Trace: TraceFixPR, Subject: path, Reason: reason}] = struct{}{}
	}
	for _, change := range changes {
		if change.Status == "A" {
			without(change.Path, reasonNewFile)
			continue
		}
		lines, err := s.git.changedOldLines(ctx, merge, change.Path)
		if err != nil {
			return err
		}
		if lines.binary {
			without(change.Path, reasonBinary)
			continue
		}
		// A type change is a removal and an addition of the whole file.
		if lines.added && change.Status != "T" {
			without(change.Path, reasonAddedOnly)
		}
		if len(lines.ranges) == 0 {
			continue
		}
		commits, err := s.git.blame(ctx, merge+"^1", change.Path, lines.ranges)
		if err != nil {
			return err
		}
		for commit := range commits {
			if leaked, ok := s.periodPRs[commit]; ok {
				s.found[leakCandidate{Leaked: leaked, Found: number, Trace: TraceFixPR}] = struct{}{}
			}
		}
	}
	return nil
}

// conflict adds the PR of the period that changed path last before the PR
// number, merged as merge, whose finding id was judged to conflict with it.
func (s leakSearch) conflict(ctx context.Context, id FindingID, number int, merge, path string) error {
	without := func(reason string) {
		s.none[noLeakCandidate{Found: number, Trace: TraceFinding, Subject: string(id), Reason: reason}] = struct{}{}
	}
	if path == "" {
		without(reasonNoConflictAt)
		return nil
	}
	commits, err := s.git.lastChanges(ctx, merge+"^1", path)
	if err != nil {
		return err
	}
	for _, commit := range commits {
		if leaked, ok := s.periodPRs[commit]; ok {
			s.found[leakCandidate{Leaked: leaked, Found: number, Trace: TraceFinding}] = struct{}{}
			return nil
		}
	}
	without(reasonNoChange)
	return nil
}

// LeakSide is the side of the leaked PR, from the role of its cross-check.
type LeakSide string

// The sides.
const (
	SideHeavy   LeakSide = "heavy"
	SideLight   LeakSide = "light"
	SideNeither LeakSide = "neither"
)

var leakSides = []LeakSide{SideHeavy, SideLight, SideNeither}

// sideOf returns the side of the PR number. A PR outside the store, one that
// is not a task PR, and one whose cross-check has no role are on neither side.
func sideOf(number int, tallies []prTally) LeakSide {
	i := slices.IndexFunc(tallies, func(t prTally) bool { return t.Number == number })
	if i < 0 {
		return SideNeither
	}
	switch tallies[i].Group {
	case GroupHeavy:
		return SideHeavy
	case GroupLight:
		return SideLight
	default:
		return SideNeither
	}
}

// confirmed reports whether a row of the leak table names the leaked PR and the
// finder of the candidate, whatever its status.
func confirmed(c leakCandidate, leaks []leakRow) bool {
	return slices.ContainsFunc(leaks, func(l leakRow) bool { return l.LeakedPR == c.Leaked && l.Ref == c.Found })
}

// lateLeaks returns the leaks of the table that count as late findings of a
// light-side PR merged after the split: major or worse, of kind b or c.
func lateLeaks(tallies []prTally, leaks []leakRow) []leakRow {
	return slices.DeleteFunc(slices.Clone(leaks), func(l leakRow) bool {
		return l.Status != StatusLeak || (l.Kind != JudgedB && l.Kind != JudgedC) ||
			(l.Severity != SeverityMajor && l.Severity != SeverityCritical) ||
			!slices.ContainsFunc(tallies, func(t prTally) bool {
				return t.Number == l.LeakedPR && t.AfterSwitch && t.Kind.lightSide()
			})
	})
}
