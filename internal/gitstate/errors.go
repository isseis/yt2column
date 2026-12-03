package gitstate

import (
	"errors"
	"strconv"
)

// Sentinel errors. Callers match them with errors.Is and wrap them in their
// own words; none carries a path, a name, or a value read from a file.
var (
	// ErrRead reports a path that exists but cannot be read (permission,
	// I/O).
	ErrRead = errors.New("gitstate: cannot read")
	// ErrNotRegular reports a file that must be opened as a regular file and
	// is not one.
	ErrNotRegular = errors.New("gitstate: not a regular file")
	// ErrLocate reports a .git or commondir file that is missing or of
	// another shape; Locate returns it inside a *LocateError.
	ErrLocate = errors.New("gitstate: cannot locate the git directories")
	// ErrConfigList reports a git config --list -z output of another shape.
	ErrConfigList = errors.New("gitstate: config list of another shape")
	// ErrIgnoredListing reports a git ls-files --others --ignored output of
	// another shape.
	ErrIgnoredListing = errors.New("gitstate: ignored listing of another shape")
)

// LocateReason says which rule of Locate failed, so a caller can keep its own
// text for each without reading the message. The zero value is not a valid
// LocateReason.
type LocateReason int

const (
	// LocateNotTop means nothing named .git is at the top.
	LocateNotTop LocateReason = iota + 1
	// LocateReadGitFile means the .git file cannot be read, is too large, or is
	// not a regular file once opened.
	LocateReadGitFile
	// LocateGitFileShape means the .git file is not one "gitdir: <path>" line.
	LocateGitFileShape
	// LocateGitNotDirOrFile means .git is neither a directory nor a regular file.
	LocateGitNotDirOrFile
	// LocateReadCommondir means the commondir file exists but cannot be read, is
	// too large, or is not a regular file once opened.
	LocateReadCommondir
	// LocateCommondirShape means the commondir file is not one non-empty line.
	LocateCommondirShape
)

// String names the reason with a fixed word.
func (r LocateReason) String() string {
	switch r {
	case LocateNotTop:
		return "not-top"
	case LocateReadGitFile:
		return "read-git-file"
	case LocateGitFileShape:
		return "git-file-shape"
	case LocateGitNotDirOrFile:
		return "git-not-dir-or-file"
	case LocateReadCommondir:
		return "read-commondir"
	case LocateCommondirShape:
		return "commondir-shape"
	default:
		return "LocateReason(" + strconv.Itoa(int(r)) + ")"
	}
}

// LocateError is what Locate returns on failure; it matches ErrLocate.
type LocateError struct{ Reason LocateReason }

// Error names the rule that failed, never a path.
func (e *LocateError) Error() string { return ErrLocate.Error() + ": " + e.Reason.String() }

// Unwrap returns ErrLocate.
func (e *LocateError) Unwrap() error { return ErrLocate }
