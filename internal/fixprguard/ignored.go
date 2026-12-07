package fixprguard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/gitstate"
)

// The watch list (gitstate.IsWatched) decides which ignored files are target
// files. It is kept apart from the deny list of the scope rules, which
// decides what a round may change, and shares only
// gitstate.GoBuildInputSuffixes with it. Which ignored files are listed, how
// far a walk goes, the caps, and the stop on a .git name below a watched
// top-level directory are this tool's rules and stay here.

// topDirGitNameErrs pairs each watched top-level directory
// (gitstate.WatchTopDirs) with the error returned when a .git entry is found
// below it outside a listed nested repository.
var topDirGitNameErrs = map[string]error{
	".claude": errClaudeGitName,
	".agents": errAgentsGitName,
}

// topDirGitNameErr returns the error for a .git entry below the watched
// top-level directory dir. A directory with no paired error still stops the
// pass, with the error for a directory that cannot be read.
func topDirGitNameErr(dir string) error {
	if err, ok := topDirGitNameErrs[dir]; ok {
		return err
	}
	return errReadIgnoredDir
}

// listIgnoredArgs lists every ignored file, NUL separated. Without
// --directory git names each file of an ignored directory, so a .go file
// inside one is a path of its own; only a nested repository stays one item,
// with a trailing "/". --exclude-standard reads every .gitignore,
// info/exclude, and core.excludesFile, so a file hidden by a new ignore rule
// is listed too. ls-files runs no hook.
var listIgnoredArgs = []string{"ls-files", "--others", "--ignored", "--exclude-standard", "-z"}

// targetLimits bounds one pass over the target files. Production passes
// defaultTargetLimits; tests pass smaller values.
type targetLimits struct {
	files       int           // target files, gitstate.SettingsLocalPath included
	walkEntries int           // entries visited under directory items, .claude, and .agents
	fileBytes   int64         // one regular file
	totalBytes  int64         // bytes read in one pass
	timeout     time.Duration // the whole pass, the listing included
}

// defaultTargetLimits leave room above what a work tree with
// extension/node_modules holds (a few target files, under 10 KB read), and
// above a single amalgamated C source (SQLite is about 9 MB) for one file.
var defaultTargetLimits = targetLimits{
	files:       maxTargetFiles,
	walkEntries: maxWalkEntries,
	fileBytes:   maxTargetFileBytes,
	totalBytes:  maxTargetReadBytes,
	timeout:     gitTimeout,
}

const (
	maxTargetFiles     = 10_000
	maxWalkEntries     = 100_000
	maxTargetFileBytes = 16 << 20
	maxTargetReadBytes = 64 << 20
	// execPermBits are the permission bits an entry records.
	execPermBits = 0o111
)

// The reasons a pass cannot record every target file. Each names its rule
// only, never a path, a name, or a value: stop prints the whole error chain,
// and a name is chosen by whoever wrote the file.
var (
	errListIgnoredFailed  = fmt.Errorf("%w: list ignored files failed", ErrGitFailed)
	errListIgnoredCap     = fmt.Errorf("%w: list ignored files output over the cap", ErrGitFailed)
	errListIgnoredShape   = fmt.Errorf("%w: list ignored files output shape", ErrGitFailed)
	errIgnoredTargetCount = fmt.Errorf("%w: ignored target count over the cap", ErrGitFailed)
	errIgnoredWalkEntries = fmt.Errorf("%w: ignored directory entries over the cap", ErrGitFailed)
	errIgnoredFileSize    = fmt.Errorf("%w: ignored file over the size cap", ErrGitFailed)
	errIgnoredReadTotal   = fmt.Errorf("%w: ignored read total over the cap", ErrGitFailed)
	errIgnoredTimeout     = fmt.Errorf("%w: read ignored files timed out", ErrGitFailed)
	errReadIgnoredDir     = fmt.Errorf("%w: read ignored directory", ErrGitFailed)
	errReadIgnoredFile    = fmt.Errorf("%w: read ignored file", ErrGitFailed)
	errIgnoredLinkToDir   = fmt.Errorf("%w: ignored link to a directory", ErrGitFailed)
	errClaudeGitName      = fmt.Errorf("%w: .git name below .claude", ErrGitFailed)
	errAgentsGitName      = fmt.Errorf("%w: ignored .git name below .agents", ErrGitFailed)
	errWriteBeginRecord   = fmt.Errorf("%w: write ignored begin record", ErrGitFailed)
)

// ignoredFailures is every reason above; IgnoredFailureRules names them.
var ignoredFailures = []error{
	errListIgnoredFailed, errListIgnoredCap, errListIgnoredShape, errIgnoredTargetCount,
	errIgnoredWalkEntries, errIgnoredFileSize, errIgnoredReadTotal, errIgnoredTimeout,
	errReadIgnoredDir, errReadIgnoredFile, errIgnoredLinkToDir, errClaudeGitName, errAgentsGitName, errWriteBeginRecord,
}

// IgnoredFailureRules lists the rule names the git-failed diagnostic prints
// for the target files, in the order the guide's table lists them, so the
// guide and the fixpr document can be checked against them.
func IgnoredFailureRules() []string {
	rules := make([]string, 0, len(ignoredFailures))
	for _, err := range ignoredFailures {
		rules = append(rules, strings.TrimPrefix(err.Error(), ErrGitFailed.Error()+": "))
	}
	return rules
}

// targetState is what one pass over the target files yields: digest covers
// every target file's path and state, and record has one line per target
// file, its entry digest and its quoted path. Neither is printed; record is
// written only to a file in the git directory.
type targetState struct {
	digest string
	record []byte
}

// lstatFunc is the lstat a pass calls on each target file before it opens
// it; production passes os.Lstat.
type lstatFunc func(name string) (fs.FileInfo, error)

// collectTargets records the state of every target file, or stops with
// ErrGitFailed when it cannot record all of them; it never returns a partial
// state. Like every Worktree method it runs at the top of the work tree,
// w.dir, which its callers check first with locateGitDirs: the listing runs
// in w.dir, and every path it reads is a work-tree-relative name joined with
// w.dir.
func (w *Worktree) collectTargets(ctx context.Context, lim targetLimits) (targetState, error) {
	return w.collectTargetsWith(ctx, lim, os.Lstat)
}

// collectTargetsWith runs the pass on its own goroutine and waits at most
// lim.timeout for it. A read that cannot be cancelled (a link into a hung
// network file system) keeps its goroutine after the wait ends; the result
// channel is buffered so that goroutine can still finish, and the process
// ends soon after. A cancelled ctx ends the wait the same way.
func (w *Worktree) collectTargetsWith(ctx context.Context, lim targetLimits, lstat lstatFunc) (targetState, error) {
	ctx, cancel := context.WithTimeout(ctx, lim.timeout)
	defer cancel()
	type result struct {
		state targetState
		err   error
	}
	done := make(chan result, 1)
	go func() {
		state, err := w.scanTargets(ctx, lim, lstat)
		done <- result{state, err}
	}()
	select {
	case r := <-done:
		return r.state, r.err
	case <-ctx.Done():
		return targetState{}, errIgnoredTimeout
	}
}

func (w *Worktree) scanTargets(ctx context.Context, lim targetLimits, lstat lstatFunc) (targetState, error) {
	out, err := w.listRun.Run(ctx, gitCommand, slices.Concat(cmdrunner.GitHardening(), listIgnoredArgs)...)
	if err != nil {
		return targetState{}, listIgnoredFailure(err)
	}
	files, dirs, err := gitstate.ParseIgnoredListing(out)
	if err != nil {
		return targetState{}, errListIgnoredShape
	}
	paths, err := selectTargets(ctx, w.dir, files, dirs, lim)
	if err != nil {
		return targetState{}, err
	}
	return targetStateOf(ctx, w.dir, paths, lim, lstat)
}

// listIgnoredFailure classifies a failed listing. A warning on standard
// error is a failure too: the runner sets StderrIsFailure.
func listIgnoredFailure(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return errIgnoredTimeout
	case errors.Is(err, cmdrunner.ErrOutputTooLarge):
		return errListIgnoredCap
	default:
		return errListIgnoredFailed
	}
}

// selectTargets keeps the listed files on the watch list, walks every
// directory item for more, adds gitstate.SettingsLocalPath, and returns the paths in
// byte order.
func selectTargets(ctx context.Context, workDir WorktreeDir, files, dirs []string, lim targetLimits) ([]string, error) {
	targets := map[string]struct{}{gitstate.SettingsLocalPath: {}}
	add := func(p string) error {
		if _, ok := targets[p]; ok {
			return nil
		}
		if len(targets) >= lim.files {
			return errIgnoredTargetCount
		}
		targets[p] = struct{}{}
		return nil
	}
	for _, p := range files {
		if gitstate.IsWatched(p) {
			if err := add(p); err != nil {
				return nil, err
			}
		}
	}
	walked := 0
	for _, dir := range dirs {
		if err := walkIgnoredDir(ctx, workDir, dir, &walked, lim, add); err != nil {
			return nil, err
		}
	}
	for _, top := range gitstate.WatchTopDirs() {
		if err := checkTopDirGitNames(ctx, workDir, top, topDirGitNameErr(top), dirs, &walked, lim); err != nil {
			return nil, err
		}
	}
	return slices.Sorted(maps.Keys(targets)), nil
}

// checkTopDirGitNames walks one watched top-level directory (.claude or
// .agents), counting each entry against the shared lim.walkEntries budget, and
// stops with gitNameErr at any entry whose name folds to .git, unless its
// parent is a directory item (a nested repository git lists as ignored, which
// the walk above covered and this one skips). A nested repository git does not
// ignore is not skipped, so its .git stops the pass; git status shows it as
// untracked but not what changes inside. The literal directory name is walked,
// the one the agent reads. git lists nothing below an entry named .git, in any
// case when core.ignorecase is on, so a file there would be on the watch list
// and yet in no listing. A top-level entry that is not a directory is left to
// the listing.
func checkTopDirGitNames(ctx context.Context, workDir WorktreeDir, topDir string, gitNameErr error, dirs []string, walked *int, lim targetLimits) error {
	root := workDir.joinName(topDir)
	info, err := os.Lstat(root)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return errReadIgnoredDir
	case !info.IsDir(), slices.Contains(dirs, topDir):
		// Not a directory, or a nested repository walked above.
		return nil
	}
	return filepath.WalkDir(root, func(osPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return errReadIgnoredDir
		}
		p, ok := workDir.relName(osPath)
		if !ok {
			return errReadIgnoredDir
		}
		switch {
		case p == topDir:
			return nil
		case ctx.Err() != nil:
			return errIgnoredTimeout
		case slices.Contains(dirs, p):
			// Walked above; a directory item replaced since then fails, as
			// in walkIgnoredDir.
			if !d.IsDir() {
				return errReadIgnoredDir
			}
			return filepath.SkipDir
		}
		*walked++
		if *walked > lim.walkEntries {
			return errIgnoredWalkEntries
		}
		if gitstate.FoldEqual(d.Name(), ".git") {
			return gitNameErr
		}
		return nil
	})
}

// walkIgnoredDir visits everything below a directory item (a nested
// repository git lists as one item) without following a link, counting each
// entry against lim.walkEntries, and adds the regular files and links on the
// watch list. A FIFO or another special file is left out, as git leaves it
// out of the listing.
func walkIgnoredDir(ctx context.Context, workDir WorktreeDir, dir string, walked *int, lim targetLimits, add func(string) error) error {
	root := workDir.joinName(dir)
	return filepath.WalkDir(root, func(osPath string, d fs.DirEntry, err error) error {
		if err != nil {
			return errReadIgnoredDir
		}
		p, ok := workDir.relName(osPath)
		if !ok {
			return errReadIgnoredDir
		}
		if p == dir {
			if !d.IsDir() {
				return errReadIgnoredDir
			}
			return nil
		}
		if ctx.Err() != nil {
			return errIgnoredTimeout
		}
		*walked++
		if *walked > lim.walkEntries {
			return errIgnoredWalkEntries
		}
		if t := d.Type(); (t.IsRegular() || t&fs.ModeSymlink != 0) && gitstate.IsWatched(p) {
			return add(p)
		}
		return nil
	})
}

// targetStateOf builds each target file's entry in path order. The digest
// covers every entry; each record line has the digest of one entry and the
// path quoted with strconv.QuoteToASCII, so a path with a newline, a control
// character, or invalid UTF-8 stays on one printable line.
func targetStateOf(ctx context.Context, workDir WorktreeDir, paths []string, lim targetLimits, lstat lstatFunc) (targetState, error) {
	all := sha256.New()
	var record bytes.Buffer
	var total int64
	for _, p := range paths {
		if ctx.Err() != nil {
			return targetState{}, errIgnoredTimeout
		}
		fields, err := targetEntry(workDir, p, lim, &total, lstat)
		if err != nil {
			return targetState{}, err
		}
		one := sha256.New()
		for _, f := range fields {
			gitstate.WriteField(all, f)
			gitstate.WriteField(one, f)
		}
		record.WriteString(hex.EncodeToString(one.Sum(nil)) + " " + strconv.QuoteToASCII(p) + "\n")
	}
	return targetState{digest: hex.EncodeToString(all.Sum(nil)), record: record.Bytes()}, nil
}

// entry starts with a kind marker and the number of values that follow, so
// no path or link text can make one entry read as another or move a
// boundary between entries.
func entry(kind string, values ...string) []string {
	return append([]string{kind, strconv.Itoa(len(values))}, values...)
}

// targetEntry is one target file's entry: "absent" and the path; "file", the
// path, the executable bits, and the content's SHA-256; "link", the path, the
// link text, and what the link resolves to (linkTarget); or "other", the
// path, and the type. Modification time, owner, and the read and write bits
// are left out: they change without changing what runs.
func targetEntry(workDir WorktreeDir, p string, lim targetLimits, total *int64, lstat lstatFunc) ([]string, error) {
	osPath := workDir.joinName(p)
	info, err := lstat(osPath)
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		// Removed after the listing, or gitstate.SettingsLocalPath below a .claude
		// that is not a directory.
		return entry("absent", p), nil
	case err != nil:
		return nil, errReadIgnoredFile
	}
	switch mode := info.Mode(); {
	case mode.IsRegular():
		perm, sum, err := readTarget(workDir, p, false, lim, total)
		if err != nil {
			return nil, err
		}
		return entry("file", p, perm, sum), nil
	case mode&fs.ModeSymlink != 0:
		text, err := os.Readlink(osPath)
		if err != nil {
			return nil, errReadIgnoredFile
		}
		resolved, err := linkTarget(workDir, p, lim, total)
		if err != nil {
			return nil, err
		}
		return entry("link", append([]string{p, text}, resolved...)...), nil
	default:
		return entry("other", p, mode.Type().String()), nil
	}
}

// linkTarget is what a link resolves to, following every link on the way: a
// regular file's "file", executable bits, and SHA-256 read through the link;
// "other" and the type; or "unresolved" when nothing is there, the links
// loop, or an element is not a directory, so a later target is still a
// change. A directory stops the pass rather than recording what is below it,
// and so does any other failure.
func linkTarget(workDir WorktreeDir, p string, lim targetLimits, total *int64) ([]string, error) {
	info, err := os.Stat(workDir.joinName(p))
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.ENOTDIR):
		return []string{"unresolved"}, nil
	case err != nil:
		return nil, errReadIgnoredFile
	case info.IsDir():
		return nil, errIgnoredLinkToDir
	case info.Mode().IsRegular():
		perm, sum, err := readTarget(workDir, p, true, lim, total)
		if err != nil {
			return nil, err
		}
		return []string{"file", perm, sum}, nil
	default:
		return []string{"other", info.Mode().Type().String()}, nil
	}
}

func execBits(mode fs.FileMode) string {
	return strconv.FormatUint(uint64(mode.Perm()&execPermBits), 8)
}

// readTarget returns the executable bits and the SHA-256 of a regular
// file, both from the opened file, so a file swapped in after lstat cannot
// pair the old bits with new content. openRegular opens without blocking and
// checks the opened file, so a FIFO swapped in fails instead of hanging.
func readTarget(workDir WorktreeDir, p string, follow bool, lim targetLimits, total *int64) (perm, sum string, err error) {
	f, err := openRegular(workDir.joinName(p), follow)
	if err != nil {
		return "", "", errReadIgnoredFile
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", "", errReadIgnoredFile
	}
	sum, err = hashCapped(f, info.Size(), lim, total)
	if err != nil {
		return "", "", err
	}
	return execBits(info.Mode()), sum, nil
}

// hashCapped hashes r, whose reported size is size. The size is checked
// against both caps before reading, and the read stops one byte past the
// smaller remaining cap, so content that grows past the reported size (a
// file extended meanwhile, a file system that reports 0) is not read on.
// total adds the bytes read, however many paths reach the same content.
func hashCapped(r io.Reader, size int64, lim targetLimits, total *int64) (string, error) {
	remaining := lim.totalBytes - *total
	switch {
	case size > lim.fileBytes:
		return "", errIgnoredFileSize
	case size > remaining:
		return "", errIgnoredReadTotal
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(r, min(lim.fileBytes, remaining)+1))
	*total += n
	switch {
	case err != nil:
		return "", errReadIgnoredFile
	case n > lim.fileBytes:
		return "", errIgnoredFileSize
	case *total > lim.totalBytes:
		return "", errIgnoredReadTotal
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// The record files, in the per-worktree git directory: outside the work
// tree, where git lists nothing, and apart for each worktree. Each holds a
// pass's record (targetState.record). begin writes the begin record and the
// baseline holds its digest, so a record rewritten or removed later shows;
// a stop on a target file difference writes the stop record. The user
// compares the two outside the session to find the paths that changed.
//
// review-begin's baseline has records of its own names, so a merge gate run
// never replaces the records of a /fixpr round.
const (
	ignoredBeginRecord       = "fixprguard-ignored-begin"
	ignoredStopRecord        = "fixprguard-ignored-stop"
	ignoredReviewBeginRecord = "fixprguard-ignored-review-begin"
	ignoredReviewStopRecord  = "fixprguard-ignored-review-stop"
)

// recordDigest is the SHA-256 of a record, as a shell's sha256sum or
// shasum -a 256 prints it for the record file.
func recordDigest(record []byte) string {
	sum := sha256.Sum256(record)
	return hex.EncodeToString(sum[:])
}

// WriteBeginRecord writes the begin record file records names once the target files still
// match base: it takes the state again, and when the record's digest is not
// base's (a target file changed after Baseline read it) it writes nothing and
// returns a GitStateError naming ignored. It first removes both records an
// earlier round with the same names left, so a record present later belongs to this round: a
// stop record pairs with this begin record, and a begin that stops leaves
// none that the previous token would still match. begin calls it after Baseline and prints the baseline only after it
// returns, so no baseline reaches the session without its record. It locates
// the git directories again: nothing runs between the two calls that could
// move them, and CheckState holds their location to the baseline later.
func (w *Worktree) WriteBeginRecord(ctx context.Context, base Baseline, records RecordNames) error {
	if !base.usable() {
		return fmt.Errorf("%w: baseline", ErrInvalidInput)
	}
	if !records.usable() {
		return fmt.Errorf("%w: record names", ErrInvalidInput)
	}
	dirs, err := locateGitDirs(w.dir)
	if err != nil {
		return err
	}
	beginName, stopName := records.begin, records.stop
	for _, name := range []string{stopName, beginName} {
		if err := os.Remove(filepath.Join(dirs.GitDir(), name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return errWriteBeginRecord
		}
	}
	state, err := w.collectTargets(ctx, defaultTargetLimits)
	if err != nil {
		return err
	}
	if recordDigest(state.record) != base.ignoredRecord {
		return &GitStateError{Parts: []string{PartIgnored}}
	}
	if err := writeRecordFile(dirs.GitDir(), beginName, state.record); err != nil {
		return errWriteBeginRecord
	}
	return nil
}

// writeRecordFile replaces dir/name with content through a temporary file of
// a random name, created exclusively with mode 0600 in dir, and a rename,
// which replaces a link at name rather than following it. The temporary file
// is removed on any failure. The error is the OS's; callers replace it, since
// it holds a path.
func writeRecordFile(dir, name string, content []byte) (err error) {
	f, err := os.CreateTemp(dir, name+"-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	_, err = f.Write(content)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
