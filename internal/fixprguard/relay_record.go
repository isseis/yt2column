package fixprguard

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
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
// after the fix commit whose body is the record line. Contract: the baseline
// record the token names is opened first (openRelayBaseline), before any git,
// and every later error carries its baseline (*RelayBaselineError); the git
// state matches that baseline with HEAD the fix commit (a commit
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
	return withRelayBaseline(w, req.Token, func(record relayBaselineRecord) (RelayRecordResult, error) {
		return w.relayRecordWith(ctx, req, record)
	})
}

// relayRecordWith is RelayRecord after the baseline record is checked.
func (w *Worktree) relayRecordWith(ctx context.Context, req RelayRecordRequest, record relayBaselineRecord) (RelayRecordResult, error) {
	base := record.baseline()
	state, err := w.compareRelayState(ctx, record, headRule{kind: headRelayFixed, remote: base.head}, checkWithRemote)
	if err != nil {
		return RelayRecordResult{}, err
	}
	if err := w.CheckClean(ctx); err != nil {
		return RelayRecordResult{}, err
	}
	checked, err := w.readRelayChecked(ctx, req.PR, record, req.ResultDigest)
	if err != nil {
		return RelayRecordResult{}, err
	}
	if !countsFit(req.Counts, len(checked.result.findings)) {
		return RelayRecordResult{}, fmt.Errorf("%w: the counts do not sum to the well-formed findings", ErrInvalidInput)
	}
	fixTree, _, fixMessage, err := w.commitObject(ctx, state.head)
	if err != nil {
		return RelayRecordResult{}, err
	}
	fixed, err := checkFixMessage(fixMessage, req.PR, record.prompt(), checked.result.findings)
	if err != nil {
		return RelayRecordResult{}, err
	}
	if !slices.Equal(sortedInts(req.Fixed), fixed) {
		return RelayRecordResult{}, fmt.Errorf("%w: the fixed findings are not the fix commit's", ErrInvalidInput)
	}
	message, err := relayRecordMessage(record.prompt(), relayRecordLine(checked, req.Counts, req.Fixed))
	if err != nil {
		return RelayRecordResult{}, err
	}
	if _, err := w.gitWithin(ctx, w.commitLimit, "commit", gitCommit, "-q", "--allow-empty", "--cleanup=verbatim", "-m", message); err != nil {
		return RelayRecordResult{}, err
	}
	commit, err := w.checkRecordCommit(ctx, record, state.head, fixTree, message)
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
func (w *Worktree) checkRecordCommit(ctx context.Context, record relayBaselineRecord, fix, fixTree, message string) (string, error) {
	guard := w.relayGuard(record)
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
// as the fix commit, so another prompt's fix commit, or one whose body
// relay-finish refuses, is never recorded or pushed; a commit made by hand in
// relay-finish's exact form is not told apart. Contract:
// the message is valid UTF-8, RelayCommitSubject for pr and prompt, an empty
// line, and a body of at most maxTextFileBytes before the LF pinnedMessage
// adds (relay-finish's file limit) that passes
// checkRelayCommitBody for its own F<n> numbers, ending in one LF, as
// relay-finish stores it; every number is one of findings, the well-formed
// findings; it returns those numbers, sorted. Anything else is a
// GitStateError on head: the commit is to be inspected, not retried. The
// subject, the body's size, and its ending are checked before any F<n> line
// is read, so a stored body over the limit is refused without its lines
// being scanned.
func checkFixMessage(message string, pr PRNumber, prompt RelayPromptID, findings []FindingIndex) ([]int, error) {
	subject, body, ok := strings.Cut(message, "\n\n")
	if !ok || !utf8.ValidString(message) || len(strings.TrimSuffix(body, "\n")) > maxTextFileBytes ||
		subject != RelayCommitSubject(pr, prompt) || !strings.HasSuffix(body, "\n") || strings.HasSuffix(body, "\n\n") {
		return nil, &GitStateError{Parts: []string{PartHead}}
	}
	numbers := fixCommitNumbers(body)
	if len(numbers) == 0 || checkRelayCommitBody(body, numbers) != nil {
		return nil, &GitStateError{Parts: []string{PartHead}}
	}
	for _, n := range numbers {
		if !slices.ContainsFunc(findings, func(f FindingIndex) bool { return f.Number == n }) {
			return nil, &GitStateError{Parts: []string{PartHead}}
		}
	}
	return numbers, nil
}

// relayRecordCounts finds the counts the caller declared in a record line:
// the only values of the line the tool cannot rebuild from the handoff files.
var relayRecordCounts = regexp.MustCompile(`; necessary ([0-9]{1,9}), optional ([0-9]{1,9}), rejected ([0-9]{1,9}), unverified ([0-9]{1,9}), `)

// checkRecordMessage checks the stored message of a record commit: it must
// be exactly the message relay-record builds (relayRecordMessage) from the
// handoff files checked again, the fixed findings of the fix commit, and the
// counts the line itself declares, which must again fit the well-formed
// findings (countsFit). Anything else is a GitStateError on head.
func checkRecordMessage(message string, prompt RelayPromptID, checked relayChecked, fixed []int) error {
	m := relayRecordCounts.FindStringSubmatch(message)
	if m == nil {
		return &GitStateError{Parts: []string{PartHead}}
	}
	var n [4]int
	for i := range n {
		v, err := strconv.Atoi(m[i+1])
		if err != nil || strconv.Itoa(v) != m[i+1] {
			return &GitStateError{Parts: []string{PartHead}}
		}
		n[i] = v
	}
	counts := RelayCounts{Necessary: n[0], Optional: n[1], Rejected: n[2], Unverified: n[3]}
	want, err := relayRecordMessage(prompt, relayRecordLine(checked, counts, fixed))
	if err != nil || message != want || !countsFit(counts, len(checked.result.findings)) {
		return &GitStateError{Parts: []string{PartHead}}
	}
	return nil
}

// countsFit reports whether counts, each non-negative, sum to n, without
// overflowing: each count is taken from what is left.
func countsFit(c RelayCounts, n int) bool {
	left := n
	for _, v := range []int{c.Necessary, c.Optional, c.Rejected, c.Unverified} {
		if v < 0 || v > left {
			return false
		}
		left -= v
	}
	return left == 0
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
