//go:build test

package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/cmdrunner/testutil"
)

// fakeClockMinRead is the least fake time a round's reads may have left
// before the deadline: the reads run under a real timeout of the fake time
// left, so a shorter one could cut a read by real time instead of by the
// fake clock.
const fakeClockMinRead = 5 * time.Second

// fakeClockStart is the fake wall-clock time a fake clock starts at.
var fakeClockStart = time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)

// fakeClock is a waitClock whose time moves only when a test or a wait
// moves it: sleep moves it by the time asked, or up to the deadline when
// that comes first, and returns at once, recording the time asked. It never
// moves back. It is safe for concurrent calls, as mentions reads its three
// endpoints concurrently and the responder moves the clock on each call.
type fakeClock struct {
	t      *testing.T
	mu     sync.Mutex
	at     time.Time
	sleeps []time.Duration
}

func newFakeClock(t *testing.T) *fakeClock {
	return &fakeClock{t: t, at: fakeClockStart}
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

// advance moves the clock forward by d.
func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func (c *fakeClock) sleep(_ context.Context, d time.Duration, deadline time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sleeps = append(c.sleeps, d)
	c.at = c.at.Add(max(min(d, deadline.Sub(c.at)), 0))
}

// readContext is ctx with a real timeout of the fake time left. A round that
// starts with less than fakeClockMinRead left fails the test: its reads
// could then end by real time, which the test does not control.
func (c *fakeClock) readContext(ctx context.Context, deadline time.Time) (context.Context, context.CancelFunc) {
	left := deadline.Sub(c.now())
	if left < fakeClockMinRead {
		c.t.Errorf("a round started with %v of fake time left, under %v", left, fakeClockMinRead)
	}
	return context.WithTimeout(ctx, left)
}

// Sleeps returns the times sleep was asked for, in order.
func (c *fakeClock) Sleeps() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.sleeps...)
}

// ghCall is one call a responder answered: its command line, its
// arguments as given (no query elided), its standard input, and the fake
// time it came at.
type ghCall struct {
	line  string
	args  []string
	stdin string
	at    time.Time
}

// responder is a gh that answers by command line instead of by order: each
// command line has its own list of results, given out in order, the last
// one again for every later call. Every call moves the fake clock by step
// and is recorded with the time it came at. A command line with no results
// fails the test. It is safe for concurrent calls. A "query=..." argument
// is elided, so ci-checks' GraphQL call has one line.
type responder struct {
	t     *testing.T
	clock *fakeClock
	step  time.Duration
	mu    sync.Mutex
	steps map[string][]cmdrunnertestutil.Step
	calls []ghCall
}

var _ cmdrunner.InputRunner = (*responder)(nil)

func newResponder(t *testing.T, clock *fakeClock, step time.Duration) *responder {
	return &responder{t: t, clock: clock, step: step, steps: map[string][]cmdrunnertestutil.Step{}}
}

// commandLine is the line a responder keys a call by, with a "query=..."
// argument elided.
func commandLine(name string, args []string) string {
	parts := []string{name}
	for _, a := range args {
		if strings.HasPrefix(a, "query=") {
			a = "query=..."
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

// errNoResponse is a call a responder has no result for.
var errNoResponse = errors.New("no scripted response")

// on adds results for the command lines of steps, in order.
func (r *responder) on(steps ...cmdrunnertestutil.Step) *responder {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range steps {
		line := commandLine(s.Name, s.Args)
		r.steps[line] = append(r.steps[line], s)
	}
	return r
}

func (r *responder) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return r.RunInput(ctx, nil, name, args...)
}

func (r *responder) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	r.clock.advance(r.step)
	line := commandLine(name, args)
	r.mu.Lock()
	r.calls = append(r.calls, ghCall{line: line, args: append([]string(nil), args...), stdin: string(stdin), at: r.clock.now()})
	results := r.steps[line]
	var step cmdrunnertestutil.Step
	ok := len(results) > 0
	if ok {
		step = results[0]
		if len(results) > 1 {
			r.steps[line] = results[1:]
		}
	}
	r.mu.Unlock()
	if !ok {
		r.t.Errorf("unexpected call %s", line)
		return nil, errNoResponse
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if step.Err != nil {
		return nil, step.Err
	}
	return []byte(step.Out), nil
}

// Calls returns the calls answered, in order.
func (r *responder) Calls() []ghCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]ghCall(nil), r.calls...)
}
