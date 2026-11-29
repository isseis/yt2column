//go:build test

package mergepr

import (
	"strings"
	"testing"
)

// Serial: it writes a script with writeScript and runs it at once.
func TestOSRunnerReturnsOutput(t *testing.T) {
	requireSerial(t)
	script := writeScript(t, "#!/bin/sh\nprintf 'hello'\n")
	out, err := NewOSRunner().Run(t.Context(), script)
	if err != nil {
		t.Fatalf("Run error = %v, want nil", err)
	}
	if string(out) != "hello" {
		t.Errorf("Run output = %q, want %q", out, "hello")
	}
}

// Serial: it writes a script with writeScript and runs it at once.
func TestOSRunnerReportsFailure(t *testing.T) {
	requireSerial(t)
	script := writeScript(t, "#!/bin/sh\nprintf 'boom' >&2\nexit 3\n")
	_, err := NewOSRunner().Run(t.Context(), script)
	if err == nil {
		t.Fatal("Run error = nil, want a failure")
	}
	if !strings.Contains(err.Error(), "exit status 3") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("Run error = %v, want the exit status and stderr", err)
	}
}
