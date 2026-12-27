package chief

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"sync"
	"syscall"
	"time"
)

// This file receives the signals of a chief staff process apart from the
// workflow, the display, and the status reads, so a blocked terminal write or
// a slow command never delays them. staffJob is what the workflow component
// sees: where it may stand by, and when it has to stop. staffSupervisor is the
// other side: it handles the signals, suspends the process, bounds the cleanup
// and the last write, and turns a panic into an ordinary failure.

// The limits of the supervisor.
const (
	// staffCleanupLimit is how long the cleanup after a signal may take, the
	// wait for the worktree's exclusion included.
	staffCleanupLimit = 10 * time.Second
	// staffLastWriteLimit is how long the last write to the terminal, and the
	// one that leaves the alternate screen before a suspension, may take: a
	// terminal whose other side reads nothing would block them forever.
	staffLastWriteLimit = 2 * time.Second
	// staffAbortGrace is how long an aborted workflow component has to
	// return: a record it was changing is told as it is, and its commands get
	// the signal to end.
	staffAbortGrace = 500 * time.Millisecond
	// staffStopSettle is how long the supervisor looks for an ending signal
	// before it stops the process and before it sets up the terminal again, so
	// every way back to the foreground takes this long, and how long a send
	// waits for a signal that ends its round. One that arrived while the
	// process was stopped is delivered along with SIGCONT, in no fixed order.
	staffStopSettle = 50 * time.Millisecond
)

// The reasons the workflow component is told to stop by. errStaffHumanStop is
// a signal, errStaffTerminalLost a terminal that could not be set up again
// after a suspension, errStaffSendCut a send stopped or suspended before its
// input was confirmed.
var (
	errStaffHumanStop    = errors.New("stopped by the human")
	errStaffTerminalLost = errors.New("the terminal could not be set up again")
	errStaffSendCut      = errors.New("the send was cut short")
	errStaffAborted      = errors.New("the run was aborted")
)

// staffJob is the workflow component's side of the signals. Its methods up to
// expect are the component's, called from its one goroutine except cut; the
// others are the supervisor's.
//
// The component works in rounds. It starts each with proceed, reads with the
// context proceed gave, and when that context ends it drops what it read,
// counts no failure, and starts the next round. It brackets every send with
// beginSend and endSend or endUnsent, and it changes the records of the run's end only in
// the context cleanup gives.
type staffJob struct {
	cleanupLimit time.Duration
	settle       time.Duration
	// changed wakes the supervisor when standsBy or inCleanup may have changed.
	changed chan struct{}

	mu       sync.Mutex
	reads    context.Context
	cancel   context.CancelFunc
	released chan struct{} // closed when a hold ends; nil without one
	parked   bool
	sending  bool
	wasCut   bool
	stopped  error
	aborted  bool
	cleaning bool
	endClean context.CancelFunc
	fallback staffEnding
}

// The send and the relay ask the job before each input.
var _ sendGate = (*staffJob)(nil)

func newStaffJob(cleanupLimit time.Duration) *staffJob {
	j := &staffJob{cleanupLimit: cleanupLimit, settle: staffStopSettle, changed: make(chan struct{}, 1)}
	j.reads, j.cancel = context.WithCancel(context.Background())
	return j
}

// proceed stands by while the process is to be suspended, and returns the
// context of the next round's reads and waits. An error means that the
// component stops the workflow and cleans up.
func (j *staffJob) proceed() (context.Context, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.standByLocked()
	if j.stopped != nil {
		return nil, j.stopped
	}
	return j.reads, nil
}

// standByLocked waits until no hold is in effect. It gives up the lock while
// it waits.
func (j *staffJob) standByLocked() {
	for j.released != nil {
		released := j.released
		j.parked = true
		j.notify()
		j.mu.Unlock()
		<-released
		j.mu.Lock()
		j.parked = false
	}
}

// sleep waits d in a round's context and returns how much of a wait's limit it
// used: d for a whole wait, and nothing for one a suspension or a stop ended,
// so the time the process was suspended never counts.
func (j *staffJob) sleep(ctx context.Context, d time.Duration) (time.Duration, error) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-timer.C:
		return d, nil
	}
}

// beginSend starts a send, before its last check and its first record, in the
// round whose context is given. When it reports false nothing may be sent or
// recorded: that round's checks are from before a suspension or a stop, so the
// component starts the next round, which checks everything again.
//
// It waits for settle first. A process that was just continued runs before its
// supervisor has seen the signal, and would send from checks as old as the
// suspension. A wait that took much longer than settle holds such a suspension
// itself, so it is done again.
func (j *staffJob) beginSend(round context.Context) bool {
	for {
		start := time.Now()
		if _, err := j.sleep(round, j.settle); err != nil {
			return false
		}
		if time.Since(start) < j.settle+staffStopSettle {
			break
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if round.Err() != nil {
		return false
	}
	j.sending = true
	return true
}

// cut reports whether the send in progress must type nothing more. The herdr
// call that is running goes on to its own limit.
func (j *staffJob) cut() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.wasCut
}

// endSend ends the send beginSend started, once its input was confirmed or it
// stopped. After a suspension or a stop during the send it stands by first,
// then returns errStaffSendCut: the component stops the workflow, with the
// pane's work unknown.
func (j *staffJob) endSend() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.sending = false
	if !j.wasCut {
		return nil
	}
	j.standByLocked()
	return errStaffSendCut
}

// endUnsent ends a send that typed nothing: a suspension or a stop during it is
// one between two rounds, which proceed handles.
func (j *staffJob) endUnsent() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.sending, j.wasCut = false, false
}

// cleanup starts the cleanup and returns its context, which has a limit when a
// signal stopped the run. From here on the process is not suspended. ok is
// false when the run was aborted or a part panicked: the component touches no
// record then, and what it returns is not shown.
func (j *staffJob) cleanup() (ctx context.Context, ok bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.aborted {
		return nil, false
	}
	j.cleaning = true
	j.releaseLocked()
	if j.stopped != nil {
		ctx, j.endClean = context.WithTimeout(context.Background(), j.cleanupLimit)
	} else {
		ctx, j.endClean = context.WithCancel(context.Background())
	}
	j.notify()
	return ctx, true
}

// expect gives the ending to show when the component has none of its own: a
// part panicked, its cleanup was aborted, or an abort kept its cleanup from
// starting. The component calls it whenever what the ending would say of the
// records changes.
func (j *staffJob) expect(end staffEnding) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.fallback = end
}

func (j *staffJob) expected() staffEnding {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.fallback
}

func (j *staffJob) notify() {
	select {
	case j.changed <- struct{}{}:
	default:
	}
}

// hold asks the component to stand by: it ends the reads, and a send in
// progress types nothing more. It reports false when the component is past
// that: stopped or cleaning up.
func (j *staffJob) hold() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.stopped != nil || j.cleaning {
		return false
	}
	if j.released == nil {
		j.released = make(chan struct{})
	}
	j.wasCut = j.wasCut || j.sending
	j.cancel()
	return true
}

// release ends a hold.
func (j *staffJob) release() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.releaseLocked()
}

func (j *staffJob) releaseLocked() {
	if j.released == nil {
		return
	}
	close(j.released)
	j.released = nil
	if j.stopped == nil {
		j.reads, j.cancel = context.WithCancel(context.Background())
	}
}

// halt tells the component to stop the workflow because of cause, which wakes
// it when it stands by. It reports whether a send is in progress. The first
// cause stands, and a component already cleaning up goes on.
func (j *staffJob) halt(cause error) (sending bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.haltLocked(cause)
}

func (j *staffJob) haltLocked(cause error) (sending bool) {
	if j.stopped == nil && !j.cleaning {
		j.stopped = cause
	}
	j.wasCut = j.wasCut || j.sending
	j.cancel()
	j.releaseLocked()
	return j.sending
}

// abort ends the cleanup too, and keeps one that has not started from starting.
func (j *staffJob) abort() {
	j.mu.Lock()
	defer j.mu.Unlock()
	// Under one lock: the component wakes up and could start its cleanup.
	j.aborted = true
	j.haltLocked(errStaffAborted)
	if j.endClean != nil {
		j.endClean()
	}
}

// forbidCleanup keeps a cleanup that has not started from starting, without
// waking the component.
func (j *staffJob) forbidCleanup() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.aborted = true
}

func (j *staffJob) standsBy() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.parked
}

func (j *staffJob) inCleanup() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.cleaning
}

// sendWasCut reports whether a send was cut short and has ended, so nothing
// but the cleanup is left.
func (j *staffJob) sendWasCut() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.wasCut && !j.sending
}

// staffSignals are the signals the supervisor handles, by what they do. Each
// channel holds one signal, so a repeated one is one, and no kind crowds out
// another. SIGWINCH is not among them: the display reads the size each time it
// draws.
type staffSignals struct {
	interrupt chan os.Signal // SIGINT, SIGQUIT: the human's keys
	terminate chan os.Signal // SIGTERM, SIGHUP
	suspend   chan os.Signal // SIGTSTP
	resume    chan os.Signal // SIGCONT
}

func newStaffSignals() staffSignals {
	return staffSignals{
		interrupt: make(chan os.Signal, 1),
		terminate: make(chan os.Signal, 1),
		suspend:   make(chan os.Signal, 1),
		resume:    make(chan os.Signal, 1),
	}
}

// listenStaffSignals starts receiving the signals, for the rest of the
// process. Call it before the terminal's settings change. SIGTTIN is ignored:
// a terminal read in the background then fails instead of stopping the process
// again before it can handle an ending signal.
func listenStaffSignals() staffSignals {
	s := newStaffSignals()
	signal.Ignore(syscall.SIGTTIN)
	signal.Notify(s.interrupt, syscall.SIGINT, syscall.SIGQUIT)
	signal.Notify(s.terminate, syscall.SIGTERM, syscall.SIGHUP)
	signal.Notify(s.suspend, syscall.SIGTSTP)
	signal.Notify(s.resume, syscall.SIGCONT)
	return s
}

// stopStaffProcess stops this process as a shell's job. SIGSTOP needs no
// change of the SIGTSTP handler, which another Ctrl-Z could meet half done.
func stopStaffProcess() { _ = syscall.Kill(syscall.Getpid(), syscall.SIGSTOP) }

// staffJobTerminal is the part of *terminal.Terminal the supervisor uses.
type staffJobTerminal interface {
	EnterKeyMode() error
	Restore() error
	ForegroundGroup() (int, error)
}

// staffDisplay is the display as the supervisor sees it.
type staffDisplay interface {
	// start opens the screen and runs the display's loop with spawn.
	start(spawn func(func())) error
	// pause stops the drawing and the input reading, waiting at most limit.
	// With leave it returns to the original screen first. Pausing again does
	// nothing.
	pause(leave bool, limit time.Duration)
	// resume withdraws the question and draws the screen anew, after the
	// terminal was set up.
	resume()
	finish(end staffEnding)
}

// staffSupervisor runs one chief staff process under its signals. Its fields
// below the limits belong to the goroutine of run.
type staffSupervisor struct {
	job     *staffJob
	signals staffSignals
	term    staffJobTerminal
	view    staffDisplay
	group   int    // this process's process group
	stop    func() // stops the process until SIGCONT

	cleanupLimit   time.Duration
	lastWriteLimit time.Duration
	abortGrace     time.Duration
	settle         time.Duration

	panics chan string
	done   chan staffEnding
	// holding is true from a hold until the component stood by. background
	// is true when the process was seen in the background since then.
	holding    bool
	background bool
	// away is true while the terminal belongs to the shell.
	away     bool
	stopping bool
	expired  <-chan time.Time
	// errOut gets the text of a panic during the last write.
	errOut io.Writer
}

func newStaffSupervisor(signals staffSignals, term staffJobTerminal, view staffDisplay) *staffSupervisor {
	return &staffSupervisor{
		job:            newStaffJob(staffCleanupLimit),
		signals:        signals,
		term:           term,
		view:           view,
		group:          syscall.Getpgrp(),
		stop:           stopStaffProcess,
		cleanupLimit:   staffCleanupLimit,
		lastWriteLimit: staffLastWriteLimit,
		abortGrace:     staffAbortGrace,
		settle:         staffStopSettle,
		panics:         make(chan string, 1),
		done:           make(chan staffEnding, 1),
		errOut:         os.Stderr,
	}
}

// spawn runs f concurrently. Contract: every goroutine of a chief staff
// process starts through it, because a panic outside it ends the process with
// Go's exit code and leaves the terminal as it is.
func (s *staffSupervisor) spawn(f func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				// Before run takes the panic, which may be a while: the component
				// can reach its cleanup by itself.
				s.job.forbidCleanup()
				select {
				case s.panics <- staffPanicText(r):
				default: // an earlier panic already ends the run
				}
			}
		}()
		f()
	}()
}

// staffPanicText is the detail shown for a recovered panic, with the stack of
// the goroutine that calls it.
func staffPanicText(r any) string { return fmt.Sprintf("panic: %v\n%s", r, debug.Stack()) }

// run opens the display, runs work, the workflow component, and returns how
// the process ends. Contract: when it returns, the terminal has its settings
// from before the start, unless it belongs to the shell or is gone; the caller
// ends the process, since an aborted component may still be running.
func (s *staffSupervisor) run(work func(*staffJob) staffEnding) (exit StaffExit) {
	defer func() {
		if r := recover(); r != nil {
			exit = s.failed(staffPanicText(r))
		}
	}()
	// A panic changes the exit; what is left is a run a signal cut off.
	s.job.expect(staffEnding{exit: StaffExitStopped, record: staffRecordNotCreated})
	if err := s.view.start(s.spawn); err != nil {
		return s.finish(staffEnding{detail: err.Error(), record: staffRecordNotCreated})
	}
	s.spawn(func() { s.done <- work(s.job) })
	for {
		select {
		case end := <-s.done:
			return s.ended(end)
		case text := <-s.panics:
			return s.failed(text)
		case <-s.expired:
			return s.aborted()
		case <-s.signals.interrupt:
			if s.inCleanup() {
				return s.aborted()
			}
			s.halt(errStaffHumanStop)
		case <-s.signals.terminate:
			// A cleanup that began by itself gets its limit here.
			if !s.stopping {
				s.halt(errStaffHumanStop)
			}
		case <-s.signals.suspend:
			if s.job.hold() {
				s.holding, s.background = true, false
			}
		case <-s.signals.resume:
			s.continued()
		case <-s.job.changed:
		}
		s.carryOutHold()
	}
}

// carryOutHold suspends the process once the component stands by, and forgets
// a hold the cleanup overtook.
func (s *staffSupervisor) carryOutHold() {
	if s.inCleanup() {
		s.holding = false
	}
	if !s.holding || !s.job.standsBy() {
		return
	}
	s.holding = false
	// Not every shell's fg sends SIGCONT to a job that is running, so this is
	// where a process held in the background learns that it is back.
	if s.background && s.foreground() && s.settledInForeground() {
		return
	}
	s.suspend()
}

func (s *staffSupervisor) inCleanup() bool { return s.stopping || s.job.inCleanup() }

// halt stops the workflow because of cause and starts the cleanup's limit. A
// herdr call that is sending goes on to its own limit first, and then has time
// to end. After a panic it does nothing: the component would wake up and could
// change the records before run takes the panic.
func (s *staffSupervisor) halt(cause error) {
	if s.panicWaits() {
		return
	}
	s.stopping = true
	limit := s.cleanupLimit
	if s.job.halt(cause) {
		limit += herdrTimeout + staffGroupStopGrace + commandWaitDelay
	}
	s.expired = time.After(limit)
}

// foreground reports whether this process may use the terminal: false when
// another group has it, and when that cannot be read.
func (s *staffSupervisor) foreground() bool {
	group, err := s.term.ForegroundGroup()
	return err == nil && group == s.group
}

// mayTouchTerminal is foreground for the end of the run. A terminal whose
// group cannot be read is still put back when it was not handed to the shell.
func (s *staffSupervisor) mayTouchTerminal() bool {
	group, err := s.term.ForegroundGroup()
	if err != nil {
		return !s.away
	}
	return group == s.group
}

// continued handles SIGCONT outside a suspension: another process stopped this
// one with a signal that cannot be caught, with no chance to put the terminal
// back. In the foreground the terminal is set up again and the component
// starts a new round; in the background everything stands by and the process
// stops again, unless it is back in the foreground by then. In the foreground a
// hold already waiting for the component goes on.
//
// The hold comes before the pause, which may wait for the display longer than
// beginSend waits: a send would begin meanwhile from checks as old as the stop.
func (s *staffSupervisor) continued() {
	foreground := s.foreground()
	if foreground && s.holding {
		return
	}
	held := s.job.hold()
	if foreground && (!held || s.settledInForeground()) {
		return
	}
	s.view.pause(false, s.lastWriteLimit)
	s.holding, s.background = held, held
}

// settledInForeground ends a hold of a process seen in the foreground: it looks
// for an ending signal and then comes back. It reports false, with the hold
// still in effect, when the process is in the background by then: it may have
// been stopped and continued again during the wait.
func (s *staffSupervisor) settledInForeground() bool {
	if ending, _ := s.endingArrives(); ending {
		return true
	}
	if !s.foreground() {
		return false
	}
	s.comeBack()
	return true
}

// endingArrives looks for an ending signal for settle, anew after each SIGCONT,
// and halts the workflow when one comes. Call it before the terminal is set up
// again: a signal that arrived while the process was stopped comes along with
// SIGCONT, in no fixed order. resumed reports whether a SIGCONT came. Ctrl-C
// during a cleanup that began by itself meanwhile is left for run, which cuts
// the cleanup off.
func (s *staffSupervisor) endingArrives() (ending, resumed bool) {
	for {
		select {
		case key := <-s.signals.interrupt:
			if s.job.inCleanup() {
				select {
				case s.signals.interrupt <- key:
				default: // another one is there already
				}
				return true, resumed
			}
			s.halt(errStaffHumanStop)
			return true, resumed
		case <-s.signals.terminate:
			s.halt(errStaffHumanStop)
			return true, resumed
		case <-s.signals.resume:
			resumed = true
		case <-time.After(s.settle):
			return false, resumed
		}
	}
}

// suspend stops the process until it is in the foreground again, or an ending
// signal or a panic came, which run takes. The component stands by. A process
// already in the background leaves the terminal alone, which the shell has.
func (s *staffSupervisor) suspend() {
	foreground := s.foreground()
	s.view.pause(foreground, s.lastWriteLimit)
	if foreground {
		_ = s.term.Restore()
	}
	s.away = true
	resumed := false
	for {
		ending, again := s.endingArrives()
		if ending || s.panicWaits() {
			return
		}
		if (resumed || again) && s.foreground() {
			s.comeBack()
			return
		}
		s.stop()
		<-s.signals.resume
		resumed = true
		// A second Ctrl-Z pressed before the stop asked for this one.
		select {
		case <-s.signals.suspend:
		default:
		}
	}
}

// comeBack sets up the terminal and lets the component go on. After a send
// that was cut short only the cleanup is left, which needs no screen, and so it
// is when the cleanup began by itself. After a panic the component stays where
// it is, as in halt.
func (s *staffSupervisor) comeBack() {
	if s.panicWaits() || s.job.inCleanup() {
		return
	}
	if s.job.sendWasCut() {
		s.job.release()
		return
	}
	if err := s.term.EnterKeyMode(); err != nil {
		s.halt(errStaffTerminalLost)
		return
	}
	s.away = false
	s.view.resume()
	s.job.release()
}

// aborted ends the run without waiting for the cleanup, with the ending the
// component returns within the grace or, failing that, the one it said to
// expect. A component whose cleanup never started has no ending of its own.
func (s *staffSupervisor) aborted() StaffExit {
	s.job.abort()
	select {
	case end := <-s.done:
		if !s.job.inCleanup() {
			end = s.job.expected()
		}
		return s.ended(end)
	case text := <-s.panics:
		return s.failed(text)
	case <-time.After(s.abortGrace):
		return s.ended(s.job.expected())
	}
}

// failed ends the run after a panic. Contract: no record is touched from here
// on, even when the component could still clean up.
func (s *staffSupervisor) failed(text string) StaffExit {
	s.job.abort()
	select {
	case <-s.done:
	case <-time.After(s.abortGrace):
	}
	return s.finish(s.job.expected().panicked(text))
}

// panicked is the ending with a panic's text as its failure; what it says of
// the records stands.
func (end staffEnding) panicked(text string) staffEnding {
	end.exit, end.detail = StaffExitFailure, text
	return end
}

// ended ends the run with an ending that is not a panic's. A panic may have
// arrived along with it, and a select takes either one, so it is looked for
// here. The component is not waited for again, as failed would. One the panic
// kept from its cleanup has no ending of its own.
func (s *staffSupervisor) ended(end staffEnding) StaffExit {
	if text := s.pendingPanic(); text != "" {
		if !s.job.inCleanup() {
			end = s.job.expected()
		}
		end = end.panicked(text)
	}
	return s.finish(end)
}

// panicWaits reports whether a panic arrived that run has not taken yet.
func (s *staffSupervisor) panicWaits() bool { return len(s.panics) > 0 }

// pendingPanic returns the text of a panic nobody took yet, empty without one.
func (s *staffSupervisor) pendingPanic() string {
	select {
	case text := <-s.panics:
		return text
	default:
		return ""
	}
}

// finish shows the ending and puts the terminal back, unless the terminal
// belongs to the shell. A last write that takes too long is given up. A panic
// in it, or in another part meanwhile, leaves its text after the ending.
func (s *staffSupervisor) finish(end staffEnding) StaffExit {
	if !s.mayTouchTerminal() {
		return end.exit
	}
	broken := s.lastWrite(func() { s.view.finish(end) })
	// The display put the terminal back unless it was stuck or panicked.
	_ = s.term.Restore()
	if broken == "" {
		broken = s.pendingPanic()
	}
	if broken != "" {
		end.exit = StaffExitFailure
		s.lastWrite(func() { _, _ = io.WriteString(s.errOut, Sanitize(broken)+"\n") })
	}
	return end.exit
}

// lastWrite runs write for at most lastWriteLimit, and returns the text of its
// panic, empty without one.
func (s *staffSupervisor) lastWrite(write func()) (broken string) {
	ended := make(chan string, 1)
	s.spawn(func() {
		text := ""
		defer func() { ended <- text }()
		defer func() {
			if r := recover(); r != nil {
				text = staffPanicText(r)
			}
		}()
		write()
	})
	select {
	case broken = <-ended:
	case <-time.After(s.lastWriteLimit):
	}
	return broken
}
