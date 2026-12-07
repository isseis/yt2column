package fixprguard

import (
	"regexp"
	"strings"
)

// The result file's fixed words. The prompt's result format section and the
// result file check are both written from these, so the format the reviewer
// is told is the format the take phase accepts.
const (
	relayHeaderModel  = "Relay-Review-Model"
	relayHeaderFamily = "Relay-Review-Family"
	relayHeaderRange  = "Relay-Review-Range"
	relayHeaderPrompt = "Relay-Review-Prompt"
	// relayHeaderEnd ends the header block.
	relayHeaderEnd = "Relay-Review-End"
	// relayNoFindings is the one line that follows the header of a result
	// with no finding.
	relayNoFindings = "No findings."
	// relayFindingPrefix starts a finding's delimiter line, "### F<n>".
	relayFindingPrefix = "### F"

	// maxRelayFindings is the most findings a result file may hold.
	maxRelayFindings = 30
	// maxRelayResultBytes is the largest result file accepted: 1 MiB.
	maxRelayResultBytes = 1 << 20
	// maxRelayModelLength is the longest model value, in bytes.
	maxRelayModelLength = 100
	// maxRelayLocationLength is the longest location value, in bytes.
	maxRelayLocationLength = 200
	// relayMinFence is the shortest run of '`' or '~' that opens a code block.
	relayMinFence = 3

	// relayLocationPRBody is the location of a problem only in the PR body.
	relayLocationPRBody = "pr-body"
	// relayLocationCommitPrefix starts the location of a problem in a commit
	// message: the prefix and a 40-digit lowercase hex commit ID.
	relayLocationCommitPrefix = "commit:"
)

// relayHeaderItems lists the four header items in the order the prompt
// shows them; a result file may hold them in any order.
func relayHeaderItems() []string {
	return []string{relayHeaderModel, relayHeaderFamily, relayHeaderRange, relayHeaderPrompt}
}

// relayField is one field of a finding: its heading and whether every
// finding must hold it.
type relayField struct {
	name     string
	required bool
	// meaning is what the prompt asks the reviewer to write in it.
	meaning string
}

const (
	relayFieldLocation     = "Location"
	relayFieldProblem      = "Problem"
	relayFieldIntroduced   = "Introduced"
	relayFieldHarm         = "Harm"
	relayFieldVerification = "Verification"
	relayFieldSeverity     = "Severity"
	relayFieldSuggestion   = "Suggestion"
)

// relayFields lists a finding's fields in the order the prompt shows them.
func relayFields() []relayField {
	return []relayField{
		{relayFieldLocation, true, "where the problem is, in one of the location forms below"},
		{relayFieldProblem, true, "what is wrong"},
		{relayFieldIntroduced, true, "this-pr if this PR introduced it, pre-existing if it was there before"},
		{relayFieldHarm, true, "the path from the problem to concrete harm, and why no later defense stops it"},
		{relayFieldVerification, true, "how you confirmed it: a reproduction, a breakage you made and saw fail, a calculation, or the lines you quote"},
		{relayFieldSeverity, false, "one of the severity values below"},
		{relayFieldSuggestion, false, "how to fix it"},
	}
}

// relaySeverity is one severity value a reviewer may give and what decides it.
type relaySeverity struct {
	value      string
	definition string
}

// relaySeverities lists the three severity values, from the most severe.
func relaySeverities() []relaySeverity {
	return []relaySeverity{
		{"critical", "loss of data or files, a wrong pass (a required test, check, or review gate is skipped), a leaked secret, or a broken trust boundary"},
		{"medium", "a malfunction that is not critical, a test that cannot fail, or a contradiction with the requirements, the design, or the plan"},
		{"minor", "anything else"},
	}
}

// relayLocationForm is one location kind as the prompt shows it.
type relayLocationForm struct {
	form    string
	meaning string
}

// relayLocationForms lists the location kinds in the order they are matched.
func relayLocationForms() []relayLocationForm {
	return []relayLocationForm{
		{relayLocationPRBody, "a problem only in the PR description"},
		{relayLocationCommitPrefix + "<40-digit lowercase hex commit ID>", "a problem in the message of a commit in the range"},
		{"<path>:<line> or <path>:<start>-<end>", "lines of a file; lines count from 1 and start is not after end"},
		{"<path>", "a whole file, or something missing from it (a test, for example)"},
	}
}

// relayLocationRejectedChars are the characters no location value holds,
// besides white space, control characters, and non-ASCII characters.
const relayLocationRejectedChars = "@`#|<>[]"

// relayModelRejectedChars are the characters no model value holds.
const relayModelRejectedChars = "@`<>[]|#"

// closingReference matches a closing keyword (close, fix, resolve, and their
// -s and -d forms, in any letter case) followed by an issue reference (#<n>,
// <owner>/<repo>#<n>, or an issue or pull request URL), the form GitHub
// would act on in a PR description or a commit message.
var closingReference = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\b:?\s+(?:#[0-9]+|[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+#[0-9]+|https?://\S+/(?:issues|pull)/[0-9]+)`)

// validRelayModel reports whether s is a model value the relay review writes
// into the prompt and the PR description: 1 to maxRelayModelLength printable
// ASCII characters, spaces allowed but not leading, trailing, or alone, none
// of relayModelRejectedChars, and no closing keyword followed by an issue
// reference. The value is compared as given and never repaired.
func validRelayModel(s string) bool {
	if s == "" || len(s) > maxRelayModelLength || s[0] == ' ' || s[len(s)-1] == ' ' {
		return false
	}
	for i := range len(s) {
		if c := s[i]; c < ' ' || c > '~' {
			return false
		}
	}
	return !strings.ContainsAny(s, relayModelRejectedChars) && !closingReference.MatchString(s)
}
