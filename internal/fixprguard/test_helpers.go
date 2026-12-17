//go:build test

package fixprguard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/cmdrunner/testutil"
)

const (
	testOwner    = "isseis"
	testRepoName = "yt2column"
	testPR       = "42"
	testReviewer = "coderabbitai"
	// testSecondReviewer is the second automated reviewer of the tests that
	// pass two names; newTestGitHub does not trust it.
	testSecondReviewer = "second-reviewer-bot"
	testTime           = "2026-10-21T00:00:00Z"
	testLaterAt        = "2026-10-21T01:00:00Z"

	nodesKey = "nodes"

	// ghExitFailure is the exit code gh uses for a failed request.
	ghExitFailure = 1

	sameRepositoryHead = `{"isCrossRepository":false,"headRepository":{"id":"R_1","name":"yt2column"},"headRepositoryOwner":{"id":"U_1","login":"isseis"}}`
	repositoryView     = `{"nameWithOwner":"isseis/yt2column"}`
)

// testComment scripts one comment of a GitHub response. kind is the author's
// __typename; noAuthor writes author: null; omitKind and omitLogin leave the
// member out. edited is the lastEditedAt value, null when empty.
type testComment struct {
	id        int64
	kind      string
	login     string
	noAuthor  bool
	omitKind  bool
	omitLogin bool
	created   string
	updated   string
	edited    string
	body      string
}

func userComment(id int64, login string) testComment {
	return testComment{id: id, kind: typenameUser, login: login}
}

func botComment(id int64, login string) testComment {
	return testComment{id: id, kind: typenameBot, login: login}
}

// reviewerComment is a comment by the trusted reviewer bot, which needs no
// permission lookup.
func reviewerComment(id int64) testComment {
	return botComment(id, testReviewer)
}

// testThread scripts one review thread; more sets the comments' hasNextPage.
type testThread struct {
	id       string
	resolved bool
	comments []testComment
	more     bool
}

func testThreadID(n int) string { return "PRRT_t" + strconv.Itoa(n) }

func testCommentURL(id int64) string {
	return "https://github.com/isseis/yt2column/pull/42#discussion_r" + strconv.FormatInt(id, 10)
}

func (c testComment) json(withBody bool) map[string]any {
	node := map[string]any{
		keyDatabaseID:  c.id,
		keyURL:         testCommentURL(c.id),
		"path":         "internal/fixprguard/github.go",
		"line":         1,
		"createdAt":    testTime,
		"updatedAt":    testTime,
		"lastEditedAt": nil,
	}
	if c.created != "" {
		node["createdAt"] = c.created
	}
	if c.updated != "" {
		node["updatedAt"] = c.updated
	}
	if c.edited != "" {
		node["lastEditedAt"] = c.edited
	}
	if c.noAuthor {
		node["author"] = nil
	} else {
		a := map[string]any{}
		if !c.omitKind {
			a["__typename"] = c.kind
		}
		if !c.omitLogin {
			a["login"] = c.login
		}
		node["author"] = a
	}
	if withBody {
		node["body"] = c.body
	}
	return node
}

func (th testThread) json(withBody bool) map[string]any {
	comments := make([]any, 0, len(th.comments))
	for _, c := range th.comments {
		comments = append(comments, c.json(withBody))
	}
	return map[string]any{
		"id":         th.id,
		"isResolved": th.resolved,
		"comments": map[string]any{
			keyPageInfo: map[string]any{keyHasNextPage: th.more},
			nodesKey:    comments,
		},
	}
}

func mustJSON(t testing.TB, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("encode test response: %v", err)
	}
	return string(data)
}

// stageOneResponse is one stage-one page holding threads.
func stageOneResponse(t testing.TB, threads []testThread, hasNextPage bool, cursor string) string {
	t.Helper()
	nodes := make([]any, 0, len(threads))
	for _, th := range threads {
		nodes = append(nodes, th.json(false))
	}
	pageInfo := map[string]any{keyHasNextPage: hasNextPage, "endCursor": nil}
	if cursor != "" {
		pageInfo["endCursor"] = cursor
	}
	return mustJSON(t, map[string]any{keyData: map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
		"reviewThreads": map[string]any{keyPageInfo: pageInfo, nodesKey: nodes},
	}}}})
}

// stageTwoResponse is a stage-two response holding threads with bodies.
func stageTwoResponse(t testing.TB, threads ...testThread) string {
	t.Helper()
	nodes := make([]any, 0, len(threads))
	for _, th := range threads {
		nodes = append(nodes, th.json(true))
	}
	return mustJSON(t, map[string]any{keyData: map[string]any{nodesKey: nodes}})
}

// permissionResponse is gh api --include output for a successful lookup.
func permissionResponse(role string) string {
	return "HTTP/2.0 200 OK\r\nContent-Type: application/json; charset=utf-8\r\n\r\n" +
		`{"permission":"read","role_name":"` + role + `","user":{"login":"x"}}`
}

// permissionFailure is the error gh api --include returns for an HTTP status.
func permissionFailure(status int) error {
	return &cmdrunner.ExitError{
		Code:   ghExitFailure,
		Stdout: fmt.Appendf(nil, "HTTP/2.0 %d Error\r\nContent-Type: application/json\r\n\r\n{\"message\":\"x\"}", status),
		Stderr: []byte("gh: request failed"),
	}
}

// prViewStep is a gh pr view call on the test PR that reads fields.
func prViewStep(fields, out string, err error) cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{Name: "gh", Args: []string{"pr", "view", testPR, "--json", fields}, Out: out, Err: err}
}

// includeStep is a gh api --include call on a path of the test repository.
func includeStep(path, out string, err error) cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{
		Name: "gh",
		Args: []string{ghAPI, "--include", "repos/" + testOwner + "/" + testRepoName + "/" + path},
		Out:  out,
		Err:  err,
	}
}

func headStep(out string) cmdrunnertestutil.Step {
	return prViewStep("isCrossRepository,headRepository,headRepositoryOwner", out, nil)
}

func repoStep() cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{Name: "gh", Args: []string{"repo", "view", "--json", "nameWithOwner"}, Out: repositoryView}
}

func graphqlStep(out string) cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{Name: "gh", Args: []string{"api", "graphql", "--input", "-"}, Out: out}
}

func permissionStep(login, out string, err error) cmdrunnertestutil.Step {
	return includeStep("collaborators/"+login+"/permission", out, err)
}

// roleStep is a successful permission lookup returning role.
func roleStep(login, role string) cmdrunnertestutil.Step {
	return permissionStep(login, permissionResponse(role), nil)
}

// includedOutput is gh api --include output in the shape gh prints: the status
// line ending in "\n", each header line ending in "\r\n", an empty "\r\n"
// line, and the body as sent, with no newline added.
func includedOutput(status int, headers []string, body string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "HTTP/2.0 %d %s\n", status, http.StatusText(status))
	for _, h := range headers {
		b.WriteString(h + "\r\n")
	}
	b.WriteString("\r\n")
	b.WriteString(body)
	return b.String()
}

// createdAtStep is the gh pr view call that reads the PR's createdAt.
func createdAtStep(out string, err error) cmdrunnertestutil.Step {
	return prViewStep(createdAtMember, out, err)
}

// interactionLimitsStep is the gh api call that reads the interaction limits.
func interactionLimitsStep(out string, err error) cmdrunnertestutil.Step {
	return includeStep("interaction-limits", out, err)
}

// newTestGitHub returns a GitHub over a fake that expects exactly steps, with
// the test reviewer as the only reviewer.
func newTestGitHub(t *testing.T, steps ...cmdrunnertestutil.Step) (*GitHub, *cmdrunnertestutil.Fake) {
	t.Helper()
	return newTestGitHubWith(t, []string{testReviewer}, steps...)
}

// newTestGitHubSmallCap is newTestGitHub on a GitHub whose response cap is
// testResponseCap, for a row that checks a response over the cap. The cap is
// set right after the GitHub is made, before any read.
func newTestGitHubSmallCap(t *testing.T, steps ...cmdrunnertestutil.Step) (*GitHub, *cmdrunnertestutil.Fake) {
	t.Helper()
	g, fake := newTestGitHub(t, steps...)
	if err := g.setResponseCap(testResponseCap); err != nil {
		t.Fatalf("setResponseCap: %v", err)
	}
	return g, fake
}

// newTestGitHubWith is newTestGitHub with the given reviewer names.
func newTestGitHubWith(t *testing.T, reviewers []string, steps ...cmdrunnertestutil.Step) (*GitHub, *cmdrunnertestutil.Fake) {
	t.Helper()
	fake := cmdrunnertestutil.New(t, steps...)
	g, err := NewGitHub(fake, mustReviewers(t, reviewers...))
	if err != nil {
		t.Fatalf("NewGitHub: %v", err)
	}
	return g, fake
}

// testResponseCap is the small response cap the boundary tests set, so they
// build inputs of this size instead of maxResponseBytes (16 MiB).
const testResponseCap = 256 << 10

// setResponseCap sets the response cap of g for a test. It accepts 1 through
// maxResponseBytes; any other value returns an error wrapping ErrInvalidInput
// and leaves the cap unchanged. Call it before the first read on g: a read
// that runs in other goroutines would race with the write.
func (g *GitHub) setResponseCap(n int) error {
	if n < 1 || n > maxResponseBytes {
		return fmt.Errorf("%w: response cap %d is outside 1..%d", ErrInvalidInput, n, maxResponseBytes)
	}
	g.responseCap = n
	return nil
}

// bothReviewers is the two-name list of the tests that trust both reviewers.
var bothReviewers = []string{testReviewer, testSecondReviewer}

func mustReviewers(t testing.TB, names ...string) Reviewers {
	t.Helper()
	r, err := ParseReviewers(names)
	if err != nil {
		t.Fatalf("ParseReviewers(%q): %v", names, err)
	}
	return r
}

func mustLogin(t testing.TB, s string) Login {
	t.Helper()
	login, err := ParseLogin(s)
	if err != nil {
		t.Fatalf("ParseLogin(%q): %v", s, err)
	}
	return login
}

func mustPR(t testing.TB) PRNumber {
	t.Helper()
	pr, err := ParsePRNumber(testPR)
	if err != nil {
		t.Fatalf("ParsePRNumber: %v", err)
	}
	return pr
}

// testFingerprint is the fingerprint the tool computes for th, the value a user
// is shown and names the thread with.
func testFingerprint(t testing.TB, th testThread) Fingerprint {
	t.Helper()
	parsed, err := parseThreadPage([]byte(stageOneResponse(t, []testThread{th}, false, "")), maxResponseBytes)
	if err != nil || len(parsed.threads) != 1 {
		t.Fatalf("parse test thread: %v", err)
	}
	return fingerprint(parsed.threads[0])
}

// requestVariables decodes the variables of the GraphQL request a fake call
// received on standard input.
func requestVariables(t testing.TB, stdin []byte) map[string]any {
	t.Helper()
	var request struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if err := json.Unmarshal(stdin, &request); err != nil {
		t.Fatalf("decode GraphQL request: %v", err)
	}
	return request.Variables
}
