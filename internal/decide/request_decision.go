package decide

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/modelpattern"
	"github.com/isseis/yt2column/internal/strictjson"
)

// Mode request-decision of review-records; its contract is in the comment at
// the top of review_records.go.

// ManualReviewDecisionPrefix starts the record line request-decision prints.
// It shares no prefix with another record line, so no reader of those lines
// takes it for one of them.
const ManualReviewDecisionPrefix = "Manual PR review decision: "

const (
	modeRequestDecision = "request-decision"
	requestDecisionArgs = 6
	// requestReplyMax caps the worker's reply file: a reply holds three short
	// members, so a longer one is not a reply of the accepted form.
	requestReplyMax = 64 << 10
	// noneField stands for no value: in the MODEL argument and in the
	// criteria and model fields of the record line.
	noneField = "none"
	// criterionTrustBoundary is the criterion of pr-review-escalation.md that
	// asks for a review whatever the records show.
	criterionTrustBoundary = 4
	criterionMin           = 1
	criterionMax           = 5
)

var (
	errRequestReply = errors.New("decide: the worker's reply file cannot be read")
	errReplyForm    = errors.New("decide: the worker's reply is not of the accepted form")
)

// requestOutcome is a row of the mapping table: the result and its cause.
type requestOutcome struct{ result, cause string }

var (
	outcomeNotRun       = requestOutcome{"B", "not-run"}
	outcomeMalformed    = requestOutcome{"B", "malformed"}
	outcomeInconsistent = requestOutcome{"B", "inconsistent"}
	outcomeAsk          = requestOutcome{"B", "ask"}
	outcomeCriterion4   = requestOutcome{"A", "criterion-4"}
	outcomeSeen         = requestOutcome{"C", "seen"}
	outcomeUnseen       = requestOutcome{"A", "unseen"}
	outcomeSkip         = requestOutcome{"C", "skip"}
)

// replyDecision is the decision member of a worker's reply. The zero value is
// no decision and never comes from parseWorkerReply without an error.
type replyDecision int

const (
	replyInvalid replyDecision = iota
	replyRequest
	replySkip
	replyAsk
)

// workerReply is a reply of the accepted form. criteria keeps the reply's
// order and repeats. The reason member is checked and dropped: nothing of it
// is printed.
type workerReply struct {
	decision replyDecision
	criteria []int
}

// requestArgs are the arguments of request-decision after their form checks.
type requestArgs struct {
	ran          bool
	reply, model string
	head, plan   string
	side         side
}

func parseRequestArgs(args []string) (requestArgs, error) {
	if len(args) != requestDecisionArgs {
		return requestArgs{}, fmt.Errorf("%w: request-decision expects 6 arguments, got %d", errUsage, len(args))
	}
	a := requestArgs{reply: args[1], model: args[2], head: args[3], plan: args[4]}
	switch args[0] {
	case "ran":
		a.ran = true
		if a.reply == "" {
			return requestArgs{}, fmt.Errorf("%w: WORKER is ran but REPLY is empty", errUsage)
		}
		if a.model == noneField || !isRecordModelID([]byte(a.model)) {
			return requestArgs{}, fmt.Errorf("%w: WORKER is ran but MODEL is not a model ID", errUsage)
		}
	case "not-run":
		if a.reply != "" || a.model != noneField {
			return requestArgs{}, fmt.Errorf("%w: WORKER is not-run but REPLY is not empty or MODEL is not none", errUsage)
		}
	default:
		return requestArgs{}, fmt.Errorf("%w: WORKER is neither ran nor not-run", errUsage)
	}
	if !isHex40(a.head) {
		return requestArgs{}, fmt.Errorf("%w: HEAD is not 40 hexadecimal characters", errUsage)
	}
	if err := validateOptionalPlan(a.plan); err != nil {
		return requestArgs{}, err
	}
	var ok bool
	if a.side, ok = parseSide(args[5]); !ok {
		return requestArgs{}, fmt.Errorf("%w: SIDE is neither heavy nor light", errUsage)
	}
	return a, nil
}

func rrRequestDecision(ctx context.Context, inv Invocation, args []string) (out string, err error) {
	a, err := parseRequestArgs(args)
	if err != nil {
		return "", err
	}
	var reply workerReply
	var formErr error
	if a.ran {
		if reply, formErr = readWorkerReply(inv.Dir, a.reply); errors.Is(formErr, errRequestReply) {
			return "", formErr
		}
	}

	// countErr is a failure of the count of the seen commits. It has already
	// decided the result, so a later failure to close what the count used
	// must not turn that result into a failure of the mode; it is only
	// written to standard error.
	var countErr error
	slot := newBatchSlot(ctx, inv)
	var s *rrState
	defer func() {
		var closeErr error
		if s != nil {
			s.closeInto(&closeErr)
		}
		slot.closeInto(&closeErr)
		switch {
		case closeErr == nil:
		case countErr != nil:
			_, _ = fmt.Fprintf(inv.Stderr, "%scannot close what the count used: %s\n", reviewRecordsStderrPrefix, errMsg(closeErr))
		case err == nil:
			err = closeErr
		}
	}()
	if s, err = loadBranch(ctx, inv, slot, a.head, a.plan); err != nil {
		return "", err
	}
	pats, err := s.loadHarnessPatterns(ctx)
	if err != nil {
		return "", err
	}

	switch {
	case !a.ran:
		return s.formatRequestDecision(outcomeNotRun, nil, noneField), nil
	case !modelpattern.MatchesAny(a.model, pats.high):
		// A reply of a model outside the high role reads as no reply.
		_, _ = fmt.Fprintf(inv.Stderr, "%sMODEL matches no high-role pattern, read as not-run\n", reviewRecordsStderrPrefix)
		return s.formatRequestDecision(outcomeNotRun, nil, noneField), nil
	case formErr != nil:
		return s.formatRequestDecision(outcomeMalformed, nil, a.model), nil
	}
	outcome := mapReply(reply, func() bool {
		var seen bool
		seen, countErr = s.allSeen(ctx, pats, a.side)
		return countErr == nil && seen
	})
	if countErr != nil {
		_, _ = fmt.Fprintf(inv.Stderr, "%scannot count the seen commits, read as unseen: %s\n", reviewRecordsStderrPrefix, errMsg(countErr))
	}
	return s.formatRequestDecision(outcome, reply.criteria, a.model), nil
}

// allSeen reports whether coverage, with LAST_REVIEWED none, would print ALL.
func (s *rrState) allSeen(ctx context.Context, pats rrPatterns, sd side) (bool, error) {
	judged, err := s.judgedSince(ctx, lastReviewedNone)
	if err != nil {
		return false, err
	}
	counted, err := s.judgeSeen(ctx, judged, seenRule{coverage: true, pats: pats, side: sd})
	if err != nil {
		return false, err
	}
	return counted == coverageAll, nil
}

// mapReply maps a reply of the accepted form to its row of the table; it
// calls allSeen only for a request without criterion 4.
func mapReply(r workerReply, allSeen func() bool) requestOutcome {
	switch r.decision {
	case replyAsk:
		return outcomeAsk
	case replySkip:
		if len(r.criteria) > 0 {
			return outcomeInconsistent
		}
		return outcomeSkip
	case replyRequest:
		switch {
		case len(r.criteria) == 0:
			return outcomeInconsistent
		case slices.Contains(r.criteria, criterionTrustBoundary):
			return outcomeCriterion4
		case allSeen():
			return outcomeSeen
		default:
			return outcomeUnseen
		}
	default:
		return outcomeMalformed
	}
}

// readWorkerReply reads the worker's reply from the file at path. The error
// wraps errRequestReply when the file cannot be read, and errReplyForm when
// what it holds, a file over the size limit included, is not of the accepted
// form.
func readWorkerReply(dir, path string) (workerReply, error) {
	raw, err := readCallerFile(dir, path, requestReplyMax, errRequestReply, errReplyForm)
	if err != nil {
		return workerReply{}, err
	}
	return parseWorkerReply(raw)
}

// parseWorkerReply reads one JSON object with exactly the members decision,
// criteria, and reason, and repairs nothing.
func parseWorkerReply(raw []byte) (workerReply, error) {
	bad := func(err error) (workerReply, error) {
		return workerReply{}, fmt.Errorf("%w: %w", errReplyForm, err)
	}
	object, err := strictjson.ParseObject(raw)
	if err != nil {
		return bad(err)
	}
	members, err := object.CollectOnly("decision", "criteria", "reason")
	if err != nil {
		return bad(err)
	}
	decision, err := strictjson.RequiredString(members, "decision")
	if err != nil {
		return bad(err)
	}
	var r workerReply
	switch decision {
	case "request":
		r.decision = replyRequest
	case "skip":
		r.decision = replySkip
	case "ask":
		r.decision = replyAsk
	default:
		return workerReply{}, fmt.Errorf("%w: unknown decision", errReplyForm)
	}
	criteria, err := strictjson.Required(members, "criteria")
	if err != nil {
		return bad(err)
	}
	values, err := criteria.AsArray()
	if err != nil {
		return bad(err)
	}
	for _, v := range values {
		n, err := v.AsNonNegativeInt64()
		if err != nil {
			return bad(err)
		}
		if n < criterionMin || n > criterionMax {
			return workerReply{}, fmt.Errorf("%w: a criterion is out of range", errReplyForm)
		}
		r.criteria = append(r.criteria, int(n))
	}
	if _, err := strictjson.RequiredStringAllowEmpty(members, "reason"); err != nil {
		return bad(err)
	}
	return r, nil
}

// formatRequestDecision writes the two output lines: the result with its
// cause, and the record line, whose criteria are sorted with repeats kept.
func (s *rrState) formatRequestDecision(o requestOutcome, criteria []int, model string) string {
	list := noneField
	if len(criteria) > 0 {
		var texts []string
		for _, n := range slices.Sorted(slices.Values(criteria)) {
			texts = append(texts, strconv.Itoa(n))
		}
		list = strings.Join(texts, ",")
	}
	return fmt.Sprintf("%s %s\n%s%s %s..%s (criteria: %s; cause: %s; model: %s)\n",
		o.result, o.cause, ManualReviewDecisionPrefix, o.result,
		s.mergeBase[:shortCommitLen], s.head[:shortCommitLen], list, o.cause, model)
}
