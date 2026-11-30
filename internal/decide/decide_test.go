//go:build test

package decide

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

func TestRunRejectsProtocolFlag(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		args []string
	}{
		{"no subcommand", nil},
		{"--protocol alone", []string{"--protocol", "1"}},
		{"--protocol=1", []string{"--protocol=1"}},
		{"unknown subcommand", []string{"unknown"}},
		{"review-records not yet added", []string{"--help"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			inv := Invocation{
				Args:   tc.args,
				Stdout: &stdout,
				Stderr: &stderr,
			}
			code, err := runWithErr(context.Background(), inv)
			if code != exitFail {
				t.Errorf("code = %d, want %d", code, exitFail)
			}
			if !errors.Is(err, errUsage) {
				t.Errorf("err = %v, want errUsage", err)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			if stderr.Len() == 0 {
				t.Error("stderr is empty, want diagnostic")
			}
		})
	}
}
