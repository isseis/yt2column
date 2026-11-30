//go:build test

package chief

import (
	"testing"

	"github.com/isseis/yt2column/internal/planmarker"
)

// decisionClass is what the high-model review decision can tell apart about
// a value when no commit is covered by an implementation record: low, no
// value, and everything else.
func decisionClass(r Requirement) string {
	switch r {
	case RequirementLow:
		return "NONE value-low"
	case RequirementAbsent:
		return "NONE value-absent"
	default:
		return "RUN"
	}
}

// planmarkerClass mirrors the class internal/decide's high-review subcommand
// (readPlanClass in high_review.go, which is unexported) gives the reading
// of HEAD's plan when no commit is covered by an
// implementation record: a numbered target without its PR marker and two
// places for the value are unreadable, a section or field that is not there
// is no value, and a value is low, or high or standard+high-review, or
// unreadable.
func planmarkerClass(r planmarker.Reading, target planmarker.Target) string {
	switch r.Place() {
	case planmarker.PlaceNoSection:
		if target.IsSingle() {
			return "NONE value-absent"
		}
		return "RUN"
	case planmarker.PlaceAbsent:
		return "NONE value-absent"
	case planmarker.PlaceValue:
		if v, ok := r.Value(); ok && v == planmarker.ValueLow {
			return "NONE value-low"
		}
		return "RUN"
	default:
		return "RUN"
	}
}

// TestMarkerReadingMatchesDecisionTool reads the same plans with the tool's
// reading and with internal/planmarker, which the decision tool reads them
// with, and checks that they fall in the same class. The old values are read
// from the repository's current _context.md, so the routing table and the
// other tables in it are checked not to read as old values.
func TestMarkerReadingMatchesDecisionTool(t *testing.T) {
	t.Parallel()
	contextDoc := repoContext(t)
	old := ParseOldValues(contextDoc)
	markerOld := planmarker.ParseOldValues(contextDoc)
	cases := []struct{ file, target string }{
		{"marker-high.md", "2"},
		{"marker-standard-review.md", "2"},
		{"marker-low.md", "2"},
		{"marker-low.md crlf", "2"},
		{"marker-opus.md", "2"},
		{"marker-sonnet-review.md", "2"},
		{"marker-sonnet.md", "2"},
		{"marker-old-frontier-required.md", "2"},
		{"marker-old-frontier-recommended.md", "2"},
		{"marker-old-standard.md", "2"},
		{"marker-old-standard.md", "3"},
		{"marker-unreadable.md", "2"},
		{"marker-absent.md", "2"},
		{"marker-two-values.md", "2"},
		{"marker-fenced-value.md", "2"},
		{"marker-tilde-fence.md", "2"},
		{"marker-sonnet.md crlf", "2"},
		{"marker-duplicate.md", "2"},
		{"single-low.md", singleTarget},
		{"single-sonnet.md", singleTarget},
		{"single-no-section.md", singleTarget},
		{"single-outside-chapter3.md", singleTarget},
		{"marker-opus.md", singleTarget},
	}
	for _, c := range cases {
		t.Run(c.file+" "+c.target, func(t *testing.T) {
			t.Parallel()
			doc := planSample(t, c.file)
			target, err := planmarker.ParseTarget(c.target)
			if err != nil {
				t.Fatalf("ParseTarget(%q): %v", c.target, err)
			}
			got := planmarkerClass(planmarker.ReadRequirement(doc, target, markerOld), target)
			want := decisionClass(readRequirement(doc, c.target, old).Value)
			if got != want {
				t.Errorf("planmarker reads as %q, tool reads as %q", got, want)
			}
		})
	}
}
