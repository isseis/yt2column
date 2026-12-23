package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
)

// FindingID identifies a finding. The judgment table names findings by it, so
// it must stay the same in every run on the same PR: it is made only of the
// PR's number and either the commit and the line of a record, or the ID GitHub
// gives a thread.
type FindingID string

func recordFindingID(pr int, commit string, line int) FindingID {
	return FindingID(fmt.Sprintf("%d:c%s:L%d", pr, commit[:commitIDLen], line))
}

func threadFindingID(pr int, thread string) FindingID {
	return FindingID(fmt.Sprintf("%d:t%s", pr, thread))
}

// checkFindingIDs stops when two commits or two threads of PR number would give
// their findings the same ID.
func checkFindingIDs(number int, m prMaterial) error {
	seen := map[FindingID]struct{}{}
	add := func(id FindingID) error {
		if _, ok := seen[id]; ok {
			return &StopError{Rule: ErrAmbiguousID, PR: number}
		}
		seen[id] = struct{}{}
		return nil
	}
	for _, c := range m.Commits {
		if err := add(recordFindingID(number, c.OID, 0)); err != nil {
			return err
		}
	}
	for _, t := range m.Threads {
		if err := add(threadFindingID(number, t.ID)); err != nil {
			return err
		}
	}
	return nil
}

// Stage is the part of the development flow a finding was made in.
type Stage int

// The stages, in their order.
const (
	StageBeforePR Stage = iota // the order within the stage is not known
	StageAfterPR               // ordered by time
)

// recordStage returns the stage of a record line's finding. A local review and
// a high-model review run before the PR is created, and the merge gate after
// it, whatever the time of the commit says; afterCreation is that time's answer
// for the others.
func recordStage(source Source, afterCreation bool) Stage {
	switch source {
	case SourceMergeGate:
		return StageAfterPR
	case SourceCrossCheck, SourceMergeCheck:
		if afterCreation {
			return StageAfterPR
		}
	}
	return StageBeforePR
}

// precedes reports whether f was made before g, a finding of the same PR. Of
// two findings of the first stage, or of the same time, neither was.
func (f Finding) precedes(g Finding) bool {
	if f.Stage != g.Stage {
		return f.Stage < g.Stage
	}
	return f.Stage == StageAfterPR && f.At.Before(g.At)
}

// overlaps reports whether two locations share a line, or a file when one of
// them has no line.
func (l Location) overlaps(m Location) bool {
	if l.Path == "" || l.Path != m.Path {
		return false
	}
	return l.StartLine == 0 || m.StartLine == 0 || l.StartLine <= m.EndLine && m.StartLine <= l.EndLine
}

func (l Location) String() string {
	switch {
	case l.Path == "":
		return "(" + l.Reason + ")"
	case l.StartLine == 0:
		return l.Path
	case l.StartLine == l.EndLine:
		return l.Path + ":" + strconv.Itoa(l.StartLine)
	default:
		return fmt.Sprintf("%s:%d-%d", l.Path, l.StartLine, l.EndLine)
	}
}

// candidates returns the findings among all, those of f's PR, that may be the
// same problem found earlier.
func candidates(f Finding, all []Finding) []Finding {
	var found []Finding
	for _, g := range all {
		if g.precedes(f) && g.Location.overlaps(f.Location) {
			found = append(found, g)
		}
	}
	return found
}

// Reasons of a finding with a path that has no candidate.
const (
	reasonFirstStage = "first-stage"
	reasonNoOverlap  = "no-overlap"
)

// noCandidateReason tells why f has no candidate.
func noCandidateReason(f Finding) string {
	switch {
	case f.Location.Path == "":
		return f.Location.Reason
	case f.Stage == StageBeforePR:
		return reasonFirstStage
	default:
		return reasonNoOverlap
	}
}

// EarlierState tells whether an earlier review had already found the problem of
// a finding.
type EarlierState string

// The states. The zero value is a finding judgeFindings has not seen.
const (
	EarlierFound    EarlierState = "found earlier"
	EarlierUnjudged EarlierState = "unjudged"
	EarlierNotFound EarlierState = "not found earlier"
)

var earlierStates = []EarlierState{EarlierFound, EarlierUnjudged, EarlierNotFound}

// earlierState returns the state of a finding from its candidates and the
// verdicts on earlier findings, which need not be candidates.
//
// Contract: a candidate without a verdict never counts as "not found".
func earlierState(candidates []Finding, verdicts map[FindingID]Verdict) EarlierState {
	for _, verdict := range verdicts {
		if verdict == VerdictSame {
			return EarlierFound
		}
	}
	if slices.ContainsFunc(candidates, func(c Finding) bool { return verdicts[c.ID] == "" }) {
		return EarlierUnjudged
	}
	return EarlierNotFound
}

// judgeFindings sets what the judgment table says about each finding. A record
// line's own severity goes before the table's.
func judgeFindings(tallies []prTally, judged judgments) {
	for _, t := range tallies {
		for i, f := range t.Records.Findings {
			t.Records.Findings[i].Earlier = earlierState(candidates(f, t.Records.Findings), judged.verdicts[f.ID])
			if j, ok := judged.kinds[f.ID]; ok {
				t.Records.Findings[i].Kind = Kind(j.Kind)
				if f.Severity == SeverityNone {
					t.Records.Findings[i].Severity = j.Severity
				}
			}
		}
	}
}

// ordered returns the findings in the order of the output: by source, then by
// ID.
func (r prRecords) ordered() []Finding {
	var all []Finding
	for _, row := range sourceRows {
		findings := slices.Clone(r.of(row).Findings)
		slices.SortFunc(findings, func(a, b Finding) int { return cmp.Compare(a.ID, b.ID) })
		all = append(all, findings...)
	}
	return all
}
