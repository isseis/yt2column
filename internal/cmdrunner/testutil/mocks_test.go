//go:build test

package cmdrunnertestutil

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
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
