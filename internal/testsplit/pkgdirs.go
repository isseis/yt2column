package testsplit

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ErrPackageDirs is wrapped by every ParsePackageDirs and ComputePackageDirs
// failure.
var ErrPackageDirs = errors.New("testsplit: malformed package directory list")

// pkgDirsLimits holds the bounds a package directory list file must stay
// within. Tests replace them to reach a bound with a small input.
type pkgDirsLimits struct {
	maxBytes int
}

// defaultMaxPkgDirsBytes bounds each list file. It matches the bound ciskip
// already puts on its --dep-dirs file; today's lists take a few KiB.
const defaultMaxPkgDirsBytes = 64 << 10

// defaultPkgDirsLimits returns the production bounds.
func defaultPkgDirsLimits() pkgDirsLimits {
	return pkgDirsLimits{maxBytes: defaultMaxPkgDirsBytes}
}

// ParsePackageDirs validates the two list files MarshalHead and
// MarshalDeleted write, head for the HEAD package directories and deleted for
// the deleted ones, and returns them as a PackageDirs.
//
// Contract: a list that breaks a rule below is rejected, never repaired; the
// lines need not be sorted, and a directory in both lists is read as deleted
// (rule R3 comes first). Each list is at most
// 64 KiB, holds no NUL and no CR, is empty or ends in a newline, and has one
// directory per line: relative to the repository root, ending in "/", with no
// empty, ".", or ".." element, and never twice. The HEAD list is not empty;
// the deleted list may be.
func ParsePackageDirs(head, deleted []byte) (PackageDirs, error) {
	return parsePackageDirs(head, deleted, defaultPkgDirsLimits())
}

func parsePackageDirs(head, deleted []byte, limits pkgDirsLimits) (PackageDirs, error) {
	headDirs, err := parseDirList(head, limits)
	if err != nil {
		return PackageDirs{}, fmt.Errorf("HEAD list: %w", err)
	}
	if len(headDirs) == 0 {
		return PackageDirs{}, fmt.Errorf("%w: HEAD list is empty", ErrPackageDirs)
	}
	deletedDirs, err := parseDirList(deleted, limits)
	if err != nil {
		return PackageDirs{}, fmt.Errorf("deleted list: %w", err)
	}
	return newPackageDirs(headDirs, deletedDirs)
}

// parseDirList splits one list file into its lines after the checks that
// apply to the file as a whole. Each line is checked by newPackageDirs,
// which also rejects NUL and CR.
func parseDirList(data []byte, limits pkgDirsLimits) ([]string, error) {
	switch {
	case len(data) > limits.maxBytes:
		return nil, fmt.Errorf("%w: %d bytes exceed the %d-byte limit", ErrPackageDirs, len(data), limits.maxBytes)
	case len(data) == 0:
		return nil, nil
	case data[len(data)-1] != '\n':
		return nil, fmt.Errorf("%w: last line has no newline", ErrPackageDirs)
	}
	return strings.Split(string(data[:len(data)-1]), "\n"), nil
}

// newPackageDirs checks every directory and returns the two sets. It is the
// only constructor of PackageDirs.
func newPackageDirs(head, deleted []string) (PackageDirs, error) {
	headSet, err := dirSet(head)
	if err != nil {
		return PackageDirs{}, err
	}
	deletedSet, err := dirSet(deleted)
	if err != nil {
		return PackageDirs{}, err
	}
	return PackageDirs{head: headSet, deleted: deletedSet, valid: true}, nil
}

// dirSet checks each directory's form and that none repeats.
func dirSet(dirs []string) (map[string]struct{}, error) {
	set := make(map[string]struct{}, len(dirs))
	for _, dir := range dirs {
		if err := checkDir(dir); err != nil {
			return nil, err
		}
		if _, dup := set[dir]; dup {
			return nil, fmt.Errorf("%w: %q appears twice", ErrPackageDirs, dir)
		}
		set[dir] = struct{}{}
	}
	return set, nil
}

// checkDir checks one directory: relative, ending in "/", free of the bytes
// that would break a list line (newline, CR, NUL), and made of non-empty
// elements other than "." and "..".
func checkDir(dir string) error {
	if strings.ContainsAny(dir, "\n\r\x00") {
		return fmt.Errorf("%w: %q holds a newline, CR, or NUL byte", ErrPackageDirs, dir)
	}
	if !strings.HasSuffix(dir, "/") || strings.HasPrefix(dir, "/") {
		return fmt.Errorf("%w: %q is not a relative directory ending in /", ErrPackageDirs, dir)
	}
	for elem := range strings.SplitSeq(strings.TrimSuffix(dir, "/"), "/") {
		if elem == "" || elem == "." || elem == ".." {
			return fmt.Errorf("%w: %q has an empty, \".\", or \"..\" element", ErrPackageDirs, dir)
		}
	}
	return nil
}

// MarshalHead returns the HEAD list file: one directory per line, sorted.
func (d PackageDirs) MarshalHead() []byte { return marshalDirs(d.head) }

// MarshalDeleted returns the deleted list file: one directory per line,
// sorted, and empty when the change deleted no package.
func (d PackageDirs) MarshalDeleted() []byte { return marshalDirs(d.deleted) }

// marshalDirs writes dirs sorted, so the same input always gives the same
// file.
func marshalDirs(dirs map[string]struct{}) []byte {
	var buf bytes.Buffer
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		buf.WriteString(dir)
		buf.WriteByte('\n')
	}
	return buf.Bytes()
}

// ComputePackageDirs returns the package directories from the HEAD package
// directories (as go list found them, relative and ending in "/") and the
// file paths of the tree before the change (as git ls-tree -r --name-only
// prints them).
//
// Contract: a directory is deleted when a .go file sits directly in it in the
// base tree, no element of it starts with "." or "_" or is "testdata" (Go
// never builds such a directory as a package), and it is not a HEAD package
// directory. This can count a directory that never was a package, which only
// runs both jobs for its files. An empty HEAD list fails, as ParsePackageDirs
// would reject it. A .go file at the repository root fails,
// because the root cannot be written as a directory line.
func ComputePackageDirs(head, baseTree []string) (PackageDirs, error) {
	if len(head) == 0 {
		return PackageDirs{}, fmt.Errorf("%w: no HEAD package directory", ErrPackageDirs)
	}
	headSet := toSet(head)
	deleted := make(map[string]struct{})
	for _, file := range baseTree {
		if !strings.HasSuffix(file, ".go") {
			continue
		}
		slash := strings.LastIndexByte(file, '/')
		if slash < 0 {
			return PackageDirs{}, fmt.Errorf("%w: %q is a Go file at the repository root", ErrPackageDirs, file)
		}
		dir := file[:slash+1]
		if ignoredByGo(dir) {
			continue
		}
		if _, ok := headSet[dir]; !ok {
			deleted[dir] = struct{}{}
		}
	}
	return newPackageDirs(slices.Sorted(maps.Keys(headSet)), slices.Sorted(maps.Keys(deleted)))
}

// ignoredByGo reports whether go never treats dir as a package directory:
// an element starts with "." or "_", or is "testdata".
func ignoredByGo(dir string) bool {
	for elem := range strings.SplitSeq(strings.TrimSuffix(dir, "/"), "/") {
		if strings.HasPrefix(elem, ".") || strings.HasPrefix(elem, "_") || elem == "testdata" {
			return true
		}
	}
	return false
}
