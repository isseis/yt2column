// Package terminal reads and changes the settings of the terminal a tool was
// started in: single-key input, the size, and the foreground process group.
// It is the only product or tool package that uses unsafe, for the ioctl
// calls the standard library does not wrap.
package terminal

import (
	"errors"
	"fmt"
	"os"
	"runtime"
)

// ErrNotTerminal means that a file passed in is not a terminal.
// ErrUnsupported means that terminals cannot be handled on this OS or CPU.
var (
	ErrNotTerminal = errors.New("not a terminal")
	ErrUnsupported = errors.New("terminal control is not supported on this system")
)

// Terminal is a terminal that remembers its settings from before the start.
// It holds no state that changes after Open, so Restore may be called from
// any goroutine, such as one that handles a panic.
//
// Each method keeps the Terminal alive until it returns: a file nobody refers
// to anymore is closed, even while a call uses its descriptor.
type Terminal struct {
	in, out *os.File
	saved   settings
}

// Size is the number of columns and rows of the terminal.
type Size struct {
	Columns int
	Rows    int
}

// Open checks that standard input and standard output are both terminals. It
// changes no setting. A file that is not a terminal is ErrNotTerminal.
func Open(in, out *os.File) (*Terminal, error) {
	saved, err := readSettings(in.Fd())
	if err != nil {
		return nil, fmt.Errorf("standard input: %w", err)
	}
	if _, err := readSettings(out.Fd()); err != nil {
		return nil, fmt.Errorf("standard output: %w", err)
	}
	return &Terminal{in: in, out: out, saved: saved}, nil
}

// EnterKeyMode switches to settings that read input one character at a time
// without echoing it to the screen. It also turns off the setting by which
// Ctrl-S stops the output, and resumes output that was stopped. Input that
// arrived before the switch is discarded. Ctrl-C, Ctrl-Z, and Ctrl-\ still
// send their signals. It may be called again after Restore. After an error the
// settings may already have changed, so call Restore then too.
//
// Contract: call it and Restore only in the terminal's foreground process
// group. In a background group the OS stops the process with SIGTTOU.
func (t *Terminal) EnterKeyMode() error {
	defer runtime.KeepAlive(t)
	if err := writeSettings(t.in.Fd(), keySettings(t.saved)); err != nil {
		return fmt.Errorf("switch the terminal to single keys: %w", err)
	}
	if err := resumeOutput(t.out.Fd()); err != nil {
		return fmt.Errorf("resume the terminal's output: %w", err)
	}
	if err := discardInput(t.in.Fd()); err != nil {
		return fmt.Errorf("discard the terminal's earlier input: %w", err)
	}
	return nil
}

// ReadKeys reads the input that has arrived. With no input it returns 0 after a
// short time, under any settings: another process may change them while this
// one is stopped. Outside EnterKeyMode and Restore it returns whole lines. No
// terminal read is left pending between calls.
//
// Contract: a caller that reads in a loop paces it. Once the terminal is gone,
// 0 or an error comes back at once. When input has arrived in a background
// process group, the OS stops the process with SIGTTIN; when that signal is
// ignored or blocked, or the group is orphaned, an error comes back at once
// instead.
func (t *Terminal) ReadKeys(p []byte) (int, error) {
	defer runtime.KeepAlive(t)
	n, err := readInput(t.in.Fd(), p)
	if err != nil {
		return 0, fmt.Errorf("read the terminal's input: %w", err)
	}
	return n, nil
}

// Restore puts back the settings from before the start. It may be called any
// number of times. Input that has arrived is discarded. It does not wait for
// output that has not finished being written.
func (t *Terminal) Restore() error {
	defer runtime.KeepAlive(t)
	if err := writeSettings(t.in.Fd(), t.saved); err != nil {
		return fmt.Errorf("restore the terminal's settings: %w", err)
	}
	if err := discardInput(t.in.Fd()); err != nil {
		return fmt.Errorf("discard the terminal's input: %w", err)
	}
	return nil
}

// ReadSize reads the current size.
func (t *Terminal) ReadSize() (Size, error) {
	defer runtime.KeepAlive(t)
	size, err := readSize(t.out.Fd())
	if err != nil {
		return Size{}, fmt.Errorf("read the terminal's size: %w", err)
	}
	return size, nil
}

// ForegroundGroup reads the ID of this terminal's foreground process group.
func (t *Terminal) ForegroundGroup() (int, error) {
	defer runtime.KeepAlive(t)
	group, err := readForegroundGroup(t.in.Fd())
	if err != nil {
		return 0, fmt.Errorf("read the terminal's foreground process group: %w", err)
	}
	return group, nil
}
