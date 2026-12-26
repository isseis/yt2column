//go:build test

package terminaltestutil

import (
	"os"
	"strconv"
	"syscall"
	"testing"
	"unsafe"
)

// The requests of <asm-generic/ioctls.h>, as amd64 and arm64 use them.
const (
	requestGetSettings  = 0x5401 // TCGETS
	requestSetSettings  = 0x5402 // TCSETS
	requestInputWaiting = syscall.TIOCINQ
	requestFlow         = 0x540a // TCXONC, whose argument 0 is TCOOFF
	flowResume          = 1      // TCOON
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
	var locked int32
	control(t, master, syscall.TIOCSPTLCK, unsafe.Pointer(&locked)) //nolint:gosec // the OS reads an int for this request
	var number uint32
	control(t, master, syscall.TIOCGPTN, unsafe.Pointer(&number)) //nolint:gosec // the OS fills an unsigned int for this request
	return master, "/dev/pts/" + strconv.FormatUint(uint64(number), 10)
}

// StopOutput stops the terminal's output as tcflow does.
func (p *PTY) StopOutput(t *testing.T) {
	t.Helper()
	control(t, p.Slave, requestFlow, nil)
}

// ResumeOutput ends StopOutput.
func (p *PTY) ResumeOutput(t *testing.T) {
	t.Helper()
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, p.Slave.Fd(), requestFlow, flowResume); errno != 0 {
		t.Fatalf("resume the output: %v", errno)
	}
}
