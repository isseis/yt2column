package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// reviewCheckApp is the GitHub App whose check runs are stored.
	reviewCheckApp = "coderabbitai"
	// commitLimit is the number of commits at which GitHub's REST API cuts a
	// PR's commits. Whether totalCount is the count before the cut is not
	// known, so a PR with this many commits stops the fetch.
	commitLimit = 250
	// pageLimit only ends a paging that would never end.
	pageLimit = 1000
	// tempPrefix starts the name of every file still being written.
	tempPrefix = ".tally-tmp-"
	dirMode    = 0o700
	fileMode   = 0o600
)

// Names of the collections whose count is checked.
const (
	collectionPRs            = "pull requests"
	collectionFiles          = "files"
	collectionCommits        = "commits"
	collectionCheckSuites    = "check suites"
	collectionCheckRuns      = "check runs"
	collectionThreads        = "review threads"
	collectionThreadComments = "thread comments"
	collectionComments       = "comments"
	collectionCommentEdits   = "comment edits"
	collectionReviews        = "reviews"
)

// prepareOut checks the directory out names, creates it when it does not
// exist, and returns it as the root of every later write.
//
// Contract: it accepts only a directory that is empty or did not exist, and
// that is not a work tree of the repository or inside one, however out is
// spelled. When it stops, it leaves no directory behind that it created.
func prepareOut(ctx context.Context, git gitClient, out string) (*os.Root, error) {
	trees, err := listWorktrees(ctx, git)
	if err != nil {
		return nil, err
	}
	if out, err = absolute(out); err != nil {
		return nil, err
	}
	if err := checkNewOutside(out, trees); err != nil {
		return nil, err
	}
	created, err := createDir(out, trees)
	if err != nil {
		return nil, err
	}
	root, err := openEmpty(out)
	if err != nil && created {
		_ = os.Remove(out)
	}
	return root, err
}

func openEmpty(dir string) (*os.Root, error) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) > 0 {
		return nil, &StopError{Rule: ErrOutNotEmpty}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, &StopError{Rule: ErrOutWrite}
	}
	return root, nil
}

// absolute returns path from the root. It does not use filepath.Join, which
// would resolve ".." without following the links before it.
func absolute(path string) (string, error) {
	if filepath.IsAbs(path) {
		return path, nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", &StopError{Rule: ErrOutWrite}
	}
	return wd + string(filepath.Separator) + path, nil
}

// createDir creates dir when it does not exist, and reports whether it did. An
// ancestor may have changed since the last check, so dir is checked against
// trees again; a directory it created is removed when it stops.
func createDir(dir string, trees []worktree) (created bool, err error) {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		if os.Mkdir(dir, dirMode) != nil {
			return false, &StopError{Rule: ErrOutWrite}
		}
		created = true
	}
	if err := checkOutside(dir, trees); err != nil {
		if created {
			_ = os.Remove(dir)
		}
		return false, err
	}
	return created, nil
}

// checkNewOutside is checkOutside for a path that may not exist yet.
func checkNewOutside(path string, trees []worktree) error {
	ancestor, err := nearestExisting(path)
	if err != nil {
		return err
	}
	return checkOutside(ancestor, trees)
}

// worktree is the top level of a work tree.
type worktree struct {
	path string
	info fs.FileInfo
}

// listWorktrees returns the work trees of the repository.
func listWorktrees(ctx context.Context, git gitClient) ([]worktree, error) {
	paths, err := git.worktrees(ctx)
	if err != nil {
		return nil, &StopError{Rule: ErrWorktreeList}
	}
	return statWorktrees(paths)
}

// statWorktrees reads the work trees' top levels. It stops at one that is not
// where git lists it, even if a file is there now: a work tree moved by hand is
// still one, at a path that nothing here knows.
func statWorktrees(paths []string) ([]worktree, error) {
	var trees []worktree
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			return nil, &StopError{Rule: ErrWorktreeList, File: path}
		}
		trees = append(trees, worktree{path: path, info: info})
	}
	return trees, nil
}

// nearestExisting returns path, or its nearest ancestor that exists. It cuts
// the last element off the text and never cleans it, so that a ".." after a
// link means what it means to the system.
func nearestExisting(path string) (string, error) {
	const separator = string(filepath.Separator)
	for {
		_, err := os.Stat(path)
		if err == nil {
			return path, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", &StopError{Rule: ErrOutWrite}
		}
		trimmed := strings.TrimRight(path, separator)
		path = trimmed[:strings.LastIndex(trimmed, separator)+1]
	}
}

// checkOutside stops when path or a physical ancestor of it is the top level
// of a work tree. It compares the directories themselves, not their names, so
// links and a file system that ignores case change nothing.
func checkOutside(path string, trees []worktree) error {
	physical, err := filepath.EvalSymlinks(path)
	if err != nil {
		return &StopError{Rule: ErrOutWrite}
	}
	for {
		info, err := os.Stat(physical)
		if err != nil {
			return &StopError{Rule: ErrOutWrite}
		}
		for _, tree := range trees {
			if os.SameFile(info, tree.info) {
				return &StopError{Rule: ErrOutInWorktree, File: tree.path}
			}
		}
		parent := filepath.Dir(physical)
		if parent == physical {
			return nil
		}
		physical = parent
	}
}

// writeJSON writes v to the file name of root.
//
// Contract: name appears only with its whole content, and no temporary file is
// left when it fails.
func writeJSON(root *os.Root, name string, v any) error {
	stop := &StopError{Rule: ErrOutWrite, File: name}
	data, err := encodeStoreFile(v)
	if err != nil {
		return stop
	}
	temp, err := writeTemp(root, data)
	if err != nil {
		return stop
	}
	if root.Rename(temp, name) != nil {
		_ = root.Remove(temp)
		return stop
	}
	return nil
}

// writeTemp writes data to a new temporary file of root and returns its name.
// It leaves no file when it fails.
func writeTemp(root *os.Root, data []byte) (string, error) {
	var suffix [8]byte
	_, _ = rand.Read(suffix[:])
	temp := tempPrefix + hex.EncodeToString(suffix[:])
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		_ = root.Remove(temp)
		return "", err
	}
	return temp, nil
}

// connection is one page of a GraphQL connection.
type connection[T any] struct {
	TotalCount *int `json:"totalCount"`
	PageInfo   struct {
		HasNextPage bool   `json:"hasNextPage"`
		EndCursor   string `json:"endCursor"`
	} `json:"pageInfo"`
	Nodes []T `json:"nodes"`
}

// readAll returns the nodes of first and of every page after it, which next
// reads. pr is 0 for the PR list.
//
// Contract: it returns the nodes only when their number is the totalCount of
// the last page read.
func readAll[T any](pr int, collection string, first *connection[T], next func(after string) (*connection[T], error)) ([]T, error) {
	nodes := []T{}
	page := first
	for range pageLimit {
		if page == nil || page.TotalCount == nil {
			return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collection}
		}
		nodes = append(nodes, page.Nodes...)
		if !page.PageInfo.HasNextPage {
			if len(nodes) != *page.TotalCount {
				return nil, &StopError{Rule: ErrLimitReached, PR: pr, Collection: collection}
			}
			return nodes, nil
		}
		if page.PageInfo.EndCursor == "" {
			return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collection}
		}
		var err error
		if page, err = next(page.PageInfo.EndCursor); err != nil {
			return nil, err
		}
	}
	return nil, &StopError{Rule: ErrLimitReached, PR: pr, Collection: collection}
}

// fetcher reads the material of one repository.
type fetcher struct {
	gh    ghClient
	owner string // the owner part of --repo
	name  string
	// ownerLogin is the owner's login as GitHub spells it, which decides
	// whose text is trusted.
	ownerLogin string
}

// pullPages reads a connection of a PR that a query of the pullRequest form
// answers.
func pullPages[T any](ctx context.Context, f fetcher, pr int, collection string, id queryID) ([]T, error) {
	next := func(after string) (*connection[T], error) {
		var data struct {
			Repository struct {
				PullRequest struct {
					Page *connection[T] `json:"page"`
				} `json:"pullRequest"`
			} `json:"repository"`
		}
		err := f.gh.graphql(ctx, pr, id, &data, append(f.prVars(pr), cursorVar(after)...)...)
		return data.Repository.PullRequest.Page, err
	}
	first, err := next("")
	if err != nil {
		return nil, err
	}
	return readAll(pr, collection, first, next)
}

// nodePages reads the rest of a connection whose first page came inside the
// answer about its parent, the node nodeID.
func nodePages[T any](ctx context.Context, f fetcher, pr int, collection string, id queryID, nodeID string, first *connection[T]) ([]T, error) {
	return readAll(pr, collection, first, func(after string) (*connection[T], error) {
		var data struct {
			Node struct {
				Page *connection[T] `json:"page"`
			} `json:"node"`
		}
		err := f.gh.graphql(ctx, pr, id, &data, append([]ghVar{stringVar("id", nodeID)}, cursorVar(after)...)...)
		return data.Node.Page, err
	})
}

func (f fetcher) prVars(pr int) []ghVar {
	return []ghVar{stringVar("owner", f.owner), stringVar("name", f.name), numberVar("number", uint(pr))}
}

// cursorVar passes the cursor of the next page; the first page has none.
func cursorVar(after string) []ghVar {
	if after == "" {
		return nil
	}
	return []ghVar{stringVar("after", after)}
}

// The GraphQL answers' forms. Only the members named here are read.
type (
	apiActor struct {
		Type  string `json:"__typename"`
		Login string `json:"login"`
	}
	apiPR struct {
		Number      int       `json:"number"`
		Title       string    `json:"title"`
		Author      *apiActor `json:"author"`
		CrossRepo   *bool     `json:"isCrossRepository"`
		CreatedAt   time.Time `json:"createdAt"`
		MergedAt    time.Time `json:"mergedAt"`
		MergeCommit struct {
			OID string `json:"oid"`
		} `json:"mergeCommit"`
		HeadRef string `json:"headRefName"`
	}
	apiFile struct {
		Path       string `json:"path"`
		ChangeType string `json:"changeType"`
	}
	apiCommit struct {
		Commit struct {
			ID          string                     `json:"id"`
			OID         string                     `json:"oid"`
			CommittedAt time.Time                  `json:"committedDate"`
			Message     *string                    `json:"message"`
			CheckSuites *connection[apiCheckSuite] `json:"checkSuites"`
		} `json:"commit"`
	}
	apiCheckSuite struct {
		ID  string `json:"id"`
		App struct {
			Slug string `json:"slug"`
		} `json:"app"`
		CheckRuns *connection[apiCheckRun] `json:"checkRuns"`
	}
	apiCheckRun struct {
		Name        string     `json:"name"`
		Status      string     `json:"status"`
		Conclusion  string     `json:"conclusion"`
		Title       string     `json:"title"`
		StartedAt   *time.Time `json:"startedAt"`
		CompletedAt *time.Time `json:"completedAt"`
	}
	apiThread struct {
		ID                string                        `json:"id"`
		Resolved          *bool                         `json:"isResolved"`
		Path              string                        `json:"path"`
		Line              int                           `json:"line"`
		StartLine         int                           `json:"startLine"`
		OriginalLine      int                           `json:"originalLine"`
		OriginalStartLine int                           `json:"originalStartLine"`
		Comments          *connection[apiThreadComment] `json:"comments"`
	}
	apiThreadComment struct {
		ID        string    `json:"id"`
		Author    *apiActor `json:"author"`
		CreatedAt time.Time `json:"createdAt"`
		Body      *string   `json:"body"`
		Review    struct {
			ID string `json:"id"`
		} `json:"pullRequestReview"`
	}
	apiComment struct {
		ID           string               `json:"id"`
		Author       *apiActor            `json:"author"`
		CreatedAt    time.Time            `json:"createdAt"`
		UpdatedAt    time.Time            `json:"updatedAt"`
		LastEditedAt *time.Time           `json:"lastEditedAt"`
		Body         *string              `json:"body"`
		Edits        *connection[apiEdit] `json:"userContentEdits"`
	}
	apiEdit struct {
		EditedAt time.Time `json:"editedAt"`
	}
	apiReview struct {
		ID          string     `json:"id"`
		Author      *apiActor  `json:"author"`
		SubmittedAt *time.Time `json:"submittedAt"`
		State       string     `json:"state"`
		Commit      struct {
			OID string `json:"oid"`
		} `json:"commit"`
		Body *string `json:"body"`
	}
)

// actorOf returns the stored form of an account; a is nil for a deleted one.
func actorOf(a *apiActor) actor {
	if a == nil {
		return actor{}
	}
	return actor{Login: a.Login, Kind: a.Type}
}

// fetch reads the PRs of repo merged into main after since and writes the
// store into root.
//
// Contract: it writes a PR's file only after all of its material was read and
// checked, and fetch.json last, so a store it did not finish has no completion
// marker.
func fetch(ctx context.Context, gh ghClient, repo string, since time.Time, now func() time.Time, root *os.Root) error {
	owner, name, _ := strings.Cut(repo, "/")
	f := fetcher{gh: gh, owner: owner, name: name}
	// Taken before the list is read, and never later than the real time.
	record := fetchRecord{Version: storeVersion, Since: since, FetchedAt: now().UTC().Truncate(time.Second), Complete: true}
	list, err := f.list(ctx, since, &record)
	if err != nil {
		return err
	}
	f.ownerLogin = record.Owner
	for _, item := range list.PRs {
		file := prFile{PR: item, Unexpected: !item.expected(f.ownerLogin)}
		if !file.Unexpected {
			if file.Material, err = f.material(ctx, item.Number); err != nil {
				return err
			}
		}
		if err := writeJSON(root, prFileName(item.Number), file); err != nil {
			return err
		}
	}
	if err := writeJSON(root, listFile, list); err != nil {
		return err
	}
	return writeJSON(root, recordFile, record)
}

// list reads every PR merged into main, keeps those merged after since, by
// number, and sets the repository's name and owner in record.
func (f fetcher) list(ctx context.Context, since time.Time, record *fetchRecord) (prList, error) {
	next := func(after string) (*connection[apiPR], error) {
		var data struct {
			Repository struct {
				FullName string `json:"nameWithOwner"`
				Owner    struct {
					Login string `json:"login"`
				} `json:"owner"`
				Page *connection[apiPR] `json:"page"`
			} `json:"repository"`
		}
		vars := []ghVar{stringVar("owner", f.owner), stringVar("name", f.name)}
		err := f.gh.graphql(ctx, 0, queryPRList, &data, append(vars, cursorVar(after)...)...)
		record.Repo, record.Owner = data.Repository.FullName, data.Repository.Owner.Login
		return data.Repository.Page, err
	}
	first, err := next("")
	if err != nil {
		return prList{}, err
	}
	nodes, err := readAll(0, collectionPRs, first, next)
	if err != nil {
		return prList{}, err
	}
	if !repoPattern.MatchString(record.Repo) || record.Owner == "" {
		return prList{}, &StopError{Rule: ErrBadResponse}
	}
	list := prList{PRs: []prItem{}}
	for _, n := range nodes {
		if n.MergedAt.IsZero() {
			return prList{}, &StopError{Rule: ErrBadResponse, PR: n.Number}
		}
		// Before the other checks: a PR outside the period stops nothing.
		if !n.MergedAt.After(since) {
			continue
		}
		item := prItem{
			Number: n.Number, Title: n.Title, Author: actorOf(n.Author),
			CreatedAt: n.CreatedAt, MergedAt: n.MergedAt, MergeCommit: n.MergeCommit.OID, HeadRef: n.HeadRef,
		}
		if n.CrossRepo == nil || !item.valid() {
			return prList{}, &StopError{Rule: ErrBadResponse, PR: n.Number}
		}
		item.CrossRepo = *n.CrossRepo
		list.PRs = append(list.PRs, item)
	}
	slices.SortFunc(list.PRs, func(a, b prItem) int { return a.Number - b.Number })
	return list, nil
}

// material reads everything stored of an expected PR.
func (f fetcher) material(ctx context.Context, pr int) (*prMaterial, error) {
	m := &prMaterial{}
	var err error
	if m.Body, err = f.body(ctx, pr); err != nil {
		return nil, err
	}
	if m.Files, err = f.files(ctx, pr); err != nil {
		return nil, err
	}
	if m.Commits, err = f.commits(ctx, pr); err != nil {
		return nil, err
	}
	if m.Threads, err = f.threads(ctx, pr); err != nil {
		return nil, err
	}
	if m.Comments, err = f.comments(ctx, pr); err != nil {
		return nil, err
	}
	if m.Reviews, err = f.reviews(ctx, pr); err != nil {
		return nil, err
	}
	return m, nil
}

func (f fetcher) body(ctx context.Context, pr int) (string, error) {
	var data struct {
		Repository struct {
			PullRequest struct {
				Body *string `json:"body"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	if err := f.gh.graphql(ctx, pr, queryBody, &data, f.prVars(pr)...); err != nil {
		return "", err
	}
	body := data.Repository.PullRequest.Body
	if body == nil {
		return "", &StopError{Rule: ErrBadResponse, PR: pr}
	}
	return *body, nil
}

func (f fetcher) files(ctx context.Context, pr int) ([]changedFile, error) {
	nodes, err := pullPages[apiFile](ctx, f, pr, collectionFiles, queryFiles)
	if err != nil {
		return nil, err
	}
	files := make([]changedFile, len(nodes))
	for i, n := range nodes {
		if n.Path == "" || n.ChangeType == "" {
			return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collectionFiles}
		}
		files[i] = changedFile(n)
	}
	return files, nil
}

func (f fetcher) commits(ctx context.Context, pr int) ([]commitItem, error) {
	nodes, err := pullPages[apiCommit](ctx, f, pr, collectionCommits, queryCommits)
	if err != nil {
		return nil, err
	}
	if len(nodes) >= commitLimit {
		return nil, &StopError{Rule: ErrLimitReached, PR: pr, Collection: collectionCommits}
	}
	commits := make([]commitItem, len(nodes))
	for i, n := range nodes {
		c := commitItem{OID: n.Commit.OID, CommittedAt: n.Commit.CommittedAt}
		if !c.valid() || n.Commit.Message == nil {
			return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collectionCommits}
		}
		suites, err := nodePages(ctx, f, pr, collectionCheckSuites, queryCheckSuites, n.Commit.ID, n.Commit.CheckSuites)
		if err != nil {
			return nil, err
		}
		if c.CheckRuns, err = f.checkRuns(ctx, pr, suites); err != nil {
			return nil, err
		}
		c.Message = *n.Commit.Message
		commits[i] = c
	}
	return commits, nil
}

// checkRuns returns the check runs of the suites of reviewCheckApp.
func (f fetcher) checkRuns(ctx context.Context, pr int, suites []apiCheckSuite) ([]checkRun, error) {
	runs := []checkRun{}
	for _, suite := range suites {
		if suite.App.Slug != reviewCheckApp {
			continue
		}
		nodes, err := nodePages(ctx, f, pr, collectionCheckRuns, queryCheckRuns, suite.ID, suite.CheckRuns)
		if err != nil {
			return nil, err
		}
		for _, n := range nodes {
			if n.Name == "" || n.Status == "" {
				return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collectionCheckRuns}
			}
			runs = append(runs, checkRun{
				AppSlug: suite.App.Slug, Name: n.Name, Status: n.Status, Conclusion: n.Conclusion,
				Title: n.Title, StartedAt: n.StartedAt, CompletedAt: n.CompletedAt,
			})
		}
	}
	return runs, nil
}

// threads reads the review threads. It drops the bodies of a thread with a
// comment by an author who is not trusted.
func (f fetcher) threads(ctx context.Context, pr int) ([]threadItem, error) {
	nodes, err := pullPages[apiThread](ctx, f, pr, collectionThreads, queryThreads)
	if err != nil {
		return nil, err
	}
	threads := make([]threadItem, len(nodes))
	for i, n := range nodes {
		comments, err := nodePages(ctx, f, pr, collectionThreadComments, queryThreadComments, n.ID, n.Comments)
		if err != nil {
			return nil, err
		}
		if n.ID == "" || n.Resolved == nil || n.Path == "" {
			return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collectionThreads}
		}
		t := threadItem{
			ID: n.ID, Resolved: *n.Resolved, Path: n.Path,
			StartLine: n.StartLine, Line: n.Line, OriginalStartLine: n.OriginalStartLine, OriginalLine: n.OriginalLine,
			Comments: make([]threadComment, len(comments)),
		}
		for j, c := range comments {
			if c.ID == "" || c.CreatedAt.IsZero() || c.Body == nil {
				return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collectionThreadComments}
			}
			t.Comments[j] = threadComment{
				ID: c.ID, Author: actorOf(c.Author), CreatedAt: c.CreatedAt, ReviewID: c.Review.ID, Body: *c.Body,
			}
		}
		if !t.expected(f.ownerLogin) {
			for j := range t.Comments {
				t.Comments[j].Body = ""
			}
		}
		threads[i] = t
	}
	return threads, nil
}

// comments reads the conversation comments. It drops the body of a comment by
// an author who is not trusted.
func (f fetcher) comments(ctx context.Context, pr int) ([]conversation, error) {
	nodes, err := pullPages[apiComment](ctx, f, pr, collectionComments, queryComments)
	if err != nil {
		return nil, err
	}
	comments := make([]conversation, len(nodes))
	for i, n := range nodes {
		c := conversation{
			ID: n.ID, Author: actorOf(n.Author), CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt, EditedAt: []time.Time{},
		}
		if c.ID == "" || c.CreatedAt.IsZero() || c.UpdatedAt.IsZero() || n.Body == nil {
			return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collectionComments}
		}
		if c.Author.trusted(f.ownerLogin) {
			c.Body = *n.Body
		}
		// The connection is nullable. Only a comment never edited may lack it.
		if n.Edits != nil || n.LastEditedAt != nil {
			edits, err := nodePages(ctx, f, pr, collectionCommentEdits, queryCommentEdits, n.ID, n.Edits)
			if err != nil {
				return nil, err
			}
			for _, e := range edits {
				if e.EditedAt.IsZero() {
					return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collectionCommentEdits}
				}
				c.EditedAt = append(c.EditedAt, e.EditedAt)
			}
		}
		comments[i] = c
	}
	return comments, nil
}

func (f fetcher) reviews(ctx context.Context, pr int) ([]reviewItem, error) {
	nodes, err := pullPages[apiReview](ctx, f, pr, collectionReviews, queryReviews)
	if err != nil {
		return nil, err
	}
	reviews := make([]reviewItem, len(nodes))
	for i, n := range nodes {
		if n.ID == "" || n.State == "" || n.Body == nil {
			return nil, &StopError{Rule: ErrBadResponse, PR: pr, Collection: collectionReviews}
		}
		reviews[i] = reviewItem{
			ID: n.ID, Author: actorOf(n.Author), SubmittedAt: n.SubmittedAt, State: n.State,
			Commit: n.Commit.OID, BodyEmpty: *n.Body == "",
		}
	}
	return reviews, nil
}
