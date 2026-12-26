package terminal

import (
	"syscall"
	"unsafe"
)

const (
	requestGetSettings = syscall.TIOCGETA
	requestSetSettings = syscall.TIOCSETA
	// flushRead is FREAD of <sys/fcntl.h>: TIOCFLUSH drops the input queue.
	flushRead = 1
	// outputDiscarded is set while Ctrl-O discards the output.
	outputDiscarded = syscall.FLUSHO
)

// resumeOutput resumes output stopped by Ctrl-S or by tcflow.
func resumeOutput(fd uintptr) error {
	return ioctlValue(fd, syscall.TIOCSTART, 0)
}

// selectRead waits until a descriptor below n in set can be read.
func selectRead(n int, set *syscall.FdSet, timeout *syscall.Timeval) error {
	return syscall.Select(n, set, nil, nil, timeout)
}

// discardInput drops the input that has arrived and was not read.
func discardInput(fd uintptr) error {
	which := int32(flushRead)
	return ioctl(fd, syscall.TIOCFLUSH, unsafe.Pointer(&which)) //nolint:gosec // the OS reads an int for this request
}
