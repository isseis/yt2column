package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/fixprguard"
)

// errPRStateEncoding is an output value pr-state cannot encode: an item
// outside the list, or an outcome without exactly one value.
var errPRStateEncoding = errors.New("pr-state output cannot be encoded")

// prStateLimit is the time one pr-state run may take, all its reads
// together. The documents call pr-state with a longer time limit of their
// own, so the run returns its output before the caller gives up on it.
const prStateLimit = 8 * time.Minute

// prStateItem is an item pr-state reads, in the order it reads them. The zero
// value is not an item, so an unparsed --read value names none.
type prStateItem int

const (
	itemHead              prStateItem = iota + 1 // "head"
	itemInteractionLimits                        // "interaction-limits"
	itemMentions                                 // "mentions"
	itemReviewState                              // "review-state"
	itemList                                     // "list"
	itemCIChecks                                 // "ci-checks"
)

// prStateItems lists the items in reading order, for the guide's check.
func prStateItems() []prStateItem {
	return []prStateItem{itemHead, itemInteractionLimits, itemMentions, itemReviewState, itemList, itemCIChecks}
}

// name is the item's --read value and its key in the output.
func (i prStateItem) name() (string, bool) {
	switch i {
	case itemHead:
		return cmdHead, true
	case itemInteractionLimits:
		return cmdInteractionLimits, true
	case itemMentions:
		return cmdMentions, true
	case itemReviewState:
		return cmdReviewState, true
	case itemList:
		return cmdList, true
	case itemCIChecks:
		return cmdCIChecks, true
	default:
		return "", false
	}
}

// MarshalText names the item. A value outside the list is an error.
func (i prStateItem) MarshalText() ([]byte, error) {
	name, ok := i.name()
	if !ok {
		return nil, fmt.Errorf("%w: item has no name", errPRStateEncoding)
	}
	return []byte(name), nil
}

// parsePRStateItem reads one --read value; only an item's exact name counts.
func parsePRStateItem(s string) (prStateItem, bool) {
	for _, item := range prStateItems() {
		if name, _ := item.name(); name == s {
			return item, true
		}
	}
	return 0, false
}

// itemFlags are the value flags of each item. An item's flags are required
// when it is read and refused when it is not, except --head, which ci-checks
// takes optionally.
var itemFlags = map[prStateItem][]string{
	itemMentions:    {flagObservedBot, flagRequest},
	itemReviewState: {flagReview, flagReviewRequest},
	itemList:        {flagReviewer},
	itemCIChecks:    {flagHead},
}

// optionalItemFlags are the value flags an item takes but does not require.
var optionalItemFlags = map[string]struct{}{flagHead: {}}

// prStateItemsOf checks the shape of a parsed pr-state command line and
// returns its items in reading order: each --read value is an item, named
// once; each item read has its required value flags; and no value flag of an
// item not read is given. It reads no value, so it accepts the placeholders
// the documents write, and runs no gh.
func prStateItemsOf(inv invocation) ([]prStateItem, error) {
	read := map[prStateItem]struct{}{}
	for _, raw := range inv.multi[flagRead] {
		item, ok := parsePRStateItem(raw)
		if !ok {
			return nil, fmt.Errorf("%w: --%s: unknown item", errUsage, flagRead)
		}
		if _, dup := read[item]; dup {
			return nil, fmt.Errorf("%w: --%s: item named twice", errUsage, flagRead)
		}
		read[item] = struct{}{}
	}
	// parse already requires --read; this guards a caller that checks the
	// shape of a documented call without parse's required flags.
	if len(read) == 0 {
		return nil, fmt.Errorf("%w: --%s is required", errUsage, flagRead)
	}
	for _, item := range prStateItems() {
		_, isRead := read[item]
		for _, name := range itemFlags[item] {
			_, single := inv.values[name]
			given := single || len(inv.multi[name]) > 0
			_, optional := optionalItemFlags[name]
			switch {
			case isRead && !given && !optional:
				return nil, fmt.Errorf("%w: --%s is required with --%s %s", errUsage, name, flagRead, mustName(item))
			case !isRead && given:
				return nil, fmt.Errorf("%w: --%s needs --%s %s", errUsage, name, flagRead, mustName(item))
			}
		}
	}
	var items []prStateItem
	for _, item := range prStateItems() {
		if _, ok := read[item]; ok {
			items = append(items, item)
		}
	}
	return items, nil
}

// mustName is the name of an item of prStateItems.
func mustName(i prStateItem) string {
	name, _ := i.name()
	return name
}

// prStateRequest is a pr-state command line with every value checked: what
// the reads need, built before the first gh call.
type prStateRequest struct {
	items    []prStateItem
	pr       fixprguard.PRNumber
	mentions fixprguard.MentionScanRequest
	// reviews is one request per --review, in the order given.
	reviews []fixprguard.ReviewStateRequest
	// reviewers is the --reviewer list, read only with list.
	reviewers fixprguard.Reviewers
	// base is the --head value as a base; hasBase says it was given.
	base    fixprguard.BaseHead
	hasBase bool
}

// has reports whether item is read.
func (r prStateRequest) has(item prStateItem) bool {
	return slices.Contains(r.items, item)
}

// buildPRStateRequest checks every value of a pr-state command line whose
// shape prStateItemsOf accepted, through the same checks the standalone
// subcommands use, and builds the requests. It runs no gh, so no value is
// found wrong after a read has started.
func buildPRStateRequest(inv invocation, items []prStateItem) (prStateRequest, error) {
	pr, err := fixprguard.ParsePRNumber(inv.arg)
	if err != nil {
		return prStateRequest{}, err
	}
	req := prStateRequest{items: items, pr: pr}
	if req.has(itemMentions) {
		if req.mentions, err = mentionScanRequest(pr, inv.multi[flagObservedBot], inv.multi[flagRequest]); err != nil {
			return prStateRequest{}, err
		}
	}
	if req.has(itemReviewState) {
		if req.reviews, err = reviewStateRequests(pr, inv.multi[flagReview], inv.multi[flagReviewRequest]); err != nil {
			return prStateRequest{}, err
		}
	}
	if req.has(itemList) {
		if req.reviewers, err = fixprguard.ParseReviewers(inv.multi[flagReviewer]); err != nil {
			return prStateRequest{}, fmt.Errorf("--%s: %w", flagReviewer, err)
		}
	}
	if head, hasHead := inv.values[flagHead]; hasHead {
		// The builder ci-checks uses checks the empty value; ExpectedBaseHead
		// checks the form, as CIChecks does.
		ci, err := ciChecksRequest(pr, head, hasHead)
		if err != nil {
			return prStateRequest{}, err
		}
		if req.base, err = fixprguard.ExpectedBaseHead(ci.ExpectedHead); err != nil {
			return prStateRequest{}, fmt.Errorf("--%s: %w", flagHead, err)
		}
		req.hasBase = true
	}
	return req, nil
}

// reviewStateRequests builds one review state request per --review value
// (PROFILE=LOGIN, read as --observed-bot is), with the texts of the
// --review-request values (PROFILE=TEXT) of its profile in the order given.
// A profile named by two --review values, a --review without a
// --review-request, and a --review-request whose profile no --review names
// are ErrInvalidInput.
func reviewStateRequests(pr fixprguard.PRNumber, reviews, texts []string) ([]fixprguard.ReviewStateRequest, error) {
	bots := make([]fixprguard.ObservedBot, 0, len(reviews))
	byProfile := map[fixprguard.ReviewProfile][]string{}
	for _, raw := range reviews {
		bot, err := fixprguard.ParseObservedBot(raw)
		if err != nil {
			return nil, fmt.Errorf("--%s: %w", flagReview, err)
		}
		if _, dup := byProfile[bot.Profile]; dup {
			return nil, fmt.Errorf("--%s: %w: profile named twice", flagReview, fixprguard.ErrInvalidInput)
		}
		byProfile[bot.Profile] = []string{}
		bots = append(bots, bot)
	}
	for _, raw := range texts {
		profileRaw, text, ok := strings.Cut(raw, "=")
		if !ok {
			return nil, fmt.Errorf("--%s: %w: review request grammar", flagReviewRequest, fixprguard.ErrInvalidInput)
		}
		profile, err := fixprguard.ParseReviewProfile(profileRaw)
		if err != nil {
			return nil, fmt.Errorf("--%s: %w", flagReviewRequest, err)
		}
		got, ok := byProfile[profile]
		if !ok {
			return nil, fmt.Errorf("--%s: %w: profile without --%s", flagReviewRequest, fixprguard.ErrInvalidInput, flagReview)
		}
		byProfile[profile] = append(got, text)
	}
	out := make([]fixprguard.ReviewStateRequest, 0, len(bots))
	for _, bot := range bots {
		req, err := reviewStateRequest(pr, bot.Profile, bot.Reviewer, byProfile[bot.Profile], flagReviewRequest)
		if err != nil {
			return nil, err
		}
		out = append(out, req)
	}
	return out, nil
}

// outcome is a head or list item: exactly one of ok and stop is set, and it
// is encoded as that one value, the output the standalone subcommand prints.
type outcome[T any] struct {
	ok   *T
	stop *stopReport
}

// MarshalJSON encodes the one value that is set, as encode does (no HTML
// escaping), so the bytes are those the standalone subcommand prints.
func (o outcome[T]) MarshalJSON() ([]byte, error) {
	switch {
	case o.ok != nil && o.stop == nil:
		return encode(o.ok)
	case o.stop != nil && o.ok == nil:
		return encode(o.stop)
	default:
		return nil, fmt.Errorf("%w: outcome must hold exactly one value", errPRStateEncoding)
	}
}

// prStateResults holds one member per item read.
type prStateResults struct {
	Head              *outcome[fixprguard.HeadInfo]     `json:"head,omitempty"`
	InteractionLimits *fixprguard.InteractionLimitsInfo `json:"interaction-limits,omitempty"`
	Mentions          *fixprguard.MentionScanResult     `json:"mentions,omitempty"`
	ReviewState       []fixprguard.PRReviewState        `json:"review-state,omitempty"`
	List              *outcome[fixprguard.ThreadList]   `json:"list,omitempty"`
	CIChecks          *fixprguard.CIChecksResult        `json:"ci-checks,omitempty"`
}

// prStateOutput is pr-state's output.
type prStateOutput struct {
	Protocol         int                   `json:"protocol"`
	Stop             string                `json:"stop,omitempty"` // exit code 1 only
	Items            prStateResults        `json:"items"`
	NotRead          []prStateItem         `json:"notRead"`
	DeadlineExceeded bool                  `json:"deadlineExceeded"`
	HeadMatch        *fixprguard.HeadMatch `json:"headMatch,omitempty"`
}

// prStateStop names the item that stopped and its stop kind, for the exit
// code 1 output and diagnostic, and keeps the item's error as the item's
// read returned it, before it became the stop output: wait tells a gh call
// that failed from another list stop by it.
type prStateStop struct {
	item prStateItem
	kind string
	err  error
}

// prState reads the items a command line names and prints them as one JSON
// line.
//
// Contract: every value is checked before the first gh call, so a usage
// error (exit 2) reads nothing. The items are read one after another in
// prStateItems' order under one deadline of e.prStateLimit; an item past it
// gets the result its standalone subcommand gives for a timeout. A head stop
// reads no other item and no base, which are then listed in notRead. Exit 1
// is a head or list stop, printed with every item's result and a one-line
// diagnostic naming only the item, its stop kind, and whether the deadline
// passed; exit 0 is any other result. An item function's ErrInvalidInput
// discards every result and exits 2. No text GitHub returned reaches standard
// error.
func prState(ctx context.Context, inv invocation, e env) (any, int, error) {
	items, err := prStateItemsOf(inv)
	if err != nil {
		return nil, 0, err
	}
	req, err := buildPRStateRequest(inv, items)
	if err != nil {
		return nil, 0, err
	}
	var g *fixprguard.GitHub
	if req.has(itemList) {
		g, err = fixprguard.NewGitHub(e.gh, req.reviewers)
	} else {
		g, err = fixprguard.NewGitHubWithoutReviewer(e.gh)
	}
	if err != nil {
		return nil, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, e.prStateLimit)
	defer cancel()
	out, stopped, err := readPRState(ctx, g, req)
	if err != nil {
		return nil, 0, err
	}
	// Decided from the deadline's own state, never from an error's text.
	out.DeadlineExceeded = errors.Is(ctx.Err(), context.DeadlineExceeded)
	return renderPRState(e, out, stopped)
}

// readPRState runs the reads in order and returns the output without
// DeadlineExceeded, and the stop of a head or list item, if any, with the
// error the item's read returned. pr-state and wait share it, so a round of
// wait reads each item as pr-state does.
func readPRState(ctx context.Context, g *fixprguard.GitHub, req prStateRequest) (prStateOutput, *prStateStop, error) {
	out := prStateOutput{Protocol: fixprguard.Protocol, NotRead: []prStateItem{}}
	var stopped *prStateStop
	if req.has(itemHead) {
		info, headErr := g.Head(ctx, req.pr)
		if headErr != nil {
			report, err := itemStop(headErr)
			if err != nil {
				return prStateOutput{}, nil, err
			}
			out.Items.Head = &outcome[fixprguard.HeadInfo]{stop: &report}
			out.NotRead = append(out.NotRead, req.items[1:]...)
			return out, &prStateStop{item: itemHead, kind: report.Stop, err: headErr}, nil
		}
		out.Items.Head = &outcome[fixprguard.HeadInfo]{ok: &info}
	}
	if req.has(itemInteractionLimits) {
		info := g.InteractionLimits(ctx, req.pr)
		info.Protocol = fixprguard.Protocol
		out.Items.InteractionLimits = &info
	}
	needBase := req.has(itemReviewState) || req.has(itemCIChecks)
	base := req.base
	if needBase && !req.hasBase {
		base = g.ReadBaseHead(ctx, req.pr)
	}
	if req.has(itemMentions) {
		res, err := g.PRMentions(ctx, req.mentions)
		if err != nil {
			return prStateOutput{}, nil, err
		}
		res.Protocol = fixprguard.Protocol
		out.Items.Mentions = &res
	}
	if req.has(itemReviewState) {
		out.Items.ReviewState = make([]fixprguard.PRReviewState, 0, len(req.reviews))
		for _, r := range req.reviews {
			state, err := g.PRReviewState(ctx, r)
			if err != nil {
				return prStateOutput{}, nil, fmt.Errorf("--%s: %w", flagReviewRequest, err)
			}
			state.Protocol = fixprguard.Protocol
			out.Items.ReviewState = append(out.Items.ReviewState, state)
		}
	}
	if req.has(itemList) {
		list, listErr := g.ListWithin(ctx, req.pr)
		if listErr != nil {
			report, err := itemStop(listErr)
			if err != nil {
				return prStateOutput{}, nil, err
			}
			out.Items.List = &outcome[fixprguard.ThreadList]{stop: &report}
			stopped = &prStateStop{item: itemList, kind: report.Stop, err: listErr}
		} else {
			out.Items.List = &outcome[fixprguard.ThreadList]{ok: &list}
		}
	}
	if req.has(itemCIChecks) {
		res, err := g.CIChecksAt(ctx, req.pr, base)
		if err != nil {
			return prStateOutput{}, nil, fmt.Errorf("--%s: %w", flagHead, err)
		}
		res.Protocol = fixprguard.Protocol
		out.Items.CIChecks = &res
	}
	if needBase {
		match := fixprguard.JudgeHeadMatch(fixprguard.HeadMatchInput{
			Base:         base,
			ReviewStates: out.Items.ReviewState,
			CIChecks:     out.Items.CIChecks,
		})
		out.HeadMatch = &match
	}
	return out, stopped, nil
}

// itemStop turns a head or list error into the stop output its standalone
// subcommand prints with exit code 1. ErrInvalidInput, which the standalone
// subcommand exits 2 with, is returned as it is.
func itemStop(err error) (stopReport, error) {
	if errors.Is(err, fixprguard.ErrInvalidInput) {
		return stopReport{}, err
	}
	return stopOutput(err), nil
}

// renderPRState encodes out. With a stop it sets the top-level stop, writes
// the one-line diagnostic after the output is encoded, and exits 1. An
// output that cannot be encoded is an error, which run reports as the failed
// stop.
func renderPRState(e env, out prStateOutput, stopped *prStateStop) (any, int, error) {
	code := exitContinue
	if stopped != nil {
		out.Stop = stopped.kind
		code = exitStop
	}
	data, err := encode(out)
	if err != nil {
		return nil, 0, fmt.Errorf("pr-state output: %w", err)
	}
	if stopped != nil {
		suffix := ""
		if out.DeadlineExceeded {
			suffix = " (timed out)"
		}
		_, _ = fmt.Fprintf(e.stderr, "fixprguard: %s: %s: %s%s\n", cmdPRState, mustName(stopped.item), stopped.kind, suffix)
	}
	return string(data), code, nil
}
