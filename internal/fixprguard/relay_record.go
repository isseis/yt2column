package fixprguard

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// RelayRecordPrefix starts a relay review's record line. It shares no prefix
// with a record line the decision tool counts, so the record changes no
// review decision.
const RelayRecordPrefix = "Relay review: "

// relayRecordShort is the length of a commit ID in the record line's range.
const relayRecordShort = 12

// RelayRecordSubject is the subject of a relay review's record commit.
func RelayRecordSubject(prompt RelayPromptID) string {
	return "chore: record relay review " + prompt.String()
}

// RelayCounts are the numbers of the well-formed findings in each of the
// take phase's verdict classes.
type RelayCounts struct {
	Necessary  int
	Optional   int
	Rejected   int
	Unverified int
}

func (c RelayCounts) total() int { return c.Necessary + c.Optional + c.Rejected + c.Unverified }

// RelayRecordRequest is relay-record's input. Fixed lists the numbers of the
// findings the fix commit fixed.
type RelayRecordRequest struct {
	PR           PRNumber
	Token        RelayToken
	ResultDigest string
	Counts       RelayCounts
	Fixed        []int
}

// RelayRecordResult is relay-record's output.
type RelayRecordResult struct {
	Protocol  int    `json:"protocol"`
	Committed bool   `json:"committed"`
	Commit    string `json:"commit"`
}

// RelayRecord makes a relay review's record commit, an empty commit right
// after the fix commit whose body is the record line. Contract: the git
// state matches the token's baseline with HEAD the fix commit (a commit
// whose only parent is the prompt's head) and the push target at the
// prompt's head (relayGitStateStop sorts a difference); the work tree and the
// index hold no change (ErrDirtyWorkTree); the handoff files read back
// (ErrPromptChanged, ErrResultChanged) and the result file passes again; the
// counts sum to the well-formed findings and Fixed is the set of the fix
// commit's F<n> lines (ErrInvalidInput). The tool builds the line from the
// prompt's values and the result file's header, never from the caller; the
// message is checked for a rejected mention before git commit runs. After
// the commit the state, the branch, the parent, the tree, and the stored
// message are checked; any difference, HEAD's and the branch's included, is
// git-state-changed: the commit hooks ran in between.
func (w *Worktree) RelayRecord(ctx context.Context, req RelayRecordRequest) (RelayRecordResult, error) {
	if err := checkRelayResultRequest(req.PR, req.Token, req.ResultDigest); err != nil {
		return RelayRecordResult{}, err
	}
	if err := checkRelayCounts(req.Counts); err != nil {
		return RelayRecordResult{}, err
	}
	if err := checkRelayFixes(req.Fixed); err != nil {
		return RelayRecordResult{}, err
	}
	base := req.Token.Baseline()
	state, err := w.compareRelayState(ctx, req.Token, headRule{kind: headRelayFixed, remote: base.head}, checkWithRemote)
	if err != nil {
		return RelayRecordResult{}, err
	}
	if err := w.CheckClean(ctx); err != nil {
		return RelayRecordResult{}, err
	}
	checked, err := w.readRelayChecked(ctx, req.PR, req.Token, req.ResultDigest)
	if err != nil {
		return RelayRecordResult{}, err
	}
	if req.Counts.total() != len(checked.result.findings) {
		return RelayRecordResult{}, fmt.Errorf("%w: the counts do not sum to the well-formed findings", ErrInvalidInput)
	}
	fixTree, _, fixMessage, err := w.commitObject(ctx, state.head)
	if err != nil {
		return RelayRecordResult{}, err
	}
	fixed, err := checkFixMessage(fixMessage, req.PR, req.Token.PromptID())
	if err != nil {
		return RelayRecordResult{}, err
	}
	if !slices.Equal(sortedInts(req.Fixed), fixed) {
		return RelayRecordResult{}, fmt.Errorf("%w: the fixed findings are not the fix commit's", ErrInvalidInput)
	}
	message, err := relayRecordMessage(req.Token.PromptID(), relayRecordLine(checked, req.Counts, req.Fixed))
	if err != nil {
		return RelayRecordResult{}, err
	}
	if _, err := w.gitWithin(ctx, w.commitLimit, "commit", gitCommit, "-q", "--allow-empty", "--cleanup=verbatim", "-m", message); err != nil {
		return RelayRecordResult{}, err
	}
	commit, err := w.checkRecordCommit(ctx, req.Token, state.head, fixTree, message)
	if err != nil {
		return RelayRecordResult{}, err
	}
	return RelayRecordResult{Protocol: Protocol, Committed: true, Commit: commit}, nil
}

// relayRecordMessage is the record commit's message: the subject, an empty
// line, and line, ending in one LF. It is refused (checkPostText) when it
// holds a rejected mention: every value of the line has a fixed form today,
// and the check keeps a later value from carrying one into the branch.
func relayRecordMessage(prompt RelayPromptID, line string) (string, error) {
	message := RelayRecordSubject(prompt) + "\n\n" + line + "\n"
	if err := checkPostText(message); err != nil {
		return "", err
	}
	return message, nil
}

// checkRelayCounts refuses a negative count.
func checkRelayCounts(c RelayCounts) error {
	if c.Necessary < 0 || c.Optional < 0 || c.Rejected < 0 || c.Unverified < 0 {
		return fmt.Errorf("%w: counts", ErrInvalidInput)
	}
	return nil
}

// checkRecordCommit checks the record commit just made: the state matches
// the baseline under the relay guard, HEAD is on the baseline's branch, its
// only parent is the fix commit, its tree is the fix commit's, and its stored
// message is message. Any difference is a GitStateError, never sorted into
// head-drift or wrong-branch.
func (w *Worktree) checkRecordCommit(ctx context.Context, token RelayToken, fix, fixTree, message string) (string, error) {
	guard := w.relayGuard(token)
	if err := guard.checkUnsorted(ctx, w); err != nil {
		return "", err
	}
	commit, branch, err := w.headState(ctx)
	if err != nil {
		return "", err
	}
	if err := checkBranch(guard.base, branch); err != nil {
		return "", err
	}
	tree, parents, stored, err := w.commitObject(ctx, commit)
	if err != nil {
		return "", err
	}
	if !slices.Equal(parents, []string{fix}) || tree != fixTree || stored != message {
		return "", &GitStateError{Parts: []string{PartHead}}
	}
	return commit, nil
}

// checkFixMessage checks the stored message of the commit HEAD's rule took
// as the fix commit, so a commit relay-finish did not make (a commit made by
// hand, or another prompt's fix commit) is never recorded or pushed. Contract:
// the message is RelayCommitSubject for pr and prompt, an empty line, and a
// body that passes checkRelayCommitBody for its own F<n> numbers, ending in one
// LF, as relay-finish stores it; it returns those numbers, sorted. Anything
// else is a GitStateError on head: the commit is to be inspected, not retried.
func checkFixMessage(message string, pr PRNumber, prompt RelayPromptID) ([]int, error) {
	subject, body, ok := strings.Cut(message, "\n\n")
	numbers := fixCommitNumbers(body)
	if !ok || len(numbers) == 0 || subject != RelayCommitSubject(pr, prompt) || !strings.HasSuffix(body, "\n") ||
		strings.HasSuffix(body, "\n\n") || checkRelayCommitBody(body, numbers) != nil {
		return nil, &GitStateError{Parts: []string{PartHead}}
	}
	return numbers, nil
}

// relayRecordRest matches the part of a record line after the prompt ID, in
// the form relayRecordLine writes it; its group is the fixed findings.
var relayRecordRest = regexp.MustCompile(`^kind [A-Za-z0-9+-]+; reviewer [A-Za-z0-9-]+; author [a-z-]+; cross-check [a-z-]+; ` +
	`necessary [0-9]+, optional [0-9]+, rejected [0-9]+, unverified [0-9]+, malformed [0-9]+; fixed (F[0-9]+(?:,F[0-9]+)*)\)\n$`)

// checkRecordMessage checks the stored message of the record commit
// relay-push is to push: RelayRecordSubject for prompt, an empty line, and one
// record line of this prompt's range and prompt ID in the form relayRecordLine
// writes, whose fixed findings are fixed (the fix commit's), ending in one LF.
// Anything else is a GitStateError on head.
func checkRecordMessage(message string, token RelayToken, rng string, fixed []int) error {
	prefix := RelayRecordSubject(token.PromptID()) + "\n\n" + RelayRecordPrefix + "run " + rng + " (prompt " + token.PromptID().String() + "; "
	rest, ok := strings.CutPrefix(message, prefix)
	m := relayRecordRest.FindStringSubmatch(rest)
	if !ok || m == nil || m[1] != fixedNames(fixed) {
		return &GitStateError{Parts: []string{PartHead}}
	}
	return nil
}

// fixedNames is the fixed part of a record line: F<n> for each of fixed,
// sorted, joined by commas.
func fixedNames(fixed []int) string {
	names := make([]string, 0, len(fixed))
	for _, n := range sortedInts(fixed) {
		names = append(names, "F"+strconv.Itoa(n))
	}
	return strings.Join(names, ",")
}

// fixCommitNumbers lists, sorted, the distinct n of the F<n> lines of a fix
// commit's message body.
func fixCommitNumbers(body string) []int {
	var numbers []int
	for line := range strings.SplitSeq(body, "\n") {
		m := relayFixLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if n, err := strconv.Atoi(m[1]); err == nil && !slices.Contains(numbers, n) {
			numbers = append(numbers, n)
		}
	}
	slices.Sort(numbers)
	return numbers
}

func sortedInts(s []int) []int {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

// relayRecordLine builds the record line from the values the tool read
// itself: the range, the prompt ID, and the kinds from the prompt's value
// section, the family and the comparisons from the result file's header
// against it, and the counts and fixed findings the caller passed and
// RelayRecord checked.
func relayRecordLine(c relayChecked, counts RelayCounts, fixed []int) string {
	v, r := c.values, c.result
	kinds := make([]string, 0, len(v.kinds))
	for _, k := range v.kinds {
		kinds = append(kinds, k.String())
	}
	return fmt.Sprintf("%srun %s..%s (prompt %s; kind %s; reviewer %s; author %s; cross-check %s; necessary %d, optional %d, rejected %d, unverified %d, malformed %d; fixed %s)",
		RelayRecordPrefix, v.rng.Base[:relayRecordShort], v.rng.Head[:relayRecordShort], v.prompt, strings.Join(kinds, "+"), r.family,
		comparisonWord(compareFamily(r.family, v.authors)), comparisonWord(compareFamily(r.family, v.crossChecks)),
		counts.Necessary, counts.Optional, counts.Rejected, counts.Unverified, len(r.malformed), fixedNames(fixed))
}

// comparisonWord is the name MarshalText gives c; every value compareFamily
// returns has one.
func comparisonWord(c Comparison) string {
	text, err := c.MarshalText()
	if err != nil {
		return ""
	}
	return string(text)
}
