package cmdrunner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Stream is a child process whose standard input and output stay open
// across requests. Its standard error is read while it runs, so a child
// that writes warnings never blocks; the first Options.MaxOutput bytes are
// kept for the error a nonzero exit returns, and the rest is discarded
// without an error.
type Stream interface {
	// Write sends bytes to the child's standard input. It returns an error
	// once the context given to Start is done.
	Write(p []byte) (int, error)
	// Read reads the child's standard output. It returns an error once
	// the context given to Start is done.
	Read(p []byte) (int, error)
	// Close closes the standard input, discards what is left of the
	// standard output, and waits for the child. A nonzero exit is an
	// *ExitError.
	Close() error
	// Kill stops the child (its process group when Options.ProcessGroup
	// is set) and waits for it.
	Kill() error
}

// Start starts name with args under opts and returns it with its standard
// input and output open. When ctx is done the child (its process group
// when opts.ProcessGroup is set) is stopped, a blocked Read or Write
// returns, and the wait for the pipes is bounded by opts.WaitDelay.
//
// Contract: after Close or Kill returns, the child has exited and has been
// reaped, every pipe this function opened is closed, and no goroutine it
// started is left running; with opts.ProcessGroup the group has been sent
// SIGKILL after the child exited, as Run does. A context already done
// starts nothing. Options.StderrIsFailure does not apply. Close or Kill must
// be called once; a second call returns the first one's result.
func Start(ctx context.Context, opts Options, name string, args ...string) (Stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cmd := exec.Command(name, args...) //nolint:gosec // the callers' commands are fixed tools and no argument passes through a shell
	cmd.Dir = opts.Dir
	cmd.Env = opts.Env
	if opts.ProcessGroup {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	pipes, err := openStreamPipes()
	if err != nil {
		return nil, err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = pipes.inR, pipes.outW, pipes.errW
	startErr := cmd.Start()
	// The child holds its own copies of its ends; closing ours lets each
	// side see end of file once every process holding the other end is gone.
	_ = pipes.inR.Close()
	_ = pipes.outW.Close()
	_ = pipes.errW.Close()
	if startErr != nil {
		_ = pipes.inW.Close()
		_ = pipes.outR.Close()
		_ = pipes.errR.Close()
		return nil, startErr
	}
	s := &osStream{
		ctx:      ctx,
		opts:     opts,
		cmd:      cmd,
		in:       pipes.inW,
		out:      pipes.outR,
		errR:     pipes.errR,
		stderr:   &keptPrefix{max: opts.MaxOutput},
		exited:   make(chan struct{}),
		finished: make(chan struct{}),
		stderrIn: make(chan struct{}),
		watching: make(chan struct{}),
		cmdline:  name + " " + strings.Join(args, " "),
	}
	go func() {
		_, _ = io.Copy(s.stderr, s.errR)
		close(s.stderrIn)
	}()
	go func() {
		s.waitErr = cmd.Wait()
		close(s.exited)
	}()
	go s.watch()
	return s, nil
}

// streamPipes are the three pipes of a Stream: the child's ends (inR, outW,
// errW) and the parent's (inW, outR, errR).
type streamPipes struct {
	inR, inW, outR, outW, errR, errW *os.File
}

func openStreamPipes() (streamPipes, error) {
	var p streamPipes
	var files []*os.File
	for _, pair := range []struct{ r, w **os.File }{{&p.inR, &p.inW}, {&p.outR, &p.outW}, {&p.errR, &p.errW}} {
		r, w, err := os.Pipe()
		if err != nil {
			for _, f := range files {
				_ = f.Close()
			}
			return streamPipes{}, err
		}
		*pair.r, *pair.w = r, w
		files = append(files, r, w)
	}
	return p, nil
}

type osStream struct {
	ctx     context.Context
	opts    Options
	cmd     *exec.Cmd
	cmdline string

	in     *os.File
	out    *os.File
	errR   *os.File
	stderr *keptPrefix

	// exited is closed once cmd.Wait has returned waitErr; finished once
	// Close or Kill has seen the child exit, so watch stops watching ctx;
	// stderrIn once standard error has been read to its end; watching once
	// watch has returned.
	exited   chan struct{}
	waitErr  error
	finished chan struct{}
	stderrIn chan struct{}
	watching chan struct{}

	// stoppedByCtx records that watch stopped the child because ctx was
	// done; it is written before watching is closed.
	stoppedByCtx bool
	killed       bool

	closeIn  sync.Once
	closeOut sync.Once
	finish   sync.Once
	result   error
}

// watch stops the child when ctx is done before the child exits: SIGTERM to
// the group, then SIGKILL once GroupStopGrace has passed without the child
// exiting (only the direct child, at once, without ProcessGroup). It also
// closes the parent's ends of standard input and output, so a Read or Write
// blocked on them returns. After the child has exited, it still closes
// them when ctx is done before Close or Kill, since a descendant can hold
// standard output open.
func (s *osStream) watch() {
	defer close(s.watching)
	select {
	case <-s.exited:
		select {
		case <-s.ctx.Done():
			s.closeInput()
			s.closeOutput()
		case <-s.finished:
		}
		return
	case <-s.ctx.Done():
	}
	s.stoppedByCtx = true
	s.closeInput()
	s.closeOutput()
	if !s.opts.ProcessGroup {
		_ = s.cmd.Process.Kill()
		<-s.exited
		return
	}
	signalGroup(s.cmd.Process, syscall.SIGTERM)
	timer := time.NewTimer(s.opts.GroupStopGrace)
	defer timer.Stop()
	select {
	case <-s.exited:
		return
	case <-timer.C:
	}
	signalGroup(s.cmd.Process, syscall.SIGKILL)
	<-s.exited
}

func (s *osStream) closeInput()  { s.closeIn.Do(func() { _ = s.in.Close() }) }
func (s *osStream) closeOutput() { s.closeOut.Do(func() { _ = s.out.Close() }) }

// Write implements Stream.
//
// The check before the write covers the moment between the context's end
// and watch closing the pipe; after that the closed pipe fails the write.
func (s *osStream) Write(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := s.in.Write(p)
	if ctxErr := s.ctx.Err(); err != nil && ctxErr != nil {
		return n, ctxErr
	}
	return n, err
}

// Read implements Stream.
//
// The check before the read covers the moment between the context's end
// and watch closing the pipe; after that the closed pipe fails the read.
func (s *osStream) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := s.out.Read(p)
	if ctxErr := s.ctx.Err(); err != nil && ctxErr != nil {
		return n, ctxErr
	}
	return n, err
}

// Close implements Stream.
func (s *osStream) Close() error {
	s.finish.Do(func() {
		s.closeInput()
		s.result = s.wait()
	})
	return s.result
}

// Kill implements Stream. It sends SIGKILL to the child; with
// ProcessGroup, wait sends it to the group once the child has exited. It
// returns an error only when the wait for the pipes ran past WaitDelay; the
// child's own exit status, which the kill decides, is not reported.
func (s *osStream) Kill() error {
	s.finish.Do(func() {
		s.killed = true
		s.closeInput()
		_ = s.cmd.Process.Kill()
		s.result = s.wait()
	})
	return s.result
}

// wait discards what is left of standard output, waits for the child to
// exit and for watch to return, kills the group (with ProcessGroup), and
// waits at most WaitDelay for the output pipes to reach end of file before
// closing them, then returns the result of the run.
func (s *osStream) wait() error {
	drained := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, s.out)
		close(drained)
	}()
	<-s.exited
	close(s.finished)
	<-s.watching
	if s.opts.ProcessGroup {
		signalGroup(s.cmd.Process, syscall.SIGKILL)
	}
	both := make(chan struct{})
	go func() {
		<-drained
		<-s.stderrIn
		close(both)
	}()
	pipesClosed := waitClosed(both, s.opts.WaitDelay)
	// Closing the read ends ends any copy still blocked on a pipe held by a
	// process that escaped the group; wait for both copies so neither writes
	// after this returns.
	s.closeOutput()
	_ = s.errR.Close()
	<-both
	switch {
	case s.killed:
		if !pipesClosed {
			return exec.ErrWaitDelay
		}
		return nil
	case s.stoppedByCtx:
		return s.typed(s.ctx.Err())
	case s.waitErr != nil:
		return s.typed(nil)
	case !pipesClosed:
		return exec.ErrWaitDelay
	}
	return nil
}

// typed returns the child's failure: an *ExitError when it exited
// unsuccessfully, joined with ctxErr when that is not nil, as Run does.
func (s *osStream) typed(ctxErr error) error {
	exitErr, ok := errors.AsType[*exec.ExitError](s.waitErr)
	if !ok {
		if s.waitErr == nil {
			return ctxErr
		}
		return errors.Join(ctxErr, fmt.Errorf("%s: %w", s.cmdline, s.waitErr))
	}
	typed := &ExitError{
		Code:    exitErr.ExitCode(),
		Stderr:  s.stderr.bytes(),
		cmdline: s.cmdline,
		cause:   s.waitErr,
	}
	if ctxErr != nil {
		return errors.Join(ctxErr, typed)
	}
	return typed
}

// keptPrefix keeps the first max bytes written to it (every byte when max
// is not positive) and accepts and discards the rest without an error, so
// a child writing more never blocks and never fails for it.
type keptPrefix struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (k *keptPrefix) Write(p []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	keep := p
	if k.max > 0 {
		keep = p[:min(len(p), max(k.max-len(k.buf), 0))]
	}
	k.buf = append(k.buf, keep...)
	return len(p), nil
}

func (k *keptPrefix) bytes() []byte {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]byte(nil), k.buf...)
}
