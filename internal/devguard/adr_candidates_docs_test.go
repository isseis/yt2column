//go:build test

package devguard

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// TestADRCorrectionCandidatesCallSite checks that the command documents pass
// the adr-candidates subcommand only the <path-file>s: every line of a
// backquote-fenced block that names a placeholder is the run, and every code
// span that names one is the name alone, since a path written into the run
// line would put the Fix agent's value on a command line. fixpr.md's Phase 3
// has the reading of the reference, the write-out of origin/main's launcher
// (without replace refs, so a replace ref cannot substitute another
// launcher), and the run on consecutive lines, names the reading in a code
// span too (the record before the Fix agent), and names _lib/decide-tool.md. A line that names
// no placeholder, or a block fenced otherwise, is out of its reach.
func TestADRCorrectionCandidatesCallSite(t *testing.T) {
	t.Parallel()
	for _, rel := range doctestutil.CommandDocs(t, repositoryRoot) {
		blockLines, spans := doctestutil.CodeTexts(doctestutil.ReadDoc(t, filepath.Join(repositoryRoot, rel)))
		for i, code := range slices.Concat(blockLines, spans) {
			if !strings.Contains(code, "<path-file>") && !strings.Contains(code, "<error-file>") {
				continue
			}
			inBlock := i < len(blockLines)
			switch {
			case inBlock && code == adrCandidatesRun:
			case !inBlock && slices.Contains(adrCandidatesNames, code):
			default:
				t.Errorf("%s has %q, which neither names a placeholder nor runs the adr-candidates subcommand", rel, code)
			}
		}
	}
	phase3 := doctestutil.RequireSection(t, "fixpr.md", doctestutil.ReadDoc(t, fixprPath), fixprPhase3)
	checkDecideCallSite(t, "fixpr.md's Phase 3", phase3, adrCandidatesRun)
	if _, spans := doctestutil.CodeTexts(phase3); !slices.Contains(spans, decideRef) {
		t.Errorf("fixpr.md's Phase 3 has no code span %q recording the reference before the Fix agent", decideRef)
	}
}

// adrCandidatesRun is the run of the adr-candidates subcommand on the
// <path-file>s. fixpr.md records origin/main's commit with decideRef before
// the Fix agent runs and reads it again with the same line just before the
// write-out, which writes out the launcher by the recorded commit ID
// (<origin-main-commit>), not by the reference, so an agent that moves the
// reference cannot choose the tool that judges its items.
const adrCandidatesRun = decideRunPrefix + "adr-candidates <path-file>... 2> <error-file>"

// adrCandidatesNames are the code spans that only name the placeholders of
// the adr-candidates run.
var adrCandidatesNames = []string{"<path-file>", "<error-file>"}
