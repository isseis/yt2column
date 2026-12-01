//go:build test

package devguard

import (
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// Paths from this package to the procedure documents whose documentation
// guard command this task routes through the make target.
const (
	simpleProcessPath   = "../../.claude/commands/_lib/simple-process.md"
	fixprguardGuidePath = "../../docs/dev/guides/fixprguard_guide.md"
)

// docGuardCommand is the code span each place must carry to run the
// documentation guards without assembling the command.
const docGuardCommand = "`make doc-guard`"

// blockFrom returns the lines of section from the first line whose start is
// prefix, up to the first later line where end reports true. It returns false
// when section has no such line. The package's itemSection helper cannot
// express these markers: it matches at any character rather than at a line
// start, fails the test instead of reporting a missing place, and cannot end
// an item at a line matching a predicate.
func blockFrom(section, prefix string, end func(line string) bool) (string, bool) {
	lines := strings.Split(section, "\n")
	start := -1
	for i, line := range lines {
		if start < 0 {
			if strings.HasPrefix(line, prefix) {
				start = i
			}
			continue
		}
		if end(line) {
			return strings.Join(lines[start:i], "\n"), true
		}
	}
	if start < 0 {
		return "", false
	}
	return strings.Join(lines[start:], "\n"), true
}

// numberedItem reports whether line starts a numbered list item at the first
// column.
func numberedItem(line string) bool {
	digits := 0
	for digits < len(line) && line[digits] >= '0' && line[digits] <= '9' {
		digits++
	}
	return digits > 0 && strings.HasPrefix(line[digits:], ". ")
}

// paragraphStart reports whether line starts a non-empty paragraph at the
// first column.
func paragraphStart(line string) bool {
	return line != "" && line[0] != ' ' && line[0] != '\t'
}

// handoffChecks returns the CHECKS item of task-pr-handoff.md.
func handoffChecks(doc string) (string, bool) {
	section := doctestutil.SectionByHeading(doc, "## Inputs the calling command must supply")
	return blockFrom(section, "- **CHECKS**", func(line string) bool {
		return strings.HasPrefix(line, "- **")
	})
}

// simpleProcessReturnStep returns step 7 of the return commit in
// simple-process.md.
func simpleProcessReturnStep(doc string) (string, bool) {
	section := doctestutil.SectionByHeading(doc, "## Returning to the full process")
	_, after, found := strings.Cut(section, "**The return commit.**")
	if !found {
		return "", false
	}
	return blockFrom(after, "7. ", func(line string) bool {
		return numberedItem(line) || paragraphStart(line)
	})
}

// fixprguardReviewerItem returns the first line of the reviewer-list item in
// fixprguard_guide.md.
func fixprguardReviewerItem(doc string) (string, bool) {
	section := doctestutil.SectionByHeading(doc, "## 9. ツールを変更する場合")
	return blockFrom(section, "- 自動レビュアーを一覧に加えるとき", func(string) bool {
		return true
	})
}

// TestDocGuardCommandsUseMakeTarget checks that the three procedure places
// that run the documentation guards write the make target, so their flags and
// package list cannot drift from the Makefile's.
func TestDocGuardCommandsUseMakeTarget(t *testing.T) {
	t.Parallel()
	for _, place := range []struct {
		name string
		path string
		find func(doc string) (string, bool)
	}{
		{"task-pr-handoff CHECKS", handoffPath, handoffChecks},
		{"simple-process return step", simpleProcessPath, simpleProcessReturnStep},
		{"fixprguard guide reviewer list", fixprguardGuidePath, fixprguardReviewerItem},
	} {
		t.Run(place.name, func(t *testing.T) {
			t.Parallel()
			doc := doctestutil.ReadDoc(t, place.path)
			item, ok := place.find(doc)
			if !ok {
				t.Fatalf("%s: the marked place was not found", place.path)
			}
			if !strings.Contains(item, docGuardCommand) {
				t.Errorf("%s: the marked place does not write %s:\n%s", place.path, docGuardCommand, item)
			}
		})
	}
}
