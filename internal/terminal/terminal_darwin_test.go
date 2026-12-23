//go:build test

package terminal_test

import (
	"syscall"
	"testing"

	"github.com/isseis/yt2column/internal/terminal"
	"github.com/isseis/yt2column/internal/terminal/testutil"
)

// These tests are for effects only macOS has.

func TestRestoreEndsEarlierOutputDiscard(t *testing.T) {
	pty := terminaltestutil.OpenPTY(t)
	pty.Type(t, "\x0f") // Ctrl-O
	terminaltestutil.WaitFor(t, "the discard", func() bool { return pty.Settings(t).Lflag&syscall.FLUSHO != 0 })
	term, err := terminal.Open(pty.Slave, pty.Slave)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	enterKeyMode(t, term)
	restore(t, term)
	if _, err := pty.Slave.WriteString("last words"); err != nil {
		t.Fatal(err)
	}
	pty.WaitOutput(t, "last words")
}

func TestLineEndIsUnseenInKeyMode(t *testing.T) {
	pty := terminaltestutil.OpenPTY(t)
	s := pty.Settings(t)
	s.Lflag |= syscall.ECHONL
	pty.SetSettings(t, s)
	term, err := terminal.Open(pty.Slave, pty.Slave)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	enterKeyMode(t, term)
	pty.Type(t, "\n")
	readKeys(t, term, 1)
	if _, err := pty.Slave.WriteString("shown"); err != nil {
		t.Fatal(err)
	}
	pty.WaitOutput(t, "shown")
	if got := pty.Output(); got != "shown" {
		t.Errorf("output = %q, want only what the program wrote", got)
	}
}
