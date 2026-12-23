package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/isseis/yt2column/internal/gitstate"
)

// storeVersion is the version of the store's form. A change of any type below
// raises it.
const storeVersion = 1

// File names of the store.
const (
	recordFile = "fetch.json"
	listFile   = "prs.json"
)

func prFileName(number int) string { return fmt.Sprintf("pr-%d.json", number) }

// fetchRecord is fetch.json, written after every other file: a store without
// it is incomplete.
type fetchRecord struct {
	Version int    `json:"version"`
	Repo    string `json:"repo"`  // owner/name, as GitHub spells it
	Owner   string `json:"owner"` // the owner's login
	// Since is the start of the period: the store holds the PRs merged after
	// it.
	Since time.Time `json:"since"`
	// FetchedAt was taken before the PR list was read, so every PR merged
	// between Since and FetchedAt is in the list.
	FetchedAt time.Time `json:"fetched_at"`
	Complete  bool      `json:"complete"`
}

// prList is prs.json.
type prList struct {
	PRs []prItem `json:"prs"`
}

// actor is an account. Kind is GitHub's type name of it ("User", "Bot", ...).
// Both are empty for a deleted account.
type actor struct {
	Login string `json:"login"`
	Kind  string `json:"kind"`
}

// automatedReviewers are the logins of the trusted review bots.
var automatedReviewers = map[string]struct{}{
	"coderabbitai": {},
	"sourcery-ai":  {},
}

func (a actor) isOwner(owner string) bool { return a.Kind == "User" && a.Login == owner }

func (a actor) isReviewer() bool {
	_, ok := automatedReviewers[a.Login]
	return ok && a.Kind == "Bot"
}

// trusted reports whether text a wrote may be stored.
func (a actor) trusted(owner string) bool { return a.isOwner(owner) || a.isReviewer() }

// prItem is what the PR list holds of one PR.
type prItem struct {
	Number      int       `json:"number"`
	Title       string    `json:"title"`
	Author      actor     `json:"author"`
	CrossRepo   bool      `json:"cross_repo"`
	CreatedAt   time.Time `json:"created_at"`
	MergedAt    time.Time `json:"merged_at"`
	MergeCommit string    `json:"merge_commit"`
	HeadRef     string    `json:"head_ref"`
}

// expected reports whether the PR is the repository owner's, from a branch of
// the repository. Of any other PR only the item of the list is stored, whose
// title and branch name are then an outsider's text; nothing else of it is
// fetched.
func (p prItem) expected(owner string) bool { return p.Author.isOwner(owner) && !p.CrossRepo }

func (p prItem) valid() bool {
	return p.Number > 0 && p.Title != "" && !p.CreatedAt.IsZero() && !p.MergedAt.IsZero() && gitstate.ValidObjectID(p.MergeCommit)
}

// prFile is pr-<number>.json. An unexpected PR has no material.
type prFile struct {
	PR         prItem      `json:"pr"`
	Unexpected bool        `json:"unexpected"`
	Material   *prMaterial `json:"material,omitempty"`
}

// prMaterial is the material of an expected PR.
type prMaterial struct {
	Body     string         `json:"body"`
	Files    []changedFile  `json:"files"`
	Commits  []commitItem   `json:"commits"`
	Threads  []threadItem   `json:"threads"`
	Comments []conversation `json:"comments"`
	Reviews  []reviewItem   `json:"reviews"`
}

// changedFile is a file the PR changed. ChangeType is GitHub's name of the
// change ("ADDED", "MODIFIED", ...).
type changedFile struct {
	Path       string `json:"path"`
	ChangeType string `json:"change_type"`
}

// commitItem is a commit of the PR's branch, with CodeRabbit's check runs of
// it.
type commitItem struct {
	OID         string     `json:"oid"`
	CommittedAt time.Time  `json:"committed_at"`
	Message     string     `json:"message"`
	CheckRuns   []checkRun `json:"check_runs"`
}

// valid reports whether no collection of the material, nested ones included, is
// null, and every commit is valid. readStoreFile lets a null collection pass: it
// is encoded as null again.
func (m prMaterial) valid() bool {
	return m.Files != nil && m.Commits != nil && m.Threads != nil && m.Comments != nil && m.Reviews != nil &&
		!slices.ContainsFunc(m.Commits, func(c commitItem) bool { return !c.valid() || c.CheckRuns == nil }) &&
		!slices.ContainsFunc(m.Threads, func(t threadItem) bool { return t.Comments == nil }) &&
		!slices.ContainsFunc(m.Comments, func(c conversation) bool { return c.EditedAt == nil })
}

func (c commitItem) valid() bool {
	return gitstate.ValidObjectID(c.OID) && !c.CommittedAt.IsZero()
}

// checkRun is a check run. Conclusion, Title, StartedAt, and CompletedAt are
// empty when GitHub has none.
type checkRun struct {
	AppSlug     string     `json:"app_slug"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	Title       string     `json:"title"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

// threadItem is a review thread. Its author and creation time are those of its
// first comment. A line is 0 when GitHub has none: an outdated thread keeps
// only the original lines, and a thread on a whole file has no line.
type threadItem struct {
	ID                string          `json:"id"`
	Resolved          bool            `json:"resolved"`
	Path              string          `json:"path"`
	StartLine         int             `json:"start_line"`
	Line              int             `json:"line"`
	OriginalStartLine int             `json:"original_start_line"`
	OriginalLine      int             `json:"original_line"`
	Comments          []threadComment `json:"comments"`
}

// expected reports whether every comment of the thread has a trusted author.
// The bodies of any other thread are not stored.
func (t threadItem) expected(owner string) bool {
	for _, c := range t.Comments {
		if !c.Author.trusted(owner) {
			return false
		}
	}
	return len(t.Comments) > 0
}

// threadComment is a comment of a review thread. ReviewID is the ID of the PR
// review it belongs to.
type threadComment struct {
	ID        string    `json:"id"`
	Author    actor     `json:"author"`
	CreatedAt time.Time `json:"created_at"`
	ReviewID  string    `json:"review_id"`
	Body      string    `json:"body"`
}

// conversation is a conversation comment. The body is stored only when the
// author is trusted.
type conversation struct {
	ID        string      `json:"id"`
	Author    actor       `json:"author"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
	EditedAt  []time.Time `json:"edited_at"`
	Body      string      `json:"body"`
}

// reviewItem is a PR review. SubmittedAt is nil for a review not submitted
// yet.
type reviewItem struct {
	ID          string     `json:"id"`
	Author      actor      `json:"author"`
	SubmittedAt *time.Time `json:"submitted_at"`
	State       string     `json:"state"`
	Commit      string     `json:"commit"`
	BodyEmpty   bool       `json:"body_empty"`
}

// store is a whole store read back.
type store struct {
	Record fetchRecord
	PRs    []prItem
	Files  map[int]prFile
}

// loadStore reads the store fetch wrote to dir.
//
// Contract: it returns a store only when every file has the form this program
// writes, with every member there and no collection null, the completion marker
// is there, and every listed PR has its file.
func loadStore(dir string) (store, error) {
	s := store{Files: map[int]prFile{}}
	if err := readStoreFile(dir, recordFile, &s.Record); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return store{}, &StopError{Rule: ErrIncomplete}
		}
		return store{}, badStore(0, recordFile)
	}
	r := s.Record
	if r.Version != storeVersion || !repoPattern.MatchString(r.Repo) || r.Owner == "" || r.Since.IsZero() || r.FetchedAt.IsZero() {
		return store{}, badStore(0, recordFile)
	}
	if !r.Complete {
		return store{}, &StopError{Rule: ErrIncomplete}
	}
	var list prList
	if err := readStoreFile(dir, listFile, &list); err != nil || list.PRs == nil {
		return store{}, badStore(0, listFile)
	}
	for _, item := range list.PRs {
		if _, seen := s.Files[item.Number]; seen || !item.valid() {
			return store{}, badStore(0, listFile)
		}
		name := prFileName(item.Number)
		var f prFile
		if err := readStoreFile(dir, name, &f); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return store{}, &StopError{Rule: ErrMissingPR, PR: item.Number}
			}
			return store{}, badStore(item.Number, name)
		}
		expected := item.expected(r.Owner)
		if f.PR != item || f.Unexpected == expected || (f.Material != nil) != expected {
			return store{}, badStore(item.Number, name)
		}
		if f.Material != nil && !f.Material.valid() {
			return store{}, badStore(item.Number, name)
		}
		s.Files[item.Number] = f
	}
	s.PRs = list.PRs
	return s, nil
}

func badStore(pr int, file string) error {
	return &StopError{Rule: ErrBadStore, PR: pr, File: file}
}

// encodeStoreFile returns the content of the store file that holds v.
func encodeStoreFile(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	return append(data, '\n'), err
}

// errNotAsWritten reports a store file this program did not write as it is.
var errNotAsWritten = errors.New("not the form the store is written in")

// readStoreFile decodes the file name of dir into v, which must be a pointer to
// a zero value.
//
// Contract: it accepts only the bytes encodeStoreFile gives for the decoded
// value. Decoding alone would read a missing member as an empty one.
func readStoreFile(dir, name string, v any) error {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	if err := decodeOne(data, v, (*json.Decoder).DisallowUnknownFields); err != nil {
		return err
	}
	written, err := encodeStoreFile(v)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, written) {
		return errNotAsWritten
	}
	return nil
}

// prefixTypes are the types a PR title or a squash subject starts with, as
// alternatives of a regular expression.
const prefixTypes = "feat|fix|docs|refactor|test|perf|build|ci|chore|style|revert"

// squashSubject is the form of a squash commit's subject, which ends with the
// PR's number.
var squashSubject = regexp.MustCompile(`^(?:` + prefixTypes + `)(?:\([a-z0-9-]+\))?: [ -~]+ \(#([1-9][0-9]{0,8})\)$`)

// checkList stops when origin/main has a squash commit whose PR is not in the
// list, among the commits of the time the list must hold in full: after Since
// and before FetchedAt.
func (s store) checkList(ctx context.Context, git gitClient) error {
	commits, err := git.mainHistory(ctx)
	if err != nil {
		return err
	}
	for _, c := range commits {
		m := squashSubject.FindStringSubmatch(c.subject)
		if m == nil || !c.committedAt.After(s.Record.Since) || !c.committedAt.Before(s.Record.FetchedAt) {
			continue
		}
		number, err := strconv.Atoi(m[1])
		if err != nil {
			return err
		}
		if _, ok := s.Files[number]; !ok {
			return &StopError{Rule: ErrListIncomplete, PR: number}
		}
	}
	return nil
}

// checkCommits stops when the repository lacks a PR's squash commit or, for an
// expected PR, a commit of its branch. The branch of an unexpected PR is never
// fetched.
func (s store) checkCommits(ctx context.Context, git gitClient) error {
	var ids []string
	var prs []int
	for _, pr := range s.PRs {
		ids, prs = append(ids, pr.MergeCommit), append(prs, pr.Number)
		if m := s.Files[pr.Number].Material; m != nil {
			for _, c := range m.Commits {
				ids, prs = append(ids, c.OID), append(prs, pr.Number)
			}
		}
	}
	missing, err := git.missingCommits(ctx, ids)
	if err != nil {
		return err
	}
	for i, id := range ids {
		if _, ok := missing[id]; ok {
			return &StopError{Rule: ErrMissingCommit, PR: prs[i]}
		}
	}
	return nil
}
