//go:build test

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// Values every test repository and fake answer shares. The repository is not a
// real one.
const (
	testOwner = "example"
	testRepo  = "example/tally-fixture"
	testSince = "2026-01-01T00:00:00Z"
	testOID   = "0123456789abcdef0123456789abcdef01234567"
)

var testNow = time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)

// testGit runs git in dir for a test's own setup, with a fixed author and time
// and no user configuration, and returns its output.
func testGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	path, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = dir
	cmd.Env = append(gitEnv(filepath.Dir(path), dir, t.TempDir()),
		"GIT_AUTHOR_NAME=tester", "GIT_AUTHOR_EMAIL=tester@example.invalid", "GIT_AUTHOR_DATE=2026-01-02T03:04:05Z",
		"GIT_COMMITTER_NAME=tester", "GIT_COMMITTER_EMAIL=tester@example.invalid", "GIT_COMMITTER_DATE=2026-01-02T03:04:05Z",
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %q: %v: %s", args, err, stderr.String())
	}
	return string(out)
}

// newTestRepo makes a repository with one empty, unsigned commit on main and
// an origin that names testRepo, and returns its top level.
func newTestRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	testGit(t, dir, "init", "--quiet", "--initial-branch=main")
	testGit(t, dir, "commit", "--quiet", "--allow-empty", "--no-gpg-sign", "-m", "initial")
	testGit(t, dir, "remote", "add", "origin", "https://github.com/"+testRepo+".git")
	return dir
}

// repoState returns what a read-only command must leave as it is: the refs,
// HEAD, the index, and the status of the work tree.
func repoState(t *testing.T, dir string) string {
	t.Helper()
	index, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return testGit(t, dir, "for-each-ref") + testGit(t, dir, "rev-parse", "HEAD", "--symbolic-full-name", "HEAD") +
		testGit(t, dir, "status", "--porcelain", "--ignored") + string(index)
}

// result is what one run of tally left.
type result struct {
	code           int
	err            error
	stdout, stderr string
}

// runTally runs the command line args in dir with gh as the gh command.
func runTally(t *testing.T, dir string, gh cmdrunner.Runner, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	err := dispatch(context.Background(), environment{
		dir: dir, gh: gh, now: func() time.Time { return testNow }, stdout: &stdout, stderr: &stderr,
	}, args)
	return result{code: report(&stderr, err), err: err, stdout: stdout.String(), stderr: stderr.String()}
}

// object is a JSON object of a fake answer.
type object = map[string]any

// fakeGitHub is a fake of the gh command that answers the queries from a small
// model and records the arguments of every call.
type fakeGitHub struct {
	t     *testing.T
	calls [][]string
	// pageSize is the number of nodes on a page, so paging is exercised.
	pageSize int
	owner    string
	// prs are the nodes of the PR list; pulls holds the material by number.
	prs   []any
	pulls map[int]*fakePull
	// skew is added to the totalCount of a collection.
	skew map[string]int
	// override, when set, may answer a call in place of the model.
	override func(id queryID, vars map[string]string) (out string, err error, handled bool)
	// nested holds the connections reached through a node's ID.
	nested map[string]fakeConnection
}

type fakeConnection struct {
	collection string
	nodes      []any
}

// fakePull is the material of one PR, as nodes of the answers. A nested
// connection is made with fakeGitHub.nest.
type fakePull struct {
	body                                       string
	files, commits, threads, comments, reviews []any
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	return &fakeGitHub{t: t, pageSize: 2, owner: testOwner, pulls: map[int]*fakePull{}, skew: map[string]int{}, nested: map[string]fakeConnection{}}
}

// Run implements cmdrunner.Runner.
func (f *fakeGitHub) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	f.t.Helper()
	f.calls = append(f.calls, append([]string{name}, args...))
	var id queryID
	vars := map[string]string{}
	for _, arg := range args {
		key, value, ok := strings.Cut(arg, "=")
		if !ok {
			continue
		}
		if key != "query" {
			vars[key] = value
			continue
		}
		for candidate, text := range queryTexts {
			if text == value {
				id = candidate
			}
		}
	}
	if f.override != nil {
		if out, err, handled := f.override(id, vars); handled {
			return []byte(out), err
		}
	}
	out, err := json.Marshal(object{"data": f.answer(id, vars)})
	if err != nil {
		f.t.Fatal(err)
	}
	return out, nil
}

func (f *fakeGitHub) answer(id queryID, vars map[string]string) object {
	f.t.Helper()
	after := vars["after"]
	if nodeID, ok := vars["id"]; ok {
		c, ok := f.nested[nodeID+"/"+strconv.Itoa(int(id))]
		if !ok {
			f.t.Fatalf("no connection of query %d for node %q", id, nodeID)
		}
		return object{"node": object{"page": f.page(c.collection, c.nodes, after)}}
	}
	if repo := vars["owner"] + "/" + vars["name"]; !strings.EqualFold(repo, testRepo) {
		f.t.Fatalf("query %d reads the repository %q", id, repo)
	}
	if id == queryPRList {
		return object{"repository": object{
			"nameWithOwner": testRepo, "owner": object{"login": f.owner}, "page": f.page(collectionPRs, f.prs, after),
		}}
	}
	number, err := strconv.Atoi(vars["number"])
	if err != nil {
		f.t.Fatal(err)
	}
	pull, ok := f.pulls[number]
	if !ok {
		f.t.Fatalf("material of PR %d was read", number)
	}
	var answer object
	switch id {
	case queryBody:
		answer = object{"body": pull.body}
	case queryFiles:
		answer = object{"page": f.page(collectionFiles, pull.files, after)}
	case queryCommits:
		answer = object{"page": f.page(collectionCommits, pull.commits, after)}
	case queryThreads:
		answer = object{"page": f.page(collectionThreads, pull.threads, after)}
	case queryComments:
		answer = object{"page": f.page(collectionComments, pull.comments, after)}
	case queryReviews:
		answer = object{"page": f.page(collectionReviews, pull.reviews, after)}
	default:
		f.t.Fatalf("query %d has no answer", id)
	}
	return object{"repository": object{"pullRequest": answer}}
}

// page returns the page of a connection that starts at the cursor after.
func (f *fakeGitHub) page(collection string, nodes []any, after string) object {
	f.t.Helper()
	start := 0
	if after != "" {
		var err error
		if start, err = strconv.Atoi(after); err != nil {
			f.t.Fatal(err)
		}
	}
	end := min(start+f.pageSize, len(nodes))
	return object{
		"totalCount": len(nodes) + f.skew[collection],
		"pageInfo":   object{"hasNextPage": end < len(nodes), "endCursor": strconv.Itoa(end)},
		"nodes":      append([]any{}, nodes[start:end]...),
	}
}

// nest returns the first page of a connection inside the node nodeID, whose
// other pages the query id reads.
func (f *fakeGitHub) nest(nodeID string, id queryID, collection string, nodes ...any) object {
	f.nested[nodeID+"/"+strconv.Itoa(int(id))] = fakeConnection{collection: collection, nodes: nodes}
	return f.page(collection, nodes, "")
}

func user(login string) object { return object{"__typename": "User", "login": login} }
func bot(login string) object  { return object{"__typename": "Bot", "login": login} }

// addPR adds a PR by author to the list and returns its empty material, which
// a test that expects no read of it removes from f.pulls.
func (f *fakeGitHub) addPR(number int, author any, crossRepo bool) *fakePull {
	f.prs = append(f.prs, object{
		"number": number, "title": fmt.Sprintf("feat(0001): change %d", number), "author": author, "isCrossRepository": crossRepo,
		"createdAt": "2026-01-10T00:00:00Z", "mergedAt": "2026-01-11T00:00:00Z",
		"mergeCommit": object{"oid": testOID}, "headRefName": "topic",
	})
	pull := &fakePull{}
	f.pulls[number] = pull
	return pull
}

// addFullPR adds a PR whose every collection has three nodes, one more than a
// page. Every body the owner or a reviewer wrote holds the word "kept".
func (f *fakeGitHub) addFullPR(number int) *fakePull {
	pull := f.addPR(number, user(testOwner), false)
	pull.body = "kept-pr-body"
	for i := range 3 {
		id := func(kind string) string { return fmt.Sprintf("%s-%d-%d", kind, number, i) }
		pull.files = append(pull.files, object{"path": id("file"), "changeType": "ADDED"})
		pull.reviews = append(pull.reviews, object{
			"id": id("review"), "author": bot("coderabbitai"), "submittedAt": "2026-01-10T02:00:00Z",
			"state": "COMMENTED", "commit": object{"oid": testOID}, "body": strings.Repeat("dropped-review-body", i),
		})
		run := object{
			"name": "CodeRabbit", "status": "COMPLETED", "conclusion": "SUCCESS", "title": "Finished",
			"startedAt": "2026-01-10T01:00:00Z", "completedAt": "2026-01-10T01:05:00Z",
		}
		suite := func(slug string, n int) object {
			suiteID := id(fmt.Sprintf("suite%d", n))
			return object{"id": suiteID, "app": object{"slug": slug}, "checkRuns": f.nest(suiteID, queryCheckRuns, collectionCheckRuns, run, run, run)}
		}
		pull.commits = append(pull.commits, object{"commit": object{
			"id": id("commit"), "oid": strings.Repeat(strconv.Itoa(i), len(testOID)),
			"committedDate": "2026-01-10T00:30:00Z", "message": "kept-commit-message",
			"checkSuites": f.nest(id("commit"), queryCheckSuites, collectionCheckSuites,
				object{"id": id("other"), "app": nil}, suite("github-actions", 1), suite(reviewCheckApp, 2)),
		}})
		comment := object{
			"author": user(testOwner), "createdAt": "2026-01-10T02:00:00Z", "body": "kept-thread-body",
			"pullRequestReview": object{"id": id("review")},
		}
		first, second, third := cloneWith(comment, "id", id("tc1")), cloneWith(comment, "id", id("tc2")), cloneWith(comment, "id", id("tc3"))
		first["author"] = bot("sourcery-ai")
		pull.threads = append(pull.threads, object{
			"id": id("thread"), "isResolved": true, "path": id("file"),
			"line": nil, "startLine": nil, "originalLine": 9, "originalStartLine": 7,
			"comments": f.nest(id("thread"), queryThreadComments, collectionThreadComments, first, second, third),
		})
		edit := object{"editedAt": "2026-01-10T04:00:00Z"}
		pull.comments = append(pull.comments, object{
			"id": id("comment"), "author": user(testOwner), "createdAt": "2026-01-10T03:00:00Z",
			"updatedAt": "2026-01-10T04:00:00Z", "lastEditedAt": "2026-01-10T04:00:00Z", "body": "kept-comment-body",
			"userContentEdits": f.nest(id("comment"), queryCommentEdits, collectionCommentEdits, edit, edit, edit),
		})
	}
	return pull
}

// cloneWith returns a copy of o with one member set.
func cloneWith(o object, key string, value any) object {
	c := object{key: value}
	for k, v := range o {
		if k != key {
			c[k] = v
		}
	}
	return c
}

// fetchArgs is a valid fetch command line that writes to out.
func fetchArgs(out string) []string {
	return []string{"fetch", "--repo", testRepo, "--since", testSince, "--out", out}
}

// newStore fetches from f into a new store and returns its directory.
func newStore(t *testing.T, repo string, f *fakeGitHub) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "store")
	if r := runTally(t, repo, f, fetchArgs(dir)...); r.code != exitOK {
		t.Fatalf("fetch: exit %d: %s", r.code, r.stderr)
	}
	return dir
}

// fileNames returns the names in dir, sorted.
func fileNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names
}

// readAllFiles returns the content of every file of dir, joined.
func readAllFiles(t *testing.T, dir string) string {
	t.Helper()
	var all strings.Builder
	for _, name := range fileNames(t, dir) {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		all.Write(data)
	}
	return all.String()
}
