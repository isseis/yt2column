//go:build test

package main

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

func TestGHFixedQueries(t *testing.T) {
	gh := newFakeGitHub(t)
	gh.addFullPR(1)
	newStore(t, newTestRepo(t), gh)

	stringArg := regexp.MustCompile(`^(owner|name|id|after)=`)
	numberArg := regexp.MustCompile(`^number=[0-9]+$`)
	used := map[string]struct{}{}
	for _, call := range gh.calls {
		if !slices.Equal(call[:5], []string{"gh", "api", "graphql", "--hostname", "github.com"}) || slices.Contains(call[5:], "--hostname") {
			t.Fatalf("call starts with %q", call[:5])
		}
		text, ok := strings.CutPrefix(call[6], "query=")
		if call[5] != "-f" || !ok {
			t.Fatalf("no query in %q", call)
		}
		used[text] = struct{}{}
		for rest := call[7:]; len(rest) > 0; rest = rest[2:] {
			if ok := rest[0] == "-f" && stringArg.MatchString(rest[1]) || rest[0] == "-F" && numberArg.MatchString(rest[1]); !ok {
				t.Errorf("argument %q", rest[:2])
			}
		}
	}
	for id, text := range queryTexts {
		if !strings.HasPrefix(text, "query(") || strings.Contains(text, "mutation") {
			t.Errorf("query %d is not a read: %s", id, text)
		}
		if strings.Count(text, "{") != strings.Count(text, "}") {
			t.Errorf("query %d has unbalanced braces", id)
		}
		if _, ok := used[text]; !ok {
			t.Errorf("query %d was not used, so its call was not checked", id)
		}
	}
	if len(used) != len(queryTexts) {
		t.Errorf("%d distinct queries were sent, want the %d fixed ones", len(used), len(queryTexts))
	}
}

func TestGHFailureCause(t *testing.T) {
	const marker = "MATERIAL-MARKER"
	body := func(errorType string) string {
		return `{"data":null,"errors":[{"type":"` + errorType + `","message":"` + marker + `"}]}`
	}
	exit := func(code int, stdout string) error {
		return &cmdrunner.ExitError{Code: code, Stdout: []byte(stdout), Stderr: []byte(marker)}
	}
	for name, tc := range map[string]struct {
		out  string
		err  error
		want fetchCause
	}{
		"exit 1 rate limited":     {err: exit(1, body("RATE_LIMITED")), want: causeRateLimited},
		"exit 1 forbidden":        {err: exit(1, body("FORBIDDEN")), want: causeAuth},
		"exit 1 scopes":           {err: exit(1, body("INSUFFICIENT_SCOPES")), want: causeAuth},
		"exit 1 not found":        {err: exit(1, body("NOT_FOUND")), want: causeNotFound},
		"exit 1 unknown type":     {err: exit(1, body("SOMETHING")), want: causeOther},
		"exit 1 not JSON":         {err: exit(1, marker), want: causeOther},
		"exit 4":                  {err: exit(4, ""), want: causeAuth},
		"gh did not start":        {err: errors.New(marker), want: causeOther},
		"exit 0 with a not found": {out: body("NOT_FOUND"), want: causeNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			gh := newFakeGitHub(t)
			gh.override = func(queryID, map[string]string) (string, error, bool) { return tc.out, tc.err, true }
			err := ghClient{runner: gh}.graphql(context.Background(), 7, queryBody, &struct{}{})
			stop, ok := errors.AsType[*StopError](err)
			if !ok || !errors.Is(err, ErrFetchFailed) || stop.PR != 7 || stop.Cause != string(tc.want) {
				t.Fatalf("got %v, want cause %s", err, tc.want)
			}
			if strings.Contains(err.Error(), marker) {
				t.Errorf("the error shows text of gh or GitHub: %v", err)
			}
		})
	}
}
