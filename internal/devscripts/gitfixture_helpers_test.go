//go:build test

package devscripts

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/decide"
	"github.com/isseis/yt2column/internal/fastimporttest"
	"github.com/isseis/yt2column/internal/snapshottest"
)

// octoIdentity is the fixed author and committer identity used by gitFixture.
const octoIdentity = "Octo User <octo@example.invalid>"

// gitFixture is a fixture git repository a test runs the decision tool or its
// launcher on. home and tmp are the fixture's own empty HOME and TMPDIR, so
// nothing of the test's own environment or configuration reaches git or the
// tool.
type gitFixture struct {
	t                  *testing.T
	repo, home, tmp    string
	fastTime           int64
	workTreeDirty      bool
	pendingWrites      bool
	onFeature          bool
	srcContent         string
	srcKnown           bool
	featurePaths       map[string]struct{}
	featurePathsKnown  bool
	cachedHead         string
	cachedHeadOK       bool
	cachedOriginMain   string
	cachedOriginMainOK bool
}

// cleanFixturePath normalizes a slash-separated repository path.
func cleanFixturePath(path string) string {
	return filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
}

// isGitPath reports whether a cleaned repository path points to .git or an
// entry inside it.
func isGitPath(clean string) bool {
	return clean == ".git" || strings.HasPrefix(clean, ".git/")
}

// invalidateGitState discards every piece of fast-import shadow state
// (checked-out branch assumption, tracked feature-touched paths, cached
// src.txt content, and cached ref OIDs) so subsequent helpers fall back to
// plain git until state is known again.
func (f *gitFixture) invalidateGitState() {
	f.onFeature = false
	f.srcKnown = false
	f.featurePathsKnown = false
	f.featurePaths = nil
	f.invalidateRefCache()
}

// initFeatureShadow initializes the fast-import shadow state for a fixture
// freshly checked out on branch feature at head/originMain with the base
// src.txt content ("m0\n") and no feature-only commits yet.
func (f *gitFixture) initFeatureShadow(lastTime int64, head, originMain string) {
	f.fastTime = lastTime
	f.onFeature = true
	f.srcContent = "m0\n"
	f.srcKnown = true
	f.featurePaths = nil
	f.featurePathsKnown = true
	f.setCachedRefs(head, originMain)
}

// recordFeaturePath adds a cleaned path to the set of paths modified on
// feature since the last merged origin/main when tracking is active.
func (f *gitFixture) recordFeaturePath(clean string) {
	if !f.featurePathsKnown {
		return
	}
	if f.featurePaths == nil {
		f.featurePaths = make(map[string]struct{})
	}
	f.featurePaths[clean] = struct{}{}
}

// featurePathsDisjoint reports whether feature-touched path tracking is active
// and every key in files is a canonical work-tree path that neither equals nor
// shares a file/directory prefix with any path touched on feature since the
// last merged origin/main.
func (f *gitFixture) featurePathsDisjoint(files map[string]string) bool {
	if !f.featurePathsKnown {
		return false
	}
	for rawPath := range files {
		clean := cleanFixturePath(rawPath)
		if rawPath != clean || clean == "" || clean == "." || strings.HasPrefix(clean, "/") ||
			clean == ".." || strings.HasPrefix(clean, "../") || isGitPath(clean) {
			return false
		}
		for touched := range f.featurePaths {
			if clean == touched || strings.HasPrefix(clean, touched+"/") || strings.HasPrefix(touched, clean+"/") {
				return false
			}
		}
	}
	return true
}

// invalidateRefCache discards both cached ref OIDs so the next read queries
// git directly. Call it on every path that can mutate refs outside named
// fast-import helpers.
func (f *gitFixture) invalidateRefCache() {
	f.cachedHeadOK = false
	f.cachedOriginMainOK = false
}

// invalidateHeadCache discards the cached HEAD OID when a commit moves HEAD
// without changing refs/remotes/origin/main.
func (f *gitFixture) invalidateHeadCache() {
	f.cachedHeadOK = false
}

// setCachedRefs seeds the ref cache with known commit OIDs (empty means
// unknown and leaves that entry uncached).
func (f *gitFixture) setCachedRefs(head, originMain string) {
	f.cachedHead = head
	f.cachedHeadOK = head != ""
	f.cachedOriginMain = originMain
	f.cachedOriginMainOK = originMain != ""
}

// snapshotStore holds the fixture states that tests build once per test
// process and copy (internal/snapshottest). TestMain sets it before any test
// runs and closes it after the last one.
var snapshotStore *snapshottest.Store

// fixtureDirMode is the mode of the directories write creates.
const fixtureDirMode = 0o750

// newGitFixture creates an empty repository whose first branch is main.
func newGitFixture(t *testing.T) *gitFixture {
	t.Helper()
	return newGitFixtureIn(t, t.TempDir())
}

// newGitFixtureIn creates an empty repository whose first branch is main,
// with its own HOME and TMPDIR, under dir (home, tmp, and repo). A state
// built for a snapshot is built in the snapshot's directory this way, and
// the repository is the only part a case uses of the copy.
func newGitFixtureIn(t *testing.T, dir string) *gitFixture {
	t.Helper()
	f := &gitFixture{t: t, home: filepath.Join(dir, "home"), tmp: filepath.Join(dir, "tmp"), repo: filepath.Join(dir, "repo")}
	for _, d := range []string{f.home, f.tmp} {
		if err := os.Mkdir(d, fixtureDirMode); err != nil {
			t.Fatalf("create %s: %v", d, err)
		}
	}
	f.gitIn(dir, "init", "-q", "-b", "main", f.repo)
	// Git starts its automatic maintenance in the background after a commit
	// or a merge, and stops it with these two settings. Such a run writes into
	// the shared snapshot while a case copies it, so set them in the
	// repository's local configuration.
	f.git("config", "gc.auto", "0")
	f.git("config", "maintenance.auto", "false")
	return f
}

// newGitFixtureFromSnapshot returns a fixture whose repository is a copy of
// sn's repository, in a new directory of t, and whose HOME and TMPDIR are new
// empty directories of t (the case's own, as for newGitFixture). The copy
// carries the snapshot's empty home and tmp too; the case does not use them.
// The index is not refreshed after the copy: the scripts under test run git
// with GIT_OPTIONAL_LOCKS=0 and read only what commits and refs say, and the
// git commands a case's setup runs refresh the index themselves.
func newGitFixtureFromSnapshot[V any](t *testing.T, sn snapshottest.Snapshot[V]) *gitFixture {
	t.Helper()
	return newGitFixtureFromSnapshotAt(t, sn, "repo")
}

// newGitFixtureFromSnapshotAt is newGitFixtureFromSnapshot for a snapshot
// whose repository is at repoRel (slash-separated) under its directory.
func newGitFixtureFromSnapshotAt[V any](t *testing.T, sn snapshottest.Snapshot[V], repoRel string) *gitFixture {
	t.Helper()
	copyDir := filepath.Join(t.TempDir(), "snapshot")
	sn.CopyTo(t, copyDir)
	return &gitFixture{t: t, home: t.TempDir(), tmp: t.TempDir(), repo: filepath.Join(copyDir, filepath.FromSlash(repoRel))}
}

// env is the allowlisted environment of every git and script run, so no
// variable of the test's own environment (a GIT_DIR a pre-commit hook
// exports) reaches them.
func (f *gitFixture) env() []string {
	return []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + f.home, "TMPDIR=" + f.tmp,
		"GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C",
	}
}

// gitIn runs git in dir with the fixture's environment and a fixed author,
// failing t on an error, and returns its standard output.
func (f *gitFixture) gitIn(dir string, args ...string) string {
	f.t.Helper()
	return f.gitInput(dir, nil, args...)
}

// gitInput runs git in dir with stdin (none when nil), the fixture's
// environment, and a fixed author, failing t on an error.
func (f *gitFixture) gitInput(dir string, stdin []byte, args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // git with the test's own arguments
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	cmd.Env = append(f.env(),
		"GIT_AUTHOR_NAME=Octo User", "GIT_AUTHOR_EMAIL=octo@example.invalid",
		"GIT_COMMITTER_NAME=Octo User", "GIT_COMMITTER_EMAIL=octo@example.invalid")
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		f.t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return stdout.String()
}

// syncWorkTree aligns the work tree and index to HEAD when fast-import wrote
// to the checked-out branch without checking it out yet.
//
// Invariant: any operation that reads the work tree or index, or commits with
// git, runs against a work tree and index that match HEAD.
func (f *gitFixture) syncWorkTree() {
	f.t.Helper()
	if !f.workTreeDirty {
		return
	}
	f.workTreeDirty = false
	f.pendingWrites = false
	f.gitIn(f.repo, "reset", "-q", "--hard", "HEAD")
}

// gitRaw runs git in the fixture repository without syncing the work tree;
// callers use it only for pure object/ref queries that never touch the work
// tree or index.
func (f *gitFixture) gitRaw(args ...string) string {
	f.t.Helper()
	return f.gitIn(f.repo, args...)
}

func (f *gitFixture) git(args ...string) string {
	f.t.Helper()
	f.syncWorkTree()
	f.invalidateGitState()
	return f.gitIn(f.repo, args...)
}

func (f *gitFixture) rev(name string) string {
	f.t.Helper()
	return strings.TrimSpace(f.gitRaw("rev-parse", "--verify", name))
}

func (f *gitFixture) head() string {
	f.t.Helper()
	if f.cachedHeadOK {
		return f.cachedHead
	}
	h := f.rev("HEAD")
	f.cachedHead = h
	f.cachedHeadOK = true
	return h
}

// nextTime returns a strictly increasing Unix timestamp for fast-import
// commits on this fixture so commit ordering stays deterministic.
func (f *gitFixture) nextTime() int64 {
	now := time.Now().Unix()
	if f.fastTime == 0 {
		f.fastTime = now
	} else {
		f.fastTime++
		if now > f.fastTime {
			f.fastTime = now
		}
	}
	return f.fastTime
}

// fastReset is a ref reset emitted at the end of a fast-import stream.
type fastReset struct {
	ref  string
	from fastimporttest.Parent
}

// fastImport writes commits and resets in one git fast-import invocation and
// returns the exported mark-to-OID map. When touchesCheckedOut is true,
// workTreeDirty is set so any subsequent work-tree or git-commit operation
// aligns the work tree and index to HEAD first.
func (f *gitFixture) fastImport(commits []fastimporttest.Commit, resets []fastReset, touchesCheckedOut bool) map[int]string {
	f.t.Helper()
	var buf bytes.Buffer
	for i := range commits {
		c := commits[i]
		if c.Author == "" {
			c.Author = octoIdentity
		}
		if c.Committer == "" {
			c.Committer = octoIdentity
		}
		if c.Time == 0 {
			c.Time = f.nextTime()
		}
		if err := fastimporttest.Write(&buf, c); err != nil {
			f.t.Fatalf("write fast-import commit %d (%s): %v", i, c.Ref, err)
		}
	}
	for _, r := range resets {
		if err := fastimporttest.WriteReset(&buf, r.ref, r.from); err != nil {
			f.t.Fatalf("write fast-import reset %s: %v", r.ref, err)
		}
	}
	marksPath := filepath.Join(f.t.TempDir(), "marks")
	f.gitInput(f.repo, buf.Bytes(), "fast-import", "--quiet", "--export-marks="+marksPath)
	marks, err := fastimporttest.ReadMarks(marksPath)
	if err != nil {
		f.t.Fatalf("read fast-import marks: %v", err)
	}
	if touchesCheckedOut {
		f.workTreeDirty = true
	}
	headUpdated := false
	for _, c := range commits {
		if c.Ref == "refs/remotes/origin/main" {
			if oid, ok := marks[c.Mark]; c.Mark > 0 && ok && oid != "" {
				f.cachedOriginMain = oid
				f.cachedOriginMainOK = true
			} else {
				f.cachedOriginMainOK = false
			}
		}
		if c.Ref == "refs/heads/feature" {
			if len(c.Parents) == 1 {
				for _, e := range c.Entries {
					f.recordFeaturePath(cleanFixturePath(e.Path))
				}
			} else {
				f.featurePathsKnown = false
				f.featurePaths = nil
			}
			if touchesCheckedOut || f.onFeature {
				if f.onFeature {
					f.workTreeDirty = true
				}
				if oid, ok := marks[c.Mark]; f.onFeature && c.Mark > 0 && ok && oid != "" {
					f.cachedHead = oid
					f.cachedHeadOK = true
					headUpdated = true
				} else {
					f.cachedHeadOK = false
				}
			}
		}
	}
	for _, r := range resets {
		if r.ref == "refs/remotes/origin/main" {
			switch {
			case r.from.Mark > 0:
				if oid, ok := marks[r.from.Mark]; ok && oid != "" {
					f.cachedOriginMain = oid
					f.cachedOriginMainOK = true
				} else {
					f.cachedOriginMainOK = false
				}
			case r.from.OID != "":
				f.cachedOriginMain = r.from.OID
				f.cachedOriginMainOK = true
			default:
				f.cachedOriginMainOK = false
			}
		}
		if r.ref == "refs/heads/feature" {
			f.featurePathsKnown = false
			f.featurePaths = nil
			if touchesCheckedOut || f.onFeature {
				if !f.onFeature {
					f.cachedHeadOK = false
					continue
				}
				f.workTreeDirty = true
				switch {
				case r.from.Mark > 0:
					if oid, ok := marks[r.from.Mark]; ok && oid != "" {
						f.cachedHead = oid
						f.cachedHeadOK = true
						headUpdated = true
					} else {
						f.cachedHeadOK = false
					}
				case r.from.OID != "":
					f.cachedHead = r.from.OID
					f.cachedHeadOK = true
					headUpdated = true
				default:
					f.cachedHeadOK = false
				}
			}
		}
	}
	if touchesCheckedOut && !headUpdated {
		f.cachedHeadOK = false
	}
	return marks
}

// fastMessage formats a commit message the way git commit -m does under its
// default whitespace cleanup: strips trailing spaces/tabs per line while
// preserving leading indentation, drops leading/trailing blank lines,
// collapses consecutive blank lines, and ensures a trailing newline.
func fastMessage(message string) []byte {
	rawLines := strings.Split(message, "\n")
	cleaned := make([]string, 0, len(rawLines))
	prevEmpty := true
	for _, line := range rawLines {
		line = strings.TrimRight(line, " \t\r")
		if line == "" {
			if !prevEmpty {
				cleaned = append(cleaned, "")
				prevEmpty = true
			}
			continue
		}
		cleaned = append(cleaned, line)
		prevEmpty = false
	}
	for len(cleaned) > 0 && cleaned[len(cleaned)-1] == "" {
		cleaned = cleaned[:len(cleaned)-1]
	}
	if len(cleaned) == 0 {
		return nil
	}
	return []byte(strings.Join(cleaned, "\n") + "\n")
}

// fastEntriesSorted converts a path-to-content map into sorted regular entries.
func fastEntriesSorted(files map[string]string) []fastimporttest.Entry {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	entries := make([]fastimporttest.Entry, 0, len(names))
	for _, name := range names {
		entries = append(entries, fastimporttest.Entry{
			Path:    name,
			Kind:    fastimporttest.Regular,
			Content: []byte(files[name]),
		})
	}
	return entries
}

// fastCommit writes one commit via git fast-import and returns its OID.
func (f *gitFixture) fastCommit(ref string, parents []fastimporttest.Parent, message string, entries []fastimporttest.Entry, touchesCheckedOut bool) string {
	f.t.Helper()
	marks := f.fastImport([]fastimporttest.Commit{{
		Ref:     ref,
		Mark:    1,
		Parents: parents,
		Message: fastMessage(message),
		Entries: entries,
	}}, nil, touchesCheckedOut)
	return marks[1]
}

// write writes content to path in the work tree, creating its directory.
func (f *gitFixture) write(path, content string) {
	f.t.Helper()
	f.syncWorkTree()
	f.pendingWrites = true
	clean := cleanFixturePath(path)
	if isGitPath(clean) {
		f.invalidateGitState()
	} else {
		f.recordFeaturePath(clean)
		if clean == rrSource && f.onFeature {
			f.srcContent = content
			f.srcKnown = true
		}
	}
	full := filepath.Join(f.repo, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), fixtureDirMode); err != nil {
		f.t.Fatalf("create the directory of %s: %v", path, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil { //nolint:gosec // a path inside the fixture's temporary repository
		f.t.Fatalf("write %s: %v", path, err)
	}
}

// mutateWorkTree aligns any lazy fast-import state to HEAD before invoking
// fn(f.repo) for direct filesystem edits (such as os.WriteFile, os.Symlink, or
// os.Remove), then marks pendingWrites and invalidates cached source and
// feature-path state so commit stages the edits instead of resetting them away.
func (f *gitFixture) mutateWorkTree(fn func(repo string)) {
	f.t.Helper()
	f.syncWorkTree()
	fn(f.repo)
	f.pendingWrites = true
	f.srcKnown = false
	f.featurePathsKnown = false
	f.featurePaths = nil
}

// symlink creates a symbolic link at path in the work tree pointing to target,
// creating its parent directory after syncing any lazy fast-import state.
func (f *gitFixture) symlink(path, target string) {
	f.t.Helper()
	clean := cleanFixturePath(path)
	f.mutateWorkTree(func(repo string) {
		full := filepath.Join(repo, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), fixtureDirMode); err != nil {
			f.t.Fatalf("create the directory of %s: %v", path, err)
		}
		if err := os.Symlink(target, full); err != nil {
			f.t.Fatalf("symlink %s -> %s: %v", path, target, err)
		}
	})
	if isGitPath(clean) {
		f.invalidateGitState()
	}
}

// remove removes path from the work tree after syncing any lazy fast-import
// state.
func (f *gitFixture) remove(path string) {
	f.t.Helper()
	clean := cleanFixturePath(path)
	f.mutateWorkTree(func(repo string) {
		full := filepath.Join(repo, filepath.FromSlash(path))
		if err := os.Remove(full); err != nil {
			f.t.Fatalf("remove %s: %v", path, err)
		}
	})
	if isGitPath(clean) {
		f.invalidateGitState()
	}
}

// commit stages every work-tree change made through fixture helpers (write,
// symlink, remove, mutateWorkTree, or git) and commits it with message.
// Callers must not mutate files under f.repo directly via os.WriteFile or
// os.Remove after a fast-import helper without going through those helpers:
// syncWorkTree runs git reset --hard HEAD when workTreeDirty is set, which
// would discard unsynced direct edits before staging.
func (f *gitFixture) commit(message string) {
	f.t.Helper()
	f.syncWorkTree()
	f.gitIn(f.repo, "add", "-A")
	f.gitIn(f.repo, "commit", "-q", "--allow-empty", "-m", message)
	f.pendingWrites = false
	f.invalidateHeadCache()
}

// scriptRunOptions changes how runDecideTool runs decide: in dir (relative
// to the repository; its root when "").
type scriptRunOptions struct {
	dir string
}

// scriptRun is what one script run printed and returned.
type scriptRun struct {
	code   int
	stdout string
	stderr string
}

func (r scriptRun) String() string {
	return fmt.Sprintf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
}

// originMainOID returns the object refs/remotes/origin/main names, without
// peeling it to a commit, or "" when the ref does not exist, so decide.Run
// checks for itself that origin/main names a commit.
func (f *gitFixture) originMainOID() string {
	f.t.Helper()
	if f.cachedOriginMainOK {
		return f.cachedOriginMain
	}
	cmd := exec.Command("git", "--no-replace-objects", "rev-parse", "--verify", "--quiet", "refs/remotes/origin/main") //nolint:gosec // git with the test's own arguments
	cmd.Dir = f.repo
	cmd.Env = f.env()
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// runDecideTool runs decide.Run in this process on the fixture's repository,
// with originMain as the commit the launcher would resolve and args as the
// subcommand and its arguments, in opts.dir, with the fixture's PATH, HOME,
// and TMPDIR.
func (f *gitFixture) runDecideTool(originMain string, args []string, opts scriptRunOptions) scriptRun {
	f.t.Helper()
	var stdout, stderr strings.Builder
	code := decide.Run(context.Background(), decide.Invocation{
		OriginMain: originMain,
		Args:       args,
		Dir:        filepath.Join(f.repo, filepath.FromSlash(opts.dir)),
		Path:       os.Getenv("PATH"),
		Home:       f.home,
		TmpDir:     f.tmp,
		Stdout:     &stdout,
		Stderr:     &stderr,
	})
	f.invalidateRefCache()
	return scriptRun{code: code, stdout: stdout.String(), stderr: stderr.String()}
}
