// Package fixprroute decides the routing class of a pull request for /fixpr:
// a documents PR, a plan PR of one of the three implementation model
// requirements, or any other PR, or that no class is decided. The class names
// the row of the routing table in _context.md ("Command routing") whose agent
// and model /fixpr runs on.
//
// It is the one place that holds the rule and the git reads it needs. Both the
// chief tool and the decision tool's fixpr-route subcommand call it, each
// passing a GitRunner that only hardens the environment and bounds the time,
// so the two decide the same class from the same commits.
//
// Contract: the class is decided only from the declared inputs: the PR's
// facts (number, URL, head commit, head branch name, base branch name), the
// tree of the head commit H, and the tree of the resolved origin/main commit
// C. The PR's title, description, and review threads are not part of any
// input type. Every git read names a commit ID, never a ref, so one decision
// never mixes two versions of origin/main; every read has a byte cap; and an
// input that cannot be read, or that is ambiguous, decides no class instead of
// a guessed one.
package fixprroute

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/isseis/yt2column/internal/strictjson"
)

// Sentinel errors, classified with errors.Is.
var (
	// ErrPRFacts reports PR facts of another form (NewPRFacts, ParsePRView).
	ErrPRFacts = errors.New("fixprroute: PR facts of another form")
	// ErrCommitID reports a commit ID that is not 40 lowercase hex digits.
	ErrCommitID = errors.New("fixprroute: not a full commit ID")
	// ErrOutputTooLarge reports git output past the cap the caller gave; a
	// GitRunner returns it (wrapped) when it stops reading at maxOutput.
	ErrOutputTooLarge = errors.New("fixprroute: git output exceeds the cap")
	// ErrGit reports a failed git read of ResolveHead or ResolveOriginMain.
	ErrGit = errors.New("fixprroute: a git read failed")
)

// commitIDLen is the length of a SHA-1 commit ID in hex.
const commitIDLen = 40

// CommitID is a full commit ID: 40 lowercase hex digits. Only ParseCommitID
// makes one; the zero value names no commit.
type CommitID struct {
	hex string
}

// ParseCommitID accepts exactly 40 lowercase ASCII hex digits.
func ParseCommitID(s string) (CommitID, error) {
	if !isObjectID(s) {
		return CommitID{}, ErrCommitID
	}
	return CommitID{hex: s}, nil
}

// isObjectID reports whether s is a full SHA-1 object ID: exactly 40
// lowercase ASCII hex digits.
func isObjectID(s string) bool {
	if len(s) != commitIDLen {
		return false
	}
	for i := range len(s) {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// String returns the 40 hex digits, or "" for the zero value.
func (c CommitID) String() string { return c.hex }

// IsZero reports whether c names no commit.
func (c CommitID) IsZero() bool { return c.hex == "" }

// Class is the routing class of a PR for /fixpr. The zero value is
// ClassUnknown, which no decided classification has and which has no row.
type Class int

const (
	// ClassUnknown is no class: the classification decided none.
	ClassUnknown Class = iota
	// ClassDocuments is a documents PR.
	ClassDocuments
	// ClassHigh is a plan PR whose requirement is high.
	ClassHigh
	// ClassStandardHighReview is a plan PR whose requirement is
	// standard+high-review.
	ClassStandardHighReview
	// ClassLow is a plan PR whose requirement is low.
	ClassLow
	// ClassOther is any other PR.
	ClassOther
)

// String returns the class's name, such as "standard+high-review", or "" for
// ClassUnknown and a value outside the range.
func (c Class) String() string {
	switch c {
	case ClassDocuments:
		return "documents"
	case ClassHigh:
		return "high"
	case ClassStandardHighReview:
		return "standard+high-review"
	case ClassLow:
		return "low"
	case ClassOther:
		return "other"
	default:
		return ""
	}
}

// routingRowPrefix starts the name of every /fixpr row of the routing table.
const routingRowPrefix = "fixpr-"

// RoutingRow returns the routing-table row of c, such as "fixpr-high", or ""
// for ClassUnknown and a value outside the range. It is the only place that
// maps a class to a row.
func (c Class) RoutingRow() string {
	name := c.String()
	if name == "" {
		return ""
	}
	return routingRowPrefix + name
}

// OtherReason says why a PR is ClassOther. The zero value is OtherNone.
type OtherReason int

const (
	// OtherNone is no reason: the class is not ClassOther.
	OtherNone OtherReason = iota
	// OtherAnotherTask is a line in a plan of a task the branch does not name.
	OtherAnotherTask
	// OtherNoPlanOnMain is a line in a plan origin/main does not have.
	OtherNoPlanOnMain
	// OtherNotNextMarker is a line outside origin/main's next PR marker, or in
	// a plan without markers whose single PR origin/main records as created.
	OtherNotNextMarker
	// OtherValueUnreadable is a bound marker whose value cannot be read.
	OtherValueUnreadable
	// OtherValueAbsent is a bound marker with no value.
	OtherValueAbsent
	// OtherNoPlanLine is no line and no task document added or modified.
	OtherNoPlanLine
)

// String returns the reason's name, such as "not_next_marker", or "" for
// OtherNone and a value outside the range.
func (r OtherReason) String() string {
	switch r {
	case OtherAnotherTask:
		return "another_task"
	case OtherNoPlanOnMain:
		return "no_plan_on_main"
	case OtherNotNextMarker:
		return "not_next_marker"
	case OtherValueUnreadable:
		return "value_unreadable"
	case OtherValueAbsent:
		return "value_absent"
	case OtherNoPlanLine:
		return "no_plan_line"
	default:
		return ""
	}
}

// UndecidedReason says why no class is decided. The zero value is
// UndecidedNone.
type UndecidedReason int

const (
	// UndecidedNone is no reason: a class is decided.
	UndecidedNone UndecidedReason = iota
	// UndecidedFetch is origin/main not fetched again (the caller decides it).
	UndecidedFetch
	// UndecidedPRView is the PR's facts not read (the caller decides it).
	UndecidedPRView
	// UndecidedGit is a failed git read.
	UndecidedGit
	// UndecidedTooLarge is a read past its cap.
	UndecidedTooLarge
	// UndecidedHeadMismatch is H that is not the PR's head commit.
	UndecidedHeadMismatch
	// UndecidedBaseNotMain is a PR whose base branch is not main.
	UndecidedBaseNotMain
	// UndecidedMergeBases is origin/main and H without a single merge base.
	UndecidedMergeBases
	// UndecidedSeveralLines is two or more lines that name the PR's URL.
	UndecidedSeveralLines
	// UndecidedPlanUnreadable is a plan or _context.md that cannot be read in
	// its fixed form.
	UndecidedPlanUnreadable
)

// String returns the reason's name, such as "head_mismatch", or "" for
// UndecidedNone and a value outside the range.
func (r UndecidedReason) String() string {
	switch r {
	case UndecidedFetch:
		return "fetch_failed"
	case UndecidedPRView:
		return "pr_unreadable"
	case UndecidedGit:
		return "git_failed"
	case UndecidedTooLarge:
		return "too_large"
	case UndecidedHeadMismatch:
		return "head_mismatch"
	case UndecidedBaseNotMain:
		return "base_not_main"
	case UndecidedMergeBases:
		return "merge_bases"
	case UndecidedSeveralLines:
		return "several_lines"
	case UndecidedPlanUnreadable:
		return "plan_unreadable"
	default:
		return ""
	}
}

// maxPRNumber bounds a PR number to what every caller's int holds.
const maxPRNumber = 1<<31 - 1

// PRFacts are the PR's facts the decision reads. Only NewPRFacts makes one
// (ParsePRView through it); the zero value is no PR.
type PRFacts struct {
	number  int
	url     string
	head    CommitID
	headRef string
	baseRef string
}

// NewPRFacts validates the five facts: a PR number from 1, a URL of the form
// https://github.com/<owner>/<repo>/pull/<number> naming the same number, a
// head commit, a head branch name, and a base branch name. A branch name is
// non-empty and holds no ASCII control character; nothing is repaired.
func NewPRFacts(number int, url string, head CommitID, headRef, baseRef string) (PRFacts, error) {
	switch {
	case number < 1 || number > maxPRNumber:
		return PRFacts{}, fmt.Errorf("%w: PR number out of range", ErrPRFacts)
	case !isPRURL(url, number):
		return PRFacts{}, fmt.Errorf("%w: URL is not this PR's GitHub URL", ErrPRFacts)
	case head.IsZero():
		return PRFacts{}, fmt.Errorf("%w: no head commit", ErrPRFacts)
	case !isBranchName(headRef):
		return PRFacts{}, fmt.Errorf("%w: head branch name of another form", ErrPRFacts)
	case !isBranchName(baseRef):
		return PRFacts{}, fmt.Errorf("%w: base branch name of another form", ErrPRFacts)
	}
	return PRFacts{number: number, url: url, head: head, headRef: headRef, baseRef: baseRef}, nil
}

// Number returns the PR's number, or 0 for the zero value.
func (p PRFacts) Number() int { return p.number }

// URL returns the PR's URL.
func (p PRFacts) URL() string { return p.url }

// Head returns the PR's head commit.
func (p PRFacts) Head() CommitID { return p.head }

// HeadRef returns the PR's head branch name.
func (p PRFacts) HeadRef() string { return p.headRef }

// BaseRef returns the PR's base branch name.
func (p PRFacts) BaseRef() string { return p.baseRef }

// prURLPrefix starts every PR URL this package accepts.
const prURLPrefix = "https://github.com/"

// isPRURL reports whether url is the URL of the pull request number.
func isPRURL(url string, number int) bool {
	_, _, ok := PRURLRepository(url, number)
	return ok
}

// PRURLRepository returns the owner and repository of url when it is
// https://github.com/<owner>/<repo>/pull/<n> with n the decimal form of
// number. An owner is 1 to 39 ASCII letters, digits, and hyphens; a
// repository is ASCII letters, digits, '.', '_', and '-', and neither "." nor
// "..".
func PRURLRepository(url string, number int) (owner, repo string, ok bool) {
	rest, found := strings.CutPrefix(url, prURLPrefix)
	if !found {
		return "", "", false
	}
	parts := strings.Split(rest, "/")
	const ownerMax = 39
	if len(parts) != 4 || parts[2] != "pull" || parts[3] != strconv.Itoa(number) {
		return "", "", false
	}
	owner, repo = parts[0], parts[1]
	if owner == "" || len(owner) > ownerMax || repo == "" || repo == "." || repo == ".." {
		return "", "", false
	}
	for i := range len(owner) {
		if !isASCIIAlnum(owner[i]) && owner[i] != '-' {
			return "", "", false
		}
	}
	for i := range len(repo) {
		if c := repo[i]; !isASCIIAlnum(c) && c != '.' && c != '_' && c != '-' {
			return "", "", false
		}
	}
	return owner, repo, true
}

func isASCIIAlnum(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isBranchName reports whether s is non-empty and holds no ASCII control
// character (C0 or DEL).
func isBranchName(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < 0x20 || s[i] == 0x7f {
			return false
		}
	}
	return true
}

// prViewMembers are the members ParsePRView accepts, all required.
var prViewMembers = []string{"number", "url", "headRefOid", "headRefName", "baseRefName"}

// ParsePRView reads the output of
// `gh pr view --json number,url,headRefOid,headRefName,baseRefName` into
// PRFacts.
//
// Contract: the output is one strict JSON object (strictjson) with exactly
// these five members, each once: no other member (a title, a body, reviews)
// is accepted, so nothing the PR's author can rewrite at will reaches the
// decision. Any other form is ErrPRFacts.
func ParsePRView(out []byte) (facts PRFacts, err error) {
	object, err := strictjson.ParseObject(out)
	if err != nil {
		return facts, fmt.Errorf("%w: %w", ErrPRFacts, err)
	}
	m, err := object.CollectOnly(prViewMembers...)
	if err != nil {
		return facts, fmt.Errorf("%w: %w", ErrPRFacts, err)
	}
	numberValue, err := strictjson.Required(m, "number")
	if err != nil {
		return facts, fmt.Errorf("%w: %w", ErrPRFacts, err)
	}
	number, err := numberValue.AsNonNegativeInt64()
	if err != nil {
		return facts, fmt.Errorf("%w: number: %w", ErrPRFacts, err)
	}
	if number > maxPRNumber {
		return facts, fmt.Errorf("%w: number out of range", ErrPRFacts)
	}
	var texts [4]string
	for i, key := range prViewMembers[1:] {
		if texts[i], err = strictjson.RequiredString(m, key); err != nil {
			return facts, fmt.Errorf("%w: %s: %w", ErrPRFacts, key, err)
		}
	}
	head, err := ParseCommitID(texts[1])
	if err != nil {
		return facts, fmt.Errorf("%w: headRefOid: %w", ErrPRFacts, err)
	}
	return NewPRFacts(int(number), texts[0], head, texts[2], texts[3])
}

// GitRunner runs one git command in the worktree it was made for, with the
// caller's hardening and time limit, and returns at most maxOutput bytes of standard output and the exit
// status. err is set only when git did not run to an exit status (not started,
// signal, timeout) or its output went past maxOutput (errors.Is
// ErrOutputTooLarge); an implementation may apply maxOutput to standard error
// as well. An implementation never reads the
// output: every argument and every reading of the output is this package's.
type GitRunner interface {
	Git(ctx context.Context, args []string, maxOutput int) (stdout []byte, exit int, err error)
}

// noReplaceObjects starts every git command this package runs, so a replace
// ref never substitutes another object for the one a commit ID names.
const noReplaceObjects = "--no-replace-objects"

// revParseMaxOutput caps the output of rev-parse: one commit ID and a newline.
const revParseMaxOutput = 4 << 10

// ResolveHead resolves HEAD to its commit ID once, for the caller to pass to
// Classify as H.
func ResolveHead(ctx context.Context, git GitRunner) (CommitID, error) {
	return resolveCommit(ctx, git, "HEAD")
}

// ResolveOriginMain resolves refs/remotes/origin/main to its commit ID once,
// for the caller to pass to Classify as C.
func ResolveOriginMain(ctx context.Context, git GitRunner) (CommitID, error) {
	return resolveCommit(ctx, git, "refs/remotes/origin/main")
}

// resolveCommit runs rev-parse on rev, peeled to a commit. Contract: the
// output is exactly one commit ID and a newline; anything else is ErrGit.
func resolveCommit(ctx context.Context, git GitRunner, rev string) (id CommitID, err error) {
	out, exit, err := git.Git(ctx, []string{noReplaceObjects, "rev-parse", "--verify", "--quiet", rev + "^{commit}"}, revParseMaxOutput)
	if err != nil {
		return id, fmt.Errorf("%w: rev-parse %s: %w", ErrGit, rev, err)
	}
	if exit != 0 {
		return id, fmt.Errorf("%w: rev-parse %s exited %d", ErrGit, rev, exit)
	}
	line, ok := bytes.CutSuffix(out, []byte("\n"))
	if !ok {
		return id, fmt.Errorf("%w: rev-parse %s: output without a newline", ErrGit, rev)
	}
	if id, err = ParseCommitID(string(line)); err != nil {
		return id, fmt.Errorf("%w: rev-parse %s: %w", ErrGit, rev, err)
	}
	return id, nil
}
