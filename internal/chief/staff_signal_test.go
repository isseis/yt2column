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
)

// fakeJobTerminal is a terminal whose foreground group is this process's own
// unless group says another.
type fakeJobTerminal struct {
	group    atomic.Int64
	enterErr error
	restored atomic.Int64
}

func (f *fakeJobTerminal) EnterKeyMode() error { return f.enterErr }
func (f *fakeJobTerminal) Restore() error      { f.restored.Add(1); return nil }
func (f *fakeJobTerminal) ForegroundGroup() (int, error) {
	if g := f.group.Load(); g != 0 {
		return int(g), nil
	}
	return syscall.Getpgrp(), nil
}

// fakeDisplay keeps the ending shown.
type fakeDisplay struct {
	startErr error
	onFinish func()
	shown    chan staffEnding
}

func (f *fakeDisplay) start(func(func())) error  { return f.startErr }
func (f *fakeDisplay) pause(bool, time.Duration) {}
func (f *fakeDisplay) resume()                   {}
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

var keptEnding = staffEnding{exit: StaffExitStopped, record: staffRecordLeft}

// TestStaffCleanupLimit: a cleanup that does not end is given up at its limit
// after a signal, and on Ctrl-C however it began; the ending shown is the one
// to expect then. The component sees its cleanup's context end.
func TestStaffCleanupLimit(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		limit, contextLimit time.Duration
		signals             func(s staffSignals) // sent once the cleanup began
		first               os.Signal            // what stopped the run; nil when it ended by itself
	}{
		"the supervisor's limit": {limit: testLimit, contextLimit: longLimit, first: syscall.SIGTERM},
		"the context's limit":    {limit: longLimit, contextLimit: testLimit, first: syscall.SIGTERM},
		"Ctrl-C after a signal":  {limit: longLimit, contextLimit: longLimit, first: syscall.SIGTERM, signals: func(s staffSignals) { s.interrupt <- syscall.SIGINT }},
		"Ctrl-C after an end":    {limit: longLimit, contextLimit: longLimit, signals: func(s staffSignals) { s.interrupt <- syscall.SIGINT }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := newSupervisorHarness()
			h.s.cleanupLimit, h.s.job.cleanupLimit = tc.limit, tc.contextLimit
			if tc.first != nil {
				h.s.signals.terminate <- tc.first
			}
			exit, end := h.run(t, func(job *staffJob) staffEnding {
				job.expect(keptEnding)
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
				<-ctx.Done()
				return keptEnding
			})
			if exit != StaffExitStopped || end.record != staffRecordLeft || h.term.restored.Load() == 0 {
				t.Errorf("exit %v, ending %+v, restored %d", exit, end, h.term.restored.Load())
			}
		})
	}
}

// TestStaffAbortDoesNotWait: a component that never returns does not hold up
// the end past the grace, and the ending is the one it said to expect.
func TestStaffAbortDoesNotWait(t *testing.T) {
	t.Parallel()
	h := newSupervisorHarness()
	h.s.cleanupLimit, h.s.abortGrace = testLimit, testLimit
	never := make(chan struct{})
	t.Cleanup(func() { close(never) })
	h.s.signals.terminate <- syscall.SIGHUP
	exit, end := h.run(t, func(job *staffJob) staffEnding {
		job.expect(keptEnding)
		<-never
		return staffEnding{}
	})
	if exit != StaffExitStopped || end.record != staffRecordLeft {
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
		h.view.onFinish = func() { panic("broken display") }
		exit, _ := h.run(t, func(*staffJob) staffEnding { return staffEnding{exit: StaffExitEnded} })
		if exit != StaffExitFailure || h.term.restored.Load() == 0 {
			t.Errorf("exit %v, restored %d", exit, h.term.restored.Load())
		}
	})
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
