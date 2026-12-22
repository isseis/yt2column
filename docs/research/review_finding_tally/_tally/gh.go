package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"unicode/utf8"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// queryID names one of the fixed GraphQL queries. gh is called with these
// queries only; all of them read.
type queryID int

const (
	queryPRList queryID = iota + 1
	queryBody
	queryFiles
	queryCommits
	queryCheckSuites
	queryCheckRuns
	queryThreads
	queryThreadComments
	queryComments
	queryCommentEdits
	queryReviews
)

// Parts the queries share. "page" is an alias, so every paged query answers
// with its connection under the same name.
const (
	pageInfoFields = `totalCount pageInfo { hasNextPage endCursor }`
	authorFields   = `author { __typename login }`

	checkRunsPage = `checkRuns(first: 20, after: $after, filterBy: {checkType: ALL}) {
  ` + pageInfoFields + `
  nodes { name status conclusion title startedAt completedAt }
}`
	checkRunsFirst = `checkRuns(first: 20, filterBy: {checkType: ALL}) {
  ` + pageInfoFields + `
  nodes { name status conclusion title startedAt completedAt }
}`
	checkSuiteFields = pageInfoFields + ` nodes { id app { slug } ` + checkRunsFirst + ` }`

	threadCommentFields = pageInfoFields + ` nodes { id ` + authorFields + ` createdAt body pullRequestReview { id } }`
	editFields          = pageInfoFields + ` nodes { editedAt }`

	pullRequestHead = `query($owner: String!, $name: String!, $number: Int!, $after: String) {
  repository(owner: $owner, name: $name) { pullRequest(number: $number) { page: `
	pullRequestTail = ` } } }`
	nodeHead        = `query($id: ID!, $after: String) { node(id: $id) { ... on `
	nodeTail        = ` } } }`
)

// queryTexts holds the text of every query.
var queryTexts = map[queryID]string{
	queryPRList: `query($owner: String!, $name: String!, $after: String) {
  repository(owner: $owner, name: $name) {
    nameWithOwner
    owner { login }
    page: pullRequests(states: [MERGED], baseRefName: "main", first: 100, after: $after, orderBy: {field: CREATED_AT, direction: ASC}) {
      ` + pageInfoFields + `
      nodes { number title ` + authorFields + ` isCrossRepository createdAt mergedAt mergeCommit { oid } headRefName }
    }
  }
}`,
	queryBody: `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) { pullRequest(number: $number) { body } }
}`,
	queryFiles: pullRequestHead + `files(first: 100, after: $after) { ` + pageInfoFields + ` nodes { path changeType } }` + pullRequestTail,
	queryCommits: pullRequestHead + `commits(first: 25, after: $after) { ` + pageInfoFields + `
  nodes { commit { id oid committedDate message checkSuites(first: 10) { ` + checkSuiteFields + ` } } } }` + pullRequestTail,
	queryCheckSuites: nodeHead + `Commit { page: checkSuites(first: 10, after: $after) { ` + checkSuiteFields + ` }` + nodeTail,
	queryCheckRuns:   nodeHead + `CheckSuite { page: ` + checkRunsPage + nodeTail,
	queryThreads: pullRequestHead + `reviewThreads(first: 50, after: $after) { ` + pageInfoFields + `
  nodes { id isResolved path line startLine originalLine originalStartLine
    comments(first: 50) { ` + threadCommentFields + ` } } }` + pullRequestTail,
	queryThreadComments: nodeHead + `PullRequestReviewThread { page: comments(first: 50, after: $after) { ` + threadCommentFields + ` }` + nodeTail,
	queryComments: pullRequestHead + `comments(first: 50, after: $after) { ` + pageInfoFields + `
  nodes { id ` + authorFields + ` createdAt updatedAt lastEditedAt body userContentEdits(first: 50) { ` + editFields + ` } } }` + pullRequestTail,
	queryCommentEdits: nodeHead + `IssueComment { page: userContentEdits(first: 50, after: $after) { ` + editFields + ` }` + nodeTail,
	queryReviews: pullRequestHead + `reviews(first: 100, after: $after) { ` + pageInfoFields + `
  nodes { id ` + authorFields + ` submittedAt state commit { oid } body } }` + pullRequestTail,
}

// ghVar is one variable of a query.
type ghVar struct {
	flag  string
	name  string
	value string
}

// stringVar passes a string with -f, which gh sends as it is. -F would
// replace {owner} and read a value starting with "@" as a file.
func stringVar(name, value string) ghVar { return ghVar{flag: "-f", name: name, value: value} }

// numberVar passes a PR number with -F, which gh sends as an integer. The
// value is unsigned, so it is decimal digits only.
func numberVar(name string, n uint) ghVar {
	return ghVar{flag: "-F", name: name, value: strconv.FormatUint(uint64(n), 10)}
}

// ghClient calls "gh api graphql" and nothing else of gh.
type ghClient struct{ runner cmdrunner.Runner }

// newGHRunner returns the runner of the real gh. gh reads its credentials from
// the environment, so the child inherits all of it.
func newGHRunner() cmdrunner.Runner { return cmdrunner.NewOS(cmdrunner.Options{}) }

// fetchCause is the name of the reason a call failed.
type fetchCause string

const (
	causeRateLimited fetchCause = "rate-limited"
	causeAuth        fetchCause = "auth"
	causeNotFound    fetchCause = "not-found"
	causeOther       fetchCause = "other"
)

// ghExitAuth is gh's exit code for missing credentials ("gh help exit-codes").
const ghExitAuth = 4

// graphQLError is one error of a GraphQL response. Its message is not read.
type graphQLError struct {
	Type string `json:"type"`
}

// graphql runs a query and decodes the response's data member into data. pr is
// the PR the call is for, or 0.
//
// Contract: the call only reads; the host is always github.com, whatever
// GH_HOST says; and a failure's StopError carries no text gh or GitHub wrote.
func (c ghClient) graphql(ctx context.Context, pr int, id queryID, data any, vars ...ghVar) error {
	text, ok := queryTexts[id]
	if !ok {
		return &StopError{Rule: ErrFetchFailed, PR: pr, Cause: string(causeOther)}
	}
	args := []string{"api", "graphql", "--hostname", "github.com", "-f", "query=" + text}
	for _, v := range vars {
		args = append(args, v.flag, v.name+"="+v.value)
	}
	out, err := c.runner.Run(ctx, "gh", args...)
	if err != nil {
		return &StopError{Rule: ErrFetchFailed, PR: pr, Cause: string(failureCause(err))}
	}
	badResponse := &StopError{Rule: ErrBadResponse, PR: pr}
	if !utf8.Valid(out) {
		return badResponse
	}
	var response struct {
		Data   json.RawMessage `json:"data"`
		Errors []graphQLError  `json:"errors"`
	}
	if decodeOne(out, &response) != nil {
		return badResponse
	}
	if len(response.Errors) > 0 {
		return &StopError{Rule: ErrFetchFailed, PR: pr, Cause: string(errorsCause(response.Errors))}
	}
	if len(response.Data) == 0 || json.Unmarshal(response.Data, data) != nil {
		return badResponse
	}
	return nil
}

// failureCause names why a gh call failed, from its exit code and the types of
// the GraphQL errors on its standard output. Standard error is never read.
func failureCause(err error) fetchCause {
	exit, ok := errors.AsType[*cmdrunner.ExitError](err)
	if !ok {
		return causeOther
	}
	if exit.Code == ghExitAuth {
		return causeAuth
	}
	var response struct {
		Errors []graphQLError `json:"errors"`
	}
	if json.Unmarshal(exit.Stdout, &response) != nil {
		return causeOther
	}
	return errorsCause(response.Errors)
}

// errorsCause returns the cause of the first error whose type is known.
func errorsCause(errs []graphQLError) fetchCause {
	for _, e := range errs {
		switch e.Type {
		case "RATE_LIMITED", "RATE_LIMIT":
			return causeRateLimited
		case "FORBIDDEN", "INSUFFICIENT_SCOPES":
			return causeAuth
		case "NOT_FOUND":
			return causeNotFound
		}
	}
	return causeOther
}

// errTrailingData reports bytes after a JSON document.
var errTrailingData = errors.New("data after the JSON document")

// decodeOne decodes the one JSON document data holds.
func decodeOne(data []byte, v any, options ...func(*json.Decoder)) error {
	d := json.NewDecoder(bytes.NewReader(data))
	for _, option := range options {
		option(d)
	}
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return errTrailingData
	}
	return nil
}
