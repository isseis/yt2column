//go:build test

package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner/testutil"
	"github.com/isseis/yt2column/internal/fixprguard"
)

// The wait fixtures: the gh steps of each item a wait reads, which a
// responder answers by command line in every round.

// waitCIOut is a CI checks response for prHead: passed, pending (a suite in
// progress), or pending with no suite.
func waitCIOut(state string) string {
	suites := ""
	switch state {
	case "passed":
		suites = `{"app":{"slug":"github-actions"},"status":"COMPLETED","conclusion":"SUCCESS","createdAt":"2026-11-20T10:00:00Z",` +
			`"workflowRun":{"workflow":{"name":"CI"}},"checkRuns":{"pageInfo":{"hasNextPage":false},"nodes":[` +
			`{"name":"Test","status":"COMPLETED","conclusion":"SUCCESS","url":"https://github.com/isseis/yt2column/runs/1"}]}}`
	case "pending":
		suites = `{"app":{"slug":"github-actions"},"status":"IN_PROGRESS","conclusion":null,"createdAt":"2026-11-20T10:00:00Z",` +
			`"workflowRun":{"workflow":{"name":"CI"}},"checkRuns":{"pageInfo":{"hasNextPage":false},"nodes":[` +
			`{"name":"Test","status":"IN_PROGRESS","conclusion":null,"url":"https://github.com/isseis/yt2column/runs/1"}]}}`
	case "no-suites":
	default:
		panic("unknown CI state " + state)
	}
	return `{"data":{"repository":{"pullRequest":{"headRefOid":"` + prHead + `","commits":{"nodes":[` +
		`{"commit":{"oid":"` + prHead + `","checkSuites":{"pageInfo":{"hasNextPage":false},"nodes":[` + suites + `]}}}]}}}}}`
}

// waitCISteps read the CI checks: the repository, then the GraphQL call,
// which answers out or fails with err.
func waitCISteps(out string, err error) []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{
		repoStep(),
		ghStep(out, err, "api", "graphql", "-f", "owner=isseis", "-f", "name=yt2column", "-F", "number="+testPR, "-f", elidedQuery),
	}
}

// waitListSteps read list: the PR's head, the repository, and one page of
// threads.
func waitListSteps(t *testing.T, threads ...ghThread) []cmdrunnertestutil.Step {
	t.Helper()
	return []cmdrunnertestutil.Step{headStep(sameRepositoryHead), repoStep(), graphqlStep(threadsPage(t, false, threads...))}
}

// waitListFailedSteps fail list's first call, the PR's head, as a failed gh
// call.
func waitListFailedSteps() []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{ghStep("", ghFailed(), "pr", "view", testPR, "--json", "isCrossRepository,headRepository,headRepositoryOwner")}
}

// waitComment is a conversation comment; the user's request comment is
// waitComment(1, "isseis", "User", testRequest).
func waitComment(id, login, kind, body string) string {
	return `{"id":` + id + `,"user":{"login":"` + login + `","type":"` + kind + `"},"body":"` + body +
		`","created_at":"2026-11-20T10:00:00Z","updated_at":"2026-11-20T10:00:00Z","html_url":"https://github.com/isseis/yt2column/pull/42#issuecomment-` + id + `"}`
}

var waitRequestComment = waitComment("1", "isseis", "User", testRequest)

// waitReviewChecks is review-state's check-run read for prHead: no check run
// while the review waits (title ""), and a completed CodeRabbit run with the
// title otherwise, whose details URL carries testSecret. The title
// "Finished" reads as a finished review; testSecret as an unrecognized one.
func waitReviewChecks(title string) string {
	runs := ""
	if title != "" {
		runs = `{"app":{"slug":"coderabbitai"},"checkRuns":{"pageInfo":{"hasNextPage":false},"nodes":[` +
			`{"databaseId":11,"name":"CodeRabbit","status":"COMPLETED","conclusion":"SUCCESS","title":"` + title + `","startedAt":"2026-11-20T10:00:20Z",` +
			`"completedAt":"2026-11-20T10:03:00Z","url":"https://github.com/isseis/yt2column/runs/11","detailsUrl":"https://example.com/` + testSecret + `"}]}}`
	}
	return `{"data":{"repository":{"pullRequest":{"headRefOid":"` + prHead + `","commits":{"pageInfo":{"hasNextPage":false,"endCursor":null},"nodes":[` +
		`{"commit":{"oid":"` + prHead + `","checkSuites":{"pageInfo":{"hasNextPage":false},"nodes":[` + runs + `]}}}]}}}}}`
}

// waitMentionSteps read mentions over comments; review-state reads the
// repository, the user, and the same comments on the same command lines.
func waitMentionSteps(comments string) []cmdrunnertestutil.Step {
	return []cmdrunnertestutil.Step{
		repoStep(),
		ghStep(`{"login":"isseis"}`, nil, "api", "user"),
		apiIncluded(comments, "issues/"+testPR+"/comments?per_page=100&page=1"),
		apiIncluded(`[]`, "pulls/"+testPR+"/comments?per_page=100&page=1"),
		apiIncluded(`[]`, "pulls/"+testPR+"/reviews?per_page=100&page=1"),
	}
}

// waitReviewSteps read mentions and one coderabbit review-state row over the
// same conversation comments, as GitHub answers both. The row's head is
// prHead; graphql is the check-run read, made only when comments hold the
// request.
func waitReviewSteps(comments, graphql string) []cmdrunnertestutil.Step {
	steps := append(waitMentionSteps(comments),
		apiIncluded(`{"head":{"sha":"`+prHead+`"},"title":"`+testSecret+`"}`, "pulls/"+testPR))
	if graphql != "" {
		steps = append(steps, graphqlStep(graphql))
	}
	return steps
}

// The wait command lines.
var (
	waitReviewFlags = []string{
		"--observed-bot", "coderabbit=" + testReviewer, "--request", testRequest,
		"--review", "coderabbit=" + testReviewer, "--review-request", "coderabbit=" + testRequest,
	}
)

func waitCILine(known string) []string {
	return args(cmdWait, "--for", "ci", "--start", "--head", prHead, "--reviewer", testReviewer, "--known-threads", known, testPR)
}

func waitReviewsLine() []string {
	flags := slices.Concat([]string{"--for", "reviews", "--start", "--waiting-rows", "coderabbit"}, waitReviewFlags)
	return args(cmdWait, append(flags, testPR)...)
}

func waitChosenLine(rest ...string) []string {
	flags := slices.Concat([]string{"--for", "chosen-review", "--start"}, waitReviewFlags, rest)
	return args(cmdWait, append(flags, testPR)...)
}

// resumeLine is line with --start replaced by --resume token and the
// --waiting-rows flag, which only a start takes, dropped.
func resumeLine(line []string, token string) []string {
	out := make([]string, 0, len(line)+1)
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case "--start":
			out = append(out, "--resume", token)
		case "--waiting-rows":
			i++
		default:
			out = append(out, line[i])
		}
	}
	return out
}

// waitJSON is wait's output with each item left raw.
type waitJSON struct {
	Protocol     int     `json:"protocol"`
	Stop         *string `json:"stop"`
	Returned     string  `json:"returned"`
	Limit        string  `json:"limit"`
	LimitItem    string  `json:"limitItem"`
	LimitProfile string  `json:"limitProfile"`
	Resume       string  `json:"resume"`
	Last         struct {
		Items     map[string]json.RawMessage `json:"items"`
		HeadMatch json.RawMessage            `json:"headMatch"`
	} `json:"last"`
}

// waitTest is one test's fake clock and responder, shared by the wait calls
// it makes (a start and its resumes).
type waitTest struct {
	t     *testing.T
	clock *fakeClock
	gh    *responder
	limit time.Duration
}

// waitStep is the fake time each gh call of a wait test takes.
const waitStep = time.Second

// newWaitTest answers each gh call after waitStep of fake time, and bounds
// each call by limit.
func newWaitTest(t *testing.T, limit time.Duration) *waitTest {
	clock := newFakeClock(t)
	return &waitTest{t: t, clock: clock, gh: newResponder(t, clock, waitStep), limit: limit}
}

// run runs one wait call and returns its run, exit code, and output, which
// is decoded when standard output is not empty.
func (w *waitTest) run(line []string) (*testRun, int, waitJSON) {
	w.t.Helper()
	r := newTestRunWithGH(w.t, w.t.TempDir(), w.t.TempDir(), w.gh)
	r.clock = w.clock
	r.waitCallLimit = w.limit
	code := r.Run(w.t, line...)
	var out waitJSON
	if r.Stdout.Len() > 0 {
		r.Decode(w.t, &out)
	}
	return r, code, out
}

// tokenPayload decodes a token's payload, the base64url part before '.',
// which the design fixes, so a test can read what the token carries.
func tokenPayload(t *testing.T, token string) map[string]any {
	t.Helper()
	part, _, ok := strings.Cut(token, ".")
	if !ok {
		t.Fatalf("token without '.': %q", token)
	}
	data, err := base64.RawURLEncoding.DecodeString(part)
	if err != nil {
		t.Fatalf("decode token payload: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("decode token payload JSON: %v", err)
	}
	return payload
}

// tokenElapsed is the cumulative elapsed time a token carries.
func tokenElapsed(t *testing.T, token string) time.Duration {
	t.Helper()
	ms, ok := tokenPayload(t, token)["elapsed"].(float64)
	if !ok {
		t.Fatalf("token payload has no elapsed number")
	}
	return time.Duration(ms) * time.Millisecond
}

// callsOf returns the times of the calls whose command line starts with
// prefix.
func callsOf(calls []ghCall, prefix string) []time.Time {
	var out []time.Time
	for _, c := range calls {
		if strings.HasPrefix(c.line, prefix) {
			out = append(out, c.at)
		}
	}
	return out
}

// The command-line prefixes of the calls a test counts rounds by.
const (
	ciChecksCall = "gh api graphql -f owner="
	listHeadCall = "gh pr view " + testPR + " --json isCrossRepository"
	baseCall     = "gh api repos/isseis/yt2column/pulls/" + testPR
)

// TestWaitUsageErrors: each usage error of the design exits 2 before any gh
// call, with empty standard output and a diagnostic naming the rule it
// broke. The diagnostic's wording is the contract checked here, since the
// caller reads it to fix the line; a value given (testSecret) never reaches
// it.
func TestWaitUsageErrors(t *testing.T) {
	t.Parallel()
	ci := func(rest ...string) []string { return args(cmdWait, append(rest, testPR)...) }
	ciFlags := []string{"--head", prHead, "--reviewer", testReviewer, "--known-threads", ""}
	reviews := func(rest ...string) []string {
		return args(cmdWait, slices.Concat([]string{"--for", "reviews"}, waitReviewFlags, rest, []string{testPR})...)
	}
	chosen := func(rest ...string) []string {
		return args(cmdWait, slices.Concat([]string{"--for", "chosen-review", "--start"}, waitReviewFlags, rest, []string{testPR})...)
	}
	for _, tc := range []struct {
		name string
		line []string
		rule string
	}{
		{"for_missing", ci(slices.Concat([]string{"--start"}, ciFlags)...), "--for is required"},
		{"for_unknown", ci(slices.Concat([]string{"--for", testSecret, "--start"}, ciFlags)...), "--for: unknown target"},
		{"start_and_resume_missing", ci(slices.Concat([]string{"--for", "ci"}, ciFlags)...), "exactly one of --start and --resume"},
		{"start_and_resume_both", ci(slices.Concat([]string{"--for", "ci", "--start", "--resume", "t"}, ciFlags)...), "exactly one of --start and --resume"},
		{"ci_head_missing", ci("--for", "ci", "--start", "--reviewer", testReviewer, "--known-threads", ""), "--head is required with --for ci"},
		{"ci_reviewer_missing", ci("--for", "ci", "--start", "--head", prHead, "--known-threads", ""), "--reviewer is required with --for ci"},
		{"ci_known_threads_missing", ci("--for", "ci", "--start", "--head", prHead, "--reviewer", testReviewer), "--known-threads is required with --for ci"},
		{"ci_review_refused", ci(slices.Concat([]string{"--for", "ci", "--start"}, ciFlags, []string{"--review", "coderabbit=" + testSecret})...), "--review is not taken with --for ci"},
		{"reviews_head_refused", reviews("--start", "--waiting-rows", "", "--head", testSecret), "--head is not taken with --for reviews"},
		{"reviews_review_missing", args(cmdWait, "--for", "reviews", "--start", "--waiting-rows", "", "--observed-bot", "coderabbit="+testReviewer, "--request", testRequest, testPR), "--review is required with --for reviews"},
		{"reviews_waiting_rows_missing", reviews("--start"), "--waiting-rows is required with --start"},
		{"reviews_waiting_rows_with_resume", reviews("--resume", "t", "--waiting-rows", ""), "--waiting-rows: given with --resume"},
		{"reviews_posted_request_refused", reviews("--start", "--waiting-rows", "", "--posted-request", testSecret), "--posted-request is not taken with --for reviews"},
		{"chosen_waiting_rows_refused", chosen("--waiting-rows", testSecret), "--waiting-rows is not taken with --for chosen-review"},
		{"chosen_two_reviews", chosen("--review", "sourcery=sourcery-ai", "--review-request", "sourcery=sourcery req"), "--review: exactly one with --for chosen-review"},
		{"known_threads_value", ci(slices.Concat([]string{"--for", "ci", "--start", "--head", prHead, "--reviewer", testReviewer, "--known-threads", testSecret})...), "--known-threads:"},
		{"approved_urls_value", reviews("--start", "--waiting-rows", "", "--approved-urls", testSecret), "--approved-urls:"},
		{"posted_request_value", chosen("--posted-request", "0"+testSecret), "--posted-request:"},
		{"waiting_rows_not_reviewed", reviews("--start", "--waiting-rows", "sourcery"), "--waiting-rows:"},
		{"resume_token_value", resumeLine(waitCILine(""), testSecret), "--resume:"},
		{"head_value", ci("--for", "ci", "--start", "--head", testSecret, "--reviewer", testReviewer, "--known-threads", ""), "--head:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWaitTest(t, waitCallLimit)
			r, code, _ := w.run(tc.line)
			if code != exitUsage || r.Stdout.Len() != 0 {
				t.Fatalf("exit %d, stdout %q; want %d with no output", code, r.Stdout, exitUsage)
			}
			if !strings.Contains(r.Stderr.String(), tc.rule) {
				t.Errorf("stderr %q does not name the rule %q", r.Stderr, tc.rule)
			}
			if strings.Contains(r.Stderr.String(), testSecret) {
				t.Errorf("stderr %q carries a value given", r.Stderr)
			}
			if calls := w.gh.Calls(); len(calls) != 0 {
				t.Errorf("gh ran %d times, first %q", len(calls), calls[0].line)
			}
		})
	}
}

// TestWaitLimitConstants: one call's limit and the wait for a stopped gh's
// pipes end before eight minutes, so a caller's nine-minute time limit with
// its own margin never cuts a call short.
func TestWaitLimitConstants(t *testing.T) {
	t.Parallel()
	if total := waitCallLimit + waitDelay; total >= 8*time.Minute {
		t.Errorf("waitCallLimit + waitDelay = %v, want under 8m", total)
	}
}

// TestWaitInterval: every wait the fake clock is asked for is exactly the
// interval. While review-state's head differs from the base head, the first
// three rereads come at once and every later one after the interval; a round
// that rereads after the interval for another reason resets the count, so
// the next differing rounds come at once again.
func TestWaitInterval(t *testing.T) {
	t.Parallel()
	w := newWaitTest(t, waitCallLimit)
	// Rounds 1-5 and 7-10 read a base head other than the row's head; round
	// 6 reads the same head while the row waits; round 11 reads it done.
	bases := []string{
		prOtherHead, prOtherHead, prOtherHead, prOtherHead, prOtherHead, prHead,
		prOtherHead, prOtherHead, prOtherHead, prOtherHead, prHead,
	}
	for i, base := range bases {
		w.gh.on(baseOK(base)...)
		title := ""
		if i == len(bases)-1 {
			title = "Finished"
		}
		w.gh.on(waitReviewSteps("["+waitRequestComment+"]", waitReviewChecks(title))...)
	}
	r, code, out := w.run(waitReviewsLine())
	if code != exitContinue || out.Returned != "finished" {
		t.Fatalf("exit %d, returned %q, want %d finished (%s)", code, out.Returned, exitContinue, r.Stderr)
	}
	rounds := callsOf(w.gh.Calls(), baseCall)
	if len(rounds) != len(bases) {
		t.Fatalf("%d rounds, want %d", len(rounds), len(bases))
	}
	// Sleeps after rounds 4, 5 (at once past three), 6 (the reset), and 10.
	want := []time.Duration{waitInterval, waitInterval, waitInterval, waitInterval}
	if got := w.clock.Sleeps(); !slices.Equal(got, want) {
		t.Errorf("sleeps %v, want %v", got, want)
	}
	// Each sleep falls between the round it follows and the next one: the
	// time from one round's first read to the next round's is at least an
	// interval exactly after those rounds, and a few gh steps otherwise.
	sleptAfter := map[int]struct{}{4: {}, 5: {}, 6: {}, 10: {}}
	for i := 1; i < len(rounds); i++ {
		_, wantSleep := sleptAfter[i]
		if slept := rounds[i].Sub(rounds[i-1]) >= waitInterval; slept != wantSleep {
			t.Errorf("after round %d: slept %t, want %t (rounds %v apart)", i, slept, wantSleep, rounds[i].Sub(rounds[i-1]))
		}
	}
}

// TestWaitListDue: a ci wait reads list in the call's first round and then
// only in the first round after two minutes of in-call time since the last
// list read, as the responder's record of list's first call shows.
func TestWaitListDue(t *testing.T) {
	t.Parallel()
	w := newWaitTest(t, waitCallLimit)
	w.gh.on(waitListSteps(t)...).on(waitCISteps(waitCIOut("pending"), nil)...)
	r, code, out := w.run(waitCILine(""))
	if code != exitContinue || out.Returned != "call-limit" {
		t.Fatalf("exit %d, returned %q, want %d call-limit (%s)", code, out.Returned, exitContinue, r.Stderr)
	}
	calls := w.gh.Calls()
	rounds := callsOf(calls, ciChecksCall)
	lists := callsOf(calls, listHeadCall)
	if len(lists) < 3 {
		t.Fatalf("list read %d times, want at least 3 in a call of %v", len(lists), waitCallLimit)
	}
	// The round of each ci-checks call, and the list read before it in the
	// same round, if any: a list read is due in a round when two minutes
	// have passed since the start of the round of the previous list read.
	var lastList time.Time
	li := 0
	for i, at := range rounds {
		roundStart := at
		if i > 0 {
			roundStart = rounds[i-1].Add(waitInterval)
		}
		read := li < len(lists) && lists[li].Before(at) && (i == 0 || lists[li].After(rounds[i-1]))
		due := i == 0 || roundStart.Sub(lastList) >= 2*time.Minute
		if read != due {
			t.Errorf("round %d (start %v): list read %t, want %t", i+1, roundStart.Sub(fakeClockStart), read, due)
		}
		if read {
			lastList = roundStart
			li++
		}
	}
	if li != len(lists) {
		t.Errorf("%d list reads fall outside a round", len(lists)-li)
	}
}

// TestWaitWholeLimit: a whole-wait limit returns wait-limit when the
// cumulative elapsed time is at least the limit and at most the limit, one
// interval, and one round's time; a limit reached over several calls carries
// its streak in the token, also when each call ends during an interval.
func TestWaitWholeLimit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		line      []string // the ci start line when nil
		steps     func(t *testing.T) []cmdrunnertestutil.Step
		callLimit time.Duration
		limit     string
		limitItem string
		profile   string
		bound     time.Duration
		round     time.Duration
	}{
		{
			name: "no_suites_one_call",
			steps: func(t *testing.T) []cmdrunnertestutil.Step {
				return slices.Concat(waitListSteps(t), waitCISteps(waitCIOut("no-suites"), nil))
			},
			// One call holds the five minutes.
			callLimit: waitCallLimit, limit: "no-suites", bound: 5 * time.Minute, round: 5 * waitStep,
		},
		{
			name: "ci_checks_call_failed_over_calls",
			steps: func(t *testing.T) []cmdrunnertestutil.Step {
				return slices.Concat(waitListSteps(t), waitCISteps("", ghFailed()))
			},
			// Each call of 110 seconds ends during an interval.
			callLimit: 110 * time.Second, limit: "call-failed", limitItem: "ci-checks", bound: 15 * time.Minute, round: 5 * waitStep,
		},
		{
			name: "list_call_failed_over_calls",
			steps: func(*testing.T) []cmdrunnertestutil.Step {
				return slices.Concat(waitListFailedSteps(), waitCISteps(waitCIOut("pending"), nil))
			},
			callLimit: waitCallLimit, limit: "call-failed", limitItem: "list", bound: 15 * time.Minute, round: 3 * waitStep,
		},
		{
			// The review row's head read fails as a gh call in every
			// round; the limit names the row's profile.
			name: "review_state_call_failed_over_calls",
			line: waitReviewsLine(),
			steps: func(*testing.T) []cmdrunnertestutil.Step {
				failed := ghStep("", ghFailed(), "api", "--include", "repos/isseis/yt2column/pulls/"+testPR)
				return slices.Concat(baseOK(prHead), waitMentionSteps("["+waitRequestComment+"]"), []cmdrunnertestutil.Step{failed})
			},
			callLimit: 110 * time.Second, limit: "call-failed", limitItem: "review-state", profile: "coderabbit", bound: 15 * time.Minute, round: 10 * waitStep,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWaitTest(t, tc.callLimit)
			w.gh.on(tc.steps(t)...)
			start := tc.line
			if start == nil {
				start = waitCILine("")
			}
			line := start
			var out waitJSON
			calls := 0
			for ; calls < 20; calls++ {
				var code int
				var r *testRun
				r, code, out = w.run(line)
				if code != exitContinue {
					t.Fatalf("call %d: exit %d (%s)", calls+1, code, r.Stderr)
				}
				if out.Returned != "call-limit" {
					break
				}
				line = resumeLine(start, out.Resume)
			}
			if out.Returned != "wait-limit" || out.Limit != tc.limit || out.LimitItem != tc.limitItem || out.LimitProfile != tc.profile {
				t.Fatalf("after %d calls: returned %q limit %q item %q profile %q, want wait-limit %q %q %q",
					calls+1, out.Returned, out.Limit, out.LimitItem, out.LimitProfile, tc.limit, tc.limitItem, tc.profile)
			}
			if tc.callLimit < tc.bound && calls == 0 {
				t.Errorf("one call reached the limit; want it carried over calls")
			}
			elapsed := tokenElapsed(t, out.Resume)
			if elapsed < tc.bound || elapsed > tc.bound+waitInterval+tc.round {
				t.Errorf("elapsed %v, want within [%v, %v]", elapsed, tc.bound, tc.bound+waitInterval+tc.round)
			}
		})
	}
}

// TestWaitCallLimit: with a short call limit, the deadline coming during an
// interval returns call-limit at the deadline, and last holds the last
// round's results.
func TestWaitCallLimit(t *testing.T) {
	t.Parallel()
	const limit = 110 * time.Second
	w := newWaitTest(t, limit)
	w.gh.on(waitListSteps(t)...).on(waitCISteps(waitCIOut("pending"), nil)...)
	r, code, out := w.run(waitCILine(""))
	if code != exitContinue || out.Returned != "call-limit" || out.Limit != "" || out.LimitItem != "" {
		t.Fatalf("exit %d, returned %q limit %q item %q, want %d call-limit (%s)", code, out.Returned, out.Limit, out.LimitItem, exitContinue, r.Stderr)
	}
	if got := w.clock.now().Sub(fakeClockStart); got != limit {
		t.Errorf("returned %v after the start, want at the deadline %v", got, limit)
	}
	var ci struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(out.Last.Items["ci-checks"], &ci); err != nil || ci.State != "pending" {
		t.Errorf("last ci-checks %s (%v), want the last round's pending", out.Last.Items["ci-checks"], err)
	}
	if _, ok := out.Last.Items["list"]; !ok {
		t.Errorf("last has no list")
	}
}

// TestWaitCallLimitMidRead: with the system clock and a short limit, a
// sequential read that hangs until the deadline gets its timeout result and
// the call returns call-limit with exit 0 shortly after the deadline: list's
// head read leaves a list stop that is reread (a failed gh call) and the
// ci-checks read after it call-failed; the base read leaves base-call-failed
// and the review row call-failed. The hanging call is never one of
// mentions' concurrent reads, whose order is not fixed.
func TestWaitCallLimitMidRead(t *testing.T) {
	t.Parallel()
	const limit = 300 * time.Millisecond
	for _, tc := range []struct {
		name  string
		line  []string
		first cmdrunnertestutil.Step // the call that hangs until the deadline
		check func(t *testing.T, out waitJSON)
	}{
		{
			name:  "ci_list",
			line:  waitCILine(""),
			first: headStep(sameRepositoryHead),
			check: func(t *testing.T, out waitJSON) {
				var list struct {
					Stop string `json:"stop"`
				}
				var ci struct {
					State, Reason string
				}
				if err := errors.Join(json.Unmarshal(out.Last.Items["list"], &list), json.Unmarshal(out.Last.Items["ci-checks"], &ci)); err != nil {
					t.Fatal(err)
				}
				if list.Stop != fixprguard.StopResponseRejected || ci.State != "unreadable" || ci.Reason != "call-failed" {
					t.Errorf("list %s, ci-checks %s; want a list stop and call-failed", out.Last.Items["list"], out.Last.Items["ci-checks"])
				}
			},
		},
		{
			name:  "reviews_base",
			line:  waitReviewsLine(),
			first: repoStep(),
			check: func(t *testing.T, out waitJSON) {
				var match struct{ Reason string }
				var rows []struct{ State, Reason string }
				if err := errors.Join(json.Unmarshal(out.Last.HeadMatch, &match), json.Unmarshal(out.Last.Items["review-state"], &rows)); err != nil {
					t.Fatal(err)
				}
				if match.Reason != "base-call-failed" || len(rows) != 1 || rows[0].Reason != "call-failed" {
					t.Errorf("headMatch %s, review-state %s; want base-call-failed and a call-failed row", out.Last.HeadMatch, out.Last.Items["review-state"])
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// The first call hangs until the deadline: list's head read, or
			// the base read's repository lookup. Every later call finds the
			// context done and starts no command.
			gh := cmdrunnertestutil.NewDeadline(cmdrunnertestutil.New(t, tc.first), 1)
			r := newTestRunWithGH(t, t.TempDir(), t.TempDir(), gh)
			r.waitCallLimit = limit
			start := time.Now()
			code := r.Run(t, tc.line...)
			took := time.Since(start)
			if code != exitContinue {
				t.Fatalf("exit %d, want %d (%s)", code, exitContinue, r.Stderr)
			}
			var out waitJSON
			r.Decode(t, &out)
			if out.Returned != "call-limit" {
				t.Fatalf("returned %q, want call-limit", out.Returned)
			}
			if took >= limit+2*time.Second {
				t.Errorf("the call took %v, want under %v", took, limit+2*time.Second)
			}
			tc.check(t, out)
		})
	}
}

// prStateReviewSteps are waitReviewSteps in the order pr-state reads them:
// the base, mentions, then the review-state row.
func prStateReviewSteps(base, comments, graphql string) []cmdrunnertestutil.Step {
	steps := slices.Concat(baseOK(base), []cmdrunnertestutil.Step{
		repoStep(),
		ghStep(`{"login":"isseis"}`, nil, "api", "user"),
		apiIncluded(comments, "issues/"+testPR+"/comments?per_page=100&page=1"),
		apiIncluded(`[]`, "pulls/"+testPR+"/comments?per_page=100&page=1"),
		apiIncluded(`[]`, "pulls/"+testPR+"/reviews?per_page=100&page=1"),
		repoStep(),
		apiIncluded(`{"head":{"sha":"`+prHead+`"},"title":"`+testSecret+`"}`, "pulls/"+testPR),
		ghStep(`{"login":"isseis"}`, nil, "api", "user"),
		apiIncluded(comments, "issues/"+testPR+"/comments?per_page=100&page=1"),
	})
	if graphql != "" {
		steps = append(steps, graphqlStep(graphql), apiIncluded(`[]`, "pulls/"+testPR+"/reviews?per_page=100&page=1"))
	}
	return steps
}

// TestWaitMatchesPRState: over the same responses, each target's
// last.items and last.headMatch equal pr-state's items and headMatch for
// the same items, byte for byte as JSON; a target reads only its items; and
// the output is one JSON line with the protocol. A list stop wait reread
// (exit 0) equals pr-state's list stop.
func TestWaitMatchesPRState(t *testing.T) {
	t.Parallel()
	reviewSteps := func(base string) func(t *testing.T) []cmdrunnertestutil.Step {
		return func(*testing.T) []cmdrunnertestutil.Step {
			return prStateReviewSteps(base, "["+waitRequestComment+"]", waitReviewChecks("Finished"))
		}
	}
	ciStateLine := prStateLine([]string{"list", "ci-checks"}, "--reviewer", testReviewer, "--head", prHead)
	reviewStateLine := prStateLine([]string{"mentions", "review-state"}, waitReviewFlags...)
	for _, tc := range []struct {
		name      string
		steps     func(t *testing.T) []cmdrunnertestutil.Step
		line      []string
		stateLine []string
		stateCode int
		limit     time.Duration
		items     []string
	}{
		{
			name: "ci",
			steps: func(t *testing.T) []cmdrunnertestutil.Step {
				return slices.Concat(waitListSteps(t), waitCISteps(waitCIOut("passed"), nil))
			},
			line:      waitCILine(""),
			stateLine: ciStateLine, stateCode: exitContinue, limit: waitCallLimit,
			items: []string{"ci-checks", "list"},
		},
		{
			name: "ci_list_reread",
			steps: func(*testing.T) []cmdrunnertestutil.Step {
				return slices.Concat(waitListFailedSteps(), waitCISteps(waitCIOut("pending"), nil))
			},
			line:      waitCILine(""),
			stateLine: ciStateLine, stateCode: exitStop, limit: 110 * time.Second,
			items: []string{"ci-checks", "list"},
		},
		{
			name:      "reviews",
			steps:     reviewSteps(prHead),
			line:      waitReviewsLine(),
			stateLine: reviewStateLine, stateCode: exitContinue, limit: waitCallLimit,
			items: []string{"mentions", "review-state"},
		},
		{
			name:      "chosen_review",
			steps:     reviewSteps(prHead),
			line:      waitChosenLine("--posted-request", "1"),
			stateLine: reviewStateLine, stateCode: exitContinue, limit: waitCallLimit,
			items: []string{"mentions", "review-state"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWaitTest(t, tc.limit)
			w.gh.on(tc.steps(t)...)
			r, code, out := w.run(tc.line)
			if code != exitContinue {
				t.Fatalf("exit %d, want %d (%s)", code, exitContinue, r.Stderr)
			}
			if lines := strings.Split(r.Stdout.String(), "\n"); len(lines) != 2 || lines[1] != "" || out.Protocol != fixprguard.Protocol {
				t.Errorf("output %q, want one JSON line with protocol %d", r.Stdout, fixprguard.Protocol)
			}
			if got := slices.Sorted(maps.Keys(out.Last.Items)); !slices.Equal(got, tc.items) {
				t.Errorf("last.items has %v, want %v", got, tc.items)
			}
			stateOut := standalone(t, tc.steps(t), tc.stateLine, tc.stateCode)
			var state struct {
				Items     map[string]json.RawMessage `json:"items"`
				HeadMatch json.RawMessage            `json:"headMatch"`
			}
			if err := json.Unmarshal(stateOut, &state); err != nil {
				t.Fatalf("decode pr-state output: %v", err)
			}
			for _, item := range tc.items {
				sameJSON(t, item, out.Last.Items[item], state.Items[item])
			}
			sameJSON(t, "headMatch", out.Last.HeadMatch, state.HeadMatch)
		})
	}
}

// TestWaitNewThread: a ci wait returns new-thread in the first round when
// list shows a thread that is not known, and does not return while list
// shows only known threads or none.
func TestWaitNewThread(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		known    string
		threads  []ghThread
		returned string
	}{
		{"unknown_thread", "", []ghThread{reviewerThread("")}, "new-thread"},
		{"unknown_among_known", testThreadID, []ghThread{reviewerThread(""), botThread(2, testReviewer)}, "new-thread"},
		{"known_thread", testThreadID, []ghThread{reviewerThread("")}, "call-limit"},
		{"no_thread", "", nil, "call-limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWaitTest(t, 110*time.Second)
			w.gh.on(waitListSteps(t, tc.threads...)...).on(waitCISteps(waitCIOut("pending"), nil)...)
			r, code, out := w.run(waitCILine(tc.known))
			if code != exitContinue || out.Returned != tc.returned {
				t.Fatalf("exit %d, returned %q, want %d %s (%s)", code, out.Returned, exitContinue, tc.returned, r.Stderr)
			}
			// A new thread returns in the first round, which read both items.
			calls := w.gh.Calls()
			if tc.returned == "new-thread" && (len(callsOf(calls, ciChecksCall)) != 1 || len(callsOf(calls, listHeadCall)) != 1) {
				t.Errorf("ci-checks read %d times, list %d; want both once, in the first round",
					len(callsOf(calls, ciChecksCall)), len(callsOf(calls, listHeadCall)))
			}
		})
	}
}

// TestWaitExitCodes: a list stop that is not a failed gh call exits 1 with
// the top-level stop and exactly one diagnostic line; a call that ends with
// a reread list failure exits 0 with no stop and the stop-shaped list; an
// item read's ErrInvalidInput exits 2 with no output; and a token that
// cannot be written is the failed stop.
func TestWaitExitCodes(t *testing.T) {
	t.Parallel()
	t.Run("list_stop", func(t *testing.T) {
		t.Parallel()
		w := newWaitTest(t, waitCallLimit)
		w.gh.on(listCrossSteps()...).on(waitCISteps(waitCIOut("pending"), nil)...)
		r, code, out := w.run(waitCILine(""))
		if code != exitStop || out.Stop == nil || *out.Stop != fixprguard.StopCrossRepository || out.Returned != "stop-result" {
			t.Fatalf("exit %d, output %s; want %d with the cross-repository stop", code, r.Stdout, exitStop)
		}
		if got := r.Stderr.String(); got != "fixprguard: wait: list: cross-repository\n" {
			t.Errorf("stderr %q, want the one list line", got)
		}
		if out.Resume == "" {
			t.Errorf("no resume token")
		}
	})
	t.Run("list_reread_at_call_limit", func(t *testing.T) {
		t.Parallel()
		w := newWaitTest(t, 110*time.Second)
		w.gh.on(waitListFailedSteps()...).on(waitCISteps(waitCIOut("pending"), nil)...)
		r, code, out := w.run(waitCILine(""))
		if code != exitContinue || out.Stop != nil || out.Returned != "call-limit" || r.Stderr.Len() != 0 {
			t.Fatalf("exit %d, output %s, stderr %q; want %d call-limit without a stop", code, r.Stdout, r.Stderr, exitContinue)
		}
		var list struct {
			Stop string `json:"stop"`
		}
		if err := json.Unmarshal(out.Last.Items["list"], &list); err != nil || list.Stop != fixprguard.StopResponseRejected {
			t.Errorf("last list %s, want the response-rejected stop", out.Last.Items["list"])
		}
	})
	t.Run("stop_result_with_list_reread", func(t *testing.T) {
		t.Parallel()
		// ci-checks' rejected result stops the round while list failed as
		// a gh call: the stop is not list's, so no top-level stop.
		w := newWaitTest(t, waitCallLimit)
		w.gh.on(waitListFailedSteps()...).on(waitCISteps(`{}`, nil)...)
		r, code, out := w.run(waitCILine(""))
		if code != exitContinue || out.Stop != nil || out.Returned != "stop-result" || r.Stderr.Len() != 0 {
			t.Fatalf("exit %d, output %s, stderr %q; want %d stop-result without a stop", code, r.Stdout, r.Stderr, exitContinue)
		}
	})
	t.Run("item_invalid_input", func(t *testing.T) {
		t.Parallel()
		// No checked command line reaches an item read with an unusable PR,
		// so the rounds are driven directly with one.
		r := newTestRun(t, t.TempDir(), t.TempDir(), nil)
		g, err := fixprguard.NewGitHubWithoutReviewer(r.gh)
		if err != nil {
			t.Fatal(err)
		}
		w := &waitRounds{e: r.env, g: g, req: waitRequest{read: prStateRequest{items: []prStateItem{itemCIChecks}}}, deadline: time.Now().Add(time.Minute), counted: time.Now()}
		_, err = w.loop(t.Context())
		if !errors.Is(err, fixprguard.ErrInvalidInput) {
			t.Fatalf("loop: %v, want ErrInvalidInput", err)
		}
		if code := stop(r.env, err); code != exitUsage || r.Stdout.Len() != 0 {
			t.Errorf("exit %d, stdout %q; want %d with no output", code, r.Stdout, exitUsage)
		}
	})
	t.Run("token_not_written", func(t *testing.T) {
		t.Parallel()
		r := newTestRun(t, t.TempDir(), t.TempDir(), nil)
		w := &waitRounds{e: r.env}
		_, _, err := w.render(fixprguard.WaitDecision{Return: fixprguard.WaitReturnFinished})
		if err == nil {
			t.Fatal("render of an unusable state succeeded")
		}
		if code := stop(r.env, err); code != exitStop || r.StopKind(t) != fixprguard.StopFailed {
			t.Errorf("exit %d, stdout %s; want %d with the failed stop", code, r.Stdout, exitStop)
		}
	})
}

// TestWaitOutputHasNoBody: with testSecret in comment bodies (a thread's
// body in list's response and a conversation comment's), a PR title, a
// check run's details URL, and gh's standard error, no return reason puts
// it in standard output, standard error, or the token's payload.
func TestWaitOutputHasNoBody(t *testing.T) {
	t.Parallel()
	mention := waitComment("3", "mallory", "User", "@sourceryai "+testSecret)
	// A list read whose stage-one response also carries the thread's body,
	// which stage one does not ask for and must not pass on.
	listWithBody := func(t *testing.T) []cmdrunnertestutil.Step {
		return []cmdrunnertestutil.Step{headStep(sameRepositoryHead), repoStep(), graphqlStep(stageOnePage(t, false, true, reviewerThread(testSecret)))}
	}
	for _, tc := range []struct {
		name     string
		steps    func(t *testing.T) []cmdrunnertestutil.Step
		line     []string
		limit    time.Duration
		returned string
	}{
		{"finished", func(t *testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(listWithBody(t), waitCISteps(waitCIOut("passed"), nil))
		}, waitCILine(testThreadID), waitCallLimit, "finished"},
		{"new_thread", func(t *testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(listWithBody(t), waitCISteps(waitCIOut("pending"), nil))
		}, waitCILine(""), waitCallLimit, "new-thread"},
		{"stop_result", func(*testing.T) []cmdrunnertestutil.Step {
			cross := headStep(`{"isCrossRepository":true,"headRepository":{"id":"R_2","name":"` + testSecret + `"}}`)
			return slices.Concat([]cmdrunnertestutil.Step{cross}, waitCISteps(waitCIOut("pending"), nil))
		}, waitCILine(""), waitCallLimit, "stop-result"},
		{"call_limit", func(*testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(waitListFailedSteps(), waitCISteps("", ghFailed()))
		}, waitCILine(""), 110 * time.Second, "call-limit"},
		{"wait_limit", func(*testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(waitListFailedSteps(), waitCISteps(waitCIOut("no-suites"), nil))
		}, waitCILine(""), waitCallLimit, "wait-limit"},
		{"review_finished", func(*testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(baseOK(prHead), waitReviewSteps("["+waitRequestComment+"]", waitReviewChecks("Finished")))
		}, waitReviewsLine(), waitCallLimit, "finished"},
		{"review_title_unrecognized", func(*testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(baseOK(prHead), waitReviewSteps("["+waitRequestComment+"]", waitReviewChecks(testSecret)))
		}, waitReviewsLine(), waitCallLimit, "stop-result"},
		{"review_call_failed", func(*testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(baseSteps("", ghFailed()), waitReviewSteps("["+waitRequestComment+"]", waitReviewChecks("")))
		}, waitReviewsLine(), 110 * time.Second, "call-limit"},
		{"mention", func(*testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(baseOK(prHead), waitReviewSteps("["+waitRequestComment+","+mention+"]", waitReviewChecks("")))
		}, waitChosenLine(), waitCallLimit, "mention"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWaitTest(t, tc.limit)
			w.gh.on(tc.steps(t)...)
			r, _, out := w.run(tc.line)
			if out.Returned != tc.returned {
				t.Fatalf("returned %q, want %q (%s)", out.Returned, tc.returned, r.Stderr)
			}
			payload, err := json.Marshal(tokenPayload(t, out.Resume))
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{r.Stdout.String(), r.Stderr.String(), string(payload)} {
				if strings.Contains(text, testSecret) {
					t.Errorf("a text GitHub returned reached the output: %s", text)
				}
			}
		})
	}
}

// fileTree maps each file below dir to its content.
func fileTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return files
}

// readCall reports whether a gh call has a read's form: pr view or repo
// view; or api with no method flag, where only a graphql call may carry
// fields or an input (any other api call with one is a POST), and no
// GraphQL query, given as a field or on standard input, is a mutation.
func readCall(c ghCall) bool {
	if len(c.args) >= 2 && (slices.Equal(c.args[:2], []string{"pr", "view"}) || slices.Equal(c.args[:2], []string{"repo", "view"})) {
		return true
	}
	if len(c.args) == 0 || c.args[0] != "api" || strings.Contains(c.stdin, "mutation") {
		return false
	}
	graphql := len(c.args) > 1 && c.args[1] == "graphql"
	for _, a := range c.args {
		switch {
		case strings.HasPrefix(a, "-X"), strings.HasPrefix(a, "--method"):
			return false
		case strings.HasPrefix(a, "-f"), strings.HasPrefix(a, "-F"), strings.HasPrefix(a, "--field"), strings.HasPrefix(a, "--raw-field"), strings.HasPrefix(a, "--input"):
			if !graphql {
				return false
			}
		case strings.HasPrefix(a, "query=") && strings.Contains(a, "mutation"):
			return false
		}
	}
	return true
}

// TestWaitNoWrites: a wait of each target runs no git, every gh call has a
// read's form (no method flag, no GraphQL mutation), and the work tree and
// home directory hold the same files before and after.
func TestWaitNoWrites(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		steps func(t *testing.T) []cmdrunnertestutil.Step
		line  []string
	}{
		{"ci", func(t *testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(waitListSteps(t, reviewerThread("")), waitCISteps(waitCIOut("pending"), nil))
		}, waitCILine(testThreadID)},
		{"reviews", func(*testing.T) []cmdrunnertestutil.Step {
			return slices.Concat(baseOK(prHead), waitReviewSteps("["+waitRequestComment+"]", waitReviewChecks("")))
		}, waitReviewsLine()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWaitTest(t, 110*time.Second)
			w.gh.on(tc.steps(t)...)
			dir, home := t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("kept\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			beforeDir, beforeHome := fileTree(t, dir), fileTree(t, home)
			r := newTestRunWithGH(t, dir, home, w.gh)
			r.git = cmdrunnertestutil.New(t)
			r.gitList = cmdrunnertestutil.New(t)
			r.clock = w.clock
			r.waitCallLimit = w.limit
			if code := r.Run(t, tc.line...); code != exitContinue {
				t.Fatalf("exit %d (%s)", code, r.Stderr)
			}
			for _, c := range w.gh.Calls() {
				if !readCall(c) {
					t.Errorf("gh call %q (stdin %q) is not a read", c.args, c.stdin)
				}
			}
			if !maps.Equal(fileTree(t, dir), beforeDir) || !maps.Equal(fileTree(t, home), beforeHome) {
				t.Errorf("the work tree or home directory changed")
			}
		})
	}
}

// TestWaitResumeBinding: a resume whose target, PR, --posted-request, or
// item values differ from the start's (a value changed, one added, or the
// boundary between two values moved) exits 2 naming the token rule it
// broke, while a resume that changes only the known threads or the approved
// URLs, which may change between calls, is accepted. The diagnostic's
// wording is the contract checked here: it is how the caller tells a stale
// token from another usage error.
func TestWaitResumeBinding(t *testing.T) {
	t.Parallel()
	ci := func(flags ...string) []string {
		return args(cmdWait, slices.Concat([]string{"--for", "ci", "--start"}, flags)...)
	}
	ciFlags := func(head, known string, reviewers ...string) []string {
		flags := []string{"--head", head, "--known-threads", known}
		for _, r := range reviewers {
			flags = append(flags, "--reviewer", r)
		}
		return flags
	}
	ciStart := ci(slices.Concat(ciFlags(prHead, "", testReviewer), []string{testPR})...)
	// review builds a review line for target with the given item flags.
	review := func(target string, items []string, rest ...string) []string {
		return args(cmdWait, slices.Concat([]string{"--for", target, "--start"}, items, rest, []string{testPR})...)
	}
	items := func(observed, requests []string, reviews ...[2]string) []string {
		var flags []string
		for _, o := range observed {
			flags = append(flags, "--observed-bot", o)
		}
		for _, r := range requests {
			flags = append(flags, "--request", r)
		}
		for _, r := range reviews {
			flags = append(flags, "--review", r[0], "--review-request", r[1])
		}
		return flags
	}
	coderabbit := [2]string{"coderabbit=" + testReviewer, "coderabbit=" + testRequest}
	sourcery := [2]string{"sourcery=sourcery-ai", "sourcery=sourcery req"}
	observed := []string{"coderabbit=" + testReviewer}
	requests := []string{"ab", "c"}
	reviewsItems := items(observed, requests, coderabbit)
	reviewsStart := review("reviews", reviewsItems, "--waiting-rows", "")
	chosenStart := review("chosen-review", reviewsItems, "--posted-request", "1")
	const binding = "resume token binding"
	for _, tc := range []struct {
		name   string
		start  []string
		resume []string // with --start, which the test replaces by --resume
		rule   string   // "" when the resume is accepted
	}{
		{"ci_head_changed", ciStart, ci(slices.Concat(ciFlags(prOtherHead, "", testReviewer), []string{testPR})...), binding},
		{"ci_reviewer_changed", ciStart, ci(slices.Concat(ciFlags(prHead, "", "other-bot"), []string{testPR})...), binding},
		{"ci_reviewer_added", ciStart, ci(slices.Concat(ciFlags(prHead, "", testReviewer, "other-bot"), []string{testPR})...), binding},
		{"ci_pr_changed", ciStart, ci(slices.Concat(ciFlags(prHead, "", testReviewer), []string{"43"})...), binding},
		{"ci_known_threads_changed", ciStart, ci(slices.Concat(ciFlags(prHead, testThreadID, testReviewer), []string{testPR})...), ""},
		{"reviews_observed_bot_changed", reviewsStart, review("reviews", items([]string{"coderabbit=other-bot"}, requests, coderabbit)), binding},
		{"reviews_observed_bot_added", reviewsStart, review("reviews", items(append(observed, "sourcery=sourcery-ai"), requests, coderabbit)), binding},
		{"reviews_request_changed", reviewsStart, review("reviews", items(observed, []string{"ab", "d"}, coderabbit)), binding},
		{"reviews_request_added", reviewsStart, review("reviews", items(observed, append(requests, "d"), coderabbit)), binding},
		{"reviews_request_boundary_moved", reviewsStart, review("reviews", items(observed, []string{"a", "bc"}, coderabbit)), binding},
		{"reviews_review_changed", reviewsStart, review("reviews", items(observed, requests, [2]string{"coderabbit=other-bot", coderabbit[1]})), binding},
		{"reviews_review_added", reviewsStart, review("reviews", items(observed, requests, coderabbit, sourcery)), binding},
		{"reviews_review_request_changed", reviewsStart, review("reviews", items(observed, requests, [2]string{coderabbit[0], "coderabbit=other text"})), binding},
		{"reviews_review_request_added", reviewsStart, review("reviews", slices.Concat(reviewsItems, []string{"--review-request", "coderabbit=other text"})), binding},
		{"reviews_approved_urls_changed", reviewsStart, review("reviews", reviewsItems, "--approved-urls", "https://github.com/isseis/yt2column/pull/42#issuecomment-9"), ""},
		{"reviews_to_chosen_review", reviewsStart, review("chosen-review", reviewsItems), "resume token target"},
		{"chosen_posted_request_changed", chosenStart, review("chosen-review", reviewsItems, "--posted-request", "2"), binding},
		{"chosen_posted_request_dropped", chosenStart, review("chosen-review", reviewsItems), binding},
		{"chosen_posted_request_added", review("chosen-review", reviewsItems), review("chosen-review", reviewsItems, "--posted-request", "1"), binding},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newWaitTest(t, waitCallLimit)
			w.gh.on(waitListSteps(t)...).on(waitCISteps(waitCIOut("passed"), nil)...)
			w.gh.on(baseOK(prHead)...).on(waitReviewSteps("[]", "")...)
			r, code, out := w.run(tc.start)
			if code != exitContinue || out.Resume == "" {
				t.Fatalf("start: exit %d, output %s (%s)", code, r.Stdout, r.Stderr)
			}
			r, code, _ = w.run(resumeLine(tc.resume, out.Resume))
			if tc.rule == "" {
				if code != exitContinue {
					t.Errorf("resume: exit %d, want %d (%s)", code, exitContinue, r.Stderr)
				}
				return
			}
			if code != exitUsage || r.Stdout.Len() != 0 || !strings.Contains(r.Stderr.String(), "--resume: invalid input: "+tc.rule) {
				t.Errorf("resume: exit %d, stdout %q, stderr %q; want %d naming %q", code, r.Stdout, r.Stderr, exitUsage, tc.rule)
			}
		})
	}
}
