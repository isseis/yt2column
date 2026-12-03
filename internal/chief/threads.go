package chief

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/isseis/yt2column/internal/fixprguard"
	"github.com/isseis/yt2column/internal/strictjson"
)

// threadsQuery is the one question chief asks GitHub about a PR's review
// threads. It is a query, never a mutation, and asks for each thread's
// resolution only: no author, body, path, line, or URL, so none of them can
// reach chief's output.
const threadsQuery = `query($owner: String!, $repo: String!, $n: Int!, $after: String) {
  repository(owner: $owner, name: $repo) {
    pullRequest(number: $n) {
      reviewThreads(first: 100, after: $after) {
        nodes { isResolved }
        pageInfo { hasNextPage endCursor }
      }
    }
  }
}`

// The limits of the thread read. A page of 100 {"isResolved":false} nodes is
// about 2 KiB, so the size limit (the issue read's) rejects only an answer of
// another shape. The page limit is fixprguard's thread limit (20 pages of
// 100): a PR with more threads cannot be handled by /fixpr either. The
// overall limit keeps 20 pages inside chief detail's run and keeps chief send
// from holding the workspace lock for 20 gh time limits.
const (
	threadsPageMax     = issueResponseMax
	threadsNodesMax    = 100
	threadsPagesMax    = 20
	threadsCursorMax   = 1 << 10
	threadsReadTimeout = 60 * time.Second
)

// errNoPRNumber reports a thread read asked for with the zero PR number.
var errNoPRNumber = errors.New("no PR number")

// threadsArgs returns the arguments of the gh call that asks threadsQuery
// about pr, from after when it is not empty. -f passes the cursor as a
// string as it is, since -F would read a value that starts with @ as a file
// and turn digits or true into another type.
func threadsArgs(pr fixprguard.PRNumber, after string) []string {
	args := graphqlArgs(threadsQuery, pr.String())
	if after != "" {
		args = append(args, "-f", "after="+after)
	}
	return args
}

// ReadUnresolvedThreads counts pr's unresolved review threads, with gh run in
// dir (chief's own worktree, so the repository is its remote's). Contract:
// the count is returned only after every page was read in its accepted shape
// within threadsPagesMax pages and threadsReadTimeout; any other answer is an
// error that wraps errGHOutput, a failure of gh is its error, and a count is
// never made from part of the pages. Only each thread's resolution is read,
// whoever wrote it.
func (g GitReader) ReadUnresolvedThreads(ctx context.Context, dir string, pr fixprguard.PRNumber) (int, error) {
	return g.readUnresolvedThreadsWithin(ctx, threadsReadTimeout, dir, pr)
}

// readUnresolvedThreadsWithin is ReadUnresolvedThreads with the overall limit
// given. Contract: each gh call runs under the context the whole read's limit
// derives (readContext), so a slow page cannot outlast the limit.
func (g GitReader) readUnresolvedThreadsWithin(ctx context.Context, limit time.Duration, dir string, pr fixprguard.PRNumber) (int, error) {
	if pr.String() == "0" {
		return 0, errNoPRNumber
	}
	return readUnresolvedThreads(ctx, limit, func(readContext context.Context, after string) ([]byte, error) {
		return g.cmds.gh(readContext, dir, threadsArgs(pr, after)...)
	})
}

// readUnresolvedThreads reads the pages fetch returns, starting from no
// cursor, within limit, and counts the unresolved threads of all of them.
func readUnresolvedThreads(ctx context.Context, limit time.Duration, fetch func(ctx context.Context, after string) ([]byte, error)) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	unresolved, after := 0, ""
	for range threadsPagesMax {
		out, err := fetch(ctx, after)
		if err != nil {
			return 0, err
		}
		page, err := parseThreadsPage(out)
		if err != nil {
			return 0, err
		}
		unresolved += page.unresolved
		if !page.hasNext {
			return unresolved, nil
		}
		if page.cursor == after {
			return 0, fmt.Errorf("%w: the same page cursor came back", errGHOutput)
		}
		if err := ctx.Err(); err != nil {
			return 0, fmt.Errorf("the review threads were not read within %v: %w", limit, err)
		}
		after = page.cursor
	}
	return 0, fmt.Errorf("%w: more than %d pages of review threads", errGHOutput, threadsPagesMax)
}

// threadsPage is what one page of the answer says.
type threadsPage struct {
	unresolved int
	hasNext    bool
	// cursor is the cursor of the next page, set only when hasNext is.
	cursor string
}

// parseThreadsPage reads one answer of threadsQuery. Contract: the answer is
// the one object data.repository.pullRequest.reviewThreads with nodes and
// pageInfo, each object holding exactly the members the query asks for, each
// once; an errors member, a null pull request, a member of another type, or
// an answer larger than threadsPageMax is an error that wraps errGHOutput.
func parseThreadsPage(out []byte) (threadsPage, error) {
	if len(out) > threadsPageMax {
		return threadsPage{}, fmt.Errorf("%w: the answer is larger than %d bytes", errGHOutput, threadsPageMax)
	}
	object, err := strictjson.ParseObject(out)
	if err != nil {
		return threadsPage{}, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	for _, key := range []string{"data", "repository", "pullRequest", "reviewThreads"} {
		if object, err = onlyObjectMember(object, key); err != nil {
			return threadsPage{}, err
		}
	}
	members, err := object.CollectOnly("nodes", "pageInfo")
	if err != nil {
		return threadsPage{}, fmt.Errorf("%w: reviewThreads: %w", errGHOutput, err)
	}
	unresolved, err := countUnresolved(members)
	if err != nil {
		return threadsPage{}, err
	}
	page, err := parsePageInfo(members)
	if err != nil {
		return threadsPage{}, err
	}
	page.unresolved = unresolved
	return page, nil
}

// onlyObjectMember reads object, which must hold the one member key and no
// other, and returns that member as an object (never null).
func onlyObjectMember(object strictjson.Object, key string) (strictjson.Object, error) {
	members, err := object.CollectOnly(key)
	if err != nil {
		return strictjson.Object{}, fmt.Errorf("%w: %s: %w", errGHOutput, key, err)
	}
	return requiredObjectMember(members, key)
}

// countUnresolved counts the nodes whose isResolved is false.
func countUnresolved(members map[string]strictjson.Value) (int, error) {
	value, err := strictjson.Required(members, "nodes")
	if err != nil {
		return 0, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	nodes, err := value.AsArray()
	if err != nil {
		return 0, fmt.Errorf("%w: nodes: %w", errGHOutput, err)
	}
	if len(nodes) > threadsNodesMax {
		return 0, fmt.Errorf("%w: more than %d threads on a page", errGHOutput, threadsNodesMax)
	}
	unresolved := 0
	for i, node := range nodes {
		object, err := node.AsObject()
		if err != nil {
			return 0, fmt.Errorf("%w: thread %d: %w", errGHOutput, i, err)
		}
		fields, err := object.CollectOnly("isResolved")
		if err != nil {
			return 0, fmt.Errorf("%w: thread %d: %w", errGHOutput, i, err)
		}
		resolvedValue, err := strictjson.Required(fields, "isResolved")
		if err != nil {
			return 0, fmt.Errorf("%w: thread %d: %w", errGHOutput, i, err)
		}
		resolved, err := resolvedValue.AsBool()
		if err != nil {
			return 0, fmt.Errorf("%w: thread %d isResolved: %w", errGHOutput, i, err)
		}
		if !resolved {
			unresolved++
		}
	}
	return unresolved, nil
}

// parsePageInfo reads pageInfo. Contract: hasNextPage is a boolean; when it
// is true, endCursor is a cursor of the accepted form (validCursor), and when
// it is false, endCursor is null or a string, which is not used.
func parsePageInfo(members map[string]strictjson.Value) (threadsPage, error) {
	value, err := strictjson.Required(members, "pageInfo")
	if err != nil {
		return threadsPage{}, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	info, err := value.AsObject()
	if err != nil {
		return threadsPage{}, fmt.Errorf("%w: pageInfo: %w", errGHOutput, err)
	}
	fields, err := info.CollectOnly("hasNextPage", "endCursor")
	if err != nil {
		return threadsPage{}, fmt.Errorf("%w: pageInfo: %w", errGHOutput, err)
	}
	nextValue, err := strictjson.Required(fields, "hasNextPage")
	if err != nil {
		return threadsPage{}, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	hasNext, err := nextValue.AsBool()
	if err != nil {
		return threadsPage{}, fmt.Errorf("%w: hasNextPage: %w", errGHOutput, err)
	}
	cursorValue, err := strictjson.Required(fields, "endCursor")
	if err != nil {
		return threadsPage{}, fmt.Errorf("%w: %w", errGHOutput, err)
	}
	if !hasNext {
		if cursorValue.IsNull() {
			return threadsPage{}, nil
		}
		if _, err := cursorValue.AsString(); err != nil {
			return threadsPage{}, fmt.Errorf("%w: endCursor: %w", errGHOutput, err)
		}
		return threadsPage{}, nil
	}
	cursor, err := cursorValue.AsString()
	if err != nil {
		return threadsPage{}, fmt.Errorf("%w: endCursor: %w", errGHOutput, err)
	}
	if !validCursor(cursor) {
		return threadsPage{}, fmt.Errorf("%w: a page cursor of another form", errGHOutput)
	}
	return threadsPage{hasNext: true, cursor: cursor}, nil
}

// validCursor reports whether cursor may be passed back to gh: 1 to
// threadsCursorMax bytes of printable ASCII without a space. The cursor is
// GitHub's, so it is untrusted; -f keeps gh from reading it as anything but a
// string, and this form keeps it to one plain argument.
func validCursor(cursor string) bool {
	if cursor == "" || len(cursor) > threadsCursorMax {
		return false
	}
	for i := range len(cursor) {
		if cursor[i] <= ' ' || cursor[i] > '~' {
			return false
		}
	}
	return true
}
