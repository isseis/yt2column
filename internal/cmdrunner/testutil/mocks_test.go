//go:build test

package cmdrunnertestutil

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// recorder turns a Fatalf into a panic the test can recover, so the fake's own
// failure reports can be observed.
type recorder struct {
	failed   string
	cleanups []func()
}

func (r *recorder) Helper()          {}
func (r *recorder) Cleanup(f func()) { r.cleanups = append(r.cleanups, f) }
func (r *recorder) Fatalf(format string, args ...any) {
	r.failed = fmt.Sprintf(format, args...)
	panic(r)
}

// failure runs f and returns the message of the Fatalf it triggered, or "" when
// none did.
func failure(f func(*recorder)) (msg string) {
	r := &recorder{}
	defer func() {
		if p := recover(); p != nil {
			if p != any(r) {
				panic(p)
			}
			msg = r.failed
		}
	}()
	f(r)
	return ""
}

func TestFakeReplaysInOrder(t *testing.T) {
	f := New(t, Step{Name: "git", Args: []string{"status"}, Out: "clean"}, Step{Name: "gh", Args: []string{"pr"}, Out: "x"})
	out, err := f.Run(t.Context(), "git", "status")
	if err != nil || string(out) != "clean" {
		t.Fatalf("Run = %q, %v", out, err)
	}
	if _, err := f.RunInput(t.Context(), []byte("in"), "gh", "pr"); err != nil {
		t.Fatal(err)
	}
	f.Done()
	if f.Stdin[0] != nil || string(f.Stdin[1]) != "in" {
		t.Errorf("Stdin = %q, want [nil in]", f.Stdin)
	}
}

func TestFakeFailsOnMisuse(t *testing.T) {
	tests := []struct {
		name string
		do   func(r *recorder)
		want string
	}{
		{"wrong order", func(r *recorder) {
			New(r, Step{Name: "a"}, Step{Name: "b"}).Run(t.Context(), "b")
		}, "want a"},
		{"wrong args", func(r *recorder) {
			New(r, Step{Name: "a", Args: []string{"x"}}).Run(t.Context(), "a", "y")
		}, "want a"},
		{"extra call", func(r *recorder) {
			f := New(r, Step{Name: "a"})
			f.Run(t.Context(), "a")
			f.Run(t.Context(), "a")
		}, "unexpected call"},
		{"missing call", func(r *recorder) {
			New(r, Step{Name: "a"}).Done()
		}, "ran 0 of 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The wording distinguishes which check fired, so it is asserted.
			if msg := failure(tt.do); !strings.Contains(msg, tt.want) {
				t.Errorf("failure = %q, want it to contain %q", msg, tt.want)
			}
		})
	}
}

func TestFakeEffectAndError(t *testing.T) {
	ran := false
	boom := errors.New("boom")
	f := New(t,
		Step{Name: "a", Effect: func() error { ran = true; return nil }, Out: "ok"},
		Step{Name: "b", Err: boom},
		Step{Name: "c", Effect: func() error { return boom }},
	)
	if out, err := f.Run(t.Context(), "a"); err != nil || string(out) != "ok" || !ran {
		t.Errorf("effect step = %q, %v, ran=%v", out, err, ran)
	}
	if out, err := f.Run(t.Context(), "b"); !errors.Is(err, boom) || out != nil {
		t.Errorf("error step = %q, %v; want nil output and boom", out, err)
	}
	if _, err := f.Run(t.Context(), "c"); !errors.Is(err, boom) {
		t.Errorf("effect error = %v, want boom", err)
	}
}

func TestFakeRegistersDoneAsCleanup(t *testing.T) {
	r := &recorder{}
	New(r, Step{Name: "a"})
	if len(r.cleanups) != 1 {
		t.Fatalf("registered %d cleanups, want 1", len(r.cleanups))
	}
	// The registered cleanup is what fails a test that never ran the step.
	func() {
		defer func() {
			if p := recover(); p != any(r) {
				t.Errorf("cleanup panic = %v, want the recorder's failure", p)
			}
		}()
		r.cleanups[0]()
	}()
	if !strings.Contains(r.failed, "ran 0 of 1") {
		t.Errorf("cleanup failure = %q, want it to report the missing command", r.failed)
	}
}

func TestFakeRecordsStdinCopy(t *testing.T) {
	f := New(t, Step{Name: "a"}, Step{Name: "a"})
	buf := []byte("first")
	if _, err := f.RunInput(t.Context(), buf, "a"); err != nil {
		t.Fatal(err)
	}
	copy(buf, "other")
	if _, err := f.RunInput(t.Context(), buf, "a"); err != nil {
		t.Fatal(err)
	}
	if string(f.Stdin[0]) != "first" || string(f.Stdin[1]) != "other" {
		t.Errorf("Stdin = %q, want [first other]", f.Stdin)
	}
}

// errRecorder records Errorf reports, which ConcurrentFake uses from any
// goroutine, so the records are guarded by a mutex. It is separate from
// recorder, which turns a Fatalf into a panic.
type errRecorder struct {
	mu       sync.Mutex
	reports  []string
	cleanups []func()
}

func (r *errRecorder) Helper()          {}
func (r *errRecorder) Cleanup(f func()) { r.cleanups = append(r.cleanups, f) }
func (r *errRecorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reports = append(r.reports, fmt.Sprintf(format, args...))
}

func (r *errRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.reports)
}

func TestConcurrentFakeReportsMisuse(t *testing.T) {
	tests := []struct {
		name string
		do   func(r *errRecorder)
		want string
	}{
		{"unmatched name", func(r *errRecorder) {
			NewConcurrentFake(r, Route{Step: Step{Name: "a"}}).Run(t.Context(), "b")
		}, "unexpected call b"},
		{"unmatched args", func(r *errRecorder) {
			NewConcurrentFake(r, Route{Step: Step{Name: "a", Args: []string{"x"}}}).Run(t.Context(), "a", "y")
		}, "unexpected call a"},
		{"second call", func(r *errRecorder) {
			f := NewConcurrentFake(r, Route{Step: Step{Name: "a"}})
			f.Run(t.Context(), "a")
			f.Run(t.Context(), "a")
		}, "second call of a"},
		{"required route not called", func(r *errRecorder) {
			NewConcurrentFake(r, Route{Step: Step{Name: "a"}}).Done()
		}, "route a [] was never called"},
		{"effect", func(r *errRecorder) {
			NewConcurrentFake(r, Route{Step: Step{Name: "a", Effect: func() error { return nil }}})
		}, "Effect"},
		{"duplicate route", func(r *errRecorder) {
			NewConcurrentFake(r,
				Route{Step: Step{Name: "a", Args: []string{"x"}}},
				Route{Step: Step{Name: "a", Args: []string{"x"}}, Optional: true})
		}, "two routes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &errRecorder{}
			tt.do(r)
			// The wording tells which check fired, so it is asserted.
			if r.count() != 1 || !strings.Contains(r.reports[0], tt.want) {
				t.Errorf("reports = %q, want exactly one containing %q", r.reports, tt.want)
			}
		})
	}
}

func TestConcurrentFakeRejectedCallsReturnSentinel(t *testing.T) {
	r := &errRecorder{}
	f := NewConcurrentFake(r, Route{Step: Step{Name: "a"}})
	if _, err := f.Run(t.Context(), "b"); !errors.Is(err, ErrUnexpectedCall) {
		t.Errorf("unmatched call error = %v, want ErrUnexpectedCall", err)
	}
	if _, err := f.Run(t.Context(), "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Run(t.Context(), "a"); !errors.Is(err, ErrUnexpectedCall) {
		t.Errorf("second call error = %v, want ErrUnexpectedCall", err)
	}
}

func TestConcurrentFakeAnswersByNameAndArgsNotOrder(t *testing.T) {
	boom := errors.New("boom")
	r := &errRecorder{}
	f := NewConcurrentFake(r,
		Route{Step: Step{Name: "gh", Args: []string{"one"}, Out: "1"}},
		Route{Step: Step{Name: "gh", Args: []string{"two"}, Err: boom}},
		Route{Step: Step{Name: "git", Args: []string{"one"}, Out: "git-1"}},
	)
	if out, err := f.Run(t.Context(), "git", "one"); err != nil || string(out) != "git-1" {
		t.Errorf("git one = %q, %v", out, err)
	}
	if out, err := f.RunInput(t.Context(), []byte("in"), "gh", "two"); !errors.Is(err, boom) || out != nil {
		t.Errorf("gh two = %q, %v; want nil output and boom", out, err)
	}
	if out, err := f.Run(t.Context(), "gh", "one"); err != nil || string(out) != "1" {
		t.Errorf("gh one = %q, %v", out, err)
	}
	f.Done()
	if r.count() != 0 {
		t.Errorf("reports = %q, want none", r.reports)
	}
}

func TestConcurrentFakeNoArgumentsDiffersFromOneEmptyArgument(t *testing.T) {
	r := &errRecorder{}
	f := NewConcurrentFake(r,
		Route{Step: Step{Name: "a", Out: "none"}},
		Route{Step: Step{Name: "a", Args: []string{""}, Out: "empty"}},
	)
	if out, err := f.Run(t.Context(), "a", ""); err != nil || string(out) != "empty" {
		t.Errorf("a \"\" = %q, %v; want the empty-argument route", out, err)
	}
	if out, err := f.Run(t.Context(), "a"); err != nil || string(out) != "none" {
		t.Errorf("a = %q, %v; want the no-argument route", out, err)
	}
	if r.count() != 0 {
		t.Errorf("reports = %q, want none", r.reports)
	}
}

func TestConcurrentFakeOptionalRouteNeedsNoCall(t *testing.T) {
	r := &errRecorder{}
	f := NewConcurrentFake(r, Route{Step: Step{Name: "a"}, Optional: true})
	f.Done()
	if r.count() != 0 {
		t.Errorf("reports = %q, want none for an Optional route", r.reports)
	}
}

func TestConcurrentFakeRegistersDoneAsCleanup(t *testing.T) {
	r := &errRecorder{}
	NewConcurrentFake(r, Route{Step: Step{Name: "a"}})
	if len(r.cleanups) != 1 {
		t.Fatalf("registered %d cleanups, want 1", len(r.cleanups))
	}
	r.cleanups[0]()
	if r.count() != 1 {
		t.Errorf("cleanup reports = %q, want the route that never ran", r.reports)
	}
}

func TestConcurrentFakeDoneContextIsNotACall(t *testing.T) {
	r := &errRecorder{}
	f := NewConcurrentFake(r, Route{Step: Step{Name: "a", Out: "ok"}})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	// Neither a matching nor an unmatched call is reported or counted.
	for _, name := range []string{"a", "other"} {
		if _, err := f.Run(ctx, name); !errors.Is(err, context.Canceled) {
			t.Errorf("Run(%s) on a done context = %v, want context.Canceled", name, err)
		}
	}
	if got := f.Calls(); len(got) != 0 || f.MaxInFlight() != 0 {
		t.Errorf("Calls = %q, MaxInFlight = %d, want none", got, f.MaxInFlight())
	}
	// The route is still unused.
	if out, err := f.Run(t.Context(), "a"); err != nil || string(out) != "ok" {
		t.Errorf("Run after a done context = %q, %v", out, err)
	}
	if r.count() != 0 {
		t.Errorf("reports = %q, want none", r.reports)
	}
}

// callResult carries the result of a call made in its own goroutine.
type callResult struct {
	out string
	err error
}

func startCall(ctx context.Context, f *ConcurrentFake, name string) <-chan callResult {
	ch := make(chan callResult, 1)
	go func() {
		out, err := f.Run(ctx, name)
		ch <- callResult{string(out), err}
	}()
	return ch
}

func TestConcurrentFakeReleaseAndContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &errRecorder{}
		relA, relB, relC := make(chan struct{}), make(chan struct{}), make(chan struct{})
		f := NewConcurrentFake(r,
			Route{Step: Step{Name: "a", Out: "A"}, Release: relA},
			Route{Step: Step{Name: "b", Out: "B"}, Release: relB},
			Route{Step: Step{Name: "c", Out: "C"}, Release: relC, IgnoreContext: true},
		)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		a := startCall(ctx, f, "a")
		b := startCall(ctx, f, "b")
		c := startCall(ctx, f, "c")
		synctest.Wait()
		if got := f.InFlight(); got != 3 {
			t.Fatalf("InFlight = %d, want 3 while all are held", got)
		}

		// Closing Release answers the call with its scripted result.
		close(relA)
		synctest.Wait()
		if got := <-a; got.err != nil || got.out != "A" {
			t.Errorf("a = %+v, want A", got)
		}
		if got := f.InFlight(); got != 2 {
			t.Errorf("InFlight = %d, want 2", got)
		}

		// A done context ends the held call that follows it, and not the one
		// that ignores it.
		cancel()
		synctest.Wait()
		if got := <-b; !errors.Is(got.err, context.Canceled) || got.out != "" {
			t.Errorf("b = %+v, want context.Canceled", got)
		}
		select {
		case got := <-c:
			t.Fatalf("c returned %+v on a done context, want it held until Release", got)
		default:
		}
		if got := f.InFlight(); got != 1 {
			t.Errorf("InFlight = %d, want 1", got)
		}
		close(relC)
		synctest.Wait()
		if got := <-c; got.err != nil || got.out != "C" {
			t.Errorf("c = %+v, want C", got)
		}
		if got, want := f.InFlight(), 0; got != want {
			t.Errorf("InFlight = %d, want %d", got, want)
		}
		if got := f.MaxInFlight(); got != 3 {
			t.Errorf("MaxInFlight = %d, want 3", got)
		}
		if r.count() != 0 {
			t.Errorf("reports = %q, want none", r.reports)
		}
	})
}

func TestConcurrentFakeCallsAreInStartOrder(t *testing.T) {
	r := &errRecorder{}
	f := NewConcurrentFake(r,
		Route{Step: Step{Name: "a", Args: []string{"1"}}},
		Route{Step: Step{Name: "b"}},
	)
	f.Run(t.Context(), "b")
	f.Run(t.Context(), "a", "1")
	want := [][]string{{"b"}, {"a", "1"}}
	if got := f.Calls(); !slices.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Errorf("Calls = %q, want %q", got, want)
	}
	// Mutating the returned slice does not change the fake's record.
	f.Calls()[0][0] = "changed"
	if got := f.Calls(); got[0][0] != "b" {
		t.Errorf("Calls aliased the record: %q", got)
	}
	if got := f.MaxInFlight(); got != 1 {
		t.Errorf("MaxInFlight = %d, want 1 for sequential calls", got)
	}
}

func TestConcurrentFakeHeldRouteReturnsScriptedError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		boom := errors.New("boom")
		rel := make(chan struct{})
		f := NewConcurrentFake(&errRecorder{}, Route{Step: Step{Name: "a", Out: "ignored", Err: boom}, Release: rel})
		call := startCall(t.Context(), f, "a")
		synctest.Wait()
		close(rel)
		synctest.Wait()
		if got := <-call; !errors.Is(got.err, boom) || got.out != "" {
			t.Errorf("held call = %+v, want boom and no output", got)
		}
	})
}

// expired is a context whose deadline has already passed.
func expired(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	t.Cleanup(cancel)
	return ctx
}

func TestDeadlineRefusesDoneContext(t *testing.T) {
	// A Fake with no steps fails the test on any call, so a refused call is
	// one that never reached it.
	d := NewDeadline(New(t))
	for name, call := range map[string]func() ([]byte, error){
		"run":       func() ([]byte, error) { return d.Run(expired(t), "gh", "pr") },
		"run_input": func() ([]byte, error) { return d.RunInput(expired(t), []byte("in"), "gh", "pr") },
	} {
		t.Run(name, func(t *testing.T) {
			out, err := call()
			if !errors.Is(err, context.DeadlineExceeded) || out != nil {
				t.Errorf("got %q, %v; want nil output and context.DeadlineExceeded", out, err)
			}
		})
	}
}

func TestDeadlinePassesLiveCalls(t *testing.T) {
	f := New(t, Step{Name: "git", Args: []string{"status"}, Out: "clean"}, Step{Name: "gh", Args: []string{"pr"}, Out: "x"})
	d := NewDeadline(f)
	if out, err := d.Run(t.Context(), "git", "status"); err != nil || string(out) != "clean" {
		t.Errorf("Run = %q, %v; want clean", out, err)
	}
	if out, err := d.RunInput(t.Context(), []byte("in"), "gh", "pr"); err != nil || string(out) != "x" {
		t.Errorf("RunInput = %q, %v; want x", out, err)
	}
	if f.Stdin[0] != nil || string(f.Stdin[1]) != "in" {
		t.Errorf("Stdin = %q, want [nil in]", f.Stdin)
	}
}

func TestDeadlineWaitsAtNamedCall(t *testing.T) {
	for name, input := range map[string][]byte{"run": nil, "run_input": []byte("in")} {
		t.Run(name, func(t *testing.T) {
			f := New(t, Step{Name: "a", Out: "first"}, Step{Name: "b", Out: "hung"})
			d := NewDeadline(f, 3)
			call := func(ctx context.Context, cmd string) ([]byte, error) {
				if input == nil {
					return d.Run(ctx, cmd)
				}
				return d.RunInput(ctx, input, cmd)
			}
			// Call 1 is refused, and still counts toward waitAt.
			if _, err := call(expired(t), "refused"); !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("call 1 err = %v, want context.DeadlineExceeded", err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()
			if out, err := call(ctx, "a"); err != nil || string(out) != "first" {
				t.Fatalf("call 2 = %q, %v; want first", out, err)
			}
			// Call 3 reaches the fake, which checks it (Done at cleanup
			// fails if it does not), and then waits for the deadline
			// instead of returning the fake's output.
			out, err := call(ctx, "b")
			if _, isExit := errors.AsType[*cmdrunner.ExitError](err); !errors.Is(err, context.DeadlineExceeded) || !isExit || out != nil {
				t.Errorf("call 3 = %q, %v; want nil output and context.DeadlineExceeded joined with an exit error", out, err)
			}
		})
	}
}
