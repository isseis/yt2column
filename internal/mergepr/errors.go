package mergepr

import (
	"errors"
	"fmt"
	"strings"

	"github.com/isseis/yt2column/internal/numreserve"
)

// Sentinel errors. Callers and tests match them with errors.Is.
var (
	errPRNotOpen        = errors.New("PR is not open")
	errPRNotMerged      = errors.New("PR is not merged")
	errBaseChanged      = errors.New("PR base changed after prepare")
	errChecksFailed     = errors.New("CI checks failed")
	errInvalidState     = errors.New("invalid state")
	errInvalidSubject   = errors.New("squash subject is not a non-empty single line")
	errLocalBranchMoved = errors.New("local head branch moved after prepare; not deleted")
	errMergedHeadMoved  = errors.New("PR merged a different head than prepared; local branches left untouched")
	errUnprintablePath  = errors.New("work directory path contains a line break and cannot be reported on a line-oriented output")
	errWorkDirMismatch  = errors.New("state file does not name a generated work directory it lives in; not removing anything")
)

// Sentinel errors of the protocol-number check. Both messages start with
// "protocol check: " so a report can tell a stop of this check from the other
// stops of prepare and merge.
var (
	errProtocolMismatch   = errors.New("protocol check: number is not origin/main's value plus one")
	errProtocolUnreadable = errors.New("protocol check: cannot check protocol numbers")
)

// errNumberUnreadable reports a number check that could not read its inputs.
// Its message starts with "number check: " so a report can tell a stop of
// this check from the other stops of prepare and merge.
var errNumberUnreadable = errors.New("number check: cannot check the numbers the PR adds")

// NumberIssuesError reports the findings of the number check on the task and
// ADR numbers a PR adds. A caller prints each finding with its Line method,
// one line each.
type NumberIssuesError struct {
	Issues []numreserve.AddedNumberIssue
}

// Error implements error.
func (e *NumberIssuesError) Error() string {
	return fmt.Sprintf("number check: %d finding(s) on the numbers the PR adds", len(e.Issues))
}

// errUnexpectedGitOutput reports git output a check cannot parse. It is
// always wrapped in the error the calling check reports, which is what
// callers match.
var errUnexpectedGitOutput = errors.New("unexpected git output")

// errCorrectionUnreadable reports that the correction lines of the PR's
// commits could not be read: the repository is shallow, a ref did not
// resolve, rev-list or cat-file failed or printed an unexpected form, or the
// trailer reading failed. The preparation still holds. Its message starts
// with "correction check: " so a report can tell a stop of this check from
// the other stops.
var errCorrectionUnreadable = errors.New("correction check: cannot read the correction lines of the PR's commits")

// errCeilingNotListable reports a temporary directory whose parent holds the
// path list separator, so GIT_CEILING_DIRECTORIES cannot name it.
var errCeilingNotListable = errors.New("the temporary directory's parent cannot be one GIT_CEILING_DIRECTORIES entry")

// errMergeNotObjectID reports a merge commit ID that is not a full object
// ID, so it is never passed to git.
var errMergeNotObjectID = errors.New("the merge commit is not a full commit ID")

// errCorrectionMismatch reports that the drops, the subject, or the body do
// not match the correction lines of the range. Its message starts with
// "correction check: ".
var errCorrectionMismatch = errors.New("correction check: the message does not match the PR's correction lines")

// errCorrectionsNotCarried reports that the post-merge comparison found a
// difference or could not read the merge commit. Its message starts with
// "post-merge check: ", because the PR is merged by then and no preparation
// is left to discard.
var errCorrectionsNotCarried = errors.New("post-merge check: the merged commit does not carry the body's correction lines")

// errInvalidDrop reports a --drop or --drop-rejected value of the wrong form,
// or a line named twice.
var errInvalidDrop = errors.New("invalid drop")

// errNotLineNumber reports a number that is not a positive decimal without a
// sign or a leading zero that fits an int.
var errNotLineNumber = errors.New("not a positive decimal line number without a sign or a leading zero")

// CorrectionMismatchError reports why the message does not match. Every
// line field holds shown forms, so a line from the body cannot disturb the
// terminal. Error starts with "correction check: "; Unwrap returns
// errCorrectionMismatch.
type CorrectionMismatchError struct {
	Missing         []string       // in the block, not in the body
	Extra           []string       // in the body (or the subject), not in the block
	NotParagraph    bool           // the reserved-prefix lines are not one paragraph of their own
	TrailersChanged bool           // the block changes which trailers git reads from the body
	Undeclared      []RejectedLine // rejected lines with no --drop-rejected
	UnknownDrops    []string       // --drop or --drop-rejected values that name no line
}

// reasons returns one entry for each kind of reason the error holds, in the
// order Error lists them.
func (e *CorrectionMismatchError) reasons() []string {
	var reasons []string
	add := func(n int, what string) {
		if n > 0 {
			reasons = append(reasons, fmt.Sprintf("%d %s", n, what))
		}
	}
	add(len(e.Missing), "missing line(s)")
	add(len(e.Extra), "extra line(s)")
	if e.NotParagraph {
		reasons = append(reasons, "the lines are not one paragraph of their own")
	}
	if e.TrailersChanged {
		reasons = append(reasons, "the lines change which trailers git reads")
	}
	add(len(e.Undeclared), "rejected line(s) without --drop-rejected")
	add(len(e.UnknownDrops), "drop(s) naming no line")
	return reasons
}

// Error counts each reason; a caller prints the lines from the fields.
func (e *CorrectionMismatchError) Error() string {
	return errCorrectionMismatch.Error() + ": " + strings.Join(e.reasons(), "; ")
}

// Unwrap returns errCorrectionMismatch.
func (e *CorrectionMismatchError) Unwrap() error { return errCorrectionMismatch }

// CorrectionsNotCarriedError reports the post-merge comparison's result.
// Error starts with "post-merge check: " and names MergeCommit; Unwrap
// returns errCorrectionsNotCarried.
type CorrectionsNotCarriedError struct {
	MergeCommit string
	Missing     []string // in the body, not in the merge commit (shown forms)
	Extra       []string // in the merge commit, not in the body (shown forms)
	Detail      string   // set when the merge commit could not be read
}

// Error names the merge commit, says that the merge is done, and
// counts the lines or gives why the commit could not be read.
func (e *CorrectionsNotCarriedError) Error() string {
	msg := fmt.Sprintf("%v: the PR is merged as %s; the merge is done, so do not discard or merge again", errCorrectionsNotCarried, e.MergeCommit)
	if e.Detail != "" {
		return msg + "; could not read the merged commit: " + e.Detail
	}
	return fmt.Sprintf("%s; %d missing line(s), %d extra line(s)", msg, len(e.Missing), len(e.Extra))
}

// Unwrap returns errCorrectionsNotCarried.
func (e *CorrectionsNotCarriedError) Unwrap() error { return errCorrectionsNotCarried }

// errInvalidBodyPart reports a summary, alternative summary, or tail file
// that is not of the accepted form. Its message starts with "body part: ".
var errInvalidBodyPart = errors.New("body part: not of the accepted form")

// BodyPart names a part build-body reads: the subject (only for the reason
// output-path), the summary, the alternative summary, or the tail. The
// values are in the order a BodyPartError lists them.
type BodyPart int

// unknownWord is what String returns for a value that names no part or
// reason.
const unknownWord = "unknown"

// The parts, in the order a BodyPartError lists them. The zero value is no
// part, so a missing assignment never reads as a real one.
const (
	_ BodyPart = iota
	PartSubject
	PartSummary
	PartAltSummary
	PartTail
)

// String returns the word the output shows for the part.
func (p BodyPart) String() string {
	switch p {
	case PartSubject:
		return "subject"
	case PartSummary:
		return "summary"
	case PartAltSummary:
		return "alt-summary"
	case PartTail:
		return "tail"
	default:
		return unknownWord
	}
}

// BodyPartReason names why a part is not of the accepted form. The values are
// in the order a BodyPartProblem lists them.
type BodyPartReason int

// The reasons, in the order a BodyPartProblem lists them. The zero value is
// no reason.
const (
	_ BodyPartReason = iota
	// ReasonOutputPath: the part's path is one of the two body files.
	ReasonOutputPath
	// ReasonSameAsSummary: the alternative summary's path is the summary's.
	ReasonSameAsSummary
	// ReasonEmpty: the summary has no byte.
	ReasonEmpty
	ReasonNUL
	ReasonCR
	ReasonInvalidUTF8
	ReasonBOM
	// ReasonNoFinalLF: the last line is not ended by an LF.
	ReasonNoFinalLF
	// ReasonLeadingEmptyLine: the first line is empty.
	ReasonLeadingEmptyLine
	// ReasonTrailingEmptyLine: the last line is empty.
	ReasonTrailingEmptyLine
)

// String returns the word the output shows for the reason.
func (r BodyPartReason) String() string {
	switch r {
	case ReasonOutputPath:
		return "output-path"
	case ReasonSameAsSummary:
		return "same-as-summary"
	case ReasonEmpty:
		return "empty"
	case ReasonNUL:
		return "nul"
	case ReasonCR:
		return "cr"
	case ReasonInvalidUTF8:
		return "invalid-utf8"
	case ReasonBOM:
		return "bom"
	case ReasonNoFinalLF:
		return "no-final-lf"
	case ReasonLeadingEmptyLine:
		return "leading-empty-line"
	case ReasonTrailingEmptyLine:
		return "trailing-empty-line"
	default:
		return unknownWord
	}
}

// BodyPartProblem is one failed part and its reasons, in the order of
// BodyPartReason.
type BodyPartProblem struct {
	Part    BodyPart
	Reasons []BodyPartReason
}

// BodyPartError lists, for each part that failed, why it failed, in the
// order subject, summary, alt-summary, tail. It never holds a part's
// content, so the error cannot carry a line a reviewer wrote. Unwrap returns
// errInvalidBodyPart.
type BodyPartError struct {
	Parts []BodyPartProblem
}

// Error counts the failed parts; a caller prints each part and reason.
func (e *BodyPartError) Error() string {
	return fmt.Sprintf("%v: %d part(s)", errInvalidBodyPart, len(e.Parts))
}

// Unwrap returns errInvalidBodyPart.
func (e *BodyPartError) Unwrap() error { return errInvalidBodyPart }

// BodyVersion names a version of the body build-body writes: the one built
// from the summary, or the one built from the alternative summary.
type BodyVersion int

// The versions, in the order a BodyMismatchError lists them. The zero value
// is no version.
const (
	_ BodyVersion = iota
	VersionBody
	VersionAltBody
)

// String returns the word the output shows for the version.
func (v BodyVersion) String() string {
	switch v {
	case VersionBody:
		return "body"
	case VersionAltBody:
		return "alt-body"
	default:
		return unknownWord
	}
}

// VersionMismatch is one version that failed the correction check and why.
type VersionMismatch struct {
	Version  BodyVersion
	Mismatch *CorrectionMismatchError
}

// BodyMismatchError lists the versions of the body that did not pass the
// correction check, in the order body, alt-body. It is not a
// *CorrectionMismatchError: a caller that reads the drops' own mismatch
// (a drop that names no line, a rejected line no drop declares) finds that
// type, and this one only when a built body does not match. Unwrap returns
// errCorrectionMismatch.
type BodyMismatchError struct {
	Versions []VersionMismatch
}

// Error starts like a CorrectionMismatchError and counts the reasons of each
// version.
func (e *BodyMismatchError) Error() string {
	parts := make([]string, 0, len(e.Versions))
	for _, v := range e.Versions {
		parts = append(parts, fmt.Sprintf("%s: %d reason(s)", v.Version, len(v.Mismatch.reasons())))
	}
	return errCorrectionMismatch.Error() + ": " + strings.Join(parts, "; ")
}

// Unwrap returns errCorrectionMismatch.
func (e *BodyMismatchError) Unwrap() error { return errCorrectionMismatch }

// errPreviousNotDiscarded reports that prepare --discard-state could not
// remove the previous preparation, so it read no PR and created nothing.
var errPreviousNotDiscarded = errors.New("cannot discard the previous preparation; nothing was prepared")

// PreviousDiscardedError wraps an error of Reprepare that happened after the
// previous preparation was removed. Dir is the removed work directory;
// LeftDir is the new work directory Reprepare created but could not remove,
// or empty. Error is the wrapped error's text as it is, so a caller that
// prints it prints what prepare prints. Unwrap returns Err.
type PreviousDiscardedError struct {
	Dir     string
	LeftDir string
	Err     error
}

// Error returns the wrapped error's text.
func (e *PreviousDiscardedError) Error() string { return e.Err.Error() }

// Unwrap returns the wrapped error.
func (e *PreviousDiscardedError) Unwrap() error { return e.Err }
