//go:build test

package terminaltestutil

import (
	"bytes"
	"os"
	"syscall"
	"testing"
	"unsafe"
)

const (
	requestGetSettings  = syscall.TIOCGETA
	requestSetSettings  = syscall.TIOCSETA
	requestInputWaiting = 0x4004667f // FIONREAD
)

// openMaster makes a pseudo-terminal and returns its master side and the name
// of its slave side.
func openMaster(t *testing.T) (*os.File, string) {
	t.Helper()
	fd, err := syscall.Open("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("make a pseudo-terminal: %v", err)
	}
	master := os.NewFile(uintptr(fd), "/dev/ptmx")
	var name [128]byte                                                 // the size TIOCPTYGNAME fills
	control(t, master, syscall.TIOCPTYGRANT, nil)                      // grantpt
	control(t, master, syscall.TIOCPTYUNLK, nil)                       // unlockpt
	control(t, master, syscall.TIOCPTYGNAME, unsafe.Pointer(&name[0])) //nolint:gosec // the OS fills 128 bytes for this request
	text, _, _ := bytes.Cut(name[:], []byte{0})
	return master, string(text)
}

// StopOutput stops the terminal's output as tcflow does.
func (p *PTY) StopOutput(t *testing.T) {
	t.Helper()
	control(t, p.Slave, syscall.TIOCSTOP, nil)
}

// ResumeOutput ends StopOutput. On macOS the end of the terminal's session
// waits for its output, so stopped output must be resumed before the test ends.
func (p *PTY) ResumeOutput(t *testing.T) {
	t.Helper()
	control(t, p.Slave, syscall.TIOCSTART, nil)
}
