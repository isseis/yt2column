package decide

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	modeMergeGate = "merge-gate"
	mergeGateArgs = 4
	// maxMergeGateCommits and maxMergeGatePlaces bound what a REVIEW hands
	// the worker; past either, merge-gate prints WHOLE.
	maxMergeGateCommits = 50
	maxMergeGatePlaces  = 200
)

// mergeGateMark is the line the merge gate writes in its record commit.
var mergeGateMark = []byte("Cross-check review: merge-gate")

// rrMergeGate runs the merge-gate mode: LAST_REVIEWED, HEAD, PLAN (an empty
// value reads as no PLAN), and SIDE, all four required.
func rrMergeGate(ctx context.Context, inv Invocation, args []string) (out string, err error) {
	if len(args) != mergeGateArgs {
		return "", fmt.Errorf("%w: merge-gate expects 4 arguments, got %d", errUsage, len(args))
	}
	last, head, plan := args[0], args[1], args[2]
	sd, ok := parseSide(args[3])
	if !ok {
		return "", fmt.Errorf("%w: SIDE is neither heavy nor light", errUsage)
	}
	if last != lastReviewedNone && !isHex40(last) {
		return "", fmt.Errorf("%w: LAST_REVIEWED is neither none nor 40 hexadecimal characters", errUsage)
	}
	if !isHex40(head) {
		return "", fmt.Errorf("%w: HEAD is not 40 hexadecimal characters", errUsage)
	}
	if err := validateOptionalPlan(plan); err != nil {
		return "", err
	}
	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	s, err := loadBranch(ctx, inv, slot, head, plan)
	if err != nil {
		return "", err
	}
	defer s.closeInto(&err)
	pats, err := s.loadHarnessPatterns(ctx)
	if err != nil {
		return "", err
	}
	judged, err := s.judgedSince(ctx, last)
	if err != nil {
		return "", err
	}
	unseen, err := s.unseenCommits(ctx, judged, seenRule{coverage: true, pats: pats, side: sd})
	if err != nil {
		return "", err
	}
	if len(unseen) == 0 {
		return "SKIP none\n", nil
	}
	own, err := s.ownMergeGateFixes(ctx, pats, sd)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(unseen, func(id string) bool { _, ok := own[id]; return !ok }) {
		return "SKIP own-fixes\n", nil
	}
	return s.mergeGateTargets(ctx, unseen, pats, sd)
}

// ownMergeGateFixes returns the commits inside the range of a "Merge gate
// fixes: S..E" line of a branch commit H that holds the merge-gate mark,
// whose S is the END of a cross-check run record of H that coverage counts
// at sd (its model accepted, its range passing the checks), and whose range
// passes the checks of a seen-range line under the widened START check.
func (s *rrState) ownMergeGateFixes(ctx context.Context, pats rrPatterns, sd side) (map[string]struct{}, error) {
	own := map[string]struct{}{}
	for _, holder := range s.branchList {
		c, err := s.commit(ctx, holder)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(c.lines, func(l []byte) bool { return bytes.Equal(l, mergeGateMark) }) {
			continue
		}
		runEnds := map[string]struct{}{}
		for _, line := range c.lines {
			rec, ok := parseCrossCheckRecord(line)
			if !ok || rec.kind != recordRun || !pats.runRecordAccepted(rec.model, sd) {
				continue
			}
			_, _, ok, err := s.checkedRange(ctx, holder, rec.start12, rec.end12)
			if err != nil {
				return nil, err
			}
			if ok {
				runEnds[rec.end12] = struct{}{}
			}
		}
		for _, line := range c.lines {
			kind, start12, end12, ok := parseFixRangeLine(line)
			if !ok || kind != fixRangeMergeGate {
				continue
			}
			if _, ok := runEnds[start12]; !ok {
				continue
			}
			if err := s.addRange(ctx, holder, start12, end12, own); err != nil {
				return nil, err
			}
		}
	}
	return own, nil
}

// mergeGateTargets prints REVIEW or WHOLE for the unseen commits (not all
// the merge gate's own fixes). Contract:
//   - The record START is the first parent of the oldest unseen commit in
//     git rev-list --reverse --topo-order; when a merge commit lies between
//     it and HEAD (or the parent is neither the merge-base nor a branch
//     commit), START is the merge-base and the form is "commits", and the
//     commit lines start from the oldest branch commit outside every counted
//     record range, whatever LAST_REVIEWED is.
//   - commit lines are the single-parent branch commits from there to HEAD;
//     resolution and reference lines are the asked merge commits from START
//     to HEAD whose merge differs from their tree, and whose merge-reference
//     finds places; no line names main's commits.
//   - WHOLE, with only the resolution and reference lines of every asked
//     merge commit of the branch, when an unseen commit or a merge commit
//     from START to HEAD is unconfirmable, or the commit lines pass 50 or
//     the places pass 200.
func (s *rrState) mergeGateTargets(ctx context.Context, unseen []string, pats rrPatterns, sd side) (string, error) {
	ordered, err := s.g.revList(ctx, "--reverse", "--topo-order", s.head, "^"+s.originMain)
	if err != nil {
		return "", err
	}
	unseenSet := toSet(unseen)
	oldest := slices.IndexFunc(ordered, func(id string) bool { _, ok := unseenSet[id]; return ok })
	if oldest < 0 {
		return "", fmt.Errorf("%w: an unseen commit is not on the branch", errGit)
	}
	// An unseen merge commit lies after START, so the commits form below
	// meets every unseen unconfirmable merge commit too.
	start, form, from, err := s.mergeGateStart(ctx, ordered, oldest, pats, sd)
	if err != nil {
		return "", err
	}
	var lines []string
	commits, places := 0, 0
	for i, id := range ordered {
		c, err := s.commit(ctx, id)
		if err != nil {
			return "", err
		}
		_, single, err := c.single()
		if err != nil {
			return "", err
		}
		if single {
			if i >= from {
				lines = append(lines, "commit "+id)
				commits++
			}
			continue
		}
		if form != formCommits {
			// No merge commit lies between START and HEAD, so a merge
			// before START is not classified.
			continue
		}
		v, err := s.classifyMerge(ctx, id)
		if err != nil {
			return "", err
		}
		if v.kind == mergeUnconfirmable {
			return s.mergeGateWhole(ctx, ordered)
		}
		lines = append(lines, mergeLines(id, v)...)
		places += v.places
	}
	if commits > maxMergeGateCommits || places > maxMergeGatePlaces {
		return s.mergeGateWhole(ctx, ordered)
	}
	return "REVIEW " + start + " " + strconv.Itoa(len(lines)) + " " + form + "\n" + joinLines(lines), nil
}

// The forms of a REVIEW: START..HEAD holds no merge commit (range), or does
// (commits).
const (
	formRange   = "range"
	formCommits = "commits"
)

// mergeGateStart returns the record START, the form, and the index in
// ordered from which the commit lines start (mergeGateTargets' contract).
func (s *rrState) mergeGateStart(ctx context.Context, ordered []string, oldest int, pats rrPatterns, sd side) (start, form string, from int, err error) {
	c, err := s.commit(ctx, ordered[oldest])
	if err != nil {
		return "", "", 0, err
	}
	parentOK := len(c.parents) > 0 && (c.parents[0] == s.mergeBase || s.inBranch(c.parents[0]))
	if parentOK {
		// A commit is a merge here by the tool's own reading (rrCommit.single),
		// as in the loop of mergeGateTargets, never by git rev-list --merges,
		// which can read one parent where the headers name two.
		after, err := s.g.revList(ctx, s.head, "^"+c.parents[0], "^"+s.originMain)
		if err != nil {
			return "", "", 0, err
		}
		linear := true
		for _, id := range after {
			ac, err := s.commit(ctx, id)
			if err != nil {
				return "", "", 0, err
			}
			_, single, err := ac.single()
			if err != nil {
				return "", "", 0, err
			}
			if !single {
				linear = false
				break
			}
		}
		if linear {
			return c.parents[0], formRange, oldest, nil
		}
	}
	ranges, err := s.seenCommits(ctx)
	if err != nil {
		return "", "", 0, err
	}
	if err := s.addCountedCrossCheck(ctx, pats, sd, ranges); err != nil {
		return "", "", 0, err
	}
	from = slices.IndexFunc(ordered, func(id string) bool { _, ok := ranges[id]; return !ok })
	if from < 0 {
		from = len(ordered)
	}
	return s.mergeBase, formCommits, from, nil
}

// mergeGateWhole prints WHOLE with the resolution and reference lines of
// every asked merge commit of the branch, in ordered's order.
func (s *rrState) mergeGateWhole(ctx context.Context, ordered []string) (string, error) {
	var lines []string
	for _, id := range ordered {
		v, isMerge, err := s.mergeVerdictOf(ctx, id)
		if err != nil {
			return "", err
		}
		if isMerge {
			lines = append(lines, mergeLines(id, v)...)
		}
	}
	return "WHOLE " + s.mergeBase + " " + strconv.Itoa(len(lines)) + "\n" + joinLines(lines), nil
}

// mergeVerdictOf returns, for a commit with other than one parent, its
// verdict and true; for a commit with one parent, false.
func (s *rrState) mergeVerdictOf(ctx context.Context, id string) (mergeVerdict, bool, error) {
	c, err := s.commit(ctx, id)
	if err != nil {
		return mergeVerdict{}, false, err
	}
	if _, single, err := c.single(); err != nil || single {
		return mergeVerdict{}, false, err
	}
	v, err := s.classifyMerge(ctx, id)
	return v, true, err
}

// mergeLines are the lines of a merge commit: resolution when its merge is
// known to differ from its tree (an asked one, or an unconfirmable one whose
// merge-reference failed after the merge computation), then reference when
// it is asked and merge-reference finds a place.
func mergeLines(id string, v mergeVerdict) []string {
	var lines []string
	if v.resolution {
		lines = append(lines, "resolution "+id)
	}
	if v.kind == mergeAsked && v.places > 0 {
		lines = append(lines, "reference "+id)
	}
	return lines
}

// joinLines joins lines, each ended by a newline.
func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}
