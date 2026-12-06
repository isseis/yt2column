//go:build test

package fixprroute

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/fastimporttest"
	"github.com/isseis/yt2column/internal/snapshottest"
)

// planWords holds the Japanese words of an implementation plan the tests
// build plans from, read from testdata so no Japanese literal is in Go source.
type planWords struct {
	marker      string // the marker heading's text after "PR-N", its leading space included
	requirement string // the requirement field label, without ": "
	created     string // the created checkbox label
	merged      string // the merged checkbox label
	structure   string // the PR structure section's heading text
}

func readPlanWords(t *testing.T) planWords {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "plan_words.txt"))
	if err != nil {
		t.Fatal(err)
	}
	words := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		key, value, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			t.Fatalf("plan_words.txt: line %q has no '='", sc.Text())
		}
		words[key] = value
	}
	w := planWords{words["marker"], words["requirement"], words["created"], words["merged"], words["structure"]}
	if w.marker == "" || w.requirement == "" || w.created == "" || w.merged == "" || w.structure == "" {
		t.Fatalf("plan_words.txt lacks a word: %+v", w)
	}
	return w
}

// planBuilder writes a plan line by line from the words.
type planBuilder struct {
	w   planWords
	buf strings.Builder
}

func (w planWords) plan() *planBuilder {
	b := &planBuilder{w: w}
	b.line("# plan")
	b.line("")
	b.line("## 2. steps")
	return b
}

func (b *planBuilder) line(s string) *planBuilder {
	b.buf.WriteString(s)
	b.buf.WriteByte('\n')
	return b
}

// value writes the requirement line; "" writes none.
func (b *planBuilder) value(v string) *planBuilder {
	if v != "" {
		b.line("").line(b.w.requirement + ": " + v)
	}
	return b
}

// created writes a created checkbox with mark (" ", "x", or "-") and, when url
// is not "", ": url" after the label.
func (b *planBuilder) created(mark, url string) *planBuilder {
	s := "- [" + mark + "] " + b.w.created
	if url != "" {
		s += ": " + url
	}
	return b.line(s)
}

func (b *planBuilder) merged(mark string) *planBuilder {
	return b.line("- [" + mark + "] " + b.w.merged)
}

// marker writes a PR marker section: its heading, its requirement line, and
// its two progress checkboxes.
func (b *planBuilder) marker(n int, value, createdMark, url, mergedMark string) *planBuilder {
	b.line("").line(fmt.Sprintf("### PR-%d%s: part %d", n, b.w.marker, n))
	b.value(value)
	b.line("")
	b.created(createdMark, url)
	return b.merged(mergedMark)
}

// structure writes chapter 3 with its PR structure section and the value.
func (b *planBuilder) structure(value string) *planBuilder {
	b.line("").line("## 3. order").line("").line("### 3.2 " + b.w.structure)
	return b.value(value)
}

// checklist writes chapter 6 with a single-PR record (created and merged),
// or with no record when createdMark is "".
func (b *planBuilder) checklist(createdMark, url string) *planBuilder {
	b.line("").line("## 6. checklist").line("")
	if createdMark == "" {
		return b.line("- [ ] done")
	}
	b.created(createdMark, url)
	return b.merged(" ")
}

func (b *planBuilder) bytes() []byte { return []byte(b.buf.String()) }

// testContext is a _context.md with the old-value table the tests read.
const testContext = "### PR marker conventions\n\n| Old value | Read as |\n|---|---|\n| `opus` | `high` |\n| `sonnet` | `low` |\n\n### Command routing\n"

const (
	repoDirMode  = 0o750
	octoIdentity = "Octo User <octo@example.invalid>"
)

var (
	snapshotStore *snapshottest.Store
	emptyRepoKind = snapshottest.NewKind[struct{}]("empty fixprroute repo", nil)
)

// repo is a git repository the tests classify in.
type repo struct {
	t             *testing.T
	dir           string
	home          string
	fastTime      int64
	workTreeDirty bool
	checkedOut    string
}

func buildEmptyRepo(t *testing.T, dir string) {
	t.Helper()
	repoDir := filepath.Join(dir, "repo")
	home := filepath.Join(t.TempDir(), "home")
	for _, d := range []string{repoDir, home} {
		if err := os.MkdirAll(d, repoDirMode); err != nil {
			t.Fatal(err)
		}
	}
	r := &repo{t: t, dir: repoDir, home: home}
	r.git("init", "-q", "-b", "main")
	r.git("config", "gc.auto", "0")
	r.git("config", "maintenance.auto", "false")
}

func newEmptyRepo(t *testing.T) *repo {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, repoDirMode); err != nil {
		t.Fatal(err)
	}
	sn := snapshottest.Load(t, snapshotStore, emptyRepoKind, nil, func(bt *testing.T, dir string) struct{} {
		buildEmptyRepo(bt, dir)
		return struct{}{}
	})
	copied := filepath.Join(root, "state")
	sn.CopyTo(t, copied)
	return &repo{t: t, dir: filepath.Join(copied, "repo"), home: home}
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	r := newEmptyRepo(t)
	r.write(contextPath, testContext)
	return r
}

func (r *repo) nextTime() int64 {
	now := time.Now().Unix()
	if r.fastTime == 0 {
		r.fastTime = now
	} else {
		r.fastTime++
		if now > r.fastTime {
			r.fastTime = now
		}
	}
	return r.fastTime
}

// syncWorkTree aligns HEAD, index, and work tree after fast-import wrote
// refs/heads/main and refs/heads/<testBranch> without checking out yet.
//
// Invariant: any subsequent git command or work-tree edit observes the same
// checked-out branch, index, and work tree as legacy git setup.
func (r *repo) syncWorkTree() {
	r.t.Helper()
	if !r.workTreeDirty {
		return
	}
	branch := r.checkedOut
	if branch == "" {
		branch = testBranch
	}
	r.workTreeDirty = false
	r.gitIn(r.dir, "checkout", "-q", "-f", branch)
}

const (
	fastImportMarkMain   = 1
	fastImportMarkBranch = 2
)

// fastBuildTwoCommits populates main (and refs/remotes/origin/main) with
// contextPath plus mainEntries and testBranch with branchEntries in one
// git fast-import invocation, returning (branchHead, mainHead).
func (r *repo) fastBuildTwoCommits(mainEntries, branchEntries []fastimporttest.Entry, branchMsg string) (CommitID, CommitID) {
	r.t.Helper()
	allMain := append([]fastimporttest.Entry{
		{Path: contextPath, Kind: fastimporttest.Regular, Content: []byte(testContext)},
	}, mainEntries...)
	var buf bytes.Buffer
	commits := []fastimporttest.Commit{
		{
			Ref:       "refs/heads/main",
			Mark:      fastImportMarkMain,
			Author:    octoIdentity,
			Committer: octoIdentity,
			Message:   []byte("main\n"),
			Time:      r.nextTime(),
			Entries:   allMain,
		},
		{
			Ref:       "refs/heads/" + testBranch,
			Mark:      fastImportMarkBranch,
			Parents:   []fastimporttest.Parent{{Mark: fastImportMarkMain}},
			Author:    octoIdentity,
			Committer: octoIdentity,
			Message:   []byte(branchMsg + "\n"),
			Time:      r.nextTime(),
			Entries:   branchEntries,
		},
	}
	for i, c := range commits {
		if err := fastimporttest.Write(&buf, c); err != nil {
			r.t.Fatalf("write fast-import commit %d: %v", i, err)
		}
	}
	if err := fastimporttest.WriteReset(&buf, "refs/remotes/origin/main", fastimporttest.Parent{Mark: fastImportMarkMain}); err != nil {
		r.t.Fatalf("write fast-import reset: %v", err)
	}
	marksPath := filepath.Join(r.t.TempDir(), "marks")
	r.gitInputBytes(buf.Bytes(), "fast-import", "--quiet", "--export-marks="+marksPath)
	marks, err := fastimporttest.ReadMarks(marksPath)
	if err != nil {
		r.t.Fatalf("read fast-import marks: %v", err)
	}
	r.workTreeDirty = true
	r.checkedOut = testBranch
	mainID, err := ParseCommitID(marks[fastImportMarkMain])
	if err != nil {
		r.t.Fatalf("parse main OID: %v", err)
	}
	branchID, err := ParseCommitID(marks[fastImportMarkBranch])
	if err != nil {
		r.t.Fatalf("parse branch OID: %v", err)
	}
	return branchID, mainID
}

func sortedRegularEntries(files map[string]string) []fastimporttest.Entry {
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

func (r *repo) env() []string {
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + r.home,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
		"GIT_AUTHOR_NAME=Octo User",
		"GIT_AUTHOR_EMAIL=octo@example.invalid",
		"GIT_COMMITTER_NAME=Octo User",
		"GIT_COMMITTER_EMAIL=octo@example.invalid",
	}
}

func (r *repo) gitIn(dir string, args ...string) string {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // git with test fixture arguments
	cmd.Dir = dir
	cmd.Env = r.env()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		r.t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return stdout.String()
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	r.syncWorkTree()
	return r.gitIn(r.dir, args...)
}

// gitInput runs git with stdin as its standard input.
func (r *repo) gitInput(stdin string, args ...string) string {
	r.t.Helper()
	r.syncWorkTree()
	return r.gitInputBytes([]byte(stdin), args...)
}

func (r *repo) gitInputBytes(stdin []byte, args ...string) string {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // git with test fixture arguments
	cmd.Dir = r.dir
	cmd.Env = r.env()
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		r.t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return stdout.String()
}

func (r *repo) write(rel, data string) {
	r.t.Helper()
	r.syncWorkTree()
	full := filepath.Join(r.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), repoDirMode); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(data), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// symlink replaces the file at rel with a symbolic link to target.
func (r *repo) symlink(target, rel string) {
	r.t.Helper()
	r.syncWorkTree()
	full := filepath.Join(r.dir, filepath.FromSlash(rel))
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		r.t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(full), repoDirMode); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Symlink(target, full); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) remove(rel string) {
	r.t.Helper()
	r.syncWorkTree()
	if err := os.Remove(filepath.Join(r.dir, filepath.FromSlash(rel))); err != nil {
		r.t.Fatal(err)
	}
}

// commit commits every change and returns the new commit.
func (r *repo) commit(msg string) CommitID {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", msg)
	return r.head()
}

func (r *repo) head() CommitID {
	r.t.Helper()
	id, err := ParseCommitID(strings.TrimSpace(r.git("rev-parse", "HEAD")))
	if err != nil {
		r.t.Fatal(err)
	}
	return id
}

// branch starts the test PR's head branch at the commit main points to.
func (r *repo) branch() {
	r.t.Helper()
	r.git("switch", "-q", "-c", testBranch, "main")
}

// setOriginMain points refs/remotes/origin/main at c.
func (r *repo) setOriginMain(c CommitID) {
	r.t.Helper()
	r.git("update-ref", "refs/remotes/origin/main", c.String())
}

// runner returns a GitRunner on the real git in dir (the repository's top
// when dir is "").
func (r *repo) runner(dir string) execGit {
	if dir == "" {
		dir = r.dir
	}
	return execGit{dir: dir, env: r.env()}
}

// execGit runs the real git. It reads the whole output and reports
// ErrOutputTooLarge when the output is longer than maxOutput, as a real
// GitRunner stops reading there.
type execGit struct {
	dir string
	env []string
}

func (g execGit) Git(ctx context.Context, args []string, maxOutput int) ([]byte, int, error) {
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // git with the package's fixed arguments
	cmd.Dir = g.dir
	cmd.Env = g.env
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	if stdout.Len() > maxOutput {
		return nil, 0, fmt.Errorf("git %s: %w", args[1], ErrOutputTooLarge)
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return stdout.Bytes(), exitErr.ExitCode(), nil
	}
	if err != nil {
		return nil, 0, err
	}
	return stdout.Bytes(), 0, nil
}

// failingGit wraps a GitRunner and fails the git subcommand sub (the first
// argument after --no-replace-objects) with err, or, when err is nil, makes
// it exit with exit and print out.
type failingGit struct {
	inner GitRunner
	sub   string
	err   error
	exit  int
	out   []byte
}

func (g failingGit) Git(ctx context.Context, args []string, maxOutput int) ([]byte, int, error) {
	if len(args) > 1 && args[1] == g.sub {
		if g.err != nil {
			return nil, 0, g.err
		}
		return g.out, g.exit, nil
	}
	return g.inner.Git(ctx, args, maxOutput)
}

// testURL is the URL of the PR the tests classify, and testBranch its head
// branch, which names task 0100_sample.
const (
	testOwnerRepo = "https://github.com/example/repo/pull/"
	testNumber    = 41
	testURL       = testOwnerRepo + "41"
	testBranch    = "octo/0100-sample-02"
	testPlan      = "docs/tasks/0100_sample/03_implementation_plan.md"
	otherPlan     = "docs/tasks/0101_other/03_implementation_plan.md"
)

// facts returns the PR facts of the test PR at head, based on main.
func facts(t *testing.T, head CommitID) PRFacts {
	t.Helper()
	p, err := NewPRFacts(testNumber, testURL, head, testBranch, baseMain)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
