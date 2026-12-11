//go:build test

// Package cmdrunnertestutil provides a test double for cmdrunner.InputRunner.
package cmdrunnertestutil

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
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

// Route scripts the answer to one command, chosen by its Step's name and
// arguments instead of call order. A Route is answered at most once.
// Step.Effect is not supported; NewConcurrentFake reports a Route that sets it,
// and two Routes with the same name and arguments.
type Route struct {
	Step

	// Optional marks a call that may not happen, such as a read cancelled
	// before it starts. A Route that is not Optional must be called once.
	Optional bool

	// Release, when not nil, holds the answer until it is closed. While held,
	// a done ctx ends the call with ctx's error unless IgnoreContext is set.
	Release       <-chan struct{}
	IgnoreContext bool
}

// ErrorTB is the part of testing.TB that ConcurrentFake needs. It reports
// failures with Errorf, which is safe from any goroutine, never with Fatalf.
type ErrorTB interface {
	Helper()
	Cleanup(func())
	Errorf(format string, args ...any)
}

// ErrUnexpectedCall is returned for a call that matches no unused Route; the
// failure itself is reported to the test with Errorf.
var ErrUnexpectedCall = errors.New("cmdrunnertestutil: unexpected call")

type routeState struct {
	route  Route
	called bool
}

// ConcurrentFake is a cmdrunner.InputRunner that is safe for concurrent calls.
// It chooses each answer by the command's name and arguments, so the test does
// not depend on the order in which concurrent calls start.
type ConcurrentFake struct {
	t ErrorTB

	// mu guards every field below. It is never held while a call waits for
	// Release or for its context, so a waiting call stays visible to
	// testing/synctest as blocked.
	mu          sync.Mutex
	order       []string
	routes      map[string]*routeState
	calls       [][]string
	inFlight    int
	maxInFlight int
}

var _ cmdrunner.InputRunner = (*ConcurrentFake)(nil)

// routeKey identifies a command by its name and arguments. NUL cannot occur in
// a command line argument, and the argument count keeps no arguments apart from
// one empty argument, so distinct commands never share a key.
func routeKey(name string, args []string) string {
	return name + "\x00" + strconv.Itoa(len(args)) + "\x00" + strings.Join(args, "\x00")
}

// NewConcurrentFake returns a ConcurrentFake that answers routes. Done also
// runs when the test ends.
func NewConcurrentFake(t ErrorTB, routes ...Route) *ConcurrentFake {
	t.Helper()
	f := &ConcurrentFake{t: t, routes: make(map[string]*routeState, len(routes))}
	for _, r := range routes {
		key := routeKey(r.Name, r.Args)
		switch {
		case r.Effect != nil:
			t.Errorf("route %s %q sets Effect, which ConcurrentFake does not support", r.Name, r.Args)
		case f.routes[key] != nil:
			t.Errorf("two routes for %s %q", r.Name, r.Args)
		default:
			f.routes[key] = &routeState{route: r}
			f.order = append(f.order, key)
		}
	}
	t.Cleanup(f.Done)
	return f
}

// Run implements cmdrunner.Runner.
func (f *ConcurrentFake) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	f.t.Helper()
	return f.RunInput(ctx, nil, name, args...)
}

// RunInput implements cmdrunner.InputRunner. Standard input is not recorded.
func (f *ConcurrentFake) RunInput(ctx context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	f.t.Helper()
	// A done context starts no process, as the real runner does, so the call
	// is neither matched nor counted.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := routeKey(name, args)
	f.mu.Lock()
	state := f.routes[key]
	switch {
	case state == nil:
		f.mu.Unlock()
		f.t.Errorf("unexpected call %s %q", name, args)
		return nil, ErrUnexpectedCall
	case state.called:
		f.mu.Unlock()
		f.t.Errorf("second call of %s %q", name, args)
		return nil, ErrUnexpectedCall
	}
	state.called = true
	f.calls = append(f.calls, append([]string{name}, args...))
	f.inFlight++
	f.maxInFlight = max(f.maxInFlight, f.inFlight)
	route := state.route
	f.mu.Unlock()

	defer func() {
		f.mu.Lock()
		f.inFlight--
		f.mu.Unlock()
	}()

	if route.Release != nil {
		done := ctx.Done()
		if route.IgnoreContext {
			done = nil
		}
		select {
		case <-route.Release:
		case <-done:
			return nil, ctx.Err()
		}
	}
	if route.Err != nil {
		return nil, route.Err
	}
	return []byte(route.Out), nil
}

// Calls lists the name and arguments of each started call, in start order.
func (f *ConcurrentFake) Calls() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([][]string, len(f.calls))
	for i, c := range f.calls {
		out[i] = slices.Clone(c)
	}
	return out
}

// InFlight is the number of calls started but not yet returned.
func (f *ConcurrentFake) InFlight() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.inFlight
}

// MaxInFlight is the largest InFlight seen.
func (f *ConcurrentFake) MaxInFlight() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.maxInFlight
}

// Done reports a Route that is not Optional and was not called; it also runs
// at cleanup.
func (f *ConcurrentFake) Done() {
	f.t.Helper()
	f.mu.Lock()
	var missed []Route
	for _, key := range f.order {
		if s := f.routes[key]; !s.called && !s.route.Optional {
			missed = append(missed, s.route)
		}
	}
	f.mu.Unlock()
	for _, r := range missed {
		f.t.Errorf("route %s %q was never called", r.Name, r.Args)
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
// counted across Run and RunInput, a refused call included, in the order
// they arrive, so a number in waitAt names a fixed command only when the
// code under test makes its calls one after another; for calls made at the
// same time it names whichever arrives at that position.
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
