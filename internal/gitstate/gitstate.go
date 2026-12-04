// Package gitstate holds the reading of git state that the fixprguard guard
// tool and the decision tool's state check both use: where the git
// directories are, the records of paths written into a hash, the watch list
// of ignored files, and the strict reading of the git output whose shape
// both depend on. It decides only how a thing is read and recorded; what is
// compared, how far a walk goes, and what stops a tool stay with each tool.
//
// The package depends on the standard library alone and never starts a
// process: it reads files, never runs git, so a caller that must compare the
// configuration before launching any git can call it first.
package gitstate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// maxGitFileBytes bounds the .git file and the commondir file read while
// locating the git directories.
const maxGitFileBytes = 4096

// Dirs are the per-worktree git directory and the common one, located from
// the .git and commondir files alone, never by running git. They are the same
// unless a commondir file names another. The zero value is not usable: only
// Locate makes one.
type Dirs struct {
	gitDir    string
	commonDir string
}

// GitDir returns the per-worktree git directory as Locate found it: a .git
// directory, or a relative gitdir: path, joined with the top Locate was given,
// so relative when that top is; an absolute gitdir: path as it is, whatever
// the top.
func (d Dirs) GitDir() string { return d.gitDir }

// CommonDir returns the common git directory: GitDir when there is no
// commondir file, an absolute commondir path as it is, or a relative one
// joined with GitDir. So it can be absolute while GitDir is relative.
func (d Dirs) CommonDir() string { return d.commonDir }

func (d Dirs) usable() bool { return d.gitDir != "" && d.commonDir != "" }

// joinTop returns the path of a name relative to top. It does not clean the
// result, so the path opened is the one git would resolve; for the top "."
// it returns name unchanged without prepending "./".
func joinTop(top, name string) string {
	if top == "." {
		return name
	}
	return top + "/" + name
}

// Locate finds the git directories of the work tree whose top is top, from
// the files alone: a .git directory at top, or a .git file naming a linked
// worktree's directory (relative to top when it is not absolute); in either
// case a commondir file in it names the shared directory. The join with top is
// not cleaned; a relative commondir is joined with filepath.Join, which
// cleans it. top must not be empty: Locate does not check it, and an empty top
// names the root directory's .git. A failure is a *LocateError naming the
// rule only.
func Locate(top string) (Dirs, error) {
	gitPath := joinTop(top, ".git")
	info, err := os.Lstat(gitPath)
	if err != nil {
		return Dirs{}, &LocateError{Reason: LocateNotTop}
	}
	gitDir := gitPath
	switch {
	case info.IsDir():
	case info.Mode().IsRegular():
		content, err := readSmallFile(gitPath)
		if err != nil {
			return Dirs{}, &LocateError{Reason: LocateReadGitFile}
		}
		target, ok := strings.CutPrefix(strings.TrimSuffix(content, "\n"), "gitdir: ")
		if !ok || target == "" || strings.ContainsAny(target, "\n\x00") {
			return Dirs{}, &LocateError{Reason: LocateGitFileShape}
		}
		gitDir = target
		if !filepath.IsAbs(target) {
			gitDir = joinTop(top, target)
		}
	default:
		return Dirs{}, &LocateError{Reason: LocateGitNotDirOrFile}
	}
	dirs := Dirs{gitDir: gitDir, commonDir: gitDir}
	common, err := readSmallFile(filepath.Join(gitDir, "commondir"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return Dirs{}, &LocateError{Reason: LocateReadCommondir}
	default:
		common = strings.TrimSuffix(common, "\n")
		if common == "" || strings.ContainsAny(common, "\n\x00") {
			return Dirs{}, &LocateError{Reason: LocateCommondirShape}
		}
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitDir, common)
		}
		dirs.commonDir = common
	}
	return dirs, nil
}

// readSmallFile reads a regular file of at most maxGitFileBytes, following a
// link. A missing file keeps the OS's error, so a caller can tell it apart.
func readSmallFile(name string) (string, error) {
	f, err := OpenRegular(name, true)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxGitFileBytes+1))
	if err != nil {
		return "", ErrRead
	}
	if len(data) > maxGitFileBytes {
		return "", ErrRead
	}
	return string(data), nil
}

// OpenRegular opens name for reading without blocking and fails unless the
// opened file is a regular file, so a FIFO swapped in after an lstat cannot
// hang the caller. follow false refuses a symbolic link at the last element.
// A failure to open is the OS's error, unchanged; a file that is not a
// regular file once opened is ErrNotRegular, and one whose type cannot be read
// is ErrRead.
func OpenRegular(name string, follow bool) (*os.File, error) {
	f, _, err := openRegularInfo(name, follow)
	return f, err
}

// openRegularInfo is OpenRegular returning the opened file's FileInfo as well,
// so a caller that records both permission bits and content reads both from
// the opened descriptor rather than pairing an earlier lstat with later data.
func openRegularInfo(name string, follow bool) (*os.File, fs.FileInfo, error) {
	flags := os.O_RDONLY | syscall.O_NONBLOCK
	if !follow {
		flags |= syscall.O_NOFOLLOW
	}
	f, err := os.OpenFile(name, flags, 0) //nolint:gosec // the caller names the path: a file of a work tree or of its git directory it records, or a file it was given to read
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, ErrRead
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, ErrNotRegular
	}
	return f, info, nil
}

// WriteField writes one field into h, quoted and ended by a newline, so no
// field's text can move the boundary between two fields.
func WriteField(h hash.Hash, s string) {
	_, _ = h.Write([]byte(strconv.Quote(s)))
	_, _ = h.Write([]byte{'\n'})
}

// WriteEntryType writes a marker for a missing path, or the link target and
// the type of what is at the path, following a link ("dangling" when the link
// resolves to nothing). regular reports a regular file, whose content it
// does not write. Any other failure is ErrRead.
func WriteEntryType(h hash.Hash, name string) (regular bool, err error) {
	info, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		WriteField(h, "absent")
		return false, nil
	}
	if err != nil {
		return false, ErrRead
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(name)
		if err != nil {
			return false, ErrRead
		}
		WriteField(h, "link")
		WriteField(h, target)
		if info, err = os.Stat(name); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				WriteField(h, "dangling")
				return false, nil
			}
			return false, ErrRead
		}
	}
	WriteField(h, info.Mode().Type().String())
	return info.Mode().IsRegular(), nil
}

// LocationsDigest records where the git directories are, as absolute paths,
// and the type (never the content) of the repository and worktree
// configuration files, with WriteEntryType. Recording the locations means a
// .git or commondir file rewritten to point at a copy of the repository
// changes it; recording the type means a configuration file swapped for a
// FIFO, which could feed each git that opens it different content, changes
// it too. It fails on the zero Dirs.
func LocationsDigest(d Dirs) (string, error) {
	if !d.usable() {
		return "", fmt.Errorf("%w: zero Dirs", ErrRead)
	}
	h := sha256.New()
	for _, dir := range []string{d.gitDir, d.commonDir} {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", ErrRead
		}
		WriteField(h, abs)
	}
	for _, name := range []string{filepath.Join(d.commonDir, "config"), filepath.Join(d.gitDir, "config.worktree")} {
		if _, err := WriteEntryType(h, name); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
