// Subcommand relay-inputs reads the inputs of /relayreview's prompt phase from
// git's object database and origin/main's .claude/commands/_context.md
// "### Model families" table (docs/tasks/0154_relay_review/02_architecture.md
// sections 3.2-3.4).
//
// Usage: decide relay-inputs <HEAD>
//
//	HEAD   the branch's head commit, 40 lowercase hexadecimal digits
//
// Output, on standard output (wire format defined in internal/relayinputs):
//
//	OK v1
//	range <base40>..<head40>
//	kind <code|docs|instructions>                         (1 to 3 lines)
//	author record <model-id> <family> <series> <S12>..<E12>
//	author missing <commit40>
//	cross-check run <model-id> <family> <series> <S12>..<E12>
//	cross-check not-run <reason> <S12>..<E12>
//	scope-in <S12>..<E12> <location>
//	must-see <commit40>
//	changed <path>
//	nearby <path>                                         (at most 100 lines)
//	nearby-truncated <n>                                  (only when > 100)
//
// Contract:
//   - Inputs: git's object database and origin/main:.claude/commands/_context.md
//     only. No work-tree file, standard input, or os.Environ is read; no file
//     is written; no network is touched.
//   - Range: <base40> is the merge-base of Invocation.OriginMain and HEAD.
//   - Model families: origin/main:.claude/commands/_context.md's
//     "### Model families" table is validated fail-closed across the whole
//     table before any lookup; any model ID matching no row is emitted with
//     "unknown unknown".
//   - Record lines: "Implementation model:" lines (high_review.go) and
//     "Cross-check review:" / legacy "Fable review:" run and not-run lines
//     (review_records.go) are read from commits of origin/main..HEAD in
//     oldest-first topological order (--reverse --topo-order), validated with
//     the widened range checks (checkedRange). Every valid run or not-run
//     record is emitted regardless of role or validity decision. For a commit
//     carrying a valid run record, every "Cross-check scope: in" / legacy
//     "Fable scope: in" line in that commit is emitted as "scope-in"; scope
//     lines on not-run commits are omitted.
//   - Contentless commits: single-parent commits that are empty, change only
//     README.en.md, or only mark PR progress checkboxes in the PR's single
//     changed docs/tasks/*/03_implementation_plan.md (rule 1 of review-records'
//     cross-check mode). When two or more plan files change in the PR range, no
//     plan path is exempted and all plan changes count as contentful.
//   - author missing: every non-contentless commit in origin/main..HEAD not
//     covered by any valid "Implementation model:" range.
//   - must-see: every non-contentless commit in origin/main..HEAD that either
//     follows the last valid cross-check run record's END (HEAD ^END ^origin/main)
//     or lies in any valid cross-check not-run record's range.
//   - PR kinds: classified per changed path by first match of the table in
//     02_architecture.md section 3.4 (instructions, docs/tasks/*/_checks/ as code,
//     docs/ or *.md as docs, everything else as code). At least one changed
//     path is required.
//   - Nearby files: for each changed path still tracked at HEAD, every other
//     tracked file at HEAD in the same directory with the same path.Ext
//     extension, excluding all changed paths, sorted by byte order and capped
//     at 100 entries (excess count reported by nearby-truncated).
//   - Escaping: model IDs, scope-in locations, and changed/nearby paths are
//     escaped with relayinputs.EscapeValue so every entry stays on one line.
//   - Failure: there is no safe-side output. Bad arguments, any git error,
//     missing or malformed _context.md, or an empty changed-file set prints
//     "FAIL\n" to standard output, writes a diagnostic to standard error, and
//     exits 1.

package decide

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/isseis/yt2column/internal/relayinputs"
)

const (
	relayInputsArgCount     = 1
	relayInputsFailOut      = "FAIL\n"
	relayInputsStderrPrefix = "decide: relay-inputs: "
	maxNearbyFiles          = 100
)

var (
	crossCheckScopeInPrefixes = [][]byte{
		[]byte("Cross-check scope: in "),
		[]byte("Fable scope: in "),
	}
	errRelayNoChanges = errors.New("decide: no changed files in range")
)

func runRelayInputs(ctx context.Context, inv Invocation, args []string) (int, error) {
	out, err := evalRelayInputs(ctx, inv, args)
	if err != nil {
		_, _ = fmt.Fprintf(inv.Stderr, "%s%s\n", relayInputsStderrPrefix, errMsg(err))
		_, _ = fmt.Fprint(inv.Stdout, relayInputsFailOut)
		return exitFail, err
	}
	if _, err := inv.Stdout.Write(out); err != nil {
		_, _ = fmt.Fprintf(inv.Stderr, "%s%s\n", relayInputsStderrPrefix, errMsg(err))
		return exitFail, err
	}
	return exitOK, nil
}

func evalRelayInputs(ctx context.Context, inv Invocation, args []string) (out []byte, err error) {
	if len(args) != relayInputsArgCount || !isHex40(args[0]) {
		return nil, fmt.Errorf("%w: usage: decide relay-inputs <40-hex-HEAD>", errUsage)
	}
	head := args[0]

	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	s, err := loadBranch(ctx, inv, slot, head, "")
	if err != nil {
		return nil, err
	}
	mf, err := loadModelFamilies(ctx, s)
	if err != nil {
		return nil, err
	}

	changedRaw, err := listChangedPaths(ctx, s)
	if err != nil {
		return nil, err
	}
	if len(changedRaw) == 0 {
		return nil, errRelayNoChanges
	}

	s.plan = singleChangedPlanPath(changedRaw)
	kinds := classifyPRKinds(changedRaw)

	nearbyRaw, truncated, err := collectNearbyPaths(ctx, s, changedRaw)
	if err != nil {
		return nil, err
	}

	ordered, err := s.g.revList(ctx, "--reverse", "--topo-order", s.head, "^"+s.originMain)
	if err != nil {
		return nil, fmt.Errorf("%w: git rev-list of the branch failed", errGit)
	}

	recs, err := collectRelayRecords(ctx, s, mf, ordered)
	if err != nil {
		return nil, err
	}

	changed := make([]string, len(changedRaw))
	for i, p := range changedRaw {
		changed[i] = relayinputs.EscapeValue([]byte(p))
	}
	nearby := make([]string, len(nearbyRaw))
	for i, p := range nearbyRaw {
		nearby[i] = relayinputs.EscapeValue([]byte(p))
	}

	in := relayinputs.Inputs{
		Range:            relayinputs.CommitRange{Base: s.mergeBase, Head: s.head},
		Kinds:            kinds,
		Authors:          recs.authors,
		MissingAuthors:   recs.missingAuthors,
		CrossCheckRuns:   recs.ccRuns,
		CrossCheckNotRun: recs.ccNotRun,
		ScopeIns:         recs.scopeIns,
		MustSee:          recs.mustSee,
		Changed:          changed,
		Nearby:           nearby,
		NearbyTruncated:  truncated,
	}
	return relayinputs.FormatInputs(in)
}

func loadModelFamilies(ctx context.Context, s *rrState) (modelFamilies, error) {
	exists, mode, err := s.g.checkRegularFile(ctx, s.originMain, contextDocRepoPath)
	if err != nil {
		if errors.Is(err, errPlan) {
			return modelFamilies{}, fmt.Errorf("%w: origin/main:%s is not a regular file (mode %s)", errContextDoc, contextDocRepoPath, mode)
		}
		return modelFamilies{}, fmt.Errorf("%w: cannot read origin/main:%s", errContextDoc, contextDocRepoPath)
	}
	if !exists {
		return modelFamilies{}, fmt.Errorf("%w: cannot read origin/main:%s", errContextDoc, contextDocRepoPath)
	}
	contextDoc, err := s.g.catFileBlob(ctx, s.originMain, contextDocRepoPath)
	if err != nil {
		return modelFamilies{}, fmt.Errorf("%w: cannot read origin/main:%s", errContextDoc, contextDocRepoPath)
	}
	return parseModelFamilies(contextDoc)
}

func listChangedPaths(ctx context.Context, s *rrState) ([]string, error) {
	out, err := s.g.run(ctx, "diff-tree", "-r", "--name-only", "-z", "--no-commit-id", "--no-renames", "--ignore-submodules=none", s.mergeBase, s.head)
	if err != nil {
		return nil, fmt.Errorf("%w: git diff-tree failed", errGit)
	}
	raw := splitNullTerminated(out)
	paths := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, entry := range raw {
		p := string(entry)
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		paths = append(paths, p)
	}
	slices.Sort(paths)
	return paths, nil
}

// singleChangedPlanPath returns the one changed docs/tasks/*/03_implementation_plan.md
// path in the PR range, or "" when zero or two-or-more plan files changed.
func singleChangedPlanPath(changed []string) string {
	matched := ""
	for _, p := range changed {
		if !isPlanPath(p) {
			continue
		}
		if matched != "" {
			return ""
		}
		matched = p
	}
	return matched
}

func isTaskChecksPath(p string) bool {
	rest, ok := strings.CutPrefix(p, planPathPrefix)
	if !ok {
		return false
	}
	dir, tail, ok := strings.Cut(rest, "/")
	return ok && dir != "" && strings.HasPrefix(tail, "_checks/")
}

// classifyPRKind returns the PRKind of one repository-relative path by the
// first matching row of 02_architecture.md section 3.4.
func classifyPRKind(p string) relayinputs.PRKind {
	switch {
	case strings.HasPrefix(p, ".claude/"),
		strings.HasPrefix(p, ".agents/"),
		strings.HasPrefix(p, "docs/dev/conventions/"),
		p == "CLAUDE.md",
		p == "AGENTS.md":
		return relayinputs.PRKindInstructions
	case isTaskChecksPath(p):
		return relayinputs.PRKindCode
	case strings.HasPrefix(p, "docs/"),
		strings.HasSuffix(p, ".md"):
		return relayinputs.PRKindDocs
	default:
		return relayinputs.PRKindCode
	}
}

func classifyPRKinds(changed []string) []relayinputs.PRKind {
	has := map[relayinputs.PRKind]struct{}{}
	for _, p := range changed {
		has[classifyPRKind(p)] = struct{}{}
	}
	var out []relayinputs.PRKind
	for _, k := range []relayinputs.PRKind{
		relayinputs.PRKindCode,
		relayinputs.PRKindDocs,
		relayinputs.PRKindInstructions,
	} {
		if _, ok := has[k]; ok {
			out = append(out, k)
		}
	}
	return out
}

type dirExtKey struct {
	dir string
	ext string
}

// collectNearbyPaths selects tracked files at HEAD that share the directory
// and path.Ext extension of a changed file still present at HEAD, excluding
// all changed files, sorted and capped at maxNearbyFiles.
func collectNearbyPaths(ctx context.Context, s *rrState, changed []string) (nearby []string, truncated int, err error) {
	out, err := s.g.run(ctx, "ls-tree", "-r", "--name-only", "-z", "--full-tree", s.head)
	if err != nil {
		return nil, 0, fmt.Errorf("%w: git ls-tree HEAD failed", errGit)
	}
	trackedRaw := splitNullTerminated(out)
	trackedSet := make(map[string]struct{}, len(trackedRaw))
	byDirExt := map[dirExtKey][]string{}
	for _, entry := range trackedRaw {
		p := string(entry)
		trackedSet[p] = struct{}{}
		key := dirExtKey{dir: path.Dir(p), ext: path.Ext(p)}
		byDirExt[key] = append(byDirExt[key], p)
	}

	changedSet := make(map[string]struct{}, len(changed))
	for _, p := range changed {
		changedSet[p] = struct{}{}
	}

	nearbySet := map[string]struct{}{}
	seenKeys := map[dirExtKey]struct{}{}
	for _, p := range changed {
		if _, exists := trackedSet[p]; !exists {
			continue
		}
		key := dirExtKey{dir: path.Dir(p), ext: path.Ext(p)}
		if _, done := seenKeys[key]; done {
			continue
		}
		seenKeys[key] = struct{}{}
		for _, cand := range byDirExt[key] {
			if _, isChanged := changedSet[cand]; isChanged {
				continue
			}
			nearbySet[cand] = struct{}{}
		}
	}

	nearby = make([]string, 0, len(nearbySet))
	for p := range nearbySet {
		nearby = append(nearby, p)
	}
	slices.Sort(nearby)
	if len(nearby) > maxNearbyFiles {
		truncated = len(nearby) - maxNearbyFiles
		nearby = nearby[:maxNearbyFiles]
	}
	return nearby, truncated, nil
}

type relayRecordData struct {
	authors        []relayinputs.ModelRecord
	missingAuthors []string
	ccRuns         []relayinputs.ModelRecord
	ccNotRun       []relayinputs.CrossCheckNotRun
	scopeIns       []relayinputs.ScopeIn
	mustSee        []string
}

func collectRelayRecords(ctx context.Context, s *rrState, mf modelFamilies, ordered []string) (relayRecordData, error) {
	var (
		data          relayRecordData
		authorCovered = map[string]struct{}{}
		notRunCommits = map[string]struct{}{}
		lastRunEnd    string
	)

	for _, holder := range ordered {
		end, err := scanCommitRelayRecords(ctx, s, mf, holder, authorCovered, notRunCommits, &data)
		if err != nil {
			return relayRecordData{}, err
		}
		if end != "" {
			lastRunEnd = end
		}
	}

	afterLastRun := map[string]struct{}{}
	if lastRunEnd != "" {
		afterIDs, err := s.g.revList(ctx, s.head, "^"+lastRunEnd, "^"+s.originMain)
		if err != nil {
			return relayRecordData{}, fmt.Errorf("%w: git rev-list after last run failed", errGit)
		}
		afterLastRun = toSet(afterIDs)
	}

	missing, mustSee, err := collectUncoveredRelayCommits(ctx, s, ordered, authorCovered, afterLastRun, notRunCommits)
	if err != nil {
		return relayRecordData{}, err
	}
	data.missingAuthors = missing
	data.mustSee = mustSee
	return data, nil
}

func scanCommitRelayRecords(
	ctx context.Context,
	s *rrState,
	mf modelFamilies,
	holder string,
	authorCovered map[string]struct{},
	notRunCommits map[string]struct{},
	data *relayRecordData,
) (string, error) {
	cm, err := s.commit(ctx, holder)
	if err != nil {
		return "", err
	}
	var (
		lastRunEnd     string
		commitRunRange *relayinputs.ShortRange
	)
	for _, line := range cm.lines {
		if err := scanAuthorLine(ctx, s, mf, holder, line, authorCovered, &data.authors); err != nil {
			return "", err
		}
		end, runRange, err := scanCrossCheckLine(ctx, s, mf, holder, line, notRunCommits, &data.ccRuns, &data.ccNotRun)
		if err != nil {
			return "", err
		}
		if end != "" {
			lastRunEnd = end
			commitRunRange = runRange
		}
	}
	if commitRunRange != nil {
		for _, line := range cm.lines {
			if loc, ok := parseCrossCheckScopeIn(line); ok {
				data.scopeIns = append(data.scopeIns, relayinputs.ScopeIn{
					Range:    *commitRunRange,
					Location: relayinputs.EscapeValue(loc),
				})
			}
		}
	}
	return lastRunEnd, nil
}

func collectUncoveredRelayCommits(
	ctx context.Context,
	s *rrState,
	ordered []string,
	authorCovered map[string]struct{},
	afterLastRun map[string]struct{},
	notRunCommits map[string]struct{},
) ([]string, []string, error) {
	var missing, mustSee []string
	for _, c := range ordered {
		_, cov := authorCovered[c]
		_, inAfter := afterLastRun[c]
		_, inNotRun := notRunCommits[c]
		needAuthor := !cov
		needMustSee := inAfter || inNotRun
		if !needAuthor && !needMustSee {
			continue
		}
		cm, err := s.commit(ctx, c)
		if err != nil {
			return nil, nil, err
		}
		parent, single, err := cm.single()
		if err != nil {
			return nil, nil, err
		}
		if single {
			cl, err := s.contentless(ctx, c, parent)
			if err != nil {
				return nil, nil, err
			}
			if cl {
				continue
			}
		}
		if needAuthor {
			missing = append(missing, c)
		}
		if needMustSee {
			mustSee = append(mustSee, c)
		}
	}
	return missing, mustSee, nil
}

func scanAuthorLine(
	ctx context.Context,
	s *rrState,
	mf modelFamilies,
	holder string,
	line []byte,
	covered map[string]struct{},
	authors *[]relayinputs.ModelRecord,
) error {
	start12, end12, ids, ok := parseImplRecordLine(line)
	if !ok {
		return nil
	}
	start, end, valid, err := s.checkedRange(ctx, holder, start12, end12)
	if err != nil || !valid {
		return err
	}
	rangeIDs, err := s.rangeCommits(ctx, start, end)
	if err != nil {
		return err
	}
	for _, id := range rangeIDs {
		covered[id] = struct{}{}
	}
	sr := relayinputs.ShortRange{Start: start12, End: end12}
	for _, id := range ids {
		*authors = append(*authors, lookupModelRecord(mf, id, sr))
	}
	return nil
}

func scanCrossCheckLine(
	ctx context.Context,
	s *rrState,
	mf modelFamilies,
	holder string,
	line []byte,
	notRunCommits map[string]struct{},
	runs *[]relayinputs.ModelRecord,
	notRuns *[]relayinputs.CrossCheckNotRun,
) (lastRunEnd string, runRange *relayinputs.ShortRange, err error) {
	rec, ok := parseCrossCheckRecord(line)
	if !ok {
		return "", nil, nil
	}
	start, end, valid, err := s.checkedRange(ctx, holder, rec.start12, rec.end12)
	if err != nil || !valid {
		return "", nil, err
	}
	sr := relayinputs.ShortRange{Start: rec.start12, End: rec.end12}
	switch rec.kind {
	case recordRun:
		*runs = append(*runs, lookupModelRecord(mf, rec.model, sr))
		return end, &sr, nil
	case recordNotRun:
		*notRuns = append(*notRuns, relayinputs.CrossCheckNotRun{
			Reason: rec.reason,
			Range:  sr,
		})
		rangeIDs, err := s.rangeCommits(ctx, start, end)
		if err != nil {
			return "", nil, err
		}
		for _, id := range rangeIDs {
			notRunCommits[id] = struct{}{}
		}
		return "", nil, nil
	default:
		return "", nil, nil
	}
}

func lookupModelRecord(mf modelFamilies, modelID string, sr relayinputs.ShortRange) relayinputs.ModelRecord {
	fam, ser, known := mf.lookup(modelID)
	return relayinputs.ModelRecord{
		Model:  relayinputs.EscapeValue([]byte(modelID)),
		Known:  known,
		Family: fam,
		Series: ser,
		Range:  sr,
	}
}

// parseCrossCheckScopeIn parses:
//
//	Cross-check scope: in <location> (<criterion>)
//	Fable scope: in <location> (<criterion>)
//
// returning the raw <location> bytes when the line matches.
func parseCrossCheckScopeIn(line []byte) ([]byte, bool) {
	var rest []byte
	matched := false
	for _, prefix := range crossCheckScopeInPrefixes {
		if r, ok := bytes.CutPrefix(line, prefix); ok {
			rest = r
			matched = true
			break
		}
	}
	if !matched || !bytes.HasSuffix(rest, []byte(")")) {
		return nil, false
	}
	idx := bytes.LastIndex(rest, []byte(" ("))
	if idx <= 0 {
		return nil, false
	}
	loc := rest[:idx]
	if len(bytes.TrimSpace(loc)) == 0 || isASCIIEdgeSpace(loc[0]) || isASCIIEdgeSpace(loc[len(loc)-1]) {
		return nil, false
	}
	crit := rest[idx+2 : len(rest)-1]
	if !isScopeCriterion(crit) {
		return nil, false
	}
	return loc, true
}

func isASCIIEdgeSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

func isScopeCriterion(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}
