package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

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
		{"single-dash flags", []string{"-root", "/r", "-chrome", "/c"}, nil, 0, true, true},
		{"usage error from the tool", []string{"--root", "r", "--chrome", "/c"}, fmt.Errorf("x: %w", iconpng.ErrUsage), 2, true, false},
		{"other failure", []string{"--root", "/r", "--chrome", "/c"}, fmt.Errorf("x: %w", iconpng.ErrChrome), 1, true, false},
		{"canceled", []string{"--root", "/r", "--chrome", "/c"}, context.Canceled, 1, true, false},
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
	if !errors.Is(context.Cause(ctx), context.Canceled) {
		t.Fatal("test setup: context not canceled")
	}
}
