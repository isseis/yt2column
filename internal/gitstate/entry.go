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
	"syscall"
)

const (
	// permRadix formats Unix permission bits in octal.
	permRadix = 8

	entryAbsent     = "absent"
	entryLink       = "link"
	entryUnresolved = "unresolved"
)

// InfoFile names one of the five files git reads below the git directories.
// The zero value is not a valid InfoFile.
type InfoFile int

const (
	// InfoExclude is the per-repository ignore file (info/exclude).
	InfoExclude InfoFile = iota + 1
	// InfoAttributes is the per-repository attributes file (info/attributes).
	InfoAttributes
	// InfoSparseCheckout is the per-worktree sparse-checkout file (info/sparse-checkout).
	InfoSparseCheckout
	// InfoGrafts is the per-repository grafts file (info/grafts).
	InfoGrafts
	// InfoShallow is the per-repository shallow file (shallow).
	InfoShallow
)

// InfoFiles lists the five info files in the order InfoDigest records them.
func InfoFiles() []InfoFile {
	return []InfoFile{
		InfoExclude,
		InfoAttributes,
		InfoSparseCheckout,
		InfoGrafts,
		InfoShallow,
	}
}

// Path returns where git rev-parse --git-path puts f for d as Locate resolved
// it (LF-only trimming and lexical commondir join), with no GIT_* variable
// set: info/sparse-checkout in the per-worktree git directory, and the other
// four in the common git directory. Callers that must agree with git even for
// symlinked gitdir targets or CRLF metadata files cross-check against git
// rev-parse --git-path. Path fails on the zero Dirs and on an InfoFile that
// InfoFiles does not list.
func (d Dirs) Path(f InfoFile) (string, error) {
	if !d.usable() {
		return "", fmt.Errorf("%w: zero Dirs", ErrRead)
	}
	switch f {
	case InfoExclude:
		return filepath.Join(d.commonDir, "info", "exclude"), nil
	case InfoAttributes:
		return filepath.Join(d.commonDir, "info", "attributes"), nil
	case InfoSparseCheckout:
		return filepath.Join(d.gitDir, "info", "sparse-checkout"), nil
	case InfoGrafts:
		return filepath.Join(d.commonDir, "info", "grafts"), nil
	case InfoShallow:
		return filepath.Join(d.commonDir, "shallow"), nil
	default:
		return "", fmt.Errorf("%w: unknown InfoFile", ErrRead)
	}
}

// Kind is what a path holds after following a symbolic link. The zero value
// is not a valid Kind.
type Kind int

const (
	// KindAbsent means nothing exists at the path, or a parent element is not
	// a directory.
	KindAbsent Kind = iota + 1
	// KindUnresolved means a symbolic link resolves to nothing, loops, or
	// crosses a non-directory element.
	KindUnresolved
	// KindRegular means a regular file.
	KindRegular
	// KindDirectory means a directory.
	KindDirectory
	// KindOther means a FIFO, socket, or device file.
	KindOther
)

// Entry describes what WriteEntry found at a path.
type Entry struct {
	isLink   bool
	resolved Kind
}

// IsLink reports whether the path itself is a symbolic link.
func (e Entry) IsLink() bool { return e.isLink }

// Resolved returns what the path holds, a symbolic link followed: KindAbsent
// for nothing there, KindUnresolved for a link that resolves to nothing. The
// zero Entry returns the zero Kind, which is no valid Kind.
func (e Entry) Resolved() Kind { return e.resolved }

func isAbsentErr(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

func isUnresolvedErr(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENOTDIR)
}

func formatPerm(mode fs.FileMode) string {
	return strconv.FormatUint(uint64(mode.Perm()), permRadix)
}

// readRegularDigest opens name without blocking, verifies it is a regular
// file, and returns its type string, 9-bit octal permissions from the opened
// descriptor, and hex SHA-256 content digest.
func readRegularDigest(name string, follow bool) (typeStr, permStr, sum string, err error) {
	f, info, err := openRegularInfo(name, follow)
	if err != nil {
		if errors.Is(err, ErrNotRegular) {
			return "", "", "", ErrNotRegular
		}
		return "", "", "", ErrRead
	}
	defer func() { _ = f.Close() }()
	fh := sha256.New()
	if _, err := io.Copy(fh, f); err != nil {
		return "", "", "", ErrRead
	}
	return info.Mode().Type().String(), formatPerm(info.Mode()), hex.EncodeToString(fh.Sum(nil)), nil
}

// WriteEntry writes the record of the entry at name into h: absence (including
// ENOTDIR), or type, 9-bit permissions, and for a regular file its SHA-256
// content read without blocking; for a symbolic link it records "link", the
// link text, and the resolved target's record (or "unresolved" on ENOENT,
// ELOOP, or ENOTDIR). Metadata such as mtime, owner, size, and link count are
// never recorded. On error nothing is written to h.
func WriteEntry(h hash.Hash, name string) (Entry, error) {
	info, err := os.Lstat(name)
	if err != nil {
		if isAbsentErr(err) {
			WriteField(h, entryAbsent)
			return Entry{resolved: KindAbsent}, nil
		}
		return Entry{}, ErrRead
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return writeLinkEntry(h, name)
	}
	switch {
	case info.Mode().IsRegular():
		typeStr, permStr, sum, err := readRegularDigest(name, false)
		if err != nil {
			return Entry{}, err
		}
		WriteField(h, typeStr)
		WriteField(h, permStr)
		WriteField(h, sum)
		return Entry{resolved: KindRegular}, nil
	case info.IsDir():
		WriteField(h, info.Mode().Type().String())
		WriteField(h, formatPerm(info.Mode()))
		return Entry{resolved: KindDirectory}, nil
	default:
		// FIFO, socket, or device: never open it, record type and permissions only.
		WriteField(h, info.Mode().Type().String())
		WriteField(h, formatPerm(info.Mode()))
		return Entry{resolved: KindOther}, nil
	}
}

func writeLinkEntry(h hash.Hash, name string) (Entry, error) {
	target, err := os.Readlink(name)
	if err != nil {
		return Entry{}, ErrRead
	}
	targetInfo, err := os.Stat(name)
	if err != nil {
		if isUnresolvedErr(err) {
			WriteField(h, entryLink)
			WriteField(h, target)
			WriteField(h, entryUnresolved)
			return Entry{isLink: true, resolved: KindUnresolved}, nil
		}
		return Entry{}, ErrRead
	}
	switch {
	case targetInfo.Mode().IsRegular():
		typeStr, permStr, sum, err := readRegularDigest(name, true)
		if err != nil {
			return Entry{}, err
		}
		WriteField(h, entryLink)
		WriteField(h, target)
		WriteField(h, typeStr)
		WriteField(h, permStr)
		WriteField(h, sum)
		return Entry{isLink: true, resolved: KindRegular}, nil
	case targetInfo.IsDir():
		WriteField(h, entryLink)
		WriteField(h, target)
		WriteField(h, targetInfo.Mode().Type().String())
		WriteField(h, formatPerm(targetInfo.Mode()))
		return Entry{isLink: true, resolved: KindDirectory}, nil
	default:
		WriteField(h, entryLink)
		WriteField(h, target)
		WriteField(h, targetInfo.Mode().Type().String())
		WriteField(h, formatPerm(targetInfo.Mode()))
		return Entry{isLink: true, resolved: KindOther}, nil
	}
}

// InfoDigest records the five info files in InfoFiles order with WriteEntry
// and returns the hex SHA-256 digest together with the Entry found at each
// path, so callers with stricter kind rules can inspect them without reading
// the files again. It fails on the zero Dirs.
func InfoDigest(d Dirs) (string, []Entry, error) {
	if !d.usable() {
		return "", nil, fmt.Errorf("%w: zero Dirs", ErrRead)
	}
	files := InfoFiles()
	entries := make([]Entry, 0, len(files))
	h := sha256.New()
	for _, f := range files {
		p, err := d.Path(f)
		if err != nil {
			return "", nil, err
		}
		entry, err := WriteEntry(h, p)
		if err != nil {
			return "", nil, err
		}
		entries = append(entries, entry)
	}
	return hex.EncodeToString(h.Sum(nil)), entries, nil
}

// trimTrailingSlashes drops trailing '/' characters while preserving "/" and
// leaving ".." components untouched so symlinks are not collapsed lexically.
func trimTrailingSlashes(p string) string {
	for len(p) > 1 && p[len(p)-1] == '/' {
		p = p[:len(p)-1]
	}
	return p
}

// DirDigest records root with WriteEntry and, when root is a directory (or a
// symbolic link to a directory and followRoot is true), walks every entry
// below it without following symbolic links, writing each slash-separated
// relative path and its WriteEntry record in lexical order into a per-call
// SHA-256 digest and writing that single digest field into h. Sealing each
// call into one field keeps consecutive DirDigest calls on a shared hash.Hash
// prefix-free and leaves h untouched on error.
func DirDigest(h hash.Hash, root string, followRoot bool) error {
	root = trimTrailingSlashes(root)
	dh := sha256.New()
	entry, err := WriteEntry(dh, root)
	if err != nil {
		return err
	}
	if entry.resolved == KindDirectory && (!entry.isLink || followRoot) {
		// Always resolve symlinks in root before walking: filepath.WalkDir
		// joins child names with filepath.Join, which lexically collapses
		// "link/.." segments and would otherwise read the wrong directory.
		walkRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			return ErrRead
		}
		err = filepath.WalkDir(walkRoot, func(name string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return ErrRead
			}
			if name == walkRoot {
				if !d.IsDir() {
					return ErrRead
				}
				return nil
			}
			rel, err := filepath.Rel(walkRoot, name)
			if err != nil {
				return ErrRead
			}
			WriteField(dh, filepath.ToSlash(rel))
			_, err = WriteEntry(dh, name)
			return err
		})
		if err != nil {
			return err
		}
	}
	WriteField(h, hex.EncodeToString(dh.Sum(nil)))
	return nil
}

// HooksDigest computes the SHA-256 digest of the hooks directory, following a
// symbolic link at dir itself but not below it.
func HooksDigest(dir string) (string, error) {
	h := sha256.New()
	if err := DirDigest(h, dir, true); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// operationNames are the files and directories of an operation in progress
// (a merge, a cherry-pick, a revert, a bisect, a rebase, a sequencer run) in
// the per-worktree git directory, in the order OpsDigest records them.
var operationNames = []string{
	"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG",
	"rebase-merge", "rebase-apply", "sequencer",
}

// OpsDigest records each operation-in-progress name of d's per-worktree git
// directory with DirDigest and returns the SHA-256 of the record. A link at
// the name is recorded as WriteEntry records a link: its text and its
// target's record, which for a regular file includes the content digest and
// for a directory only its type and permissions (the directory is not
// walked). A zero d is ErrRead; otherwise its error is DirDigest's.
func OpsDigest(d Dirs) (string, error) {
	if !d.usable() {
		return "", ErrRead
	}
	h := sha256.New()
	for _, name := range operationNames {
		WriteField(h, name)
		if err := DirDigest(h, filepath.Join(d.GitDir(), name), false); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
