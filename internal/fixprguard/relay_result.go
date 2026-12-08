package fixprguard

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/isseis/yt2column/internal/relayinputs"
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
		{"<path>:<line> or <path>:<start>-<end>", "lines of a file; lines count from 1, each line number is 1 to " + strconv.Itoa(maxRelayLineDigits) + " decimal digits with no leading zero, and start is not after end"},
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

// RelayRejection names the rule a result file broke. A rejection refuses the
// whole file: no finding of it is judged.
type RelayRejection string

// The rules a result file is rejected by.
const (
	RejectEncoding RelayRejection = "encoding"
	RejectTooLarge RelayRejection = "too-large"
	RejectHeader   RelayRejection = "header"
	RejectPromptID RelayRejection = "prompt-id"
	RejectRange    RelayRejection = "range"
	RejectFindings RelayRejection = "findings"
)

// ResultRejectedError is a rejected result file. It names the rule only,
// never a value of the file.
type ResultRejectedError struct {
	Rule RelayRejection
}

func (e *ResultRejectedError) Error() string {
	return ErrResultRejected.Error() + ": " + string(e.Rule)
}

// Unwrap lets errors.Is match ErrResultRejected.
func (e *ResultRejectedError) Unwrap() error { return ErrResultRejected }

func rejectResult(rule RelayRejection) error { return &ResultRejectedError{Rule: rule} }

// MarshalText names the rule for the stop output.
func (r RelayRejection) MarshalText() ([]byte, error) { return []byte(r), nil }

// RelayRejections lists every rule a result file can be rejected by.
func RelayRejections() []RelayRejection {
	return []RelayRejection{RejectEncoding, RejectTooLarge, RejectHeader, RejectPromptID, RejectRange, RejectFindings}
}

// LocationKinds lists every kind of a well-formed finding's location.
func LocationKinds() []LocationKind {
	return []LocationKind{LocationFileLines, LocationFile, LocationPRBody, LocationCommit}
}

// Comparisons lists every comparison result relay-take prints.
func Comparisons() []Comparison {
	return []Comparison{ComparisonNone, ComparisonDifferent, ComparisonIncomparable, ComparisonSame}
}

// LocationKind is the kind of a finding's location. The zero value is not a
// kind.
type LocationKind int

// The location kinds.
const (
	LocationInvalid LocationKind = iota
	LocationFileLines
	LocationFile
	LocationPRBody
	LocationCommit
)

// MarshalText names the kind for the JSON output.
func (k LocationKind) MarshalText() ([]byte, error) {
	switch k {
	case LocationFileLines:
		return []byte("file-lines"), nil
	case LocationFile:
		return []byte("file"), nil
	case LocationPRBody:
		return []byte("pr-body"), nil
	case LocationCommit:
		return []byte("commit"), nil
	default:
		return nil, errUnknownEnum
	}
}

// FindingIndex is one well-formed finding's number, location, and the
// reviewer's severity (empty when it gave none, or a value not one of the
// three). Path is set for the two file kinds, Start and End for file lines,
// and Commit for a commit message.
type FindingIndex struct {
	Number   int          `json:"number"`
	Kind     LocationKind `json:"kind"`
	Path     string       `json:"path,omitempty"`
	Start    int          `json:"start,omitempty"`
	End      int          `json:"end,omitempty"`
	Commit   string       `json:"commit,omitempty"`
	Severity string       `json:"severity,omitempty"`
}

// relayLocations is what a location must name: a path the range changed or
// that git tracks at HEAD (git-ignored paths and paths under .git left out by
// the caller), and a commit of the range.
type relayLocations struct {
	paths   map[string]struct{}
	commits map[string]struct{}
}

// relayFinding is one finding of a result file: its number and its text
// after the delimiter line.
type relayFinding struct {
	number int
	lines  []string
}

// relayResult is a result file that passed the check.
type relayResult struct {
	model  string
	family relayinputs.Family
	// findings are the well-formed findings, in order.
	findings []FindingIndex
	// bodies are the texts of the well-formed findings, in the same order.
	bodies []string
	// malformed are the numbers of the findings whose fields do not pass.
	malformed []int
}

// checkRelayResult checks a result file against the prompt's values. Contract:
// the file is untrusted. It is accepted only in the form the prompt's format
// section gives, and never repaired; a rejection names only the rule
// (too-large, encoding, header, prompt-id, range, findings, in that order of
// checking: a file cut at the cap may end inside a UTF-8 sequence), and a finding whose fields do not pass is returned by number
// only. data holds at most maxRelayResultBytes+1 bytes of the file.
func checkRelayResult(data []byte, values relayValues, loc relayLocations) (relayResult, error) {
	if len(data) > maxRelayResultBytes {
		return relayResult{}, rejectResult(RejectTooLarge)
	}
	if !validRelayEncoding(data) {
		return relayResult{}, rejectResult(RejectEncoding)
	}
	lines := strings.Split(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	header, rest, err := parseRelayHeader(lines)
	if err != nil {
		return relayResult{}, err
	}
	if header.prompt != values.prompt.String() {
		return relayResult{}, rejectResult(RejectPromptID)
	}
	if header.rng != values.rng.Base+".."+values.rng.Head {
		return relayResult{}, rejectResult(RejectRange)
	}
	findings, err := splitRelayFindings(rest)
	if err != nil {
		return relayResult{}, err
	}
	result := relayResult{model: header.model, family: header.family}
	for _, f := range findings {
		index, body, ok := checkRelayFinding(f, loc)
		if !ok {
			result.malformed = append(result.malformed, f.number)
			continue
		}
		result.findings = append(result.findings, index)
		result.bodies = append(result.bodies, body)
	}
	return result, nil
}

// utf8BOM is the byte order mark in UTF-8.
const utf8BOM = "\xef\xbb\xbf"

// validRelayEncoding reports valid UTF-8 with no byte order mark and no
// control character but line feed and tab (NUL, CR, DEL, and C1 included).
func validRelayEncoding(data []byte) bool {
	if !utf8.Valid(data) || bytes.HasPrefix(data, []byte(utf8BOM)) {
		return false
	}
	return !strings.ContainsFunc(string(data), func(r rune) bool {
		return r != '\n' && r != '\t' && unicode.IsControl(r)
	})
}

// relayHeader is the header of a result file once each item passed its form.
type relayHeader struct {
	model  string
	family relayinputs.Family
	rng    string
	prompt string
}

// relayRangeForm is the form of the header's range.
var relayRangeForm = regexp.MustCompile(`^[0-9a-f]{40}\.\.[0-9a-f]{40}$`)

// parseRelayHeader reads the header from the first line: the four items, each
// once, in any order, with no other line, ended by relayHeaderEnd. Anything
// else, and an item value of another form, is the header rule. It returns the
// lines after the end line.
func parseRelayHeader(lines []string) (relayHeader, []string, error) {
	values := map[string]string{}
	for i, line := range lines {
		if line == relayHeaderEnd {
			if len(values) != len(relayHeaderItems()) {
				return relayHeader{}, nil, rejectResult(RejectHeader)
			}
			h, err := relayHeaderFrom(values)
			return h, lines[i+1:], err
		}
		name, value, ok := strings.Cut(line, ": ")
		if !ok || !slices.Contains(relayHeaderItems(), name) {
			return relayHeader{}, nil, rejectResult(RejectHeader)
		}
		if _, dup := values[name]; dup {
			return relayHeader{}, nil, rejectResult(RejectHeader)
		}
		values[name] = value
	}
	return relayHeader{}, nil, rejectResult(RejectHeader)
}

func relayHeaderFrom(values map[string]string) (relayHeader, error) {
	h := relayHeader{model: values[relayHeaderModel], rng: values[relayHeaderRange], prompt: values[relayHeaderPrompt]}
	family, err := relayinputs.ParseFamily(values[relayHeaderFamily])
	if err != nil || !validRelayModel(h.model) || !relayRangeForm.MatchString(h.rng) {
		return relayHeader{}, rejectResult(RejectHeader)
	}
	if _, err := ParseRelayPromptID(h.prompt); err != nil {
		return relayHeader{}, rejectResult(RejectHeader)
	}
	h.family = family
	return h, nil
}

// relayHeaderLine matches a line in the form of a header item or the end
// line; one inside a finding, outside a code block, rejects the file.
var relayHeaderLine = regexp.MustCompile(`^Relay-Review-(?:[A-Za-z-]+: |End$)`)

// relayDelimiter matches a finding's delimiter line and captures its number.
// A number with a leading zero or of any length is still a delimiter, so the
// sequence check (a string comparison) rejects it instead of reading the line
// as text of the finding before it.
var relayDelimiter = regexp.MustCompile(`^### F([0-9]+)$`)

// relayFence tells a code block's opening line and returns its character and
// its length; a line that is not one returns zero.
func relayFence(line string) (byte, int) {
	if line == "" || (line[0] != '`' && line[0] != '~') {
		return 0, 0
	}
	n := len(line) - len(strings.TrimLeft(line, line[:1]))
	if n < relayMinFence {
		return 0, 0
	}
	return line[0], n
}

// closesFence reports whether line is only c, at least n times.
func closesFence(line string, c byte, n int) bool {
	return len(line) >= n && strings.Trim(line, string(c)) == ""
}

// splitRelayFindings reads what follows the header: empty lines, then
// either relayNoFindings alone (with only empty lines after it) or findings
// numbered from 1, at most maxRelayFindings. Outside a code block, a header
// item or relayNoFindings inside a finding, a delimiter out of sequence, a
// non-empty line before the first finding, and a code block left open are
// the findings rule.
func splitRelayFindings(lines []string) ([]relayFinding, error) {
	i := 0
	for i < len(lines) && lines[i] == "" {
		i++
	}
	if i == len(lines) {
		return nil, rejectResult(RejectFindings)
	}
	if lines[i] == relayNoFindings {
		for _, line := range lines[i+1:] {
			if line != "" {
				return nil, rejectResult(RejectFindings)
			}
		}
		return nil, nil
	}
	var findings []relayFinding
	var fence byte
	var fenceLen int
	for _, line := range lines[i:] {
		if fence != 0 {
			if closesFence(line, fence, fenceLen) {
				fence = 0
			}
			findings[len(findings)-1].lines = append(findings[len(findings)-1].lines, line)
			continue
		}
		if m := relayDelimiter.FindStringSubmatch(line); m != nil {
			if m[1] != strconv.Itoa(len(findings)+1) || len(findings) == maxRelayFindings {
				return nil, rejectResult(RejectFindings)
			}
			findings = append(findings, relayFinding{number: len(findings) + 1})
			continue
		}
		if findings == nil || line == relayNoFindings || relayHeaderLine.MatchString(line) {
			return nil, rejectResult(RejectFindings)
		}
		fence, fenceLen = relayFence(line)
		findings[len(findings)-1].lines = append(findings[len(findings)-1].lines, line)
	}
	if fence != 0 {
		return nil, rejectResult(RejectFindings)
	}
	return findings, nil
}

// relayFieldLine matches a line that starts a field: a word of ASCII letters
// and '-' starting with a capital letter, a colon, and a space.
var relayFieldLine = regexp.MustCompile(`^([A-Z][A-Za-z-]*): `)

// checkRelayFinding reads a finding's fields. A code block opens only at the
// start of a line, as splitRelayFindings reads it. Outside a code block, a line in
// the form of relayFieldLine starts a field (a heading not among relayFields
// is an unknown field), and other lines continue the field before them. The
// finding is well-formed when no non-empty line comes before the first
// field, no field is unknown or repeated, every required field is there, no
// field's value is blank, and the location passes. It returns the index and
// the finding's text.
func checkRelayFinding(f relayFinding, loc relayLocations) (FindingIndex, string, bool) {
	known := map[string]relayField{}
	for _, field := range relayFields() {
		known[field.name] = field
	}
	values := map[string]*strings.Builder{}
	var current *strings.Builder
	var fence byte
	var fenceLen int
	for _, line := range f.lines {
		if fence == 0 {
			if m := relayFieldLine.FindStringSubmatch(line); m != nil {
				if _, ok := known[m[1]]; !ok {
					return FindingIndex{}, "", false
				}
				if _, dup := values[m[1]]; dup {
					return FindingIndex{}, "", false
				}
				current = &strings.Builder{}
				current.WriteString(strings.TrimPrefix(line, m[0]))
				values[m[1]] = current
				continue
			}
			fence, fenceLen = relayFence(line)
		} else if closesFence(line, fence, fenceLen) {
			fence = 0
		}
		if current == nil {
			if line != "" {
				return FindingIndex{}, "", false
			}
			continue
		}
		current.WriteString("\n" + line)
	}
	for _, field := range relayFields() {
		v, ok := values[field.name]
		if (field.required && !ok) || (ok && strings.TrimSpace(v.String()) == "") {
			return FindingIndex{}, "", false
		}
	}
	index, ok := parseRelayLocation(strings.TrimSpace(values[relayFieldLocation].String()), loc)
	if !ok {
		return FindingIndex{}, "", false
	}
	index.Number = f.number
	if v, ok := values[relayFieldSeverity]; ok {
		sev := strings.TrimSpace(v.String())
		if slices.ContainsFunc(relaySeverities(), func(s relaySeverity) bool { return s.value == sev }) {
			index.Severity = sev
		}
	}
	return index, strings.Join(f.lines, "\n"), true
}

// maxRelayLineDigits caps a line number's digits so it always fits an int;
// the prompt states the same limit (relayLocationForms).
const maxRelayLineDigits = 9

// relayLineNumber matches a line number: 1 or more, no leading zero (a form
// that is not the canonical number is rejected, not normalized), at most
// maxRelayLineDigits digits.
var relayLineNumber = regexp.MustCompile(`^[1-9][0-9]{0,` + strconv.Itoa(maxRelayLineDigits-1) + `}$`)

// parseRelayLocation reads a location in the order of relayLocationForms.
// The value holds no white space, control character, non-ASCII character, or
// relayLocationRejectedChars, and is at most maxRelayLocationLength bytes.
func parseRelayLocation(s string, loc relayLocations) (FindingIndex, bool) {
	if s == "" || len(s) > maxRelayLocationLength || strings.ContainsAny(s, relayLocationRejectedChars) {
		return FindingIndex{}, false
	}
	for i := range len(s) {
		if c := s[i]; c <= ' ' || c > '~' {
			return FindingIndex{}, false
		}
	}
	if s == relayLocationPRBody {
		return FindingIndex{Kind: LocationPRBody}, true
	}
	if commit, ok := strings.CutPrefix(s, relayLocationCommitPrefix); ok && validHex(commit, sha1OIDLength) {
		if _, inRange := loc.commits[commit]; !inRange {
			return FindingIndex{}, false
		}
		return FindingIndex{Kind: LocationCommit, Commit: commit}, true
	}
	if i := strings.LastIndexByte(s, ':'); i >= 0 {
		path, lines := s[:i], s[i+1:]
		startText, endText, isRange := strings.Cut(lines, "-")
		if !isRange {
			endText = startText
		}
		if relayLineNumber.MatchString(startText) && relayLineNumber.MatchString(endText) {
			start, _ := strconv.Atoi(startText)
			end, _ := strconv.Atoi(endText)
			if start > end || !relayPathKnown(path, loc) {
				return FindingIndex{}, false
			}
			return FindingIndex{Kind: LocationFileLines, Path: path, Start: start, End: end}, true
		}
	}
	if !relayPathKnown(s, loc) {
		return FindingIndex{}, false
	}
	return FindingIndex{Kind: LocationFile, Path: s}, true
}

// relayPathKnown reports a repository-relative path with no "." or ".."
// element, no empty element, and no leading "/", that names a file the range
// changed or git tracks at HEAD.
func relayPathKnown(path string, loc relayLocations) bool {
	for elem := range strings.SplitSeq(path, "/") {
		if elem == "" || elem == "." || elem == ".." {
			return false
		}
	}
	_, ok := loc.paths[path]
	return ok
}

// Comparison is the result of comparing the reviewer's family or series with
// one side's models (the authors, or the cross-checks). The zero value is
// invalid and never written.
type Comparison int

// The comparison results.
const (
	ComparisonInvalid Comparison = iota
	// ComparisonNone: the side has no model.
	ComparisonNone
	// ComparisonDifferent: no model of the side is the same.
	ComparisonDifferent
	// ComparisonIncomparable: no model is the same, and Other is on one side
	// of a comparison, or the reviewer's series is not known.
	ComparisonIncomparable
	// ComparisonSame: a model of the side is the same.
	ComparisonSame
)

// MarshalText names the result for the JSON output.
func (c Comparison) MarshalText() ([]byte, error) {
	switch c {
	case ComparisonNone:
		return []byte("none"), nil
	case ComparisonDifferent:
		return []byte("different"), nil
	case ComparisonIncomparable:
		return []byte("incomparable"), nil
	case ComparisonSame:
		return []byte("same"), nil
	default:
		return nil, errUnknownEnum
	}
}

// compareFamily compares the reviewer's family with every model of a side:
// the same when one model's family is the same (sameFamily; Other is never
// the same), else incomparable when Other is on either side of a
// comparison, else different; none when the side has no model.
func compareFamily(reviewer relayinputs.Family, models []relayModel) Comparison {
	switch {
	case len(models) == 0:
		return ComparisonNone
	case slices.ContainsFunc(models, func(m relayModel) bool { return sameFamily(reviewer, m.family) }):
		return ComparisonSame
	case reviewer == relayinputs.FamilyOther || slices.ContainsFunc(models, func(m relayModel) bool { return m.family == relayinputs.FamilyOther }):
		return ComparisonIncomparable
	default:
		return ComparisonDifferent
	}
}

// compareSeries compares the reviewer's series, which the user answered for
// the family they chose, with one side's models. A side with no model is
// none. A declared family other than the chosen one is incomparable, as the
// answer was about another family, and so is an unknown reviewer series (the
// user was asked for one only when the perspective changed). Otherwise a
// family result other than same is the series result too; with the same
// family, a model of that family with the reviewer's series is the same, and
// otherwise it is different.
func compareSeries(declared, chosen relayinputs.Family, series relayinputs.Series, models []relayModel) Comparison {
	c := compareFamily(declared, models)
	switch {
	case c == ComparisonNone:
		return c
	case declared != chosen, series.IsZero():
		return ComparisonIncomparable
	case c != ComparisonSame:
		return c
	}
	if slices.ContainsFunc(models, func(m relayModel) bool { return sameFamily(declared, m.family) && m.series == series }) {
		return ComparisonSame
	}
	return ComparisonDifferent
}

// formatRelayFindings writes the findings file: for each well-formed finding,
// a line F<n> and its text inside a Fence block, so the session reads the
// text as data and no line of it can end the block.
func formatRelayFindings(r relayResult, rand io.Reader) ([]byte, error) {
	var b bytes.Buffer
	for i, f := range r.findings {
		block, err := Fence([]byte(r.bodies[i]), rand)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "F%d\n%s", f.Number, block.Text)
	}
	return b.Bytes(), nil
}
