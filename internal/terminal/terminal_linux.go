//go:build amd64 || arm64

package terminal

// The requests of <asm-generic/ioctls.h> and their arguments, which amd64 and
// arm64 share. The syscall package does not define them for every
// architecture.
const (
	requestGetSettings = 0x5401 // TCGETS
	requestSetSettings = 0x5402 // TCSETS
	requestFlow        = 0x540a // TCXONC
	requestFlush       = 0x540b // TCFLSH
	flowResume         = 1      // TCOON
	flushInput         = 0      // TCIFLUSH
	outputDiscarded    = 0      // Linux does not discard output on Ctrl-O
)

// resumeOutput resumes output stopped by tcflow. Output stopped by Ctrl-S
// resumes when IXON is turned off.
func resumeOutput(fd uintptr) error {
	return ioctlValue(fd, requestFlow, flowResume)
}

// discardInput drops the input that has arrived and was not read.
func discardInput(fd uintptr) error {
	return ioctlValue(fd, requestFlush, flushInput)
}
