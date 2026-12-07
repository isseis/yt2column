//go:build linux

package chief

import "os"

// defaultParentReader returns the OS's parent table reader: on Linux, /proc,
// read without running a command, so it works where ps is missing or is
// busybox's.
func defaultParentReader(Commands) parentReader {
	return procParents(os.DirFS("/proc"))
}
