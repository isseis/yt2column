//go:build test

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/cmdrunner/testutil"
	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/fixprguard/fixprguardtest"
)

const (
	testPR       = "42"
	testReviewer = "coderabbitai"
	// testSecondReviewer is the second automated reviewer of the tests that
	// pass two --reviewer flags.
	testSecondReviewer = "second-reviewer-bot"
	testBranch         = "feature"
	// testRequest is the text of a review request comment in the tests, and
	// testSecret stands for text GitHub returned that must reach no output.
	testRequest = "please review"
	testSecret  = "secret-marker"
	testTime    = "2026-10-21T00:00:00Z"
	// testFile is the file the initial commit holds and the threads point at.
	testFile = "docs/notes/a.md"

	// testDirMode is the mode of directories a test creates.
	testDirMode = 0o750
	// testRandByte is the byte fixedRand repeats in tests.
	testRandByte = 0xab
	nodesKey     = "nodes"

	sameRepositoryHead = `{"isCrossRepository":false,"headRepository":{"id":"R_1","name":"yt2column"},"headRepositoryOwner":{"id":"U_1","login":"isseis"}}`
)

// testRepo is a work tree on branch feature with one commit, pushed to a
// local bare repository as origin. Every git the test starts gets
// fixprguardtest.Env(Home, dir), where Home is an empty directory, so the
// user's git configuration (commit signing, hooks) cannot reach the test. The
// process's working directory is not changed.
type testRepo struct {
	t    *testing.T
	Dir  string
	Home string
}

// fixtureTemplate is built once by TestMain and copied by newTestRepo.
var fixtureTemplate *fixprguardtest.Template

func newTestRepo(t *testing.T) *testRepo {
	t.Helper()
	root := t.TempDir()
	if err := fixtureTemplate.Copy(root); err != nil {
		t.Fatalf("copy fixture template: %v", err)
	}
	r := &testRepo{t: t, Dir: filepath.Join(root, "work"), Home: filepath.Join(root, "home")}
	r.Git("update-index", "-q", "--refresh")
	return r
}

// buildTestRepoTemplate runs buildTestRepo with real git commands using
// fixprguardtest.Env, for TestMain's BuildTemplate and fixture equivalence tests.
func buildTestRepoTemplate(root string) error {
	work := filepath.Join(root, "work")
	home := filepath.Join(root, "home")
	gitIn := func(dir string, args ...string) error {
		cmd := exec.Command("git", args...) //nolint:gosec // test setup runs git with fixed arguments
		cmd.Dir = dir
		cmd.Env = fixprguardtest.Env(home, dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %v: %w: %s", args, err, out)
		}
		return nil
	}
	gitWork := func(args ...string) error {
		return gitIn(work, args...)
	}
	return buildTestRepo(root, gitIn, gitWork)
}

// buildTestRepo creates the initial repository fixture under root using the
// supplied git callbacks.
func buildTestRepo(root string, gitIn func(dir string, args ...string) error, gitWork func(args ...string) error) error {
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		return fmt.Errorf("create home: %w", err)
	}
	work := filepath.Join(root, "work")
	remote := filepath.Join(root, "remote.git")
	if err := gitIn(root, "init", "-q", "--bare", "--template=", remote); err != nil {
		return err
	}
	if err := gitIn(root, "init", "-q", "--template=", "-b", testBranch, work); err != nil {
		return err
	}
	if err := gitWork("config", "user.name", "Test"); err != nil {
		return err
	}
	if err := gitWork("config", "user.email", "test@example.com"); err != nil {
		return err
	}
	if err := gitWork("config", "commit.gpgSign", "false"); err != nil {
		return err
	}
	if err := pinIgnoreConfig(home, gitWork); err != nil {
		return err
	}
	if err := gitWork("remote", "add", "origin", remote); err != nil {
		return err
	}
	if err := writeFile(work, testFile, "one\n"); err != nil {
		return err
	}
	if err := gitWork("add", "-A"); err != nil {
		return err
	}
	if err := gitWork("commit", "-q", "-m", "initial"); err != nil {
		return err
	}
	return gitWork("push", "-q", "-u", "origin", testBranch)
}

func writeFile(work, name, content string) error {
	path := filepath.Join(work, name)
	if err := os.MkdirAll(filepath.Dir(path), testDirMode); err != nil {
		return fmt.Errorf("create dir for %s: %w", name, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { //nolint:gosec // a path inside the test's temporary repository
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// pinIgnoreConfig makes which files git ignores, and how it compares their
// names, the same on every machine: the global excludes file is an empty
// file under home, and case and Unicode composition are significant, as on a
// Linux CI file system, even on a case-insensitive macOS volume.
func pinIgnoreConfig(home string, gitWork func(...string) error) error {
	excludes := filepath.Join(home, "excludes")
	if err := os.WriteFile(excludes, nil, 0o600); err != nil { //nolint:gosec // a path inside the test's temporary home
		return fmt.Errorf("write excludes: %w", err)
	}
	if err := gitWork("config", "core.excludesFile", excludes); err != nil {
		return err
	}
	if err := gitWork("config", "core.ignorecase", "false"); err != nil {
		return err
	}
	return gitWork("config", "core.precomposeunicode", "false")
}

// Git runs git in the work tree for the test's own setup, outside the tool,
// and returns its output.
func (r *testRepo) Git(args ...string) string {
	r.t.Helper()
	return r.gitIn(r.Dir, args...)
}

func (r *testRepo) gitIn(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // test setup runs git with fixed arguments
	cmd.Dir = dir
	cmd.Env = fixprguardtest.Env(r.Home, dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

// Write writes a file in the work tree, creating its directory.
func (r *testRepo) Write(name, content string) {
	r.t.Helper()
	path := filepath.Join(r.Dir, name)
	if err := os.MkdirAll(filepath.Dir(path), testDirMode); err != nil {
		r.t.Fatalf("create dir for %s: %v", name, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { //nolint:gosec // a path inside the test's temporary repository
		r.t.Fatalf("write %s: %v", name, err)
	}
}

// mustWorktreeDir builds a WorktreeDir for dir or fails the test.
func mustWorktreeDir(t *testing.T, dir string) fixprguard.WorktreeDir {
	t.Helper()
	wd, err := fixprguard.NewWorktreeDir(dir)
	if err != nil {
		t.Fatalf("NewWorktreeDir(%q): %v", dir, err)
	}
	return wd
}

// realGit runs git for real in dir with fixprguardtest.Env(home, dir). A test
// with no repository passes an empty directory of its own as home.
func realGit(dir, home string) cmdrunner.Runner {
	return cmdrunner.NewOS(cmdrunner.Options{Dir: dir, Env: fixprguardtest.Env(home, dir)})
}

// realGitList runs git for real in dir as osEnv's runner for the listing of
// ignored files does: standard error output fails it.
func realGitList(dir, home string) cmdrunner.Runner {
	return cmdrunner.NewOS(cmdrunner.Options{Dir: dir, Env: fixprguardtest.Env(home, dir), StderrIsFailure: true})
}

// Baseline takes a baseline of the repository as begin would.
func (r *testRepo) Baseline() fixprguard.Baseline {
	r.t.Helper()
	base, err := fixprguard.NewWorktree(mustWorktreeDir(r.t, r.Dir), realGit(r.Dir, r.Home), realGitList(r.Dir, r.Home), nil).Baseline(r.t.Context())
	if err != nil {
		r.t.Fatalf("Baseline: %v", err)
	}
	return base
}

// Begin takes a baseline and writes the begin record file, as begin does.
func (r *testRepo) Begin() fixprguard.Baseline {
	r.t.Helper()
	base, err := fixprguard.NewWorktree(mustWorktreeDir(r.t, r.Dir), realGit(r.Dir, r.Home), realGitList(r.Dir, r.Home), nil).Begin(r.t.Context())
	if err != nil {
		r.t.Fatalf("Begin: %v", err)
	}
	return base
}

// ReviewBegin takes review-begin's baseline and writes its begin record
// file, as review-begin does without the fork check.
func (r *testRepo) ReviewBegin() fixprguard.Baseline {
	r.t.Helper()
	base, err := fixprguard.NewWorktree(mustWorktreeDir(r.t, r.Dir), realGit(r.Dir, r.Home), realGitList(r.Dir, r.Home), nil).ReviewBegin(r.t.Context())
	if err != nil {
		r.t.Fatalf("ReviewBegin: %v", err)
	}
	return base
}

// Ignore commits a .gitignore with lines, so the work tree stays clean.
func (r *testRepo) Ignore(lines ...string) {
	r.t.Helper()
	r.Write(".gitignore", strings.Join(lines, "\n")+"\n")
	r.Git("add", "-A")
	r.Git("commit", "-q", "-m", "ignore")
}

// JudgedSet is the judged set ID of the current changes, as inspect would
// print it.
func (r *testRepo) JudgedSet(base fixprguard.Baseline) fixprguard.JudgedSetID {
	r.t.Helper()
	inspection, err := fixprguard.NewWorktree(mustWorktreeDir(r.t, r.Dir), realGit(r.Dir, r.Home), realGitList(r.Dir, r.Home), nil).Inspect(r.t.Context(), base, nil)
	if err != nil {
		r.t.Fatalf("Inspect: %v", err)
	}
	return inspection.JudgedSet
}

// fixedRand reads as an endless run of one byte, so a test knows the nonce.
type fixedRand byte

func (r fixedRand) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(r)
	}
	return len(p), nil
}

// testRun is an env whose gh and make go through fakes expecting exactly the
// scripted steps, whose git runs for real, and whose output is captured. No
// environment variable is set unless a test replaces lookupEnv.
type testRun struct {
	env
	Stdout *bytes.Buffer
	Stderr *bytes.Buffer
}

func newTestRun(t *testing.T, dir, home string, gh []cmdrunnertestutil.Step, makeSteps ...cmdrunnertestutil.Step) *testRun {
	t.Helper()
	return newTestRunWithGH(t, dir, home, cmdrunnertestutil.New(t, gh...), makeSteps...)
}

// newTestRunWithGH is newTestRun with any runner as gh, for a test whose gh
// calls are answered by command instead of by order.
func newTestRunWithGH(t *testing.T, dir, home string, gh cmdrunner.InputRunner, makeSteps ...cmdrunnertestutil.Step) *testRun {
	t.Helper()
	r := &testRun{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}}
	r.env = env{
		dir:       mustWorktreeDir(t, dir),
		gh:        gh,
		git:       realGit(dir, home),
		gitList:   realGitList(dir, home),
		make:      cmdrunnertestutil.New(t, makeSteps...),
		stdout:    r.Stdout,
		stderr:    r.Stderr,
		rand:      fixedRand(testRandByte),
		lookupEnv: func(string) (string, bool) { return "", false },
		// A test of the overall deadline sets a shorter one; a wait test
		// sets a fake clock and a shorter call limit.
		prStateLimit:  prStateLimit,
		waitCallLimit: waitCallLimit,
		clock:         systemClock{},
	}
	return r
}

// Run runs the command line and returns the exit code.
func (r *testRun) Run(t *testing.T, args ...string) int {
	t.Helper()
	return run(t.Context(), args, r.env)
}

// Decode decodes the JSON output into v.
func (r *testRun) Decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Stdout.Bytes(), v); err != nil {
		t.Fatalf("decode output %q: %v", r.Stdout.String(), err)
	}
}

// stopJSON is the stop output as a command document reads it.
type stopJSON struct {
	Stop  string   `json:"stop"`
	Parts []string `json:"parts"`
}

// beginJSON is begin's output as a command document reads it.
type beginJSON struct {
	Baseline     string            `json:"baseline"`
	ProcessCount int               `json:"processCount"`
	Untrusted    []json.RawMessage `json:"untrusted"`
	Nonce        string            `json:"nonce"`
	Threads      string            `json:"threads"`
}

// inspectJSON is inspect's output as a command document reads it.
type inspectJSON struct {
	Changes    int `json:"changes"`
	OutOfScope []struct {
		Path string `json:"path"`
	} `json:"outOfScope"`
}

// StopKind is the stop field of the output.
func (r *testRun) StopKind(t *testing.T) string {
	t.Helper()
	var out stopJSON
	r.Decode(t, &out)
	return out.Stop
}

// args prefixes a subcommand's flags with --protocol.
func args(subcommand string, rest ...string) []string {
	return append([]string{subcommand, "--" + flagProtocol, strconv.Itoa(fixprguard.Protocol)}, rest...)
}

// buildCheckSteps scripts the make targets finish runs, all succeeding.
func buildCheckSteps() []cmdrunnertestutil.Step {
	var steps []cmdrunnertestutil.Step
	for _, stage := range fixprguard.BuildCheckTargets() {
		steps = append(steps, cmdrunnertestutil.Step{Name: "make", Args: []string{stage}})
	}
	return steps
}

func ghStep(out string, err error, args ...string) cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{Name: "gh", Args: args, Out: out, Err: err}
}

func headStep(out string) cmdrunnertestutil.Step {
	return ghStep(out, nil, "pr", "view", testPR, "--json", "isCrossRepository,headRepository,headRepositoryOwner")
}

func repoStep() cmdrunnertestutil.Step {
	return ghStep(`{"nameWithOwner":"isseis/yt2column"}`, nil, "repo", "view", "--json", "nameWithOwner")
}

// interactionLimitsSteps scripts interaction-limits' gh calls: the
// repository, the PR's createdAt, then the --include read of the limits,
// which returns out or fails with err.
func interactionLimitsSteps(createdAt, out string, err error) []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{
		repoStep(),
		ghStep(`{"createdAt":"`+createdAt+`"}`, nil, "pr", "view", testPR, "--json", "createdAt"),
		ghStep(out, err, "api", "--include", "repos/isseis/yt2column/interaction-limits"),
	}
}

// includedOutput is gh api --include output in the shape gh prints: the status
// line ending in "\n", each header line ending in "\r\n", an empty "\r\n"
// line, and the body as sent.
func includedOutput(status int, headers []string, body string) string {
	var b strings.Builder
	b.WriteString("HTTP/2.0 " + strconv.Itoa(status) + " Status\n")
	for _, h := range headers {
		b.WriteString(h + "\r\n")
	}
	b.WriteString("\r\n")
	b.WriteString(body)
	return b.String()
}

func graphqlStep(out string) cmdrunnertestutil.Step {
	return ghStep(out, nil, "api", "graphql", "--input", "-")
}

// roleStep is a permission lookup that answers role for login.
func roleStep(login, role string) cmdrunnertestutil.Step {
	return ghStep("HTTP/2.0 200 OK\r\nContent-Type: application/json\r\n\r\n"+`{"permission":"read","role_name":"`+role+`"}`, nil,
		"api", "--include", "repos/isseis/yt2column/collaborators/"+login+"/permission")
}

// ghComment scripts one review comment; kind is the author's __typename.
type ghComment struct {
	id    int64
	kind  string
	login string
	body  string
}

// ghThread scripts one unresolved review thread on path, or on testFile when
// path is empty.
type ghThread struct {
	id       string
	comments []ghComment
	path     string
}

// reviewerThread is thread 1, opened by the reviewer bot with body.
func reviewerThread(body string) ghThread {
	return ghThread{id: testThreadID, comments: []ghComment{{id: 1, kind: "Bot", login: testReviewer, body: body}}}
}

// botThread is thread n, opened by the bot login with comment n.
func botThread(n int, login string) ghThread {
	return ghThread{id: "PRRT_t" + strconv.Itoa(n), comments: []ghComment{{id: int64(n), kind: "Bot", login: login}}}
}

// reviewerFlags is one --reviewer flag per name, in order.
func reviewerFlags(names ...string) []string {
	var flags []string
	for _, name := range names {
		flags = append(flags, "--"+flagReviewer, name)
	}
	return flags
}

// userThread is thread 1, opened by the user login.
func userThread(login string) ghThread {
	return ghThread{id: testThreadID, comments: []ghComment{{id: 1, kind: "User", login: login}}}
}

// testThreadID is the ID of the one thread a test scripts.
const testThreadID = "PRRT_t1"

func (th ghThread) json(withBody bool) map[string]any {
	path := th.path
	if path == "" {
		path = testFile
	}
	nodes := make([]any, 0, len(th.comments))
	for _, c := range th.comments {
		node := map[string]any{
			"databaseId":   c.id,
			"url":          "https://github.com/isseis/yt2column/pull/42#discussion_r" + strconv.FormatInt(c.id, 10),
			"path":         path,
			"line":         1,
			"author":       map[string]any{"__typename": c.kind, "login": c.login},
			"createdAt":    testTime,
			"updatedAt":    testTime,
			"lastEditedAt": nil,
		}
		if withBody {
			node["body"] = c.body
		}
		nodes = append(nodes, node)
	}
	return map[string]any{
		"id":         th.id,
		"isResolved": false,
		"comments":   map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, nodesKey: nodes},
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode test response: %v", err)
	}
	return string(data)
}

// threadsPage is one stage-one page holding threads, without bodies.
func threadsPage(t *testing.T, more bool, threads ...ghThread) string {
	t.Helper()
	return stageOnePage(t, more, false, threads...)
}

// stageOnePage is one stage-one page holding threads, with their comment
// bodies when withBody is set: a response stage one's query does not ask
// for, which a test uses to put a body where the parse must ignore it.
func stageOnePage(t *testing.T, more, withBody bool, threads ...ghThread) string {
	t.Helper()
	nodes := make([]any, 0, len(threads))
	for _, th := range threads {
		nodes = append(nodes, th.json(withBody))
	}
	pageInfo := map[string]any{"hasNextPage": more, "endCursor": nil}
	if more {
		pageInfo["endCursor"] = "cursor"
	}
	return mustJSON(t, map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
		"reviewThreads": map[string]any{"pageInfo": pageInfo, nodesKey: nodes},
	}}}})
}

// threadBodies is a stage-two response holding threads with bodies.
func threadBodies(t *testing.T, threads ...ghThread) string {
	t.Helper()
	nodes := make([]any, 0, len(threads))
	for _, th := range threads {
		nodes = append(nodes, th.json(true))
	}
	return mustJSON(t, map[string]any{"data": map[string]any{nodesKey: nodes}})
}

// fingerprintOf is the fingerprint list prints for th, the value a session
// passes back with --thread or --fingerprint; lookups script the permission
// lookups th's authors need.
func fingerprintOf(t *testing.T, th ghThread, lookups ...cmdrunnertestutil.Step) string {
	t.Helper()
	steps := append([]cmdrunnertestutil.Step{headStep(sameRepositoryHead), repoStep(), graphqlStep(threadsPage(t, false, th))}, lookups...)
	r := newTestRun(t, t.TempDir(), t.TempDir(), steps)
	if code := r.Run(t, args(cmdList, "--reviewer", testReviewer, testPR)...); code != exitContinue {
		t.Fatalf("list exit %d: %s", code, r.Stderr)
	}
	var out struct {
		Threads []struct {
			Fingerprint string `json:"fingerprint"`
		} `json:"threads"`
	}
	r.Decode(t, &out)
	if len(out.Threads) != 1 {
		t.Fatalf("list threads = %d, want 1", len(out.Threads))
	}
	return out.Threads[0].Fingerprint
}

// accept is the --accept or --thread value naming th.
func accept(t *testing.T, th ghThread) string {
	t.Helper()
	return th.id + "=" + fingerprintOf(t, th)
}

// fenceLines splits a fenced block into its lines, failing unless it ends in
// a newline.
func fenceLines(t *testing.T, block string) []string {
	t.Helper()
	rest, ok := strings.CutSuffix(block, "\n")
	if !ok {
		t.Fatalf("block does not end in a newline: %q", block)
	}
	return strings.Split(rest, "\n")
}

// validBaseline is a baseline token that fits the grammar, for a command
// line that must fail for another reason. Its version must follow the
// package's baselineVersion, or ParseBaseline rejects it here.
func validBaseline(t *testing.T) string {
	t.Helper()
	const hexDigest, hexOID = 64, 40
	digest := strings.Repeat("a", hexDigest)
	token := strings.Join([]string{"v4", strings.Repeat("1", hexOID), digest, "none", digest, digest, digest, digest, digest, digest}, ".")
	if _, err := fixprguard.ParseBaseline(token); err != nil {
		t.Fatalf("test setup: baseline %q: %v", token, err)
	}
	return token
}

// validMergeGateBaseline is a review-begin token ParseMergeGateBaseline
// accepts: validBaseline's fields under the merge gate's version.
func validMergeGateBaseline(t *testing.T) string {
	t.Helper()
	_, fields, _ := strings.Cut(validBaseline(t), ".")
	token := "mg4." + fields
	if _, err := fixprguard.ParseMergeGateBaseline(token); err != nil {
		t.Fatalf("test setup: baseline %q: %v", token, err)
	}
	return token
}

// requireNonRoot fails the test when it runs as root, where permission
// failures cannot be produced. Such a run is an unsupported environment, so it
// fails instead of being skipped silently.
func requireNonRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Fatal("unsupported test environment: permission-failure tests require a non-root user")
	}
}

// chmodForTest changes path's mode and restores the original mode at cleanup,
// registered after any t.TempDir of the caller, so the directory can be
// removed afterwards.
func chmodForTest(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	original := info.Mode().Perm()
	if err := os.Chmod(path, mode); err != nil { //nolint:gosec // a path inside the test's temporary directory, made unreadable on purpose
		t.Fatalf("chmod %s: %v", path, err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(path, original) //nolint:gosec // restores the mode the test changed
	})
}

// validRelayToken is a take token ParseRelayToken accepts: three digests,
// then validBaseline's fields under the relay baseline's version.
func validRelayToken(t *testing.T) string {
	t.Helper()
	const hexDigest = 64
	digest := strings.Repeat("a", hexDigest)
	_, rest, _ := strings.Cut(validBaseline(t), ".")
	token := strings.Join([]string{"rt1", "relay-0123456789abcdef", digest, digest, digest, "rb4", rest}, ".")
	if _, err := fixprguard.ParseRelayToken(token); err != nil {
		t.Fatalf("test setup: take token %q: %v", token, err)
	}
	return token
}
