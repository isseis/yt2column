//go:build test

package fixprguard

import (
	"errors"
	"slices"
	"strings"
	"testing"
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
