//go:build test

// Package fastimporttest builds git fast-import streams for test fixtures.
//
// Limits: unlike git add -A, fast-import writes paths that .gitignore would
// ignore and stores entry bytes unconverted, without end-of-line conversion or
// clean/smudge filters. Callers whose tests rely on .gitignore, attributes,
// hooks, or work-tree state produced by git itself must use git directly.
// Built only with the test tag.
package fastimporttest

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const oidHexLen = 40

var (
	errInvalidInput = errors.New("fastimporttest: invalid input")
	errInvalidMarks = errors.New("fastimporttest: invalid marks")
)

// EntryKind is the kind of one path entry. The zero value is invalid, so an
// entry whose kind was not set is rejected.
type EntryKind int

const (
	// Regular writes a regular file (mode 100644) with Content as its bytes.
	Regular EntryKind = iota + 1
	// Symlink writes a symbolic link (mode 120000) with Content as its target.
	Symlink
	// Delete removes Path; Content must be empty.
	Delete
)

// Entry is one path change of a commit.
type Entry struct {
	Path    string
	Kind    EntryKind
	Content []byte
}

// Parent names one parent: a mark of the same stream, or the full object
// ID of a commit already in the repository. Exactly one is set.
type Parent struct {
	Mark int
	OID  string
}

// Commit is one commit of a fast-import stream. Mark 0 writes no mark.
// Parents lists the first parent first. When it is empty, Write writes a
// reset of Ref before the commit, so the commit is a root commit even when
// the stream has already written Ref.
// Message is written byte for byte. Author and Committer are
// "Name <email>" and are written as given, so each package keeps its
// identity.
type Commit struct {
	Ref       string
	Mark      int
	Parents   []Parent
	Author    string
	Committer string
	Message   []byte
	Time      int64
	Entries   []Entry
}

// Write appends c to buf as git fast-import commands. It returns an error
// for an entry of the zero kind, a parent with both or neither field set,
// or a path that is empty, holds NUL, starts with '/', or has an empty
// component. It does not check the other paths git refuses (a '.', '..',
// or '.git' component), so callers must not pass them: fast-import of git
// 2.50 stops on them, but an older git may write them into the tree.
//
// Invariant: validation completes before any bytes are appended to buf, so a
// failed Write leaves buf unchanged.
func Write(buf *bytes.Buffer, c Commit) error {
	if buf == nil {
		return fmt.Errorf("%w: nil buffer", errInvalidInput)
	}
	if err := validateHeaderField("ref", c.Ref); err != nil {
		return err
	}
	if c.Mark < 0 {
		return fmt.Errorf("%w: negative mark %d", errInvalidInput, c.Mark)
	}
	if c.Time < 0 {
		return fmt.Errorf("%w: negative timestamp %d", errInvalidInput, c.Time)
	}
	if err := validateHeaderField("author", c.Author); err != nil {
		return err
	}
	if err := validateHeaderField("committer", c.Committer); err != nil {
		return err
	}
	for i, p := range c.Parents {
		if err := validateParent(p); err != nil {
			return fmt.Errorf("parent %d: %w", i, err)
		}
	}
	for i, e := range c.Entries {
		if err := validateEntry(e); err != nil {
			return fmt.Errorf("entry %d: %w", i, err)
		}
	}

	if len(c.Parents) == 0 {
		fmt.Fprintf(buf, "reset %s\n", c.Ref)
	}
	fmt.Fprintf(buf, "commit %s\n", c.Ref)
	if c.Mark > 0 {
		fmt.Fprintf(buf, "mark :%d\n", c.Mark)
	}
	fmt.Fprintf(buf, "author %s %d +0000\n", c.Author, c.Time)
	fmt.Fprintf(buf, "committer %s %d +0000\n", c.Committer, c.Time)
	fmt.Fprintf(buf, "data %d\n", len(c.Message))
	buf.Write(c.Message)
	buf.WriteByte('\n')
	for i, p := range c.Parents {
		keyword := "merge"
		if i == 0 {
			keyword = "from"
		}
		fmt.Fprintf(buf, "%s %s\n", keyword, formatParent(p))
	}
	for _, e := range c.Entries {
		quoted := quotePath(e.Path)
		switch e.Kind {
		case Regular:
			fmt.Fprintf(buf, "M 100644 inline %s\ndata %d\n", quoted, len(e.Content))
			buf.Write(e.Content)
			buf.WriteByte('\n')
		case Symlink:
			fmt.Fprintf(buf, "M 120000 inline %s\ndata %d\n", quoted, len(e.Content))
			buf.Write(e.Content)
			buf.WriteByte('\n')
		case Delete:
			fmt.Fprintf(buf, "D %s\n", quoted)
		default:
			// Unreachable after validateEntry, kept fail-closed.
			return fmt.Errorf("%w: unsupported entry kind %d", errInvalidInput, e.Kind)
		}
	}
	return nil
}

// WriteReset appends a fast-import reset command pointing ref at from.
//
// Invariant: validation completes before any bytes are appended to buf.
func WriteReset(buf *bytes.Buffer, ref string, from Parent) error {
	if buf == nil {
		return fmt.Errorf("%w: nil buffer", errInvalidInput)
	}
	if err := validateHeaderField("ref", ref); err != nil {
		return err
	}
	if err := validateParent(from); err != nil {
		return fmt.Errorf("reset %s: %w", ref, err)
	}
	fmt.Fprintf(buf, "reset %s\nfrom %s\n", ref, formatParent(from))
	return nil
}

// ReadMarks reads a git fast-import --export-marks file and returns a map from
// mark number to 40-character lowercase hexadecimal object ID.
func ReadMarks(path string) (map[int]string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // marks file created in a test's temporary directory
	if err != nil {
		return nil, fmt.Errorf("fastimporttest: read marks: %w", err)
	}
	marks := make(map[int]string)
	raw := string(data)
	if raw == "" {
		return marks, nil
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(raw, "\n"), "\n") {
		if line == "" {
			return nil, fmt.Errorf("%w: empty line in marks file", errInvalidMarks)
		}
		rawMark, oid, ok := strings.Cut(line, " ")
		if !ok || !strings.HasPrefix(rawMark, ":") {
			return nil, fmt.Errorf("%w: malformed mark line %q", errInvalidMarks, line)
		}
		num, err := strconv.Atoi(rawMark[1:])
		if err != nil || num <= 0 {
			return nil, fmt.Errorf("%w: invalid mark number in %q", errInvalidMarks, line)
		}
		if !isFullOID(oid) {
			return nil, fmt.Errorf("%w: invalid object ID in %q", errInvalidMarks, line)
		}
		if _, dup := marks[num]; dup {
			return nil, fmt.Errorf("%w: duplicate mark :%d", errInvalidMarks, num)
		}
		marks[num] = oid
	}
	return marks, nil
}

func validateHeaderField(name, value string) error {
	if value == "" {
		return fmt.Errorf("%w: empty %s", errInvalidInput, name)
	}
	if strings.ContainsAny(value, "\x00\n\r") {
		return fmt.Errorf("%w: %s contains control newline or NUL", errInvalidInput, name)
	}
	return nil
}

func validateParent(p Parent) error {
	if p.Mark < 0 {
		return fmt.Errorf("%w: negative mark %d", errInvalidInput, p.Mark)
	}
	hasMark := p.Mark > 0
	hasOID := p.OID != ""
	if hasMark == hasOID {
		return fmt.Errorf("%w: exactly one of Mark or OID must be set", errInvalidInput)
	}
	if hasOID && (!isFullOID(p.OID) || strings.Trim(p.OID, "0") == "") {
		return fmt.Errorf("%w: invalid OID %q", errInvalidInput, p.OID)
	}
	return nil
}

func validateEntry(e Entry) error {
	if e.Path == "" {
		return fmt.Errorf("%w: empty path", errInvalidInput)
	}
	if strings.ContainsRune(e.Path, 0) {
		return fmt.Errorf("%w: path %q contains NUL", errInvalidInput, e.Path)
	}
	if strings.HasPrefix(e.Path, "/") {
		return fmt.Errorf("%w: path %q starts with /", errInvalidInput, e.Path)
	}
	for seg := range strings.SplitSeq(e.Path, "/") {
		if seg == "" {
			return fmt.Errorf("%w: path %q has an empty component", errInvalidInput, e.Path)
		}
	}
	switch e.Kind {
	case Regular, Symlink:
		return nil
	case Delete:
		if len(e.Content) > 0 {
			return fmt.Errorf("%w: delete entry %q must have empty content", errInvalidInput, e.Path)
		}
		return nil
	default:
		return fmt.Errorf("%w: invalid entry kind %d", errInvalidInput, e.Kind)
	}
}

func formatParent(p Parent) string {
	if p.Mark > 0 {
		return ":" + strconv.Itoa(p.Mark)
	}
	return p.OID
}

func isFullOID(s string) bool {
	if len(s) != oidHexLen {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// quotePath formats a slash-separated path as a C-quoted string for git
// fast-import, escaping \, ", and LF.
func quotePath(name string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := range len(name) {
		switch ch := name[i]; ch {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteByte(ch)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteByte(ch)
		}
	}
	b.WriteByte('"')
	return b.String()
}
