//go:build test

package chief

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/fixprguard"
)

// threadsAnswer returns one page of the thread read's answer: the nodes JSON
// and the pageInfo JSON inside the accepted frame.
func threadsAnswer(nodes, pageInfo string) string {
	return `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":` + nodes + `,"pageInfo":` + pageInfo + `}}}}}`
}

// threadNodes returns a nodes array with one node per resolution.
func threadNodes(resolved ...bool) string {
	nodes := make([]string, len(resolved))
	for i, r := range resolved {
		nodes[i] = fmt.Sprintf(`{"isResolved":%t}`, r)
	}
	return "[" + strings.Join(nodes, ",") + "]"
}

// lastPage and nextPage are pageInfo members of the last page and of a page
// followed by the page at cursor.
const lastPage = `{"hasNextPage":false,"endCursor":null}`

func nextPage(cursor string) string {
	return fmt.Sprintf(`{"hasNextPage":true,"endCursor":%q}`, cursor)
}

// prNumber returns the PR number s, failing the test when it does not parse.
func prNumber(t *testing.T, s string) fixprguard.PRNumber {
	t.Helper()
	pr, err := fixprguard.ParsePRNumber(s)
	if err != nil {
		t.Fatal(err)
	}
	return pr
}

func TestParseThreadsPageAccepts(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		answer string
		want   threadsPage
	}{
		"no threads": {threadsAnswer("[]", lastPage), threadsPage{}},
		"resolved and unresolved threads are told apart": {
			threadsAnswer(threadNodes(false, true, false), lastPage), threadsPage{unresolved: 2},
		},
		"the last page may carry its cursor as a string": {
			threadsAnswer(threadNodes(false), `{"hasNextPage":false,"endCursor":"Y3Vyc29y"}`), threadsPage{unresolved: 1},
		},
		"a page followed by another carries the cursor": {
			threadsAnswer(threadNodes(true, false), nextPage("Y3Vyc29yOjE=")), threadsPage{unresolved: 1, hasNext: true, cursor: "Y3Vyc29yOjE="},
		},
		"a cursor of exactly 1 KiB": {
			threadsAnswer(threadNodes(false), nextPage(strings.Repeat("a", threadsCursorMax))),
			threadsPage{unresolved: 1, hasNext: true, cursor: strings.Repeat("a", threadsCursorMax)},
		},
		"a full page of 100 threads": {
			threadsAnswer(threadNodes(slices.Repeat([]bool{false}, threadsNodesMax)...), lastPage), threadsPage{unresolved: threadsNodesMax},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := parseThreadsPage([]byte(tc.answer))
			if err != nil || got != tc.want {
				t.Errorf("parseThreadsPage = %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
}

// TestParseThreadsPageRejects covers every shape the answer is rejected for:
// each is unreadable (errGHOutput), never repaired or read in part.
func TestParseThreadsPageRejects(t *testing.T) {
	t.Parallel()
	ok := threadNodes(false)
	for name, answer := range map[string]string{
		"an errors member":                 `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[],"pageInfo":` + lastPage + `}}}},"errors":[{"type":"X"}]}`,
		"a null pull request":              `{"data":{"repository":{"pullRequest":null}}}`,
		"a null repository":                `{"data":{"repository":null}}`,
		"no data":                          `{}`,
		"a member the query did not ask":   threadsAnswer(`[{"isResolved":false,"author":{"login":"x"}}]`, lastPage),
		"another member of reviewThreads":  `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[],"totalCount":1,"pageInfo":` + lastPage + `}}}}}`,
		"another member of pageInfo":       threadsAnswer(ok, `{"hasNextPage":false,"endCursor":null,"startCursor":null}`),
		"a repeated resolution":            threadsAnswer(`[{"isResolved":false,"isResolved":true}]`, lastPage),
		"a repeated nodes member":          `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[],"nodes":[],"pageInfo":` + lastPage + `}}}}}`,
		"a missing resolution":             threadsAnswer(`[{}]`, lastPage),
		"a null resolution":                threadsAnswer(`[{"isResolved":null}]`, lastPage),
		"a resolution that is a string":    threadsAnswer(`[{"isResolved":"false"}]`, lastPage),
		"a node that is not an object":     threadsAnswer(`[false]`, lastPage),
		"nodes that are not an array":      threadsAnswer(`{}`, lastPage),
		"null nodes":                       threadsAnswer(`null`, lastPage),
		"missing nodes":                    `{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":` + lastPage + `}}}}}`,
		"missing pageInfo":                 `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[]}}}}}`,
		"a page flag that is a number":     threadsAnswer(ok, `{"hasNextPage":1,"endCursor":null}`),
		"a null page flag":                 threadsAnswer(ok, `{"hasNextPage":null,"endCursor":null}`),
		"a missing page flag":              threadsAnswer(ok, `{"endCursor":null}`),
		"a missing cursor":                 threadsAnswer(ok, `{"hasNextPage":false}`),
		"a last-page cursor of a number":   threadsAnswer(ok, `{"hasNextPage":false,"endCursor":1}`),
		"a null cursor before a next page": threadsAnswer(ok, `{"hasNextPage":true,"endCursor":null}`),
		"an empty cursor":                  threadsAnswer(ok, nextPage("")),
		"a cursor with a space":            threadsAnswer(ok, nextPage("a b")),
		"a cursor with a newline":          threadsAnswer(ok, nextPage("a\nb")),
		"a cursor that is not ASCII":       threadsAnswer(ok, nextPage("caf\u00e9")),
		// Written as a JSON escape: nextPage's %q would write \x7f, which
		// the JSON reading rejects before the cursor's form is checked.
		"a cursor with DEL":               threadsAnswer(ok, `{"hasNextPage":true,"endCursor":"a\u007fb"}`),
		"a cursor longer than 1 KiB":      threadsAnswer(ok, nextPage(strings.Repeat("a", threadsCursorMax+1))),
		"more than 100 threads on a page": threadsAnswer(threadNodes(slices.Repeat([]bool{true}, threadsNodesMax+1)...), lastPage),
		"trailing data":                   threadsAnswer(ok, lastPage) + `{}`,
		// The last page's cursor is not checked for its form (the accepted
		// row "the last page may carry its cursor as a string"), so only the
		// JSON reading can reject these two.
		"invalid UTF-8":                threadsAnswer(ok, `{"hasNextPage":false,"endCursor":"a`+"\xff"+`"}`),
		"an unpaired surrogate escape": threadsAnswer(ok, `{"hasNextPage":false,"endCursor":"\ud800"}`),
		"an array at the top":          `[]`,
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := parseThreadsPage([]byte(answer)); !errors.Is(err, errGHOutput) {
				t.Errorf("parseThreadsPage = %+v, %v, want errGHOutput", got, err)
			}
		})
	}
}

// TestParseThreadsPageSizeLimit checks the cap on one page: an answer one byte
// over it is rejected although its shape is accepted, and one at the cap is
// read.
func TestParseThreadsPageSizeLimit(t *testing.T) {
	t.Parallel()
	frame := threadsAnswer(threadNodes(false), `{"hasNextPage":false,"endCursor":"`+`"}`)
	pad := func(n int) []byte {
		cursor := strings.Repeat("a", n-len(frame))
		return []byte(threadsAnswer(threadNodes(false), `{"hasNextPage":false,"endCursor":"`+cursor+`"}`))
	}
	if got, err := parseThreadsPage(pad(threadsPageMax)); err != nil || got.unresolved != 1 {
		t.Errorf("an answer at the cap: %+v, %v", got, err)
	}
	if _, err := parseThreadsPage(pad(threadsPageMax + 1)); !errors.Is(err, errGHOutput) {
		t.Errorf("an answer over the cap: %v, want errGHOutput", err)
	}
}

// TestReadThreadsPaginationAndLimits checks the read across pages: every
// page is counted, the cursor goes back to gh as a string, and the page
// limit, a repeated or malformed cursor, a page that cannot be read, gh's
// failure, and the time limit leave no count.
func TestReadThreadsPaginationAndLimits(t *testing.T) {
	t.Parallel()
	dir := "/chief/tree"
	pr := prNumber(t, "41")
	line := func(after string) string { return "gh " + strings.Join(threadsArgs(pr, after), " ") }
	setup := func(t *testing.T) (GitReader, *recorder) {
		t.Helper()
		rec := newRecorder(t)
		return NewGitReader(rec.commands([]string{"PATH=/x"})), rec
	}
	t.Run("every page is read and counted", func(t *testing.T) {
		g, rec := setup(t)
		// A cursor that starts with @ would name a file to -F; it is passed
		// with -f, as a string.
		const cursor = "@/etc/passwd"
		rec.reply(line(""), []byte(threadsAnswer(threadNodes(false, true), nextPage(cursor))))
		rec.reply(line(cursor), []byte(threadsAnswer(threadNodes(false, false), lastPage)))
		got, err := g.ReadUnresolvedThreads(t.Context(), dir, pr)
		if err != nil || got != 3 {
			t.Fatalf("ReadUnresolvedThreads = %d, %v, want 3", got, err)
		}
		calls := rec.recorded()
		if len(calls) != 2 {
			t.Fatalf("calls = %d, want 2", len(calls))
		}
		for _, c := range calls {
			if c.dir != dir {
				t.Errorf("gh ran in %q", c.dir)
			}
		}
		if second := calls[1].args; !slices.Equal(second[len(second)-2:], []string{"-f", "after=" + cursor}) {
			t.Errorf("the cursor was passed as %v", second[len(second)-2:])
		}
	})
	t.Run("twenty pages are read", func(t *testing.T) {
		g, rec := setup(t)
		after := ""
		for i := range threadsPagesMax {
			info := lastPage
			if i < threadsPagesMax-1 {
				info = nextPage(fmt.Sprintf("c%d", i))
			}
			rec.reply(line(after), []byte(threadsAnswer(threadNodes(false), info)))
			after = fmt.Sprintf("c%d", i)
		}
		if got, err := g.ReadUnresolvedThreads(t.Context(), dir, pr); err != nil || got != threadsPagesMax {
			t.Errorf("ReadUnresolvedThreads = %d, %v, want %d", got, err, threadsPagesMax)
		}
	})
	t.Run("a twenty-first page is not read", func(t *testing.T) {
		g, rec := setup(t)
		after := ""
		for i := range threadsPagesMax {
			rec.reply(line(after), []byte(threadsAnswer(threadNodes(false), nextPage(fmt.Sprintf("c%d", i)))))
			after = fmt.Sprintf("c%d", i)
		}
		if got, err := g.ReadUnresolvedThreads(t.Context(), dir, pr); !errors.Is(err, errGHOutput) || got != 0 {
			t.Errorf("ReadUnresolvedThreads = %d, %v, want errGHOutput", got, err)
		}
		if n := len(rec.recorded()); n != threadsPagesMax {
			t.Errorf("gh ran %d times, want %d", n, threadsPagesMax)
		}
	})
	t.Run("the same cursor again is not followed", func(t *testing.T) {
		g, rec := setup(t)
		rec.reply(line(""), []byte(threadsAnswer(threadNodes(false), nextPage("c1"))))
		rec.reply(line("c1"), []byte(threadsAnswer(threadNodes(false), nextPage("c1"))))
		if got, err := g.ReadUnresolvedThreads(t.Context(), dir, pr); !errors.Is(err, errGHOutput) || got != 0 {
			t.Errorf("ReadUnresolvedThreads = %d, %v, want errGHOutput", got, err)
		}
		if n := len(rec.recorded()); n != 2 {
			t.Errorf("gh ran %d times, want 2", n)
		}
	})
	t.Run("a malformed cursor is not followed", func(t *testing.T) {
		g, rec := setup(t)
		rec.reply(line(""), []byte(threadsAnswer(threadNodes(false), nextPage("a b"))))
		if got, err := g.ReadUnresolvedThreads(t.Context(), dir, pr); !errors.Is(err, errGHOutput) || got != 0 {
			t.Errorf("ReadUnresolvedThreads = %d, %v, want errGHOutput", got, err)
		}
		if n := len(rec.recorded()); n != 1 {
			t.Errorf("gh ran %d times, want 1", n)
		}
	})
	t.Run("a page that cannot be read discards the earlier pages", func(t *testing.T) {
		g, rec := setup(t)
		rec.reply(line(""), []byte(threadsAnswer(threadNodes(false, false), nextPage("c1"))))
		rec.reply(line("c1"), []byte(threadsAnswer(`[{"isResolved":null}]`, lastPage)))
		if got, err := g.ReadUnresolvedThreads(t.Context(), dir, pr); !errors.Is(err, errGHOutput) || got != 0 {
			t.Errorf("ReadUnresolvedThreads = %d, %v, want errGHOutput", got, err)
		}
	})
	t.Run("a failure of gh is its error", func(t *testing.T) {
		g, rec := setup(t)
		failure := &cmdrunner.ExitError{Code: 1, Stdout: []byte(threadsAnswer("[]", lastPage))}
		rec.reply(line(""), []byte(threadsAnswer(threadNodes(false), nextPage("c1"))))
		rec.fail(line("c1"), failure)
		got, err := g.ReadUnresolvedThreads(t.Context(), dir, pr)
		if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); !ok || exitErr != failure || got != 0 {
			t.Errorf("ReadUnresolvedThreads = %d, %v, want gh's failure", got, err)
		}
	})
	t.Run("the whole read stops at its time limit", func(t *testing.T) {
		calls := 0
		fetch := func(ctx context.Context, _ string) ([]byte, error) {
			calls++
			<-ctx.Done()
			return []byte(threadsAnswer(threadNodes(false), nextPage(fmt.Sprintf("c%d", calls)))), nil
		}
		got, err := readUnresolvedThreads(t.Context(), time.Millisecond, fetch)
		if !errors.Is(err, context.DeadlineExceeded) || got != 0 {
			t.Errorf("readUnresolvedThreads = %d, %v, want the time limit", got, err)
		}
		if calls != 1 {
			t.Errorf("fetched %d pages, want 1", calls)
		}
	})
	t.Run("each gh call runs within the whole read's limit", func(t *testing.T) {
		// The limit is shorter than gh's own, so only the read's context
		// can give gh a deadline this close.
		const limit = ghTimeout / 6
		seen := &stubSeen{}
		g := NewGitReader(NewCommands(func(cmdrunner.Options) cmdrunner.Runner {
			return stubRunner{out: []byte(threadsAnswer("[]", lastPage)), seen: seen}
		}, []string{"PATH=/x"}))
		if got, err := g.readUnresolvedThreadsWithin(t.Context(), limit, dir, pr); err != nil || got != 0 {
			t.Fatalf("readUnresolvedThreadsWithin = %d, %v", got, err)
		}
		if seen.limit <= 0 || seen.limit > limit {
			t.Errorf("gh's time limit = %v, want at most %v", seen.limit, limit)
		}
	})
	t.Run("no PR number", func(t *testing.T) {
		g, rec := setup(t)
		if _, err := g.ReadUnresolvedThreads(t.Context(), dir, fixprguard.PRNumber{}); !errors.Is(err, errNoPRNumber) {
			t.Errorf("ReadUnresolvedThreads = %v, want errNoPRNumber", err)
		}
		if calls := rec.recorded(); len(calls) != 0 {
			t.Errorf("gh ran: %v", calls)
		}
	})
}

// TestThreadsOutputContainsOnlyCountAndError checks that nothing of a
// thread but its resolution reaches the result: a page that carries more is
// rejected, and neither the count nor the error carries the text it held.
// There is one row for each place an answer's text can reach an error: a
// member's value and its name on a thread, a resolution of another type, a
// cursor, and a member above the threads.
func TestThreadsOutputContainsOnlyCountAndError(t *testing.T) {
	t.Parallel()
	const marker = "SECRETMARK"
	for name, answer := range map[string]string{
		"an author":        threadsAnswer(`[{"isResolved":false,"author":{"login":"`+marker+`"}}]`, lastPage),
		"a resolution":     threadsAnswer(`[{"isResolved":"`+marker+`"}]`, lastPage),
		"a member name":    threadsAnswer(`[{"isResolved":false,"`+marker+`":1}]`, lastPage),
		"a cursor":         threadsAnswer(`[]`, nextPage(marker+" x")),
		"a top-level body": `{"data":{"repository":{"pullRequest":{"body":"` + marker + `"}}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := readUnresolvedThreads(t.Context(), time.Minute, func(context.Context, string) ([]byte, error) {
				return []byte(answer), nil
			})
			if !errors.Is(err, errGHOutput) || got != 0 {
				t.Fatalf("readUnresolvedThreads = %d, %v, want errGHOutput", got, err)
			}
			// The error's text is the property here: it must not carry what
			// the answer held, so it is searched rather than typed.
			if strings.Contains(err.Error(), marker) {
				t.Errorf("the error carries the answer's text: %v", err)
			}
		})
	}
}

// TestThreadsQueryIsAQuery checks the property that lets the recorder pass
// the thread read as a read, as TestIssueQueryIsAQuery does for the issue
// read.
func TestThreadsQueryIsAQuery(t *testing.T) {
	t.Parallel()
	checkOneQuery(t, threadsQuery)
}

// TestThreadsQueryRequestsOnlyIsResolved pins what the thread read asks GitHub
// for: the path to the threads, each thread's resolution, and the page
// information, and no author, body, path, line, or URL.
func TestThreadsQueryRequestsOnlyIsResolved(t *testing.T) {
	t.Parallel()
	_, selection, found := strings.Cut(threadsQuery, "{")
	if !found {
		t.Fatal("the query has no selection")
	}
	selection = regexp.MustCompile(`\([^)]*\)`).ReplaceAllString(selection, "")
	got := regexp.MustCompile(`[A-Za-z_]+`).FindAllString(selection, -1)
	slices.Sort(got)
	want := []string{"endCursor", "hasNextPage", "isResolved", "nodes", "pageInfo", "pullRequest", "repository", "reviewThreads"}
	if !slices.Equal(got, want) {
		t.Errorf("the query asks for %v, want %v", got, want)
	}
}

// TestRecorderPassesOnlyTheFixedThreadsRead pins the recorder's rule for the
// thread read: only the tool's own shape passes, with the cursor as a
// string after the first page.
func TestRecorderPassesOnlyTheFixedThreadsRead(t *testing.T) {
	t.Parallel()
	pr := prNumber(t, "41")
	for _, good := range [][]string{threadsArgs(pr, ""), threadsArgs(pr, "@c=1")} {
		if !isReadOnly(recordedCall{name: ghProgram, args: good}) {
			t.Fatalf("the tool's own call is not read-only: %v", good)
		}
	}
	first, next := threadsArgs(pr, ""), threadsArgs(pr, "c1")
	numberAt, queryAt := len(graphqlReadPrefix), len(graphqlReadPrefix)+2
	cursorFlagAt, cursorAt := graphqlFixedArgs, graphqlFixedArgs+1
	if longest := threadsArgs(pr, strings.Repeat("a", threadsCursorMax)); !isReadOnly(recordedCall{name: ghProgram, args: longest}) {
		t.Errorf("a cursor of %d bytes is not read-only", threadsCursorMax)
	}
	with := func(good []string, edit func([]string) []string) []string { return edit(slices.Clone(good)) }
	bad := map[string][]string{
		"a mutation":            with(first, func(a []string) []string { a[queryAt] = "query=mutation { resolveReviewThread }"; return a }),
		"another query":         with(first, func(a []string) []string { a[queryAt] += " "; return a }),
		"a cursor read by -F":   with(next, func(a []string) []string { a[cursorFlagAt] = "-F"; return a }),
		"a cursor with a space": with(next, func(a []string) []string { a[cursorAt] = "after=a b"; return a }),
		"an empty cursor":       with(next, func(a []string) []string { a[cursorAt] = "after="; return a }),
		"a cursor with DEL":     with(next, func(a []string) []string { a[cursorAt] = "after=a\x7fb"; return a }),
		"a cursor with a tab":   with(next, func(a []string) []string { a[cursorAt] = "after=a\tb"; return a }),
		"a non-ASCII cursor":    with(next, func(a []string) []string { a[cursorAt] = "after=caf\u00e9"; return a }),
		"a long cursor":         with(next, func(a []string) []string { a[cursorAt] = "after=" + strings.Repeat("a", threadsCursorMax+1); return a }),
		"another variable":      with(next, func(a []string) []string { a[cursorAt] = "before=c1"; return a }),
		"a method":              with(next, func(a []string) []string { return append(a, "-X", "POST") }),
		"a zero number":         with(first, func(a []string) []string { a[numberAt] = "n=0"; return a }),
		"no query":              first[:numberAt+1],
	}
	for name, args := range bad {
		t.Run(name, func(t *testing.T) {
			if isReadOnly(recordedCall{name: ghProgram, args: args}) {
				t.Errorf("the recorder passes %v", args)
			}
		})
	}
}
