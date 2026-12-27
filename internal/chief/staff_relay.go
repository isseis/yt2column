package chief

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/isseis/yt2column/internal/chief/paneinput"
)

// This file relays the questions of the workers of one chief staff run: it
// shows them through staffFrontend and presses the key of the option the human
// chose. No record holds a question, an option, or an answer.

// staffRelayRecorder keeps what an answer's key does to the pane's remaining
// work. Contract: it writes no file; the work is noted before the key, and a
// key that may have arrived leaves work that nothing releases. Only
// newStaffRelayRecorder makes one (guardedTypes).
type staffRelayRecorder struct {
	work *staffWork
	pane PaneID
	now  func() time.Time
}

var _ sendRecorder = (*staffRelayRecorder)(nil)

func newStaffRelayRecorder(work *staffWork, pane PaneID, now func() time.Time) *staffRelayRecorder {
	return &staffRelayRecorder{work: work, pane: pane, now: now}
}

func (r *staffRelayRecorder) begin(context.Context) error {
	r.work.sending(r.pane)
	return nil
}

func (r *staffRelayRecorder) abort(context.Context, NotSentReason, string) error {
	r.work.notSent(r.pane)
	return nil
}

func (*staffRelayRecorder) typed(context.Context, SentStep, string) error { return nil }

func (r *staffRelayRecorder) fail(context.Context, SentStep, SentStep, *checkFailure) error {
	r.work.lost(r.pane)
	return nil
}

func (r *staffRelayRecorder) end(context.Context, SentStep) error {
	r.work.sent(r.pane, r.now())
	return nil
}

// staffRelayEndKind is why the relay gave control back. The zero value is
// staffRelayFailed, so an end no code set never goes on.
type staffRelayEndKind int

const (
	// staffRelayFailed is a failure of the tool.
	staffRelayFailed staffRelayEndKind = iota
	// staffRelayNoQuestion is that no worker is stopped on a question: the
	// wait goes on. It is the only end that does not end the workflow.
	staffRelayNoQuestion
	// staffRelayInterrupted is a stop or a suspension the job reported; err is
	// the job's.
	staffRelayInterrupted
	// staffRelayUnknownSend is an answer that may or may not have arrived.
	staffRelayUnknownSend
	// staffRelayCallerRefused is a caller check that did not pass right before
	// the key; err is its refusal.
	staffRelayCallerRefused
	// staffRelayRunChanged is a staff-active record that is no longer this
	// run's, or cannot be read.
	staffRelayRunChanged
	// staffRelayHerdrFailed is Herdr failing staffHerdrReadAttempts times in a
	// row.
	staffRelayHerdrFailed
)

// staffRelayEnd is why the relay ended, with the error behind it.
type staffRelayEnd struct {
	kind staffRelayEndKind
	err  error
}

// staffRelay relays the questions of one run. The workflow component owns it
// and calls run from its goroutine. Contract: one display has one staffRelay for
// the whole run, because an answer not taken stays in the display's channel and
// only a number never used again tells it from an answer to a later question.
type staffRelay struct {
	deps     Deps
	job      *staffJob
	view     staffFrontend
	work     *staffWork
	ancestry staffAncestry
	caller   staffCaller
	tree     Worktree
	records  WorkspaceRecords
	runID    string
	writer   relayKeyWriter
	// recordWait writes the wait record of the wait the question interrupts. An
	// error means that nothing was written: when the round ended, the next one
	// calls it again.
	recordWait func(ctx context.Context) error
	// after is time.After but in tests.
	after func(time.Duration) <-chan time.Time
	// lastID is the number of the last question shown, never used again.
	lastID int
}

// staffReading is a question read from a worker's pane. key is its check value
// when it can be relayed, and otherwise tells it from another reading.
type staffReading struct {
	target  relayTarget // the question is set only when relayable is
	key     CheckValue
	above   aboveText
	blocked relayBlockKind
	// relayable is false for every question that takes no answer here.
	relayable bool
	remaining int
}

// askedQuestion is the question the human sees. answered is true once an
// answer was taken for it: shown again, it needs a new number.
type askedQuestion struct {
	staffReading
	id       int
	notice   staffNotice
	answered bool
}

// run relays until no worker is stopped on a question. Contract: a wait record
// is written before the first question shown, and before the first one after a
// sent answer unless a reading right after that answer found another worker
// stopped on a question, and its failure shows nothing; an answer is used at
// most once, and only for the question with its number; an answer that may have
// arrived, or a caller or a run that cannot be confirmed right before the key,
// ends the relay with no further input; after a sent answer, no reading begins
// before a poll interval passed, however often the wait was suspended; a read
// that a suspension ended is no failure of Herdr, and what was shown before it
// is shown under a new number.
func (r *staffRelay) run() staffRelayEnd {
	defer r.view.withdraw()
	var (
		last     context.Context
		shown    *askedQuestion
		notice   staffNotice
		recorded bool
		herdr    herdrStreak
	)
	for {
		round, err := r.job.proceed()
		if err != nil {
			return staffRelayEnd{staffRelayInterrupted, err}
		}
		if round != last {
			// The display dropped its question when the process came back.
			last, shown = round, nil
		}
		reading, err := r.read(round, shown)
		if round.Err() != nil {
			continue
		}
		switch {
		case err != nil:
			if herdr.fail() {
				return staffRelayEnd{staffRelayHerdrFailed, err}
			}
		case reading == nil:
			return staffRelayEnd{kind: staffRelayNoQuestion}
		default:
			herdr.reset()
			if !recorded {
				if err := r.recordWait(round); err != nil {
					if round.Err() != nil {
						continue
					}
					return staffRelayEnd{staffRelayFailed, fmt.Errorf("the wait record cannot be written: %w", err)}
				}
				recorded = true
			}
			shown = r.show(*reading, shown, notice)
			notice = staffNoticeNone
		}
		option, ok := r.awaitAnswer(round, shown)
		if !ok {
			continue
		}
		shown.answered = true
		sent, again, end := r.answer(round, shown.staffReading, option)
		if end != nil {
			return *end
		}
		notice = again
		if sent {
			// The checks of the answer read Herdr, so the failures before it are
			// not in a row with the next one.
			herdr.reset()
			r.view.withdraw()
			recorded, shown = r.othersBlocked(round, shown.target.agent.Pane), nil
			if err := r.awaitMove(); err != nil {
				return staffRelayEnd{staffRelayInterrupted, err}
			}
		}
	}
}

// awaitMove waits one poll interval after a sent answer: the worker has to
// start moving before its state says anything. A suspension does not shorten
// the wait, and the time suspended counts, since the worker goes on meanwhile.
// An error is the job's.
func (r *staffRelay) awaitMove() error {
	until := r.deps.Now().Add(staffPollInterval)
	for {
		round, err := r.job.proceed()
		if err != nil {
			return err
		}
		left := until.Sub(r.deps.Now())
		if left <= 0 {
			return nil
		}
		select {
		case <-round.Done():
		case <-r.after(left):
			return nil
		}
	}
}

// blockedWorkers returns the agents of the workers stopped on a question, in
// the order Herdr lists them.
func (r *staffRelay) blockedWorkers(ctx context.Context) ([]Agent, error) {
	agents, err := NewHerdr(r.deps.Cmds).Agents(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(agents, func(a Agent) bool {
		return a.Workspace != r.caller.workspace || a.Pane == r.caller.process.pane || a.Status != AgentBlocked
	}), nil
}

// othersBlocked reports whether a worker other than the one in answered, which
// Herdr may still report as stopped right after the key, is stopped on a
// question. It is false when Herdr cannot be read, so that a wait is recorded
// again rather than missed.
func (r *staffRelay) othersBlocked(ctx context.Context, answered PaneID) bool {
	agents, err := r.blockedWorkers(ctx)
	return err == nil && slices.ContainsFunc(agents, func(a Agent) bool { return a.Pane != answered })
}

// read returns the question to show, nil when no worker is stopped on one: the
// one shown while its worker is still stopped, and otherwise the first in the
// panes' order. The screen of a pane outside the worktree's root, or of an
// agent of another kind, is not read.
func (r *staffRelay) read(ctx context.Context, shown *askedQuestion) (*staffReading, error) {
	h := NewHerdr(r.deps.Cmds)
	agents, err := r.blockedWorkers(ctx)
	if err != nil {
		return nil, err
	}
	first := func(a Agent) int {
		if shown != nil && a.Pane == shown.target.agent.Pane {
			return 0
		}
		return 1
	}
	slices.SortFunc(agents, func(a, b Agent) int {
		return cmp.Or(cmp.Compare(first(a), first(b)), cmp.Compare(a.Pane.id, b.Pane.id))
	})
	for i, a := range agents {
		got := staffReading{target: relayTarget{agent: a}, remaining: len(agents) - i - 1}
		switch {
		case a.Kind == paneinput.AgentUnknown:
			got.blocked = relayBlockUnhandledAgent
		case !inWorktree(a.Dir, r.tree.String()):
			got.blocked = relayBlockOutsideRoot
		default:
			raw, err := h.Screen(ctx, a.Pane, ScreenVisible)
			if err != nil {
				return nil, err
			}
			// After the screen, as paneQuestion reads them.
			now, err := h.Agent(ctx, a.Pane)
			if err != nil {
				return nil, err
			}
			if !sameAgent(now, a) || now.Status != AgentBlocked {
				continue
			}
			got.target.agent = now
			q := readScreen(now.Kind, raw).Question
			if q != nil && relayable(now, *q) {
				got.relayable, got.target.question = true, *q
				got.key, got.above = checkValue(now, *q), readAboveText(now.Kind, raw)
				return &got, nil
			}
			got.blocked = relayBlockOf(q)
		}
		now := got.target.agent
		got.key = checkValueOf([]string{"staff-blocked", now.Pane.String(), now.Session, fmt.Sprint(now.StateChangeSeq), fmt.Sprint(int(got.blocked))})
		return &got, nil
	}
	return nil, nil
}

// relayBlockOf returns why q, read from a worker's screen and not relayable,
// is not relayed; nil is a screen that shows no question the reader knows.
func relayBlockOf(q *Question) relayBlockKind {
	if q == nil {
		return relayBlockUnreadable
	}
	switch q.Relay {
	case RelayBlockPermission:
		return relayBlockPermissionPrompt
	case RelayBlockMulti:
		return relayBlockMultiSelect
	case RelayBlockTabs:
		return relayBlockTabbed
	default:
		return relayBlockUnreadable
	}
}

// show gives the reading to the display and returns it as shown. Contract: the
// number stays only for the question already shown and not answered yet. notice
// is why an answer to the question before was not sent.
func (r *staffRelay) show(now staffReading, before *askedQuestion, notice staffNotice) *askedQuestion {
	next := &askedQuestion{staffReading: now, notice: notice}
	same := before != nil && before.key == now.key
	switch {
	case same && !before.answered:
		next.id, next.notice = before.id, before.notice
	case same && notice == staffNoticeQuestionChanged:
		// A reading right before the key failed; the question is the same.
		next.notice = staffNoticeNotSent
	case !same && notice == staffNoticeNone && before != nil && before.relayable && before.target.agent.Pane == now.target.agent.Pane:
		next.notice = staffNoticeQuestionChanged
	}
	if next.id == 0 {
		r.lastID++
		next.id = r.lastID
	}
	r.view.ask(staffQuestion{
		id: next.id, pane: now.target.agent.Pane, agent: now.target.agent.Kind, relayable: now.relayable, blocked: now.blocked,
		question: now.target.question, above: now.above, remaining: now.remaining, notice: next.notice,
	})
	return next
}

// awaitAnswer waits for one poll interval, or until the round ends, for the
// option chosen for shown. Any other answer is dropped.
func (r *staffRelay) awaitAnswer(round context.Context, shown *askedQuestion) (option int, ok bool) {
	poll := r.after(staffPollInterval)
	for {
		select {
		case <-round.Done():
			return 0, false
		case <-poll:
			return 0, false
		case a := <-r.view.answers():
			if shown != nil && shown.relayable && !shown.answered && a.question == shown.id {
				return a.option, true
			}
		}
	}
}

// answer sends the key of option to the pane of asked under the worktree's
// exclusion. sent is true when the worker left the question; otherwise nothing
// was sent, and notice says why. A non-nil end ends the relay.
func (r *staffRelay) answer(round context.Context, asked staffReading, option int) (sent bool, notice staffNotice, end *staffRelayEnd) {
	stop := func(kind staffRelayEndKind, err error) (bool, staffNotice, *staffRelayEnd) {
		return false, staffNoticeNone, &staffRelayEnd{kind, err}
	}
	held, err := r.records.Lock()
	if errors.Is(err, ErrWorkspaceBusy) {
		return false, staffNoticeLockBusy, nil
	}
	if err != nil {
		return stop(staffRelayFailed, err)
	}
	err = recheckStaffCaller(round, r.ancestry, r.tree, r.caller)
	if err == nil {
		var state StaffActiveState
		var active *StaffActiveRecord
		if state, active, err = held.StaffActive(); err != nil || state != StaffActivePresent || active.Run != r.runID {
			_ = held.Close()
			return stop(staffRelayRunChanged, cmp.Or(err, errStaffRunChanged))
		}
	}
	if err != nil {
		_ = held.Close()
		if round.Err() != nil {
			return false, staffNoticeNotSent, nil
		}
		return stop(staffRelayCallerRefused, err)
	}
	pane := asked.target.agent.Pane
	send := sendContext{deps: r.deps, herdr: NewHerdr(r.deps.Cmds), held: held, ws: TaskWorkspace{Worktree: r.tree.String()}, gate: r.job}
	got := send.relayQuestion(round, asked.target, asked.key, option, newStaffRelayRecorder(r.work, pane, r.deps.Now), r.writer)
	// Before endSend, which stands by while the process is suspended.
	_ = held.Close()
	if got.outcome == relayMismatch || got.outcome == relayRefused {
		r.job.endUnsent()
	} else if err := r.job.endSend(); err != nil {
		r.work.lost(pane)
		return stop(staffRelayInterrupted, err)
	}
	switch got.outcome {
	case relayLeft:
		return true, staffNoticeNone, nil
	case relayMismatch:
		return false, staffNoticeQuestionChanged, nil
	case relayRefused:
		return false, staffNoticeNotSent, nil
	default:
		r.work.lost(pane)
		return stop(staffRelayUnknownSend, fmt.Errorf("%w: %s", errRelayUnknown, got.failure.detail))
	}
}

// errRelayUnknown reports an answer's key that may or may not have arrived.
var errRelayUnknown = errors.New("whether the answer arrived is unknown")
