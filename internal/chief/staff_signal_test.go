//go:build test

package chief

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/terminal/testutil"
)

// fakeJobTerminal is a terminal whose foreground group is this process's own
// unless group says another or groupErr is set. onGroup runs after each read of
// the group.
type fakeJobTerminal struct {
	onGroup  func()
	group    int
	groupErr error
	enterErr error
	entered  int
	restored atomic.Int64
}

func (f *fakeJobTerminal) EnterKeyMode() error { f.entered++; return f.enterErr }
func (f *fakeJobTerminal) Restore() error      { f.restored.Add(1); return nil }
func (f *fakeJobTerminal) ForegroundGroup() (int, error) {
	if f.onGroup != nil {
		defer f.onGroup()
	}
	if f.group != 0 {
		return f.group, nil
	}
	return syscall.Getpgrp(), f.groupErr
}

// fakeDisplay keeps the ending shown.
type fakeDisplay struct {
	startErr error
	onStart  func()
	onFinish func()
	onPause  func()
	shown    chan staffEnding
	paused   int
	resumed  int
}

func (f *fakeDisplay) start(func(func())) error {
	if f.onStart != nil {
		f.onStart()
	}
	return f.startErr
}

func (f *fakeDisplay) pause(bool, time.Duration) {
	f.paused++
	if f.onPause != nil {
		f.onPause()
	}
}
func (f *fakeDisplay) resume() { f.resumed++ }
func (f *fakeDisplay) finish(end staffEnding) {
	if f.onFinish != nil {
		f.onFinish()
	}
	f.shown <- end
}

type supervisorHarness struct {
	s    *staffSupervisor
	term *fakeJobTerminal
	view *fakeDisplay
}

// testLimit is a limit a test waits for; longLimit is one it must not reach.
const (
	testLimit = 20 * time.Millisecond
	longLimit = 30 * time.Second
)

func newSupervisorHarness() *supervisorHarness {
	h := &supervisorHarness{term: &fakeJobTerminal{}, view: &fakeDisplay{shown: make(chan staffEnding, 1)}}
	h.s = newStaffSupervisor(newStaffSignals(), h.term, h.view)
	h.s.settle = 0
	// The process goes on at once, as if fg followed.
	h.s.stop = func() { h.s.signals.resume <- syscall.SIGCONT }
	h.s.cleanupLimit, h.s.job.cleanupLimit = longLimit, longLimit
	h.s.lastWriteLimit, h.s.abortGrace = longLimit, longLimit
	return h
}

// run runs work and returns the result and the ending shown.
func (h *supervisorHarness) run(t *testing.T, work func(*staffJob) staffEnding) (StaffExit, staffEnding) {
	t.Helper()
	exit := h.s.run(work)
	select {
	case end := <-h.view.shown:
		return exit, end
	default:
		t.Error("no ending was shown")
		return exit, staffEnding{}
	}
}

// untilStopped starts rounds until the job says to stop, and returns why.
func untilStopped(job *staffJob) error {
	for {
		ctx, err := job.proceed()
		if err != nil {
			return err
		}
		<-ctx.Done()
	}
}

// keptEnding is an ending no zero value looks like.
var keptEnding = staffEnding{exit: StaffExitStopped, record: staffRecordLeft, detail: "kept"}

// TestStaffCleanupLimit: a cleanup that does not end is given up at its limit
// after a signal, which also bounds one that began by itself, and on Ctrl-C
// however it began. The component sees its cleanup's context end, and the
// ending it returns then is shown.
func TestStaffCleanupLimit(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		limit, contextLimit time.Duration
		signals             func(s staffSignals) // sent once the cleanup began
		first               os.Signal            // what stopped the run; nil when it ended by itself
	}{
		"SIGTERM after an end":  {limit: testLimit, contextLimit: longLimit, signals: func(s staffSignals) { s.terminate <- syscall.SIGTERM }},
		"the context's limit":   {limit: longLimit, contextLimit: testLimit, first: syscall.SIGTERM},
		"Ctrl-C after a signal": {limit: time.Hour, contextLimit: time.Hour, first: syscall.SIGTERM, signals: func(s staffSignals) { s.interrupt <- syscall.SIGINT }},
		"Ctrl-C after an end":   {limit: time.Hour, contextLimit: time.Hour, signals: func(s staffSignals) { s.interrupt <- syscall.SIGINT }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newSupervisorHarness()
			h.s.cleanupLimit, h.s.job.cleanupLimit = tc.limit, tc.contextLimit
			if tc.first != nil {
				h.s.signals.terminate <- tc.first
			}
			exit, end := h.run(t, func(job *staffJob) staffEnding {
				if tc.first != nil {
					if err := untilStopped(job); !errors.Is(err, errStaffHumanStop) {
						t.Errorf("stopped by %v", err)
					}
				}
				ctx, ok := job.cleanup()
				if !ok {
					t.Error("no cleanup")
					return staffEnding{}
				}
				if _, limited := ctx.Deadline(); limited != (tc.first != nil) {
					t.Errorf("the cleanup has a limit: %v", limited)
				}
				if tc.signals != nil {
					tc.signals(h.s.signals)
				}
				select {
				case <-ctx.Done():
				case <-time.After(longLimit):
					t.Error("the cleanup goes on")
				}
				return keptEnding
			})
			if exit != StaffExitStopped || end.detail != keptEnding.detail || h.term.restored.Load() == 0 {
				t.Errorf("exit %v, ending %+v, restored %d", exit, end, h.term.restored.Load())
			}
		})
	}
}

// TestStaffAbortBeforeRecord: a run cut off before the component said what to
// expect was stopped by the human, and created no record.
func TestStaffAbortBeforeRecord(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.s.cleanupLimit, h.s.abortGrace = testLimit, testLimit
	never := make(chan struct{})
	t.Cleanup(func() { close(never) })
	exit, end := h.run(t, func(*staffJob) staffEnding {
		h.s.signals.terminate <- syscall.SIGHUP
		<-never
		return staffEnding{}
	})
	if exit != StaffExitStopped || end.record != staffRecordNotCreated {
		t.Errorf("exit %v, ending %+v", exit, end)
	}
}

// TestStaffSignalBeforeSend: a signal that arrived before a send began keeps it
// from beginning, however late the supervisor sees it.
func TestStaffSignalBeforeSend(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.s.job.settle = longLimit
	h.run(t, func(job *staffJob) staffEnding {
		round, err := job.proceed()
		if err != nil {
			t.Error(err)
			return keptEnding
		}
		h.s.signals.terminate <- syscall.SIGTERM
		if job.beginSend(round) {
			t.Error("a send began after the signal")
		}
		return keptEnding
	})
}

// TestStaffAbortDoesNotWait: a component that never returns does not hold up
// the end past the grace, and the ending is the one it said to expect.
func TestStaffAbortDoesNotWait(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.s.cleanupLimit, h.s.abortGrace = testLimit, testLimit
	never := make(chan struct{})
	t.Cleanup(func() { close(never) })
	exit, end := h.run(t, func(job *staffJob) staffEnding {
		job.expect(keptEnding)
		h.s.signals.terminate <- syscall.SIGHUP
		<-never
		return staffEnding{}
	})
	if exit != StaffExitStopped || end.detail != keptEnding.detail {
		t.Errorf("exit %v, ending %+v", exit, end)
	}
}

// TestStaffAbortDuringSend: a second Ctrl-C during a send leaves the component
// no cleanup, so the ending shown is the one it said to expect, not the one it
// returns.
func TestStaffAbortDuringSend(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.s.job.settle = 0
	exit, end := h.run(t, func(job *staffJob) staffEnding {
		job.expect(keptEnding)
		round, err := job.proceed()
		if err != nil || !job.beginSend(round) {
			t.Errorf("no send: %v", err)
			return staffEnding{}
		}
		h.s.signals.interrupt <- syscall.SIGINT
		<-round.Done()
		h.s.signals.interrupt <- syscall.SIGINT
		terminaltestutil.WaitFor(t, "the abort", func() bool {
			job.mu.Lock()
			defer job.mu.Unlock()
			return job.aborted
		})
		if err := job.endSend(); !errors.Is(err, errStaffSendCut) {
			t.Errorf("endSend: %v", err)
		}
		if _, ok := job.cleanup(); ok {
			t.Error("a cleanup started")
		}
		return staffEnding{}
	})
	if exit != StaffExitStopped || end.detail != keptEnding.detail || end.record != keptEnding.record {
		t.Errorf("exit %v, ending %+v", exit, end)
	}
}

// TestStaffPanic: a panic of any part ends the run as a failure of the tool
// with the terminal put back, and the workflow component gets no cleanup, so
// it touches no record.
func TestStaffPanic(t *testing.T) {
	t.Parallel()
	t.Run("a part", func(t *testing.T) {
		t.Parallel()
		h := newSupervisorHarness()
		cleaned := make(chan bool, 1)
		exit, end := h.run(t, func(job *staffJob) staffEnding {
			job.expect(keptEnding)
			h.s.spawn(func() { panic("broken part") })
			_ = untilStopped(job)
			_, ok := job.cleanup()
			cleaned <- ok
			return staffEnding{exit: StaffExitStopped, record: staffRecordReleased}
		})
		if exit != StaffExitFailure || end.record != staffRecordLeft || !strings.Contains(end.detail, "broken part") {
			t.Errorf("exit %v, ending %+v", exit, end)
		}
		if <-cleaned {
			t.Error("the component could clean up after the panic")
		}
	})
	t.Run("the start", func(t *testing.T) {
		t.Parallel()
		h := newSupervisorHarness()
		h.s.abortGrace = testLimit
		h.view.onStart = func() { panic("broken start") }
		exit, end := h.run(t, func(*staffJob) staffEnding { return keptEnding })
		if exit != StaffExitFailure || end.record != staffRecordNotCreated {
			t.Errorf("exit %v, ending %+v", exit, end)
		}
	})
	t.Run("the component", func(t *testing.T) {
		t.Parallel()
		h := newSupervisorHarness()
		h.s.abortGrace = testLimit
		exit, end := h.run(t, func(*staffJob) staffEnding { panic("broken component") })
		if exit != StaffExitFailure || end.record != staffRecordNotCreated || h.term.restored.Load() == 0 {
			t.Errorf("exit %v, ending %+v, restored %d", exit, end, h.term.restored.Load())
		}
	})
	t.Run("the last write", func(t *testing.T) {
		t.Parallel()
		h := newSupervisorHarness()
		h.view.onFinish = func() { panic("broken\x1b display") }
		var errOut strings.Builder
		h.s.errOut = &errOut
		exit := h.s.run(func(*staffJob) staffEnding { return staffEnding{exit: StaffExitEnded} })
		if exit != StaffExitFailure || h.term.restored.Load() == 0 {
			t.Errorf("exit %v, restored %d", exit, h.term.restored.Load())
		}
		if got := errOut.String(); !strings.Contains(got, " display") || strings.Contains(got, "\x1b") {
			t.Errorf("standard error %q, want the panic with no control character", got)
		}
	})
}

// TestStaffPanicAlongWithEnd: a panic that is there when the component's ending
// is taken still ends the run as a failure, with one ending shown. A select
// takes either of two ready channels at random, so each case runs many times.
func TestStaffPanicAlongWithEnd(t *testing.T) {
	t.Parallel()
	work := func(*staffJob) staffEnding { return staffEnding{exit: StaffExitEnded} }
	for name, end := range map[string]func(h *supervisorHarness, ready func()) StaffExit{
		"run": func(h *supervisorHarness, ready func()) StaffExit {
			h.view.onStart = ready
			return h.s.run(work)
		},
		"aborted": func(h *supervisorHarness, ready func()) StaffExit {
			ready()
			return h.s.aborted()
		},
	} {
		for range 50 {
			h := newSupervisorHarness()
			exit := end(h, func() {
				h.s.done <- work(h.s.job)
				h.s.panics <- "broken part"
			})
			if exit != StaffExitFailure || len(h.view.shown) != 1 {
				t.Fatalf("%s: exit %v, %d endings shown", name, exit, len(h.view.shown))
			}
			if shown := <-h.view.shown; shown.exit != StaffExitFailure || shown.detail != "broken part" {
				t.Fatalf("%s: ending %+v", name, shown)
			}
		}
	}
}

// TestStaffPanicDuringLastWrite: a panic of another part while the ending is
// written makes the run a failure and leaves its text, with no second ending.
func TestStaffPanicDuringLastWrite(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.view.onFinish = func() { h.s.panics <- "broken part" }
	var errOut strings.Builder
	h.s.errOut = &errOut
	exit, end := h.run(t, func(*staffJob) staffEnding { return staffEnding{exit: StaffExitEnded} })
	if exit != StaffExitFailure || end.exit != StaffExitEnded || !strings.Contains(errOut.String(), "broken part") {
		t.Errorf("exit %v, ending %+v, standard error %q", exit, end, errOut.String())
	}
}

// TestStaffDisplayDoesNotStart: without a display no work runs.
func TestStaffDisplayDoesNotStart(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.view.startErr = errors.New("no key mode")
	exit, end := h.run(t, func(*staffJob) staffEnding {
		t.Error("the component ran")
		return staffEnding{}
	})
	if exit != StaffExitFailure || end.record != staffRecordNotCreated || end.detail != h.view.startErr.Error() {
		t.Errorf("exit %v, ending %+v", exit, end)
	}
}

// TestStaffTerminalLostOnResume: when the terminal cannot be set up again, the
// component is told so and cleans up.
func TestStaffTerminalLostOnResume(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.term.enterErr = errors.New("gone")
	h.s.signals.suspend <- syscall.SIGTSTP
	exit, _ := h.run(t, func(job *staffJob) staffEnding {
		if err := untilStopped(job); !errors.Is(err, errStaffTerminalLost) {
			t.Errorf("stopped by %v", err)
		}
		if _, ok := job.cleanup(); !ok {
			t.Error("no cleanup")
		}
		return keptEnding
	})
	if exit != StaffExitStopped {
		t.Errorf("exit %v", exit)
	}
}

// TestStaffSecondCtrlZ: Ctrl-Z pressed again before the process stopped does
// not stop it once more after fg.
func TestStaffSecondCtrlZ(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	stops := 0
	h.s.stop = func() {
		stops++
		h.s.signals.suspend <- syscall.SIGTSTP
		h.s.signals.resume <- syscall.SIGCONT
	}
	h.run(t, func(job *staffJob) staffEnding {
		round, err := job.proceed()
		if err == nil {
			h.s.signals.suspend <- syscall.SIGTSTP
			<-round.Done()
			round, err = job.proceed()
		}
		if err != nil {
			t.Error(err)
			return keptEnding
		}
		_, _ = job.sleep(round, 2*testLimit) // a second hold would end it
		if round.Err() != nil {
			t.Error("suspended again")
		}
		return keptEnding
	})
	if stops != 1 {
		t.Errorf("stopped %d times", stops)
	}
}

// TestStaffEndingSignalOnContinue: so it is when another process stopped this
// one, both right after SIGCONT and once the component stood by for a process
// that was in the background.
func TestStaffEndingSignalOnContinue(t *testing.T) {
	t.Parallel()
	for name, back := range map[string]func(s *staffSupervisor){
		"right after SIGCONT": (*staffSupervisor).continued,
		"after standing by": func(s *staffSupervisor) {
			s.holding, s.background = s.job.hold(), true
			s.job.parked = true
			s.carryOutHold()
		},
	} {
		h := newSupervisorHarness()
		h.s.settle = longLimit // only the signal ends the wait
		h.term.enterErr = errors.New("gone")
		h.s.signals.terminate <- syscall.SIGHUP
		back(h.s)
		if _, err := h.s.job.proceed(); !errors.Is(err, errStaffHumanStop) {
			t.Errorf("%s: stopped by %v", name, err)
		}
		if h.term.entered != 0 || h.view.resumed != 0 {
			t.Errorf("%s: set up the terminal %d times, resumed the display %d times", name, h.term.entered, h.view.resumed)
		}
	}
}

// TestStaffForegroundLostWhileSettling: a process that lost the foreground
// while it looked for an ending signal leaves the terminal alone and stops
// itself, and comes back once it is in the foreground again.
func TestStaffForegroundLostWhileSettling(t *testing.T) {
	t.Parallel()
	for name, back := range map[string]func(s *staffSupervisor){
		"right after SIGCONT": func(s *staffSupervisor) {
			s.continued()
			s.job.parked = true
			s.carryOutHold()
		},
		"after standing by": func(s *staffSupervisor) {
			s.holding, s.background = s.job.hold(), true
			s.job.parked = true
			s.carryOutHold()
		},
	} {
		h := newSupervisorHarness()
		h.term.onGroup = func() { h.term.group = 1 } // from the second read on
		stops := 0
		h.s.stop = func() {
			stops++
			if h.term.entered != 0 || h.view.resumed != 0 {
				t.Errorf("%s: used the terminal in the background", name)
			}
			h.term.onGroup, h.term.group = nil, 0
			h.s.signals.resume <- syscall.SIGCONT
		}
		back(h.s)
		if stops != 1 || h.term.entered != 1 || h.view.resumed != 1 {
			t.Errorf("%s: stopped %d times, set up the terminal %d times, resumed the display %d times", name, stops, h.term.entered, h.view.resumed)
		}
	}
}

// TestStaffCleanupWhileSettling: a cleanup that begins by itself while the
// supervisor looks for an ending signal is cut off by Ctrl-C at once, and the
// terminal is not set up again for it.
func TestStaffCleanupWhileSettling(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.s.settle = longLimit // only the signal ends the wait
	h.s.cleanupLimit = time.Hour
	h.run(t, func(job *staffJob) staffEnding {
		round, err := job.proceed()
		if err != nil {
			t.Error(err)
			return keptEnding
		}
		h.s.signals.resume <- syscall.SIGCONT
		<-round.Done()
		ctx, ok := job.cleanup()
		if !ok {
			t.Error("no cleanup")
			return keptEnding
		}
		h.s.signals.interrupt <- syscall.SIGINT
		select {
		case <-ctx.Done():
		case <-time.After(longLimit / 2):
			t.Error("the cleanup goes on")
		}
		return keptEnding
	})

	h = newSupervisorHarness()
	h.s.job.cleanup()
	h.s.comeBack()
	if h.term.entered != 0 || h.view.resumed != 0 {
		t.Error("set up the terminal during the cleanup")
	}
}

// TestStaffContinued: what SIGCONT does after a stop from outside, by who has
// the terminal and what was going on. A group that cannot be read counts as
// another's.
func TestStaffContinued(t *testing.T) {
	t.Parallel()
	type result struct {
		paused, entered, resumed int
		holding                  bool // the process stops itself once the component stood by
	}
	back, away := result{entered: 1, resumed: 1}, result{paused: 1, holding: true}
	for name, tc := range map[string]struct {
		before                 func(s *staffSupervisor)
		foreground, background result
	}{
		"running":     {func(*staffSupervisor) {}, back, away},
		"holding":     {func(s *staffSupervisor) { s.holding = s.job.hold() }, result{holding: true}, away},
		"cleaning up": {func(s *staffSupervisor) { s.job.cleanup() }, result{}, result{paused: 1}},
		"a panic":     {func(s *staffSupervisor) { s.panics <- "broken part" }, result{}, away},
	} {
		for where, c := range map[string]struct {
			term *fakeJobTerminal
			want result
		}{
			"foreground": {&fakeJobTerminal{}, tc.foreground},
			"background": {&fakeJobTerminal{group: 1}, tc.background},
			"unreadable": {&fakeJobTerminal{groupErr: errors.New("unreadable")}, tc.background},
		} {
			h := newSupervisorHarness()
			h.s.term = c.term
			tc.before(h.s)
			h.s.continued()
			if got := (result{h.view.paused, c.term.entered, h.view.resumed, h.s.holding}); got != c.want {
				t.Errorf("%s, %s: %+v, want %+v", name, where, got, c.want)
			}
		}
	}
}

// TestStaffContinuedBeforeSend: a process continued in the background begins no
// send from the checks made before the stop, however long the display takes to
// stand by.
func TestStaffContinuedBeforeSend(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.term.group = 1
	round, err := h.s.job.proceed()
	if err != nil {
		t.Fatal(err)
	}
	h.view.onPause = func() {
		if h.s.job.beginSend(round) {
			t.Error("a send began while the display was being paused")
		}
	}
	h.s.continued()
	if h.view.paused != 1 {
		t.Errorf("paused %d times", h.view.paused)
	}
}

// TestStaffEndWithoutTerminal: the end leaves a terminal another group has
// alone, and one whose group cannot be read only when the shell has it.
func TestStaffEndWithoutTerminal(t *testing.T) {
	t.Parallel()
	unreadable := errors.New("unreadable")
	for name, tc := range map[string]struct {
		term  *fakeJobTerminal
		away  bool
		touch bool
	}{
		"background":              {term: &fakeJobTerminal{group: 1}},
		"unreadable, never given": {term: &fakeJobTerminal{groupErr: unreadable}, touch: true},
		"unreadable, given":       {term: &fakeJobTerminal{groupErr: unreadable}, away: true},
	} {
		h := newSupervisorHarness()
		h.s.term, h.s.away = tc.term, tc.away
		exit := h.s.finish(keptEnding)
		if exit != StaffExitStopped || (len(h.view.shown) == 1) != tc.touch || (tc.term.restored.Load() > 0) != tc.touch {
			t.Errorf("%s: exit %v, shown %d, restored %d", name, exit, len(h.view.shown), tc.term.restored.Load())
		}
	}
}

// TestStaffJobRound: a hold ends the round it falls in for good: its context
// is done, its wait counts nothing, and no send starts from its checks, even
// once the hold is over. The next round can do all of it.
func TestStaffJobRound(t *testing.T) {
	t.Parallel()
	job := newStaffJob(longLimit)
	round, err := job.proceed()
	if err != nil {
		t.Fatal(err)
	}
	if used, err := job.sleep(round, time.Millisecond); used != time.Millisecond || err != nil {
		t.Errorf("a whole wait used %v, %v", used, err)
	}
	if !job.hold() {
		t.Fatal("no hold")
	}
	job.release()
	if used, err := job.sleep(round, longLimit); used != 0 || !errors.Is(err, context.Canceled) {
		t.Errorf("a wait cut short used %v, %v", used, err)
	}
	if job.beginSend(round) {
		t.Error("a send began from checks made before the hold")
	}
	next, err := job.proceed()
	if err != nil {
		t.Fatal(err)
	}
	if !job.beginSend(next) || job.cut() || job.endSend() != nil {
		t.Error("the next round could not send")
	}

	// A suspension before anything was typed leaves the job able to send.
	if !job.beginSend(next) || !job.hold() || !job.cut() {
		t.Fatal("the send was not cut")
	}
	job.endUnsent()
	job.release()
	if next, err = job.proceed(); err != nil {
		t.Fatal(err)
	}
	if job.sendWasCut() || !job.beginSend(next) || job.cut() || job.endSend() != nil {
		t.Error("the round after an unsent send could not send")
	}
}

// TestStaffJobAbort: the component wakes up only once the abort is recorded.
// Otherwise it could start its cleanup in between, which no timing in a test
// brings about reliably, so this looks at the moment it is woken.
func TestStaffJobAbort(t *testing.T) {
	t.Parallel()
	job := newStaffJob(longLimit)
	wake, woken := job.cancel, false
	job.cancel = func() { // abort holds the lock here
		wake()
		woken = true
		if !job.aborted {
			t.Error("the component was woken before the abort was recorded")
		}
	}
	job.abort()
	if _, ok := job.cleanup(); ok || !woken {
		t.Errorf("a cleanup started: %v, woken: %v", ok, woken)
	}
}

// TestStaffJobSendCut: a hold or a stop during a send ends the workflow even
// when the hold is over before the send is.
func TestStaffJobSendCut(t *testing.T) {
	t.Parallel()
	for name, cut := range map[string]func(*staffJob){
		"a hold": func(j *staffJob) { j.hold(); j.release() },
		"a stop": func(j *staffJob) { j.halt(errStaffHumanStop) },
	} {
		job := newStaffJob(longLimit)
		round, err := job.proceed()
		if err != nil || !job.beginSend(round) {
			t.Fatalf("%s: no send: %v", name, err)
		}
		cut(job)
		if !job.cut() {
			t.Errorf("%s: the send may type on", name)
		}
		if err := job.endSend(); !errors.Is(err, errStaffSendCut) {
			t.Errorf("%s: endSend: %v", name, err)
		}
	}
}

// TestStaffPanicWhileSuspending: a panic that arrives around a suspension ends
// the run before the process stops again or the component goes on, so nothing
// draws and no record is touched.
func TestStaffPanicWhileSuspending(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		beforeStop bool // the panic comes before the process stops, not while it does
		signal     bool // SIGTERM comes along with it
		stops      int
	}{
		"before the stop":            {beforeStop: true},
		"before the stop, a SIGTERM": {beforeStop: true, signal: true},
		"during the stop":            {stops: 1},
		"during the stop, a SIGTERM": {signal: true, stops: 1},
	} {
		// The order in which the goroutines run decides what a mistake does.
		for range 50 {
			h := newSupervisorHarness()
			broken := func() {
				h.s.panics <- "broken part"
				if tc.signal {
					h.s.signals.terminate <- syscall.SIGTERM
				}
			}
			stops := 0
			h.s.stop = func() {
				stops++
				if !tc.beforeStop {
					broken()
				}
				h.s.signals.resume <- syscall.SIGCONT
			}
			if tc.beforeStop {
				h.view.onPause = broken
			}
			h.s.signals.suspend <- syscall.SIGTSTP
			cleaned := make(chan bool, 1)
			exit, end := h.run(t, func(job *staffJob) staffEnding {
				_ = untilStopped(job)
				_, ok := job.cleanup()
				cleaned <- ok
				return keptEnding
			})
			if exit != StaffExitFailure || end.detail != "broken part" || <-cleaned {
				t.Fatalf("%s: exit %v, ending %+v, or a cleanup after the panic", name, exit, end)
			}
			if stops != tc.stops || h.view.resumed != 0 {
				t.Fatalf("%s: stopped %d times, resumed the display %d times", name, stops, h.view.resumed)
			}
		}
	}
}

// TestStaffHaltAfterPanic: a signal taken before a panic that is waiting does
// not wake the component, which would start its cleanup.
func TestStaffHaltAfterPanic(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.s.panics <- "broken part"
	h.s.halt(errStaffHumanStop)
	if _, err := h.s.job.proceed(); err != nil {
		t.Errorf("the component was stopped by %v", err)
	}
}

// TestStaffCleanupAfterPanic: a component that reaches its cleanup by itself
// while a panic waits for run gets none, and the ending shown is the one it
// said to expect.
func TestStaffCleanupAfterPanic(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.s.job.expect(keptEnding)
	h.s.spawn(func() { panic("broken part") })
	terminaltestutil.WaitFor(t, "the panic", h.s.panicWaits)
	if _, ok := h.s.job.cleanup(); ok {
		t.Error("a cleanup started")
	}
	exit := h.s.ended(staffEnding{record: staffRecordReleased})
	if end := <-h.view.shown; exit != StaffExitFailure || end.record != keptEnding.record || !strings.Contains(end.detail, "broken part") {
		t.Errorf("exit %v, ending %+v", exit, end)
	}
}

// TestStaffEndingSignalOnResume: a signal that ends the run and arrived while
// the process was stopped is handled before the terminal is set up again and
// the component goes on, whichever of it and SIGCONT is seen first.
func TestStaffEndingSignalOnResume(t *testing.T) {
	t.Parallel()
	for range 50 {
		h := newSupervisorHarness()
		h.term.enterErr = errors.New("gone")
		h.s.stop = func() {
			h.s.settle = longLimit // only the signal ends the wait after SIGCONT
			h.s.signals.resume <- syscall.SIGCONT
			h.s.signals.terminate <- syscall.SIGHUP
		}
		h.s.signals.suspend <- syscall.SIGTSTP
		h.run(t, func(job *staffJob) staffEnding {
			if err := untilStopped(job); !errors.Is(err, errStaffHumanStop) {
				t.Errorf("stopped by %v", err)
			}
			return keptEnding
		})
		if h.term.entered != 0 || h.view.resumed != 0 {
			t.Fatalf("set up the terminal %d times, resumed the display %d times", h.term.entered, h.view.resumed)
		}
	}
}
