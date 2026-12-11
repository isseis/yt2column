//go:build test

package main

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/cmdrunner/testutil"
	"github.com/isseis/yt2column/internal/fixprguard"
)

const (
	// prHead is the PR head every fixture reports; prOtherHead is another
	// commit.
	prHead      = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	prOtherHead = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	// prDate is the Date header of every --include response.
	prDate = "Fri, 20 Nov 2026 10:05:00 GMT"
	// elidedQuery stands for the GraphQL query text ci-checks passes, which
	// ghci does not export; elideQuery puts it in place of the real one.
	elidedQuery = "query=..."
)

// elideQuery passes every call to inner with a "query=..." argument replaced
// by elidedQuery, so a Fake step can name ci-checks' GraphQL call.
type elideQuery struct{ inner cmdrunner.InputRunner }

func (e elideQuery) args(args []string) []string {
	out := slices.Clone(args)
	for i, a := range out {
		if strings.HasPrefix(a, "query=") {
			out[i] = elidedQuery
		}
	}
	return out
}

func (e elideQuery) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return e.inner.Run(ctx, name, e.args(args)...)
}

func (e elideQuery) RunInput(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	return e.inner.RunInput(ctx, stdin, name, e.args(args)...)
}

// ghFailed is a failed gh call whose output and standard error carry
// testSecret, which must reach no output.
func ghFailed() error {
	return &cmdrunner.ExitError{Code: 1, Stdout: []byte(testSecret), Stderr: []byte("gh: " + testSecret)}
}

// included is a 200 --include response with prDate and a header carrying
// testSecret.
func included(body string) string {
	return includedOutput(200, []string{"Date: " + prDate, "X-Marker: " + testSecret}, body)
}

func apiIncluded(body, path string) cmdrunnertestutil.Step {
	return ghStep(included(body), nil, "api", "--include", "repos/isseis/yt2column/"+path)
}

// The fixtures: the gh steps of one item, in the order the tool calls them,
// and the flags pr-state and the standalone subcommand take for it.

func ilOKSteps() []cmdrunnertestutil.Step {
	return interactionLimitsSteps("2026-11-05T00:00:00Z",
		included(`{"limit":"collaborators_only","origin":"`+testSecret+`","expires_at":"2027-05-02T21:30:10Z"}`), nil)
}

func ilFailedSteps() []cmdrunnertestutil.Step {
	return interactionLimitsSteps("2026-11-05T00:00:00Z", "", &cmdrunner.ExitError{
		Code: 1, Stdout: []byte(includedOutput(403, nil, `{"message":"`+testSecret+`"}`)), Stderr: []byte(testSecret),
	})
}

// baseSteps read the base head: the repository, then the PR without
// --include.
func baseSteps(out string, err error) []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{repoStep(), ghStep(out, err, "api", "repos/isseis/yt2column/pulls/"+testPR)}
}

func baseOK(sha string) []cmdrunnertestutil.Step {
	return baseSteps(`{"head":{"sha":"`+sha+`"},"title":"`+testSecret+`"}`, nil)
}

var (
	mentionFlags = []string{
		"--observed-bot", "coderabbit=" + testReviewer, "--observed-bot", "sourcery=sourcery-ai",
		"--request", "@coderabbitai review", "--request", "@sourcery-ai review",
	}
	// One review-state row per profile: --review and --review-request for
	// pr-state, and the standalone subcommand's flags for the same row.
	coderabbitReview = []string{"--review", "coderabbit=" + testReviewer, "--review-request", "coderabbit=" + testRequest}
	sourceryReview   = []string{"--review", "sourcery=sourcery-ai", "--review-request", "sourcery=sourcery req"}
	coderabbitAlone  = []string{"--profile", "coderabbit", "--reviewer", testReviewer, "--request", testRequest}
	sourceryAlone    = []string{"--profile", "sourcery", "--reviewer", "sourcery-ai", "--request", "sourcery req"}
)

// mentionsOKSteps puts testSecret in a conversation comment, a line comment,
// and a review, so each body source enters pr-state.
func mentionsOKSteps() []cmdrunnertestutil.Step {
	comments := `[{"id":3,"user":{"login":"mallory","type":"User"},"body":"@sourceryai ` + testSecret +
		`","created_at":"2026-11-20T10:02:00Z","updated_at":"2026-11-20T10:02:00Z","html_url":"https://github.com/isseis/yt2column/pull/42#issuecomment-3"}]`
	lineComments := `[{"id":4,"user":{"login":"mallory","type":"User"},"body":"@sourceryai ` + testSecret +
		`","created_at":"2026-11-20T10:02:00Z","updated_at":"2026-11-20T10:02:00Z","html_url":"https://github.com/isseis/yt2column/pull/42#discussion_r4"}]`
	reviews := `[{"id":5,"user":{"login":"mallory","type":"User"},"body":"@sourceryai ` + testSecret +
		`","submitted_at":"2026-11-20T10:02:00Z","html_url":"https://github.com/isseis/yt2column/pull/42#pullrequestreview-5"}]`
	return []cmdrunnertestutil.Step{
		repoStep(),
		ghStep(`{"login":"isseis"}`, nil, "api", "user"),
		apiIncluded(comments, "issues/"+testPR+"/comments?per_page=100&page=1"),
		apiIncluded(lineComments, "pulls/"+testPR+"/comments?per_page=100&page=1"),
		apiIncluded(reviews, "pulls/"+testPR+"/reviews?per_page=100&page=1"),
	}
}

func mentionsFailedSteps() []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{repoStep(), ghStep("", ghFailed(), "api", "user")}
}

// reviewHeadSteps read review-state's repository, the PR's head (sha), and
// the user: the steps of every row before its comments.
func reviewHeadSteps(sha string) []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{
		repoStep(),
		apiIncluded(`{"head":{"sha":"`+sha+`"},"title":"`+testSecret+`"}`, "pulls/"+testPR),
		ghStep(`{"login":"isseis"}`, nil, "api", "user"),
	}
}

// coderabbitSteps is a coderabbit row with no request comment: state none.
func coderabbitSteps(sha string) []cmdrunnertestutil.Step {
	return append(reviewHeadSteps(sha), apiIncluded(`[]`, "issues/"+testPR+"/comments?per_page=100&page=1"))
}

func coderabbitFailedSteps() []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{repoStep(), ghStep("", ghFailed(), "api", "--include", "repos/isseis/yt2column/pulls/"+testPR)}
}

// sourcerySteps is a sourcery row with no request comment, which still reads
// the check runs for its automatic review; the run's title and details URL
// carry testSecret.
func sourcerySteps(sha string) []cmdrunnertestutil.Step {
	gql := `{"data":{"repository":{"pullRequest":{"headRefOid":"` + sha + `","commits":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[` +
		`{"commit":{"oid":"` + sha + `","checkSuites":{"pageInfo":{"hasNextPage":false},"nodes":[{"app":{"slug":"sourcery-ai"},"checkRuns":{"pageInfo":{"hasNextPage":false},"nodes":[` +
		`{"name":"Sourcery review","status":"COMPLETED","conclusion":"SUCCESS","title":"` + testSecret + `","startedAt":"2026-11-20T10:01:00Z",` +
		`"completedAt":"2026-11-20T10:03:00Z","url":"https://github.com/isseis/yt2column/runs/21","detailsUrl":"https://example.com/` + testSecret + `"}]}}]}}}]}}}}}`
	return append(coderabbitSteps(sha), graphqlStep(gql))
}

func listOKSteps(t *testing.T) []cmdrunnertestutil.Step {
	t.Helper()
	return []cmdrunnertestutil.Step{headStep(sameRepositoryHead), repoStep(), graphqlStep(threadsPage(t, false, reviewerThread(testSecret)))}
}

func listCrossSteps() []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{headStep(`{"isCrossRepository":true,"headRepository":{"id":"R_2"}}`)}
}

// ciSteps read the repository and the CI checks of a PR whose head is sha.
func ciSteps(sha string, err error) []cmdrunnertestutil.Step {
	out := ""
	if err == nil {
		out = `{"data":{"repository":{"pullRequest":{"headRefOid":"` + sha + `","commits":{"nodes":[` +
			`{"commit":{"oid":"` + sha + `","checkSuites":{"pageInfo":{"hasNextPage":false},"nodes":[` +
			`{"app":{"slug":"github-actions"},"status":"COMPLETED","conclusion":"SUCCESS","createdAt":"2026-11-20T10:00:00Z",` +
			`"workflowRun":{"workflow":{"name":"CI"}},"checkRuns":{"pageInfo":{"hasNextPage":false},"nodes":[` +
			`{"name":"Test","status":"COMPLETED","conclusion":"SUCCESS","url":"https://github.com/isseis/yt2column/runs/1"}]}}]}}}]}}}}}`
	}
	return []cmdrunnertestutil.Step{
		repoStep(),
		ghStep(out, err, "api", "graphql", "-f", "owner=isseis", "-f", "name=yt2column", "-F", "number="+testPR, "-f", elidedQuery),
	}
}

// joinSteps concatenates step lists in order.
func joinSteps(lists ...[]cmdrunnertestutil.Step) []cmdrunnertestutil.Step {
	var out []cmdrunnertestutil.Step
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// prStateRun runs a pr-state or standalone command line against a
// stepRunner that expects exactly steps.
func prStateRun(t *testing.T, steps []cmdrunnertestutil.Step, line []string) (*testRun, int) {
	t.Helper()
	r := newTestRunWithGH(t, t.TempDir(), t.TempDir(), elideQuery{newStepRunner(t, steps)})
	return r, r.Run(t, line...)
}

// stepRunner answers steps in order, like cmdrunnertestutil.Fake, except
// that a run of adjacent mentions reads (mentionsRead) may arrive in any
// order: mentions reads its three endpoints concurrently. Every other step
// must come in the order given. It is safe for concurrent calls, and reports
// a mismatch with Errorf and an error result, never Fatalf, since a call may
// come from a goroutine other than the test's.
type stepRunner struct {
	t     *testing.T
	mu    sync.Mutex
	steps []cmdrunnertestutil.Step
	used  []bool
	next  int // the first step not yet used
}

var errUnexpectedStep = errors.New("unexpected command")

func newStepRunner(t *testing.T, steps []cmdrunnertestutil.Step) *stepRunner {
	s := &stepRunner{t: t, steps: steps, used: make([]bool, len(steps))}
	t.Cleanup(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.next != len(s.steps) {
			t.Errorf("ran up to step %d of %d scripted commands", s.next, len(s.steps))
		}
	})
	return s
}

// mentionsRead reports whether step is the first page of one of the three
// endpoints mentions reads concurrently.
func mentionsRead(step cmdrunnertestutil.Step) bool {
	if step.Name != "gh" || len(step.Args) != 3 || step.Args[0] != "api" || step.Args[1] != "--include" {
		return false
	}
	switch step.Args[2] {
	case "repos/isseis/yt2column/issues/" + testPR + "/comments?per_page=100&page=1",
		"repos/isseis/yt2column/pulls/" + testPR + "/comments?per_page=100&page=1",
		"repos/isseis/yt2column/pulls/" + testPR + "/reviews?per_page=100&page=1":
		return true
	}
	return false
}

func (s *stepRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return s.RunInput(ctx, nil, name, args...)
}

func (s *stepRunner) RunInput(_ context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	match := func(i int) bool {
		return !s.used[i] && s.steps[i].Name == name && slices.Equal(s.steps[i].Args, args)
	}
	found := -1
	if s.next < len(s.steps) {
		if match(s.next) {
			found = s.next
		} else if mentionsRead(s.steps[s.next]) {
			for i := s.next + 1; i < len(s.steps) && mentionsRead(s.steps[i]); i++ {
				if match(i) {
					found = i
					break
				}
			}
		}
	}
	if found < 0 {
		s.t.Errorf("command after step %d: unexpected call %s %q", s.next, name, args)
		return nil, errUnexpectedStep
	}
	s.used[found] = true
	for s.next < len(s.steps) && s.used[s.next] {
		s.next++
	}
	step := s.steps[found]
	if step.Err != nil {
		return nil, step.Err
	}
	return []byte(step.Out), nil
}

// prStateLine is a pr-state command line reading items, with the value
// flags in rest and the PR last.
func prStateLine(items []string, rest ...string) []string {
	var flags []string
	for _, item := range items {
		flags = append(flags, "--"+flagRead, item)
	}
	return args(cmdPRState, append(append(flags, rest...), testPR)...)
}

// prStateJSON is pr-state's output with each item left raw.
type prStateJSON struct {
	Protocol         int                        `json:"protocol"`
	Stop             *string                    `json:"stop"`
	Items            map[string]json.RawMessage `json:"items"`
	NotRead          []string                   `json:"notRead"`
	DeadlineExceeded bool                       `json:"deadlineExceeded"`
	HeadMatch        *struct {
		Base   string `json:"base"`
		Result string `json:"result"`
		Reason string `json:"reason"`
	} `json:"headMatch"`
}

func decodePRState(t *testing.T, r *testRun) prStateJSON {
	t.Helper()
	var out prStateJSON
	r.Decode(t, &out)
	return out
}

// sameJSON fails the test unless got and want hold the same JSON value.
func sameJSON(t *testing.T, label string, got, want []byte) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("%s: decode %s: %v", label, got, err)
	}
	if err := json.Unmarshal(want, &w); err != nil {
		t.Fatalf("%s: decode %s: %v", label, want, err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("%s:\n got  %s\n want %s", label, got, want)
	}
}

// standalone runs a standalone subcommand over steps and returns its
// standard output.
func standalone(t *testing.T, steps []cmdrunnertestutil.Step, line []string, wantCode int) []byte {
	t.Helper()
	r, code := prStateRun(t, steps, line)
	if code != wantCode {
		t.Fatalf("%s: exit %d, want %d (%s)", line[0], code, wantCode, r.Stderr)
	}
	return r.Stdout.Bytes()
}

// itemFixture is one item of a pr-state run: its gh steps there, and the
// standalone command line and exit code that print the same result over the
// same steps.
type itemFixture struct {
	steps []cmdrunnertestutil.Step
	line  []string
	code  int
}

// allItemsCase is a pr-state run of the six items with the given fixtures,
// two review-state rows, and the base read when headMatch needs it.
type allItemsCase struct {
	head, il, mentions, list, ci itemFixture
	reviews                      []itemFixture
	base                         []cmdrunnertestutil.Step
}

func (c allItemsCase) prStateSteps() []cmdrunnertestutil.Step {
	steps := joinSteps(c.head.steps, c.il.steps, c.base, c.mentions.steps)
	for _, r := range c.reviews {
		steps = append(steps, r.steps...)
	}
	return joinSteps(steps, c.list.steps, c.ci.steps)
}

// okItems is every item read successfully, at prHead.
func okItems(t *testing.T) allItemsCase {
	t.Helper()
	return allItemsCase{
		head:     itemFixture{steps: []cmdrunnertestutil.Step{headStep(sameRepositoryHead)}, line: args(cmdHead, testPR)},
		il:       itemFixture{steps: ilOKSteps(), line: args(cmdInteractionLimits, testPR)},
		base:     baseOK(prHead),
		mentions: itemFixture{steps: mentionsOKSteps(), line: args(cmdMentions, append(slices.Clone(mentionFlags), testPR)...)},
		reviews: []itemFixture{
			{steps: coderabbitSteps(prHead), line: args(cmdReviewState, append(slices.Clone(coderabbitAlone), testPR)...)},
			{steps: sourcerySteps(prHead), line: args(cmdReviewState, append(slices.Clone(sourceryAlone), testPR)...)},
		},
		list: itemFixture{steps: listOKSteps(t), line: args(cmdList, "--reviewer", testReviewer, testPR)},
		ci:   itemFixture{steps: ciSteps(prHead, nil), line: args(cmdCIChecks, "--head", prHead, testPR)},
	}
}

// allItemsLine reads the six items with every value flag.
func allItemsLine() []string {
	rest := slices.Concat(mentionFlags, coderabbitReview, sourceryReview, []string{"--reviewer", testReviewer})
	return prStateLine([]string{"head", "interaction-limits", "mentions", "review-state", "list", "ci-checks"}, rest...)
}

// checkMatchesStandalone runs c through pr-state and each item through its
// standalone subcommand, and compares every item.
func checkMatchesStandalone(t *testing.T, c allItemsCase, wantCode int) prStateJSON {
	t.Helper()
	r, code := prStateRun(t, c.prStateSteps(), allItemsLine())
	if code != wantCode {
		t.Fatalf("pr-state exit %d, want %d (%s)", code, wantCode, r.Stderr)
	}
	out := decodePRState(t, r)
	for key, f := range map[string]itemFixture{
		cmdHead: c.head, cmdInteractionLimits: c.il, cmdMentions: c.mentions, cmdList: c.list, cmdCIChecks: c.ci,
	} {
		sameJSON(t, key, out.Items[key], standalone(t, f.steps, f.line, f.code))
	}
	var rows []json.RawMessage
	for _, f := range c.reviews {
		rows = append(rows, standalone(t, f.steps, f.line, f.code))
	}
	want, err := json.Marshal(rows)
	if err != nil {
		t.Fatalf("encode rows: %v", err)
	}
	sameJSON(t, cmdReviewState, out.Items[cmdReviewState], want)
	if out.Protocol != fixprguard.Protocol {
		t.Errorf("protocol = %d, want %d", out.Protocol, fixprguard.Protocol)
	}
	return out
}

// TestPRStateMatchesStandalone: over the same gh responses, each item of a
// pr-state run is the JSON value its standalone subcommand prints, read
// results and unreadable and stop results alike; ci-checks matches the
// standalone ci-checks given the base as --head. Without head, list makes
// its own head check, and its cross-repository stop is list's.
func TestPRStateMatchesStandalone(t *testing.T) {
	t.Parallel()
	t.Run("read", func(t *testing.T) {
		t.Parallel()
		out := checkMatchesStandalone(t, okItems(t), exitContinue)
		if len(out.Items) != 6 || len(out.NotRead) != 0 || out.Stop != nil {
			t.Errorf("items %d, notRead %v, stop %v; want 6, none, none", len(out.Items), out.NotRead, out.Stop)
		}
	})
	t.Run("unreadable_and_stop", func(t *testing.T) {
		t.Parallel()
		c := okItems(t)
		c.head = itemFixture{}
		c.il = itemFixture{steps: ilFailedSteps(), line: args(cmdInteractionLimits, testPR)}
		c.mentions.steps = mentionsFailedSteps()
		c.reviews[0].steps = coderabbitFailedSteps()
		c.list = itemFixture{steps: listCrossSteps(), line: args(cmdList, "--reviewer", testReviewer, testPR), code: exitStop}
		c.ci.steps = ciSteps(prHead, ghFailed())
		// Without head, the line reads five items.
		line := allItemsLine()
		i := slices.Index(line, "head")
		line = slices.Delete(line, i-1, i+1)
		r, code := prStateRun(t, c.prStateSteps(), line)
		if code != exitStop {
			t.Fatalf("pr-state exit %d, want %d (%s)", code, exitStop, r.Stderr)
		}
		out := decodePRState(t, r)
		if _, ok := out.Items[cmdHead]; ok {
			t.Errorf("items hold head, which was not read")
		}
		for key, f := range map[string]itemFixture{cmdInteractionLimits: c.il, cmdMentions: c.mentions, cmdList: c.list, cmdCIChecks: c.ci} {
			sameJSON(t, key, out.Items[key], standalone(t, f.steps, f.line, f.code))
		}
		rows := []json.RawMessage{
			standalone(t, c.reviews[0].steps, c.reviews[0].line, exitContinue),
			standalone(t, c.reviews[1].steps, c.reviews[1].line, exitContinue),
		}
		want, err := json.Marshal(rows)
		if err != nil {
			t.Fatalf("encode rows: %v", err)
		}
		sameJSON(t, cmdReviewState, out.Items[cmdReviewState], want)
	})
}

// TestPRStateItemFailureIsolated: one item that cannot be read, or that
// stops, leaves every other item's result as it is when all are read.
func TestPRStateItemFailureIsolated(t *testing.T) {
	t.Parallel()
	ok := okItems(t)
	r, code := prStateRun(t, ok.prStateSteps(), allItemsLine())
	if code != exitContinue {
		t.Fatalf("all read: exit %d (%s)", code, r.Stderr)
	}
	want := decodePRState(t, r).Items
	for _, tc := range []struct {
		failing string
		code    int
		change  func(*allItemsCase)
	}{
		{cmdInteractionLimits, exitContinue, func(c *allItemsCase) { c.il.steps = ilFailedSteps() }},
		{cmdMentions, exitContinue, func(c *allItemsCase) { c.mentions.steps = mentionsFailedSteps() }},
		{cmdReviewState, exitContinue, func(c *allItemsCase) { c.reviews[0].steps = coderabbitFailedSteps() }},
		{cmdList, exitStop, func(c *allItemsCase) { c.list.steps = listCrossSteps() }},
		{cmdCIChecks, exitContinue, func(c *allItemsCase) { c.ci.steps = ciSteps(prHead, ghFailed()) }},
	} {
		t.Run(tc.failing, func(t *testing.T) {
			t.Parallel()
			c := okItems(t)
			tc.change(&c)
			r, code := prStateRun(t, c.prStateSteps(), allItemsLine())
			if code != tc.code {
				t.Fatalf("exit %d, want %d (%s)", code, tc.code, r.Stderr)
			}
			got := decodePRState(t, r).Items
			if reflect.DeepEqual(got[tc.failing], want[tc.failing]) {
				t.Fatalf("%s did not change; the fixture does not fail it", tc.failing)
			}
			for key := range want {
				if key != tc.failing {
					sameJSON(t, key, got[key], want[key])
				}
			}
		})
	}
}

// TestPRStateReadsOnlyRequestedItems: only the items named are read, so no
// gh call serves another (the Fake fails on any call it does not expect);
// without review-state and ci-checks there is no base read and no headMatch.
func TestPRStateReadsOnlyRequestedItems(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		line      []string
		steps     []cmdrunnertestutil.Step
		headMatch bool
	}{
		{"mentions", prStateLine([]string{"mentions"}, mentionFlags...), mentionsOKSteps(), false},
		{"interaction_limits_and_list", prStateLine([]string{"interaction-limits", "list"}, "--reviewer", testReviewer), joinSteps(ilOKSteps(), listOKSteps(t)), false},
		{"head", prStateLine([]string{"head"}), []cmdrunnertestutil.Step{headStep(sameRepositoryHead)}, false},
		// Named against the reading order: the Fake holds the calls in that
		// order, so reading in --read order fails.
		{"read_order_ignored", prStateLine([]string{"list", "interaction-limits"}, "--reviewer", testReviewer), joinSteps(ilOKSteps(), listOKSteps(t)), false},
		{"review_state", prStateLine([]string{"review-state"}, coderabbitReview...), joinSteps(baseOK(prHead), coderabbitSteps(prHead)), true},
		{"ci_checks", prStateLine([]string{"ci-checks"}), joinSteps(baseOK(prHead), ciSteps(prHead, nil)), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, code := prStateRun(t, tc.steps, tc.line)
			if code != exitContinue {
				t.Fatalf("exit %d (%s)", code, r.Stderr)
			}
			out := decodePRState(t, r)
			if got := out.HeadMatch != nil; got != tc.headMatch {
				t.Errorf("headMatch present = %t, want %t", got, tc.headMatch)
			}
			wantItems := 0
			for _, a := range tc.line {
				if slices.Contains([]string{"head", "interaction-limits", "mentions", "review-state", "list", "ci-checks"}, a) {
					wantItems++
				}
			}
			if len(out.Items) != wantItems {
				t.Errorf("items %v, want %d", out.Items, wantItems)
			}
		})
	}
}

// TestPRStateHeadStop: a head that stops (a fork, or a call that fails) ends
// the reads: no other item and no base is read (the Fake holds only head's
// step), every other item is listed in notRead in reading order, and there
// is no headMatch.
func TestPRStateHeadStop(t *testing.T) {
	t.Parallel()
	for name, step := range map[string]cmdrunnertestutil.Step{
		"cross_repository":  headStep(`{"isCrossRepository":true,"headRepository":{"id":"R_2"}}`),
		"response_rejected": ghStep("", ghFailed(), "pr", "view", testPR, "--json", "isCrossRepository,headRepository,headRepositoryOwner"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, code := prStateRun(t, []cmdrunnertestutil.Step{step}, allItemsLine())
			if code != exitStop {
				t.Fatalf("exit %d, want %d (%s)", code, exitStop, r.Stderr)
			}
			out := decodePRState(t, r)
			if len(out.Items) != 1 || out.Items[cmdHead] == nil {
				t.Fatalf("items %v, want head only", out.Items)
			}
			alone := standalone(t, []cmdrunnertestutil.Step{step}, args(cmdHead, testPR), exitStop)
			sameJSON(t, cmdHead, out.Items[cmdHead], alone)
			var wantHead struct{ Stop string }
			if err := json.Unmarshal(alone, &wantHead); err != nil {
				t.Fatalf("decode head: %v", err)
			}
			if out.Stop == nil || *out.Stop != wantHead.Stop {
				t.Errorf("stop %v, want %q", out.Stop, wantHead.Stop)
			}
			if want := "fixprguard: pr-state: head: " + wantHead.Stop + "\n"; r.Stderr.String() != want {
				t.Errorf("stderr %q, want %q", r.Stderr, want)
			}
			want := []string{"interaction-limits", "mentions", "review-state", "list", "ci-checks"}
			if !slices.Equal(out.NotRead, want) {
				t.Errorf("notRead %v, want %v", out.NotRead, want)
			}
			if out.HeadMatch != nil {
				t.Errorf("headMatch %+v, want none", out.HeadMatch)
			}
		})
	}
}

// TestPRStateBaseHead: the base is --head when given (nothing is read for
// it) and head.sha of the PR otherwise; ci-checks reads with the base as
// its expected head; a base that cannot be read leaves ci-checks unread and
// unreadable for the same reason; and headMatch is judged once, with no read
// repeated (the Fake holds each call once).
func TestPRStateBaseHead(t *testing.T) {
	t.Parallel()
	rsCI := []string{"review-state", "ci-checks"}
	for _, tc := range []struct {
		name  string
		line  []string
		steps []cmdrunnertestutil.Step
		ci    string // the ci-checks item's state/reason
		match string // result/reason/base
		// ciAlone is the standalone ci-checks line whose output the item
		// must equal, over ciSteps of the PR head ciPR.
		ciAlone []string
		ciPR    string
	}{
		{
			name:    "given_head",
			line:    prStateLine(rsCI, slices.Concat(coderabbitReview, []string{"--head", prHead})...),
			steps:   joinSteps(coderabbitSteps(prHead), ciSteps(prHead, nil)),
			ci:      "passed/",
			match:   "agreed//" + prHead,
			ciAlone: args(cmdCIChecks, "--head", prHead, testPR),
			ciPR:    prHead,
		},
		{
			name:    "read_base_passed_to_ci",
			line:    prStateLine(rsCI, coderabbitReview...),
			steps:   joinSteps(baseOK(prHead), coderabbitSteps(prHead), ciSteps(prOtherHead, nil)),
			ci:      "unreadable/head-changed",
			match:   "differed/ci-head-changed/" + prHead,
			ciAlone: args(cmdCIChecks, "--head", prHead, testPR),
			ciPR:    prOtherHead,
		},
		{
			name:  "review_state_differs",
			line:  prStateLine(rsCI, coderabbitReview...),
			steps: joinSteps(baseOK(prOtherHead), coderabbitSteps(prHead), ciSteps(prOtherHead, nil)),
			ci:    "passed/",
			match: "differed/review-state-head/" + prOtherHead,
		},
		{
			name:  "base_call_failed",
			line:  prStateLine(rsCI, coderabbitReview...),
			steps: joinSteps(baseSteps("", ghFailed()), coderabbitSteps(prHead)),
			ci:    "unreadable/call-failed",
			match: "undecided/base-call-failed/",
		},
		{
			name:  "base_rejected",
			line:  prStateLine(rsCI, coderabbitReview...),
			steps: joinSteps(baseSteps(`{"head":{"sha":"`+strings.ToUpper(prHead)+`"}}`, nil), coderabbitSteps(prHead)),
			ci:    "unreadable/rejected",
			match: "undecided/base-rejected/",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, code := prStateRun(t, tc.steps, tc.line)
			if code != exitContinue {
				t.Fatalf("exit %d (%s)", code, r.Stderr)
			}
			out := decodePRState(t, r)
			var ci struct {
				State  string `json:"state"`
				Reason string `json:"reason"`
			}
			if err := json.Unmarshal(out.Items[cmdCIChecks], &ci); err != nil {
				t.Fatalf("decode ci-checks: %v", err)
			}
			if got := ci.State + "/" + ci.Reason; got != tc.ci {
				t.Errorf("ci-checks %s, want %s", got, tc.ci)
			}
			if out.HeadMatch == nil {
				t.Fatal("no headMatch")
			}
			if got := out.HeadMatch.Result + "/" + out.HeadMatch.Reason + "/" + out.HeadMatch.Base; got != tc.match {
				t.Errorf("headMatch %s, want %s", got, tc.match)
			}
			if tc.ciAlone != nil {
				sameJSON(t, cmdCIChecks, out.Items[cmdCIChecks], standalone(t, ciSteps(tc.ciPR, nil), tc.ciAlone, exitContinue))
			}
		})
	}
}

// TestPRStateExitCodes: exit 0 with items that cannot be read; exit 1 for a
// list stop, with the top-level stop and one diagnostic line naming only the
// item and the kind; and an output that cannot be encoded is the failed stop.
// The exit 1 of a head stop is checked by TestPRStateHeadStop, and that of a
// timed-out stop by TestPRStateDeadline.
func TestPRStateExitCodes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		line   []string
		steps  []cmdrunnertestutil.Step
		code   int
		stop   string
		stderr string
	}{
		{
			// Items that cannot be read exit 0 with no top-level stop and
			// no diagnostic.
			name:  "unreadable_items",
			line:  prStateLine([]string{"interaction-limits", "mentions", "review-state", "ci-checks"}, slices.Concat(mentionFlags, coderabbitReview)...),
			steps: joinSteps(ilFailedSteps(), baseSteps("", ghFailed()), mentionsFailedSteps(), coderabbitFailedSteps()),
			code:  exitContinue,
		},
		{
			// A list stop still lets ci-checks be read after it.
			name:   "list_stop",
			line:   prStateLine([]string{"list", "ci-checks"}, "--reviewer", testReviewer),
			steps:  joinSteps(baseOK(prHead), listCrossSteps(), ciSteps(prHead, nil)),
			code:   exitStop,
			stop:   fixprguard.StopCrossRepository,
			stderr: "fixprguard: pr-state: list: cross-repository\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, code := prStateRun(t, tc.steps, tc.line)
			if code != tc.code {
				t.Fatalf("exit %d, want %d (%s)", code, tc.code, r.Stderr)
			}
			out := decodePRState(t, r)
			gotStop := ""
			if out.Stop != nil {
				gotStop = *out.Stop
			}
			if gotStop != tc.stop || r.Stderr.String() != tc.stderr {
				t.Errorf("stop %q, stderr %q; want %q, %q", gotStop, r.Stderr, tc.stop, tc.stderr)
			}
		})
	}
	t.Run("output_not_encodable", func(t *testing.T) {
		t.Parallel()
		r := newTestRun(t, t.TempDir(), t.TempDir(), nil)
		bad := prStateOutput{Protocol: fixprguard.Protocol, NotRead: []prStateItem{0}}
		_, _, err := renderPRState(r.env, bad, &prStateStop{item: itemList, kind: fixprguard.StopCrossRepository})
		if !errors.Is(err, errPRStateEncoding) {
			t.Fatalf("renderPRState: %v, want errPRStateEncoding for an item outside the list", err)
		}
		if r.Stderr.Len() != 0 {
			t.Errorf("stderr %q before the output was written", r.Stderr)
		}
		if code := stop(r.env, err); code != exitStop || r.StopKind(t) != fixprguard.StopFailed {
			t.Errorf("exit %d, stdout %s; want %d with the failed stop", code, r.Stdout, exitStop)
		}
	})
}

// TestPRStateDeadline: the overall deadline passes while mentions waits on
// gh. The items read before keep their results; mentions and every item
// after it get their standalone timeout results without starting gh (the
// Deadline wrapper refuses a call after the deadline, and the Fake holds no
// step for one); list's response-rejected stop exits 1 with "(timed out)".
func TestPRStateDeadline(t *testing.T) {
	t.Parallel()
	steps := joinSteps(
		[]cmdrunnertestutil.Step{headStep(sameRepositoryHead)},
		ilOKSteps(),
		baseOK(prHead),
		mentionsOKSteps()[:1], // the call that hangs
	)
	hangAt := len(steps)
	r := newTestRunWithGH(t, t.TempDir(), t.TempDir(),
		cmdrunnertestutil.NewDeadline(elideQuery{cmdrunnertestutil.New(t, steps...)}, hangAt))
	r.prStateLimit = 200 * time.Millisecond
	code := r.Run(t, allItemsLine()...)
	if code != exitStop {
		t.Fatalf("exit %d, want %d (%s)", code, exitStop, r.Stderr)
	}
	if want := "fixprguard: pr-state: list: response-rejected (timed out)\n"; r.Stderr.String() != want {
		t.Errorf("stderr %q, want %q", r.Stderr, want)
	}
	out := decodePRState(t, r)
	if !out.DeadlineExceeded {
		t.Error("deadlineExceeded is false")
	}
	state := func(key string, i int) string {
		var v []struct {
			State  string `json:"state"`
			Reason string `json:"reason"`
			Stop   string `json:"stop"`
		}
		raw := out.Items[key]
		if key != cmdReviewState {
			raw = json.RawMessage("[" + string(raw) + "]")
		}
		if err := json.Unmarshal(raw, &v); err != nil || len(v) <= i {
			t.Fatalf("decode %s: %v", key, err)
		}
		return v[i].State + "/" + v[i].Reason + "/" + v[i].Stop
	}
	sameJSON(t, cmdHead, out.Items[cmdHead], standalone(t, []cmdrunnertestutil.Step{headStep(sameRepositoryHead)}, args(cmdHead, testPR), exitContinue))
	for key, want := range map[string]string{
		cmdInteractionLimits: "active//",
		cmdMentions:          "unreadable/call-failed/",
		cmdList:              "//response-rejected",
		cmdCIChecks:          "unreadable/call-failed/",
	} {
		if got := state(key, 0); got != want {
			t.Errorf("%s: %s, want %s", key, got, want)
		}
	}
	for i := range 2 {
		if got := state(cmdReviewState, i); got != "unreadable/call-failed/" {
			t.Errorf("review-state[%d]: %s, want unreadable/call-failed/", i, got)
		}
	}
}

// TestPRStateDeadlineBeforeBase: the overall deadline passes while
// interaction-limits waits on gh, so interaction-limits gets its timeout
// result, the base read past it fails as a call without starting gh, and
// ci-checks is unreadable for the same reason with headMatch undecided.
func TestPRStateDeadlineBeforeBase(t *testing.T) {
	t.Parallel()
	r := newTestRunWithGH(t, t.TempDir(), t.TempDir(),
		cmdrunnertestutil.NewDeadline(elideQuery{cmdrunnertestutil.New(t, ilOKSteps()[:1]...)}, 1))
	r.prStateLimit = 200 * time.Millisecond
	if code := r.Run(t, prStateLine([]string{"interaction-limits", "ci-checks"})...); code != exitContinue {
		t.Fatalf("exit %d, want %d (%s)", code, exitContinue, r.Stderr)
	}
	out := decodePRState(t, r)
	var il, ci struct{ State, Reason string }
	if err := json.Unmarshal(out.Items[cmdInteractionLimits], &il); err != nil {
		t.Fatalf("decode interaction-limits: %v", err)
	}
	if err := json.Unmarshal(out.Items[cmdCIChecks], &ci); err != nil {
		t.Fatalf("decode ci-checks: %v", err)
	}
	if il.State != "unverifiable" || il.Reason != "timeout" {
		t.Errorf("interaction-limits %s/%s, want unverifiable/timeout", il.State, il.Reason)
	}
	if ci.State != "unreadable" || ci.Reason != "call-failed" {
		t.Errorf("ci-checks %s/%s, want unreadable/call-failed", ci.State, ci.Reason)
	}
	if !out.DeadlineExceeded || out.HeadMatch == nil || out.HeadMatch.Result != "undecided" || out.HeadMatch.Reason != "base-call-failed" {
		t.Errorf("deadlineExceeded %t, headMatch %+v; want true and undecided/base-call-failed", out.DeadlineExceeded, out.HeadMatch)
	}
}

// TestPRStateOutputHasNoBody: no text GitHub returned (conversation comment,
// line comment, and review bodies, a PR title, a check run's title and
// details URL, a header, a failed gh call's output and standard error)
// reaches standard output or standard error, with exit 0, with exit 1, and on
// a usage error whose value holds the marker. A thread's body is not among
// them: list's first-stage page carries none.
func TestPRStateOutputHasNoBody(t *testing.T) {
	t.Parallel()
	c := okItems(t)
	c.list.steps = []cmdrunnertestutil.Step{ghStep("", ghFailed(), "pr", "view", testPR, "--json", "isCrossRepository,headRepository,headRepositoryOwner")}
	for _, tc := range []struct {
		name  string
		steps []cmdrunnertestutil.Step
		line  []string
		code  int
	}{
		{"read", okItems(t).prStateSteps(), allItemsLine(), exitContinue},
		{"stop", c.prStateSteps(), allItemsLine(), exitStop},
		{"usage", nil, prStateLine([]string{"review-state"}, "--review", "coderabbit="+testReviewer, "--review-request", "coderabbit="+strings.Repeat(testSecret, 200)), exitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, code := prStateRun(t, tc.steps, tc.line)
			if code != tc.code {
				t.Fatalf("exit %d, want %d (%s)", code, tc.code, r.Stderr)
			}
			if strings.Contains(r.Stdout.String(), testSecret) || strings.Contains(r.Stderr.String(), testSecret) {
				t.Errorf("a text GitHub returned reached the output: %s %s", r.Stdout, r.Stderr)
			}
		})
	}
}

// TestPRStateUsage: the shape check returns the items in reading order
// whatever the --read order, and the texts of one profile's --review-request
// values reach its one review-state row in the order given. The other
// accepted combinations run end to end in the tests above.
func TestPRStateUsage(t *testing.T) {
	t.Parallel()
	line := prStateLine([]string{"review-state", "interaction-limits", "head"},
		"--review", "sourcery=sourcery-ai", "--review-request", "sourcery=@sourcery-ai review", "--review-request", "sourcery=@sourceryai review")
	inv, err := parse(line)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	items, err := prStateItemsOf(inv)
	if err != nil {
		t.Fatalf("prStateItemsOf: %v", err)
	}
	if want := []prStateItem{itemHead, itemInteractionLimits, itemReviewState}; !slices.Equal(items, want) {
		t.Errorf("items %v, want %v", items, want)
	}
	req, err := buildPRStateRequest(inv, items)
	if err != nil {
		t.Fatalf("buildPRStateRequest: %v", err)
	}
	if len(req.reviews) != 1 || !slices.Equal(req.reviews[0].Requests, []string{"@sourcery-ai review", "@sourceryai review"}) {
		t.Errorf("reviews %+v, want one sourcery row with both texts in order", req.reviews)
	}
}

// TestPRStateUsageErrors: each usage error exits 2 with an empty standard
// output, before any gh call (the Fake holds no step), and with a
// diagnostic that is not the bare usage line an older tool prints. The
// errors found only from a value come after an item that would read first
// (head), so a check made after a read would show as a call.
func TestPRStateUsageErrors(t *testing.T) {
	t.Parallel()
	bare := "fixprguard: usage (see " + guidePath + ")\n"
	rs := []string{"head", "review-state"}
	long := strings.Repeat("x", 1025)
	for name, line := range map[string][]string{
		"no_read":                    args(cmdPRState, testPR),
		"unknown_item":               prStateLine([]string{"heads"}),
		"item_twice":                 prStateLine([]string{"head", "head"}),
		"review_state_twice":         prStateLine([]string{"review-state", "review-state"}, coderabbitReview...),
		"review_state_no_review":     prStateLine([]string{"review-state"}),
		"review_no_request":          prStateLine(rs, "--review", "coderabbit="+testReviewer),
		"request_no_review":          prStateLine(rs, "--review-request", "coderabbit="+testRequest),
		"profile_twice":              prStateLine(rs, slices.Concat(coderabbitReview, []string{"--review", "coderabbit=other-bot"})...),
		"review_without_its_text":    prStateLine(rs, slices.Concat(coderabbitReview, []string{"--review", "sourcery=sourcery-ai"})...),
		"text_without_its_review":    prStateLine(rs, slices.Concat(coderabbitReview, []string{"--review-request", "sourcery=x"})...),
		"review_request_grammar":     prStateLine(rs, "--review", "coderabbit="+testReviewer, "--review-request", testRequest),
		"review_request_too_long":    prStateLine(rs, "--review", "coderabbit="+testReviewer, "--review-request", "coderabbit="+long),
		"review_request_twice":       prStateLine(rs, slices.Concat(coderabbitReview, []string{"--review-request", "coderabbit=" + testRequest})...),
		"review_grammar":             prStateLine(rs, "--review", "coderabbit", "--review-request", "coderabbit="+testRequest),
		"mentions_no_request":        prStateLine([]string{"head", "mentions"}, "--observed-bot", "coderabbit="+testReviewer),
		"mentions_empty_request":     prStateLine([]string{"head", "mentions"}, "--observed-bot", "coderabbit="+testReviewer, "--request", ""),
		"mentions_bad_bot":           prStateLine([]string{"head", "mentions"}, "--observed-bot", "bad", "--request", testRequest),
		"list_no_reviewer":           prStateLine([]string{"head", "list"}),
		"list_reviewer_twice":        prStateLine([]string{"head", "list"}, "--reviewer", testReviewer, "--reviewer", testReviewer),
		"list_bad_reviewer":          prStateLine([]string{"head", "list"}, "--reviewer", "bad name"),
		"bot_without_mentions":       prStateLine([]string{"head"}, "--observed-bot", "coderabbit="+testReviewer),
		"request_without_mentions":   prStateLine([]string{"head"}, "--request", testRequest),
		"reviewer_without_list":      prStateLine([]string{"head"}, "--reviewer", testReviewer),
		"head_without_ci_checks":     prStateLine([]string{"head", "review-state"}, slices.Concat(coderabbitReview, []string{"--head", prHead})...),
		"review_without_rs":          prStateLine([]string{"head"}, coderabbitReview...),
		"empty_head":                 prStateLine([]string{"head", "ci-checks"}, "--head", ""),
		"uppercase_head":             prStateLine([]string{"head", "ci-checks"}, "--head", strings.ToUpper(prHead)),
		"short_head":                 prStateLine([]string{"head", "ci-checks"}, "--head", prHead[:39]),
		"bad_pr":                     args(cmdPRState, "--read", "head", "pull/42"),
		"protocol_mismatch":          append([]string{cmdPRState, "--protocol", strconv.Itoa(fixprguard.Protocol + 1), "--read", "head"}, testPR),
		"head_flag_twice":            prStateLine([]string{"ci-checks"}, "--head", prHead, "--head", prHead),
		"unknown_flag":               prStateLine([]string{"head"}, "--profile", "coderabbit"),
		"review_request_bad_profile": prStateLine(rs, "--review", "coderabbit="+testReviewer, "--review-request", "unknown="+testRequest),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, code := prStateRun(t, nil, line)
			if code != exitUsage {
				t.Fatalf("exit %d, want %d (%s)", code, exitUsage, r.Stderr)
			}
			if r.Stdout.Len() != 0 {
				t.Errorf("stdout %q, want none", r.Stdout)
			}
			// The diagnostic's prefix and the bare line are the contract an
			// older tool is told apart by.
			if got := r.Stderr.String(); got == bare || !strings.HasPrefix(got, "fixprguard: ") {
				t.Errorf("stderr %q, want a diagnostic other than the bare usage line", got)
			}
		})
	}
}

// TestPRStateItemNames: a value past the last item has no name (the zero
// value is checked in TestPRStateExitCodes); the names themselves are used
// as --read values and output keys by every end-to-end test.
func TestPRStateItemNames(t *testing.T) {
	t.Parallel()
	for _, item := range []prStateItem{itemCIChecks + 1} {
		if _, err := item.MarshalText(); !errors.Is(err, errPRStateEncoding) {
			t.Errorf("MarshalText(%d) = %v, want errPRStateEncoding", item, err)
		}
	}
}

// TestPRStateOutcomeBytes: a head or list item is encoded without HTML
// escaping, so its bytes are the standalone subcommand's, as for the other
// items, which the outer encoder writes.
func TestPRStateOutcomeBytes(t *testing.T) {
	t.Parallel()
	url := "https://github.com/isseis/yt2column/pull/42?a=1&b=<2>"
	list := fixprguard.ThreadList{Threads: []fixprguard.ListedThread{{URL: url}}}
	out := prStateOutput{Items: prStateResults{List: &outcome[fixprguard.ThreadList]{ok: &list}}}
	data, err := encode(out)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if !strings.Contains(string(data), url) {
		t.Errorf("output %s does not hold %s unescaped", data, url)
	}
}
