//go:build test

package fixprguard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
	"github.com/isseis/yt2column/internal/ghci"
)

// prStateMarker is a string placed in a response the tool must not echo.
const prStateMarker = "LEAK-MARKER-7f3a"

// pullStep is the gh api call ReadBaseHead makes for the test PR.
func pullStep(out string, err error) cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{
		Name: "gh", Args: []string{ghAPI, "repos/" + testOwner + "/" + testRepoName + "/pulls/" + testPR}, Out: out, Err: err,
	}
}

// pullBody is a pulls/<n> response whose head.sha is sha.
func pullBody(sha string) string {
	return `{"number":42,"title":"` + prStateMarker + `","head":{"ref":"topic","sha":"` + sha + `","repo":{"id":1}}}`
}

// paddedPullBody is a pullBody padded with an extra member to exactly size
// bytes.
func paddedPullBody(t *testing.T, size int) string {
	t.Helper()
	prefix := `{"head":{"sha":"` + rsHead + `"},"pad":"`
	const suffix = `"}`
	n := size - len(prefix) - len(suffix)
	if n < 0 {
		t.Fatalf("size %d too small", size)
	}
	return prefix + strings.Repeat("x", n) + suffix
}

// hangDeadline is the deadline of the tests whose deadline passes while a
// call hangs. The calls before the hanging one return at once from the fake;
// the margin keeps a slow scheduler from refusing one of them first.
const hangDeadline = time.Second

// expiredContext is a context whose deadline has already passed.
func expiredContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	t.Cleanup(cancel)
	return ctx
}

// newDeadlineGitHub returns a GitHub with the test reviewer over a Deadline
// wrapping a fake that expects exactly steps; waitAt names the calls that
// hang until the context is done.
func newDeadlineGitHub(t *testing.T, waitAt []int, steps ...cmdrunnertestutil.Step) *GitHub {
	t.Helper()
	g, err := NewGitHub(cmdrunnertestutil.NewDeadline(cmdrunnertestutil.New(t, steps...), waitAt...), mustReviewers(t, testReviewer))
	if err != nil {
		t.Fatalf("NewGitHub: %v", err)
	}
	return g
}

func TestReadBaseHead(t *testing.T) {
	t.Parallel()
	callErr := &cmdrunner.ExitError{Code: ghExitFailure, Stderr: []byte(prStateMarker)}
	tooLarge := fmt.Errorf("gh api: %w", cmdrunner.ErrOutputTooLarge)
	rejectedRows := map[string]string{
		"duplicate_sha":       `{"head":{"sha":"` + rsHead + `","sha":"` + rsHead + `"}}`,
		"duplicate_head":      `{"head":{"sha":"` + rsHead + `"},"head":{"sha":"` + rsHead + `"}}`,
		"invalid_utf8":        "{\"head\":{\"sha\":\"" + rsHead + "\"},\"title\":\"\xff\"}",
		"lone_surrogate":      `{"head":{"sha":"` + rsHead + `"},"title":"\ud800"}`,
		"trailing_data":       pullBody(rsHead) + `{}`,
		"over_size_limit":     "", // filled below
		"sha_missing":         `{"head":{"ref":"topic"}}`,
		"head_missing":        `{"title":"x"}`,
		"head_not_object":     `{"head":"` + rsHead + `"}`,
		"sha_not_string":      `{"head":{"sha":42}}`,
		"sha_uppercase":       pullBody(strings.Repeat("A", sha1HexLength)),
		"sha_short":           pullBody(rsHead[:sha1HexLength-1]),
		"sha_carries_marker":  pullBody(prStateMarker),
		"not_object":          `["` + rsHead + `"]`,
		"empty":               ``,
		"sha_with_whitespace": pullBody(" " + rsHead[1:]),
	}
	rows := []struct {
		name  string
		steps func(t *testing.T) []cmdrunnertestutil.Step
		want  BaseHead
	}{
		{"accepts_other_members", func(*testing.T) []cmdrunnertestutil.Step {
			return []cmdrunnertestutil.Step{repoStep(), pullStep(pullBody(rsHead), nil)}
		}, newBaseHead(rsHead)},
		{"size_at_limit", func(t *testing.T) []cmdrunnertestutil.Step {
			return []cmdrunnertestutil.Step{repoStep(), pullStep(paddedPullBody(t, testResponseCap), nil)}
		}, newBaseHead(rsHead)},
		{"call_failed", func(*testing.T) []cmdrunnertestutil.Step {
			return []cmdrunnertestutil.Step{repoStep(), pullStep("", callErr)}
		}, failedBaseHead(BaseHeadCallFailed)},
		{"output_too_large", func(*testing.T) []cmdrunnertestutil.Step {
			return []cmdrunnertestutil.Step{repoStep(), pullStep("", tooLarge)}
		}, failedBaseHead(BaseHeadRejected)},
		{"repo_call_failed", func(*testing.T) []cmdrunnertestutil.Step {
			return []cmdrunnertestutil.Step{{Name: "gh", Args: []string{"repo", "view", "--json", "nameWithOwner"}, Err: callErr}}
		}, failedBaseHead(BaseHeadCallFailed)},
		{"repo_rejected", func(*testing.T) []cmdrunnertestutil.Step {
			return []cmdrunnertestutil.Step{{Name: "gh", Args: []string{"repo", "view", "--json", "nameWithOwner"}, Out: `{"nameWithOwner":"bad"}`}}
		}, failedBaseHead(BaseHeadRejected)},
		{"repo_limit", func(*testing.T) []cmdrunnertestutil.Step {
			return []cmdrunnertestutil.Step{{Name: "gh", Args: []string{"repo", "view", "--json", "nameWithOwner"}, Err: tooLarge}}
		}, failedBaseHead(BaseHeadRejected)},
	}
	for name, body := range rejectedRows {
		rows = append(rows, struct {
			name  string
			steps func(t *testing.T) []cmdrunnertestutil.Step
			want  BaseHead
		}{"rejects/" + name, func(t *testing.T) []cmdrunnertestutil.Step {
			if name == "over_size_limit" {
				body = paddedPullBody(t, testResponseCap+1)
			}
			return []cmdrunnertestutil.Step{repoStep(), pullStep(body, nil)}
		}, failedBaseHead(BaseHeadRejected)})
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			newGH := newTestGitHub
			if tc.name == "size_at_limit" || tc.name == "rejects/over_size_limit" {
				newGH = newTestGitHubSmallCap
			}
			g, _ := newGH(t, tc.steps(t)...)
			got := g.ReadBaseHead(t.Context(), mustPR(t))
			if got != tc.want {
				t.Errorf("ReadBaseHead = %+v, want %+v", got, tc.want)
			}
			// A BaseHead carries a validated commit ID or nothing, so no part
			// of a rejected response or of gh's standard error can reach it.
			if strings.Contains(fmt.Sprintf("%#v", got), prStateMarker) {
				t.Errorf("ReadBaseHead = %#v carries the response's text", got)
			}
		})
	}

	t.Run("unusable_pr_calls_nothing", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t)
		if got := g.ReadBaseHead(t.Context(), PRNumber{}); got != failedBaseHead(BaseHeadRejected) {
			t.Errorf("ReadBaseHead = %+v, want rejected", got)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		t.Parallel()
		for name, tc := range map[string]struct {
			waitAt []int
			steps  []cmdrunnertestutil.Step
		}{
			"repo":  {[]int{1}, []cmdrunnertestutil.Step{repoStep()}},
			"pulls": {[]int{2}, []cmdrunnertestutil.Step{repoStep(), pullStep(pullBody(rsHead), nil)}},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				g := newDeadlineGitHub(t, tc.waitAt, tc.steps...)
				ctx, cancel := context.WithTimeout(t.Context(), hangDeadline)
				defer cancel()
				if got := g.ReadBaseHead(ctx, mustPR(t)); got != failedBaseHead(BaseHeadCallFailed) {
					t.Errorf("ReadBaseHead = %+v, want call-failed", got)
				}
			})
		}
	})
}

func TestExpectedBaseHead(t *testing.T) {
	t.Parallel()
	got, err := ExpectedBaseHead(rsHead)
	if err != nil || got != newBaseHead(rsHead) {
		t.Errorf("ExpectedBaseHead(valid) = %+v, %v", got, err)
	}
	for name, sha := range map[string]string{
		"empty":     "",
		"short":     rsHead[:sha1HexLength-1],
		"long":      rsHead + "a",
		"uppercase": strings.Repeat("A", sha1HexLength),
		"non_hex":   strings.Repeat("g", sha1HexLength),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := ExpectedBaseHead(sha); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("ExpectedBaseHead(%q) err = %v, want ErrInvalidInput", sha, err)
			}
		})
	}
}

func TestCIChecksAt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		base BaseHead
		want ghci.UnreadableReason
	}{
		"call_failed": {failedBaseHead(BaseHeadCallFailed), ghci.UnreadableCall},
		"rejected":    {failedBaseHead(BaseHeadRejected), ghci.UnreadableRejected},
		"zero_base":   {BaseHead{}, ghci.UnreadableRejected},
	} {
		t.Run("no_base/"+name, func(t *testing.T) {
			t.Parallel()
			// The fake has no steps, so any gh call fails the test.
			g, _ := newTestGitHub(t)
			got, err := g.CIChecksAt(t.Context(), mustPR(t), tc.base)
			if err != nil {
				t.Fatalf("CIChecksAt: %v", err)
			}
			want := CIChecksResult{Protocol: Protocol, State: ghci.StateUnreadable, Reason: tc.want, Failing: []ghci.FailingCheck{}}
			if mustJSON(t, got) != mustJSON(t, want) {
				t.Errorf("CIChecksAt = %s, want %s", mustJSON(t, got), mustJSON(t, want))
			}
		})
	}
	t.Run("base_is_the_expected_head", func(t *testing.T) {
		t.Parallel()
		// The PR's head is rsSecond while the base is rsHead, so only a
		// call that passed the base as the expected head reads head-changed.
		calls := 0
		g, err := NewGitHubWithoutReviewer(&ciFakeRunner{run: func(context.Context, string, ...string) ([]byte, error) {
			calls++
			if calls == 1 {
				return []byte(repositoryView), nil
			}
			return []byte(ciGraphQLResponse(rsSecond, "COMPLETED", "SUCCESS", "COMPLETED", "SUCCESS")), nil
		}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := g.CIChecksAt(t.Context(), mustPR(t), newBaseHead(rsHead))
		if err != nil {
			t.Fatalf("CIChecksAt: %v", err)
		}
		if calls != 2 || got.State != ghci.StateUnreadable || got.Reason != ghci.UnreadableHeadChanged {
			t.Errorf("CIChecksAt = %s after %d calls, want unreadable head-changed after 2", mustJSON(t, got), calls)
		}
	})
	t.Run("unusable_pr", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t)
		if _, err := g.CIChecksAt(t.Context(), PRNumber{}, failedBaseHead(BaseHeadCallFailed)); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("err = %v, want ErrInvalidInput", err)
		}
	})
}

func TestListWithin(t *testing.T) {
	t.Parallel()
	// A thread by a user needs a permission lookup, the call the deadline
	// passes during.
	userThread := testThread{id: testThreadID(1), comments: []testComment{userComment(1, "alice")}}
	page := func(t *testing.T) []string { return []string{stageOneResponse(t, []testThread{userThread}, false, "")} }

	t.Run("no_deadline_keeps_list", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t, listSteps(page(t), roleStep("alice", "write"))...)
		list, err := g.ListWithin(t.Context(), mustPR(t))
		if err != nil || len(list.Threads) != 1 || !list.Threads[0].Trusted {
			t.Errorf("ListWithin = %+v, %v; want one trusted thread", list, err)
		}
	})
	t.Run("list_stop_kept", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t, headStep(`{"isCrossRepository":true,"headRepository":{"id":"R_1"}}`))
		if _, err := g.ListWithin(t.Context(), mustPR(t)); !errors.Is(err, ErrCrossRepository) {
			t.Errorf("ListWithin err = %v, want ErrCrossRepository", err)
		}
	})
	t.Run("deadline_during_permission_lookup", func(t *testing.T) {
		t.Parallel()
		// Call 4 is the permission lookup. List alone turns its failure
		// into a finding and succeeds, so the stop comes from ListWithin.
		lookup := permissionStep("alice", permissionResponse("write"), nil)
		run := func(within bool) (ThreadList, error) {
			g := newDeadlineGitHub(t, []int{4}, listSteps(page(t), lookup)...)
			ctx, cancel := context.WithTimeout(t.Context(), hangDeadline)
			defer cancel()
			if within {
				return g.ListWithin(ctx, mustPR(t))
			}
			return g.List(ctx, mustPR(t))
		}
		if list, err := run(false); err != nil || len(list.Threads) != 1 || list.Threads[0].Trusted {
			t.Fatalf("List = %+v, %v; want success with an untrusted thread", list, err)
		}
		list, err := run(true)
		if !errors.Is(err, ErrResponseRejected) || list.Threads != nil {
			t.Errorf("ListWithin = %+v, %v; want no list and ErrResponseRejected", list, err)
		}
	})
	t.Run("list_stop_kept_after_deadline", func(t *testing.T) {
		t.Parallel()
		// The context ends while List reads the head, which reports a fork:
		// List's own stop is kept rather than turned into a timeout.
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		step := headStep(`{"isCrossRepository":true,"headRepository":{"id":"R_1"}}`)
		step.Effect = func() error { cancel(); return nil }
		g, _ := newTestGitHub(t, step)
		if _, err := g.ListWithin(ctx, mustPR(t)); !errors.Is(err, ErrCrossRepository) {
			t.Errorf("ListWithin err = %v, want ErrCrossRepository", err)
		}
	})
	t.Run("invalid_input_kept", func(t *testing.T) {
		t.Parallel()
		g, _ := newTestGitHub(t)
		if _, err := g.ListWithin(expiredContext(t), PRNumber{}); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("ListWithin err = %v, want ErrInvalidInput", err)
		}
	})
}

func TestJudgeHeadMatch(t *testing.T) {
	t.Parallel()
	base := newBaseHead(rsHead)
	withHead := func(head string, state RequestState) PRReviewState {
		s := newReviewState(ProfileCodeRabbit, state)
		s.Head = head
		return s
	}
	ci := func(state ghci.State, reason ghci.UnreadableReason) *CIChecksResult {
		return &CIChecksResult{Protocol: Protocol, State: state, Reason: reason, Failing: []ghci.FailingCheck{}}
	}
	passed := ci(ghci.StatePassed, ghci.UnreadableNone)
	headChanged := ci(ghci.StateUnreadable, ghci.UnreadableHeadChanged)
	unreadableCI := ci(ghci.StateUnreadable, ghci.UnreadableCall)
	for _, tc := range []struct {
		name string
		in   HeadMatchInput
		want HeadMatch
	}{
		// Rule 1 comes before rule 2: the review state's head differs from
		// nothing when there is no base.
		{
			"rule1_call_failed",
			HeadMatchInput{Base: failedBaseHead(BaseHeadCallFailed), ReviewStates: []PRReviewState{withHead(rsSecond, RequestNone)}},
			HeadMatch{Result: HeadMatchUndecided, Reason: HeadMatchReasonBaseCallFailed},
		},
		{
			"rule1_rejected",
			HeadMatchInput{Base: failedBaseHead(BaseHeadRejected), CIChecks: headChanged},
			HeadMatch{Result: HeadMatchUndecided, Reason: HeadMatchReasonBaseRejected},
		},
		{
			"rule1_zero_base",
			HeadMatchInput{ReviewStates: []PRReviewState{withHead(rsHead, RequestNone)}},
			HeadMatch{Result: HeadMatchUndecided, Reason: HeadMatchReasonBaseRejected},
		},
		{
			"rule2_review_state_head",
			HeadMatchInput{Base: base, ReviewStates: []PRReviewState{withHead(rsHead, RequestNone), withHead(rsSecond, RequestNone)}, CIChecks: passed},
			HeadMatch{Base: rsHead, Result: HeadMatchDiffered, Reason: HeadMatchReasonReviewStateHead},
		},
		// A review state read as unreadable after its head was read still
		// carries the head and is compared.
		{
			"rule2_unreadable_with_head",
			HeadMatchInput{Base: base, ReviewStates: []PRReviewState{withHead(rsSecond, RequestUnreadable)}},
			HeadMatch{Base: rsHead, Result: HeadMatchDiffered, Reason: HeadMatchReasonReviewStateHead},
		},
		{
			"rule2_ci_head_changed",
			HeadMatchInput{Base: base, ReviewStates: []PRReviewState{withHead(rsHead, RequestNone)}, CIChecks: headChanged},
			HeadMatch{Base: rsHead, Result: HeadMatchDiffered, Reason: HeadMatchReasonCIHeadChanged},
		},
		{
			"rule2_both_reads_review_state_head",
			HeadMatchInput{Base: base, ReviewStates: []PRReviewState{withHead(rsSecond, RequestNone)}, CIChecks: headChanged},
			HeadMatch{Base: rsHead, Result: HeadMatchDiffered, Reason: HeadMatchReasonReviewStateHead},
		},
		{
			"rule3_no_ci",
			HeadMatchInput{Base: base, ReviewStates: []PRReviewState{withHead("", RequestUnreadable)}},
			HeadMatch{Base: rsHead, Result: HeadMatchUndecided, Reason: HeadMatchReasonNoItemHead},
		},
		{
			"rule3_ci_unreadable",
			HeadMatchInput{Base: base, ReviewStates: []PRReviewState{withHead("", RequestUnreadable)}, CIChecks: unreadableCI},
			HeadMatch{Base: rsHead, Result: HeadMatchUndecided, Reason: HeadMatchReasonNoItemHead},
		},
		{
			"rule3_only_ci_unreadable",
			HeadMatchInput{Base: base, CIChecks: unreadableCI},
			HeadMatch{Base: rsHead, Result: HeadMatchUndecided, Reason: HeadMatchReasonNoItemHead},
		},
		{
			"rule4_review_state_agrees",
			HeadMatchInput{Base: base, ReviewStates: []PRReviewState{withHead(rsHead, RequestNone), withHead("", RequestUnreadable)}, CIChecks: unreadableCI},
			HeadMatch{Base: rsHead, Result: HeadMatchAgreed},
		},
		{
			"rule4_only_ci_read",
			HeadMatchInput{Base: base, ReviewStates: []PRReviewState{withHead("", RequestUnreadable)}, CIChecks: passed},
			HeadMatch{Base: rsHead, Result: HeadMatchAgreed},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := JudgeHeadMatch(tc.in); got != tc.want {
				t.Errorf("JudgeHeadMatch = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestHeadMatchEnums(t *testing.T) {
	t.Parallel()
	for name, marshal := range map[string]func() ([]byte, error){
		"result": HeadMatchResult(99).MarshalText,
		"reason": HeadMatchReason(99).MarshalText,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := marshal(); !errors.Is(err, errUnknownEnum) {
				t.Errorf("err = %v, want errUnknownEnum", err)
			}
		})
	}
	// Every listed value marshals, in the order the guide lists them.
	checkEnumNames(t, "HeadMatchResults", HeadMatchResults(), []string{"undecided", "agreed", "differed"})
	checkEnumNames(t, "HeadMatchReasons", HeadMatchReasons(), []string{"base-call-failed", "base-rejected", "no-item-head", "review-state-head", "ci-head-changed"})
	got := mustJSON(t, HeadMatch{Base: rsHead, Result: HeadMatchDiffered, Reason: HeadMatchReasonCIHeadChanged})
	if want := `{"base":"` + rsHead + `","result":"differed","reason":"ci-head-changed"}`; got != want {
		t.Errorf("HeadMatch JSON = %s, want %s", got, want)
	}
	// The empty reason is not listed for the guide, but an agreed match still
	// marshals it as the empty name.
	got = mustJSON(t, HeadMatch{Base: rsHead, Result: HeadMatchAgreed})
	if want := `{"base":"` + rsHead + `","result":"agreed","reason":""}`; got != want {
		t.Errorf("agreed HeadMatch JSON = %s, want %s", got, want)
	}
}

// TestDeadlineResults calls each reading function pr-state uses with a
// context whose deadline has passed, through a runner that refuses the call
// without starting a command, as the real runner does, and checks the result
// each function gives for that refusal. That gh is not started is the
// runner's guarantee, not the functions'; the fake has no steps only so that
// a wrapper which let a call through would fail here.
func TestDeadlineResults(t *testing.T) {
	t.Parallel()
	newGitHub := func(t *testing.T) *GitHub { return newDeadlineGitHub(t, nil) }
	pr := mustPR(t)
	t.Run("head", func(t *testing.T) {
		t.Parallel()
		if _, err := newGitHub(t).Head(expiredContext(t), pr); !errors.Is(err, ErrResponseRejected) {
			t.Errorf("Head err = %v, want ErrResponseRejected", err)
		}
	})
	t.Run("list_within", func(t *testing.T) {
		t.Parallel()
		if _, err := newGitHub(t).ListWithin(expiredContext(t), pr); !errors.Is(err, ErrResponseRejected) {
			t.Errorf("ListWithin err = %v, want ErrResponseRejected", err)
		}
	})
	t.Run("read_base_head", func(t *testing.T) {
		t.Parallel()
		if got := newGitHub(t).ReadBaseHead(expiredContext(t), pr); got != failedBaseHead(BaseHeadCallFailed) {
			t.Errorf("ReadBaseHead = %+v, want call-failed", got)
		}
	})
	t.Run("interaction_limits", func(t *testing.T) {
		t.Parallel()
		got := newGitHub(t).InteractionLimits(expiredContext(t), pr)
		if got.State != InteractionUnverifiable || got.Reason != UnverifiableTimeout {
			t.Errorf("InteractionLimits = %+v, want unverifiable timeout", got)
		}
	})
	t.Run("mentions", func(t *testing.T) {
		t.Parallel()
		got, err := newGitHub(t).PRMentions(expiredContext(t), MentionScanRequest{PR: pr, ObservedBots: defaultObservedBots(t), Requests: defaultMentionRequests})
		if err != nil || got.State != MentionScanUnreadable || got.Reason != UnreadableCall {
			t.Errorf("PRMentions = %+v, %v; want unreadable call-failed", got, err)
		}
	})
	t.Run("review_state", func(t *testing.T) {
		t.Parallel()
		got, err := newGitHub(t).PRReviewState(expiredContext(t), ReviewStateRequest{PR: pr, Profile: ProfileCodeRabbit, Reviewer: mustLogin(t, testReviewer), Requests: []string{rsRequestText}})
		if err != nil || got.State != RequestUnreadable || got.Reason != UnreadableCall {
			t.Errorf("PRReviewState = %+v, %v; want unreadable call-failed", got, err)
		}
	})
	t.Run("ci_checks", func(t *testing.T) {
		t.Parallel()
		got, err := newGitHub(t).CIChecks(expiredContext(t), CIChecksRequest{PR: pr})
		if err != nil || got.State != ghci.StateUnreadable || got.Reason != ghci.UnreadableCall {
			t.Errorf("CIChecks = %+v, %v; want unreadable call-failed", got, err)
		}
	})
}
