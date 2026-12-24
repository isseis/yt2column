//go:build test

// Package terminaltestutil makes pseudo-terminals for tests, on macOS and
// Linux (amd64 and arm64), and a small process that stands in for a shell on
// one of them.
package terminaltestutil

import (
	"bytes"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// waitLimit is how long a wait for something that must happen goes on before
// the test fails. It is long so a loaded machine does not reach it.
const waitLimit = 30 * time.Second

// pollInterval is how often a wait looks again.
const pollInterval = 5 * time.Millisecond

// The size a new pseudo-terminal has.
const (
	startColumns = 80
	startRows    = 24
)

// readSize is how much of the output one read takes.
const readSize = 4096

// PTY is a pseudo-terminal. Slave is the side a program uses as its terminal;
// the methods act as the terminal's window and keyboard.
type PTY struct {
	Slave  *os.File
	master *os.File

	mu     sync.Mutex
	output bytes.Buffer
}

// OpenPTY makes a pseudo-terminal of 80 columns and 24 rows whose output is
// read all the time, and closes it when the test ends.
func OpenPTY(t *testing.T) *PTY {
	t.Helper()
	master, name := openMaster(t)
	fd, err := syscall.Open(name, syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		_ = master.Close()
		t.Fatalf("open the terminal %s: %v", name, err)
	}
	p := &PTY{Slave: os.NewFile(uintptr(fd), name), master: master}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		p.collect()
	}()
	t.Cleanup(func() {
		// The shell and its program report their failures there.
		if t.Failed() {
			t.Logf("terminal output: %q", p.Output())
		}
		_ = p.Slave.Close()
		// The read of the master ends when every user of the slave is gone.
		select {
		case <-ended:
			_ = p.master.Close()
		case <-time.After(waitLimit):
			t.Error("a process still holds the pseudo-terminal")
		}
	})
	// With IXANY any key would resume stopped output, which would hide
	// whether the code under test resumes it.
	s := p.Settings(t)
	s.Iflag &^= syscall.IXANY
	p.SetSettings(t, s)
	p.SetSize(t, startColumns, startRows)
	return p
}

// collect keeps what programs write to the terminal until it is closed.
func (p *PTY) collect() {
	buf := make([]byte, readSize)
	for {
		n, err := p.master.Read(buf)
		p.mu.Lock()
		p.output.Write(buf[:n])
		p.mu.Unlock()
		if err != nil {
			return
		}
	}
}

// Type sends keys as if a person typed them.
func (p *PTY) Type(t *testing.T, keys string) {
	t.Helper()
	if _, err := p.master.WriteString(keys); err != nil {
		t.Fatalf("type %q: %v", keys, err)
	}
}

// Output is everything written to the terminal so far.
func (p *PTY) Output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.output.String()
}

// WaitOutput waits until the output holds want.
func (p *PTY) WaitOutput(t *testing.T, want string) {
	t.Helper()
	WaitFor(t, "output "+want, func() bool { return strings.Contains(p.Output(), want) })
}

// WaitInput waits until input a program can read has arrived.
func (p *PTY) WaitInput(t *testing.T) {
	t.Helper()
	WaitFor(t, "input", func() bool { return p.InputWaiting(t) > 0 })
}

// InputWaiting is the number of bytes a program could read now.
func (p *PTY) InputWaiting(t *testing.T) int {
	t.Helper()
	var n int32
	control(t, p.Slave, requestInputWaiting, unsafe.Pointer(&n)) //nolint:gosec // the OS fills an int for this request
	return int(n)
}

// Settings reads the terminal's settings, which compare with ==.
func (p *PTY) Settings(t *testing.T) syscall.Termios {
	t.Helper()
	var s syscall.Termios
	control(t, p.Slave, requestGetSettings, unsafe.Pointer(&s)) //nolint:gosec // the OS fills a Termios for this request
	return s
}

// SetSettings changes the terminal's settings, as stty does.
func (p *PTY) SetSettings(t *testing.T, s syscall.Termios) {
	t.Helper()
	control(t, p.Slave, requestSetSettings, unsafe.Pointer(&s)) //nolint:gosec // the OS reads a Termios for this request
}

// SetSize changes the size, as resizing the window does.
func (p *PTY) SetSize(t *testing.T, columns, rows uint16) {
	t.Helper()
	w := struct{ rows, columns, x, y uint16 }{rows: rows, columns: columns}
	control(t, p.Slave, syscall.TIOCSWINSZ, unsafe.Pointer(&w)) //nolint:gosec // w has the layout of the OS's winsize
}

// WaitFor waits until done reports true, and fails the test when it does not.
func WaitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(waitLimit); time.Now().Before(end); time.Sleep(pollInterval) {
		if done() {
			return
		}
	}
	t.Fatalf("waited %v for %s", waitLimit, what)
}

// control makes one terminal request and fails the test when it fails.
// Contract: arg points to the type the OS defines for request.
func control(t *testing.T, f *os.File, request uintptr, arg unsafe.Pointer) {
	t.Helper()
	if err := ioctl(f.Fd(), request, arg); err != nil {
		t.Fatalf("terminal request %#x: %v", request, err)
	}
}

func ioctl(fd, request uintptr, arg unsafe.Pointer) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg)); errno != 0 {
		return errno
	}
	return nil
}
