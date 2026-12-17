package main

import (
	"context"
	"fmt"
	"time"

	"github.com/isseis/yt2column/internal/fixprguard"
)

const (
	// waitCallLimit is the time one wait call may take before it returns
	// call-limit. With waitDelay for the pipes of a gh it stopped and the
	// time to write the output, the call returns before eight minutes, so a
	// caller's nine-minute time limit never cuts it short.
	waitCallLimit = 7*time.Minute + 30*time.Second
	// waitInterval is the time between a round that asks to read again and
	// the next round.
	waitInterval = 30 * time.Second
)

// waitFlagRule is how a target takes one of wait's value flags. The zero
// value refuses the flag, so a flag a target's table does not name is
// refused.
type waitFlagRule int

const (
	waitFlagRefused   waitFlagRule = iota
	waitFlagRequired               // required with --start and --resume
	waitFlagStartOnly              // required with --start, refused with --resume
	waitFlagOptional
)

// waitValueFlags are wait's flags that carry the target's values: every flag
// but --protocol, --for, --start, and --resume.
var waitValueFlags = []string{
	flagHead, flagReviewer, flagObservedBot, flagRequest, flagReview, flagReviewRequest,
	flagKnownThreads, flagWaitingRows, flagApprovedURLs, flagPostedRequest,
}

// waitTargetFlags is how each target takes each value flag. ci reads list
// and ci-checks with --head as its base; the review targets read mentions
// and review-state, all rows or the chosen one.
var waitTargetFlags = map[fixprguard.WaitTarget]map[string]waitFlagRule{
	fixprguard.WaitTargetCI: {
		flagHead:         waitFlagRequired,
		flagReviewer:     waitFlagRequired,
		flagKnownThreads: waitFlagRequired,
	},
	fixprguard.WaitTargetReviews: {
		flagObservedBot:   waitFlagRequired,
		flagRequest:       waitFlagRequired,
		flagReview:        waitFlagRequired,
		flagReviewRequest: waitFlagRequired,
		flagWaitingRows:   waitFlagStartOnly,
		flagApprovedURLs:  waitFlagOptional,
	},
	fixprguard.WaitTargetChosenReview: {
		flagObservedBot:   waitFlagRequired,
		flagRequest:       waitFlagRequired,
		flagReview:        waitFlagRequired,
		flagReviewRequest: waitFlagRequired,
		flagApprovedURLs:  waitFlagOptional,
		flagPostedRequest: waitFlagOptional,
	},
}

// waitTargetOf checks the shape of a parsed wait command line and returns its
// target: --for names a target; exactly one of --start and --resume is given;
// the target's required flags are given and no flag it refuses is; and
// chosen-review has exactly one --review. It reads no value, so it accepts
// the placeholders the documents write, and runs no gh. Each error names the
// rule it broke and no value.
func waitTargetOf(inv invocation) (fixprguard.WaitTarget, error) {
	target, ok := waitTargetNamed(inv.values[flagFor])
	if !ok {
		return 0, fmt.Errorf("%w: --%s: unknown target", errUsage, flagFor)
	}
	_, start := inv.values[flagStart]
	_, resume := inv.values[flagResume]
	if start == resume {
		return 0, fmt.Errorf("%w: exactly one of --%s and --%s", errUsage, flagStart, flagResume)
	}
	name := waitTargetName(target)
	rules := waitTargetFlags[target]
	for _, flagName := range waitValueFlags {
		_, single := inv.values[flagName]
		given := single || len(inv.multi[flagName]) > 0
		switch rules[flagName] {
		case waitFlagRequired:
			if !given {
				return 0, fmt.Errorf("%w: --%s is required with --%s %s", errUsage, flagName, flagFor, name)
			}
		case waitFlagStartOnly:
			if start && !given {
				return 0, fmt.Errorf("%w: --%s is required with --%s", errUsage, flagName, flagStart)
			}
			if resume && given {
				return 0, fmt.Errorf("%w: --%s: given with --%s", errUsage, flagName, flagResume)
			}
		case waitFlagOptional:
		default:
			if given {
				return 0, fmt.Errorf("%w: --%s is not taken with --%s %s", errUsage, flagName, flagFor, name)
			}
		}
	}
	if target == fixprguard.WaitTargetChosenReview && len(inv.multi[flagReview]) != 1 {
		return 0, fmt.Errorf("%w: --%s: exactly one with --%s %s", errUsage, flagReview, flagFor, name)
	}
	return target, nil
}

// waitTargetNamed reads a --for value; only a target's exact name counts.
func waitTargetNamed(s string) (fixprguard.WaitTarget, bool) {
	for _, t := range fixprguard.WaitTargets() {
		if waitTargetName(t) == s {
			return t, true
		}
	}
	return 0, false
}

// waitTargetName is the name of a target of fixprguard.WaitTargets.
func waitTargetName(t fixprguard.WaitTarget) string {
	name, _ := t.MarshalText()
	return string(name)
}

// waitRequest is a wait command line with every value checked, built before
// the first gh call. read is the request of every round, and for ci of a
// round that reads list; readNoList is a ci round's that does not.
type waitRequest struct {
	read       prStateRequest
	readNoList prStateRequest
	binding    fixprguard.WaitBinding
	lists      fixprguard.WaitLists
	// state is new for --start and decoded from the token for --resume.
	state fixprguard.WaitState
}

// buildWaitRequest checks every value of a wait command line whose shape
// waitTargetOf accepted and builds the request: the item values through the
// checks pr-state uses, then the lists, the posted request ID, and the
// waiting rows or the token, the token against the wall-clock time now. It
// runs no gh.
func buildWaitRequest(inv invocation, target fixprguard.WaitTarget, now time.Time) (waitRequest, error) {
	items := []prStateItem{itemMentions, itemReviewState}
	if target == fixprguard.WaitTargetCI {
		items = []prStateItem{itemList, itemCIChecks}
	}
	read, err := buildPRStateRequest(inv, items)
	if err != nil {
		return waitRequest{}, err
	}
	req := waitRequest{read: read, readNoList: read}
	req.readNoList.items = []prStateItem{itemCIChecks}
	var posted *fixprguard.RequestID
	if raw, ok := inv.values[flagPostedRequest]; ok {
		id, err := fixprguard.ParseRequestID(raw)
		if err != nil {
			return waitRequest{}, fmt.Errorf("--%s: %w", flagPostedRequest, err)
		}
		posted = &id
	}
	values := fixprguard.NewWaitItemValues(inv.values[flagHead], inv.multi[flagReviewer], inv.multi[flagObservedBot],
		inv.multi[flagRequest], inv.multi[flagReview], inv.multi[flagReviewRequest])
	req.binding = fixprguard.NewWaitBinding(target, read.pr, values, posted)
	if raw, ok := inv.values[flagKnownThreads]; ok {
		if req.lists.KnownThreads, err = fixprguard.ParseKnownThreads(raw); err != nil {
			return waitRequest{}, fmt.Errorf("--%s: %w", flagKnownThreads, err)
		}
	}
	if raw, ok := inv.values[flagApprovedURLs]; ok {
		if req.lists.ApprovedURLs, err = fixprguard.ParseApprovedURLs(raw); err != nil {
			return waitRequest{}, fmt.Errorf("--%s: %w", flagApprovedURLs, err)
		}
	}
	if token, ok := inv.values[flagResume]; ok {
		if req.state, err = fixprguard.DecodeWaitState(token, req.binding, now); err != nil {
			return waitRequest{}, fmt.Errorf("--%s: %w", flagResume, err)
		}
		return req, nil
	}
	var rows []fixprguard.ReviewProfile
	if raw, ok := inv.values[flagWaitingRows]; ok {
		profiles := make([]fixprguard.ReviewProfile, 0, len(read.reviews))
		for _, r := range read.reviews {
			profiles = append(profiles, r.Profile)
		}
		if rows, err = fixprguard.ParseWaitingRows(raw, profiles); err != nil {
			return waitRequest{}, fmt.Errorf("--%s: %w", flagWaitingRows, err)
		}
	}
	req.state = fixprguard.NewWaitState(req.binding, now, rows)
	return req, nil
}

// waitOutput is wait's output.
type waitOutput struct {
	Protocol  int                      `json:"protocol"`
	Stop      string                   `json:"stop,omitempty"` // exit code 1 only
	Returned  fixprguard.WaitReturn    `json:"returned"`
	Limit     fixprguard.WaitLimit     `json:"limit"`
	LimitItem fixprguard.WaitLimitItem `json:"limitItem"`
	// LimitProfile is the row of a review-state limitItem, "" otherwise.
	LimitProfile string   `json:"limitProfile"`
	Resume       string   `json:"resume"`
	Last         waitLast `json:"last"`
}

// waitLast is the latest result of each item read, in pr-state's shape: list
// is the call's latest list read, which a ci round makes only every two
// minutes.
type waitLast struct {
	Items     prStateResults       `json:"items"`
	HeadMatch fixprguard.HeadMatch `json:"headMatch"`
}

// wait reads the items of one target in rounds until a round gives a reason
// to return, and prints the reason, the latest result of each item, and the
// token that continues the wait, as one JSON line.
//
// Contract: every value, the token included, is checked before the first gh
// call, so a usage error (exit 2) reads nothing. Each round reads its items
// through pr-state's reads, under the call's deadline of e.waitCallLimit
// from the end of the checks, so an item past it gets its timeout result;
// fixprguard.JudgeWaitRound decides the round after the elapsed time is
// added. A round asked to be read again after the interval starts
// waitInterval after the last one ended, or returns call-limit at the
// deadline. Exit 1 is a list stop that is not a failed gh call, with the
// top-level stop and a one-line diagnostic naming only the stop kind, or the
// failed stop when the token or the output cannot be encoded; exit 0 is
// every other return. An item read's ErrInvalidInput discards every
// result and exits 2. No text GitHub returned reaches the output, the token,
// or standard error, and nothing is written to GitHub, git, or a file.
func wait(ctx context.Context, inv invocation, e env) (any, int, error) {
	out, code, err := runWait(ctx, inv, e)
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", cmdWait, err)
	}
	return out, code, nil
}

func runWait(ctx context.Context, inv invocation, e env) (any, int, error) {
	target, err := waitTargetOf(inv)
	if err != nil {
		return nil, 0, err
	}
	req, err := buildWaitRequest(inv, target, e.clock.now())
	if err != nil {
		return nil, 0, err
	}
	var g *fixprguard.GitHub
	if target == fixprguard.WaitTargetCI {
		g, err = fixprguard.NewGitHub(e.gh, req.read.reviewers)
	} else {
		g, err = fixprguard.NewGitHubWithoutReviewer(e.gh)
	}
	if err != nil {
		return nil, 0, err
	}
	start := e.clock.now()
	w := &waitRounds{e: e, g: g, req: req, deadline: start.Add(e.waitCallLimit), counted: start}
	d, err := w.loop(ctx)
	if err != nil {
		return nil, 0, err
	}
	w.count()
	return w.render(d)
}

// waitRounds is one wait call's rounds: the request, its state, the
// deadline, and the latest result of each item.
type waitRounds struct {
	e        env
	g        *fixprguard.GitHub
	req      waitRequest
	deadline time.Time
	// counted is the time up to which the call's time is added to the state.
	counted time.Time
	last    waitLast
	// listStop is the list stop of the latest round, nil when that round
	// read no list or read it.
	listStop *prStateStop
}

// count adds the call's time since the last count to the state.
func (w *waitRounds) count() {
	now := w.e.clock.now()
	w.req.state.AddElapsed(now.Sub(w.counted))
	w.counted = now
}

// loop runs rounds until the judgment returns, or until a round would start
// at or after the deadline, which returns call-limit. The first round always
// runs.
//
// A done ctx is reported as call-limit too, so the caller resumes the wait
// with the token instead of losing it.
func (w *waitRounds) loop(ctx context.Context) (fixprguard.WaitDecision, error) {
	target := w.req.binding.Target()
	for first := true; ; first = false {
		if !first && (ctx.Err() != nil || !w.e.clock.now().Before(w.deadline)) {
			return fixprguard.WaitDecision{Next: fixprguard.WaitNextReturn, Return: fixprguard.WaitReturnCallLimit}, nil
		}
		// The time up to the round's start counts before ListDue, which
		// reads it.
		w.count()
		read := w.req.read
		if target == fixprguard.WaitTargetCI && !w.req.state.ListDue() {
			read = w.req.readNoList
		}
		round, err := w.read(ctx, read)
		if err != nil {
			return fixprguard.WaitDecision{}, err
		}
		w.count()
		d := fixprguard.JudgeWaitRound(&w.req.state, round, w.req.lists)
		switch d.Next {
		case fixprguard.WaitNextAfterDelay:
			w.e.clock.sleep(ctx, waitInterval, w.deadline)
		case fixprguard.WaitNextAtOnce:
		default:
			return d, nil
		}
	}
}

// read runs one round's reads under the deadline, keeps each item's result
// as the latest, and returns the round for the judgment.
func (w *waitRounds) read(ctx context.Context, req prStateRequest) (fixprguard.WaitRound, error) {
	rctx, cancel := w.e.clock.readContext(ctx, w.deadline)
	defer cancel()
	out, stopped, err := readPRState(rctx, w.g, req)
	if err != nil {
		return fixprguard.WaitRound{}, err
	}
	round := fixprguard.WaitRound{Mentions: out.Items.Mentions, ReviewStates: out.Items.ReviewState, CIChecks: out.Items.CIChecks}
	if out.HeadMatch != nil {
		round.HeadMatch = *out.HeadMatch
		w.last.HeadMatch = *out.HeadMatch
	}
	w.last.Items.Mentions = out.Items.Mentions
	w.last.Items.ReviewState = out.Items.ReviewState
	w.last.Items.CIChecks = out.Items.CIChecks
	w.listStop = nil
	if out.Items.List != nil {
		w.last.Items.List = out.Items.List
		if stopped != nil && stopped.item == itemList {
			round.ListErr = stopped.err
			w.listStop = stopped
		} else {
			round.List = out.Items.List.ok
		}
	}
	return round, nil
}

// render encodes the output of the decision d with the state's token. A
// stop-result of a round whose list stopped for another reason than a failed
// gh call sets the top-level stop, writes the one-line diagnostic after the
// output is encoded, and exits 1. A token or an output that cannot be
// encoded is an error, which run reports as the failed stop.
func (w *waitRounds) render(d fixprguard.WaitDecision) (any, int, error) {
	token, err := w.req.state.Token()
	if err != nil {
		return nil, 0, fmt.Errorf("token: %w", err)
	}
	out := waitOutput{
		Protocol:  fixprguard.Protocol,
		Returned:  d.Return,
		Limit:     d.Limit,
		LimitItem: d.LimitItem,
		Resume:    token,
		Last:      w.last,
	}
	if d.LimitItem == fixprguard.WaitLimitItemReviewState {
		name, err := d.LimitRow.MarshalText()
		if err != nil {
			return nil, 0, fmt.Errorf("limit row: %w", err)
		}
		out.LimitProfile = string(name)
	}
	code := exitContinue
	stopped := d.Return == fixprguard.WaitReturnStopResult && w.listStop != nil && !fixprguard.IsGHCallFailure(w.listStop.err)
	if stopped {
		out.Stop = w.listStop.kind
		code = exitStop
	}
	data, err := encode(out)
	if err != nil {
		return nil, 0, fmt.Errorf("output: %w", err)
	}
	if stopped {
		_, _ = fmt.Fprintf(w.e.stderr, "fixprguard: %s: %s: %s\n", cmdWait, cmdList, out.Stop)
	}
	return string(data), code, nil
}
