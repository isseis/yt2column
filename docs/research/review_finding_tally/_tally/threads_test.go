//go:build test

package main

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

var (
	owner      = actor{Login: testOwner, Kind: "User"}
	coderabbit = actor{Login: "coderabbitai", Kind: "Bot"}
)

func comment(author actor, when time.Time) threadComment {
	return threadComment{Author: author, CreatedAt: when, Body: "text"}
}

func TestThreadHandling(t *testing.T) {
	f := newFixture(t)
	parent := f.commit("HEAD", at(10, 0), "base", map[string]string{"a.go": "1\n", "old.go": "a file\nof two lines\n"})
	m := &prMaterial{Commits: []commitItem{{OID: parent, CommittedAt: at(10, 0), Message: "base"}}}
	fix := "fix: address PR #5 review comments"
	f.addCommit(m, at(10, 10), fix+"\n\nbody", map[string]string{"a.go": "2\n"})
	f.addCommit(m, at(10, 20), fix+"\r\n\r\nbody", map[string]string{"old.go": "", "new.go": "a file\nof two lines\n"})
	f.addCommit(m, at(10, 12), fix+" again", map[string]string{"b.go": "1\n"})
	f.addCommit(m, at(10, 12), "fix: address PR #55 review comments", map[string]string{"c.go": "1\n"})

	reply := func(hour int) threadComment { return comment(owner, at(10, hour)) }
	for name, tc := range map[string]struct {
		path     string
		resolved bool
		replies  []threadComment // after the first comment, of hour 5
		want     Handling
	}{
		"no path":                         {"", true, []threadComment{reply(11)}, HandlingUnknown},
		"fix before the reply":            {"a.go", true, []threadComment{reply(11)}, HandlingFixed},
		"fix before the last reply":       {"a.go", false, []threadComment{reply(6), reply(11)}, HandlingFixed},
		"fix at the reply":                {"a.go", true, []threadComment{reply(10)}, HandlingFixed},
		"fix after the reply":             {"a.go", true, []threadComment{reply(9)}, HandlingRejected},
		"fix before only the bot's reply": {"a.go", true, []threadComment{reply(9), comment(coderabbit, at(10, 11))}, HandlingRejected},
		"fix of another path":             {"b.go", true, []threadComment{reply(11)}, HandlingRejected},
		"old path of a renamed file":      {"old.go", true, []threadComment{reply(21)}, HandlingFixed},
		"commit with another subject":     {"b.go", true, []threadComment{reply(21)}, HandlingRejected},
		"commit for another PR":           {"c.go", true, []threadComment{reply(21)}, HandlingRejected},
		"open, no reply":                  {"a.go", false, nil, HandlingDeferred},
		"resolved, no reply":              {"a.go", true, []threadComment{comment(coderabbit, at(10, 11))}, HandlingUnknown},
		"open with a reply":               {"b.go", false, []threadComment{reply(11)}, HandlingUnknown},
	} {
		m.Threads = append(m.Threads[:0], threadItem{
			Path: tc.path, Resolved: tc.resolved, Comments: append([]threadComment{comment(coderabbit, at(10, 5))}, tc.replies...),
		})
		if got := readTestThreads(t, f, *m); len(got) != 1 || got[0].Handling != tc.want {
			t.Errorf("%s: got %+v, want %q", name, got, tc.want)
		}
	}
	// The fix of a.go is of hour 10.
	for created, want := range map[int]Handling{10: HandlingFixed, 11: HandlingRejected} {
		m.Threads = []threadItem{{Path: "a.go", Resolved: true, Comments: []threadComment{comment(coderabbit, at(10, created)), reply(12)}}}
		if got := readTestThreads(t, f, *m); got[0].Handling != want {
			t.Errorf("thread of hour %d: got %+v, want %q", created, got, want)
		}
	}
}

// readTestThreads reads the threads of PR 5, none of which is unexpected.
func readTestThreads(t *testing.T, f *fixture, m prMaterial) (findings []Finding) {
	t.Helper()
	err := withGit(f.repo, func(git gitClient) (err error) {
		var unexpected int
		findings, unexpected, err = readThreads(t.Context(), git, testOwner, prItem{Number: 5}, m)
		if unexpected != 0 {
			err = fmt.Errorf("%d unexpected threads", unexpected)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func TestThreadSource(t *testing.T) {
	first := func(a actor, more ...actor) []threadComment {
		comments := []threadComment{comment(a, at(10, 5))}
		for _, author := range more {
			comments = append(comments, comment(author, at(10, 6)))
		}
		return comments
	}
	m := prMaterial{Threads: []threadItem{
		{Path: "a.go", StartLine: 3, Line: 5, OriginalLine: 9, Comments: first(coderabbit, owner)},
		{Path: "a.go", Line: 5, Comments: first(owner, coderabbit)},
		{Path: "a.go", OriginalStartLine: 7, OriginalLine: 9, Comments: first(actor{Login: "sourcery-ai", Kind: "Bot"})},
		{Path: "a.go", Comments: first(owner)},
		{Comments: first(owner)},
		{Path: "a.go", Comments: first(owner, actor{Login: "stranger", Kind: "User"})},
	}}
	findings, unexpected, err := readThreads(t.Context(), gitClient{}, testOwner, prItem{Number: 5}, m)
	if err != nil || unexpected != 1 {
		t.Fatalf("%d unexpected threads, %v", unexpected, err)
	}
	for i := range findings {
		findings[i].Handling = ""
	}
	if want := []Finding{
		{Source: SourcePRReview, Location: Location{Path: "a.go", StartLine: 3, EndLine: 5}},
		{Source: SourceHuman, Location: Location{Path: "a.go", StartLine: 5, EndLine: 5}},
		{Source: SourcePRReview, Location: Location{Path: "a.go", StartLine: 7, EndLine: 9}},
		{Source: SourceHuman, Location: Location{Path: "a.go"}},
		{Source: SourceHuman, Location: Location{Reason: reasonNoPath}},
	}; !slices.Equal(findings, want) {
		t.Errorf("got %+v", findings)
	}
}
