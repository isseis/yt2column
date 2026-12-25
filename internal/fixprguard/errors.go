package fixprguard

import (
	"errors"
	"fmt"
)

// Sentinel errors. Callers and tests match them with errors.Is. A wrapped
// error adds only the name of the rule that was broken, never a value from
// GitHub or the arguments and standard error of an external command.
var (
	// ErrInvalidInput rejects a malformed flag value (a login, a PR number, a
	// thread or comment ID, a fingerprint, or an accept pair), a text file
	// reply or edit-pr refuses to post (readTextFile, readTitleFile, and
	// checkPostText give the rules), a commit body file finish refuses to
	// commit (the same rules and checkCommitBody), and a text append-pr
	// refuses to append or an appended PR body over the size cap (AppendPR).
	ErrInvalidInput = errors.New("invalid input")
	// ErrCurrentBodyMention reports an append-pr call whose result is refused
	// because the PR's current description already contains a rejected mention.
	// It does not wrap ErrInvalidInput so the CLI reports a stop (exit 1)
	// rather than a usage error.
	ErrCurrentBodyMention = errors.New("current PR body contains a rejected mention")
	// ErrCrossRepository reports a PR whose head is not a branch of this
	// repository.
	ErrCrossRepository = errors.New("PR head is not in this repository")
	// ErrThreadChanged reports a thread whose comments changed after the
	// fingerprint the caller holds was taken.
	ErrThreadChanged = errors.New("thread comments changed")
	// ErrThreadNotTrusted refuses a write to a thread that is neither trusted
	// nor named with its current fingerprint.
	ErrThreadNotTrusted = errors.New("thread is not trusted")
	// ErrCommentNotInThread refuses a reply to a comment that is not the
	// thread's first one.
	ErrCommentNotInThread = fmt.Errorf("%w: comment is not the thread's first", ErrInvalidInput)
	// ErrReplyNotResolved reports a reply that was, or may have been, posted to
	// a thread that was then not resolved, so the caller does not post it again.
	ErrReplyNotResolved = errors.New("reply may be posted but thread not resolved")
	// ErrResponseRejected reports a GitHub call that failed or a response that
	// failed the strict check or the size cap. No partial result is used.
	ErrResponseRejected = errors.New("GitHub response rejected")
	// ErrLimitExceeded reports an input over a fixed limit, such as the number
	// of threads list reads or of changed paths.
	ErrLimitExceeded = errors.New("input exceeds a fixed limit")
	// ErrDirtyWorkTree reports uncommitted changes, untracked files included,
	// before a round starts.
	ErrDirtyWorkTree = errors.New("work tree has uncommitted changes")
	// ErrGitStateChanged reports a git state that differs from the baseline;
	// a *GitStateError names the parts.
	ErrGitStateChanged = errors.New("git state differs from the baseline")
	// ErrJudgedSetChanged reports changes that differ from the set inspect
	// judged; a *JudgedSetError lists the changes found instead.
	ErrJudgedSetChanged = errors.New("changes differ from the judged set")
	// ErrBuildChecksFailed reports a failed make target; a *BuildCheckError
	// names the stage.
	ErrBuildChecksFailed = errors.New("build checks failed")
	// ErrGitFailed reports a git command that failed or whose output was not
	// in the expected shape, and a git metadata file that could not be read.
	ErrGitFailed = errors.New("git command failed")
	// ErrTokenStale reports a relay review's take token made by another
	// version of the tool: its version is not this tool's, so the record it
	// names cannot be read.
	ErrTokenStale = errors.New("relay token is stale")
	// ErrRecordChanged reports a relay prompt's baseline record that is
	// missing, cannot be read, or is not the one the take token names.
	ErrRecordChanged = errors.New("relay baseline record changed")
	// ErrMissingFile reports a relay review's handoff file, or build/, that
	// does not exist.
	ErrMissingFile = errors.New("handoff file missing")
	// ErrNotRegular reports a relay review's handoff file that is not a
	// regular file (a symbolic link, a directory, a FIFO), build/ that is a
	// link or not a directory, or a file name that is already taken.
	ErrNotRegular = errors.New("handoff file is not a regular file")
	// ErrPRClosed reports a PR that is not open.
	ErrPRClosed = errors.New("PR is not open")
	// ErrBaseNotMain reports a PR whose base branch is not main.
	ErrBaseNotMain = errors.New("PR base is not main")
	// ErrWrongBranch reports a checked-out branch that is not the PR's head
	// branch.
	ErrWrongBranch = errors.New("not on the PR head branch")
	// ErrHeadDrift reports a HEAD, a push target, or a PR head that is not
	// the commit the relay review is anchored at.
	ErrHeadDrift = errors.New("head drifted from the prompt head")
	// ErrInputsVersion reports a decide relay-inputs output of a format
	// version this tool does not know.
	ErrInputsVersion = errors.New("relay-inputs output version unknown")
	// ErrPromptChanged reports a prompt file whose digest is not the one the
	// checked baseline record holds, or whose value section does not read back.
	ErrPromptChanged = errors.New("prompt file changed")
	// ErrOpenPrompts reports the begin records of other relay prompts still
	// in the git directory; an *OpenPromptsError lists them.
	ErrOpenPrompts = errors.New("other relay prompts are open")
	// ErrResultRejected reports a result file of another form; a
	// *ResultRejectedError names the rule.
	ErrResultRejected = errors.New("result file rejected")
	// ErrResultChanged reports a result file whose digest is not the one
	// relay-take printed.
	ErrResultChanged = errors.New("result file changed")
	// ErrSectionAmbiguous reports a PR description in which the relay
	// review's section cannot be told apart: two sections, two subsections
	// of the prompt, or a code block left open, before or after the edit.
	ErrSectionAmbiguous = errors.New("PR body section is ambiguous")
	// ErrBodyTooLarge reports a PR description over maxTextFileBytes after
	// the relay review's section is written into it.
	ErrBodyTooLarge = errors.New("PR body over the limit")

	// errMention rejects post text that contains any mention in
	// RejectedMentions: a post from the user's account must not invoke an
	// automated reviewer.
	errMention = fmt.Errorf("%w: text contains a rejected mention", ErrInvalidInput)

	errNonceExhausted = errors.New("no fence nonce absent from the data")
	errUnknownEnum    = errors.New("enum value has no name")
	errThreadCap      = fmt.Errorf("%w: thread cap", ErrLimitExceeded)
	// errConfigList reports git config output that is not in the accepted
	// shape. It never carries a name, a value, or an origin. It is a git
	// failure at begin; CheckState reports it as a config change.
	errConfigList = fmt.Errorf("%w: config list shape", ErrGitFailed)
)

// RejectedMentions returns the mentions that a post from the user's account
// must not contain. A reply body, PR title, PR body, or finish commit body
// that contains any of them, compared case-insensitively in ASCII, is
// rejected. Each value is lower case, the form checkPostText compares.
// Sourcery AI answers both "@sourcery-ai" and "@sourceryai", so both are
// listed: neither is a substring of the other.
func RejectedMentions() []string {
	return []string{"@codex", "@coderabbitai", "@sourcery-ai", "@sourceryai"}
}

// The stop kinds: the machine-readable name of why a subcommand stopped, as
// the output's stop field and the command documents name it.
const (
	StopDirtyWorkTree      = "dirty-work-tree"
	StopCrossRepository    = "cross-repository"
	StopGitStateChanged    = "git-state-changed"
	StopJudgedSetChanged   = "judged-set-changed"
	StopThreadCap          = "thread-cap"
	StopChangeCap          = "change-cap"
	StopThreadChanged      = "thread-changed"
	StopThreadNotTrusted   = "thread-not-trusted"
	StopReplyNotResolved   = "reply-not-resolved"
	StopCurrentBodyMention = "current-body-mention"
	StopResponseRejected   = "response-rejected"
	StopBuildChecksFailed  = "build-checks-failed"
	StopGitFailed          = "git-failed"
	// The relay review's stop kinds.
	StopTokenStale       = "token-stale"
	StopRecordChanged    = "record-changed"
	StopInputsVersion    = "inputs-version"
	StopPRClosed         = "pr-closed"
	StopBaseNotMain      = "base-not-main"
	StopWrongBranch      = "wrong-branch"
	StopHeadDrift        = "head-drift"
	StopMissingFile      = "missing-file"
	StopNotRegular       = "not-regular"
	StopPromptChanged    = "prompt-changed"
	StopResultChanged    = "result-changed"
	StopResultRejected   = "result-rejected"
	StopSectionAmbiguous = "section-ambiguous"
	StopBodyTooLarge     = "body-too-large"
	// StopFailed covers any other failure, so no failure goes unnamed.
	StopFailed = "failed"
)

// StopKinds lists every stop kind StopKind can return.
func StopKinds() []string {
	return []string{
		StopDirtyWorkTree, StopCrossRepository, StopGitStateChanged, StopJudgedSetChanged, StopThreadCap,
		StopChangeCap, StopThreadChanged, StopThreadNotTrusted, StopReplyNotResolved, StopCurrentBodyMention, StopResponseRejected, StopBuildChecksFailed, StopGitFailed,
		StopTokenStale, StopRecordChanged, StopInputsVersion, StopPRClosed, StopBaseNotMain, StopWrongBranch, StopHeadDrift, StopMissingFile, StopNotRegular,
		StopPromptChanged, StopResultChanged, StopResultRejected, StopSectionAmbiguous, StopBodyTooLarge, StopFailed,
	}
}

// StopKind names the stop kind of a subcommand's error.
func StopKind(err error) string {
	switch {
	// First: a reply that may exist must be reported as such whatever else
	// the error wraps, so the caller does not post it again.
	case errors.Is(err, ErrReplyNotResolved):
		return StopReplyNotResolved
	case errors.Is(err, ErrDirtyWorkTree):
		return StopDirtyWorkTree
	case errors.Is(err, ErrCrossRepository):
		return StopCrossRepository
	case errors.Is(err, ErrGitStateChanged):
		return StopGitStateChanged
	case errors.Is(err, ErrJudgedSetChanged):
		return StopJudgedSetChanged
	case errors.Is(err, errThreadCap):
		return StopThreadCap
	case errors.Is(err, errChangeCap):
		return StopChangeCap
	case errors.Is(err, ErrThreadChanged):
		return StopThreadChanged
	case errors.Is(err, ErrThreadNotTrusted):
		return StopThreadNotTrusted
	case errors.Is(err, ErrCurrentBodyMention):
		return StopCurrentBodyMention
	case errors.Is(err, ErrResponseRejected):
		return StopResponseRejected
	case errors.Is(err, ErrBuildChecksFailed):
		return StopBuildChecksFailed
	case errors.Is(err, ErrGitFailed):
		return StopGitFailed
	default:
		return relayStopKind(err)
	}
}

// relayStopKind names the stop kinds of the relay review's sentinels, and
// StopFailed for any other error.
func relayStopKind(err error) string {
	for _, k := range []struct {
		err  error
		kind string
	}{
		{ErrTokenStale, StopTokenStale},
		{ErrRecordChanged, StopRecordChanged},
		{ErrInputsVersion, StopInputsVersion},
		{ErrPRClosed, StopPRClosed},
		{ErrBaseNotMain, StopBaseNotMain},
		{ErrWrongBranch, StopWrongBranch},
		{ErrHeadDrift, StopHeadDrift},
		{ErrMissingFile, StopMissingFile},
		{ErrNotRegular, StopNotRegular},
		{ErrPromptChanged, StopPromptChanged},
		{ErrResultChanged, StopResultChanged},
		{ErrResultRejected, StopResultRejected},
		{ErrSectionAmbiguous, StopSectionAmbiguous},
		{ErrBodyTooLarge, StopBodyTooLarge},
	} {
		if errors.Is(err, k.err) {
			return k.kind
		}
	}
	return StopFailed
}
