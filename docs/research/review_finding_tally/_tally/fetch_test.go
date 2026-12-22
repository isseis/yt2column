//go:build test

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

func TestOutCheck(t *testing.T) {
	repo := newTestRepo(t)
	linked := filepath.Join(t.TempDir(), "linked")
	testGit(t, repo, "worktree", "add", "--quiet", "--detach", linked)
	outside := t.TempDir()
	mkdir := func(path string) string {
		t.Helper()
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write := func(path string) string {
		t.Helper()
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	link := filepath.Join(outside, "link")
	if err := os.Symlink(mkdir(filepath.Join(repo, "sub")), link); err != nil {
		t.Fatal(err)
	}
	nonEmpty := mkdir(filepath.Join(outside, "nonempty"))
	write(filepath.Join(nonEmpty, "file"))

	for name, tc := range map[string]struct {
		dir, out string
		want     error
	}{
		"linked work tree, from the main checkout": {repo, filepath.Join(linked, "new"), ErrOutInWorktree},
		"main checkout, from a linked work tree":   {linked, filepath.Join(repo, "new"), ErrOutInWorktree},
		"top level itself":                         {repo, repo, ErrOutInWorktree},
		"existing empty directory inside":          {repo, mkdir(filepath.Join(repo, "empty")), ErrOutInWorktree},
		"through a link":                           {repo, filepath.Join(link, "new"), ErrOutInWorktree},
		"dot dot after a link":                     {repo, link + "/../new", ErrOutInWorktree},
		"missing parents inside":                   {repo, filepath.Join(repo, "a", "b", "c"), ErrOutInWorktree},
		"non-empty directory":                      {repo, nonEmpty, ErrOutNotEmpty},
		"regular file":                             {repo, write(filepath.Join(outside, "regular")), ErrOutNotEmpty},
		"missing parents outside":                  {repo, filepath.Join(outside, "a", "b"), ErrOutWrite},
		"outside a repository":                     {outside, filepath.Join(outside, "new"), ErrWorktreeList},
	} {
		t.Run(name, func(t *testing.T) {
			_, statErr := os.Lstat(tc.out)
			gh := newFakeGitHub(t)
			r := runTally(t, tc.dir, gh, fetchArgs(tc.out)...)
			if r.code != exitStop || !strings.Contains(r.stderr, tc.want.Error()) {
				t.Errorf("exit %d, stderr %q, want %v", r.code, r.stderr, tc.want)
			}
			if len(gh.calls) != 0 {
				t.Errorf("gh was called: %q", gh.calls)
			}
			if _, err := os.Lstat(tc.out); os.IsNotExist(statErr) && !os.IsNotExist(err) {
				t.Errorf("%s was created", tc.out)
			}
		})
	}
	for name, out := range map[string]string{
		"new directory":   filepath.Join(outside, "accepted"),
		"empty directory": mkdir(filepath.Join(outside, "empty")),
	} {
		t.Run(name, func(t *testing.T) {
			if r := runTally(t, repo, newFakeGitHub(t), fetchArgs(out)...); r.code != exitOK {
				t.Errorf("exit %d, stderr %q", r.code, r.stderr)
			}
		})
	}
	t.Run("GIT_DIR of another repository", func(t *testing.T) {
		t.Setenv("GIT_DIR", filepath.Join(newTestRepo(t), ".git"))
		if r := runTally(t, repo, newFakeGitHub(t), fetchArgs(filepath.Join(repo, "new"))...); !strings.Contains(r.stderr, ErrOutInWorktree.Error()) {
			t.Errorf("exit %d, stderr %q", r.code, r.stderr)
		}
	})
	t.Run("relative path", func(t *testing.T) {
		t.Chdir(repo)
		if r := runTally(t, "", newFakeGitHub(t), fetchArgs("relative")...); !strings.Contains(r.stderr, ErrOutInWorktree.Error()) {
			t.Errorf("exit %d, stderr %q", r.code, r.stderr)
		}
	})
}

// checkStopped checks that a fetch stopped by rule left no file of PR 1, no
// completion marker, and no temporary file.
func checkStopped(t *testing.T, r result, out string, rule error, shown ...string) {
	t.Helper()
	if r.code != exitStop {
		t.Errorf("exit %d, want %d", r.code, exitStop)
	}
	for _, want := range append(shown, rule.Error()) {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr %q does not show %q", r.stderr, want)
		}
	}
	if names := fileNames(t, out); len(names) != 0 {
		t.Errorf("files are left: %q", names)
	}
}

func TestFetchCounts(t *testing.T) {
	repo := newTestRepo(t)
	for _, collection := range []string{
		collectionPRs, collectionFiles, collectionCommits, collectionCheckSuites, collectionCheckRuns,
		collectionThreads, collectionThreadComments, collectionComments, collectionCommentEdits, collectionReviews,
	} {
		for name, skew := range map[string]int{"more": 1, "fewer": -1} {
			t.Run(collection+" "+name, func(t *testing.T) {
				gh := newFakeGitHub(t)
				gh.skew[collection] = skew
				gh.addFullPR(1)
				out := filepath.Join(t.TempDir(), "store")
				shown := []string{collection}
				if collection != collectionPRs {
					shown = append(shown, "pr 1")
				}
				checkStopped(t, runTally(t, repo, gh, fetchArgs(out)...), out, ErrLimitReached, shown...)
			})
		}
	}
	for _, n := range []int{249, 250} {
		gh := newFakeGitHub(t)
		gh.pageSize = 100
		pull := gh.addFullPR(1)
		for len(pull.commits) < n {
			pull.commits = append(pull.commits, pull.commits[0])
		}
		out := filepath.Join(t.TempDir(), "store")
		r := runTally(t, repo, gh, fetchArgs(out)...)
		if n == 249 {
			if r.code != exitOK {
				t.Errorf("%d commits: exit %d, stderr %q", n, r.code, r.stderr)
			}
			continue
		}
		checkStopped(t, r, out, ErrLimitReached, collectionCommits, "pr 1")
	}
}

func TestFetchPeriod(t *testing.T) {
	gh := newFakeGitHub(t)
	for i, mergedAt := range []string{"2025-12-31T23:59:59Z", testSince, "2026-01-01T00:00:01Z"} {
		gh.addPR(i+1, user(testOwner), false)
		gh.prs[i].(object)["mergedAt"] = mergedAt
	}
	// A PR outside the period cannot stop the fetch.
	gh.prs[0].(object)["mergeCommit"] = nil
	dir := newStore(t, newTestRepo(t), gh)
	if got, want := fileNames(t, dir), []string{"fetch.json", "pr-3.json", "prs.json"}; !slices.Equal(got, want) {
		t.Errorf("files %q, want %q", got, want)
	}
}

func TestFetchFailures(t *testing.T) {
	repo := newTestRepo(t)
	for name, tc := range map[string]struct {
		out  string
		err  error
		want error
	}{
		"broken JSON":     {out: `{"data":`, want: ErrBadResponse},
		"trailing data":   {out: `{"data":{"repository":{"pullRequest":{"body":"b"}}}} {}`, want: ErrBadResponse},
		"not UTF-8":       {out: "{\"data\":{\"repository\":{\"pullRequest\":{\"body\":\"\xff\"}}}}", want: ErrBadResponse},
		"no data":         {out: `{}`, want: ErrBadResponse},
		"missing member":  {out: `{"data":{"repository":{"pullRequest":{}}}}`, want: ErrBadResponse},
		"GraphQL error":   {out: `{"data":null,"errors":[{"type":"NOT_FOUND"}]}`, want: ErrFetchFailed},
		"gh exits with 1": {err: &cmdrunner.ExitError{Code: 1}, want: ErrFetchFailed},
	} {
		// The first query of the material and one of its last, so the failure
		// comes both before and after other material was read.
		for query, id := range map[string]queryID{"body": queryBody, "reviews": queryReviews} {
			t.Run(name+" in "+query, func(t *testing.T) {
				gh := newFakeGitHub(t)
				gh.addFullPR(1)
				gh.override = func(got queryID, _ map[string]string) (string, error, bool) { return tc.out, tc.err, got == id }
				out := filepath.Join(t.TempDir(), "store")
				checkStopped(t, runTally(t, repo, gh, fetchArgs(out)...), out, tc.want, "pr 1")
			})
		}
	}
	t.Run("rename fails", func(t *testing.T) {
		dir := t.TempDir()
		// A directory with a file in it cannot be replaced.
		if err := os.MkdirAll(filepath.Join(dir, "name", "child"), 0o700); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		if err := writeJSON(root, "name", 1); !errors.Is(err, ErrOutWrite) {
			t.Errorf("got %v, want ErrOutWrite", err)
		}
		if names := fileNames(t, dir); !slices.Equal(names, []string{"name"}) {
			t.Errorf("files %q, want no temporary file", names)
		}
	})
}

// TestFetchFields compares a whole PR file with the answers it was made from.
// Every value differs from the others, so a swapped member shows.
func TestFetchFields(t *testing.T) {
	at := func(minute int) string { return fmt.Sprintf("2026-01-10T00:%02d:00Z", minute) }
	oid := func(digit string) string { return strings.Repeat(digit, len(testOID)) }
	gh := newFakeGitHub(t)
	pull := gh.addPR(1, user(testOwner), false)
	item := gh.prs[0].(object)
	item["title"], item["headRefName"], item["mergeCommit"] = "the title", "the-branch", object{"oid": oid("1")}
	item["createdAt"], item["mergedAt"] = at(1), at(2)
	pull.body = "the body"
	pull.files = []any{object{"path": "a.go", "changeType": "RENAMED"}}
	run := object{"name": "the run", "status": "COMPLETED", "conclusion": "FAILURE", "title": "the run title", "startedAt": at(3), "completedAt": at(4)}
	suite := object{"id": "s", "app": object{"slug": reviewCheckApp}, "checkRuns": gh.nest("s", queryCheckRuns, collectionCheckRuns, run)}
	pull.commits = []any{object{"commit": object{
		"id": "c", "oid": oid("2"), "committedDate": at(5), "message": "the message",
		"checkSuites": gh.nest("c", queryCheckSuites, collectionCheckSuites, suite),
	}}}
	pull.threads = []any{object{
		"id": "t", "isResolved": true, "path": "b.go", "startLine": 11, "line": 12, "originalStartLine": 13, "originalLine": 14,
		"comments": gh.nest("t", queryThreadComments, collectionThreadComments, object{
			"id": "tc", "author": bot("coderabbitai"), "createdAt": at(6), "body": "the finding", "pullRequestReview": object{"id": "r"},
		}),
	}}
	pull.comments = []any{object{
		"id": "cc", "author": bot("sourcery-ai"), "createdAt": at(7), "updatedAt": at(8), "lastEditedAt": at(9), "body": "the comment",
		"userContentEdits": gh.nest("cc", queryCommentEdits, collectionCommentEdits, object{"editedAt": at(9)}),
	}}
	pull.reviews = []any{object{
		"id": "r", "author": user("stranger"), "submittedAt": at(10), "state": "APPROVED", "commit": object{"oid": oid("3")}, "body": "",
	}}
	want := `{
		"pr": {"number": 1, "title": "the title", "author": {"login": "example", "kind": "User"}, "cross_repo": false,
			"created_at": "` + at(1) + `", "merged_at": "` + at(2) + `", "merge_commit": "` + oid("1") + `", "head_ref": "the-branch"},
		"unexpected": false,
		"material": {
			"body": "the body",
			"files": [{"path": "a.go", "change_type": "RENAMED"}],
			"commits": [{"oid": "` + oid("2") + `", "committed_at": "` + at(5) + `", "message": "the message", "check_runs": [
				{"app_slug": "coderabbitai", "name": "the run", "status": "COMPLETED", "conclusion": "FAILURE", "title": "the run title",
					"started_at": "` + at(3) + `", "completed_at": "` + at(4) + `"}]}],
			"threads": [{"id": "t", "resolved": true, "path": "b.go",
				"start_line": 11, "line": 12, "original_start_line": 13, "original_line": 14, "comments": [
				{"id": "tc", "author": {"login": "coderabbitai", "kind": "Bot"}, "created_at": "` + at(6) + `", "review_id": "r", "body": "the finding"}]}],
			"comments": [{"id": "cc", "author": {"login": "sourcery-ai", "kind": "Bot"},
				"created_at": "` + at(7) + `", "updated_at": "` + at(8) + `", "edited_at": ["` + at(9) + `"], "body": "the comment"}],
			"reviews": [{"id": "r", "author": {"login": "stranger", "kind": "User"}, "submitted_at": "` + at(10) + `",
				"state": "APPROVED", "commit": "` + oid("3") + `", "body_empty": true}]
		}
	}`
	data, err := os.ReadFile(filepath.Join(newStore(t, newTestRepo(t), gh), "pr-1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var gotValue, wantValue any
	if err := errors.Join(json.Unmarshal(data, &gotValue), json.Unmarshal([]byte(want), &wantValue)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("stored:\n%s\nwant:\n%s", data, want)
	}
}

// TestFetchMissingMember checks that a member the store needs is never read as
// its zero value when the answer lacks it.
func TestFetchMissingMember(t *testing.T) {
	repo := newTestRepo(t)
	at := func(o any, keys ...string) object {
		for _, key := range keys {
			o = o.(object)[key]
		}
		return o.(object)
	}
	first := func(o object, connection string) any { return at(o, connection)["nodes"].([]any)[0] }
	for name, tc := range map[string]struct {
		in     func(gh *fakeGitHub, pull *fakePull) object
		member string
	}{
		"pull request, fork":       {func(gh *fakeGitHub, _ *fakePull) object { return at(gh.prs[0]) }, "isCrossRepository"},
		"pull request, merge time": {func(gh *fakeGitHub, _ *fakePull) object { return at(gh.prs[0]) }, "mergedAt"},
		"pull request, commit":     {func(gh *fakeGitHub, _ *fakePull) object { return at(gh.prs[0]) }, "mergeCommit"},
		"file":                     {func(_ *fakeGitHub, p *fakePull) object { return at(p.files[0]) }, "changeType"},
		"commit":                   {func(_ *fakeGitHub, p *fakePull) object { return at(p.commits[0], "commit") }, "committedDate"},
		"check suites":             {func(_ *fakeGitHub, p *fakePull) object { return at(p.commits[0], "commit") }, "checkSuites"},
		"thread":                   {func(_ *fakeGitHub, p *fakePull) object { return at(p.threads[0]) }, "isResolved"},
		"thread comment":           {func(_ *fakeGitHub, p *fakePull) object { return at(first(at(p.threads[0]), "comments")) }, "createdAt"},
		"comment":                  {func(_ *fakeGitHub, p *fakePull) object { return at(p.comments[0]) }, "updatedAt"},
		"edits of an edited one":   {func(_ *fakeGitHub, p *fakePull) object { return at(p.comments[0]) }, "userContentEdits"},
		"edit":                     {func(_ *fakeGitHub, p *fakePull) object { return at(first(at(p.comments[0]), "userContentEdits")) }, "editedAt"},
		"review":                   {func(_ *fakeGitHub, p *fakePull) object { return at(p.reviews[0]) }, "body"},
	} {
		t.Run(name, func(t *testing.T) {
			gh := newFakeGitHub(t)
			o := tc.in(gh, gh.addFullPR(1))
			if _, ok := o[tc.member]; !ok {
				t.Fatalf("the fixture has no %s", tc.member)
			}
			delete(o, tc.member)
			out := filepath.Join(t.TempDir(), "store")
			checkStopped(t, runTally(t, repo, gh, fetchArgs(out)...), out, ErrBadResponse, "pr 1")
		})
	}
}

func TestFetchTrust(t *testing.T) {
	gh := newFakeGitHub(t)
	pull := gh.addFullPR(1)
	for i, author := range []any{
		user("stranger"), nil, user("coderabbitai"), bot(testOwner), bot("dependabot"),
	} {
		id := "untrusted-" + string(rune('a'+i))
		comment := object{"id": id, "author": author, "createdAt": "2026-01-10T02:00:00Z", "body": "dropped-body", "pullRequestReview": nil}
		pull.threads = append(pull.threads, object{
			"id": id, "isResolved": false, "path": "p", "line": 3, "startLine": nil, "originalLine": 3, "originalStartLine": nil,
			"comments": gh.nest(id, queryThreadComments, collectionThreadComments,
				cloneWith(comment, "author", user(testOwner)), cloneWith(comment, "author", bot("coderabbitai")), comment),
		})
		pull.comments = append(pull.comments, cloneWith(cloneWith(cloneWith(comment, "updatedAt", "2026-01-10T02:00:00Z"), "lastEditedAt", nil), "userContentEdits", nil))
	}
	gh.addPR(2, user("stranger"), false)
	gh.addPR(3, bot(testOwner), false)
	gh.addPR(4, user(testOwner), true)
	// Reading the material of these PRs fails the test.
	for _, n := range []int{2, 3, 4} {
		delete(gh.pulls, n)
	}

	// The owner's name in another case: GitHub's spelling decides who is trusted.
	dir := filepath.Join(t.TempDir(), "store")
	args := []string{"fetch", "--repo", strings.ToUpper(testRepo), "--since", testSince, "--out", dir}
	if r := runTally(t, newTestRepo(t), gh, args...); r.code != exitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	stored := readAllFiles(t, dir)
	if strings.Contains(stored, "dropped") {
		t.Error("the store holds a body that must be dropped")
	}
	for _, want := range []string{"kept-pr-body", "kept-commit-message", "kept-thread-body", "kept-comment-body"} {
		if !strings.Contains(stored, want) {
			t.Errorf("the store does not hold %q", want)
		}
	}
	s, err := loadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m := s.Files[1].Material; len(m.Threads) != 8 || len(m.Comments) != 8 {
		t.Errorf("%d threads and %d comments, want the untrusted ones kept without bodies", len(m.Threads), len(m.Comments))
	}
	for _, n := range []int{2, 3, 4} {
		if f := s.Files[n]; !f.Unexpected || f.Material != nil {
			t.Errorf("PR %d is not stored as unexpected", n)
		}
	}
}

func TestFetchComplete(t *testing.T) {
	repo := newTestRepo(t)
	before := repoState(t, repo)
	gh := newFakeGitHub(t)
	gh.addFullPR(2)
	gh.addFullPR(1)
	out := filepath.Join(t.TempDir(), "store")
	gh.override = func(queryID, map[string]string) (string, error, bool) {
		if _, err := os.Lstat(filepath.Join(out, recordFile)); err == nil {
			t.Error("fetch.json was written before the last read")
		}
		return "", nil, false
	}
	if r := runTally(t, repo, gh, fetchArgs(out)...); r.code != exitOK || r.stdout+r.stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if after := repoState(t, repo); after != before {
		t.Errorf("the repository changed from %q to %q", before, after)
	}
	s, err := loadStore(out)
	if err != nil {
		t.Fatal(err)
	}
	r := s.Record
	if !r.Complete || r.Repo != testRepo || r.Owner != testOwner || r.Since.Format("2006-01-02T15:04:05Z07:00") != testSince || !r.FetchedAt.Equal(testNow) {
		t.Errorf("fetch.json is %+v", r)
	}
	if len(s.PRs) != 2 || s.PRs[0].Number != 1 {
		t.Errorf("PRs %+v, want 1 and 2 in order", s.PRs)
	}
	m := s.Files[1].Material
	if len(m.Files) != 3 || len(m.Commits) != 3 || len(m.Threads) != 3 || len(m.Comments) != 3 || len(m.Reviews) != 3 {
		t.Fatalf("material of PR 1: %+v", m)
	}
	// Three runs of the one CodeRabbit suite, not those of github-actions.
	if runs := m.Commits[0].CheckRuns; len(runs) != 3 || runs[0].AppSlug != reviewCheckApp || runs[0].CompletedAt == nil {
		t.Errorf("check runs %+v", runs)
	}
	if th := m.Threads[0]; th.Line != 0 || th.OriginalStartLine != 7 || th.OriginalLine != 9 || !th.Resolved || len(th.Comments) != 3 || th.Comments[0].ReviewID != "review-1-0" {
		t.Errorf("thread %+v", th)
	}
	if c := m.Comments[0]; len(c.EditedAt) != 3 {
		t.Errorf("comment %+v, want its 3 edits", c)
	}
	if !m.Reviews[0].BodyEmpty || m.Reviews[1].BodyEmpty {
		t.Errorf("reviews %+v, want only the first with an empty body", m.Reviews)
	}
}

// TestFetchedAtOrder checks that the fetch time is taken before the PR list is
// read: a PR merged while the list was read must not look missing later.
func TestFetchedAtOrder(t *testing.T) {
	gh := newFakeGitHub(t)
	taken := false
	gh.override = func(queryID, map[string]string) (string, error, bool) {
		if !taken {
			t.Error("the PR list was read before the time was taken")
		}
		return "", nil, false
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	now := func() time.Time { taken = true; return testNow }
	if err := fetch(t.Context(), ghClient{runner: gh}, testRepo, testNow, now, root); err != nil {
		t.Fatal(err)
	}
}
