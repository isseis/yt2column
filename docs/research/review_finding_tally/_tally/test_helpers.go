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

// testCommitTime is the time of a commit whose time does not matter.
var testCommitTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// testGit runs git in dir for a test's own setup, with a fixed author and time
// and no user configuration, and returns its output.
func testGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	return testGitAt(t, dir, testCommitTime, "", args...)
}

// testGitAt is testGit at another time and with a standard input.
func testGitAt(t *testing.T, dir string, at time.Time, stdin string, args ...string) string {
	t.Helper()
	path, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(stdin)
	date := at.Format(time.RFC3339)
	cmd.Env = append(gitEnv(filepath.Dir(path), dir, t.TempDir()),
		"GIT_AUTHOR_NAME=tester", "GIT_AUTHOR_EMAIL=tester@example.invalid", "GIT_AUTHOR_DATE="+date,
		"GIT_COMMITTER_NAME=tester", "GIT_COMMITTER_EMAIL=tester@example.invalid", "GIT_COMMITTER_DATE="+date,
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
	return runIn(t, environment{dir: dir, gh: gh}, args...)
}

// runIn runs the command line args in env, whose other members it sets.
func runIn(t *testing.T, env environment, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	env.codeDir, env.now, env.stdout, env.stderr = testCodeDir, func() time.Time { return testNow }, &stdout, &stderr
	err := dispatch(context.Background(), env, args)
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

// RunInput implements cmdrunner.InputRunner.
func (f *fakeGitHub) RunInput(ctx context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	return f.Run(ctx, name, args...)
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

// testCodeDir is the directory of the fake code in a fixture's repository.
const testCodeDir = "research/_tally"

// fixture is a repository and a store that meet every condition run checks.
// Every test of run starts from one. All times and texts are fixed, so the
// commit IDs are the same in every run.
type fixture struct {
	t     *testing.T
	repo  string
	store store
	// main is the head of origin/main.
	main string
	// since is the start of the population; "" leaves it to the default.
	since string
	// switchCommit is the commit that split the cross-check roles. Every PR of
	// the fixture is merged after it unless a test changes it.
	switchCommit string
	// data, judgments, leaks, out, and work are the paths run is given.
	data, judgments, leaks, out, work string
	beforeWrite                       func(writeStep, string) error
}

// at returns a time inside the fetched period.
func at(day, hour int) time.Time { return time.Date(2026, 1, day, hour, 0, 0, 0, time.UTC) }

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{
		t: t, repo: newTestRepo(t), since: testSince,
		data: filepath.Join(dir, "store"), judgments: filepath.Join(dir, "judgments.md"), leaks: filepath.Join(dir, "leaks.md"),
		out: filepath.Join(dir, "results"), work: filepath.Join(dir, "work"),
		store: store{Files: map[int]prFile{}, Record: fetchRecord{
			Version: storeVersion, Repo: testRepo, Owner: testOwner, Since: at(1, 0), FetchedAt: testNow, Complete: true,
		}},
	}
	mapping, err := os.ReadFile(filepath.Join("testdata", "context.md"))
	if err != nil {
		t.Fatal(err)
	}
	f.main = f.commit("HEAD", testCommitTime, "docs: add the context", map[string]string{
		contextFile: string(mapping), testCodeDir + "/main.go": "package main\n", testCodeDir + "/main_test.go": "package main\n",
	})
	f.judge()
	f.leak()
	f.setMain(f.main)
	f.switchCommit = f.main
	return f
}

// judge writes a judgment table of rows, each given by its cells.
func (f *fixture) judge(rows ...[]string) {
	f.t.Helper()
	f.write(f.judgments, table(judgmentColumns, rows))
}

// leak writes a leak table of rows, each given by its cells.
func (f *fixture) leak(rows ...[]string) {
	f.t.Helper()
	f.write(f.leaks, table(leakColumns, rows))
}

// leakOf is a row of the leak table.
func leakOf(status LeakStatus, pr string, route LeakRoute, severity Severity, kind JudgedKind, ref string) []string {
	return []string{string(status), "2026-01-20", pr, string(route), string(severity), string(kind), "text", ref}
}

// earlierRow is a row that compares two findings of a PR.
func earlierRow(finding, earlier FindingID, verdict Verdict) []string {
	return []string{rowEarlier, string(finding), string(earlier), string(verdict), "", "", "", "text"}
}

// kindRow is a row that gives the kind of a finding.
func kindRow(finding FindingID, kind JudgedKind, severity Severity) []string {
	return []string{rowKind, string(finding), "", "", string(kind), string(severity), "", "text"}
}

func (f *fixture) write(path, content string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// commit makes an unsigned commit on parent that writes files, "" deleting
// one, and returns its ID.
func (f *fixture) commit(parent string, when time.Time, message string, files map[string]string) string {
	f.t.Helper()
	testGit(f.t, f.repo, "checkout", "--quiet", "--detach", parent)
	for path, content := range files {
		path = filepath.Join(f.repo, filepath.FromSlash(path))
		if content != "" {
			f.write(path, content)
		} else if err := os.Remove(path); err != nil {
			f.t.Fatal(err)
		}
	}
	testGit(f.t, f.repo, "add", "--all")
	testGitAt(f.t, f.repo, when, message, "commit", "--quiet", "--allow-empty", "--no-gpg-sign", "--cleanup=verbatim", "-F", "-")
	return strings.TrimSpace(testGit(f.t, f.repo, "rev-parse", "HEAD"))
}

// setMain moves main, origin/main, and the work tree to id.
func (f *fixture) setMain(id string) {
	f.t.Helper()
	testGit(f.t, f.repo, "checkout", "--quiet", "-B", "main", id)
	testGit(f.t, f.repo, "update-ref", "refs/remotes/origin/main", id)
	f.main = id
}

// squash adds a commit to main as GitHub makes one: signed, here with a
// signature that verifies as nothing.
func (f *fixture) squash(when time.Time, subject string) string {
	f.t.Helper()
	return f.squashTree(when, subject, strings.TrimSpace(testGit(f.t, f.repo, "rev-parse", f.main+"^{tree}")))
}

// squashTree is squash for a commit whose content is tree.
func (f *fixture) squashTree(when time.Time, subject, tree string) string {
	f.t.Helper()
	signer := fmt.Sprintf("tester <tester@example.invalid> %d +0000", when.Unix())
	object := fmt.Sprintf("tree %s\nparent %s\nauthor %s\ncommitter %s\n"+
		"gpgsig -----BEGIN SSH SIGNATURE-----\n U1NIU0lH\n -----END SSH SIGNATURE-----\n\n%s\n",
		tree, f.main, signer, signer, subject)
	id := strings.TrimSpace(testGitAt(f.t, f.repo, when, object, "hash-object", "-t", "commit", "-w", "--stdin"))
	f.setMain(id)
	return id
}

// addPR adds a PR created on day 10 and merged on day 11 with a squash commit,
// and returns its material to fill in. The head of its branch is main until
// addCommit adds a commit.
func (f *fixture) addPR(number int, author actor) *prMaterial {
	f.t.Helper()
	pr := prItem{
		Number: number, Title: fmt.Sprintf("feat(0001): change %d", number), Author: author,
		CreatedAt: at(10, 0), MergedAt: at(11, 0), HeadRef: "topic",
		MergeCommit: f.squash(at(11, 0), fmt.Sprintf("feat(0001): change %d (#%d)", number, number)),
	}
	f.store.PRs = append(f.store.PRs, pr)
	file := prFile{PR: pr, Unexpected: !pr.expected(testOwner)}
	if !file.Unexpected {
		file.Material = &prMaterial{
			Files: []changedFile{}, Commits: []commitItem{}, Threads: []threadItem{}, Comments: []conversation{}, Reviews: []reviewItem{},
		}
	}
	f.store.Files[number] = file
	if !file.Unexpected {
		f.setPullHead(number, f.main)
	}
	return file.Material
}

// land adds a PR of the given title whose squash commit changes files, and
// returns that commit.
func (f *fixture) land(number int, title string, files map[string]string) string {
	f.t.Helper()
	f.addPR(number, owner)
	changed := f.commit(f.main, at(11, 0), title, files)
	tree := strings.TrimSpace(testGit(f.t, f.repo, "rev-parse", changed+"^{tree}"))
	id := f.squashTree(at(11, 0), fmt.Sprintf("%s (#%d)", title, number), tree)
	i := len(f.store.PRs) - 1
	f.store.PRs[i].Title, f.store.PRs[i].MergeCommit = title, id
	file := f.store.Files[number]
	file.PR = f.store.PRs[i]
	f.store.Files[number] = file
	return id
}

// push adds a commit to main that belongs to no PR.
func (f *fixture) push(when time.Time, files map[string]string) string {
	f.t.Helper()
	id := f.commit(f.main, when, "chore: push to main", files)
	f.setMain(id)
	return id
}

// setPullHead moves the ref of the head of PR number's branch to id.
func (f *fixture) setPullHead(number int, id string) {
	f.t.Helper()
	testGit(f.t, f.repo, "update-ref", fmt.Sprintf("refs/tally/pull/%d", number), id)
}

// addCommit adds a commit that changes files to the branch of m's PR.
func (f *fixture) addCommit(m *prMaterial, when time.Time, message string, files map[string]string) string {
	f.t.Helper()
	parent := f.main
	if n := len(m.Commits); n > 0 {
		parent = m.Commits[n-1].OID
	}
	id := f.commit(parent, when, message, files)
	m.Commits = append(m.Commits, commitItem{OID: id, CommittedAt: when, Message: message, CheckRuns: []checkRun{}})
	testGit(f.t, f.repo, "checkout", "--quiet", "main")
	for number, file := range f.store.Files {
		if file.Material == m {
			f.setPullHead(number, id)
		}
	}
	return id
}

// save writes the store.
func (f *fixture) save() {
	f.t.Helper()
	files := map[string]any{recordFile: f.store.Record, listFile: prList{PRs: append([]prItem{}, f.store.PRs...)}}
	for number, file := range f.store.Files {
		files[prFileName(number)] = file
	}
	for name, v := range files {
		data, err := encodeStoreFile(v)
		if err != nil {
			f.t.Fatal(err)
		}
		f.write(filepath.Join(f.data, name), string(data))
	}
}

// args is the command line of run.
func (f *fixture) args() []string {
	args := []string{"run", "--data", f.data, "--judgments", f.judgments, "--leaks", f.leaks, "--out", f.out, "--work", f.work}
	if f.since != "" {
		args = append(args, "--since", f.since)
	}
	return args
}

// run runs tally in dir on the saved store.
func (f *fixture) run(dir string) result {
	f.t.Helper()
	return runIn(f.t, environment{dir: dir, switchCommit: f.switchCommit, gh: newFakeGitHub(f.t), beforeWrite: f.beforeWrite}, f.args()...)
}

// results returns the content of every file of both output directories.
func (f *fixture) results() string {
	f.t.Helper()
	return readAllFiles(f.t, f.out) + readAllFiles(f.t, f.work)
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
