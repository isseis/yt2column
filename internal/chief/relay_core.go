package chief

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// This file is the relay chief and staff share: the judgment of which
// question is relayed, the check value, the key, and the checks after it.
// Each caller gives its pane guard, its recorder, and its writer.

// CheckValue is the opaque check value of a relayable question or of a
// reset item. The session passes back the value a snapshot gave and never
// builds or parses one.
type CheckValue string

// checkVersion is the first part of every check value, so a value made by
// another rule never equals one made by this rule.
const checkVersion = "chief-check-1"

// checkValueForm is the shape of every check value: the hex of a SHA-256.
var checkValueForm = regexp.MustCompile(`^[0-9a-f]{64}$`)

// checkValue returns the check value of question q in agent a's pane.
// Contract: it changes when any of these changes: the agent, the pane, its
// agent session, its state_change_seq, the question text as read, any
// option's number, label, description, or relayability as read, or the
// selection's position; each part is written with its length, so two
// different part lists never give one value.
func checkValue(a Agent, q Question) CheckValue {
	parts := []string{
		checkVersion,
		strconv.Itoa(int(a.Kind)),
		a.Pane.String(),
		a.Session,
		strconv.FormatInt(a.StateChangeSeq, 10),
		q.Text,
		strconv.Itoa(q.Cursor),
	}
	for _, o := range q.Options {
		parts = append(parts, strconv.Itoa(o.Number), o.Label, o.Description, strconv.FormatBool(o.Relayable))
	}
	return checkValueOf(parts)
}

// checkValueOf returns the check value of parts, whose first part names the
// rule that chose them. Contract: each part is written with its length, so
// two different part lists never give one value.
func checkValueOf(parts []string) CheckValue {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(strconv.Itoa(len(p)))
		b.WriteByte(':')
		b.WriteString(p)
	}
	sum := sha256.Sum256([]byte(b.String()))
	return CheckValue(hex.EncodeToString(sum[:]))
}

// relayable reports whether q in a's pane is a question chief relays: a
// single-select question the reader allowed, with no tabs and an option to
// relay, in the pane of an agent whose keys were checked.
func relayable(a Agent, q Question) bool {
	switch a.Kind {
	case paneinput.AgentClaudeCode, paneinput.AgentOpenCode:
	default:
		return false
	}
	return q.Kind == QuestionSingle && q.Relay == RelayAllowed && len(q.Tabs) == 0 &&
		slices.ContainsFunc(q.Options, func(o Option) bool { return o.Relayable })
}

// relayCheck returns the check value a snapshot shows for q in a's pane, or
// "" for a question chief does not relay or an agent Herdr does not report
// blocked, which a relay would refuse.
func relayCheck(a Agent, q Question) CheckValue {
	if !relayable(a, q) || a.Status != AgentBlocked {
		return ""
	}
	return checkValue(a, q)
}

// relayTarget is the pane whose question a relay answers, as read under the
// workspace's exclusion.
type relayTarget struct {
	agent    Agent
	question Question
}

// paneQuestion reads listed's pane screen, then its agent, and returns that
// agent reading with the question the screen shows. Contract: the screen is
// read before the agent, so a question answered and asked again with the
// same text before its screen was read carries the new state_change_seq;
// the question is nil when the pane is no longer listed's agent or shows no
// question.
func (s sendContext) paneQuestion(ctx context.Context, listed Agent) (Agent, *Question, error) {
	raw, err := s.herdr.Screen(ctx, listed.Pane, ScreenVisible)
	if err != nil {
		return Agent{}, nil, err
	}
	after, err := s.herdr.Agent(ctx, listed.Pane)
	if err != nil {
		return Agent{}, nil, err
	}
	if !sameAgent(after, listed) {
		return after, nil, nil
	}
	screen := readScreen(after.Kind, raw)
	if screen.Kind != ScreenQuestion {
		return after, nil, nil
	}
	return after, screen.Question, nil
}

// findRelayTarget reads every agent pane of the workspace again and returns
// the one whose question gives check now, or whether a read failed when none
// does. Contract: the value is made from paneQuestion's agent reading, which
// follows the screen; a pane whose directory is not the worktree's root is
// never read.
func (s sendContext) findRelayTarget(ctx context.Context, check CheckValue) (target relayTarget, found, readFailed bool) {
	for _, listed := range s.ws.Agents {
		if listed.Kind == paneinput.AgentUnknown || !inWorktree(listed.Dir, s.ws.Worktree) {
			continue
		}
		after, q, err := s.paneQuestion(ctx, listed)
		if err != nil {
			readFailed = true
			continue
		}
		if q != nil && checkValue(after, *q) == check {
			return relayTarget{agent: after, question: *q}, true, false
		}
	}
	return relayTarget{}, false, readFailed
}

// relayKeyWriter sends only the key of an option's number.
type relayKeyWriter interface {
	SendKeys(ctx context.Context, target Agent, key paneinput.RelayKey) error
}

// relayOutcome is what a relay did. The zero value is relayUnknown, whether
// the key arrived is unknown, so a result no code set never reads as "nothing
// was sent" and is never sent again.
type relayOutcome int

const (
	// relayUnknown is a key that may have arrived.
	relayUnknown relayOutcome = iota
	// relayMismatch is a question that changed or is gone; nothing was sent.
	relayMismatch
	// relayRefused is any other reason nothing was sent.
	relayRefused
	// relayLeft is a key sent after which the agent left the question.
	relayLeft
)

// relayResult is an outcome and its reason. failure also holds the pane's
// state and screen that chief shows. In a result relayQuestion returns, it is
// nil only for relayLeft with the end record written; a failure with
// relayLeft means the key was sent but the record could not be written.
type relayResult struct {
	outcome relayOutcome
	failure *checkFailure
}

// notRelayed is a result that sent nothing.
func notRelayed(outcome relayOutcome, a Agent, reason NotSentReason, detail string) relayResult {
	return relayResult{outcome: outcome, failure: &checkFailure{reason: reason, detail: detail, agent: a}}
}

// relayOption returns the option number of q in a's pane that may be relayed
// now. Contract: found is true when the question is relayable, the agent is
// blocked on it, and it has the option; the failure says why a relay is
// refused, nil when the option may be relayed.
func relayOption(a Agent, q Question, number int) (option Option, found bool, failure *checkFailure) {
	refuse := func(reason NotSentReason, detail string) *checkFailure {
		return &checkFailure{reason: reason, detail: detail, agent: a}
	}
	if !relayable(a, q) {
		return Option{}, false, refuse(NotSentNotRelayable, "the question is not a single-select question chief relays; answer it in the pane")
	}
	// Herdr reported both agents blocked on their questions when sampled,
	// so an agent in any other state is not sent the key: a digit typed into
	// an input line would be text the human did not choose.
	if a.Status != AgentBlocked {
		return Option{}, false, refuse(NotSentNotAccepting, "the agent is not blocked on the question")
	}
	i := slices.IndexFunc(q.Options, func(o Option) bool { return o.Number == number })
	if i < 0 {
		return Option{}, false, refuse(NotSentBadOption, fmt.Sprintf("the question has no option %d", number))
	}
	option = q.Options[i]
	if !option.Relayable {
		return option, true, refuse(NotSentBadOption, fmt.Sprintf("option %d is answered in the pane, not relayed", option.Number))
	}
	return option, true, nil
}

// relayQuestion presses the key of option in target's pane, for a caller that
// found target by findRelayTarget's guard and refused its own panes.
// Contract: it sends only to a pane of a known agent at the worktree's root,
// only to a relayable
// question of a blocked agent and only an option it may relay; the pane is
// read again just before the key and must give check; rec writes the start
// before the key; what is sent is the key of the number, never a text; once
// the key may have been pressed, a failure is relayUnknown and nothing is
// retried; relayLeft says that the agent left the question, never that the
// question took this answer. A relay the gate stops has the reason
// NotSentHalted: before rec's start relayRefused, and after it relayUnknown,
// with nothing more told to rec. A key the writer refuses reached nothing and
// is relayRefused with rec's abort, whether the gate stopped the relay or not.
func (s sendContext) relayQuestion(ctx context.Context, target relayTarget, check CheckValue, option int, rec sendRecorder, w relayKeyWriter) relayResult {
	a, q := target.agent, target.question
	// The judgment below is of target's question, so it must be the one the
	// check value was made from.
	if checkValue(a, q) != check {
		return notRelayed(relayMismatch, a, NotSentCheckMismatch, "the pane changed after its question was matched")
	}
	if a.Kind == paneinput.AgentUnknown || !inWorktree(a.Dir, s.ws.Worktree) {
		return notRelayed(relayRefused, a, NotSentNotRelayable, "the pane is not a known agent at the worktree's root")
	}
	if _, _, failure := relayOption(a, q, option); failure != nil {
		return relayResult{outcome: relayRefused, failure: failure}
	}
	key, err := paneinput.SelectOption(a.Kind, option)
	if err != nil {
		return notRelayed(relayRefused, a, NotSentUnreadable, "the option's key cannot be made: "+err.Error())
	}
	// The pane's screen and agent are read once more just before the key,
	// in the order the match read them, so a question answered, asked again,
	// or redrawn since it was matched is not given the key, even when Herdr's
	// agent reading did not change.
	now, nq, err := s.paneQuestion(ctx, a)
	if s.halted(ctx) {
		return notRelayed(relayRefused, a, NotSentHalted, haltedBeforeRecord)
	}
	if err != nil || nq == nil || now != a || checkValue(now, *nq) != check {
		return notRelayed(relayMismatch, a, NotSentCheckMismatch, "the pane changed after its question was matched")
	}
	if !s.mayBegin(ctx) {
		return notRelayed(relayRefused, a, NotSentHalted, haltedBeforeRecord)
	}
	if err := rec.begin(ctx); err != nil {
		return notRelayed(relayRefused, a, NotSentUnreadable, err.Error())
	}
	return s.pressKey(ctx, a, key, rec, w)
}

// pressKey presses key in a's pane, once rec's start is written, and waits
// until the agent leaves its question.
func (s sendContext) pressKey(ctx context.Context, a Agent, key paneinput.RelayKey, rec sendRecorder, w relayKeyWriter) relayResult {
	if s.halted(ctx) {
		return s.relayFailed(ctx, rec, haltedFailure(a))
	}
	if err := w.SendKeys(s.inputContext(ctx), a, key); err != nil {
		if errors.Is(err, errWriteRefused) {
			// The writer refused before running herdr: nothing reached the
			// pane.
			got := notRelayed(relayRefused, a, NotSentUnreadable, err.Error())
			if aerr := rec.abort(ctx, NotSentUnreadable, err.Error()); aerr != nil {
				got.failure.detail += "; " + aerr.Error()
			}
			return got
		}
		// Herdr may have pressed the key before it failed, so a failed write
		// counts as sent.
		return s.relayFailed(ctx, rec, &checkFailure{reason: NotSentUnreadable, detail: "herdr agent send-keys failed: " + err.Error(), agent: a})
	}
	if _, failed := s.poll(ctx, a, NotSentNoStep, "the agent did not leave the question after the key", func(now Agent, _ string) bool {
		return now.Status != a.Status || now.StateChangeSeq != a.StateChangeSeq
	}); failed != nil {
		return s.relayFailed(ctx, rec, failed)
	}
	if s.halted(ctx) {
		return s.relayFailed(ctx, rec, haltedFailure(a))
	}
	if err := rec.end(ctx, StepKey); err != nil {
		return relayResult{outcome: relayLeft, failure: &checkFailure{reason: NotSentUnreadable, detail: err.Error(), agent: a}}
	}
	return relayResult{outcome: relayLeft}
}

// relayFailed records a failure after the key may have been pressed; one of a
// halted relay is the stop, and rec is told nothing.
func (s sendContext) relayFailed(ctx context.Context, rec sendRecorder, f *checkFailure) relayResult {
	if s.halted(ctx) {
		return relayResult{outcome: relayUnknown, failure: haltedFailure(f.agent)}
	}
	if err := rec.fail(ctx, StepKey, StepKey, f); err != nil {
		f.detail += "; " + err.Error()
	}
	return relayResult{outcome: relayUnknown, failure: f}
}
