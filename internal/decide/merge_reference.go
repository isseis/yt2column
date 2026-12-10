package decide

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/gitmerge"
)

const (
	// referenceBinaryProbe is how many leading bytes git looks at to tell a
	// binary file: one with a NUL among them.
	referenceBinaryProbe = 8000
	// maxReferenceFileBytes caps a PR-changed text file merge-reference
	// reads; a larger one fails the mode.
	maxReferenceFileBytes = 4 << 20
	mergeReferenceArgs    = 2
	adrNumberLen          = 4
)

// The directories whose documents main's side of a merge can change under
// the PR, and the forms their reference words take.
const (
	adrDirPrefix      = "docs/dev/adr/"
	tasksDirPrefix    = "docs/tasks/"
	commandsDirPrefix = ".claude/commands/"
)

// mergeReferenceResult is what merge-reference finds for one merge commit:
// the documents main's side changed, and the places, "<path>:<line>", of
// the PR-changed files that name one of them.
type mergeReferenceResult struct {
	changed []string
	places  []string
}

// prFile is one PR-changed text file as HEAD holds it: its path, the task
// directory it lies in ("" when none), and its content, whose lines are
// walked over one by one and never kept.
type prFile struct {
	path    string
	taskDir string
	content []byte
}

// rrMergeReference runs the merge-reference mode: MERGE, a confirmable
// merge commit of origin/main..HEAD that the merge driver refusal rules of
// internal/gitmerge pass, and HEAD.
func rrMergeReference(ctx context.Context, inv Invocation, args []string) (result string, err error) {
	if len(args) != mergeReferenceArgs {
		return "", fmt.Errorf("%w: merge-reference expects 2 arguments, got %d", errUsage, len(args))
	}
	merge, head := args[0], args[1]
	if !isHex40(merge) {
		return "", fmt.Errorf("%w: MERGE is not 40 hexadecimal characters", errUsage)
	}
	if !isHex40(head) {
		return "", fmt.Errorf("%w: HEAD is not 40 hexadecimal characters", errUsage)
	}
	slot := newBatchSlot(ctx, inv)
	defer slot.closeInto(&err)
	s, err := loadBranch(ctx, inv, slot, head, "")
	if err != nil {
		return "", err
	}
	if !s.inBranch(merge) {
		return "", fmt.Errorf("%w: MERGE is not a commit of origin/main..HEAD", errUsage)
	}
	ok, err := s.confirmable(ctx, merge)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%w: MERGE is not a confirmable merge commit", errUsage)
	}
	c, err := s.commit(ctx, merge)
	if err != nil {
		return "", err
	}
	base, ok := s.soleMergeBase(ctx, c.parents[0], c.parents[1])
	if !ok {
		return "", fmt.Errorf("%w: the parents of MERGE have other than one merge-base", errMergeRef)
	}
	if err := gitmerge.CheckMergeDrivers(ctx, s.g.run, base, c.parents[0], c.parents[1]); err != nil {
		return "", fmt.Errorf("%w: %w", errMergeRef, err)
	}
	res, err := s.mergeReference(ctx, base, c.parents[1])
	if err != nil {
		return "", err
	}
	var out strings.Builder
	out.WriteString("CHANGED " + strconv.Itoa(len(res.changed)) + "\n")
	for _, p := range res.changed {
		out.WriteString(p)
		out.WriteByte('\n')
	}
	out.WriteString("PLACES " + strconv.Itoa(len(res.places)) + "\n")
	for _, p := range res.places {
		out.WriteString(p)
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// mergeReference finds, for a merge whose main side is theirs with the
// merge-base base, the documents main's side changed (the paths of base to
// theirs under docs/dev/adr/, docs/tasks/, and .claude/commands/) and the
// lines of the PR-changed files (the merge-base of origin/main and HEAD to
// HEAD) that name one of them by a reference word (referenceWords). It
// reads only object contents: no line's text leaves the function, only its
// path and number. Contract: the PR-changed files are read and checked even
// when main's side changed no document; a PR-changed file whose first 8000
// bytes hold a NUL is skipped whatever its size; any other one over 4 MiB,
// and a path with a control character, fail it (errMergeRef).
func (s *rrState) mergeReference(ctx context.Context, base, theirs string) (mergeReferenceResult, error) {
	out, err := s.g.run(ctx, append(append([]string{}, diffTreeArgs...), "-z", "--name-only", base, theirs)...)
	if err != nil {
		return mergeReferenceResult{}, fmt.Errorf("%w: git diff-tree failed", errGit)
	}
	var res mergeReferenceResult
	type doc struct {
		words   [][]byte
		taskDir string
		bare    []byte
	}
	var docs []doc
	for _, raw := range splitNullTerminated(out) {
		p := string(raw)
		if !printablePath(p) {
			return mergeReferenceResult{}, fmt.Errorf("%w: a changed path holds a control character", errMergeRef)
		}
		words, taskDir, bare, ok := referenceWords(p)
		if !ok {
			continue
		}
		res.changed = append(res.changed, p)
		docs = append(docs, doc{words: words, taskDir: taskDir, bare: bare})
	}
	files, err := s.prChangedFiles(ctx)
	if err != nil {
		return mergeReferenceResult{}, err
	}
	if len(docs) == 0 {
		return res, nil
	}
	for _, f := range files {
		line := 0
		for text := range bytes.SplitSeq(f.content, []byte("\n")) {
			line++
			hit := false
			for _, d := range docs {
				if anyWord(text, d.words) || (d.bare != nil && f.taskDir == d.taskDir && hasWord(text, d.bare)) {
					hit = true
					break
				}
			}
			if hit {
				res.places = append(res.places, f.path+":"+strconv.Itoa(line))
			}
		}
	}
	return res, nil
}

// referenceWords returns the words that name the document at path, when
// path is under one of the three directories: the path itself; for a task
// document, its task directory's name (taskDir, which must start with four
// digits and "_"), and its bare file name (its last path element, at any
// depth below the task directory) as bare, which names it only in a file of
// the same task directory; for an ADR whose file name starts with
// four digits and "-", "ADR-<digits>" and the file name; for a command
// definition, the path below .claude/commands/. A bare four-digit number and
// any other bare file name are never words. ok is false for a path outside
// the three directories.
func referenceWords(path string) (words [][]byte, taskDir string, bare []byte, ok bool) {
	words = [][]byte{[]byte(path)}
	switch {
	case strings.HasPrefix(path, tasksDirPrefix):
		dir, file, nested := strings.Cut(strings.TrimPrefix(path, tasksDirPrefix), "/")
		if nested && isNumbered(dir, '_') {
			words = append(words, []byte(dir))
			taskDir = dir
			bare = []byte(file[strings.LastIndexByte(file, '/')+1:])
		}
	case strings.HasPrefix(path, adrDirPrefix):
		file := strings.TrimPrefix(path, adrDirPrefix)
		if !strings.Contains(file, "/") && isNumbered(file, '-') {
			words = append(words, []byte("ADR-"+file[:adrNumberLen]), []byte(file))
		}
	case strings.HasPrefix(path, commandsDirPrefix):
		words = append(words, []byte(strings.TrimPrefix(path, commandsDirPrefix)))
	default:
		return nil, "", nil, false
	}
	return words, taskDir, bare, true
}

// isNumbered reports whether name is four ASCII digits, sep, and at least
// one more byte.
func isNumbered(name string, sep byte) bool {
	if len(name) <= adrNumberLen+1 || name[adrNumberLen] != sep {
		return false
	}
	for i := range adrNumberLen {
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}
	return true
}

// prChangedFiles reads (once) the text files the PR changes: the paths of
// the merge-base of origin/main and HEAD to HEAD that HEAD holds as a blob,
// each with the task directory it lies in. A file's content is kept as it
// is; its lines are walked over when it is matched, not stored.
func (s *rrState) prChangedFiles(ctx context.Context) ([]prFile, error) {
	if s.prFiles != nil {
		return *s.prFiles, nil
	}
	out, err := s.g.run(ctx, append(append([]string{}, diffTreeArgs...), "-z", "--no-abbrev", s.mergeBase, s.head)...)
	if err != nil {
		return nil, fmt.Errorf("%w: git diff-tree failed", errGit)
	}
	entries := splitNullTerminated(out)
	if len(entries)%2 != 0 {
		return nil, fmt.Errorf("%w: git diff-tree printed another form", errGit)
	}
	files := []prFile{}
	for i := 0; i < len(entries); i += 2 {
		p := string(entries[i+1])
		blob, read, err := rawEntryBlob(entries[i])
		if err != nil {
			return nil, err
		}
		if !read {
			continue
		}
		if !printablePath(p) {
			return nil, fmt.Errorf("%w: a PR-changed path holds a control character", errMergeRef)
		}
		content, err := s.g.run(ctx, "cat-file", "blob", blob)
		if err != nil {
			return nil, fmt.Errorf("%w: cat-file blob %s: %w", errGit, blob, err)
		}
		if bytes.IndexByte(content[:min(len(content), referenceBinaryProbe)], 0) >= 0 {
			continue
		}
		if len(content) > maxReferenceFileBytes {
			return nil, fmt.Errorf("%w: %s is larger than 4 MiB", errMergeRef, p)
		}
		f := prFile{path: p, content: content}
		if dir, _, nested := strings.Cut(strings.TrimPrefix(p, tasksDirPrefix), "/"); strings.HasPrefix(p, tasksDirPrefix) && nested {
			f.taskDir = dir
		}
		files = append(files, f)
	}
	s.prFiles = &files
	return files, nil
}

// rawEntryBlob reads a raw diff-tree header,
// ":<mode> <mode> <oid> <oid> <status>", and returns the after side's blob
// when it is a file HEAD holds (a regular file, an executable, or a symbolic
// link); read is false for a deleted path and a submodule. Any other form
// fails.
func rawEntryBlob(meta []byte) (blob string, read bool, err error) {
	fields := strings.Split(string(meta), " ")
	const rawFields, afterMode, afterOID = 5, 1, 3
	if len(fields) != rawFields || !strings.HasPrefix(fields[0], ":") || !isHex40(fields[afterOID]) {
		return "", false, fmt.Errorf("%w: git diff-tree printed another form", errGit)
	}
	switch fields[afterMode] {
	case "100644", "100755", "120000":
		return fields[afterOID], true, nil
	case "000000", "160000":
		return "", false, nil
	default:
		return "", false, fmt.Errorf("%w: git diff-tree printed mode %s", errGit, fields[afterMode])
	}
}

// printablePath reports whether path holds no ASCII control character, so
// it can be printed as one output line.
func printablePath(path string) bool {
	for i := range len(path) {
		if path[i] < 0x20 || path[i] == 0x7f {
			return false
		}
	}
	return true
}

// isReferenceWordByte reports whether c continues a word: an ASCII letter
// or digit, "_", "-", or ".". Every other byte, and the edge of a line,
// delimits one.
func isReferenceWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'
}

// hasWord reports whether line holds word with a delimiter, or the line's
// edge, on each side.
func hasWord(line, word []byte) bool {
	for from := 0; from+len(word) <= len(line); {
		i := bytes.Index(line[from:], word)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(word)
		if (start == 0 || !isReferenceWordByte(line[start-1])) && (end == len(line) || !isReferenceWordByte(line[end])) {
			return true
		}
		from = start + 1
	}
	return false
}

// anyWord reports whether line holds any of words (hasWord).
func anyWord(line []byte, words [][]byte) bool {
	for _, w := range words {
		if hasWord(line, w) {
			return true
		}
	}
	return false
}
