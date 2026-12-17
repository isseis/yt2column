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
	for _, tc := range []struct {
		name string
		b    WaitBinding
	}{
		{"zero_items", NewWaitBinding(WaitTargetCI, pr, WaitItemValues{}, nil)},
		{"zero_target", NewWaitBinding(0, pr, items, nil)},
		{"unknown_target", NewWaitBinding(WaitTargetChosenReview+1, pr, items, nil)},
		{"zero_pr", NewWaitBinding(WaitTargetCI, PRNumber{}, items, nil)},
		{"zero_posted", NewWaitBinding(WaitTargetChosenReview, pr, oneReview, &zeroID)},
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
	s.stateListRead, s.stateSinceList = false, 0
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
