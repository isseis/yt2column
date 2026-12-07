package fixprguard

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
)

// relayBuildDir is the work-tree-relative directory of the handoff files.
// git ignores it.
const relayBuildDir = "build"

// relayFileMode is the mode of a file the relay subcommands create.
const relayFileMode = 0o600

// relayBuildDirMode is the mode of build/ when relay-prompt creates it.
const relayBuildDirMode = 0o755

// relayTempRandBytes is the randomness in a temporary file's name.
const relayTempRandBytes = 8

// errRelayFile reports a handoff file operation that failed for a reason
// other than a missing file or a file that is not a regular file (a
// permission, a full disk). It names the rule only, never a path.
var errRelayFile = errors.New("handoff file operation failed")

// openBuildDir opens build/ under dir as an os.Root without following a
// symbolic link, so every later name is opened inside the directory that was
// checked. build/ is first opened with O_DIRECTORY|O_NOFOLLOW, which fails on
// a link and on anything that is not a directory; os.OpenRoot then opens the
// same name, and the two must be the same file, so a directory or link
// swapped in between the two opens is refused. os.OpenRoot follows a link and
// opens with blocking, so a FIFO swapped in there can make it wait; it never
// passes the comparison. With create, a missing build/ is created first
// (os.Mkdir does not follow a link at the name: one there makes it fail).
// Contract: a missing build/ is ErrMissingFile (without create); build/ that
// is a link or not a directory is ErrNotRegular; any other failure is
// errRelayFile.
func openBuildDir(dir WorktreeDir, create bool) (*os.Root, error) {
	name := dir.joinName(relayBuildDir)
	f, err := openDirNoFollow(name)
	if errors.Is(err, ErrMissingFile) && create {
		if err := os.Mkdir(name, relayBuildDirMode); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("%w: create build directory", errRelayFile)
		}
		f, err = openDirNoFollow(name)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	root, err := os.OpenRoot(name)
	if err != nil {
		return nil, fmt.Errorf("%w: open build directory", errRelayFile)
	}
	opened, errOpened := f.Stat()
	rooted, errRooted := root.Stat(".")
	if errOpened != nil || errRooted != nil || !os.SameFile(opened, rooted) {
		_ = root.Close()
		return nil, fmt.Errorf("%w: build directory changed while opened", ErrNotRegular)
	}
	return root, nil
}

// openDirNoFollow opens name as a directory without following a link at its
// last element and without blocking.
func openDirNoFollow(name string) (*os.File, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) //nolint:gosec // the build directory of the work tree the tool guards, opened without following a link
	switch {
	case err == nil:
		return f, nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%w: build directory", ErrMissingFile)
	case errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.ENOTDIR):
		return nil, fmt.Errorf("%w: build directory is not a directory", ErrNotRegular)
	default:
		return nil, fmt.Errorf("%w: open build directory", errRelayFile)
	}
}

// writeBuildFile puts content at name in root without replacing anything
// already there: it creates a temporary file of a random name exclusively,
// writes it, links it to name, and removes the temporary name, so a file or a
// link at name (one placed there before or during the write) makes it fail
// instead of being replaced or followed. The temporary name is removed on
// every path. Contract: a name that already exists is ErrNotRegular; any
// other failure is errRelayFile.
func writeBuildFile(root *os.Root, name string, content []byte, rand io.Reader) (err error) {
	buf := make([]byte, relayTempRandBytes)
	if _, err := io.ReadFull(rand, buf); err != nil {
		return fmt.Errorf("%w: temporary name", errRelayFile)
	}
	temp := "." + name + "." + hex.EncodeToString(buf) + ".tmp"
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, relayFileMode)
	if err != nil {
		return fmt.Errorf("%w: create temporary file", errRelayFile)
	}
	defer func() { _ = root.Remove(temp) }()
	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("%w: write temporary file", errRelayFile)
	}
	if err := root.Link(temp, name); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%w: handoff file name already taken", ErrNotRegular)
		}
		return fmt.Errorf("%w: link handoff file", errRelayFile)
	}
	return nil
}

// readBuildFile reads name in root, at most limit+1 bytes, so the caller can
// tell a file over limit from one at it. The name's last element must not be
// a link: the type is checked with Lstat, the file is opened without blocking,
// and the opened file must be the one Lstat saw and a regular file, so a link
// or a FIFO swapped in between the two is refused rather than read.
// Contract: a missing name is ErrMissingFile; a link, a directory, a FIFO, or
// a file that changed between the check and the open is ErrNotRegular; any
// other failure is errRelayFile.
func readBuildFile(root *os.Root, name string, limit int64) ([]byte, error) {
	seen, err := root.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%w: handoff file", ErrMissingFile)
	case err != nil:
		return nil, fmt.Errorf("%w: stat handoff file", errRelayFile)
	case !seen.Mode().IsRegular():
		return nil, fmt.Errorf("%w: handoff file is not a regular file", ErrNotRegular)
	}
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("%w: handoff file", ErrMissingFile)
	case errors.Is(err, syscall.ELOOP):
		return nil, fmt.Errorf("%w: handoff file is not a regular file", ErrNotRegular)
	case err != nil:
		return nil, fmt.Errorf("%w: open handoff file", errRelayFile)
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(seen, opened) {
		return nil, fmt.Errorf("%w: handoff file changed while opened", ErrNotRegular)
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read handoff file", errRelayFile)
	}
	return data, nil
}

// createNewFile creates the file at path, which must not exist, and writes
// content to it. The open uses O_CREATE|O_EXCL, which never follows a link
// at path, so a file or a link placed there fails the call rather than being
// written through. A failed write removes the file. Contract: a path that
// already exists is ErrNotRegular; any other failure is errRelayFile.
func createNewFile(path string, content []byte) (err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, relayFileMode) //nolint:gosec // a new file at the path the session names in its scratchpad, created exclusively
	switch {
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("%w: output file already exists", ErrNotRegular)
	case err != nil:
		return fmt.Errorf("%w: create output file", errRelayFile)
	}
	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path) //nolint:gosec // the file this call created
		return fmt.Errorf("%w: write output file", errRelayFile)
	}
	return nil
}
