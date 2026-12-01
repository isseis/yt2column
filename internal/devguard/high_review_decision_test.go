//go:build test

package devguard

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// TestHighReviewDecisionCallSite checks that only high-review.md runs the
// high-review subcommand, and that its Running the decision has the reading
// of the reference, the write-out of origin/main's launcher, and the run on
// consecutive lines and names _lib/decide-tool.md. TestDecideToolCallForm checks that no other
// form builds or runs the tool.
func TestHighReviewDecisionCallSite(t *testing.T) {
	t.Parallel()
	for _, rel := range doctestutil.CommandDocs(t, repositoryRoot) {
		blockLines, _ := doctestutil.CodeTexts(doctestutil.ReadDoc(t, filepath.Join(repositoryRoot, rel)))
		if rel != highReviewDecisionCaller && slices.Contains(blockLines, highReviewDecisionRun) {
			t.Errorf("%s runs the high-review subcommand; only %s may", rel, highReviewDecisionCaller)
		}
	}
	section := headingSection("### Running the decision")(t, doctestutil.ReadDoc(t, highReviewPath))
	checkDecideCallSite(t, "high-review.md's Running the decision", section, highReviewDecisionRun)
}

// highReviewDecisionRun is the run of the high-review subcommand, which only
// highReviewDecisionCaller writes.
const (
	highReviewDecisionRun    = decideRunPrefix + "high-review <PLAN> <TARGET> <BASE>"
	highReviewDecisionCaller = ".claude/commands/_lib/high-review.md"
)
