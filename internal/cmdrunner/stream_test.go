//go:build test

package cmdrunner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// startSh starts script under sh with opts and closes the stream at the end
// of the test, whatever the test did with it.
func startSh(ctx context.Context, t *testing.T, opts Options, script string) Stream {
	t.Helper()
	args := sh(script)
	s, err := Start(ctx, opts, args[0], args[1:]...)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = s.Kill() })
	return s
}

// within runs fn and fails the test unless it returns within groupStopBound.
func within(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(groupStopBound):
		t.Fatalf("%s did not return within %v", what, groupStopBound)
	}
}

// readLine reads from s up to and including the first LF.
func readLine(s Stream) (string, error) {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := s.Read(b)
		if n == 1 {
			line = append(line, b[0])
			if b[0] == '\n' {
				return string(line), nil
			}
		}
		if err != nil {
			return string(line), err
		}
	}
}

func TestStreamRequestsAndClose(t *testing.T) {
	s := startSh(t.Context(), t, Options{}, "cat")
	for _, req := range []string{"one\n", "two\n"} {
		if _, err := s.Write([]byte(req)); err != nil {
			t.Fatalf("Write: %v", err)
		}
		if got, err := readLine(s); err != nil || got != req {
			t.Fatalf("Read = %q, %v; want %q", got, err, req)
		}
	}
	if err := s.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
}

// TestStreamStandardError checks that standard error is read while the
// child runs, so a child that writes past MaxOutput before it answers does
// not block, and that only the prefix of MaxOutput bytes is kept.
func TestStreamStandardError(t *testing.T) {
	t.Run("past the cap before the answer", func(t *testing.T) {
		s := startSh(t.Context(), t, Options{MaxOutput: 1024}, "head -c 1048576 /dev/zero >&2; cat")
		within(t, "the request", func() {
			if _, err := s.Write([]byte("x\n")); err != nil {
				t.Errorf("Write: %v", err)
				return
			}
			if got, err := readLine(s); err != nil || got != "x\n" {
				t.Errorf("Read = %q, %v; want %q", got, err, "x\n")
			}
		})
		if err := s.Close(); err != nil {
			t.Errorf("Close = %v, want nil: standard error past the cap is not a failure", err)
		}
	})
	t.Run("prefix kept for a nonzero exit", func(t *testing.T) {
		s := startSh(t.Context(), t, Options{MaxOutput: 4}, "printf abcdef >&2; head -c 100000 /dev/zero >&2; exit 3")
		var err error
		within(t, "Close", func() { err = s.Close() })
		exitErr, ok := errors.AsType[*ExitError](err)
		if !ok {
			t.Fatalf("Close = %v, want *ExitError", err)
		}
		if exitErr.Code != 3 || string(exitErr.Stderr) != "abcd" {
			t.Errorf("ExitError = code %d, stderr %q; want 3, %q", exitErr.Code, exitErr.Stderr, "abcd")
		}
	})
}

// TestStreamContextStops checks that a done context sends SIGTERM to the
// whole group, so a group that exits on it ends well within the grace, and
// that later Reads and Writes and Close report the context's error. The
// grandchild records SIGTERM, and the child exits only once that record
// exists, so a signal to the child alone leaves the run to the SIGKILL
// after the grace.
func TestStreamContextStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	leader, grand := filepath.Join(dir, "leader"), filepath.Join(dir, "grand")
	const grace = 5 * time.Second
	opts := Options{
		ProcessGroup: true, GroupStopGrace: grace, WaitDelay: time.Second,
		Env: append(os.Environ(), "LEADER="+leader, "GRAND="+grand),
	}
	s := startSh(ctx, t, opts, groupScript(termRecord, "cat"))
	leaderPID := waitForPID(t, leader, make(chan groupRun))
	t.Cleanup(func() { killIfAlive(leaderPID, -leaderPID) })
	grandPID := waitForPID(t, grand, make(chan groupRun))
	t.Cleanup(func() { killIfAlive(grandPID, grandPID) })

	cancelled := time.Now()
	cancel()
	within(t, "Close", func() {
		if err := s.Close(); !errors.Is(err, context.Canceled) {
			t.Errorf("Close = %v, want context.Canceled", err)
		}
	})
	if elapsed := time.Since(cancelled); elapsed >= grace/2 {
		t.Errorf("Close returned %v after cancellation, want SIGTERM to the group to end it well within the %v grace", elapsed, grace)
	}
	if _, err := s.Write([]byte("x\n")); !errors.Is(err, context.Canceled) {
		t.Errorf("Write after cancel = %v, want context.Canceled", err)
	}
	if _, err := s.Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
		t.Errorf("Read after cancel = %v, want context.Canceled", err)
	}
	assertGone(t, leaderPID, "child")
	assertGone(t, grandPID, "grandchild")
}

// TestStreamContextReturnsBlockedRead checks that a done context returns a
// Read blocked on standard output although a descendant that left the
// group keeps the output open, so only closing the pipe ends the Read. It
// does so while the child runs and after the child has exited.
func TestStreamContextReturnsBlockedRead(t *testing.T) {
	for _, c := range []struct {
		name string
		// last is the script's last command, after it starts the
		// descendant.
		last string
		// stopped is whether the cancel stops the child, so Close
		// reports the context's error.
		stopped bool
	}{
		// The child does not exit when its input closes, so only the
		// kill ends it.
		{"child running", "exec sleep 60", true},
		// The child exits at once; only the descendant holds the output.
		{"child exited", "exit 0", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			escaped := filepath.Join(t.TempDir(), "escaped")
			opts := Options{WaitDelay: 200 * time.Millisecond, Env: append(os.Environ(), "ESCAPED="+escaped)}
			// set -m starts the background job in a process group of its
			// own.
			s := startSh(ctx, t, opts, `set -m; sleep 60 & echo $! > "$ESCAPED.tmp" && mv "$ESCAPED.tmp" "$ESCAPED"; `+c.last)
			pid := waitForPID(t, escaped, make(chan groupRun))
			t.Cleanup(func() { killIfAlive(pid, pid) })

			readErr := make(chan error, 1)
			go func() {
				_, err := s.Read(make([]byte, 1))
				readErr <- err
			}()
			// Give the Read time to block (and the exiting child time to
			// exit) before the cancel; a Read that starts after it meets
			// the closed pipe and passes the same check.
			time.Sleep(100 * time.Millisecond)
			cancel()
			select {
			case err := <-readErr:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("blocked Read = %v, want context.Canceled", err)
				}
			case <-time.After(groupStopBound):
				t.Fatal("a blocked Read did not return after the context was cancelled")
			}
			within(t, "Close", func() {
				if err := s.Close(); c.stopped && !errors.Is(err, context.Canceled) {
					t.Errorf("Close = %v, want context.Canceled", err)
				}
			})
		})
	}
}

// TestStreamContextKillsAfterGrace checks that a group ignoring SIGTERM is
// sent SIGKILL once GroupStopGrace has passed after the context is done.
func TestStreamContextKillsAfterGrace(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dir := t.TempDir()
	leader, grand := filepath.Join(dir, "leader"), filepath.Join(dir, "grand")
	const grace = 200 * time.Millisecond
	opts := Options{
		ProcessGroup: true, GroupStopGrace: grace, WaitDelay: time.Second,
		Env: append(os.Environ(), "LEADER="+leader, "GRAND="+grand),
	}
	s := startSh(ctx, t, opts, groupScript(termIgnore, "wait"))
	leaderPID := waitForPID(t, leader, make(chan groupRun))
	t.Cleanup(func() { killIfAlive(leaderPID, -leaderPID) })
	grandPID := waitForPID(t, grand, make(chan groupRun))
	t.Cleanup(func() { killIfAlive(grandPID, grandPID) })
	cancelled := time.Now()
	cancel()
	within(t, "Close", func() {
		if err := s.Close(); !errors.Is(err, context.Canceled) {
			t.Errorf("Close = %v, want context.Canceled", err)
		}
	})
	if elapsed := time.Since(cancelled); elapsed < grace {
		t.Errorf("Close returned %v after cancellation, want SIGKILL only after the %v grace", elapsed, grace)
	}
	assertGone(t, leaderPID, "child")
	assertGone(t, grandPID, "grandchild")
}

// TestStreamGroupKilledAfterChildExits checks that Close kills the group
// once the child has exited, so a grandchild that keeps standard output
// open neither holds Close until WaitDelay nor outlives it.
func TestStreamGroupKilledAfterChildExits(t *testing.T) {
	dir := t.TempDir()
	leader, grand := filepath.Join(dir, "leader"), filepath.Join(dir, "grand")
	opts := Options{
		ProcessGroup: true, WaitDelay: 5 * time.Second,
		Env: append(os.Environ(), "LEADER="+leader, "GRAND="+grand),
	}
	s := startSh(t.Context(), t, opts, groupScript(termDefault, `while [ ! -f "$GRAND" ]; do sleep 0.05; done; cat >/dev/null`))
	leaderPID := waitForPID(t, leader, make(chan groupRun))
	t.Cleanup(func() { killIfAlive(leaderPID, -leaderPID) })
	grandPID := waitForPID(t, grand, make(chan groupRun))
	t.Cleanup(func() { killIfAlive(grandPID, grandPID) })
	start := time.Now()
	within(t, "Close", func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close = %v, want nil", err)
		}
	})
	if elapsed := time.Since(start); elapsed >= opts.WaitDelay {
		t.Errorf("Close took %v, want the group kill to end it before WaitDelay", elapsed)
	}
	assertGone(t, grandPID, "grandchild")
}

func TestStreamNotStartedWhenDone(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "started")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	args := sh(`touch "$MARK"`)
	s, err := Start(ctx, Options{Env: append(os.Environ(), "MARK="+marker)}, args[0], args[1:]...)
	if !errors.Is(err, context.Canceled) || s != nil {
		t.Errorf("Start = %v, %v; want nil, context.Canceled", s, err)
	}
	time.Sleep(100 * time.Millisecond)
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Error("the command ran although the context was already done")
	}
}

// TestStreamKill checks that Kill stops a child that does not exit when its
// standard input closes, which Close alone would wait for, in a group whose
// processes ignore SIGTERM.
func TestStreamKill(t *testing.T) {
	dir := t.TempDir()
	leader, grand := filepath.Join(dir, "leader"), filepath.Join(dir, "grand")
	opts := Options{
		ProcessGroup: true, WaitDelay: time.Second,
		Env: append(os.Environ(), "LEADER="+leader, "GRAND="+grand),
	}
	s := startSh(t.Context(), t, opts, groupScript(termIgnore, "sleep 60"))
	leaderPID := waitForPID(t, leader, make(chan groupRun))
	t.Cleanup(func() { killIfAlive(leaderPID, -leaderPID) })
	grandPID := waitForPID(t, grand, make(chan groupRun))
	t.Cleanup(func() { killIfAlive(grandPID, grandPID) })
	within(t, "Kill", func() {
		if err := s.Kill(); err != nil {
			t.Errorf("Kill = %v, want nil", err)
		}
	})
	assertGone(t, leaderPID, "child")
	assertGone(t, grandPID, "grandchild")
}

// TestStreamWaitDelayBoundsEscapedDescendant checks that a descendant that
// left the group and holds standard output open holds neither Close nor Kill
// past WaitDelay, and that each then reports exec.ErrWaitDelay.
func TestStreamWaitDelayBoundsEscapedDescendant(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, stop := range []struct {
		name string
		call func(Stream) error
	}{{"Close", Stream.Close}, {"Kill", Stream.Kill}} {
		t.Run(stop.name, func(t *testing.T) {
			pidPath := filepath.Join(t.TempDir(), "descendant")
			s, err := Start(t.Context(), Options{ProcessGroup: true, WaitDelay: 200 * time.Millisecond},
				executable, "-test.run=^TestEscapedDescendantHelperProcess$", "--", pidPath)
			if err != nil {
				t.Fatal(err)
			}
			// Wait for the descendant first, so Kill does not stop the
			// helper before it starts one.
			pid := waitForPID(t, pidPath, make(chan groupRun))
			t.Cleanup(func() { killIfAlive(pid, pid) })
			var stopErr error
			within(t, stop.name, func() { stopErr = stop.call(s) })
			if !errors.Is(stopErr, exec.ErrWaitDelay) {
				t.Errorf("%s = %v, want exec.ErrWaitDelay", stop.name, stopErr)
			}
		})
	}
}

func TestStreamExitError(t *testing.T) {
	s := startSh(t.Context(), t, Options{}, "printf boom >&2; exit 3")
	err := s.Close()
	exitErr, ok := errors.AsType[*ExitError](err)
	if !ok {
		t.Fatalf("Close = %v, want *ExitError", err)
	}
	if exitErr.Code != 3 || !bytes.Equal(exitErr.Stderr, []byte("boom")) {
		t.Errorf("ExitError = code %d, stderr %q; want 3, %q", exitErr.Code, exitErr.Stderr, "boom")
	}
}

// TestStreamCloseDiscardsOutput checks that Close reads away standard output
// no one read: the child writes more than a pipe holds and exits only after
// its input closes.
func TestStreamCloseDiscardsOutput(t *testing.T) {
	s := startSh(t.Context(), t, Options{}, "head -c 1048576 /dev/zero; cat >/dev/null")
	within(t, "Close", func() {
		if err := s.Close(); err != nil {
			t.Errorf("Close = %v, want nil", err)
		}
	})
	if _, err := s.Read(make([]byte, 1)); err == nil || errors.Is(err, io.EOF) {
		t.Errorf("Read after Close = %v, want the error of a closed pipe", err)
	}
}
