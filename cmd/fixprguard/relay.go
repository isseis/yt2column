package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/isseis/yt2column/internal/fixprguard"
)

// relayStop carries the take token's baseline with a relay review's error, so
// a git-state-changed stop can print it (stopOutput).
type relayStop struct {
	err  error
	base fixprguard.Baseline
}

func (e *relayStop) Error() string { return e.err.Error() }
func (e *relayStop) Unwrap() error { return e.err }

// withBaseline wraps a relay subcommand's error with token's baseline.
func withBaseline(err error, token fixprguard.RelayToken) error {
	if err == nil {
		return nil
	}
	return &relayStop{err: err, base: token.Baseline()}
}

// relayArgs are the values every subcommand after relay-take shares: the PR
// number (the decimal number only), the token, and the result digest.
type relayArgs struct {
	pr     fixprguard.PRNumber
	token  fixprguard.RelayToken
	digest string
}

func parseRelayArgs(inv invocation) (relayArgs, error) {
	pr, err := fixprguard.ParsePRNumber(inv.arg)
	if err != nil {
		return relayArgs{}, err
	}
	token, err := fixprguard.ParseRelayToken(inv.values[flagToken])
	if err != nil {
		return relayArgs{}, err
	}
	return relayArgs{pr: pr, token: token, digest: inv.values[flagResultDigest]}, nil
}

// relayPRArg reads the PR argument of a subcommand that runs gh: the decimal
// number for every subcommand but relay-check and relay-take, which also
// take a pull request URL of the repository.
func relayPRArg(arg string, urlAllowed bool) (fixprguard.RelayPRArg, error) {
	if !urlAllowed {
		if _, err := fixprguard.ParsePRNumber(arg); err != nil {
			return fixprguard.RelayPRArg{}, err
		}
	}
	return fixprguard.ParseRelayPRArg(arg)
}

// parseFindingNumbers reads the values of --fix or --fixed: F, then a
// positive decimal number without a leading zero.
func parseFindingNumbers(name string, raw []string) ([]int, error) {
	out := make([]int, 0, len(raw))
	for _, s := range raw {
		digits, ok := strings.CutPrefix(s, "F")
		n, err := strconv.Atoi(digits)
		if !ok || err != nil || n < 1 || strconv.Itoa(n) != digits {
			return nil, fmt.Errorf("%w: --%s", fixprguard.ErrInvalidInput, name)
		}
		out = append(out, n)
	}
	return out, nil
}

// parseCount reads a count flag: a non-negative decimal number without a sign
// or a leading zero.
func parseCount(inv invocation, name string) (int, error) {
	s := inv.values[name]
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || strconv.Itoa(n) != s {
		return 0, fmt.Errorf("%w: --%s", fixprguard.ErrInvalidInput, name)
	}
	return n, nil
}

func relayCheck(ctx context.Context, inv invocation, e env, w *fixprguard.Worktree) (any, int, error) {
	arg, err := relayPRArg(inv.arg, true)
	if err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	result, err := w.RelayCheck(ctx, g, arg)
	return result, exitContinue, err
}

// relayPromptOutput is relay-prompt's output.
type relayPromptOutput struct {
	Protocol           int    `json:"protocol"`
	PR                 int    `json:"pr"`
	PromptID           string `json:"promptId"`
	PromptFile         string `json:"promptFile"`
	ResultFile         string `json:"resultFile"`
	Token              string `json:"token"`
	Head               string `json:"head"`
	PerspectiveChanged bool   `json:"perspectiveChanged"`
}

// openPromptsOutput is relay-prompt's output when other prompts are open: it
// exits 3 for the user to confirm them with --accept-open.
type openPromptsOutput struct {
	Protocol    int      `json:"protocol"`
	OpenPrompts []string `json:"openPrompts"`
}

func relayPrompt(ctx context.Context, inv invocation, e env, w *fixprguard.Worktree) (any, int, error) {
	arg, err := relayPRArg(inv.arg, false)
	if err != nil {
		return nil, 0, err
	}
	var accept []fixprguard.RelayPromptID
	for _, s := range inv.multi[flagAcceptOpen] {
		id, err := fixprguard.ParseRelayPromptID(s)
		if err != nil {
			return nil, 0, err
		}
		accept = append(accept, id)
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	res, err := w.RelayPrompt(ctx, g, fixprguard.RelayPromptRequest{
		PR: arg, InputsFile: inv.values[flagInputs], AnswersFile: inv.values[flagAnswers],
		MaterialFile: inv.values[flagMaterial], AcceptOpen: accept, Now: time.Now().UTC(),
	})
	if openErr, ok := errors.AsType[*fixprguard.OpenPromptsError](err); ok {
		out := openPromptsOutput{Protocol: fixprguard.Protocol, OpenPrompts: []string{}}
		for _, id := range openErr.IDs {
			out.OpenPrompts = append(out.OpenPrompts, id.String())
		}
		return out, exitAsk, nil
	}
	if err != nil {
		return nil, 0, err
	}
	return relayPromptOutput{
		Protocol: fixprguard.Protocol, PR: res.PR.Int(), PromptID: res.PromptID.String(),
		PromptFile: res.PromptFile, ResultFile: res.ResultFile, Token: res.Token.String(),
		Head: res.Head, PerspectiveChanged: res.PerspectiveChanged,
	}, exitContinue, nil
}

func relayTake(ctx context.Context, inv invocation, e env, w *fixprguard.Worktree) (any, int, error) {
	arg, err := relayPRArg(inv.arg, true)
	if err != nil {
		return nil, 0, err
	}
	token, err := fixprguard.ParseRelayToken(inv.arg2)
	if err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	result, err := w.RelayTake(ctx, g, fixprguard.RelayTakeRequest{PR: arg, Token: token, FindingsOut: inv.values[flagFindingsOut]})
	return result, exitContinue, withBaseline(err, token)
}

// relayChanges exits 3 when a change is to be confirmed, with the changes.
func relayChanges(ctx context.Context, inv invocation, w *fixprguard.Worktree) (any, int, error) {
	a, err := parseRelayArgs(inv)
	if err != nil {
		return nil, 0, err
	}
	fixes, err := parseFindingNumbers(flagFix, inv.multi[flagFix])
	if err != nil {
		return nil, 0, err
	}
	result, err := w.RelayChanges(ctx, fixprguard.RelayChangesRequest{PR: a.pr, Token: a.token, ResultDigest: a.digest, Fix: fixes})
	if err != nil {
		return nil, 0, withBaseline(err, a.token)
	}
	if len(result.Confirm) != 0 {
		return result, exitAsk, nil
	}
	return result, exitContinue, nil
}

func relayFinish(ctx context.Context, inv invocation, w *fixprguard.Worktree) (any, int, error) {
	a, err := parseRelayArgs(inv)
	if err != nil {
		return nil, 0, err
	}
	fixes, err := parseFindingNumbers(flagFix, inv.multi[flagFix])
	if err != nil {
		return nil, 0, err
	}
	judged, err := fixprguard.ParseJudgedSetID(inv.values[flagJudgedSet])
	if err != nil {
		return nil, 0, err
	}
	var accept fixprguard.JudgedSetID
	if s, given := inv.values[flagAcceptExecution]; given {
		if accept, err = fixprguard.ParseJudgedSetID(s); err != nil {
			return nil, 0, err
		}
	}
	result, err := w.RelayFinish(ctx, fixprguard.RelayFinishRequest{
		PR: a.pr, Token: a.token, ResultDigest: a.digest, Fix: fixes,
		JudgedSet: judged, AcceptExecution: accept, MessageFile: inv.values[flagMessageFile],
	})
	return result, exitContinue, withBaseline(err, a.token)
}

func relayRecord(ctx context.Context, inv invocation, w *fixprguard.Worktree) (any, int, error) {
	a, err := parseRelayArgs(inv)
	if err != nil {
		return nil, 0, err
	}
	var counts fixprguard.RelayCounts
	for _, c := range []struct {
		name string
		to   *int
	}{
		{flagNecessary, &counts.Necessary},
		{flagOptional, &counts.Optional},
		{flagRejected, &counts.Rejected},
		{flagUnverified, &counts.Unverified},
	} {
		if *c.to, err = parseCount(inv, c.name); err != nil {
			return nil, 0, err
		}
	}
	fixed, err := parseFindingNumbers(flagFixed, inv.multi[flagFixed])
	if err != nil {
		return nil, 0, err
	}
	result, err := w.RelayRecord(ctx, fixprguard.RelayRecordRequest{PR: a.pr, Token: a.token, ResultDigest: a.digest, Counts: counts, Fixed: fixed})
	return result, exitContinue, withBaseline(err, a.token)
}

func relayPush(ctx context.Context, inv invocation, e env, w *fixprguard.Worktree) (any, int, error) {
	a, err := parseRelayArgs(inv)
	if err != nil {
		return nil, 0, err
	}
	arg, err := relayPRArg(inv.arg, false)
	if err != nil {
		return nil, 0, err
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	result, err := w.RelayPush(ctx, g, fixprguard.RelayPushRequest{PR: arg, Token: a.token, ResultDigest: a.digest, Commit: inv.values[flagCommit]})
	return result, exitContinue, withBaseline(err, a.token)
}

func relaySection(ctx context.Context, inv invocation, e env, w *fixprguard.Worktree) (any, int, error) {
	a, err := parseRelayArgs(inv)
	if err != nil {
		return nil, 0, err
	}
	arg, err := relayPRArg(inv.arg, false)
	if err != nil {
		return nil, 0, err
	}
	correction, given := inv.values[flagCorrectionFile]
	if given && correction == "" {
		return nil, 0, fmt.Errorf("%w: --%s is empty", fixprguard.ErrInvalidInput, flagCorrectionFile)
	}
	g, err := fixprguard.NewGitHubWithoutReviewer(e.gh)
	if err != nil {
		return nil, 0, err
	}
	_, check := inv.values[flagCheck]
	result, err := w.RelaySection(ctx, g, fixprguard.RelaySectionRequest{
		PR: arg, Token: a.token, ResultDigest: a.digest, SectionFile: inv.values[flagSectionFile],
		CorrectionFile: correction, ExpectHead: inv.values[flagExpectHead], Check: check,
	})
	return result, exitContinue, withBaseline(err, a.token)
}
