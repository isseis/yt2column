package fixprguard

import (
	"context"
	"fmt"
	"strings"

	"github.com/isseis/yt2column/internal/gitstate"
	"github.com/isseis/yt2column/internal/strictjson"
)

const (
	// relayPRURLPrefix starts a PR URL the relay subcommands accept.
	relayPRURLPrefix = "https://github.com/"
	// relayPRURLPull separates the repository from the number in a PR URL.
	relayPRURLPull = "/pull/"
	// relayBaseBranch is the only base branch a relay review accepts.
	relayBaseBranch = "main"
	// relayPRFields are the members of gh pr view the PR conditions read.
	relayPRFields = "state,baseRefName,headRefName,headRefOid,isCrossRepository,headRepository"
	// relayPROpen is the state of an open PR.
	relayPROpen = "OPEN"
)

// RelayPRArg is the PR argument of relay-check, relay-prompt and relay-take:
// a decimal PR number, or the URL https://github.com/<owner>/<repo>/pull/<n>
// of a PR. The zero value is not usable.
type RelayPRArg struct {
	number PRNumber
	// owner and repo are empty for a number.
	owner string
	repo  string
}

// ParseRelayPRArg accepts a PR number (ParsePRNumber's form) or a PR URL in
// exactly the form above, with no query, fragment, or trailing slash. Any
// other value (an issue URL, a value starting with '-', another host) is
// ErrInvalidInput. A URL's repository is compared with the local repository
// later, when gh is first asked about it.
func ParseRelayPRArg(s string) (RelayPRArg, error) {
	rest, isURL := strings.CutPrefix(s, relayPRURLPrefix)
	if !isURL {
		pr, err := ParsePRNumber(s)
		if err != nil {
			return RelayPRArg{}, err
		}
		return RelayPRArg{number: pr}, nil
	}
	// Split into exactly four elements, not at the first "/pull/", so a
	// repository named "pull" is read as the repository.
	parts := strings.Split(rest, "/")
	if len(parts) != 4 || "/"+parts[2]+"/" != relayPRURLPull {
		return RelayPRArg{}, fmt.Errorf("%w: PR URL", ErrInvalidInput)
	}
	owner, repo, digits := parts[0], parts[1], parts[3]
	if !validRepoName(owner, false) || !validRepoName(repo, true) {
		return RelayPRArg{}, fmt.Errorf("%w: PR URL repository", ErrInvalidInput)
	}
	pr, err := ParsePRNumber(digits)
	if err != nil {
		return RelayPRArg{}, err
	}
	return RelayPRArg{number: pr, owner: owner, repo: repo}, nil
}

// validRepoName reports whether s is a GitHub owner name (ASCII letters,
// digits, and '-') or, with repo, a repository name (also '.' and '_').
func validRepoName(s string, repo bool) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if !isASCIIAlnum(c) && c != '-' && (!repo || (c != '.' && c != '_')) {
			return false
		}
	}
	return true
}

// relayPR is what the PR conditions read from GitHub, after the checks that
// need no local state passed.
type relayPR struct {
	number PRNumber
	// url is the PR's URL, built from the repository gh resolves and the
	// number, never from the argument.
	url        string
	headBranch string
	headOID    string
}

// relayPRConditions reads the PR from GitHub and checks the conditions that
// need no local state: the URL's repository is the local one (else
// ErrInvalidInput), the PR is open (ErrPRClosed), its base is main
// (ErrBaseNotMain), and its head is a branch of this repository
// (ErrCrossRepository). A response of another shape is ErrResponseRejected.
// No value from the response is printed.
func (g *GitHub) relayPRConditions(ctx context.Context, arg RelayPRArg) (relayPR, error) {
	if !arg.number.usable() {
		return relayPR{}, fmt.Errorf("%w: PR number", ErrInvalidInput)
	}
	repo, err := g.resolveRepository(ctx)
	if err != nil {
		return relayPR{}, err
	}
	if arg.owner != "" && (!strings.EqualFold(arg.owner, repo.owner) || !strings.EqualFold(arg.repo, repo.name)) {
		return relayPR{}, fmt.Errorf("%w: PR URL is not of this repository", ErrInvalidInput)
	}
	out, err := g.runGH(ctx, nil, "pr", "view", arg.number.String(), "--json", relayPRFields)
	if err != nil {
		return relayPR{}, ghFailure("pr view", err)
	}
	if len(out) > maxResponseBytes {
		return relayPR{}, rejected("response size")
	}
	obj, err := strictjson.ParseObject(out)
	if err != nil {
		return relayPR{}, rejected("pr view")
	}
	members, err := obj.Collect("state", "baseRefName", "headRefName", "headRefOid", "isCrossRepository", "headRepository")
	if err != nil {
		return relayPR{}, rejected("pr view")
	}
	headBranch, headOID, err := relayPRMembers(members)
	if err != nil {
		return relayPR{}, err
	}
	url := relayPRURLPrefix + repo.owner + "/" + repo.name + relayPRURLPull + arg.number.String()
	return relayPR{number: arg.number, url: url, headBranch: headBranch, headOID: headOID}, nil
}

// relayPRMembers checks the members of gh pr view in order: the shape of the
// four string members (ErrResponseRejected), the state, the base, the shape
// of isCrossRepository and headRepository (ErrResponseRejected), and the
// head repository. It returns the head branch and commit.
func relayPRMembers(members map[string]strictjson.Value) (headBranch, headOID string, err error) {
	var text [4]string
	for i, key := range []string{"state", "baseRefName", "headRefName", "headRefOid"} {
		if text[i], err = requiredStringMember(members, key); err != nil {
			return "", "", rejected("pr view " + key)
		}
	}
	state, base, headBranch, headOID := text[0], text[1], text[2], text[3]
	if !gitstate.ValidObjectID(headOID) || headBranch == "" {
		return "", "", rejected("pr view head")
	}
	if state != relayPROpen {
		return "", "", ErrPRClosed
	}
	if base != relayBaseBranch {
		return "", "", ErrBaseNotMain
	}
	cross, ok := members["isCrossRepository"]
	if !ok {
		return "", "", rejected("pr view isCrossRepository")
	}
	isCross, err := cross.AsBool()
	if err != nil {
		return "", "", rejected("pr view isCrossRepository")
	}
	head, ok := members["headRepository"]
	if !ok {
		return "", "", rejected("pr view headRepository")
	}
	// A PR from a deleted fork has a null head repository: the flag alone
	// makes it cross-repository. A same-repository PR must name an object.
	if isCross && head.IsNull() {
		return "", "", ErrCrossRepository
	}
	if _, err := head.AsObject(); err != nil {
		return "", "", rejected("pr view headRepository")
	}
	if isCross {
		return "", "", ErrCrossRepository
	}
	return headBranch, headOID, nil
}

// checkLocalAgainstPR compares the checked-out branch and HEAD with the PR:
// a branch other than the PR's head branch (or a detached HEAD) is
// ErrWrongBranch, and a HEAD other than the PR's head commit is ErrHeadDrift.
// It returns HEAD.
func (w *Worktree) checkLocalAgainstPR(ctx context.Context, pr relayPR) (string, error) {
	head, branch, err := w.headState(ctx)
	if err != nil {
		return "", err
	}
	if branch != pr.headBranch {
		return "", ErrWrongBranch
	}
	if head != pr.headOID {
		return "", ErrHeadDrift
	}
	return head, nil
}
