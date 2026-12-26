//go:build test

package terminal_test

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/terminal"
	"github.com/isseis/yt2column/internal/terminal/testutil"
)

const programShowGroup = "show-group"

func TestMain(m *testing.M) {
	terminaltestutil.RunChild(map[string]func() int{programShowGroup: showGroup})
	os.Exit(m.Run())
}

// open makes a pseudo-terminal and opens it as both input and output.
func open(t *testing.T) (*terminaltestutil.PTY, *terminal.Terminal) {
	t.Helper()
	pty := terminaltestutil.OpenPTY(t)
	term, err := terminal.Open(pty.Slave, pty.Slave)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return pty, term
}

func enterKeyMode(t *testing.T, term *terminal.Terminal) {
	t.Helper()
	if err := term.EnterKeyMode(); err != nil {
		t.Fatalf("EnterKeyMode: %v", err)
	}
}

func restore(t *testing.T, term *terminal.Terminal) {
	t.Helper()
	if err := term.Restore(); err != nil {
		t.Fatalf("Restore: %v", err)
	}
}

// within fails the test when f does not return.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatalf("%s did not return", what)
	}
}

// readKeys reads until want bytes have arrived.
func readKeys(t *testing.T, term *terminal.Terminal, want int) string {
	t.Helper()
	var got strings.Builder
	terminaltestutil.WaitFor(t, "keys", func() bool {
		buf := make([]byte, 16)
		n, err := term.ReadKeys(buf)
		if err != nil {
			t.Fatalf("ReadKeys: %v", err)
		}
		got.Write(buf[:n])
		return got.Len() >= want
	})
	return got.String()
}

func TestOpenRefusesNonTerminal(t *testing.T) {
	pty := terminaltestutil.OpenPTY(t)
	// The null device is a character device, as a terminal is.
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = null.Close() })

	for name, files := range map[string][2]*os.File{
		"input_null":  {null, pty.Slave},
		"output_null": {pty.Slave, null},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := terminal.Open(files[0], files[1]); !errors.Is(err, terminal.ErrNotTerminal) {
				t.Errorf("Open error = %v, want ErrNotTerminal", err)
			}
		})
	}
}

func TestRestorePutsBackSettings(t *testing.T) {
	pty := terminaltestutil.OpenPTY(t)
	before := pty.Settings(t)
	term, err := terminal.Open(pty.Slave, pty.Slave)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if pty.Settings(t) != before {
		t.Error("Open changed the settings")
	}
	for range 2 {
		enterKeyMode(t, term)
		if pty.Settings(t) == before {
			t.Error("EnterKeyMode did not change the settings")
		}
		for range 2 {
			restore(t, term)
			if got := pty.Settings(t); got != before {
				t.Errorf("settings after Restore = %+v, want %+v", got, before)
			}
		}
	}
}

// The control characters among the keys stop output, end the input, discard
// output, or hide the next key under the settings of a line-reading program.
func TestKeysArriveOneByOneAndUnseen(t *testing.T) {
	const ctrlD, ctrlO, ctrlS, ctrlV = "\x04", "\x0f", "\x13", "\x16"
	pty, term := open(t)
	enterKeyMode(t, term)
	for _, key := range []string{"1", ctrlD, ctrlO, ctrlS, ctrlV} {
		pty.Type(t, key)
		if got := readKeys(t, term, 1); got != key {
			t.Errorf("ReadKeys = %q, want %q", got, key)
		}
	}
	within(t, "the write", func() { _, _ = pty.Slave.WriteString("shown") })
	pty.WaitOutput(t, "shown")
	if got := pty.Output(); got != "shown" {
		t.Errorf("output = %q, want only what the program wrote", got)
	}
}

// Without a whole line to read, the settings of a line-reading program must not
// make the read wait for one: a shell puts them back while the process is
// stopped.
func TestReadKeysReturnsWithoutInput(t *testing.T) {
	for name, tc := range map[string]struct {
		keyMode bool
		typed   string
	}{
		"key mode":                    {keyMode: true},
		"line mode, part of the line": {typed: "1"},
	} {
		t.Run(name, func(t *testing.T) {
			pty, term := open(t)
			if tc.keyMode {
				enterKeyMode(t, term)
			}
			if tc.typed != "" {
				pty.Type(t, tc.typed)
				pty.WaitOutput(t, tc.typed) // echoed once it arrived
			}
			within(t, "ReadKeys", func() {
				start := time.Now()
				if n, err := term.ReadKeys(make([]byte, 1)); n != 0 || err != nil {
					t.Errorf("ReadKeys = %d, %v, want 0, nil", n, err)
				}
				// A read that does not wait would make the caller's loop busy.
				if waited := time.Since(start); waited < 50*time.Millisecond {
					t.Errorf("ReadKeys returned after %v, want a short wait", waited)
				}
			})
		})
	}
}

// The read is the last use of the terminal, so only the method itself keeps
// the file from being collected and closed.
func TestReadKeysKeepsFileOpen(t *testing.T) {
	pty := terminaltestutil.OpenPTY(t)
	t.Cleanup(runtime.GC) // closes the file, which nothing here may refer to
	file, err := os.OpenFile(pty.Slave.Name(), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	fd := int(file.Fd())
	term, err := terminal.Open(file, file)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	enterKeyMode(t, term)
	// The read must last until the check is over: it has one key and waits
	// for the next.
	s := pty.Settings(t)
	s.Cc[syscall.VMIN] = 2
	s.Cc[syscall.VTIME] = 100
	pty.SetSettings(t, s)
	pty.Type(t, "1")
	pty.WaitInput(t)

	checked := make(chan error, 1)
	go func() {
		time.Sleep(50 * time.Millisecond) // lets the read start
		runtime.GC()
		time.Sleep(50 * time.Millisecond) // lets a finalizer close the file
		var stat syscall.Stat_t
		checked <- syscall.Fstat(fd, &stat)
		pty.Type(t, "2")
	}()
	if n, err := term.ReadKeys(make([]byte, 2)); n != 2 || err != nil {
		t.Errorf("ReadKeys = %d, %v, want both keys", n, err)
	}
	if err := <-checked; err != nil {
		t.Errorf("the file during the read: %v", err)
	}
}

func TestEarlierInputIsDiscarded(t *testing.T) {
	pty, term := open(t)
	pty.Type(t, "1\n")
	pty.WaitInput(t)
	enterKeyMode(t, term)
	if n := pty.InputWaiting(t); n != 0 {
		t.Errorf("%d bytes wait after EnterKeyMode, want 0", n)
	}
	pty.Type(t, "2")
	pty.WaitInput(t)
	restore(t, term)
	pty.Type(t, "3\n")
	var line string
	within(t, "the read of a line", func() {
		buf := make([]byte, 16)
		n, _ := pty.Slave.Read(buf)
		line = string(buf[:n])
	})
	if line != "3\n" {
		t.Errorf("line after Restore = %q, want only what was typed since", line)
	}
}

// writeHeld starts a write that the stopped output must hold back, checks that
// it is held, and returns a channel closed when the write ends.
func writeHeld(t *testing.T, pty *terminaltestutil.PTY, text string) <-chan struct{} {
	t.Helper()
	written := make(chan struct{})
	go func() {
		defer close(written)
		_, _ = pty.Slave.WriteString(text)
	}()
	time.Sleep(100 * time.Millisecond)
	if strings.Contains(pty.Output(), text) {
		t.Fatal("the output was not stopped")
	}
	return written
}

func TestEnterKeyModeResumesStoppedOutput(t *testing.T) {
	for name, stop := range map[string]func(*testing.T, *terminaltestutil.PTY){
		"ctrl_s": func(t *testing.T, pty *terminaltestutil.PTY) {
			// The line after Ctrl-S shows that the terminal has handled it.
			pty.Type(t, "\x13\n")
			pty.WaitInput(t)
		},
		"flow_control": func(t *testing.T, pty *terminaltestutil.PTY) { pty.StopOutput(t) },
	} {
		t.Run(name, func(t *testing.T) {
			pty, term := open(t)
			stop(t, pty)
			written := writeHeld(t, pty, "resumed")
			enterKeyMode(t, term)
			pty.WaitOutput(t, "resumed")
			<-written
		})
	}
}

// Only macOS can fail this test: a Linux pseudo-terminal reports no output that
// waits to be written.
func TestRestoreDoesNotWaitForOutput(t *testing.T) {
	pty, term := open(t)
	enterKeyMode(t, term)
	pty.StopOutput(t)
	written := writeHeld(t, pty, "held")
	var err error
	within(t, "Restore", func() { err = term.Restore() })
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	enterKeyMode(t, term) // lets the write end
	<-written
}

func TestReadSize(t *testing.T) {
	pty, term := open(t)
	for _, want := range []terminal.Size{{Columns: 80, Rows: 24}, {Columns: 132, Rows: 50}} {
		pty.SetSize(t, uint16(want.Columns), uint16(want.Rows))
		if got, err := term.ReadSize(); got != want || err != nil {
			t.Errorf("ReadSize = %+v, %v, want %+v", got, err, want)
		}
	}
}

// showGroup enters the key mode and reports each change of whether it is in
// the foreground, until a signal ends it.
func showGroup() int {
	term, err := terminal.Open(os.Stdin, os.Stdout)
	if err == nil {
		err = term.EnterKeyMode()
	}
	for last := -1; err == nil; time.Sleep(5 * time.Millisecond) {
		var group int
		group, err = term.ForegroundGroup()
		if err == nil && group != last {
			fmt.Printf("[%d]", group)
			last = group
		}
	}
	fmt.Println(err)
	return 1
}

// The program runs in the key mode, so this also shows that Ctrl-Z and Ctrl-C
// still send their signals there.
func TestForegroundGroupFollowsTheShell(t *testing.T) {
	pty := terminaltestutil.OpenPTY(t)
	shell := pty.StartShell(t, programShowGroup)
	own := fmt.Sprintf("[%d]", shell.Program)
	pty.WaitOutput(t, own)

	pty.Type(t, "\x1a")
	stopped := terminaltestutil.Event{Kind: terminaltestutil.EventStopped, Code: int(syscall.SIGTSTP)}
	if got := shell.WaitEvent(t); got != stopped {
		t.Fatalf("event after Ctrl-Z = %+v, want %+v", got, stopped)
	}
	shell.Background(t)
	background := own + fmt.Sprintf("[%d]", shell.PID)
	pty.WaitOutput(t, background)
	shell.Foreground(t)
	pty.WaitOutput(t, background+own)

	pty.Type(t, "\x03")
	killed := terminaltestutil.Event{Kind: terminaltestutil.EventKilled, Code: int(syscall.SIGINT)}
	if got := shell.WaitEvent(t); got != killed {
		t.Fatalf("event after Ctrl-C = %+v, want %+v", got, killed)
	}
}
