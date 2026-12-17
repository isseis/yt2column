//go:build test

package fixprguard

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/ghci"
)

// enumNames names each value through MarshalText.
func enumNames[T interface{ MarshalText() ([]byte, error) }](t *testing.T, values ...T) []string {
	t.Helper()
	out := make([]string, len(values))
	for i, v := range values {
		text, err := v.MarshalText()
		if err != nil {
			t.Fatalf("MarshalText(%v) = %v", v, err)
		}
		out[i] = string(text)
	}
	return out
}

// TestWaitEnums names every value the list functions return and checks the
// zero values: a target has no name, a return is stop-result, and a limit
// and a limit item are empty.
func TestWaitEnums(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		got  []string
		want []string
	}{
		{"targets", enumNames(t, WaitTargets()...), []string{"ci", "reviews", "chosen-review"}},
		{"returns", enumNames(t, WaitReturns()...), []string{
			"stop-result", "finished", "new-thread", "head-changed", "mention", "request-replaced", "call-limit", "wait-limit",
		}},
		{"limits", enumNames(t, WaitLimits()...), []string{"ci-overall", "no-suites", "call-failed", "request-absent"}},
		{"limit_items", enumNames(t, WaitLimitItems()...), []string{"mentions", "review-state", "ci-checks", "list", "base-head"}},
		{"zero_return", enumNames(t, WaitReturn(0)), []string{"stop-result"}},
		{"zero_limit", enumNames(t, WaitLimit(0)), []string{""}},
		{"zero_limit_item", enumNames(t, WaitLimitItem(0)), []string{""}},
	} {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s: names = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
	for _, v := range []interface{ MarshalText() ([]byte, error) }{
		WaitTarget(0), WaitTargetChosenReview + 1, WaitReturnWaitLimit + 1,
		WaitLimitRequestAbsent + 1, WaitLimitItemBaseHead + 1,
	} {
		if _, err := v.MarshalText(); !errors.Is(err, errUnknownEnum) {
			t.Errorf("MarshalText(%v) = %v, want errUnknownEnum", v, err)
		}
	}
}

func TestParseRequestID(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value string
		want  int64 // 0: rejected
	}{
		{"1", 1},
		{"4091234567", 4091234567},
		{"9223372036854775807", 9223372036854775807},
		{"9223372036854775808", 0},
		{"", 0},
		{"0", 0},
		{"012", 0},
		{"+12", 0},
		{"-12", 0},
		{"1 2", 0},
		{"12a", 0},
	} {
		id, err := ParseRequestID(tc.value)
		if tc.want == 0 {
			if !errors.Is(err, ErrInvalidInput) || id.usable() {
				t.Errorf("ParseRequestID(%q) = %v, %v; want unusable, ErrInvalidInput", tc.value, id, err)
			}
			continue
		}
		if err != nil || id.number() != tc.want {
			t.Errorf("ParseRequestID(%q) = %d, %v; want %d", tc.value, id.number(), err, tc.want)
		}
	}
}

// TestParseWaitLists covers the rules the three list flags share, each on
// every flag, and the rules of --waiting-rows alone.
func TestParseWaitLists(t *testing.T) {
	t.Parallel()
	thread, url := testThreadID(1), testCommentURL(1)
	join := func(n int, element func(int) string) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = element(i)
		}
		return strings.Join(parts, ",")
	}
	threads := func(n int) string { return join(n, testThreadID) }
	urls := func(n int) string { return join(n, func(i int) string { return testCommentURL(int64(i + 1)) }) }
	both := []ReviewProfile{ProfileCodeRabbit, ProfileSourcery}

	parseKnown := func(v string) (func(string) bool, error) {
		k, err := ParseKnownThreads(v)
		return k.has, err
	}
	parseApproved := func(v string) (func(string) bool, error) {
		a, err := ParseApprovedURLs(v)
		return a.has, err
	}
	for _, tc := range []struct {
		name    string
		parse   func(string) (func(string) bool, error)
		value   string
		wantErr error
		has     []string // elements the parsed list must hold
	}{
		{"known_empty", parseKnown, "", nil, nil},
		{"known_two", parseKnown, threads(2), nil, []string{testThreadID(0), testThreadID(1)}},
		{"known_at_cap", parseKnown, threads(maxListThreads), nil, []string{testThreadID(maxListThreads - 1)}},
		{"known_over_cap", parseKnown, threads(maxListThreads + 1), errListCount, nil},
		{"known_empty_element", parseKnown, thread + ",," + testThreadID(2), errListEmptyElement, nil},
		{"known_leading_comma", parseKnown, "," + thread, errListEmptyElement, nil},
		{"known_trailing_comma", parseKnown, thread + ",", errListEmptyElement, nil},
		{"known_duplicate", parseKnown, thread + "," + thread, errListDuplicate, nil},
		{"known_form", parseKnown, thread + "," + url, errListForm, nil},
		{"known_space", parseKnown, thread + ", " + testThreadID(2), errListForm, nil},
		{"approved_empty", parseApproved, "", nil, nil},
		{"approved_two", parseApproved, urls(2), nil, []string{testCommentURL(1), testCommentURL(2)}},
		{"approved_at_cap", parseApproved, urls(maxApprovedURLs), nil, []string{testCommentURL(maxApprovedURLs)}},
		{"approved_over_cap", parseApproved, urls(maxApprovedURLs + 1), errListCount, nil},
		{"approved_empty_element", parseApproved, url + ",,", errListEmptyElement, nil},
		{"approved_duplicate", parseApproved, url + "," + url, errListDuplicate, nil},
		{"approved_form", parseApproved, url + "," + thread, errListForm, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			has, err := tc.parse(tc.value)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) || !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("parse = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parse = %v", err)
			}
			for _, e := range tc.has {
				if !has(e) {
					t.Errorf("list lacks %q", e)
				}
			}
			if has(thread+"x") || has(url+"x") {
				t.Error("list holds an element it was not given")
			}
		})
	}

	for _, tc := range []struct {
		name    string
		value   string
		reviews []ReviewProfile
		want    []ReviewProfile
		wantErr error
	}{
		{"empty", "", both, []ReviewProfile{}, nil},
		{"one", "sourcery", both, []ReviewProfile{ProfileSourcery}, nil},
		{"both_in_given_order", "sourcery,coderabbit", both, []ReviewProfile{ProfileSourcery, ProfileCodeRabbit}, nil},
		{"not_reviewed", "sourcery", []ReviewProfile{ProfileCodeRabbit}, nil, errListNotReviewed},
		{"over_cap", "coderabbit,sourcery", []ReviewProfile{ProfileCodeRabbit}, nil, errListCount},
		{"duplicate", "coderabbit,coderabbit", both, nil, errListDuplicate},
		{"unknown_profile", "codex", both, nil, errListForm},
		{"case", "CodeRabbit", both, nil, errListForm},
		{"empty_element", "coderabbit,", both, nil, errListEmptyElement},
	} {
		t.Run("waiting_rows_"+tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseWaitingRows(tc.value, tc.reviews)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) || !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("ParseWaitingRows = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil || len(got) != len(tc.want) || got == nil {
				t.Fatalf("ParseWaitingRows = %v, %v; want %v", got, err, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("row %d = %v, want %v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// TestWaitZeroInputs checks that a zero or unusable input gives an unusable
// value rather than one bound to nothing.
func TestWaitZeroInputs(t *testing.T) {
	t.Parallel()
	pr := mustPR(t)
	items := NewWaitItemValues("", nil, nil, nil, nil, nil)
	var zeroID RequestID
	// oneReview is what a chosen-review wait takes, so only the request ID
	// can make zero_posted unusable.
	oneReview := NewWaitItemValues("", nil, nil, nil, []string{testReviewSourcery}, nil)
	if !NewWaitBinding(WaitTargetChosenReview, pr, oneReview, nil).usable() {
		t.Fatal("chosen-review binding without --posted-request is unusable")
	}
	// A posted request ID belongs to a chosen-review wait only; ciItems and
	// oneReview make a usable binding of the other targets without one.
	postedID, err := ParseRequestID("42")
	if err != nil {
		t.Fatal(err)
	}
	ciItems := NewWaitItemValues(strings.Repeat("a", 40), []string{"reviewer"}, nil, nil, nil, nil)
	if !NewWaitBinding(WaitTargetCI, pr, ciItems, nil).usable() || !NewWaitBinding(WaitTargetReviews, pr, oneReview, nil).usable() {
		t.Fatal("ci or reviews binding without --posted-request is unusable")
	}
	for _, tc := range []struct {
		name string
		b    WaitBinding
	}{
		{"zero_items", NewWaitBinding(WaitTargetCI, pr, WaitItemValues{}, nil)},
		{"zero_target", NewWaitBinding(0, pr, items, nil)},
		{"unknown_target", NewWaitBinding(WaitTargetChosenReview+1, pr, items, nil)},
		{"zero_pr", NewWaitBinding(WaitTargetCI, PRNumber{}, items, nil)},
		{"zero_posted", NewWaitBinding(WaitTargetChosenReview, pr, oneReview, &zeroID)},
		{"posted_for_ci", NewWaitBinding(WaitTargetCI, pr, ciItems, &postedID)},
		{"posted_for_reviews", NewWaitBinding(WaitTargetReviews, pr, oneReview, &postedID)},
	} {
		if tc.b.usable() || tc.b.Target() != 0 {
			t.Errorf("%s: binding usable = %v, target = %v; want unusable with no target", tc.name, tc.b.usable(), tc.b.Target())
		}
	}
	if b := NewWaitBinding(WaitTargetReviews, pr, NewWaitItemValues("", nil, nil, nil, []string{testReviewSourcery}, nil), nil); !b.usable() || b.Target() != WaitTargetReviews {
		t.Errorf("checked inputs: binding usable = %v, target = %v; want usable reviews", b.usable(), b.Target())
	}
	for _, tc := range []struct {
		target WaitTarget
		review []string
	}{
		{WaitTargetReviews, []string{"coderabbit"}},
		{WaitTargetReviews, []string{testReviewCodeRabbit, "coderabbit=other"}},
		{WaitTargetReviews, nil},
		{WaitTargetChosenReview, nil},
		{WaitTargetChosenReview, []string{testReviewCodeRabbit, testReviewSourcery}},
	} {
		if b := NewWaitBinding(tc.target, pr, NewWaitItemValues("", nil, nil, nil, tc.review, nil), nil); b.usable() {
			t.Errorf("target %d, --review %q: binding usable, want unusable", tc.target, tc.review)
		}
	}

	// A state built from an unusable binding, or with waiting rows the
	// binding does not take, is unusable.
	ci := testWaitBinding(t, WaitTargetCI, "")
	reviews := testWaitBinding(t, WaitTargetReviews, "")
	for _, tc := range []struct {
		name string
		s    WaitState
	}{
		{"zero_binding", NewWaitState(WaitBinding{}, testWaitStart, nil)},
		{"start_before_epoch", NewWaitState(ci, time.UnixMilli(-1), nil)},
		{"rows_for_ci", NewWaitState(ci, testWaitStart, []ReviewProfile{ProfileSourcery})},
		{"rows_repeated", NewWaitState(reviews, testWaitStart, []ReviewProfile{ProfileSourcery, ProfileSourcery})},
		{"zero_state", WaitState{}},
	} {
		if _, err := tc.s.Token(); !errors.Is(err, errWaitStateUnusable) {
			t.Errorf("%s: Token = %v, want errWaitStateUnusable", tc.name, err)
		}
		tc.s.AddElapsed(time.Minute)
		if tc.s.ListDue() || tc.s.stateElapsed != 0 {
			t.Errorf("%s: an unusable state reads list or counts time", tc.name)
		}
	}
	if _, err := DecodeWaitState("a.b", WaitBinding{}, testWaitStart); !errors.Is(err, errWaitBindingUnusable) || !errors.Is(err, ErrInvalidInput) {
		t.Errorf("DecodeWaitState with a zero binding = %v, want errWaitBindingUnusable", err)
	}
}

// TestWaitBindingDigest checks that two bindings whose values differ only
// where one element ends and the next begins have different digests, and
// that a binding built twice from the same values has the same one.
func TestWaitBindingDigest(t *testing.T) {
	t.Parallel()
	pr := mustPR(t)
	id := func(t *testing.T, s string) *RequestID {
		t.Helper()
		r, err := ParseRequestID(s)
		if err != nil {
			t.Fatal(err)
		}
		return &r
	}
	type flags struct{ reviewer, observedBot, request, review, reviewRequest []string }
	bind := func(target WaitTarget, f flags, posted *RequestID) WaitBinding {
		if f.review == nil { // a review wait takes one --review here
			f.review = []string{testReviewSourcery}
		}
		return NewWaitBinding(target, pr, NewWaitItemValues("", f.reviewer, f.observedBot, f.request, f.review, f.reviewRequest), posted)
	}
	reviews := func(f flags) WaitBinding { return bind(WaitTargetReviews, f, nil) }
	pairs := []struct {
		name string
		a, b WaitBinding
	}{
		{
			"boundary_between_flags",
			reviews(flags{observedBot: []string{"A", "B"}, request: []string{"C"}}),
			reviews(flags{observedBot: []string{"A"}, request: []string{"B", "C"}}),
		},
		{
			"flag_moved",
			reviews(flags{reviewer: []string{"a"}}),
			reviews(flags{observedBot: []string{"a"}}),
		},
		{
			"posted_absent_and_present",
			bind(WaitTargetChosenReview, flags{}, nil),
			bind(WaitTargetChosenReview, flags{}, id(t, "1")),
		},
		{
			"head_absent_and_present",
			NewWaitBinding(WaitTargetCI, pr, NewWaitItemValues("", []string{"r"}, nil, nil, nil, nil), nil),
			NewWaitBinding(WaitTargetCI, pr, NewWaitItemValues(strings.Repeat("a", 40), []string{"r"}, nil, nil, nil, nil), nil),
		},
		{
			"head_value",
			NewWaitBinding(WaitTargetCI, pr, NewWaitItemValues(strings.Repeat("a", 40), []string{"r"}, nil, nil, nil, nil), nil),
			NewWaitBinding(WaitTargetCI, pr, NewWaitItemValues(strings.Repeat("b", 40), []string{"r"}, nil, nil, nil, nil), nil),
		},
		{
			"posted_value",
			bind(WaitTargetChosenReview, flags{}, id(t, "1")),
			bind(WaitTargetChosenReview, flags{}, id(t, "2")),
		},
		{
			"target",
			bind(WaitTargetReviews, flags{}, nil),
			bind(WaitTargetChosenReview, flags{}, nil),
		},
	}
	// The same flag's values joined into one by a character a delimited
	// encoding could read as a boundary.
	for _, sep := range []string{",", "=", "\n", "\x00", ""} {
		pairs = append(pairs, struct {
			name string
			a, b WaitBinding
		}{
			"boundary_within_flag_" + strconv.Quote(sep),
			reviews(flags{request: []string{"a", "b"}}),
			reviews(flags{request: []string{"a" + sep + "b"}}),
		})
	}
	for _, p := range pairs {
		if !p.a.usable() || !p.b.usable() {
			t.Fatalf("%s: a binding is unusable", p.name)
		}
		if p.a.digest() == p.b.digest() {
			t.Errorf("%s: digests are equal", p.name)
		}
	}
	same := flags{reviewer: []string{"x"}, request: []string{"coderabbit=a"}}
	if a, b := reviews(same), reviews(same); a.digest() != b.digest() {
		t.Error("the same values give different digests")
	}
}

// waitTokenForm is the token's form, written independently of the decoder.
var waitTokenForm = regexp.MustCompile(`^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$`)

// testWaitStart is the wall-clock start of the waits the token tests build.
var testWaitStart = time.UnixMilli(1_765_000_000_000)

const (
	testReviewCodeRabbit = "coderabbit=coderabbitai"
	testReviewSourcery   = "sourcery=sourcery-ai"
)

// testWaitBinding builds a usable binding of target with the flag values a
// wait of that target takes; posted is "" for no --posted-request.
func testWaitBinding(t *testing.T, target WaitTarget, posted string) WaitBinding {
	t.Helper()
	var items WaitItemValues
	switch target {
	case WaitTargetCI:
		items = NewWaitItemValues(strings.Repeat("a", 40), []string{"reviewer"}, nil, nil, nil, nil)
	case WaitTargetReviews:
		items = NewWaitItemValues("", nil, []string{testReviewCodeRabbit, testReviewSourcery}, []string{"@coderabbitai review"},
			[]string{testReviewCodeRabbit, testReviewSourcery}, []string{"coderabbit=a", "sourcery=b"})
	default:
		items = NewWaitItemValues("", nil, []string{testReviewSourcery}, []string{"r"}, []string{testReviewSourcery}, []string{"sourcery=b"})
	}
	var id *RequestID
	if posted != "" {
		r, err := ParseRequestID(posted)
		if err != nil {
			t.Fatal(err)
		}
		id = &r
	}
	b := NewWaitBinding(target, mustPR(t), items, id)
	if !b.usable() {
		t.Fatal("test binding unusable")
	}
	return b
}

// fullWaitState is a full state of target: every streak of the target
// running as long as the elapsed time, every profile waiting, and a posted
// request state. Its numbers are far below their bounds, and so is the
// token below the length cap.
func fullWaitState(t *testing.T, target WaitTarget) (WaitState, WaitBinding) {
	t.Helper()
	posted := ""
	if target == WaitTargetChosenReview {
		posted = "9223372036854775807"
	}
	b := testWaitBinding(t, target, posted)
	var rows []ReviewProfile
	if target == WaitTargetReviews {
		rows = b.reviews()
	}
	s := NewWaitState(b, testWaitStart, rows)
	s.stateElapsed = 123_456_789 * time.Millisecond
	for _, w := range s.streaks() {
		*w = waitStreak{streakOn: true, streakLen: s.stateElapsed}
	}
	if target == WaitTargetChosenReview {
		s.statePosted = waitPostedReplaced
	}
	return s, b
}

func mustToken(t *testing.T, s WaitState) string {
	t.Helper()
	token, err := s.Token()
	if err != nil {
		t.Fatalf("Token = %v", err)
	}
	return token
}

// carriedState is the part of a state a token carries, for comparing a
// state with its decoded token.
func carriedState(s WaitState) WaitState {
	s.stateListRead, s.stateSinceList, s.stateAtOnce = false, 0, 0
	return s
}

func TestWaitStateToken(t *testing.T) {
	t.Parallel()
	for _, target := range WaitTargets() {
		name, _ := target.MarshalText()
		t.Run(string(name), func(t *testing.T) {
			t.Parallel()
			full, b := fullWaitState(t, target)
			// A state just started has no streak; the full one has them all.
			for _, s := range []WaitState{NewWaitState(b, testWaitStart, nil), full} {
				token := mustToken(t, s)
				if len(token) > maxWaitTokenBytes {
					t.Errorf("token is %d bytes, over %d", len(token), maxWaitTokenBytes)
				}
				if !waitTokenForm.MatchString(token) {
					t.Errorf("token %q is not two base64url parts joined by a dot", token)
				}
				now := testWaitStart.Add(s.stateElapsed)
				got, err := DecodeWaitState(token, b, now)
				if err != nil {
					t.Fatalf("DecodeWaitState = %v", err)
				}
				if !reflect.DeepEqual(got, carriedState(s)) {
					t.Errorf("decoded state = %+v, want %+v", got, carriedState(s))
				}
			}
		})
	}
	// Elapsed time and streaks are truncated to whole milliseconds.
	b := testWaitBinding(t, WaitTargetCI, "")
	s := NewWaitState(b, testWaitStart, nil)
	s.AddElapsed(1500 * time.Microsecond)
	got, err := DecodeWaitState(mustToken(t, s), b, testWaitStart.Add(time.Second))
	if err != nil || got.stateElapsed != time.Millisecond {
		t.Errorf("decoded elapsed = %v, %v; want 1ms", got.stateElapsed, err)
	}
	var zero WaitState
	if _, err := zero.Token(); !errors.Is(err, errWaitStateUnusable) {
		t.Errorf("zero state Token = %v, want errWaitStateUnusable", err)
	}
}

// signWaitPayload makes a token of payload whose check part passes.
func signWaitPayload(payload string) string {
	sum := sha256.Sum256([]byte(payload))
	return waitTokenEncoding.EncodeToString([]byte(payload)) + "." + waitTokenEncoding.EncodeToString(sum[:waitTokenCheckBytes])
}

// waitPayload decodes a token's payload into members, for a test to edit.
func waitPayload(t *testing.T, token string) map[string]any {
	t.Helper()
	part, _, _ := strings.Cut(token, ".")
	raw, err := waitTokenEncoding.DecodeString(part)
	if err != nil {
		t.Fatal(err)
	}
	var members map[string]any
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	return members
}

func editWaitToken(t *testing.T, token string, edit func(map[string]any)) string {
	t.Helper()
	members := waitPayload(t, token)
	edit(members)
	payload, err := json.Marshal(members)
	if err != nil {
		t.Fatal(err)
	}
	return signWaitPayload(string(payload))
}

func TestDecodeWaitStateRejects(t *testing.T) {
	t.Parallel()
	ci := testWaitBinding(t, WaitTargetCI, "")
	reviews := testWaitBinding(t, WaitTargetReviews, "")
	chosen := testWaitBinding(t, WaitTargetChosenReview, "")
	chosenPosted := testWaitBinding(t, WaitTargetChosenReview, "7")
	start := func(b WaitBinding) WaitState {
		var rows []ReviewProfile
		if b.Target() == WaitTargetReviews {
			rows = []ReviewProfile{ProfileSourcery}
		}
		return NewWaitState(b, testWaitStart, rows)
	}
	elapsed := func(b WaitBinding, d time.Duration) string {
		s := start(b)
		s.AddElapsed(d)
		return mustToken(t, s)
	}
	ciToken := elapsed(ci, time.Minute)
	reviewsToken := elapsed(reviews, time.Minute)
	chosenToken := elapsed(chosen, time.Minute)
	now := testWaitStart.Add(time.Hour)
	edit := func(token string, f func(map[string]any)) string { return editWaitToken(t, token, f) }
	set := func(token, key string, v any) string {
		return edit(token, func(m map[string]any) { m[key] = v })
	}
	setRow := func(token, row string, v any) string {
		return edit(token, func(m map[string]any) { m["reviewState"].(map[string]any)[row] = v })
	}
	payloadPart, checkPart, _ := strings.Cut(ciToken, ".")
	// lastBitFlipped sets the unused low bit of a base64url part's last
	// character, which Strict decoding rejects; it returns "" when the
	// part's length leaves no unused bits.
	lastBitFlipped := func(part string) string {
		if len(part)%4 == 0 {
			return ""
		}
		const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
		i := strings.IndexByte(alphabet, part[len(part)-1])
		return part[:len(part)-1] + string(alphabet[i|1])
	}
	// A complete ci payload with one member written twice, so only the
	// strict JSON duplicate rule can reject it.
	complete, err := json.Marshal(waitPayload(t, ciToken))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeWaitState(signWaitPayload(string(complete)), ci, now); err != nil {
		t.Fatalf("the payload without the duplicate: DecodeWaitState = %v", err)
	}
	duplicateMember := signWaitPayload(strings.Replace(string(complete), "{", `{"elapsed":0,`, 1))
	payloadSum := func(part string) [sha256.Size]byte {
		raw, err := waitTokenEncoding.DecodeString(part)
		if err != nil {
			t.Fatal(err)
		}
		return sha256.Sum256(raw)
	}
	shortSum := payloadSum(payloadPart)
	// A reviews wait whose --review names Sourcery only.
	sourceryOnly := NewWaitBinding(WaitTargetReviews, mustPR(t),
		NewWaitItemValues("", nil, []string{testReviewSourcery}, []string{"r"}, []string{testReviewSourcery}, []string{"sourcery=b"}), nil)
	oneChar := func(token string) string {
		b := []byte(token)
		if b[10] == 'A' {
			b[10] = 'B'
		} else {
			b[10] = 'A'
		}
		return string(b)
	}
	for _, tc := range []struct {
		name  string
		token string
		b     WaitBinding
		now   time.Time
		want  error
	}{
		{"length", ciToken + strings.Repeat("A", maxWaitTokenBytes+1-len(ciToken)), ci, now, errTokenLength},
		{"newline", payloadPart + "\n." + checkPart, ci, now, errTokenAlphabet},
		{"padding", payloadPart + "=." + checkPart, ci, now, errTokenAlphabet},
		{"standard_alphabet", strings.ReplaceAll(ciToken, "_", "/") + "/", ci, now, errTokenAlphabet},
		{"no_dot", payloadPart + checkPart, ci, now, errTokenParts},
		{"three_parts", ciToken + ".AAAA", ci, now, errTokenParts},
		{"empty_check", payloadPart + ".", ci, now, errTokenParts},
		{"empty_payload", "." + checkPart, ci, now, errTokenParts},
		{"payload_bad_length", payloadPart[:len(payloadPart)-(len(payloadPart)%4)] + "A." + checkPart, ci, now, errTokenEncoding},
		{"one_char_changed", oneChar(ciToken), ci, now, errTokenCheck},
		{"check_short", payloadPart + "." + waitTokenEncoding.EncodeToString(shortSum[:waitTokenCheckBytes-1]), ci, now, errTokenCheck},
		{"not_json", signWaitPayload("{"), ci, now, errTokenPayload},
		{"json_array", signWaitPayload("[]"), ci, now, errTokenPayload},
		{"duplicate_member", duplicateMember, ci, now, errTokenPayload},
		{"unknown_target", set(ciToken, "target", "all"), ci, now, errTokenPayload},
		{"extra_member", set(ciToken, "extra", 1), ci, now, errTokenPayload},
		{"missing_member", edit(ciToken, func(m map[string]any) { delete(m, "list") }), ci, now, errTokenPayload},
		{"other_target_member", set(ciToken, "mentions", nil), ci, now, errTokenPayload},
		{"negative_start", set(ciToken, "start", -1), ci, now, errTokenPayload},
		{"negative_elapsed", set(ciToken, "elapsed", -1), ci, now, errTokenPayload},
		{"fractional_elapsed", set(ciToken, "elapsed", 1.5), ci, now, errTokenPayload},
		{"elapsed_string", set(ciToken, "elapsed", "1"), ci, now, errTokenPayload},
		{"elapsed_out_of_duration", set(ciToken, "elapsed", json.Number("9223372036855")), ci, now, errTokenPayload},
		{"elapsed_out_of_int64", set(ciToken, "elapsed", json.Number("9223372036854775808")), ci, now, errTokenPayload},
		{"streak_out_of_duration", set(ciToken, "list", json.Number("9223372036855")), ci, now, errTokenPayload},
		{"negative_streak", set(ciToken, "list", -1), ci, now, errTokenPayload},
		{"streak_bool", set(ciToken, "list", true), ci, now, errTokenPayload},
		{"binding_upper_hex", edit(ciToken, func(m map[string]any) { m["binding"] = strings.ToUpper(m["binding"].(string)) }), ci, now, errTokenPayload},
		{"binding_short", edit(ciToken, func(m map[string]any) { m["binding"] = m["binding"].(string)[2:] }), ci, now, errTokenPayload},
		{"row_missing", edit(reviewsToken, func(m map[string]any) { delete(m["reviewState"].(map[string]any), "sourcery") }), reviews, now, errTokenPayload},
		{"row_unknown", setRow(reviewsToken, "codex", nil), reviews, now, errTokenPayload},
		{"row_negative", setRow(reviewsToken, "sourcery", -1), reviews, now, errTokenPayload},
		{"waiting_rows_not_array", set(reviewsToken, "waitingRows", "sourcery"), reviews, now, errTokenPayload},
		{"waiting_rows_unknown_profile", set(reviewsToken, "waitingRows", []string{"codex"}), reviews, now, errTokenPayload},
		{"posted_unknown", set(chosenToken, "posted", "seen"), chosen, now, errTokenPayload},
		{"future_start", mustToken(t, start(ci)), ci, testWaitStart.Add(-time.Millisecond), errTokenFuture},
		{"elapsed_over_wall_clock", elapsed(ci, time.Hour+time.Second+time.Millisecond), ci, now, errTokenElapsed},
		{"streak_over_elapsed", set(ciToken, "list", 60001), ci, now, errTokenStreak},
		{"row_streak_over_elapsed", setRow(reviewsToken, "coderabbit", 60001), reviews, now, errTokenStreak},
		{"waiting_rows_duplicate", set(reviewsToken, "waitingRows", []string{"sourcery", "sourcery"}), reviews, now, errTokenWaitingRows},
		{"waiting_rows_not_reviewed", set(elapsed(sourceryOnly, 0), "waitingRows", []string{"coderabbit"}), sourceryOnly, now, errTokenWaitingRows},
		{"posted_read_without_request", set(chosenToken, "posted", "read"), chosen, now, errTokenPosted},
		{"posted_replaced_without_request", set(chosenToken, "posted", "replaced"), chosen, now, errTokenPosted},
		{"target_differs", ciToken, reviews, now, errTokenTarget},
		{"posted_request_added", chosenToken, chosenPosted, now, errTokenBinding},
		{"posted_request_dropped", elapsed(chosenPosted, 0), chosen, now, errTokenBinding},
		{"unusable_binding", ciToken, WaitBinding{}, now, errWaitBindingUnusable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, err := DecodeWaitState(tc.token, tc.b, tc.now)
			if !errors.Is(err, tc.want) || !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("DecodeWaitState = %v, want %v", err, tc.want)
			}
			if s.usable() {
				t.Error("rejected token gave a usable state")
			}
		})
	}
	// Unused trailing bits are rejected in both parts. The payload is
	// padded until its encoding has unused bits.
	padded := ciToken
	for pad := ""; len(strings.SplitN(padded, ".", 2)[0])%4 == 0; pad += "x" {
		padded = set(ciToken, "pad", pad)
	}
	paddedPayload, paddedCheck, _ := strings.Cut(padded, ".")
	for _, tc := range []struct{ name, payload, check string }{
		{"payload_trailing_bits", lastBitFlipped(paddedPayload), paddedCheck},
		{"check_trailing_bits", paddedPayload, lastBitFlipped(paddedCheck)},
	} {
		if _, err := DecodeWaitState(tc.payload+"."+tc.check, ci, now); !errors.Is(err, errTokenEncoding) {
			t.Errorf("%s: DecodeWaitState = %v, want errTokenEncoding", tc.name, err)
		}
	}
	// A token at the length cap is not rejected for its length.
	atCap := ciToken + strings.Repeat("A", maxWaitTokenBytes-len(ciToken))
	if _, err := DecodeWaitState(atCap, ci, now); errors.Is(err, errTokenLength) || !errors.Is(err, ErrInvalidInput) {
		t.Errorf("%d-byte token: DecodeWaitState = %v, want a rule other than the length", len(atCap), err)
	}
	// A continuation whose values differ from the start's in any element of
	// the binding is rejected.
	pr2, err := ParsePRNumber("2")
	if err != nil {
		t.Fatal(err)
	}
	reviewsItems := func(observed, request []string) WaitItemValues {
		return NewWaitItemValues("", nil, observed, request,
			[]string{testReviewCodeRabbit, testReviewSourcery}, []string{"coderabbit=a", "sourcery=b"})
	}
	observed := []string{testReviewCodeRabbit, testReviewSourcery}
	for _, tc := range []struct {
		name string
		b    WaitBinding
	}{
		{"pr_number", NewWaitBinding(WaitTargetReviews, pr2, reviewsItems(observed, []string{"@coderabbitai review"}), nil)},
		{"value_changed", NewWaitBinding(WaitTargetReviews, mustPR(t), reviewsItems(observed, []string{"@coderabbitai full review"}), nil)},
		{"value_added", NewWaitBinding(WaitTargetReviews, mustPR(t), reviewsItems(observed, []string{"@coderabbitai review", "x"}), nil)},
		{"values_reordered", NewWaitBinding(WaitTargetReviews, mustPR(t), reviewsItems([]string{testReviewSourcery, testReviewCodeRabbit}, []string{"@coderabbitai review"}), nil)},
		// --review changes the rows the token's members name.
		{"review_dropped", sourceryOnly},
	} {
		if !tc.b.usable() {
			t.Fatalf("%s: binding unusable", tc.name)
		}
		if _, err := DecodeWaitState(reviewsToken, tc.b, now); !errors.Is(err, errTokenBinding) {
			t.Errorf("%s: DecodeWaitState = %v, want errTokenBinding", tc.name, err)
		}
	}
	headChanged := NewWaitBinding(WaitTargetCI, mustPR(t), NewWaitItemValues(strings.Repeat("b", 40), []string{"reviewer"}, nil, nil, nil, nil), nil)
	if _, err := DecodeWaitState(ciToken, headChanged, now); !errors.Is(err, errTokenBinding) {
		t.Errorf("head_changed: DecodeWaitState = %v, want errTokenBinding", err)
	}
}

// TestDecodeWaitStateClock checks the wall-clock rules at their bounds: a
// start equal to now, and cumulative elapsed time exactly the tolerance
// over the wall clock, are accepted.
func TestDecodeWaitStateClock(t *testing.T) {
	t.Parallel()
	b := testWaitBinding(t, WaitTargetCI, "")
	for _, tc := range []struct {
		name    string
		elapsed time.Duration
		now     time.Time
	}{
		{"start_is_now", 0, testWaitStart},
		{"start_is_now_with_tolerance", time.Second, testWaitStart},
		{"elapsed_equals_wall_clock", time.Hour, testWaitStart.Add(time.Hour)},
		{"elapsed_at_tolerance", time.Hour + time.Second, testWaitStart.Add(time.Hour)},
	} {
		s := NewWaitState(b, testWaitStart, nil)
		s.AddElapsed(tc.elapsed)
		if _, err := DecodeWaitState(mustToken(t, s), b, tc.now); err != nil {
			t.Errorf("%s: DecodeWaitState = %v", tc.name, err)
		}
	}
}

func TestWaitStateListDue(t *testing.T) {
	t.Parallel()
	s := NewWaitState(testWaitBinding(t, WaitTargetCI, ""), testWaitStart, nil)
	for i, step := range []struct {
		add  time.Duration
		want bool
	}{
		{0, true}, // the first round of the call
		{0, false},
		{waitListInterval - time.Millisecond, false},
		{time.Millisecond, true}, // exactly two minutes since list was read
		{waitListInterval - time.Nanosecond, false},
		{time.Hour, true},
		{time.Second, false},
	} {
		s.AddElapsed(step.add)
		if got := s.ListDue(); got != step.want {
			t.Errorf("round %d: ListDue = %v, want %v", i, got, step.want)
		}
	}
	// A continuation's first round reads list whatever its token carried.
	b := testWaitBinding(t, WaitTargetCI, "")
	decoded, err := DecodeWaitState(mustToken(t, s), b, testWaitStart.Add(2*time.Hour))
	if err != nil || !decoded.ListDue() {
		t.Errorf("continuation: ListDue = false, err = %v; want true", err)
	}
}

// TestWaitStateAddElapsed checks that in-call time is added to the
// cumulative elapsed time and to the running streaks only.
func TestWaitStateAddElapsed(t *testing.T) {
	t.Parallel()
	for _, target := range WaitTargets() {
		s := NewWaitState(testWaitBinding(t, target, ""), testWaitStart, nil)
		last := len(s.streaks()) - 1 // a row streak for a review wait
		*s.streaks()[last] = waitStreak{streakOn: true, streakLen: time.Second}
		s.AddElapsed(time.Minute)
		s.AddElapsed(-time.Hour) // a negative duration is ignored
		if s.stateElapsed != time.Minute {
			t.Errorf("target %d: elapsed = %v, want 1m", target, s.stateElapsed)
		}
		// AddElapsed may replace the row slice, so the streaks are read after it.
		streaks := s.streaks()
		if *streaks[last] != (waitStreak{streakOn: true, streakLen: time.Minute + time.Second}) {
			t.Errorf("target %d: running streak = %+v, want 1m1s", target, *streaks[last])
		}
		for _, w := range streaks[:last] {
			if *w != (waitStreak{}) {
				t.Errorf("target %d: a streak that is not running = %+v, want none", target, *w)
			}
		}
	}
}

// TestWaitStateAddElapsedCopy checks that AddElapsed on a value copy of a
// review wait's state leaves the original's row streaks as they were, so the
// original's token still decodes.
func TestWaitStateAddElapsedCopy(t *testing.T) {
	t.Parallel()
	orig, b := fullWaitState(t, WaitTargetReviews)
	want := slices.Clone(orig.stateRows)
	cp := orig
	cp.AddElapsed(time.Second)
	if !slices.Equal(orig.stateRows, want) {
		t.Errorf("original row streaks = %+v, want %+v", orig.stateRows, want)
	}
	now := testWaitStart.Add(orig.stateElapsed)
	if _, err := DecodeWaitState(mustToken(t, orig), b, now); err != nil {
		t.Errorf("DecodeWaitState of the original's token = %v, want nil", err)
	}
}

// The builders of the judgment tests. judgeHead is the PR head the rounds
// agree on.
var (
	judgeHead      = strings.Repeat("a", 40)
	headAgreed     = HeadMatch{Base: judgeHead, Result: HeadMatchAgreed}
	decideAgain    = WaitDecision{Next: WaitNextAfterDelay}
	decideAtOnce   = WaitDecision{Next: WaitNextAtOnce}
	listGHFailure  = &ghCallError{err: ErrResponseRejected}
	judgePostedID  = int64(42)
	judgeOtherID   = int64(7)
	judgeBotURL    = testCommentURL(1)
	judgeOtherURL  = testCommentURL(2)
	judgeBothRows  = []ReviewProfile{ProfileCodeRabbit, ProfileSourcery}
	judgeNoMention = mentionsOK()
)

func decideReturn(r WaitReturn) WaitDecision {
	return WaitDecision{Next: WaitNextReturn, Return: r}
}

func decideLimit(l WaitLimit, item WaitLimitItem, row ReviewProfile) WaitDecision {
	return WaitDecision{Next: WaitNextReturn, Return: WaitReturnWaitLimit, Limit: l, LimitItem: item, LimitRow: row}
}

func judgeState(t *testing.T, target WaitTarget, posted bool, waiting ...ReviewProfile) *WaitState {
	t.Helper()
	id := ""
	if posted {
		id = strconv.FormatInt(judgePostedID, 10)
	}
	s := NewWaitState(testWaitBinding(t, target, id), testWaitStart, waiting)
	return &s
}

func ciRound(state ghci.State, reason ghci.UnreadableReason, suites int) WaitRound {
	return WaitRound{
		CIChecks:  &CIChecksResult{Protocol: Protocol, State: state, Reason: reason, Head: judgeHead, Suites: suites, Failing: []ghci.FailingCheck{}},
		HeadMatch: headAgreed,
	}
}

var (
	ciPending   = func() WaitRound { return ciRound(ghci.StatePending, ghci.UnreadableNone, 1) }
	ciNoSuites  = func() WaitRound { return ciRound(ghci.StatePending, ghci.UnreadableNone, 0) }
	ciPassed    = func() WaitRound { return ciRound(ghci.StatePassed, ghci.UnreadableNone, 1) }
	ciCallFails = func() WaitRound { return ciRound(ghci.StateUnreadable, ghci.UnreadableCall, 0) }
)

// withList sets the list read of a ci round: thread IDs, or an error.
func withList(r WaitRound, err error, threads ...int) WaitRound {
	if err != nil {
		r.ListErr = err
		return r
	}
	list := &ThreadList{Protocol: Protocol, Threads: []ListedThread{}}
	for _, n := range threads {
		list.Threads = append(list.Threads, ListedThread{ThreadID: testThreadID(n)})
	}
	r.List = list
	return r
}

func withHead(r WaitRound, result HeadMatchResult, reason HeadMatchReason) WaitRound {
	r.HeadMatch = HeadMatch{Result: result, Reason: reason}
	if result == HeadMatchDiffered {
		r.HeadMatch.Base = judgeHead
	}
	return r
}

func mentionsOK(found ...MentionFinding) *MentionScanResult {
	return &MentionScanResult{Protocol: Protocol, State: MentionScanOK, Mentions: append([]MentionFinding{}, found...)}
}

func mentionsFail(reason UnreadableReason) *MentionScanResult {
	m := mentionsUnreadable(reason, MentionStageIssueComments)
	return &m
}

func judgeMention(url string, byUser, byBot bool) MentionFinding {
	return MentionFinding{Source: MentionSourceIssueComment, URL: url, ByUser: byUser, ByBot: byBot}
}

// row is a review state of p; requestID 0 is no request.
func judgeRow(p ReviewProfile, state RequestState, reason UnreadableReason, requestID int64) PRReviewState {
	st := newReviewState(p, state)
	st.Reason = reason
	if state != RequestUnreadable {
		st.Head = judgeHead
	}
	if requestID != 0 {
		st.Request = &ReviewRequest{ID: requestID}
	}
	return st
}

func reviewRound(m *MentionScanResult, rows ...PRReviewState) WaitRound {
	return WaitRound{Mentions: m, ReviewStates: rows, HeadMatch: headAgreed}
}

// bothRows is a reviews round: coderabbit then sourcery, no mention.
func bothRows(cr, sr RequestState) WaitRound {
	return reviewRound(judgeNoMention, judgeRow(ProfileCodeRabbit, cr, UnreadableNone, 1), judgeRow(ProfileSourcery, sr, UnreadableNone, 2))
}

func unreadableRow(p ReviewProfile, reason UnreadableReason) PRReviewState {
	return judgeRow(p, RequestUnreadable, reason, 0)
}

// chosenRound is a chosen-review round of the sourcery row.
func chosenRound(m *MentionScanResult, state RequestState, requestID int64) WaitRound {
	return reviewRound(m, judgeRow(ProfileSourcery, state, UnreadableNone, requestID))
}

// judgeCase is one round judged on a fresh state of target. prep, when set,
// changes the state first.
type judgeCase struct {
	name    string
	target  WaitTarget
	posted  bool
	waiting []ReviewProfile
	lists   WaitLists
	prep    func(*WaitState)
	round   WaitRound
	want    WaitDecision
}

func (tc judgeCase) run(t *testing.T) WaitDecision {
	t.Helper()
	s := judgeState(t, tc.target, tc.posted, tc.waiting...)
	if tc.prep != nil {
		tc.prep(s)
	}
	return JudgeWaitRound(s, tc.round, tc.lists)
}

func knownThreads(t *testing.T, ns ...int) WaitLists {
	t.Helper()
	ids := make([]string, len(ns))
	for i, n := range ns {
		ids[i] = testThreadID(n)
	}
	k, err := ParseKnownThreads(strings.Join(ids, ","))
	if err != nil {
		t.Fatal(err)
	}
	return WaitLists{KnownThreads: k}
}

func approvedURLs(t *testing.T, urls ...string) WaitLists {
	t.Helper()
	a, err := ParseApprovedURLs(strings.Join(urls, ","))
	if err != nil {
		t.Fatal(err)
	}
	return WaitLists{ApprovedURLs: a}
}

// startStreak runs w as a streak of length d.
func startStreak(d time.Duration) waitStreak { return waitStreak{streakOn: true, streakLen: d} }

// TestJudgeWaitRoundReturns checks each reason on an input where only it
// holds, and that the reasons the rows return for a target are exactly its
// Returns but call-limit.
func TestJudgeWaitRoundReturns(t *testing.T) {
	t.Parallel()
	ci, rv, ch := WaitTargetCI, WaitTargetReviews, WaitTargetChosenReview
	stop := decideReturn(WaitReturnStopResult)
	cases := []judgeCase{
		{name: "ci_passed", target: ci, round: ciPassed(), want: decideReturn(WaitReturnFinished)},
		{name: "ci_failed", target: ci, round: ciRound(ghci.StateFailed, ghci.UnreadableNone, 1), want: decideReturn(WaitReturnFinished)},
		{name: "ci_pending", target: ci, round: ciPending(), want: decideAgain},
		{name: "ci_new_thread", target: ci, lists: knownThreads(t, 0), round: withList(ciPending(), nil, 0, 1), want: decideReturn(WaitReturnNewThread)},
		{name: "ci_new_thread_none_known", target: ci, round: withList(ciPending(), nil, 0), want: decideReturn(WaitReturnNewThread)},
		{name: "ci_known_threads", target: ci, lists: knownThreads(t, 0, 1), round: withList(ciPending(), nil, 1), want: decideAgain},
		{name: "ci_head_changed", target: ci, round: ciRound(ghci.StateUnreadable, ghci.UnreadableHeadChanged, 0), want: decideReturn(WaitReturnHeadChanged)},
		{name: "ci_head_match_head_changed", target: ci, round: withHead(ciPending(), HeadMatchDiffered, HeadMatchReasonCIHeadChanged), want: decideReturn(WaitReturnHeadChanged)},
		{name: "ci_rejected", target: ci, round: ciRound(ghci.StateUnreadable, ghci.UnreadableRejected, 0), want: stop},
		{name: "ci_limit", target: ci, round: ciRound(ghci.StateUnreadable, ghci.UnreadableLimit, 0), want: stop},
		{name: "ci_call_failed", target: ci, round: ciCallFails(), want: decideAgain},
		{name: "ci_list_stop", target: ci, round: withList(ciPending(), ErrResponseRejected), want: stop},
		{name: "ci_list_gh_failure", target: ci, round: withList(ciPending(), listGHFailure), want: decideAgain},
		{name: "ci_state_not_in_table", target: ci, round: ciRound(ghci.StateFailed+1, ghci.UnreadableNone, 1), want: stop},
		{name: "ci_reason_not_in_table", target: ci, round: ciRound(ghci.StateUnreadable, ghci.UnreadableNone, 0), want: stop},
		{name: "ci_review_state_head", target: ci, round: withHead(ciPassed(), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: stop},
		{name: "ci_base_call_failed", target: ci, round: withHead(ciPassed(), HeadMatchUndecided, HeadMatchReasonBaseCallFailed), want: stop},
		{name: "ci_round_with_mentions", target: ci, round: func() WaitRound { r := ciPending(); r.Mentions = judgeNoMention; return r }(), want: stop},
		{name: "ci_round_with_review_states", target: ci, round: func() WaitRound {
			r := ciPending()
			r.ReviewStates = bothRows(RequestWaiting, RequestWaiting).ReviewStates
			return r
		}(), want: stop},
		{name: "ci_round_with_list_and_error", target: ci, round: func() WaitRound { r := withList(ciPending(), nil, 0); r.ListErr = listGHFailure; return r }(), want: stop},
		{name: "ci_round_without_ci_checks", target: ci, round: WaitRound{HeadMatch: headAgreed}, want: stop},
		{
			name: "ci_wait_limit", target: ci, round: ciNoSuites(),
			prep: func(s *WaitState) { s.stateNoSuites = startStreak(waitNoSuitesLimit) },
			want: decideLimit(WaitLimitNoSuites, WaitLimitItemNone, ProfileUnknown),
		},

		{name: "reviews_finished", target: rv, waiting: judgeBothRows, round: bothRows(RequestCompleted, RequestCompleted), want: decideReturn(WaitReturnFinished)},
		{name: "reviews_one_waiting", target: rv, waiting: judgeBothRows, round: bothRows(RequestCompleted, RequestWaiting), want: decideAgain},
		{
			name: "reviews_mention_of_no_one_approved", target: rv, lists: approvedURLs(t, judgeBotURL),
			round: reviewRound(mentionsOK(judgeMention(judgeBotURL, false, false)), judgeRow(ProfileCodeRabbit, RequestCompleted, 0, 1), judgeRow(ProfileSourcery, RequestCompleted, 0, 2)),
			want:  decideReturn(WaitReturnMention),
		},
		{
			name: "reviews_bot_mention_not_approved", target: rv, lists: approvedURLs(t, judgeOtherURL),
			round: reviewRound(mentionsOK(judgeMention(judgeBotURL, false, true)), judgeRow(ProfileCodeRabbit, RequestCompleted, 0, 1), judgeRow(ProfileSourcery, RequestCompleted, 0, 2)),
			want:  decideReturn(WaitReturnMention),
		},
		{
			name: "reviews_bot_mention_approved", target: rv, lists: approvedURLs(t, judgeBotURL),
			round: reviewRound(mentionsOK(judgeMention(judgeBotURL, false, true)), judgeRow(ProfileCodeRabbit, RequestCompleted, 0, 1), judgeRow(ProfileSourcery, RequestCompleted, 0, 2)),
			want:  decideReturn(WaitReturnFinished),
		},
		{
			name:   "reviews_user_mention",
			round:  reviewRound(mentionsOK(judgeMention(judgeBotURL, true, false)), judgeRow(ProfileCodeRabbit, RequestCompleted, 0, 1), judgeRow(ProfileSourcery, RequestCompleted, 0, 2)),
			target: rv, want: decideReturn(WaitReturnFinished),
		},
		{name: "reviews_mentions_rejected", target: rv, round: reviewRound(mentionsFail(UnreadableRejected), judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), want: stop},
		{name: "reviews_mentions_limit", target: rv, round: reviewRound(mentionsFail(UnreadableLimit), judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), want: stop},
		{name: "reviews_mentions_call_failed", target: rv, round: reviewRound(mentionsFail(UnreadableCall), judgeRow(ProfileCodeRabbit, RequestCompleted, 0, 1), judgeRow(ProfileSourcery, RequestCompleted, 0, 2)), want: decideAgain},
		{name: "reviews_mentions_state_not_in_table", target: rv, round: reviewRound(&MentionScanResult{State: MentionScanOK + 1}, judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), want: stop},
		{name: "reviews_indeterminate", target: rv, round: bothRows(RequestIndeterminate, RequestWaiting), want: stop},
		{name: "reviews_row_rejected", target: rv, round: reviewRound(judgeNoMention, unreadableRow(ProfileCodeRabbit, UnreadableRejected), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), want: stop},
		{name: "reviews_waiting_row_limit", target: rv, waiting: judgeBothRows, round: reviewRound(judgeNoMention, unreadableRow(ProfileCodeRabbit, UnreadableLimit), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), want: stop},
		{name: "reviews_waiting_row_rate_limited", target: rv, waiting: judgeBothRows, round: bothRows(RequestRateLimited, RequestWaiting), want: stop},
		{name: "reviews_waiting_row_skipped", target: rv, waiting: judgeBothRows, round: bothRows(RequestSkipped, RequestWaiting), want: stop},
		{name: "reviews_waiting_row_unrecognized", target: rv, waiting: judgeBothRows, round: bothRows(RequestUnrecognized, RequestWaiting), want: stop},
		{name: "reviews_waiting_row_timed_out", target: rv, waiting: judgeBothRows, round: bothRows(RequestTimedOut, RequestWaiting), want: stop},
		{name: "reviews_row_call_failed", target: rv, round: reviewRound(judgeNoMention, unreadableRow(ProfileCodeRabbit, UnreadableCall), judgeRow(ProfileSourcery, RequestCompleted, 0, 2)), want: decideAgain},
		{name: "reviews_row_state_not_in_table", target: rv, round: bothRows(RequestTimedOut+1, RequestWaiting), want: stop},
		{name: "reviews_row_reason_not_in_table", target: rv, round: reviewRound(judgeNoMention, unreadableRow(ProfileCodeRabbit, UnreadableNone), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), want: stop},
		{name: "reviews_base_rejected", target: rv, round: withHead(bothRows(RequestWaiting, RequestWaiting), HeadMatchUndecided, HeadMatchReasonBaseRejected), want: stop},
		{name: "reviews_no_item_head", target: rv, round: withHead(bothRows(RequestWaiting, RequestWaiting), HeadMatchUndecided, HeadMatchReasonNoItemHead), want: stop},
		{name: "reviews_base_call_failed", target: rv, round: withHead(bothRows(RequestCompleted, RequestCompleted), HeadMatchUndecided, HeadMatchReasonBaseCallFailed), want: decideAgain},
		{name: "reviews_review_state_head", target: rv, round: withHead(bothRows(RequestCompleted, RequestCompleted), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: decideAtOnce},
		{name: "reviews_ci_head_changed", target: rv, round: withHead(bothRows(RequestCompleted, RequestCompleted), HeadMatchDiffered, HeadMatchReasonCIHeadChanged), want: stop},
		{name: "reviews_head_match_not_in_table", target: rv, round: withHead(bothRows(RequestWaiting, RequestWaiting), HeadMatchUndecided, HeadMatchReasonNone), want: stop},
		{name: "reviews_row_missing", target: rv, round: reviewRound(judgeNoMention, judgeRow(ProfileCodeRabbit, RequestCompleted, 0, 1)), want: stop},
		{name: "reviews_row_twice", target: rv, round: reviewRound(judgeNoMention, judgeRow(ProfileCodeRabbit, RequestCompleted, 0, 1), judgeRow(ProfileCodeRabbit, RequestCompleted, 0, 1)), want: stop},
		{name: "reviews_round_with_list", target: rv, round: withList(bothRows(RequestWaiting, RequestWaiting), listGHFailure), want: stop},
		{name: "reviews_round_with_ci_checks", target: rv, round: func() WaitRound {
			r := bothRows(RequestWaiting, RequestWaiting)
			r.CIChecks = ciPending().CIChecks
			return r
		}(), want: stop},
		{
			name: "reviews_wait_limit", target: rv, round: reviewRound(mentionsFail(UnreadableCall), judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)),
			prep: func(s *WaitState) { s.stateMentions = startStreak(waitCallFailedLimit) },
			want: decideLimit(WaitLimitCallFailed, WaitLimitItemMentions, ProfileUnknown),
		},

		{name: "chosen_completed", target: ch, round: chosenRound(judgeNoMention, RequestCompleted, 1), want: decideReturn(WaitReturnFinished)},
		{name: "chosen_rate_limited", target: ch, round: chosenRound(judgeNoMention, RequestRateLimited, 1), want: decideReturn(WaitReturnFinished)},
		{name: "chosen_waiting", target: ch, round: chosenRound(judgeNoMention, RequestWaiting, 1), want: decideAgain},
		{name: "chosen_limit", target: ch, round: reviewRound(judgeNoMention, unreadableRow(ProfileSourcery, UnreadableLimit)), want: stop},
		{name: "chosen_mention", target: ch, round: chosenRound(mentionsOK(judgeMention(judgeBotURL, false, true)), RequestWaiting, 1), want: decideReturn(WaitReturnMention)},
		{name: "chosen_posted_finished", target: ch, posted: true, round: chosenRound(judgeNoMention, RequestCompleted, judgePostedID), want: decideReturn(WaitReturnFinished)},
		{name: "chosen_posted_waiting", target: ch, posted: true, round: chosenRound(judgeNoMention, RequestWaiting, judgePostedID), want: decideAgain},
		{
			name: "chosen_request_replaced", target: ch, posted: true, round: chosenRound(judgeNoMention, RequestCompleted, judgeOtherID),
			prep: func(s *WaitState) { s.statePosted = waitPostedRead },
			want: decideReturn(WaitReturnRequestReplaced),
		},
		{
			name: "chosen_wait_limit", target: ch, posted: true, round: chosenRound(judgeNoMention, RequestNone, 0),
			prep: func(s *WaitState) { s.AddElapsed(waitRequestAbsentLimit) },
			want: decideLimit(WaitLimitRequestAbsent, WaitLimitItemNone, ProfileUnknown),
		},
	}
	returned := map[WaitTarget]map[WaitReturn]struct{}{}
	for _, tc := range cases {
		got := tc.run(t)
		if got != tc.want {
			t.Errorf("%s: decision = %+v, want %+v", tc.name, got, tc.want)
		}
		if got.Next != WaitNextReturn {
			continue
		}
		if !slices.Contains(tc.target.Returns(), got.Return) {
			t.Errorf("%s: returned %v, not among the target's Returns", tc.name, got.Return)
		}
		if returned[tc.target] == nil {
			returned[tc.target] = map[WaitReturn]struct{}{}
		}
		returned[tc.target][got.Return] = struct{}{}
	}
	for _, target := range WaitTargets() {
		for _, r := range target.Returns() {
			if _, ok := returned[target][r]; !ok && r != WaitReturnCallLimit {
				t.Errorf("target %d: no row returns %v", target, r)
			}
		}
	}

	// A state that is not usable stops whatever the round holds.
	// The round has the shape a binding with no target and no --review
	// would take, so only the usable check can stop it.
	zero := WaitState{}
	empty := reviewRound(judgeNoMention)
	if !zero.roundShapeValid(empty) {
		t.Fatal("the zero state's shape check rejects the round")
	}
	for name, s := range map[string]*WaitState{"nil": nil, "zero": &zero} {
		if got := JudgeWaitRound(s, empty, WaitLists{}); got != stop {
			t.Errorf("%s state: decision = %+v, want stop-result", name, got)
		}
	}
	if WaitTarget(0).Returns() != nil || WaitTarget(0).Limits() != nil {
		t.Error("the zero target has returns or limits")
	}
}

// TestJudgeWaitRoundOrder checks the order of the rules when one round
// meets more than one.
func TestJudgeWaitRoundOrder(t *testing.T) {
	t.Parallel()
	ci, rv := WaitTargetCI, WaitTargetReviews
	stop := decideReturn(WaitReturnStopResult)
	unapproved := mentionsOK(judgeMention(judgeBotURL, false, true))
	for _, tc := range []judgeCase{
		// Rule 1 before rule 2: a mention, or a mentions retry, keeps the
		// review states' stops from applying.
		{name: "mention_before_row_stop", target: rv, round: reviewRound(unapproved, judgeRow(ProfileCodeRabbit, RequestIndeterminate, 0, 1), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), want: decideReturn(WaitReturnMention)},
		{name: "mentions_retry_before_row_stop", target: rv, round: reviewRound(mentionsFail(UnreadableCall), judgeRow(ProfileCodeRabbit, RequestIndeterminate, 0, 1), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), want: decideAgain},
		// Rule 1 before rule 5.
		{name: "mentions_stop_before_finished", target: rv, round: reviewRound(mentionsFail(UnreadableLimit), judgeRow(ProfileCodeRabbit, RequestCompleted, 0, 1), judgeRow(ProfileSourcery, RequestCompleted, 0, 2)), want: stop},
		// Rule 1 before rule 4.
		{name: "mention_before_head_stop", target: rv, round: withHead(reviewRound(unapproved, judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), HeadMatchUndecided, HeadMatchReasonNoItemHead), want: decideReturn(WaitReturnMention)},
		// Rule 2: a stop before another row's retry, and a retry before rule 4.
		{name: "row_stop_before_row_retry", target: rv, round: reviewRound(judgeNoMention, unreadableRow(ProfileCodeRabbit, UnreadableCall), judgeRow(ProfileSourcery, RequestIndeterminate, 0, 2)), want: stop},
		{name: "row_retry_before_head_stop", target: rv, round: withHead(reviewRound(judgeNoMention, unreadableRow(ProfileCodeRabbit, UnreadableCall), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), HeadMatchUndecided, HeadMatchReasonNoItemHead), want: decideAgain},
		// Rule 4 before rule 5.
		{name: "head_stop_before_finished", target: rv, round: withHead(bothRows(RequestCompleted, RequestCompleted), HeadMatchUndecided, HeadMatchReasonBaseRejected), want: stop},
		{name: "head_at_once_before_finished", target: rv, round: withHead(bothRows(RequestCompleted, RequestCompleted), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: decideAtOnce},
		// A row that was not waiting at the start does not stop on limit or
		// on an ending other than completed.
		{name: "not_waiting_row_limit", target: rv, waiting: []ReviewProfile{ProfileSourcery}, round: reviewRound(judgeNoMention, unreadableRow(ProfileCodeRabbit, UnreadableLimit), judgeRow(ProfileSourcery, RequestWaiting, 0, 2)), want: decideAgain},
		{name: "not_waiting_row_rate_limited", target: rv, waiting: []ReviewProfile{ProfileSourcery}, round: bothRows(RequestRateLimited, RequestWaiting), want: decideAgain},

		// Rule 3: a return of one of ci-checks and list comes before a retry
		// of the other, and of two returns stop-result, head-changed, and
		// new-thread come first in that order.
		{name: "ci_return_before_list_retry", target: ci, round: withList(ciRound(ghci.StateUnreadable, ghci.UnreadableHeadChanged, 0), listGHFailure), want: decideReturn(WaitReturnHeadChanged)},
		{name: "list_return_before_ci_retry", target: ci, round: withList(ciCallFails(), nil, 0), want: decideReturn(WaitReturnNewThread)},
		{name: "list_stop_before_ci_retry", target: ci, round: withList(ciCallFails(), ErrResponseRejected), want: stop},
		{name: "ci_stop_before_new_thread", target: ci, round: withList(ciRound(ghci.StateUnreadable, ghci.UnreadableRejected, 0), nil, 0), want: stop},
		{name: "list_stop_before_head_changed", target: ci, round: withList(ciRound(ghci.StateUnreadable, ghci.UnreadableHeadChanged, 0), ErrResponseRejected), want: stop},
		{name: "head_changed_before_new_thread", target: ci, round: withList(ciRound(ghci.StateUnreadable, ghci.UnreadableHeadChanged, 0), nil, 0), want: decideReturn(WaitReturnHeadChanged)},
		// Rule 4 only after rule 3 says nothing, and before rule 5.
		{name: "ci_retry_before_head_stop", target: ci, round: withHead(ciCallFails(), HeadMatchUndecided, HeadMatchReasonNoItemHead), want: decideAgain},
		{name: "ci_head_stop_before_finished", target: ci, round: withHead(ciPassed(), HeadMatchUndecided, HeadMatchReasonNoItemHead), want: stop},
		// A finished CI waits while the list read is retried.
		{name: "ci_finished_list_retry", target: ci, round: withList(ciPassed(), listGHFailure), want: decideAgain},
		{name: "ci_new_thread_before_finished", target: ci, round: withList(ciPassed(), nil, 0), want: decideReturn(WaitReturnNewThread)},
	} {
		if got := tc.run(t); got != tc.want {
			t.Errorf("%s: decision = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// judgeStep is one round of a sequence: the in-call time added before it,
// the round, the decision, and, for a chosen-review wait given
// --posted-request, the posted request's state after it.
type judgeStep struct {
	add    time.Duration
	round  WaitRound
	lists  WaitLists
	want   WaitDecision
	posted waitPosted
}

func runSteps(t *testing.T, name string, s *WaitState, steps []judgeStep) {
	t.Helper()
	for i, step := range steps {
		s.AddElapsed(step.add)
		if got := JudgeWaitRound(s, step.round, step.lists); got != step.want {
			t.Errorf("%s: round %d: decision = %+v, want %+v", name, i, got, step.want)
		}
		if s.stateBinding.posted() && s.statePosted != step.posted {
			t.Errorf("%s: round %d: posted state = %s, want %s", name, i, waitPostedNames[s.statePosted], waitPostedNames[step.posted])
		}
	}
}

// TestJudgeWaitRoundPostedRequest checks a chosen-review wait given
// --posted-request: the end rule of a wait without it does not apply, a
// replacement read earlier comes before the end and before a new mention,
// and the posted request's state changes only in the rounds that may change
// it.
func TestJudgeWaitRoundPostedRequest(t *testing.T) {
	t.Parallel()
	mentioned := mentionsOK(judgeMention(judgeBotURL, false, true))
	read, unread, replaced := waitPostedRead, waitPostedUnread, waitPostedReplaced
	for _, tc := range []struct {
		name  string
		steps []judgeStep
	}{
		{"before_the_request_appears", []judgeStep{
			{round: chosenRound(judgeNoMention, RequestNone, 0), want: decideAgain, posted: unread},
			{round: chosenRound(judgeNoMention, RequestCompleted, judgeOtherID), want: decideAgain, posted: unread},
			{round: chosenRound(judgeNoMention, RequestWaiting, judgePostedID), want: decideAgain, posted: read},
			{round: chosenRound(judgeNoMention, RequestCompleted, judgePostedID), want: decideReturn(WaitReturnFinished), posted: read},
		}},
		{"replaced", []judgeStep{
			{round: chosenRound(judgeNoMention, RequestWaiting, judgePostedID), want: decideAgain, posted: read},
			{round: chosenRound(judgeNoMention, RequestNone, 0), want: decideReturn(WaitReturnRequestReplaced), posted: replaced},
		}},
		{"replaced_in_a_mention_round", []judgeStep{
			{round: chosenRound(judgeNoMention, RequestWaiting, judgePostedID), want: decideAgain, posted: read},
			{round: chosenRound(mentioned, RequestCompleted, judgeOtherID), want: decideReturn(WaitReturnMention), posted: replaced},
		}},
		// None of these rounds may read the posted request, whatever request
		// it holds, so the round after them ends the wait.
		{"rounds_that_do_not_update", []judgeStep{
			{round: chosenRound(judgeNoMention, RequestWaiting, judgePostedID), want: decideAgain, posted: read},
			{round: reviewRound(judgeNoMention, unreadableRow(ProfileSourcery, UnreadableCall)), want: decideAgain, posted: read},
			{round: reviewRound(judgeNoMention, unreadableRow(ProfileSourcery, UnreadableRejected)), want: decideReturn(WaitReturnStopResult), posted: read},
			{round: reviewRound(judgeNoMention, unreadableRow(ProfileSourcery, UnreadableLimit)), want: decideReturn(WaitReturnStopResult), posted: read},
			{round: chosenRound(mentionsFail(UnreadableCall), RequestNone, 0), want: decideAgain, posted: read},
			{round: withHead(chosenRound(judgeNoMention, RequestWaiting, judgeOtherID), HeadMatchUndecided, HeadMatchReasonBaseCallFailed), want: decideAgain, posted: read},
			{round: withHead(chosenRound(judgeNoMention, RequestWaiting, judgeOtherID), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: decideAtOnce, posted: read},
			{round: chosenRound(judgeNoMention, RequestCompleted, judgePostedID), want: decideReturn(WaitReturnFinished), posted: read},
		}},
	} {
		runSteps(t, tc.name, judgeState(t, WaitTargetChosenReview, true), tc.steps)
	}

	// A replacement read in a round that returned mention is carried by the
	// token: the continuation's first round returns request-replaced even
	// when the request is the posted one again, its row has completed, and a
	// new mention appears.
	s := judgeState(t, WaitTargetChosenReview, true)
	runSteps(t, "carried", s, []judgeStep{
		{round: chosenRound(judgeNoMention, RequestWaiting, judgePostedID), want: decideAgain, posted: read},
		{round: chosenRound(mentioned, RequestNone, 0), want: decideReturn(WaitReturnMention), posted: replaced},
	})
	cont, err := DecodeWaitState(mustToken(t, *s), s.stateBinding, testWaitStart)
	if err != nil {
		t.Fatal(err)
	}
	other := mentionsOK(judgeMention(judgeOtherURL, false, true))
	if got := JudgeWaitRound(&cont, chosenRound(other, RequestCompleted, judgePostedID), approvedURLs(t, judgeBotURL)); got != decideReturn(WaitReturnRequestReplaced) {
		t.Errorf("continuation: decision = %+v, want request-replaced", got)
	}
}

// TestJudgeWaitRoundLimits checks each whole-wait limit just before and at
// its bound, the streaks that count toward it, its order, and that a limit
// is a reason only for a round that meets no return rule.
func TestJudgeWaitRoundLimits(t *testing.T) {
	t.Parallel()
	const ms = time.Millisecond
	// The design values of 02_architecture.md §3.6, not the implementation constants, so a changed constant fails the test.
	const (
		designCIOverall     = 60 * time.Minute
		designCallFailed    = 15 * time.Minute
		designRequestAbsent = 2 * time.Minute
	)
	ci, rv, ch := WaitTargetCI, WaitTargetReviews, WaitTargetChosenReview
	ciOverall := decideLimit(WaitLimitCIOverall, WaitLimitItemNone, ProfileUnknown)
	noSuites := decideLimit(WaitLimitNoSuites, WaitLimitItemNone, ProfileUnknown)
	absent := decideLimit(WaitLimitRequestAbsent, WaitLimitItemNone, ProfileUnknown)
	callFailed := func(item WaitLimitItem, p ReviewProfile) WaitDecision {
		return decideLimit(WaitLimitCallFailed, item, p)
	}
	waitingBoth := reviewRound(judgeNoMention, judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), judgeRow(ProfileSourcery, RequestWaiting, 0, 2))
	sourceryFails := reviewRound(judgeNoMention, judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), unreadableRow(ProfileSourcery, UnreadableCall))
	baseFails := withHead(waitingBoth, HeadMatchUndecided, HeadMatchReasonBaseCallFailed)
	reached := map[WaitTarget]map[WaitLimit]struct{}{}
	for _, tc := range []struct {
		name   string
		target WaitTarget
		posted bool
		steps  []judgeStep
	}{
		{"ci_overall", ci, false, []judgeStep{
			{add: designCIOverall - ms, round: ciPending(), want: decideAgain},
			{add: ms, round: ciCallFails(), want: decideAgain}, // the last read is not a pending one with suites
			{round: ciNoSuites(), want: decideAgain},
			{round: ciPending(), want: ciOverall},
		}},
		{"no_suites", ci, false, []judgeStep{
			{round: ciNoSuites(), want: decideAgain},
			{add: 3 * time.Minute, round: ciCallFails(), want: decideAgain}, // a retry keeps the streak
			{add: 2*time.Minute - ms, round: ciNoSuites(), want: decideAgain},
			{add: ms, round: ciNoSuites(), want: noSuites},
		}},
		{"no_suites_ends_on_suites", ci, false, []judgeStep{
			{round: ciNoSuites(), want: decideAgain},
			{add: 4 * time.Minute, round: ciPending(), want: decideAgain},
			{add: 4 * time.Minute, round: ciNoSuites(), want: decideAgain},
		}},
		// The list streak runs through the rounds that do not read list, and
		// each item counts its own streak.
		{"list_call_failed", ci, false, []judgeStep{
			{round: withList(ciCallFails(), listGHFailure), want: decideAgain},
			{add: 10 * time.Minute, round: ciPending(), want: decideAgain},
			{add: 5*time.Minute - ms, round: ciPending(), want: decideAgain},
			{add: ms, round: ciPending(), want: callFailed(WaitLimitItemList, ProfileUnknown)},
		}},
		{"ci_checks_call_failed", ci, false, []judgeStep{
			{round: withList(ciCallFails(), nil), want: decideAgain},
			{add: designCallFailed - ms, round: withList(ciCallFails(), nil), want: decideAgain},
			{add: ms, round: ciCallFails(), want: callFailed(WaitLimitItemCIChecks, ProfileUnknown)},
		}},
		{"ci_streak_ends_on_a_read", ci, false, []judgeStep{
			{round: ciCallFails(), want: decideAgain},
			{add: 10 * time.Minute, round: ciPending(), want: decideAgain},
			{add: time.Minute, round: ciCallFails(), want: decideAgain},
			{add: 10 * time.Minute, round: ciCallFails(), want: decideAgain},
		}},
		{"mentions_call_failed", rv, false, []judgeStep{
			{round: reviewRound(mentionsFail(UnreadableCall), waitingBoth.ReviewStates...), want: decideAgain},
			{add: designCallFailed - ms, round: reviewRound(mentionsFail(UnreadableCall), waitingBoth.ReviewStates...), want: decideAgain},
			{add: ms, round: reviewRound(mentionsFail(UnreadableCall), waitingBoth.ReviewStates...), want: callFailed(WaitLimitItemMentions, ProfileUnknown)},
		}},
		// A row's streak is counted even in the rounds a mention retry
		// decides, and the limit names its row.
		{"row_call_failed", rv, false, []judgeStep{
			{round: sourceryFails, want: decideAgain},
			{add: 10 * time.Minute, round: reviewRound(mentionsFail(UnreadableCall), sourceryFails.ReviewStates...), want: decideAgain},
			{add: 5 * time.Minute, round: sourceryFails, want: callFailed(WaitLimitItemReviewState, ProfileSourcery)},
		}},
		{"base_head_call_failed", rv, false, []judgeStep{
			{round: baseFails, want: decideAgain},
			{add: designCallFailed, round: baseFails, want: callFailed(WaitLimitItemBaseHead, ProfileUnknown)},
		}},
		{"request_absent", ch, true, []judgeStep{
			{add: designRequestAbsent - ms, round: chosenRound(judgeNoMention, RequestNone, 0), want: decideAgain},
			{add: ms, round: reviewRound(judgeNoMention, unreadableRow(ProfileSourcery, UnreadableCall)), want: decideAgain, posted: waitPostedUnread},
			{round: chosenRound(judgeNoMention, RequestCompleted, judgeOtherID), want: absent},
		}},
		// A round that shows the posted request but does not read it, because
		// a retry or an at-once read decides it, is not an absence.
		{"request_shown_in_retry_rounds", ch, true, []judgeStep{
			{add: designRequestAbsent, round: chosenRound(mentionsFail(UnreadableCall), RequestWaiting, judgePostedID), want: decideAgain, posted: waitPostedUnread},
			{round: withHead(chosenRound(judgeNoMention, RequestWaiting, judgePostedID), HeadMatchUndecided, HeadMatchReasonBaseCallFailed), want: decideAgain, posted: waitPostedUnread},
			{round: withHead(chosenRound(judgeNoMention, RequestWaiting, judgePostedID), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: decideAtOnce, posted: waitPostedUnread},
			{round: chosenRound(judgeNoMention, RequestWaiting, judgePostedID), want: decideAgain, posted: waitPostedRead},
		}},
		{"request_absent_not_after_read", ch, true, []judgeStep{
			{round: chosenRound(judgeNoMention, RequestWaiting, judgePostedID), want: decideAgain, posted: waitPostedRead},
			{add: time.Hour, round: chosenRound(judgeNoMention, RequestWaiting, judgePostedID), want: decideAgain, posted: waitPostedRead},
		}},
		// Rounds read again at once: three in a row, then after the
		// interval; a limit reached in them returns.
		{"at_once_rounds", ch, true, []judgeStep{
			{round: withHead(chosenRound(judgeNoMention, RequestNone, 0), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: decideAtOnce},
			{round: withHead(chosenRound(judgeNoMention, RequestNone, 0), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: decideAtOnce},
			{round: withHead(chosenRound(judgeNoMention, RequestNone, 0), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: decideAtOnce},
			{round: withHead(chosenRound(judgeNoMention, RequestNone, 0), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: decideAgain},
			{round: chosenRound(judgeNoMention, RequestNone, 0), want: decideAgain},
			{round: withHead(chosenRound(judgeNoMention, RequestNone, 0), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: decideAtOnce},
			{add: designRequestAbsent, round: withHead(chosenRound(judgeNoMention, RequestNone, 0), HeadMatchDiffered, HeadMatchReasonReviewStateHead), want: absent},
		}},
		// The order of the limits, and a limit only when no rule returns.
		{"ci_overall_before_call_failed", ci, false, []judgeStep{
			{round: withList(ciPending(), listGHFailure), want: decideAgain},
			{add: designCIOverall, round: ciPending(), want: ciOverall},
		}},
		{"no_suites_before_call_failed", ci, false, []judgeStep{
			{round: withList(ciNoSuites(), listGHFailure), want: decideAgain},
			{add: designCallFailed, round: ciNoSuites(), want: noSuites},
		}},
		{"call_failed_before_request_absent", ch, true, []judgeStep{
			{round: chosenRound(mentionsFail(UnreadableCall), RequestNone, 0), want: decideAgain},
			{add: designCallFailed, round: chosenRound(mentionsFail(UnreadableCall), RequestNone, 0), want: callFailed(WaitLimitItemMentions, ProfileUnknown)},
		}},
		{"return_before_limit", ci, false, []judgeStep{
			{round: ciNoSuites(), want: decideAgain},
			{add: designCIOverall, round: withList(ciNoSuites(), nil, 0), want: decideReturn(WaitReturnNewThread)},
			{round: ciPassed(), want: decideReturn(WaitReturnFinished)},
		}},
	} {
		runSteps(t, tc.name, judgeState(t, tc.target, tc.posted), tc.steps)
		for _, step := range tc.steps {
			if step.want.Next != WaitNextReturn || step.want.Return != WaitReturnWaitLimit {
				continue
			}
			if !slices.Contains(tc.target.Limits(), step.want.Limit) {
				t.Errorf("%s: limit %v not among the target's Limits", tc.name, step.want.Limit)
			}
			if reached[tc.target] == nil {
				reached[tc.target] = map[WaitLimit]struct{}{}
			}
			reached[tc.target][step.want.Limit] = struct{}{}
		}
	}
	for _, target := range WaitTargets() {
		for _, l := range target.Limits() {
			if _, ok := reached[target][l]; !ok {
				t.Errorf("target %d: no sequence reaches %v", target, l)
			}
		}
	}
}

// TestJudgeWaitRoundStreaksOnReturn checks that a round that returns still
// starts the streak of an item it read as call-failed, that the token carries
// it, and that the continuation reaches the limit on time.
func TestJudgeWaitRoundStreaksOnReturn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		target   WaitTarget
		returns  WaitRound
		want     WaitReturn
		retry    WaitRound
		limitHit WaitDecision
	}{
		{
			"ci", WaitTargetCI, withList(ciCallFails(), nil, 0), WaitReturnNewThread,
			ciCallFails(), decideLimit(WaitLimitCallFailed, WaitLimitItemCIChecks, ProfileUnknown),
		},
		{
			"reviews", WaitTargetReviews,
			reviewRound(mentionsOK(judgeMention(judgeBotURL, false, true)), judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), unreadableRow(ProfileSourcery, UnreadableCall)),
			WaitReturnMention,
			reviewRound(judgeNoMention, judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), unreadableRow(ProfileSourcery, UnreadableCall)),
			decideLimit(WaitLimitCallFailed, WaitLimitItemReviewState, ProfileSourcery),
		},
	} {
		s := judgeState(t, tc.target, false)
		if got := JudgeWaitRound(s, tc.returns, WaitLists{}); got != decideReturn(tc.want) {
			t.Fatalf("%s: first round = %+v, want %v", tc.name, got, tc.want)
		}
		s.AddElapsed(waitCallFailedLimit - time.Millisecond)
		cont, err := DecodeWaitState(mustToken(t, *s), s.stateBinding, testWaitStart.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if got := JudgeWaitRound(&cont, tc.retry, WaitLists{}); got != decideAgain {
			t.Errorf("%s: before the limit = %+v, want read again", tc.name, got)
		}
		cont.AddElapsed(time.Millisecond)
		if got := JudgeWaitRound(&cont, tc.retry, WaitLists{}); got != tc.limitHit {
			t.Errorf("%s: at the limit = %+v, want %+v", tc.name, got, tc.limitHit)
		}
	}
}

// TestJudgeWaitRoundCopy checks that judging a value copy of a review wait's
// state leaves the original's row streaks as they were.
func TestJudgeWaitRoundCopy(t *testing.T) {
	t.Parallel()
	orig := *judgeState(t, WaitTargetReviews, false)
	want := mustToken(t, orig)
	cp := orig
	JudgeWaitRound(&cp, reviewRound(judgeNoMention, judgeRow(ProfileCodeRabbit, RequestWaiting, 0, 1), unreadableRow(ProfileSourcery, UnreadableCall)), WaitLists{})
	if mustToken(t, cp) == want {
		t.Fatal("judging the copy changed nothing its token carries")
	}
	if got := mustToken(t, orig); got != want {
		t.Error("judging a copy changed the original's token")
	}
}
