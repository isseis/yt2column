//go:build test

package chief

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/terminal"
	"github.com/isseis/yt2column/internal/terminal/testutil"
)

// These tests run the supervisor and the real display on a pseudo-terminal,
// in a process a small shell started, with a stand-in for the workflow
// component. The stand-in and the test talk through files in a directory
// (marks): the test waits for one, not for a time, except where a comment says
// that nothing shows the state it needs.

// staffMarksVariable names the directory of the marks.
const staffMarksVariable = "CHIEF_TEST_STAFF_MARKS"

// The marks. markRecord stands for staff-active: the stand-in makes it at the
// start and removes it when its cleanup releases the run.
const (
	markRecord   = "record"
	markSending  = "sending"      // an input is on its way
	markCut      = "cut"          // the send was told to type nothing more
	markFront    = "foreground"   // the process has the terminal, after the cut
	markReturn   = "return"       // the test lets the input's call return
	markSecond   = "second-input" // the rest of the input was sent
	markChecking = "checking"     // the checks before a send began
	markChecked  = "checked"      // the checks ended, and the send may begin
	markCleanup  = "cleanup"      // the cleanup started
	markFree     = "free"         // the test lets the cleanup's lock go
	markAnswered = "answered"
	markReading  = "reading"
	markBlocked  = "blocked" // a write to the terminal does not return
)

// The stand-ins, by the name the shell starts them with.
const (
	standInWaits   = "staff-waits"  // shows a question and waits
	standInSends   = "staff-sends"  // is in the middle of a send
	standInChecks  = "staff-checks" // checks until markReturn, then would send
	standInLocked  = "staff-locked" // its cleanup waits for markFree
	standInPanics  = "staff-panics" // panics on an answer
	standInReads   = "staff-reads"  // only reads keys, until a read fails
	staffExitShift = 40             // tells a result from an exit code of Go's
	blockedAfter   = 300 * time.Millisecond
	// checksSettle leaves the test time to stop the process in the wait.
	checksSettle = time.Second
)

// staffStandIns are the programs RunChild runs in a copy of the test binary.
func staffStandIns() map[string]func() int {
	programs := map[string]func() int{}
	for _, name := range []string{standInWaits, standInSends, standInChecks, standInLocked, standInPanics} {
		programs[name] = func() int { return runStaffStandIn(name) }
	}
	programs[standInReads] = readUntilFailure
	return programs
}

// readUntilFailure reads keys under the signals of a run, without a
// supervisor that would stop the reading, and ends well when a read fails.
func readUntilFailure() int {
	listenStaffSignals()
	term, err := terminal.Open(os.Stdin, os.Stdout)
	if err == nil {
		err = term.EnterKeyMode()
	}
	if err != nil {
		return 1
	}
	_ = mark(markReading)
	for err == nil {
		_, err = term.ReadKeys(make([]byte, 1))
	}
	return staffExitShift
}

func mark(name string) error {
	return os.WriteFile(filepath.Join(os.Getenv(staffMarksVariable), name), nil, 0o600)
}

func marked(name string) bool {
	_, err := os.Stat(filepath.Join(os.Getenv(staffMarksVariable), name))
	return !errors.Is(err, fs.ErrNotExist)
}

// blockMarker is a writer that marks a write that does not return.
type blockMarker struct{ w io.Writer }

func (b blockMarker) Write(p []byte) (int, error) {
	timer := time.AfterFunc(blockedAfter, func() { _ = mark(markBlocked) })
	defer timer.Stop()
	return b.w.Write(p)
}

func runStaffStandIn(name string) int {
	signals := listenStaffSignals()
	term, err := terminal.Open(os.Stdin, os.Stdout)
	if err != nil {
		return 1
	}
	view := newStaffView(term, blockMarker{os.Stdout}, time.Now, time.Sleep)
	s := newStaffSupervisor(signals, term, view)
	if name == standInLocked {
		// Only what the test does ends the cleanup.
		s.cleanupLimit, s.job.cleanupLimit = time.Hour, time.Hour
	}
	if name == standInChecks {
		s.job.settle = checksSettle
	}
	w := &staffStandIn{name: name, job: s.job, view: view, spawn: s.spawn, foreground: s.foreground}
	return staffExitShift + int(s.run(func(*staffJob) staffEnding { return w.run() }))
}

// staffStandIn stands in for the workflow component.
type staffStandIn struct {
	name  string
	job   *staffJob
	view  *staffView
	spawn func(func())
	// foreground reports whether the process has the terminal.
	foreground func() bool
}

func (w *staffStandIn) run() staffEnding {
	_ = mark(markRecord)
	kept := staffEnding{exit: StaffExitStopped, record: staffRecordLeft}
	w.job.expect(kept)
	w.view.progress(staffTestProgress())
	lost := w.rounds()
	ctx, ok := w.job.cleanup()
	if !ok {
		return staffEnding{}
	}
	_ = mark(markCleanup)
	for w.name == standInLocked && !marked(markFree) {
		if _, err := w.job.sleep(ctx, time.Millisecond); err != nil {
			return kept
		}
	}
	if lost {
		return kept
	}
	_ = os.Remove(filepath.Join(os.Getenv(staffMarksVariable), markRecord))
	return staffEnding{exit: StaffExitStopped, record: staffRecordReleased}
}

// rounds shows a question in each round until the workflow has to stop, and
// reports whether a send was cut short.
func (w *staffStandIn) rounds() (lost bool) {
	for id := 1; ; id++ {
		ctx, err := w.job.proceed()
		if err != nil {
			return false
		}
		if w.name == standInChecks && id == 1 {
			_ = mark(markChecking)
			for !marked(markReturn) {
				time.Sleep(time.Millisecond)
			}
			_ = mark(markChecked)
			if w.job.beginSend(ctx) {
				_ = mark(markSending)
				_ = w.job.endSend()
			}
		}
		if w.name == standInSends && w.job.beginSend(ctx) {
			_ = mark(markSending)
			for cut := false; !marked(markReturn); time.Sleep(time.Millisecond) {
				if !cut && w.job.cut() {
					cut = true
					_ = mark(markCut)
				}
				if cut && w.foreground() {
					_ = mark(markFront)
				}
			}
			if !w.job.cut() {
				_ = mark(markSecond)
			}
			if w.job.endSend() != nil {
				return true
			}
		}
		q := staffTestQuestion()
		q.id = id
		w.view.ask(q)
		select {
		case a := <-w.view.answers():
			if a.question == id {
				_ = mark(markAnswered)
			}
			if w.name == standInPanics {
				w.spawn(func() { panic("a concurrent part broke") })
			}
			<-ctx.Done()
		case <-ctx.Done():
		}
	}
}

// staffOnPTY is one stand-in running on a pseudo-terminal.
type staffOnPTY struct {
	t      *testing.T
	pty    *terminaltestutil.PTY
	shell  *terminaltestutil.Shell
	before syscall.Termios
}

// startStaffStandIn starts a stand-in and waits until it shows its question,
// or is sending.
func startStaffStandIn(t *testing.T, name string) *staffOnPTY {
	t.Helper()
	t.Setenv(staffMarksVariable, t.TempDir())
	p := terminaltestutil.OpenPTY(t)
	s := &staffOnPTY{t: t, pty: p, before: p.Settings(t)}
	s.shell = p.StartShell(t, name)
	switch name {
	case standInSends:
		s.waitMark(markSending)
	case standInChecks:
		s.waitMark(markChecking)
	default:
		s.waitShown(staffTextNumberRuleStart(), 1)
	}
	if p.Settings(t) == s.before {
		t.Fatal("the display did not change the terminal's settings")
	}
	return s
}

// staffTextNumberRuleStart is the start of the line below the options, which
// the screen's width does not break.
func staffTextNumberRuleStart() string { return string([]rune(staffTextNumberRule)[:10]) }

func (s *staffOnPTY) waitMark(name string) {
	s.t.Helper()
	terminaltestutil.WaitFor(s.t, "mark "+name, func() bool { return marked(name) })
}

// waitShown waits until text was written to the terminal at least n times.
func (s *staffOnPTY) waitShown(text string, n int) {
	s.t.Helper()
	terminaltestutil.WaitFor(s.t, "output "+text, func() bool { return strings.Count(s.pty.Output(), text) >= n })
}

func (s *staffOnPTY) signal(sig syscall.Signal) {
	s.t.Helper()
	if err := syscall.Kill(s.shell.Program, sig); err != nil {
		s.t.Fatalf("send %v: %v", sig, err)
	}
}

// typeUntil types keys again and again until done, for keys the display may
// drop because they came too soon after it drew a question.
func (s *staffOnPTY) typeUntil(what, keys string, done func() bool) {
	s.t.Helper()
	var next time.Time
	terminaltestutil.WaitFor(s.t, what, func() bool {
		if done() {
			return true
		}
		if now := time.Now(); now.After(next) {
			s.pty.Type(s.t, keys)
			next = now.Add(blockedAfter)
		}
		return false
	})
}

// answer types option 1, over a number typed before, until the screen shows
// its label, then settles it.
func (s *staffOnPTY) answer() {
	s.t.Helper()
	shown := strings.Count(s.pty.Output(), staffTextSendHint)
	s.typeUntil("the option's label", "\x7f1", func() bool { return strings.Count(s.pty.Output(), staffTextSendHint) > shown })
	s.typeUntil("the answer", "\r", func() bool { return marked(markAnswered) })
}

// waitStopped waits until the process stopped itself, and checks that the
// terminal is as it was before the start.
func (s *staffOnPTY) waitStopped() {
	s.t.Helper()
	want := terminaltestutil.Event{Kind: terminaltestutil.EventStopped, Code: int(syscall.SIGSTOP)}
	if got := s.shell.WaitEvent(s.t); got != want {
		s.t.Fatalf("event %+v, want %+v", got, want)
	}
	s.checkSettings("while suspended")
}

func (s *staffOnPTY) checkSettings(when string) {
	s.t.Helper()
	if got := s.pty.Settings(s.t); got != s.before {
		s.t.Errorf("settings %s = %+v, want those from before the start %+v", when, got, s.before)
	}
}

// waitExit waits for the end and checks its result, the terminal's settings,
// and whether the record is kept.
func (s *staffOnPTY) waitExit(exit StaffExit, record bool) {
	s.t.Helper()
	want := terminaltestutil.Event{Kind: terminaltestutil.EventExited, Code: staffExitShift + int(exit)}
	if got := s.shell.WaitEvent(s.t); got != want {
		s.t.Fatalf("event %+v, want %+v", got, want)
	}
	s.checkSettings("after the end")
	if got := marked(markRecord); got != record {
		s.t.Errorf("the record is kept: %v, want %v", got, record)
	}
}

// waitLastWords waits for the texts after the last return to the original
// screen, where they stay readable, with the list before them.
func (s *staffOnPTY) waitLastWords(texts ...string) {
	s.t.Helper()
	for _, text := range append([]string{staffBeforeCheckName}, texts...) {
		terminaltestutil.WaitFor(s.t, "last words "+text, func() bool {
			out := s.pty.Output()
			i := strings.LastIndex(out, leaveAltScreen)
			return i >= 0 && !strings.Contains(out[i:], enterAltScreen) && strings.Contains(out[i:], text)
		})
	}
}

// TestStaffSignals: each way of stopping a run puts the terminal back, says
// what happened on the original screen, and keeps the record only when it
// could not be released.
func TestStaffSignals(t *testing.T) {
	for _, tc := range []struct {
		name    string
		program string
		stop    func(s *staffOnPTY)
		exit    StaffExit
		record  bool
		words   []string // nothing is shown when empty
	}{
		{
			"Ctrl-C", standInWaits, func(s *staffOnPTY) { s.pty.Type(s.t, "\x03") },
			StaffExitStopped, false,
			[]string{staffTextEndStopped, staffTextRecordDone},
		},
		{
			"Ctrl-backslash", standInWaits, func(s *staffOnPTY) { s.pty.Type(s.t, "\x1c") },
			StaffExitStopped, false,
			[]string{staffTextEndStopped, staffTextRecordDone},
		},
		{
			// SIGTERM, because Ctrl-C itself lets stopped output go on.
			"SIGTERM after Ctrl-S", standInWaits, func(s *staffOnPTY) {
				s.typeUntil("a key shown after Ctrl-S", "\x13\x7f1", func() bool {
					return strings.Contains(s.pty.Output(), staffTextSendHint)
				})
				s.signal(syscall.SIGTERM)
			},
			StaffExitStopped, false,
			[]string{staffTextEndStopped, staffTextRecordDone},
		},
		{
			"Ctrl-C during the cleanup", standInLocked, func(s *staffOnPTY) {
				s.pty.Type(s.t, "\x03")
				s.waitMark(markCleanup)
				s.pty.Type(s.t, "\x03")
			},
			StaffExitStopped, true,
			[]string{staffTextEndStopped, staffTextRecordKept},
		},
		{
			// The shell turned lines on again, and nobody types another.
			"SIGSTOP and fg during the cleanup", standInLocked, func(s *staffOnPTY) {
				s.pty.Type(s.t, "\x03")
				s.waitMark(markCleanup)
				stopByAnother(s)
				s.shell.Foreground(s.t)
				terminaltestutil.WaitFor(s.t, "the line to be read", func() bool { return s.pty.InputWaiting(s.t) == 0 })
				// Nothing shows that the display is reading again. Too short a
				// wait would only miss the state, not fail the test.
				time.Sleep(blockedAfter)
				_ = mark(markFree)
			},
			StaffExitStopped, false,
			[]string{staffTextEndStopped, staffTextRecordDone},
		},
		{
			// The send ends after the process is back in the foreground.
			"SIGSTOP, bg, and fg during a send", standInSends, func(s *staffOnPTY) {
				stopByAnother(s)
				s.shell.Background(s.t)
				s.waitMark(markCut)
				s.shell.Foreground(s.t)
				s.waitMark(markFront)
				_ = mark(markReturn)
			},
			StaffExitStopped, true,
			[]string{staffTextRecordKept},
		},
		{
			// None of the signals after the first shortens the cleanup.
			"repeated SIGHUP", standInLocked, func(s *staffOnPTY) {
				s.signal(syscall.SIGHUP)
				s.signal(syscall.SIGHUP)
				s.waitMark(markCleanup)
				for _, sig := range []syscall.Signal{syscall.SIGHUP, syscall.SIGTERM, syscall.SIGTSTP} {
					s.signal(sig)
				}
				_ = mark(markFree)
			},
			StaffExitStopped, false,
			[]string{staffTextEndStopped, staffTextRecordDone},
		},
		{
			"SIGTERM during a send", standInSends, func(s *staffOnPTY) {
				s.signal(syscall.SIGTERM)
				// The call that is running is not cut off.
				s.waitMark(markCut)
				if marked(markCleanup) {
					s.t.Error("the cleanup began before the running call returned")
				}
				_ = mark(markReturn)
			},
			StaffExitStopped, true,
			[]string{staffTextEndStopped, staffTextRecordKept},
		},
		{
			"SIGTERM while the terminal reads nothing", standInWaits, func(s *staffOnPTY) {
				s.pty.StopOutput(s.t)
				s.t.Cleanup(func() { s.pty.ResumeOutput(s.t) })
				s.waitMark(markBlocked)
				s.signal(syscall.SIGTERM)
			},
			StaffExitStopped, false, nil,
		},
		{
			"a panic", standInPanics, func(s *staffOnPTY) { s.answer() },
			StaffExitFailure, true,
			[]string{staffTextEndFailure, "a concurrent part broke"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := startStaffStandIn(t, tc.program)
			tc.stop(s)
			s.waitExit(tc.exit, tc.record)
			if marked(markSecond) {
				t.Error("the rest of the input was sent")
			}
			if len(tc.words) > 0 {
				s.waitLastWords(tc.words...)
			}
		})
	}
}

// TestStaffSuspend: Ctrl-Z gives the terminal back before the process stops,
// fg shows a new question that takes answers again, and bg changes nothing.
func TestStaffSuspend(t *testing.T) {
	s := startStaffStandIn(t, standInWaits)
	typeCtrlZ(s)

	// Typed for the shell, never an answer to the question shown before.
	s.pty.Type(t, "1\n")
	s.pty.WaitOutput(t, leaveAltScreen+"1\r\n") // echoed again
	before := s.pty.Output()
	s.shell.Background(t)
	s.waitStopped()
	if got := s.pty.Output(); got != before {
		t.Errorf("wrote %q in the background", got[len(before):])
	}

	s.shell.Foreground(t)
	s.waitShown(enterAltScreen, 2)
	s.waitShown(staffTextNumberRuleStart(), strings.Count(before, staffTextNumberRuleStart())+1)
	if n := s.pty.InputWaiting(t); n != 0 || marked(markAnswered) {
		t.Errorf("input typed while suspended: %d bytes waiting, answered %v", n, marked(markAnswered))
	}
	s.answer()
	s.pty.Type(t, "\x03")
	s.waitExit(StaffExitStopped, false)
	s.waitLastWords(staffTextRecordDone)
}

// TestStaffSuspendedEnd: a signal that ends the run while it is suspended is
// handled on resuming, before the process stops again, and writes nothing to a
// terminal another process group has.
func TestStaffSuspendedEnd(t *testing.T) {
	for _, tc := range []struct {
		name  string
		sig   syscall.Signal
		stop  func(s *staffOnPTY) (output string) // returns what was written before the shell had the terminal
		again func(s *staffOnPTY)
		words bool
	}{
		{"SIGTERM and fg", syscall.SIGTERM, typeCtrlZ, func(s *staffOnPTY) { s.shell.Foreground(s.t) }, true},
		{"SIGHUP and bg", syscall.SIGHUP, typeCtrlZ, func(s *staffOnPTY) { s.shell.Background(s.t) }, false},
		{"SIGSTOP, bg, SIGTERM, and bg", syscall.SIGTERM, stopThenBackground, func(s *staffOnPTY) { s.shell.Background(s.t) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := startStaffStandIn(t, standInWaits)
			before := tc.stop(s)
			s.signal(tc.sig)
			tc.again(s)
			s.waitExit(StaffExitStopped, false)
			if tc.words {
				s.waitLastWords(staffTextRecordDone)
			} else if got := s.pty.Output(); got != before {
				t.Errorf("wrote %q in the background", got[len(before):])
			}
		})
	}
}

// typeCtrlZ suspends the process and checks that the original screen is back.
func typeCtrlZ(s *staffOnPTY) string {
	s.t.Helper()
	s.pty.Type(s.t, "\x1a")
	s.waitStopped()
	terminaltestutil.WaitFor(s.t, "the original screen", func() bool {
		return strings.HasSuffix(s.pty.Output(), leaveAltScreen)
	})
	return s.pty.Output()
}

// stopByAnother stops the process with no chance to put the terminal back, and
// returns what was written before. The test's shell puts the settings back
// then, as a real shell does, and reads a line.
func stopByAnother(s *staffOnPTY) string {
	s.t.Helper()
	s.signal(syscall.SIGSTOP)
	stopped := terminaltestutil.Event{Kind: terminaltestutil.EventStopped, Code: int(syscall.SIGSTOP)}
	if got := s.shell.WaitEvent(s.t); got != stopped {
		s.t.Fatalf("event %+v, want %+v", got, stopped)
	}
	s.pty.SetSettings(s.t, s.before)
	// Its echo comes after all the display wrote. It also clears a flag macOS
	// adds to the settings when lines are turned on.
	const typed = "for the shell"
	s.pty.Type(s.t, typed+"\n")
	s.pty.WaitOutput(s.t, typed+"\r\n")
	return s.pty.Output()
}

// stopThenBackground does so and resumes the process in the background, where it
// must leave the terminal alone and stop itself.
func stopThenBackground(s *staffOnPTY) string {
	s.t.Helper()
	before := stopByAnother(s)
	s.shell.Background(s.t)
	s.waitStopped()
	return before
}

// TestStaffBackgroundRead: a terminal read in the background fails and does
// not stop the process, which could handle no ending signal then.
func TestStaffBackgroundRead(t *testing.T) {
	t.Setenv(staffMarksVariable, t.TempDir())
	p := terminaltestutil.OpenPTY(t)
	shell := p.StartShell(t, standInReads)
	terminaltestutil.WaitFor(t, "the reading", func() bool { return marked(markReading) })
	if err := syscall.Kill(shell.Program, syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	shell.WaitEvent(t)
	p.Type(t, "1")
	p.WaitInput(t)
	shell.Background(t)
	want := terminaltestutil.Event{Kind: terminaltestutil.EventExited, Code: staffExitShift}
	if got := shell.WaitEvent(t); got != want {
		t.Errorf("event %+v, want %+v", got, want)
	}
}

// TestStaffStoppedByAnother: a process stopped by SIGSTOP in the foreground
// sets the terminal up again on fg and shows its question anew.
func TestStaffStoppedByAnother(t *testing.T) {
	s := startStaffStandIn(t, standInWaits)
	inKeyMode := s.pty.Settings(t)
	stopByAnother(s)
	s.shell.Foreground(t)
	s.waitShown(enterAltScreen, 2)
	if got := s.pty.Settings(t); got != inKeyMode {
		t.Errorf("settings after fg = %+v, want %+v", got, inKeyMode)
	}
	s.pty.Type(t, "\x03")
	s.waitExit(StaffExitStopped, false)
	s.waitLastWords(staffTextRecordDone)
}

// TestStaffStoppedBeforeSend: no send begins from checks that ended before the
// process was continued, also when it was stopped while the send was waiting to
// begin. The next round goes on.
func TestStaffStoppedBeforeSend(t *testing.T) {
	letCheckEnd := func(t *testing.T) {
		t.Helper()
		if err := mark(markReturn); err != nil {
			t.Fatal(err)
		}
	}
	for name, stop := range map[string]func(t *testing.T, s *staffOnPTY){
		"during the checks": func(t *testing.T, s *staffOnPTY) {
			t.Helper()
			stopByAnother(s)
			letCheckEnd(t)
		},
		"after the checks": func(t *testing.T, s *staffOnPTY) {
			t.Helper()
			letCheckEnd(t)
			s.waitMark(markChecked)
			stopByAnother(s)
			time.Sleep(2 * checksSettle) // the wait is long over when the process goes on
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := startStaffStandIn(t, standInChecks)
			stop(t, s)
			s.shell.Foreground(t)
			s.waitShown(staffTextNumberRuleStart(), 1)
			if marked(markSending) {
				t.Error("a send began from checks made before the stop")
			}
			s.pty.Type(t, "\x03")
			s.waitExit(StaffExitStopped, false)
		})
	}
}

// TestStaffSuspendedSend: Ctrl-Z during a send waits for the running call,
// and after fg the rest of the input is not sent and the run stops.
func TestStaffSuspendedSend(t *testing.T) {
	s := startStaffStandIn(t, standInSends)
	s.pty.Type(t, "\x1a")
	s.waitMark(markCut)
	if s.pty.Settings(t) == s.before {
		t.Error("the terminal was put back before the running call returned")
	}
	if err := mark(markReturn); err != nil {
		t.Fatal(err)
	}
	s.waitStopped()
	if marked(markCleanup) {
		t.Error("the cleanup began before the suspension")
	}
	s.shell.Foreground(t)
	s.waitExit(StaffExitStopped, true)
	if marked(markSecond) {
		t.Error("the rest of the input was sent")
	}
	s.waitLastWords(staffTextRecordKept)
}
