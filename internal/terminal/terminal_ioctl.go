//go:build darwin || (linux && (amd64 || arm64))

package terminal

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// settings are the terminal's settings as the OS holds them.
type settings = syscall.Termios

// keyWaitTenths is how long a read with no input waits, in the tenths of a
// second VTIME counts.
const keyWaitTenths = 1

// ioctl passes the OS a pointer to the value a request reads or writes.
// Contract: arg points to the type the OS defines for request.
func ioctl(fd, request uintptr, arg unsafe.Pointer) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg)); errno != 0 {
		return errno
	}
	return nil
}

// ioctlValue passes the OS a request whose argument is a number or nothing.
func ioctlValue(fd, request, arg uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, arg); errno != 0 {
		return errno
	}
	return nil
}

// readSettings reads a terminal's settings. Only a terminal has them, so any
// failure is ErrNotTerminal along with the OS's error.
func readSettings(fd uintptr) (settings, error) {
	var s settings
	if err := ioctl(fd, requestGetSettings, unsafe.Pointer(&s)); err != nil { //nolint:gosec // the OS fills a Termios for this request
		return settings{}, fmt.Errorf("%w: %w", ErrNotTerminal, err)
	}
	// Not a setting but the effect of a Ctrl-O typed earlier. Putting it back
	// would hide everything written after Restore.
	s.Lflag &^= outputDiscarded
	return s, nil
}

// writeSettings changes the settings at once. It uses the request that does
// not wait for output, because a terminal nobody reads would block it forever.
func writeSettings(fd uintptr, s settings) error {
	return ioctl(fd, requestSetSettings, unsafe.Pointer(&s)) //nolint:gosec // the OS reads a Termios for this request
}

// keySettings derives the single-key settings from saved.
//   - ICANON and ECHO off: keys arrive without a line end and are not shown.
//   - ECHONL off: on macOS it shows a line end even without ICANON.
//   - IXON off: Ctrl-S arrives as a key instead of stopping the output.
//   - IEXTEN off: on macOS it lets Ctrl-O discard the output, and Ctrl-V hide
//     the next key, a Ctrl-C included.
//   - ISIG stays, so Ctrl-C, Ctrl-Z, and Ctrl-\ still send their signals.
//   - VMIN 0 with VTIME: a read returns when keys arrive or the time is up.
func keySettings(saved settings) settings {
	s := saved
	s.Lflag &^= syscall.ICANON | syscall.ECHO | syscall.ECHONL | syscall.IEXTEN
	s.Iflag &^= syscall.IXON
	s.Cc[syscall.VMIN] = 0
	s.Cc[syscall.VTIME] = keyWaitTenths
	return s
}

// readInput reads once. A signal that interrupts the read is no input.
func readInput(fd uintptr, p []byte) (int, error) {
	n, err := syscall.Read(int(fd), p) //nolint:gosec // a file descriptor fits an int
	if errors.Is(err, syscall.EINTR) {
		return 0, nil
	}
	return max(n, 0), err
}

// readSize reads the size the terminal reports.
func readSize(fd uintptr) (Size, error) {
	// The fields the OS defines: rows, columns, and two pixel counts.
	var w struct{ rows, columns, _, _ uint16 }
	if err := ioctl(fd, syscall.TIOCGWINSZ, unsafe.Pointer(&w)); err != nil { //nolint:gosec // w has the layout of the OS's winsize
		return Size{}, err
	}
	return Size{Columns: int(w.columns), Rows: int(w.rows)}, nil
}

// readForegroundGroup reads the foreground process group.
func readForegroundGroup(fd uintptr) (int, error) {
	var group int32
	if err := ioctl(fd, syscall.TIOCGPGRP, unsafe.Pointer(&group)); err != nil { //nolint:gosec // the OS fills a pid_t, 32 bits on both systems
		return 0, err
	}
	return int(group), nil
}
