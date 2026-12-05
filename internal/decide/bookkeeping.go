package decide

// The bookkeeping commits the coverage mode counts as seen: the commits of
// /runpr's PRE_MERGE that record a review in the task documents and change
// nothing else. The rule is the coverage mode's contract in
// review_records.go; the line kinds come from planmarker.ReadTaskDoc, which
// holds the task documents' Japanese literals.

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/isseis/yt2column/internal/planmarker"
	"github.com/isseis/yt2column/internal/tasknaming"
)

// taskDocNames are the task documents a bookkeeping commit may change.
var taskDocNames = []string{"01_requirements.md", "02_architecture.md", "03_implementation_plan.md"}

var (
	draftCell    = []byte("`draft`")
	approvedCell = []byte("`approved`")
	noneCell     = []byte("-")
)

// isTaskDocPath reports whether p is docs/tasks/<task-dir>/<name> for one of
// taskDocNames, the task directory one path element of the task directory
// form (tasknaming.ParseTaskDir).
func isTaskDocPath(p string) bool {
	rest, ok := strings.CutPrefix(p, planPathPrefix)
	if !ok {
		return false
	}
	dir, name, ok := strings.Cut(rest, "/")
	if !ok {
		return false
	}
	if _, ok := tasknaming.ParseTaskDir(dir); !ok {
		return false
	}
	return slices.Contains(taskDocNames, name)
}

// bookkeepingCommits returns the commits of the branch coverage counts as
// bookkeeping commits. Walking from HEAD down the first parents, every
// commit is a single-parent branch commit that is empty, a plan checkbox
// commit, or of a bookkeeping shape (bookkeepingDocs); the walk stops at the
// first other commit, so a bookkeeping shape before any other commit does
// not count. A commit of a bookkeeping shape counts only when every document
// it changes is also changed by another single-parent branch commit that is
// not of a bookkeeping shape: a review is recorded only for a document the
// PR touched.
func (s *rrState) bookkeepingCommits(ctx context.Context) (map[string]struct{}, error) {
	shapes := map[string][]string{}
	for c := s.head; s.inBranch(c); {
		cm, err := s.commit(ctx, c)
		if err != nil {
			return nil, err
		}
		parent, single, err := cm.single()
		if err != nil {
			return nil, err
		}
		if !single {
			break
		}
		known, err := s.knownSeenSingle(ctx, c, parent)
		if err != nil {
			return nil, err
		}
		if !known {
			paths, ok, err := s.bookkeepingDocs(ctx, c, parent)
			if err != nil {
				return nil, err
			}
			if !ok {
				break
			}
			shapes[c] = paths
		}
		c = parent
	}
	if len(shapes) == 0 {
		return nil, nil
	}
	touched, err := s.touchedDocs(ctx, shapes)
	if err != nil {
		return nil, err
	}
	counted := map[string]struct{}{}
	for c, paths := range shapes {
		all := true
		for _, p := range paths {
			if _, ok := touched[p]; !ok {
				all = false
				break
			}
		}
		if all {
			counted[c] = struct{}{}
		}
	}
	return counted, nil
}

// touchedDocs returns the documents shapes names that a single-parent branch
// commit changes, other than those of shapes, a commit itself of a
// bookkeeping shape, and an empty or plan checkbox commit: a commit that
// records or marks touches no document.
func (s *rrState) touchedDocs(ctx context.Context, shapes map[string][]string) (map[string]struct{}, error) {
	wanted := map[string]struct{}{}
	for _, paths := range shapes {
		for _, p := range paths {
			wanted[p] = struct{}{}
		}
	}
	touched := map[string]struct{}{}
	for _, id := range s.branchList {
		if _, ok := shapes[id]; ok {
			continue
		}
		c, err := s.commit(ctx, id)
		if err != nil {
			return nil, err
		}
		parent, single, err := c.single()
		if err != nil {
			return nil, err
		}
		if !single {
			continue
		}
		changed, err := s.changedPaths(ctx, id, parent)
		if err != nil {
			return nil, err
		}
		var hits []string
		for _, p := range changed {
			if _, ok := wanted[p]; ok {
				hits = append(hits, p)
			}
		}
		if len(hits) == 0 {
			continue
		}
		known, err := s.knownSeenSingle(ctx, id, parent)
		if err != nil {
			return nil, err
		}
		if known {
			continue
		}
		_, shaped, err := s.bookkeepingDocs(ctx, id, parent)
		if err != nil {
			return nil, err
		}
		if shaped {
			continue
		}
		for _, p := range hits {
			touched[p] = struct{}{}
		}
	}
	return touched, nil
}

// changedPaths returns the paths commit id changes against parent.
func (s *rrState) changedPaths(ctx context.Context, id, parent string) ([]string, error) {
	out, err := s.g.run(ctx, append(append([]string{}, diffTreeArgs...), "-z", "--name-only", parent, id)...)
	if err != nil {
		return nil, fmt.Errorf("%w: git diff-tree failed", errGit)
	}
	var paths []string
	for _, p := range splitNullTerminated(out) {
		paths = append(paths, string(p))
	}
	return paths, nil
}

// bookkeepingDocs reports whether commit id, with parent, is of a
// bookkeeping shape, and returns the documents it changes: it changes only
// task documents (isTaskDocPath), each a regular file modified in place,
// each only by docBookkept's rule.
func (s *rrState) bookkeepingDocs(ctx context.Context, id, parent string) ([]string, bool, error) {
	out, err := s.g.run(ctx, append(append([]string{}, diffTreeArgs...), "-z", "--no-abbrev", parent, id)...)
	if err != nil {
		return nil, false, fmt.Errorf("%w: git diff-tree failed", errGit)
	}
	entries := splitNullTerminated(out)
	if len(entries) == 0 || len(entries)%2 != 0 {
		return nil, false, nil
	}
	var paths []string
	for i := 0; i < len(entries); i += 2 {
		path := string(entries[i+1])
		if !isModifiedRegularMeta(entries[i]) || !isTaskDocPath(path) {
			return nil, false, nil
		}
		paths = append(paths, path)
	}
	for _, path := range paths {
		ok, err := s.docBookkept(ctx, id, parent, path)
		if err != nil || !ok {
			return nil, false, err
		}
	}
	return paths, true, nil
}

// docBookkept reports whether the document at path changes from parent to
// id only in its bookkeeping lines, and, for PLAN, its PR progress
// checkboxes (planMarked's in-place markings).
func (s *rrState) docBookkept(ctx context.Context, id, parent, path string) (bool, error) {
	before, err := s.g.catFileBlob(ctx, parent, path)
	if err != nil {
		return false, err
	}
	after, err := s.g.catFileBlob(ctx, id, path)
	if err != nil {
		return false, err
	}
	b, errB := planmarker.ReadTaskDoc(before)
	a, errA := planmarker.ReadTaskDoc(after)
	if errB != nil || errA != nil {
		return false, nil
	}
	var marked func(i int) bool
	if s.plan != "" && path == s.plan {
		pb, okB, err := s.readPlanLines(ctx, parent)
		if err != nil {
			return false, err
		}
		pa, okA, err := s.readPlanLines(ctx, id)
		if err != nil {
			return false, err
		}
		if okB && okA {
			marked = func(i int) bool {
				if i >= len(pb) || i >= len(pa) {
					return false
				}
				// The line ends were compared by lineChangeOf, and no heading
				// changed, so the regions before and after agree.
				x, y := pb[i], pa[i]
				return x.region != regionOther && markedLine(x.text, y.text)
			}
		}
	}
	return linesBookkept(b, a, marked), nil
}

// linesBookkept compares a task document's lines before (b) and after (a) a
// commit by the bookkeeping rule. marked, when not nil, reports whether the
// line at an index changes by a PR progress checkbox marking.
//
// A line kept in place may change only so:
//   - the Status row from `draft` to `approved`;
//   - the Review date row to a YYYY-MM-DD date, the Reviewer row to a login,
//     and the Comments row to "-", each only when the Status row changes;
//   - a change history line by filling its not-yet-filled PR number marker;
//   - a line marked carries a checkbox marking.
//
// Its line end never changes. After the last line, nothing may be added when
// the Status row does not change. When it changes, exactly one of these must
// be added: for a document with a change history, one approval line with a PR
// number at its end; for a document without one whose Comments was "-", blank
// lines, the change history heading, blank lines, and one approval line with
// a PR number.
func linesBookkept(b, a []planmarker.DocLine, marked func(int) bool) bool {
	if len(a) < len(b) {
		return false
	}
	var statusChanged, tied bool
	for i := range b {
		if bytes.Equal(b[i].Text, a[i].Text) {
			continue
		}
		change, ok := lineChangeOf(b[i], a[i], marked != nil && marked(i))
		if !ok {
			return false
		}
		statusChanged = statusChanged || change == changeStatus
		tied = tied || change == changeTied
	}
	if tied && !statusChanged {
		return false
	}
	added := a[len(b):]
	// A document without a change history gets one with its first status
	// transition (the migration rule), so its approval always creates it, and
	// only over a Comments of "-": a Comments of another value would be
	// migrated into it, or lost.
	if statusChanged && !hasHistory(b) {
		return commentsNone(b) && createdHistory(added)
	}
	if !statusChanged {
		return len(added) == 0
	}
	// A status transition appends one line to the change history, so an
	// approval appends its approval line. The line before the appended lines
	// kept its line end above, so it already ended with a newline.
	return len(added) == 1 && filledApproval(added[0])
}

// lineChange is what a bookkeeping change of one line kept in place is.
type lineChange int

const (
	// changeOther is a change that needs nothing else: a filled marker or a
	// checkbox marking.
	changeOther lineChange = iota
	// changeStatus is the Status row from `draft` to `approved`.
	changeStatus
	// changeTied is a change of the Review date, Reviewer, or Comments row,
	// allowed only with changeStatus.
	changeTied
)

// lineChangeOf classifies the change of the line x into y, which differ, by
// linesBookkept's rule; marked reports a checkbox marking of the plan. ok is
// false when the change is not a bookkeeping change.
func lineChangeOf(x, y planmarker.DocLine, marked bool) (lineChange, bool) {
	if x.Kind != y.Kind || !bytes.Equal(x.End(), y.End()) {
		return changeOther, false
	}
	bc, _ := x.Cell()
	ac, _ := y.Cell()
	switch x.Kind {
	case planmarker.DocLineStatusRow:
		return changeStatus, bytes.Equal(bc, draftCell) && bytes.Equal(ac, approvedCell)
	case planmarker.DocLineReviewDateRow:
		return changeTied, planmarker.IsReviewDate(ac)
	case planmarker.DocLineReviewerRow:
		return changeTied, planmarker.IsLogin(ac)
	case planmarker.DocLineCommentsRow:
		return changeTied, bytes.Equal(ac, noneCell)
	case planmarker.DocLineApproval, planmarker.DocLineHistoryOther:
		return changeOther, planmarker.MarkerFilled(x.Text, y.Text)
	default:
		return changeOther, marked
	}
}

func hasHistory(lines []planmarker.DocLine) bool {
	for _, l := range lines {
		if l.Kind == planmarker.DocLineHistoryHeading {
			return true
		}
	}
	return false
}

func commentsNone(lines []planmarker.DocLine) bool {
	for _, l := range lines {
		if l.Kind == planmarker.DocLineCommentsRow {
			cell, _ := l.Cell()
			return bytes.Equal(cell, noneCell)
		}
	}
	return false
}

func filledApproval(l planmarker.DocLine) bool {
	return l.Kind == planmarker.DocLineApproval && !l.Unfilled()
}

// createdHistory reports whether added is blank lines, the change history
// heading, blank lines, and one approval line with a PR number, in that order.
func createdHistory(added []planmarker.DocLine) bool {
	i := 0
	for i < len(added) && len(added[i].Body()) == 0 {
		i++
	}
	if i >= len(added) || added[i].Kind != planmarker.DocLineHistoryHeading {
		return false
	}
	i++
	for i < len(added) && len(added[i].Body()) == 0 {
		i++
	}
	return i == len(added)-1 && filledApproval(added[i])
}
