package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/iconpng"
)

func TestRun(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		renderErr  error
		wantCode   int
		wantCalled bool
		wantOut    bool
	}{
		{"success", []string{"--root", "/r", "--chrome", "/c"}, nil, 0, true, true},
		{"usage error from the tool", []string{"--root", "r", "--chrome", "/c"}, fmt.Errorf("x: %w", iconpng.ErrUsage), 2, true, false},
		{"other failure", []string{"--root", "/r", "--chrome", "/c"}, fmt.Errorf("x: %w", iconpng.ErrChrome), 1, true, false},
		{"unknown flag", []string{"--root", "/r", "--bogus"}, nil, 2, false, false},
		{"positional argument", []string{"--root", "/r", "--chrome", "/c", "extra"}, nil, 2, false, false},
		{"flag without value", []string{"--root"}, nil, 2, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got iconpng.Options
			called := false
			render := func(_ context.Context, o iconpng.Options) error {
				called, got = true, o
				return tc.renderErr
			}
			var stdout, stderr bytes.Buffer
			environ := []string{"HOME=/h", "SECRET=x"}
			code := run(t.Context(), tc.args, environ, &stdout, &stderr, render)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stderr %q)", code, tc.wantCode, stderr.String())
			}
			if called != tc.wantCalled {
				t.Errorf("render called = %v, want %v", called, tc.wantCalled)
			}
			if (stdout.Len() > 0) != tc.wantOut {
				t.Errorf("stdout = %q, want output %v", stdout.String(), tc.wantOut)
			}
			if tc.wantCode != 0 && stderr.Len() == 0 {
				t.Error("a failure wrote nothing to standard error")
			}
			if tc.wantCode == 0 && stderr.Len() != 0 {
				t.Errorf("a success wrote to standard error: %q", stderr.String())
			}
			if called {
				if got.Root != tc.args[1] || got.Chrome != tc.args[3] || !slices.Equal(got.ParentEnv, environ) || got.NewRunner == nil {
					t.Errorf("options = %+v, want the flags, the environment, and a runner factory", got)
				}
			}
		})
	}
}

// A canceled context reaches the render function, so a signal that cancels
// the run stops Chrome and the run ends with exit code 1.
func TestRunPassesContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	render := func(ctx context.Context, _ iconpng.Options) error { return ctx.Err() }
	var stdout, stderr bytes.Buffer
	if code := run(ctx, []string{"--root", "/r", "--chrome", "/c"}, nil, &stdout, &stderr, render); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
}

// childDirEnv, when set, makes the test binary run runMain with the slow
// render below instead of the tests. Its value is the directory the render
// writes its marker files to.
const childDirEnv = "ICONPNG_TEST_CHILD_DIR"

// returnDelay is how long the child's render takes to return after the
// cancellation: long enough for a second signal to arrive while it runs.
const returnDelay = time.Second

func TestMain(m *testing.M) {
	if dir, ok := os.LookupEnv(childDirEnv); ok {
		os.Exit(runMain(func(ctx context.Context, _ iconpng.Options) error {
			mark(dir, "started")
			<-ctx.Done()
			time.Sleep(returnDelay)
			mark(dir, "returned")
			return fmt.Errorf("canceled: %w", iconpng.ErrChrome)
		}))
	}
	os.Exit(m.Run())
}

// mark creates the named empty file in dir.
func mark(dir, name string) {
	_ = os.WriteFile(filepath.Join(dir, name), nil, 0o600) //nolint:gosec // a file in the test's temporary directory
}

// TestSignalWaitsForRender sends the tool SIGTERM once or twice (the second
// one is what the recipe's forwarding adds to a signal sent to the whole
// process group): either way the tool exits only after render has returned.
func TestSignalWaitsForRender(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sig     syscall.Signal
		signals int
	}{{syscall.SIGTERM, 1}, {syscall.SIGTERM, 2}, {syscall.SIGINT, 2}, {syscall.SIGHUP, 2}} {
		signals := tc.signals
		t.Run(fmt.Sprintf("%v_%d_signals", tc.sig, signals), func(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.Command(executable, "--root", "/r", "--chrome", "/c") //nolint:gosec // the test binary itself
			cmd.Env = append(os.Environ(), childDirEnv+"="+dir)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			deadline := time.Now().Add(10 * time.Second)
			for {
				if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the child did not start")
				}
				time.Sleep(10 * time.Millisecond)
			}
			for range signals {
				if err := cmd.Process.Signal(tc.sig); err != nil {
					t.Fatal(err)
				}
				time.Sleep(100 * time.Millisecond)
			}
			err := cmd.Wait()
			if _, statErr := os.Stat(filepath.Join(dir, "returned")); statErr != nil {
				t.Error("the tool exited before render returned")
			}
			if ee, ok := errors.AsType[*exec.ExitError](err); !ok || ee.ExitCode() != exitFailure {
				t.Errorf("wait = %v, want exit code %d", err, exitFailure)
			}
		})
	}
}
