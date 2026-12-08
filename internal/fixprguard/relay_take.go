package fixprguard

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"

	"github.com/isseis/yt2column/internal/gitstate"
	"github.com/isseis/yt2column/internal/relayinputs"
)

const (
	// maxRelayPromptBytes caps the prompt file read back: the material is at
	// most maxTextFileBytes and the parts the tool writes are a few KiB, so a
	// larger file was not written by relay-prompt.
	maxRelayPromptBytes = 4 * maxTextFileBytes
	// gitDirElement is the path element no location may hold, in any ASCII
	// case (a crafted tree can hold one at any depth).
	gitDirElement = ".git"
)

// RelayCheckResult is relay-check's output: the PR number and its head.
type RelayCheckResult struct {
	Protocol int    `json:"protocol"`
	PR       int    `json:"pr"`
	Head     string `json:"head"`
}

// RelayCheck checks the PR argument and the conditions a relay review starts
// from: the PR on GitHub (relayPRConditions), the branch and HEAD against the
// PR (ErrWrongBranch, ErrHeadDrift), and a clean work tree
// (ErrDirtyWorkTree). It writes nothing.
func (w *Worktree) RelayCheck(ctx context.Context, gh *GitHub, arg RelayPRArg) (RelayCheckResult, error) {
	pr, err := gh.relayPRConditions(ctx, arg)
	if err != nil {
		return RelayCheckResult{}, err
	}
	head, err := w.checkLocalAgainstPR(ctx, pr)
	if err != nil {
		return RelayCheckResult{}, err
	}
	if err := w.CheckClean(ctx); err != nil {
		return RelayCheckResult{}, err
	}
	return RelayCheckResult{Protocol: Protocol, PR: pr.number.n, Head: head}, nil
}

// RelayTakeRequest is relay-take's input.
type RelayTakeRequest struct {
	PR    RelayPRArg
	Token RelayToken
	// FindingsOut is a new path in the session's scratchpad for the findings
	// file; a file or link already there stops the take.
	FindingsOut string
}

// TakeResult is relay-take's output. Of the result file it holds only the
// header's model and family and the findings' locations and severities,
// whose forms the check confirmed; the findings' text goes to the findings
// file only.
type TakeResult struct {
	Protocol      int                `json:"protocol"`
	PR            int                `json:"pr"`
	PromptHead    string             `json:"promptHead"`
	PromptCreated string             `json:"promptCreated"`
	Model         string             `json:"model"`
	Family        relayinputs.Family `json:"family"`
	// FamilyDiffers reports a declared family other than the one the user
	// chose in the prompt phase.
	FamilyDiffers bool `json:"familyDiffers"`
	// PerspectiveChanged reports whether the prompt changed its perspective.
	PerspectiveChanged bool           `json:"perspectiveChanged"`
	Author             Comparison     `json:"author"`
	CrossCheck         Comparison     `json:"crossCheck"`
	AuthorSeries       Comparison     `json:"authorSeries"`
	CrossSeries        Comparison     `json:"crossCheckSeries"`
	Findings           []FindingIndex `json:"findings"`
	Malformed          []int          `json:"malformed"`
	FindingsFile       string         `json:"findingsFile"`
	ResultDigest       string         `json:"resultDigest"`
}

// relayGitStateStop sorts a difference of the git state for a relay
// subcommand: the branch alone is ErrWrongBranch, HEAD or the push target
// alone is ErrHeadDrift, and any other part, alone or with these, stays a
// git-state-changed stop. Errors that are not a GitStateError pass through.
func relayGitStateStop(err error) error {
	stateErr, ok := errors.AsType[*GitStateError](err)
	if !ok {
		return err
	}
	switch {
	case slices.Equal(stateErr.Parts, []string{PartBranch}):
		return fmt.Errorf("%w: branch", ErrWrongBranch)
	case len(stateErr.Parts) > 0 && !slices.ContainsFunc(stateErr.Parts, func(p string) bool { return p != PartHead && p != PartRemote }):
		return fmt.Errorf("%w: %s", ErrHeadDrift, strings.Join(stateErr.Parts, ","))
	default:
		return err
	}
}

// RelayTake checks the result file of a relay review and writes the findings
// file. Contract: the checks run in this order, and the first that fails
// stops the take with nothing judged or written but the stop record:
//  1. the git state against the token's baseline, with the state outside it
//     compared right after the files CheckState reads and before the branch,
//     HEAD, and the push target (relayGitStateStop sorts a difference), then
//     the work tree (ErrDirtyWorkTree); no gh runs and no handoff file is
//     read before this, so a rewritten configuration launches no git and a
//     reviewer cannot pass a state change off as a rewritten prompt;
//  2. build/ and the two handoff files exist and are regular files
//     (ErrMissingFile, ErrNotRegular);
//  3. the prompt file's digest is the token's, and its value section reads
//     back (ErrPromptChanged);
//  4. the PR on GitHub (relayPRConditions), the PR's head branch against the
//     checked-out branch (ErrWrongBranch), its head commit against the
//     prompt's head (ErrHeadDrift), and its URL against the prompt's
//     (ErrInvalidInput);
//  5. the locations, read with the git state compared with the baseline
//     again (as in 1) and the work tree checked clean again after them,
//     and the result file (checkRelayResult);
//  6. the findings file is created new (ErrNotRegular when the path is
//     taken).
func (w *Worktree) RelayTake(ctx context.Context, gh *GitHub, req RelayTakeRequest) (TakeResult, error) {
	if !req.PR.number.usable() || !req.Token.usable() || req.FindingsOut == "" {
		return TakeResult{}, fmt.Errorf("%w: relay take request", ErrInvalidInput)
	}
	base := req.Token.Baseline()
	if err := base.requireKind(baselineRelay); err != nil {
		return TakeResult{}, err
	}
	id := req.Token.PromptID()
	checkState := func() error {
		if _, err := w.compareRelayState(ctx, req.Token, headRule{kind: headIsCommit, commit: base.head}, checkWithRemote); err != nil {
			return err
		}
		return w.CheckClean(ctx)
	}
	if err := checkState(); err != nil {
		return TakeResult{}, err
	}
	promptData, resultData, err := w.readRelayFiles(req.PR.number, id)
	if err != nil {
		return TakeResult{}, err
	}
	values, err := relayPromptValues(promptData, req.Token)
	if err != nil {
		return TakeResult{}, err
	}
	pr, err := relayPRCheck(ctx, gh, req.PR, base, values, values.rng.Head)
	if err != nil {
		return TakeResult{}, err
	}
	loc, err := w.relayLocations(ctx, values.rng)
	if err != nil {
		return TakeResult{}, err
	}
	// CheckClean alone misses a switch to another clean branch or HEAD while
	// gh ran, so the whole state is compared again before the result is
	// judged against the locations read from it.
	if err := checkState(); err != nil {
		return TakeResult{}, err
	}
	result, err := checkRelayResult(resultData, values, loc)
	if err != nil {
		return TakeResult{}, err
	}
	findings, err := formatRelayFindings(result, w.rand)
	if err != nil {
		return TakeResult{}, err
	}
	if err := createNewFile(req.FindingsOut, findings); err != nil {
		return TakeResult{}, err
	}
	return takeResultOf(pr, values, result, req.FindingsOut, resultData), nil
}

// relayPRCheck reads the PR from GitHub (relayPRConditions) and checks it
// against the prompt: its head branch is the baseline's (ErrWrongBranch), its
// head commit is wantHead (ErrHeadDrift), and its URL is the prompt's
// (ErrInvalidInput). The caller has compared the git state, so the
// checked-out branch is the baseline's; it compares the state again after
// this, as gh may have waited long.
func relayPRCheck(ctx context.Context, gh *GitHub, arg RelayPRArg, base Baseline, values relayValues, wantHead string) (relayPR, error) {
	pr, err := gh.relayPRConditions(ctx, arg)
	if err != nil {
		return relayPR{}, err
	}
	if digestString(pr.headBranch) != base.branch {
		return relayPR{}, ErrWrongBranch
	}
	if pr.headOID != wantHead {
		return relayPR{}, ErrHeadDrift
	}
	// The prompt was made for this PR: its URL is built the same way from
	// the repository and the number, whether the PR was named by either.
	if pr.url != values.prURL {
		return relayPR{}, fmt.Errorf("%w: the prompt is for another PR", ErrInvalidInput)
	}
	return pr, nil
}

// relayGuard is the state guard of a relay review: the token's baseline, the
// prompt's record names, and the git state outside the baseline.
func (w *Worktree) relayGuard(token RelayToken) stateGuard {
	return stateGuard{
		base:    token.Baseline(),
		records: relayRecords(token.PromptID()),
		extra:   func(ctx context.Context) error { return w.compareRelayExtra(ctx, token.extra()) },
		sort:    relayGitStateStop,
	}
}

// compareRelayState compares the git state with the token's baseline under
// the relay review's guard, the state outside the baseline right after the
// files CheckState reads, and sorts a difference with relayGitStateStop.
func (w *Worktree) compareRelayState(ctx context.Context, token RelayToken, rule headRule, check stateCheck) (stateResult, error) {
	guard := w.relayGuard(token)
	state, err := w.compareStateWith(ctx, guard.base, guard.records, guard.extra, rule, check)
	if err != nil {
		return stateResult{}, guard.sorted(err)
	}
	return state, nil
}

// relayChecked is what a subcommand after relay-take reads back: the prompt's
// values and the result file, checked as relay-take checked it.
type relayChecked struct {
	values relayValues
	result relayResult
}

// readRelayChecked reads the two handoff files back, compares the prompt
// file with the token (ErrPromptChanged) and the result file with the digest
// relay-take printed (ErrResultChanged), and checks the result file against
// the locations again. The caller has compared the git state.
func (w *Worktree) readRelayChecked(ctx context.Context, pr PRNumber, token RelayToken, resultDigest string) (relayChecked, error) {
	promptData, resultData, err := w.readRelayFiles(pr, token.PromptID())
	if err != nil {
		return relayChecked{}, err
	}
	values, err := relayPromptValues(promptData, token)
	if err != nil {
		return relayChecked{}, err
	}
	if len(resultData) > maxRelayResultBytes || recordDigest(resultData) != resultDigest {
		return relayChecked{}, ErrResultChanged
	}
	loc, err := w.relayLocations(ctx, values.rng)
	if err != nil {
		return relayChecked{}, err
	}
	result, err := checkRelayResult(resultData, values, loc)
	if err != nil {
		return relayChecked{}, err
	}
	return relayChecked{values: values, result: result}, nil
}

// readRelayFiles reads the prompt file and the result file in build/,
// checking build/ and both files' types before either is used.
func (w *Worktree) readRelayFiles(pr PRNumber, id RelayPromptID) (prompt, result []byte, err error) {
	root, err := openBuildDir(w.dir, false)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	prompt, err = readBuildFile(root, relayPromptName(pr, id), maxRelayPromptBytes)
	if err != nil {
		return nil, nil, err
	}
	result, err = readBuildFile(root, relayResultName(pr, id), maxRelayResultBytes)
	if err != nil {
		return nil, nil, err
	}
	return prompt, result, nil
}

// relayPromptValues compares the prompt file with the token's digest and
// reads its value section back; the section must name the token's prompt.
func relayPromptValues(data []byte, token RelayToken) (relayValues, error) {
	if len(data) > maxRelayPromptBytes || recordDigest(data) != token.PromptDigest() {
		return relayValues{}, ErrPromptChanged
	}
	values, err := parseRelayValues(data)
	if err != nil {
		return relayValues{}, err
	}
	if values.prompt != token.PromptID() || values.rng.Head != token.Baseline().head {
		return relayValues{}, errRelayValues
	}
	return values, nil
}

// relayLocations lists what a location may name: the paths git tracks at HEAD
// and the paths the range deleted while nothing, or only a file git does not
// ignore, is at them in the work tree,
// less the tracked paths git's ignore rules match and any path with a .git
// element, and the commits of the range. It runs only after the
// git state matched the baseline.
func (w *Worktree) relayLocations(ctx context.Context, rng relayinputs.CommitRange) (relayLocations, error) {
	loc := relayLocations{paths: map[string]struct{}{}, commits: map[string]struct{}{}}
	underGitDir := func(p string) bool {
		return slices.ContainsFunc(strings.Split(p, "/"), func(e string) bool { return strings.EqualFold(e, gitDirElement) })
	}
	out, err := w.git(ctx, "ls-tree HEAD", "ls-tree", "-r", "-z", "--name-only", rng.Head)
	if err != nil {
		return relayLocations{}, err
	}
	for _, p := range splitNUL(out) {
		if !underGitDir(p) {
			loc.paths[p] = struct{}{}
		}
	}
	out, err = w.git(ctx, "diff-tree range", "diff-tree", "-r", "--no-renames", "--name-only", "-z", rng.Base, rng.Head)
	if err != nil {
		return relayLocations{}, err
	}
	var present []string
	for _, p := range splitNUL(out) {
		if _, atHead := loc.paths[p]; atHead || underGitDir(p) {
			continue
		}
		// The range deleted p. A file git ignores at p could have been
		// written by a reviewer: p names it only while nothing is there, or
		// while what is there is a file git does not ignore (a fix that
		// restores it, which the work tree's changes show).
		// ENOTDIR: the range made a parent of p a file, so nothing can be at p.
		info, err := os.Lstat(w.dir.joinName(p))
		switch {
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
			loc.paths[p] = struct{}{}
		case err == nil && !info.IsDir():
			present = append(present, p)
		}
	}
	restored, err := w.notIgnored(ctx, present)
	if err != nil {
		return relayLocations{}, err
	}
	for _, p := range restored {
		loc.paths[p] = struct{}{}
	}
	out, err = w.git(ctx, "ls-files ignored", "ls-files", "-z", "--cached", "--ignored", "--exclude-standard")
	if err != nil {
		return relayLocations{}, err
	}
	for _, p := range splitNUL(out) {
		delete(loc.paths, p)
	}
	out, err = w.git(ctx, "rev-list range", "rev-list", rng.Base+".."+rng.Head)
	if err != nil {
		return relayLocations{}, err
	}
	for line := range strings.Lines(string(out)) {
		commit := strings.TrimSuffix(line, "\n")
		if !gitstate.ValidObjectID(commit) {
			return relayLocations{}, fmt.Errorf("%w: rev-list output", ErrGitFailed)
		}
		loc.commits[commit] = struct{}{}
	}
	return loc, nil
}

// notIgnored lists the paths of paths, files in the work tree, that git
// lists under their own name as files it does not ignore: a file in the
// index, or an untracked one git's ignore rules do not match. A path is kept
// only when git prints it byte for byte, so a file git ignores, or one whose
// name differs from the path only in case (on a filesystem that ignores
// case, os.Lstat finds it under the path), is never kept.
func (w *Worktree) notIgnored(ctx context.Context, paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	args := []string{"ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}
	for _, p := range paths {
		args = append(args, ":(literal)"+p)
	}
	out, err := w.git(ctx, "ls-files not ignored", args...)
	if err != nil {
		return nil, err
	}
	listed := splitNUL(out)
	var kept []string
	for _, p := range paths {
		if slices.Contains(listed, p) {
			kept = append(kept, p)
		}
	}
	return kept, nil
}

// takeResultOf builds the output from the checked values and result file.
func takeResultOf(pr relayPR, v relayValues, r relayResult, findingsFile string, resultData []byte) TakeResult {
	findings := r.findings
	if findings == nil {
		findings = []FindingIndex{}
	}
	malformed := r.malformed
	if malformed == nil {
		malformed = []int{}
	}
	return TakeResult{
		Protocol:           Protocol,
		PR:                 pr.number.n,
		PromptHead:         v.rng.Head,
		PromptCreated:      v.created.Format(relayCreatedLayout),
		Model:              r.model,
		Family:             r.family,
		FamilyDiffers:      r.family != v.reviewerFamily,
		PerspectiveChanged: v.perspectiveChanged(),
		Author:             compareFamily(r.family, v.authors),
		CrossCheck:         compareFamily(r.family, v.crossChecks),
		AuthorSeries:       compareSeries(r.family, v.reviewerFamily, v.reviewerSeries, v.authors),
		CrossSeries:        compareSeries(r.family, v.reviewerFamily, v.reviewerSeries, v.crossChecks),
		Findings:           findings,
		Malformed:          malformed,
		FindingsFile:       findingsFile,
		ResultDigest:       recordDigest(resultData),
	}
}
