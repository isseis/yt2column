//go:build test

// Package cmdrunnertestutil provides a test double for cmdrunner.InputRunner.
package cmdrunnertestutil

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// TB is the part of testing.TB the fake needs; *testing.T satisfies it.
type TB interface {
	Helper()
	Cleanup(func())
	Fatalf(format string, args ...any)
}

// Step scripts one expected command and its result. Effect, when set, runs
// before the result is returned and stands for a side effect of the real
// command (for example `make fmt` rewriting a file); a non-nil error from it
// becomes the command's error.
type Step struct {
	Name   string
	Args   []string
	Out    string
	Err    error
	Effect func() error
}

// Fake replays a fixed command sequence and fails the test on the first
// mismatch or extra call, so a test cannot pass by skipping a step.
type Fake struct {
	t     TB
	steps []Step
	index int

	// Stdin records the standard input of each call, in order; a call made
	// through Run records nil.
	Stdin [][]byte
}

var _ cmdrunner.InputRunner = (*Fake)(nil)

// New returns a Fake that expects exactly steps, in order. Done also runs when
// the test ends, so a forgotten call cannot hide a command that never ran.
func New(t TB, steps ...Step) *Fake {
	f := &Fake{t: t, steps: steps}
	t.Cleanup(f.Done)
	return f
}

// Run implements cmdrunner.Runner.
func (f *Fake) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	f.t.Helper()
	return f.RunInput(ctx, nil, name, args...)
}

// RunInput implements cmdrunner.InputRunner.
func (f *Fake) RunInput(_ context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	f.t.Helper()
	if f.index >= len(f.steps) {
		f.t.Fatalf("command %d: unexpected call %s %q", f.index+1, name, args)
	}
	step := f.steps[f.index]
	f.index++
	if step.Name != name || !slices.Equal(step.Args, args) {
		f.t.Fatalf("command %d: got %s %q, want %s %q", f.index, name, args, step.Name, step.Args)
	}
	f.Stdin = append(f.Stdin, slices.Clone(stdin))
	if step.Effect != nil {
		if err := step.Effect(); err != nil {
			return nil, err
		}
	}
	if step.Err != nil {
		return nil, step.Err
	}
	return []byte(step.Out), nil
}

// Done fails the test when fewer commands ran than were scripted.
func (f *Fake) Done() {
	f.t.Helper()
	if f.index != len(f.steps) {
		f.t.Fatalf("ran %d of %d scripted commands", f.index, len(f.steps))
	}
}

// Deadline wraps a runner the way the real runner treats a done context, which
// Fake does not look at.
//
// Contract: a call made with a done context never reaches the wrapped runner
// and returns an error wrapping ctx.Err(), as the real runner starts no
// command then; a call with a live context goes to the wrapped runner as it
// is. A call whose 1-based number is in the waitAt list stands for a command
// that hangs: it goes to the wrapped runner (so a Fake still checks its name
// and arguments), then blocks until the context is done and returns an error
// wrapping ctx.Err() joined with a *cmdrunner.ExitError of code -1, as the
// real runner returns for a command its context killed, discarding the
// wrapped runner's result. Calls are
// counted across Run and RunInput, a refused call included.
type Deadline struct {
	inner  cmdrunner.InputRunner
	waitAt map[int]struct{}

	mu    sync.Mutex
	calls int
}

var _ cmdrunner.InputRunner = (*Deadline)(nil)

// NewDeadline wraps inner; waitAt lists the calls that hang until the
// context is done.
func NewDeadline(inner cmdrunner.InputRunner, waitAt ...int) *Deadline {
	d := &Deadline{inner: inner, waitAt: make(map[int]struct{}, len(waitAt))}
	for _, n := range waitAt {
		d.waitAt[n] = struct{}{}
	}
	return d
}

// Run implements cmdrunner.Runner.
func (d *Deadline) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return d.RunInput(ctx, nil, name, args...)
}

// RunInput implements cmdrunner.InputRunner.
func (d *Deadline) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	d.mu.Lock()
	d.calls++
	_, hang := d.waitAt[d.calls]
	d.mu.Unlock()
	cmdline := name + " " + strings.Join(args, " ")
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", cmdline, err)
	}
	if !hang {
		if stdin == nil {
			return d.inner.Run(ctx, name, args...)
		}
		return d.inner.RunInput(ctx, stdin, name, args...)
	}
	if stdin == nil {
		_, _ = d.inner.Run(ctx, name, args...)
	} else {
		_, _ = d.inner.RunInput(ctx, stdin, name, args...)
	}
	<-ctx.Done()
	// The real runner kills the command and joins the context error with
	// the exit error of the killed command.
	return nil, errors.Join(ctx.Err(), &cmdrunner.ExitError{Code: -1})
}
