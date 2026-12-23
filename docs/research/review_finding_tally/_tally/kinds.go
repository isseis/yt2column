package main

import "slices"

// Kind is the kind of a finding in the output.
type Kind string

// The kinds. A and the two after it are the ones a table gives.
const (
	KindAProvisional  Kind = "a-provisional" // told by the location alone
	KindAJudged       Kind = Kind(JudgedA)
	KindB             Kind = Kind(JudgedB)
	KindC             Kind = Kind(JudgedC)
	KindPending       Kind = "pending" // needs a judgment and has none
	KindNotApplicable Kind = "n/a"     // known only from a count
)

// criteriaToJudge holds, by source, the criteria of the findings whose location
// does not tell the kind.
var criteriaToJudge = map[Source][]string{
	SourceCrossCheck: {"prior-docs", "exclusion-error"},
	SourceMergeGate:  {"prior-docs", "exclusion-error", "main-reference"},
	SourceMergeCheck: {"exclusion-error", "main-reference"},
}

// unjudgedKind returns the kind of a finding without a judgment, on a PR that
// changed the paths changed.
//
// Contract: it never guesses. A finding whose kind takes reading is pending.
func unjudgedKind(f Finding, changed map[string]struct{}) Kind {
	_, inside := changed[f.Location.Path]
	if !inside || f.Source == SourcePRReview || f.Source == SourceHuman || slices.Contains(criteriaToJudge[f.Source], f.Criterion) {
		return KindPending
	}
	return KindAProvisional
}

// changedPaths returns the paths a PR changed.
func changedPaths(files []changedFile) map[string]struct{} {
	paths := map[string]struct{}{}
	for _, f := range files {
		paths[f.Path] = struct{}{}
	}
	return paths
}

// lightSide reports whether the cross-check of a PR of kind k runs on the light
// role since the check was split into two.
func (k PRKind) lightSide() bool { return k == PRKindPlan || k == PRKindImpl }

// lateLightFindings returns the findings that reach beyond the changes of their
// PR, are major or worse, and were made only after the PR was created, of the
// light-side PRs merged after the split. The population does not matter.
func lateLightFindings(tallies []prTally) []Finding {
	var found []Finding
	for _, t := range tallies {
		if !t.AfterSwitch || !t.Kind.lightSide() {
			continue
		}
		for _, f := range t.Records.Findings {
			if f.Stage == StageAfterPR && (f.Kind == KindB || f.Kind == KindC) && (f.Severity == SeverityMajor || f.Severity == SeverityCritical) {
				found = append(found, f)
			}
		}
	}
	return found
}
