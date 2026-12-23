package chief

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// RelayRequest is a validated `chief relay`: the workspace, the check value
// a snapshot gave, and the option the human chose. Only ParseRelayRequest
// makes one.
type RelayRequest struct {
	workspace string
	check     CheckValue
	option    int
}

// ParseRelayRequest validates the arguments of `chief relay`. Contract: the
// workspace is an absolute path, the check value has the shape every check
// value has, and the answer is "1=<n>": a relay answers the one question of a
// screen, with an option number of one digit from 1. Anything else is
// ErrBadRequest; the pane is never an argument.
func ParseRelayRequest(workspace, check, answer string) (RelayRequest, error) {
	if !filepath.IsAbs(workspace) {
		return RelayRequest{}, fmt.Errorf("%w: --workspace is not an absolute path", ErrBadRequest)
	}
	if !checkValueForm.MatchString(check) {
		return RelayRequest{}, fmt.Errorf("%w: --check is not a check value", ErrBadRequest)
	}
	question, number, ok := strings.Cut(answer, "=")
	if !ok || question != "1" {
		return RelayRequest{}, fmt.Errorf("%w: --answer is not 1=<option number>", ErrBadRequest)
	}
	if len(number) != 1 || number[0] < '1' || number[0] > '0'+paneinput.MaxOptionNumber {
		return RelayRequest{}, fmt.Errorf("%w: --answer's option number %q is not one digit from 1", ErrBadRequest, number)
	}
	return RelayRequest{workspace: workspace, check: CheckValue(check), option: int(number[0] - '0')}, nil
}

// Relay sends the option the human chose to the question a snapshot showed
// (the design, 3.6). Contract: it holds the workspace's exclusion, settles
// unfinished sends, and sends nothing to a stopped workspace; it reads the
// panes again and sends only to the one pane whose question gives the check
// value now and again just before the key; it sends only to a relayable question, only while Herdr reports
// the agent blocked, and only an option the question has and
// relays; what it sends is the key of the option's number, never a text; the
// start record is written before the key, and a failure once the key may
// have been pressed is never retried but stops the workspace; a sent result
// says that the key was pressed and the agent left the question, never that
// the question took the relayed answer.
func Relay(ctx context.Context, deps Deps, req RelayRequest) (SendOutcome, error) {
	if req.check == "" {
		return SendOutcome{}, fmt.Errorf("%w: a request no parser made", ErrBadRequest)
	}
	loc, err := locate(ctx, deps, req.workspace)
	if err != nil {
		return SendOutcome{}, err
	}
	one := func(r ActionResult) SendOutcome { return SendOutcome{Actions: []ActionResult{r}} }
	base := ActionResult{Workspace: req.workspace, Input: InputRelay}
	if !loc.found {
		return one(notSent(base, NotSentNoWorkspace, "the path is no current task workspace's worktree, or more than one Herdr workspace holds it")), nil
	}
	base.Workspace = loc.ws.Worktree
	held, refused := holdWorkspace(ctx, deps, &loc, base)
	if refused != nil {
		return one(*refused), nil
	}
	defer func() { _ = held.Close() }()
	writer, err := NewPaneWriter(deps.Cmds, loc.chiefPane, loc.chief.Workspace)
	if err != nil {
		return SendOutcome{}, err
	}
	sc := sendContext{deps: deps, herdr: NewHerdr(deps.Cmds), writer: writer, held: held, ws: loc.ws}
	return one(sc.relay(ctx, base, req)), nil
}

// relaySentDetail is a sent relay's detail: what the tool saw, which does
// not tell its key from an answer the human gave in the pane.
const relaySentDetail = "the key of the option was pressed and the agent left the question; " +
	"an answer given in the pane at the same moment would look the same"

// relay checks the target and presses its key through relayQuestion, and puts
// the result into chief's output, for Relay.
func (s sendContext) relay(ctx context.Context, res ActionResult, req RelayRequest) ActionResult {
	target, ok, readFailed := s.findRelayTarget(ctx, req.check)
	switch {
	case !ok && readFailed:
		return notSent(res, NotSentUnreadable, "no pane shows the question as it was shown, and a pane could not be read")
	case !ok:
		return notSent(res, NotSentCheckMismatch, "no pane shows the question as it was shown: it changed, was answered, or the agent moved")
	}
	a, q := target.agent, target.question
	res.Pane, res.Agent = a.Pane.String(), a.Kind
	if option, found, _ := relayOption(a, q, req.option); found {
		res.Command = fmt.Sprintf("%d. %s", option.Number, option.Label)
	}
	rec := &chiefSendRecorder{
		held: s.held, now: s.deps.Now, endDetail: relaySentDetail,
		build: func() (SendRecord, error) {
			key, err := paneinput.SelectOption(a.Kind, req.option)
			if err != nil {
				return SendRecord{}, err
			}
			keyName, _ := key.Key()
			return SendRecord{Pane: res.Pane, Input: res.Input.String(), Command: res.Command, Agent: agentLabel(a.Kind), Prompts: []string{"key " + keyName}}, nil
		},
	}
	got := s.relayQuestion(ctx, target, req.check, req.option, rec, s.writer)
	switch got.outcome {
	case relayMismatch, relayRefused:
		return notSent(res, got.failure.reason, got.failure.detail)
	case relayLeft:
		res.Outcome, res.Detail = OutcomeSent, relaySentDetail
		if got.failure != nil {
			res.Detail = got.failure.detail
		}
		return res
	default:
		return sentThenFailed(res, StepKey, got.failure)
	}
}
