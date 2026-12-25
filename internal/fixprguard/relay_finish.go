package fixprguard

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/gitstate"
)

// RelayCommitSubject is the subject of a relay review's fix commit. The tool
// builds it; the session writes only the body.
func RelayCommitSubject(pr PRNumber, prompt RelayPromptID) string {
	return "fix: address relay review " + prompt.String() + " on PR #" + pr.String()
}

// relayFixLine matches a fix commit body line that records a fixed finding:
// F<n>, a colon, a space, and the description.
var relayFixLine = regexp.MustCompile(`^F([1-9][0-9]*): (.*)$`)

// checkRelayText holds text a relay review writes to git or GitHub to the
// characters it may carry. Contract: no control character but the LF that
// ends a line (so no tab and no CR), no format character or noncharacter, no
// '@' or '<', no rejected mention (checkPostText), and no closing keyword
// followed by an issue reference (closingReference). Anything else is
// ErrInvalidInput naming the rule; the text is never repaired.
func checkRelayText(text string) error {
	switch {
	case strings.ContainsFunc(text, func(r rune) bool { return r != '\n' && isControl(r) }),
		strings.ContainsFunc(text, isFormatOrNoncharacter):
		return fmt.Errorf("%w: text has a control or format character", ErrInvalidInput)
	case strings.ContainsAny(text, "@<"):
		return fmt.Errorf("%w: text has '@' or '<'", ErrInvalidInput)
	case closingReference.MatchString(text):
		return fmt.Errorf("%w: text closes an issue", ErrInvalidInput)
	}
	return checkPostText(text)
}

// checkRelayCommitBody holds a relay review's fix commit body to its lines.
// Contract: the body passes checkRelayText and is one or more lines with no
// empty line, each either F<n>: and a non-blank description, n one of fixes,
// or an editorial correction line (editorialCorrectionPrefix and a non-blank
// description); every number of fixes has at least one F<n> line. Anything
// else is ErrInvalidInput. As every line starts with one of the two forms, the
// body cannot carry a review record line; git may still parse the F<n> lines
// as trailers, which no reader of a relay commit looks at.
func checkRelayCommitBody(body string, fixes []int) error {
	if err := checkRelayText(body); err != nil {
		return err
	}
	seen := map[int]struct{}{}
	for line := range strings.SplitSeq(strings.TrimSuffix(body, "\n"), "\n") {
		if description, ok := strings.CutPrefix(line, editorialCorrectionPrefix); ok {
			if strings.TrimSpace(description) == "" {
				return fmt.Errorf("%w: commit body line has no description", ErrInvalidInput)
			}
			continue
		}
		m := relayFixLine.FindStringSubmatch(line)
		if m == nil {
			return fmt.Errorf("%w: commit body line is neither F<n> nor an editorial correction", ErrInvalidInput)
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || !slices.Contains(fixes, n) {
			return fmt.Errorf("%w: commit body names a finding not fixed", ErrInvalidInput)
		}
		if strings.TrimSpace(m[2]) == "" {
			return fmt.Errorf("%w: commit body line has no description", ErrInvalidInput)
		}
		seen[n] = struct{}{}
	}
	if len(seen) != len(fixes) {
		return fmt.Errorf("%w: commit body misses a fixed finding", ErrInvalidInput)
	}
	return nil
}

// RelayChangesRequest is relay-changes' input.
type RelayChangesRequest struct {
	PR           PRNumber
	Token        RelayToken
	ResultDigest string
	// Fix lists the numbers of the findings the session fixed.
	Fix []int
}

// RelayChanges is relay-changes' output. Confirm lists the changes the user
// is to confirm before relay-finish; when it is not empty the command exits 3.
type RelayChanges struct {
	Protocol  int            `json:"protocol"`
	JudgedSet JudgedSetID    `json:"judgedSet"`
	Changes   int            `json:"changes"`
	Confirm   []ScopedChange `json:"confirm"`
}

// RelayChanges lists the changes of the work tree against the prompt's head
// and judges which ones the user is to confirm. Contract: it first opens the
// baseline record the token names (openRelayBaseline), before any git, and
// every later error carries its baseline (*RelayBaselineError); it compares
// the git state with that baseline, the push target included
// (relayGitStateStop sorts a difference), then reads the two handoff files
// back (ErrPromptChanged, ErrResultChanged) and checks the result file again;
// every Fix number must be a well-formed finding's. It changes nothing but the
// stop record.
func (w *Worktree) RelayChanges(ctx context.Context, req RelayChangesRequest) (RelayChanges, error) {
	if err := checkRelayResultRequest(req.PR, req.Token, req.ResultDigest); err != nil {
		return RelayChanges{}, err
	}
	if err := checkRelayFixes(req.Fix); err != nil {
		return RelayChanges{}, err
	}
	return withRelayBaseline(w, req.Token, func(record relayBaselineRecord) (RelayChanges, error) {
		return w.relayChangesWith(ctx, req, record)
	})
}

// relayChangesWith is RelayChanges after the baseline record is checked.
func (w *Worktree) relayChangesWith(ctx context.Context, req RelayChangesRequest, record relayBaselineRecord) (RelayChanges, error) {
	base := record.baseline()
	// The push target must be at the prompt's head, not only where it was
	// at the prompt: relay-record and relay-push require it, so a target
	// behind stops here, before a fix commit is made.
	if _, err := w.compareRelayState(ctx, record, headRule{kind: headIsCommit, commit: base.head, remote: base.head}, checkWithRemote); err != nil {
		return RelayChanges{}, err
	}
	changes, confirm, err := w.relayJudge(ctx, req.PR, record, req.ResultDigest, req.Fix)
	if err != nil {
		return RelayChanges{}, err
	}
	return RelayChanges{Protocol: Protocol, JudgedSet: relayJudgedSetID(changes, req.Fix, req.ResultDigest), Changes: len(changes), Confirm: confirm}, nil
}

// relayJudgedSetID identifies the changes judged for a relay review together
// with the fixed findings they were judged for and the result file those
// findings were read from (resultDigest, which readRelayChecked has matched):
// which changes are to be confirmed depends on the fixed findings' locations,
// so a confirmation given for one set of them, or for the same numbers in
// another result file, never covers another.
func relayJudgedSetID(changes []change, fixes []int, resultDigest string) JudgedSetID {
	h := sha256.New()
	gitstate.WriteField(h, string(judgedSetID(changes)))
	gitstate.WriteField(h, resultDigest)
	for _, n := range sortedInts(fixes) {
		gitstate.WriteField(h, strconv.Itoa(n))
	}
	return JudgedSetID(hex.EncodeToString(h.Sum(nil)))
}

// RelayFinishRequest is relay-finish's input.
type RelayFinishRequest struct {
	PR           PRNumber
	Token        RelayToken
	ResultDigest string
	Fix          []int
	JudgedSet    JudgedSetID
	// AcceptExecution is the judged set the user confirmed the changes of;
	// it is empty when relay-changes listed nothing to confirm.
	AcceptExecution JudgedSetID
	// MessageFile holds the commit body the session wrote.
	MessageFile string
}

// RelayFinish makes a relay review's fix commit. Contract: before any git
// runs, the message file passes checkRelayCommitBody and then the baseline
// record the token names is opened (openRelayBaseline), whose baseline every
// later error carries (*RelayBaselineError); then the git state is
// compared with that baseline (relayGitStateStop sorts a difference),
// the handoff files are read back and the result file checked again, every
// Fix number must be a well-formed finding's, and the changes are judged
// again as relay-changes judges them: their set, with the Fix numbers and the
// result digest, must be JudgedSet (relayJudgedSetID; ErrJudgedSetChanged), and AcceptExecution must be JudgedSet when a change
// is to be confirmed and empty otherwise (ErrInvalidInput). Only then does it
// run finish's order under the relay review's guard (the prompt's records and
// the state outside the baseline), which stops on an empty judged set and
// reports every difference after the commit as git-state-changed.
func (w *Worktree) RelayFinish(ctx context.Context, req RelayFinishRequest) (FinishResult, error) {
	if err := checkRelayResultRequest(req.PR, req.Token, req.ResultDigest); err != nil {
		return FinishResult{}, err
	}
	if err := checkRelayFixes(req.Fix); err != nil {
		return FinishResult{}, err
	}
	if _, err := ParseJudgedSetID(string(req.JudgedSet)); err != nil {
		return FinishResult{}, err
	}
	if req.AcceptExecution != "" {
		if _, err := ParseJudgedSetID(string(req.AcceptExecution)); err != nil {
			return FinishResult{}, err
		}
	}
	finishReq := FinishRequest{
		PR: req.PR, BodyFile: req.MessageFile, Message: CommitMessageRelay,
		relay: relayCommit{prompt: req.Token.PromptID(), fixes: req.Fix},
	}
	if _, err := commitMessage(finishReq); err != nil {
		return FinishResult{}, err
	}
	return withRelayBaseline(w, req.Token, func(record relayBaselineRecord) (FinishResult, error) {
		return w.relayFinishWith(ctx, req, finishReq, record)
	})
}

// relayFinishWith is RelayFinish after the baseline record is checked.
// finishReq is the request finish takes, whose message was checked.
func (w *Worktree) relayFinishWith(ctx context.Context, req RelayFinishRequest, finishReq FinishRequest, record relayBaselineRecord) (FinishResult, error) {
	base := record.baseline()
	if _, err := w.compareRelayState(ctx, record, headRule{kind: headIsCommit, commit: base.head}, checkLocal); err != nil {
		return FinishResult{}, err
	}
	changes, confirm, err := w.relayJudge(ctx, req.PR, record, req.ResultDigest, req.Fix)
	if err != nil {
		return FinishResult{}, err
	}
	if relayJudgedSetID(changes, req.Fix, req.ResultDigest) != req.JudgedSet {
		return FinishResult{}, judgedSetChanged(changes)
	}
	if (len(confirm) == 0) != (req.AcceptExecution == "") || (len(confirm) != 0 && req.AcceptExecution != req.JudgedSet) {
		return FinishResult{}, fmt.Errorf("%w: accept-execution does not match the changes to confirm", ErrInvalidInput)
	}
	return w.finish(ctx, w.relayGuard(record), judgedSetID(changes), finishReq)
}

// checkRelayResultRequest checks the arguments every subcommand after
// relay-take shares, before any git runs.
func checkRelayResultRequest(pr PRNumber, token RelayToken, resultDigest string) error {
	if !pr.usable() || !token.usable() {
		return fmt.Errorf("%w: relay request", ErrInvalidInput)
	}
	if !validHex(resultDigest, digestLength) {
		return fmt.Errorf("%w: result digest", ErrInvalidInput)
	}
	return nil
}

// checkRelayFixes requires one or more finding numbers, each positive and
// named once.
func checkRelayFixes(fixes []int) error {
	if len(fixes) == 0 {
		return fmt.Errorf("%w: no fixed finding", ErrInvalidInput)
	}
	seen := map[int]struct{}{}
	for _, n := range fixes {
		if _, dup := seen[n]; dup || n < 1 {
			return fmt.Errorf("%w: fixed finding numbers", ErrInvalidInput)
		}
		seen[n] = struct{}{}
	}
	return nil
}

// relayJudge reads the handoff files back, requires every fix to be a
// well-formed finding of the result file, lists the changes against the
// prompt's head, and returns them with the ones to confirm
// (relayConfirmChanges). The caller has compared the git state.
func (w *Worktree) relayJudge(ctx context.Context, pr PRNumber, record relayBaselineRecord, resultDigest string, fixes []int) ([]change, []ScopedChange, error) {
	checked, err := w.readRelayChecked(ctx, pr, record, resultDigest)
	if err != nil {
		return nil, nil, err
	}
	var fixed []FindingIndex
	for _, n := range fixes {
		i := slices.IndexFunc(checked.result.findings, func(f FindingIndex) bool { return f.Number == n })
		if i < 0 {
			return nil, nil, fmt.Errorf("%w: a fixed finding is not a well-formed one", ErrInvalidInput)
		}
		fixed = append(fixed, checked.result.findings[i])
	}
	changes, err := w.changesAgainst(ctx, record.baseline())
	if err != nil {
		return nil, nil, err
	}
	return changes, relayConfirmChanges(changes, fixed), nil
}

// readmePath and readmeTranslationPath name the README pair: a fix to
// README.md carries its translation to README.en.md.
const (
	readmePath            = "README.md"
	readmeTranslationPath = "README.en.md"
)

// relayConfirmChanges lists the changes the user is to confirm: a change to a
// path that no fixed finding's file location names (README.en.md excepted
// when one names README.md), a change to an execution-related file, a change
// that is not an addition, a modification, or a deletion of a regular file,
// and a change whose path fails validScopePath. A finding located in the PR
// body or a commit message names no path.
func relayConfirmChanges(changes []change, fixed []FindingIndex) []ScopedChange {
	paths := map[string]struct{}{}
	for _, f := range fixed {
		if f.Kind == LocationFile || f.Kind == LocationFileLines {
			paths[f.Path] = struct{}{}
		}
	}
	_, readme := paths[readmePath]
	return scopedChanges(changes, func(c change) bool {
		switch c.kind {
		case ChangeAdd, ChangeModify, ChangeDelete:
		default:
			return true
		}
		if !validScopePath(c.path) || isExecutionRelated(c.path) {
			return true
		}
		if _, ok := paths[c.path]; ok {
			return false
		}
		return !readme || c.path != readmeTranslationPath
	})
}
