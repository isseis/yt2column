//go:build test

package mergepr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/numreserve"
)

const (
	testPRNumber = 42
	testHeadOID  = "2222222222222222222222222222222222222222"
	testOtherOID = "4444444444444444444444444444444444444444"
	testMergeOID = "3333333333333333333333333333333333333333"
)

var testState = State{
	Number:      testPRNumber,
	HeadRefName: "feature/foo",
	HeadRefOID:  testHeadOID,
	BaseRefName: "main",
	Title:       "Test PR",
	URL:         "https://github.com/isseis/yt2column/pull/42",
}

// serialEnv is the environment variable requireSerial sets. Nothing reads it:
// setting it with t.Setenv is what makes the test refuse to run in parallel.
const serialEnv = "YT2COLUMN_MERGEPR_TEST_SERIAL"

// requireSerial marks the calling test as one that must not run in parallel,
// for a reason Go cannot see (it replaces a package variable, or it runs a
// script it just wrote). It sets an
// environment variable nothing reads with t.Setenv, which panics if the test
// or any ancestor has called t.Parallel, so a later t.Parallel() added by
// someone who has not read the test's Serial: comment fails the test instead
// of racing. Call it first in the test.
func requireSerial(t *testing.T) {
	t.Helper()
	t.Setenv(serialEnv, "1")
}

// commandStep scripts one expected command and its result.
type commandStep struct {
	name string
	args []string
	out  string
	err  error
	// hook, when set, runs inside the call with the arguments as given, so a
	// test can look at a file that exists only while the command runs.
	hook func(args []string)
}

// anyBodyFile stands in a step's arguments for the value after --body-file,
// a path the tool makes at random.
const anyBodyFile = "<any body file>"

// maskBodyFile returns args with the value after --body-file replaced by
// anyBodyFile.
func maskBodyFile(args []string) []string {
	masked := slices.Clone(args)
	for i := range len(masked) - 1 {
		if masked[i] == "--body-file" {
			masked[i+1] = anyBodyFile
		}
	}
	return masked
}

func gitStep(out string, args ...string) commandStep {
	return commandStep{name: gitCommand, args: args, out: out}
}

func ghStep(out string, args ...string) commandStep {
	return commandStep{name: ghCommand, args: args, out: out}
}

// fakeRunner replays a fixed command sequence and fails the test on the first
// mismatch or extra call, so a test cannot pass by skipping a step.
type fakeRunner struct {
	t     testing.TB
	steps []commandStep
	index int
}

// Run implements Runner.
func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	if f.index >= len(f.steps) {
		f.t.Fatalf("command %d: unexpected call %s %q", f.index+1, name, args)
	}
	step := f.steps[f.index]
	f.index++
	compared := args
	if slices.Contains(step.args, anyBodyFile) {
		compared = maskBodyFile(args)
	}
	if name != step.name || !slices.Equal(compared, step.args) {
		f.t.Fatalf("command %d = %s %q, want %s %q", f.index, name, args, step.name, step.args)
	}
	if step.hook != nil {
		step.hook(args)
	}
	return []byte(step.out), step.err
}

// done asserts that every scripted command ran.
func (f *fakeRunner) done() {
	f.t.Helper()
	if f.index != len(f.steps) {
		f.t.Errorf("ran %d commands, want %d", f.index, len(f.steps))
	}
}

// checkCall records one call of the protocol-number check: the head and base
// it was given and how many scripted commands had run before it.
type checkCall struct {
	head, base string
	index      int
	// ciCalls is how many gh calls the CI check had made before the protocol
	// check ran, so a test can tell that the check ran before the CI wait.
	ciCalls int
}

// fakeChecker stands in for the protocol-number check. It returns the result
// it was given and records each call with the fake runner's position, so a
// test can tell which commands ran before the check.
type fakeChecker struct {
	runner  *fakeRunner
	ci      *fakeCI
	summary protocolSummary
	err     error
	calls   []checkCall
}

func (f *fakeChecker) check(_ context.Context, headOID, baseRefName string) (protocolSummary, error) {
	f.calls = append(f.calls, checkCall{head: headOID, base: baseRefName, index: f.runner.index, ciCalls: len(f.ci.calls)})
	return f.summary, f.err
}

// testSummary is the summary the passing fake check returns.
var testSummary = protocolSummary{
	MainOID:   testOtherOID,
	HeadOID:   testHeadOID,
	MainTools: map[string]protocolValue{"alpha": {State: protocolPresent, Value: 1}},
}

// numberCall records one call of the number check: the head and branch it
// was given and how many scripted commands had run before it.
type numberCall struct {
	head, branch string
	index        int
	// ciCalls is how many gh calls the CI check had made before the number
	// check ran, so a test can tell that the check ran after the CI wait.
	ciCalls int
}

// fakeNumbers stands in for the number check. It returns the findings and
// error it was given and records each call with the fake runner's position,
// so a test can tell which commands ran before the check.
type fakeNumbers struct {
	runner *fakeRunner
	ci     *fakeCI
	issues []numreserve.AddedNumberIssue
	err    error
	calls  []numberCall
}

func (f *fakeNumbers) CheckAdded(_ context.Context, head, headBranch string) ([]numreserve.AddedNumberIssue, error) {
	f.calls = append(f.calls, numberCall{head: head, branch: headBranch, index: f.runner.index, ciCalls: len(f.ci.calls)})
	return f.issues, f.err
}

// ciRepoOutput is what the fake gh prints for "gh repo view".
const ciRepoOutput = `{"nameWithOwner":"isseis/yt2column"}`

// ciReply is one scripted answer of the fake gh to a GraphQL check query.
type ciReply struct {
	out string
	err error
}

// fakeCI stands in for the gh calls that read GitHub Actions checks. It
// answers "gh repo view" with repoOut (or repoErr) and each GraphQL query with
// the next reply, repeating the last one when the replies run out, and records
// every call so a test can count them.
type fakeCI struct {
	t       testing.TB
	repoErr error
	replies []ciReply
	queries int      // GraphQL queries answered so far
	calls   []string // "repo" or "graphql", in order
}

func newFakeCI(t testing.TB, replies ...ciReply) *fakeCI {
	t.Helper()
	return &fakeCI{t: t, replies: replies}
}

// Run implements Runner.
func (f *fakeCI) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.t.Helper()
	if name != ghCommand {
		f.t.Fatalf("CI call ran %s %q, want gh", name, args)
	}
	switch {
	case slices.Equal(args, []string{"repo", "view", "--json", "nameWithOwner"}):
		f.calls = append(f.calls, "repo")
		return []byte(ciRepoOutput), f.repoErr
	case len(args) >= 2 && args[0] == "api" && args[1] == "graphql":
		for _, want := range []string{"owner=isseis", "name=yt2column", "number=42"} {
			if !slices.Contains(args, want) {
				f.t.Fatalf("GraphQL call %q lacks %q", args, want)
			}
		}
		f.calls = append(f.calls, "graphql")
		reply := f.replies[min(f.queries, len(f.replies)-1)]
		f.queries++
		return []byte(reply.out), reply.err
	default:
		f.t.Fatalf("unexpected CI call gh %q", args)
		return nil, nil
	}
}

// ciRun returns the JSON of one LATEST check run that is completed with
// conclusion.
func ciRun(name, conclusion string) string {
	return `{"name":"` + name + `","status":"COMPLETED","conclusion":"` + conclusion + `","url":"https://github.com/isseis/yt2column/actions/runs/1/job/1"}`
}

// ciSuite returns the JSON of one check suite of app with the given runs.
func ciSuite(app, status, conclusion string, runs ...string) string {
	return `{"app":{"slug":"` + app + `"},"status":"` + status + `","conclusion":"` + conclusion +
		`","createdAt":"2026-11-25T00:00:00Z","workflowRun":null,"checkRuns":{"pageInfo":{"hasNextPage":false},"nodes":[` +
		strings.Join(runs, ",") + `]}}`
}

// ciResponse returns the GraphQL response for a pull request whose head is
// head and whose head commit carries suites.
func ciResponse(head string, suites ...string) string {
	return `{"data":{"repository":{"pullRequest":{"headRefOid":"` + head + `","commits":{"nodes":[{"commit":{"oid":"` + head +
		`","checkSuites":{"pageInfo":{"hasNextPage":false},"nodes":[` + strings.Join(suites, ",") + `]}}}]}}}}}`
}

// newTool returns a Tool on a scripted runner whose protocol-number check
// passes with testSummary and whose number check finds nothing.
func newTool(t testing.TB, steps ...commandStep) (*Tool, *fakeRunner) {
	t.Helper()
	tool, runner, _ := newCheckedTool(t, nil, steps...)
	return tool, runner
}

// newCheckedTool returns a Tool on a scripted runner whose protocol-number
// check returns checkErr, or passes with testSummary when checkErr is nil.
func newCheckedTool(t testing.TB, checkErr error, steps ...commandStep) (*Tool, *fakeRunner, *fakeChecker) {
	t.Helper()
	runner := &fakeRunner{t: t, steps: steps}
	ci := newFakeCI(t, ciReply{out: ciResponse(testHeadOID, ciSuite("github-actions", "COMPLETED", "SUCCESS", ciRun("test", "SUCCESS")))})
	checker := &fakeChecker{runner: runner, ci: ci, summary: testSummary, err: checkErr}
	if checkErr != nil {
		checker.summary = protocolSummary{}
	}
	tool := New(runner, &fakeNumbers{runner: runner, ci: ci})
	tool.mainFetch = runner
	tool.ci = ci
	tool.ciWait = defaultCIWait()
	tool.ciWait.Sleep = func(context.Context, time.Duration) error { return nil }
	tool.protocol = checker
	source := newFakeSource(t)
	source.runner = runner
	tool.corrections = source
	return tool, runner, checker
}

// newNumberedTool returns a Tool on a scripted runner whose protocol-number
// check passes and whose number check returns issues and err.
func newNumberedTool(t testing.TB, issues []numreserve.AddedNumberIssue, err error, steps ...commandStep) (*Tool, *fakeRunner, *fakeNumbers) {
	t.Helper()
	tool, runner, _ := newCheckedTool(t, nil, steps...)
	numbers := &fakeNumbers{runner: runner, ci: tool.ci.(*fakeCI), issues: issues, err: err}
	tool.numbers = numbers
	return tool, runner, numbers
}

func writeTempFile(t testing.TB, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

// writeStateFileRecording writes a state file that records workDir as the
// directory Prepare created, so a test can exercise work-directory removal and
// its provenance check. It also writes the marker file Prepare puts in that
// directory, so removal accepts the directory.
func writeStateFileRecording(t *testing.T, dir, workDir string) string {
	t.Helper()
	state := testState
	state.WorkDir = workDir
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("encode state: %v", err)
	}
	writeTempFile(t, dir, markerFileName, markerContent)
	return writeTempFile(t, dir, stateFileName, string(data))
}

func writeScript(t testing.TB, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "helper.sh")
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil { //nolint:gosec // the helper script must be executable
		t.Fatalf("write helper script: %v", err)
	}
	return path
}

// invalidBaseNames are base branch names that refs/remotes/origin/<name>
// makes an invalid ref name.
var invalidBaseNames = []string{"main^", "a:b", "a..b", "x~1", ""}

// hardened returns the arguments the reader passes git for args.
func hardened(args ...string) []string {
	return append(cmdrunner.GitHardening(), args...)
}

// fakeCorrectionSource stands in for the correction-line reading. It returns
// fixed range lines and merge-commit lines, records the arguments it was
// given, and reads trailers with the production git, so a check that depends
// on how git reads trailers is checked against git itself.
type fakeCorrectionSource struct {
	lines     []correctionLine
	err       error
	merged    [][]byte
	mergedErr error
	// trailFailAt makes the n-th trailers call fail (1-based); 0 never.
	trailFailAt int
	trailCalls  int
	real        *gitCorrectionSource
	gotBase     string // the base rangeLines or mergedLines was last given
	gotHead     string // the head rangeLines was last given
	gotMerge    string // the merge commit mergedLines was last given
	// runner, when set, gives the position each call is recorded at, as
	// fakeChecker records its calls, so a test can tell which commands ran
	// before a reading.
	runner *fakeRunner
	calls  []sourceCall
	// onRange, when set, runs inside each rangeLines call, so a test can
	// change a file while the correction check runs.
	onRange func()
}

// sourceCall records one reading: which method ran and how many scripted
// commands had run before it (-1 without a runner).
type sourceCall struct {
	method string
	index  int
}

func (f *fakeCorrectionSource) record(method string) {
	index := -1
	if f.runner != nil {
		index = f.runner.index
	}
	f.calls = append(f.calls, sourceCall{method: method, index: index})
}

func (f *fakeCorrectionSource) rangeLines(_ context.Context, base, head string) ([]correctionLine, error) {
	f.record("rangeLines")
	if f.onRange != nil {
		f.onRange()
	}
	f.gotBase, f.gotHead = base, head
	return f.lines, f.err
}

func (f *fakeCorrectionSource) mergedLines(_ context.Context, base, merge string) ([][]byte, error) {
	f.record("mergedLines")
	f.gotBase, f.gotMerge = base, merge
	return f.merged, f.mergedErr
}

func (f *fakeCorrectionSource) trailers(ctx context.Context, message []byte) ([]byte, error) {
	f.trailCalls++
	if f.trailCalls == f.trailFailAt {
		return nil, fmt.Errorf("%w: git interpret-trailers failed", errCorrectionUnreadable)
	}
	return f.real.trailers(ctx, message)
}

func newFakeSource(t testing.TB, lines ...correctionLine) *fakeCorrectionSource {
	t.Helper()
	return &fakeCorrectionSource{lines: lines, real: newGitCorrectionSource(t.TempDir())}
}

// IsPreviousNotDiscarded reports whether err says prepare --discard-state
// could not remove the previous preparation.
func IsPreviousNotDiscarded(err error) bool {
	return errors.Is(err, errPreviousNotDiscarded)
}

// WriteStaleWorkDir writes, under parent, a work directory of the shape
// Prepare makes (its marker file and a state file that records it) holding a
// body file left by an earlier build-body call. It returns the state file's
// path and the stale body file's path, so a test outside this package can
// tell which operation ran by what is left in the directory.
func WriteStaleWorkDir(t *testing.T, parent string) (statePath, staleBody string) {
	t.Helper()
	workDir := filepath.Join(parent, workDirPrefix+"stale")
	if err := os.Mkdir(workDir, 0o700); err != nil {
		t.Fatalf("make work directory: %v", err)
	}
	statePath = writeStateFileRecording(t, workDir, workDir)
	staleBody = writeTempFile(t, workDir, messageBodyFileName, "stale body\n")
	return statePath, staleBody
}
