package fixprguard

import (
	"context"
	"errors"
	"fmt"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/ghci"
)

// BaseHeadFailure is why a base head could not be obtained. The zero value is
// rejected, so a BaseHead that no constructor built never reads as a failed
// call that may be retried.
type BaseHeadFailure int

// The failures of a base head.
const (
	BaseHeadRejected   BaseHeadFailure = iota // "rejected"
	BaseHeadCallFailed                        // "call-failed"
)

// BaseHead is the head pr-state compares the items with: a validated commit
// ID, or the failure that kept it from being obtained. Its fields are
// unexported; only ExpectedBaseHead and GitHub.ReadBaseHead build one (through
// newBaseHead and failedBaseHead), and the zero value is a rejected base.
type BaseHead struct {
	baseSHA     string
	baseFailure BaseHeadFailure // read only when baseSHA is ""
}

// newBaseHead is the base of a commit ID the caller has validated.
func newBaseHead(sha string) BaseHead { return BaseHead{baseSHA: sha} }

// failedBaseHead is a base that could not be obtained.
func failedBaseHead(failure BaseHeadFailure) BaseHead { return BaseHead{baseFailure: failure} }

// get returns the commit ID, or "" and the failure.
func (b BaseHead) get() (string, BaseHeadFailure) { return b.baseSHA, b.baseFailure }

// ExpectedBaseHead returns the caller's expected head as the base. A value that
// is not 40 lowercase hex characters is ErrInvalidInput.
func ExpectedBaseHead(sha string) (BaseHead, error) {
	if !validHex(sha, sha1HexLength) {
		return BaseHead{}, fmt.Errorf("%w: expected head", ErrInvalidInput)
	}
	return newBaseHead(sha), nil
}

// ReadBaseHead reads head.sha of the PR once.
//
// Contract: the response is untrusted. It must be within the response cap of g and
// one strict JSON object whose head object has exactly one sha member of 40
// lowercase hex characters; no other member is read, and nothing of a
// rejected response reaches the result. A failed gh call (a timeout included)
// is BaseHeadCallFailed; a response over the cap, one that fails the checks,
// and a repository gh resolves as rejected or over its limit are
// BaseHeadRejected. It never returns an error; an unusable PR is rejected
// without a call, so a caller that passes one reads a rejected base and must
// validate the PR first.
func (g *GitHub) ReadBaseHead(ctx context.Context, pr PRNumber) BaseHead {
	if !pr.usable() {
		return failedBaseHead(BaseHeadRejected)
	}
	owner, name, failure, ok := g.baseRepository(ctx)
	if !ok {
		return failedBaseHead(failure)
	}
	out, err := g.runGH(ctx, nil, ghAPI, "repos/"+owner+"/"+name+"/pulls/"+pr.String())
	if err != nil {
		// An output over the runner's cap is a size limit, which a base
		// counts as rejected.
		if errors.Is(err, cmdrunner.ErrOutputTooLarge) {
			return failedBaseHead(BaseHeadRejected)
		}
		return failedBaseHead(BaseHeadCallFailed)
	}
	if len(out) > g.responseCap {
		return failedBaseHead(BaseHeadRejected)
	}
	sha, ok := pullHeadSHA(out)
	if !ok {
		return failedBaseHead(BaseHeadRejected)
	}
	return newBaseHead(sha)
}

// baseRepository resolves the repository as CIChecks does, under
// githubTimeout, and maps its failure to a base's: a failed or timed-out call
// is call-failed, a rejected name or a limit is rejected.
func (g *GitHub) baseRepository(ctx context.Context) (string, string, BaseHeadFailure, bool) {
	ctx, cancel := context.WithTimeout(ctx, githubTimeout)
	defer cancel()
	owner, name, err := ghci.ResolveRepo(ctx, g.run)
	if err == nil {
		return owner, name, BaseHeadRejected, true
	}
	if ciRepoErrorReason(ctx, err) == ghci.UnreadableCall {
		return "", "", BaseHeadCallFailed, false
	}
	return "", "", BaseHeadRejected, false
}

// CIChecksAt reads the CI checks with the base as the expected head, as
// ci-checks --head does. Without a base it calls nothing and returns the
// unreadable result ci-checks gives for the same failure: call-failed for a
// failed call, rejected otherwise. An unusable PR is ErrInvalidInput.
func (g *GitHub) CIChecksAt(ctx context.Context, pr PRNumber, base BaseHead) (CIChecksResult, error) {
	if !pr.usable() {
		return CIChecksResult{}, fmt.Errorf("%w: PR number", ErrInvalidInput)
	}
	sha, failure := base.get()
	if sha == "" {
		if failure == BaseHeadCallFailed {
			return unreadableCIChecks(ghci.UnreadableCall), nil
		}
		return unreadableCIChecks(ghci.UnreadableRejected), nil
	}
	return g.CIChecks(ctx, CIChecksRequest{PR: pr, ExpectedHead: sha})
}

// ListWithin runs List and, when List succeeded but ctx was done before it
// returned, discards the list and returns the response-rejected stop a
// timed-out gh call gives. List records a failed permission lookup as a
// thread's reason and succeeds, so a deadline passed during the lookups would
// otherwise read as a list of untrusted threads. An error List returned, a
// stop or ErrInvalidInput, is kept as it is.
func (g *GitHub) ListWithin(ctx context.Context, pr PRNumber) (ThreadList, error) {
	list, err := g.List(ctx, pr)
	if err != nil {
		return ThreadList{}, err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ThreadList{}, ghFailure("list", ctxErr)
	}
	return list, nil
}

// HeadMatchResult is whether the items that carry a head read the same head
// of the PR. The zero value is undecided, the result that assumes least.
type HeadMatchResult int

// The results of a head match.
const (
	HeadMatchUndecided HeadMatchResult = iota // "undecided"
	HeadMatchAgreed                           // "agreed"
	HeadMatchDiffered                         // "differed"
)

// MarshalText names the result. A value outside the list is an error.
func (r HeadMatchResult) MarshalText() ([]byte, error) {
	switch r {
	case HeadMatchUndecided:
		return []byte("undecided"), nil
	case HeadMatchAgreed:
		return []byte("agreed"), nil
	case HeadMatchDiffered:
		return []byte("differed"), nil
	default:
		return nil, fmt.Errorf("%w: head match result", errUnknownEnum)
	}
}

// HeadMatchResults lists every result; the guide's document guard names each
// through MarshalText.
func HeadMatchResults() []HeadMatchResult {
	return []HeadMatchResult{HeadMatchUndecided, HeadMatchAgreed, HeadMatchDiffered}
}

// HeadMatchReason says why the result is undecided or differed; it is empty
// for agreed.
type HeadMatchReason int

// The reasons of a head match.
const (
	HeadMatchReasonNone            HeadMatchReason = iota // ""
	HeadMatchReasonBaseCallFailed                         // "base-call-failed"
	HeadMatchReasonBaseRejected                           // "base-rejected"
	HeadMatchReasonNoItemHead                             // "no-item-head"
	HeadMatchReasonReviewStateHead                        // "review-state-head"
	HeadMatchReasonCIHeadChanged                          // "ci-head-changed"
)

// MarshalText names the reason. A value outside the list is an error.
func (r HeadMatchReason) MarshalText() ([]byte, error) {
	switch r {
	case HeadMatchReasonNone:
		return []byte(""), nil
	case HeadMatchReasonBaseCallFailed:
		return []byte("base-call-failed"), nil
	case HeadMatchReasonBaseRejected:
		return []byte("base-rejected"), nil
	case HeadMatchReasonNoItemHead:
		return []byte("no-item-head"), nil
	case HeadMatchReasonReviewStateHead:
		return []byte("review-state-head"), nil
	case HeadMatchReasonCIHeadChanged:
		return []byte("ci-head-changed"), nil
	default:
		return nil, fmt.Errorf("%w: head match reason", errUnknownEnum)
	}
}

// HeadMatchReasons lists every non-empty reason, for the guide's document
// guard, which names each through MarshalText.
func HeadMatchReasons() []HeadMatchReason {
	return []HeadMatchReason{
		HeadMatchReasonBaseCallFailed, HeadMatchReasonBaseRejected,
		HeadMatchReasonNoItemHead, HeadMatchReasonReviewStateHead, HeadMatchReasonCIHeadChanged,
	}
}

// HeadMatch is the headMatch member of pr-state's output. Base is the base
// head, or "" when it could not be obtained.
type HeadMatch struct {
	Base   string          `json:"base"`
	Result HeadMatchResult `json:"result"`
	Reason HeadMatchReason `json:"reason"`
}

// HeadMatchInput is what JudgeHeadMatch compares. CIChecks is nil when the
// caller did not ask for ci-checks.
type HeadMatchInput struct {
	Base         BaseHead
	ReviewStates []PRReviewState
	CIChecks     *CIChecksResult
}

// JudgeHeadMatch applies the four rules in order and returns the first that
// holds. It reads nothing, and compares only validated commit IDs for byte
// equality and the CI result's declared state and reason.
//
//  1. No base: undecided, with the base's failure as the reason. A zero Base
//     is a rejected base.
//  2. A review state whose head is not empty differs from the base:
//     differed (review-state-head); otherwise a ci-checks reason of
//     head-changed: differed (ci-head-changed).
//  3. No review state has a head, and ci-checks was not asked for or is
//     unreadable: undecided (no-item-head).
//  4. Otherwise agreed.
func JudgeHeadMatch(in HeadMatchInput) HeadMatch {
	base, failure := in.Base.get()
	if base == "" {
		reason := HeadMatchReasonBaseRejected
		if failure == BaseHeadCallFailed {
			reason = HeadMatchReasonBaseCallFailed
		}
		return HeadMatch{Result: HeadMatchUndecided, Reason: reason}
	}
	itemHead := false
	for _, state := range in.ReviewStates {
		if state.Head == "" {
			continue
		}
		itemHead = true
		if state.Head != base {
			return HeadMatch{Base: base, Result: HeadMatchDiffered, Reason: HeadMatchReasonReviewStateHead}
		}
	}
	if in.CIChecks != nil && in.CIChecks.Reason == ghci.UnreadableHeadChanged {
		return HeadMatch{Base: base, Result: HeadMatchDiffered, Reason: HeadMatchReasonCIHeadChanged}
	}
	if !itemHead && (in.CIChecks == nil || in.CIChecks.State == ghci.StateUnreadable) {
		return HeadMatch{Base: base, Result: HeadMatchUndecided, Reason: HeadMatchReasonNoItemHead}
	}
	return HeadMatch{Base: base, Result: HeadMatchAgreed}
}
