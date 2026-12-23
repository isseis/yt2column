//go:build test

package main

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"
)

var (
	owner      = actor{Login: testOwner, Kind: "User"}
	coderabbit = actor{Login: "coderabbitai", Kind: "Bot"}
	sourcery   = actor{Login: "sourcery-ai", Kind: "Bot"}
)

// testReview is the ID of the PR review a comment of a test belongs to.
const testReview = "R"

func comment(author actor, when time.Time) threadComment {
	return threadComment{Author: author, CreatedAt: when, ReviewID: testReview, Body: "text"}
}

// review returns a PR review with a body.
func review(author actor, when time.Time) reviewItem {
	return reviewItem{ID: testReview, Author: author, SubmittedAt: &when}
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
		m.Reviews = []reviewItem{review(coderabbit, at(10, 5))}
		findings, unexpected, err = readThreads(t.Context(), git, testOwner, prItem{Number: 5}, m, nil)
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
	m := prMaterial{Reviews: []reviewItem{review(coderabbit, at(10, 5))}, Threads: []threadItem{
		{Path: "a.go", StartLine: 3, Line: 5, OriginalLine: 9, Comments: first(coderabbit, owner)},
		{Path: "a.go", Line: 5, Comments: first(owner, coderabbit)},
		{Path: "a.go", OriginalStartLine: 7, OriginalLine: 9, Comments: first(sourcery)},
		{Path: "a.go", Comments: first(owner)},
		{Comments: first(owner)},
		{Path: "a.go", Comments: first(owner, actor{Login: "stranger", Kind: "User"})},
	}}
	findings, unexpected, err := readThreads(t.Context(), gitClient{}, testOwner, prItem{Number: 5}, m, nil)
	if err != nil || unexpected != 1 {
		t.Fatalf("%d unexpected threads, %v", unexpected, err)
	}
	for i := range findings {
		findings[i].Handling, findings[i].Attribution = "", ""
	}
	if want := []Finding{
		{Source: SourcePRReview, Reviewer: ReviewerCodeRabbit, Location: Location{Path: "a.go", StartLine: 3, EndLine: 5}},
		{Source: SourceHuman, Location: Location{Path: "a.go", StartLine: 5, EndLine: 5}},
		{Source: SourcePRReview, Reviewer: ReviewerSourcery, Location: Location{Path: "a.go", StartLine: 7, EndLine: 9}},
		{Source: SourceHuman, Location: Location{Path: "a.go"}},
		{Source: SourceHuman, Location: Location{Reason: reasonNoPath}},
	}; !slices.Equal(findings, want) {
		t.Errorf("got %+v", findings)
	}
}

// conversationOf returns a conversation comment that was never edited.
func conversationOf(author actor, when time.Time, body string) conversation {
	return conversation{Author: author, CreatedAt: when, Body: body}
}

func TestReviewSignals(t *testing.T) {
	// Every PR here was merged at hour 20.
	type want struct {
		requested, completed, automatic bool
		other                           int
	}
	run := func(started, done int, edits ...func(*checkRun)) checkRun {
		from, to := at(10, started), at(10, done)
		r := checkRun{
			AppSlug: "coderabbitai", Name: "CodeRabbit", Status: "COMPLETED", Conclusion: "SUCCESS", Title: "Finished",
			StartedAt: &from, CompletedAt: &to,
		}
		for _, edit := range edits {
			edit(&r)
		}
		return r
	}
	askAs := func(author actor, hour int, text string) conversation {
		return conversationOf(author, at(10, hour), text)
	}
	ask := func(hour int) conversation { return askAs(owner, hour, " @coderabbitai review\r\n") }
	for name, tc := range map[string]struct {
		comments []conversation
		runs     []checkRun
		want     want
	}{
		"nothing":                             {nil, nil, want{}},
		"completed after the request":         {[]conversation{ask(5)}, []checkRun{run(6, 7)}, want{requested: true, completed: true}},
		"not completed":                       {[]conversation{ask(5)}, nil, want{requested: true}},
		"completed before the request":        {[]conversation{ask(8)}, []checkRun{run(6, 7)}, want{requested: true, automatic: true}},
		"started before the request":          {[]conversation{ask(7)}, []checkRun{run(6, 8)}, want{requested: true, automatic: true}},
		"started at the request":              {[]conversation{ask(6)}, []checkRun{run(6, 7)}, want{requested: true, completed: true}},
		"only the first request completed":    {[]conversation{ask(5), ask(9)}, []checkRun{run(6, 7)}, want{requested: true, completed: true}},
		"before and after the request":        {[]conversation{ask(8)}, []checkRun{run(6, 7), run(9, 10)}, want{requested: true, completed: true, automatic: true}},
		"automatic":                           {nil, []checkRun{run(6, 7)}, want{automatic: true}},
		"over at the merge":                   {[]conversation{ask(5)}, []checkRun{run(19, 20)}, want{requested: true}},
		"over after the merge":                {[]conversation{ask(5)}, []checkRun{run(19, 21)}, want{requested: true}},
		"request of another author":           {[]conversation{askAs(coderabbit, 5, "@coderabbitai review")}, nil, want{}},
		"request with more text":              {[]conversation{askAs(owner, 5, "@coderabbitai review please")}, nil, want{}},
		"request to the other one":            {[]conversation{askAs(owner, 5, "@sourcery-ai review")}, nil, want{}},
		"completion comment of the other one": {[]conversation{ask(5), askAs(sourcery, 6, sourceryCompletion)}, nil, want{requested: true}},
		"check runs of another form": {nil, []checkRun{
			run(6, 7, func(r *checkRun) { r.Conclusion = "SKIPPED" }),
			run(6, 7, func(r *checkRun) { r.Title = "Review rate limited" }),
			run(6, 7, func(r *checkRun) { r.StartedAt = nil }),
			run(6, 7, func(r *checkRun) { r.CompletedAt = nil }),
		}, want{other: 4}},
		"check runs to skip": {nil, []checkRun{
			run(6, 7, func(r *checkRun) { r.AppSlug = "another" }),
			run(6, 7, func(r *checkRun) { r.Name = "another" }),
			run(6, 7, func(r *checkRun) { r.Status, r.CompletedAt = "IN_PROGRESS", nil }),
		}, want{}},
	} {
		m := prMaterial{Comments: tc.comments, Commits: []commitItem{{}, {CheckRuns: tc.runs}}}
		s := readSignals(ReviewerCodeRabbit, testOwner, prItem{MergedAt: at(10, 20)}, m)
		if got := (want{s.requested(), s.Completed, s.Automatic, s.OtherCheckRuns}); got != tc.want {
			t.Errorf("coderabbitai, %s: got %+v, want %+v", name, got, tc.want)
		}
	}

	done := func(author actor, hour int, edited ...int) conversation {
		c := conversationOf(author, at(10, hour), sourceryCompletion+"\r\ntext")
		for _, h := range edited {
			c.EditedAt = append(c.EditedAt, at(10, h))
		}
		return c
	}
	first, second := askAs(owner, 5, "@sourcery-ai review"), askAs(owner, 5, "@sourceryai review")
	empty, pending := review(sourcery, at(10, 6)), review(sourcery, at(10, 6))
	empty.BodyEmpty, pending.SubmittedAt = true, nil
	for name, tc := range map[string]struct {
		comments []conversation
		reviews  []reviewItem
		want     want
	}{
		"comment and review of one run":  {[]conversation{first, done(sourcery, 6)}, []reviewItem{review(sourcery, at(10, 6))}, want{requested: true, completed: true}},
		"comment only":                   {[]conversation{second, done(sourcery, 6)}, nil, want{requested: true, completed: true}},
		"review only":                    {[]conversation{first}, []reviewItem{review(sourcery, at(10, 6))}, want{requested: true, completed: true}},
		"comment edited after the ask":   {[]conversation{first, done(sourcery, 3, 6)}, nil, want{requested: true, completed: true, automatic: true}},
		"comment edited after the merge": {[]conversation{first, done(sourcery, 3, 4, 21)}, nil, want{requested: true, automatic: true}},
		"review without a body":          {nil, []reviewItem{empty}, want{}},
		"review not submitted":           {nil, []reviewItem{pending}, want{}},
		"review after the merge":         {nil, []reviewItem{review(sourcery, at(10, 21))}, want{}},
		"comment of the owner":           {[]conversation{done(owner, 6)}, nil, want{}},
		"review of the other one":        {nil, []reviewItem{review(coderabbit, at(10, 6))}, want{}},
		"review of a user of its name":   {nil, []reviewItem{review(actor{Login: sourcery.Login, Kind: "User"}, at(10, 6))}, want{}},
		"another first line":             {[]conversation{askAs(sourcery, 6, "text\n"+sourceryCompletion+"\r\n")}, nil, want{}},
		"longer first line":              {[]conversation{askAs(sourcery, 6, sourceryCompletion+" ")}, nil, want{}},
	} {
		m := prMaterial{Comments: tc.comments, Reviews: tc.reviews, Commits: []commitItem{{CheckRuns: []checkRun{run(6, 7)}}}}
		s := readSignals(ReviewerSourcery, testOwner, prItem{MergedAt: at(10, 20)}, m)
		if got := (want{s.requested(), s.Completed, s.Automatic, s.OtherCheckRuns}); got != tc.want {
			t.Errorf("sourcery-ai, %s: got %+v, want %+v", name, got, tc.want)
		}
	}

	// A completed review without a thread is a run without findings, and only of
	// its reviewer.
	f := newFixture(t)
	m := f.addPR(1, owner)
	f.addCommit(m, at(10, 1), "change", nil)
	m.Commits[0].CheckRuns = []checkRun{run(6, 7)}
	records := tallyFixture(t, f)[0].Records
	for reviewer, want := range map[Reviewer]RunState{ReviewerCodeRabbit: RunStateRan, ReviewerSourcery: RunStateNoRecord} {
		part := records.of(sourceRow{source: SourcePRReview, reviewer: reviewer})
		if got := part.state(); got != want || len(part.Findings) != 0 {
			t.Errorf("%s: got %q with %d findings, want %q", reviewer, got, len(part.Findings), want)
		}
	}
}

func TestThreadAttribution(t *testing.T) {
	request := func(hour int, text string) conversation { return conversationOf(owner, at(10, hour), text) }
	// The thread's comment is of hour 9, so only the time of its review counts.
	thread := []threadItem{{Path: "a.go", Comments: []threadComment{comment(coderabbit, at(10, 9))}}}
	another := review(coderabbit, at(10, 8))
	another.ID = "another"
	submitted := []reviewItem{another, review(coderabbit, at(10, 6))}
	for name, tc := range map[string]struct {
		comments []conversation
		want     Attribution
	}{
		"no request":                         {nil, AttributionAutomatic},
		"request before the review":          {[]conversation{request(5, "@coderabbitai review")}, AttributionRequested},
		"request at the time of the review":  {[]conversation{request(6, "@coderabbitai review")}, AttributionRequested},
		"request after the review":           {[]conversation{request(7, "@coderabbitai review")}, AttributionAutomatic},
		"request to the other reviewer":      {[]conversation{request(5, "@sourcery-ai review")}, AttributionAutomatic},
		"requests before and after a review": {[]conversation{request(7, "@coderabbitai review"), request(5, "@coderabbitai review")}, AttributionRequested},
	} {
		f := newFixture(t)
		m := f.addPR(1, owner)
		m.Comments, m.Threads, m.Reviews = tc.comments, thread, submitted
		if got := tallyFixture(t, f)[0].Records.Findings; len(got) != 1 || got[0].Attribution != tc.want {
			t.Errorf("%s: got %+v, want %q", name, got, tc.want)
		}
	}
	for name, reviews := range map[string][]reviewItem{"no review": nil, "a review not submitted": {{ID: testReview}}} {
		_, _, err := readThreads(t.Context(), gitClient{}, testOwner, prItem{Number: 5}, prMaterial{Threads: thread, Reviews: reviews}, nil)
		if stop, ok := errors.AsType[*StopError](err); !ok || stop.Rule != ErrBadStore || stop.PR != 5 {
			t.Errorf("%s: got %v, want ErrBadStore for PR 5", name, err)
		}
	}
}
