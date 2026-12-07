// Package planmarker reads implementation plan markers, implementation model
// requirements, old-value tables, and PR progress checkboxes from Markdown
// documents, and classifies the lines of a task document's Document Status
// table and change history (taskdoc.go). Both internal/decide and
// internal/chief share these readers so plan parsing follows one contract
// across decision tools and chief.
//
// All matching operates on raw byte slices without UTF-8 replacement and
// without scanner line-length limits.
package planmarker

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Canonical implementation model requirement values defined in
// .claude/commands/_context.md ("PR marker conventions").
const (
	ValueHigh               = "high"
	ValueStandardHighReview = "standard+high-review"
	ValueLow                = "low"
)

// ErrPlanForm reports a plan whose PR markers or PR progress checkboxes cannot
// be read in their fixed form: an unclosed code fence, a heading that looks
// like a PR marker heading but is not one, a repeated PR marker number, a
// PR's created or merged checkbox missing or repeated, or a line that looks
// like one of those checkboxes but is not one.
var ErrPlanForm = errors.New("planmarker: plan not in its fixed form")

// ErrEmptyURL reports an empty URL given to FindCreatedURLMatches.
var ErrEmptyURL = errors.New("planmarker: empty URL")

// ErrInvalidTarget reports a target string that is neither "single" nor a
// positive decimal PR number without a leading zero.
var ErrInvalidTarget = errors.New("planmarker: invalid target")

// Plan-text literals matching the Japanese implementation plans (CLAUDE.md,
// "Go Idioms"). The plan-text literals of the shared reading live in this
// package; the ones only internal/chief reads stay under its own exception.
var (
	markerHeadingSuffix = []byte(" 作成ポイント")
	prStructureHeading  = []byte("PR 構成")
	requirementField    = []byte("**実装モデル要件**: ")
	checkboxGreenGate   = []byte("グリーンゲート")
	checkboxPRCreated   = []byte("PR を作成した")
	checkboxPRMerged    = []byte("PR がマージされた")
	checkboxNextBranch  = []byte("次のブランチへ切り替えた")
	fullWidthOpenParen  = []byte("（")
	checklistMerged     = []byte(" マージ済み")
)

var (
	markerHeadingPrefix = []byte("### PR-")
	chapterThreePrefix  = []byte("## 3")
	contextMarkerHeader = []byte("### PR marker conventions")
	oldRowPrefix        = []byte("| `")
	oldRowSep           = []byte("` | `")
	oldRowSuffix        = []byte("` |")
	colonSpace          = []byte(": ")
)

const (
	maxFenceIndent   = 3
	minFenceRun      = 3
	chapterLevel     = 2
	checkboxTokenLen = 3 // "[ ]", "[x]", or "[-]"
)

// Line is one line of a Markdown document, with whether a code fence holds it.
type Line struct {
	text       []byte
	fenced     bool
	fenceDelim bool
	hasCR      bool
}

// Text returns a copy of the line's bytes with at most one trailing CR removed.
func (l Line) Text() []byte { return bytes.Clone(l.text) }

// Fenced reports whether the line is inside a fenced code block (including the
// opening and closing fence lines).
func (l Line) Fenced() bool { return l.fenced }

// HasCR reports whether the raw line ended with a CR before LF (or end of doc).
func (l Line) HasCR() bool { return l.hasCR }

// Lines splits doc into lines by the fence rule: a fence marker is a run of
// three or more '`' or '~' indented by at most three ASCII spaces (no tab); a
// fence closes only on a run of the same character at least as long, with only
// spaces or tabs after it. unclosed is true when a fence never closes.
//
// Contract: operates on raw bytes with no line-length limit and strips at most
// one trailing '\n' at EOF (matching awk record splitting) and one trailing
// '\r' per line (recording it in Line.HasCR).
func Lines(doc []byte) (lines []Line, unclosed bool) {
	if len(doc) == 0 {
		return nil, false
	}
	if doc[len(doc)-1] == '\n' {
		doc = doc[:len(doc)-1]
	}
	inFence := false
	var fenceChar byte
	fenceLen := 0
	for raw := range bytes.SplitSeq(doc, []byte("\n")) {
		hasCR := len(raw) > 0 && raw[len(raw)-1] == '\r'
		if hasCR {
			raw = raw[:len(raw)-1]
		}
		ok, char, run, rest := fenceMarker(raw)
		switch {
		case ok && !inFence:
			inFence, fenceChar, fenceLen = true, char, run
			lines = append(lines, Line{text: raw, fenced: true, fenceDelim: true, hasCR: hasCR})
		case ok && char == fenceChar && run >= fenceLen && isSpacesAndTabs(rest):
			inFence = false
			lines = append(lines, Line{text: raw, fenced: true, fenceDelim: true, hasCR: hasCR})
		default:
			lines = append(lines, Line{text: raw, fenced: inFence, hasCR: hasCR})
		}
	}
	return lines, inFence
}

func fenceMarker(line []byte) (ok bool, char byte, run int, rest []byte) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	if indent > maxFenceIndent || indent >= len(line) {
		return false, 0, 0, nil
	}
	c := line[indent]
	if c != '`' && c != '~' {
		return false, 0, 0, nil
	}
	t := line[indent:]
	for run < len(t) && t[run] == c {
		run++
	}
	if run < minFenceRun {
		return false, 0, 0, nil
	}
	return true, c, run, t[run:]
}

func isSpacesAndTabs(b []byte) bool {
	for _, c := range b {
		if c != ' ' && c != '\t' {
			return false
		}
	}
	return true
}

// Target names where a plan holds a PR's values: a PR marker's number, or the
// single-PR record of a plan without markers. The zero value is invalid.
type Target struct {
	single bool
	number string
}

// ParseTarget accepts "single" or a decimal PR number with no leading zero, of
// any length.
//
// Contract: rejects empty strings, "0", leading zeros, signs, and non-digits
// with ErrInvalidTarget.
func ParseTarget(s string) (Target, error) {
	if s == "single" {
		return Target{single: true}, nil
	}
	if len(s) == 0 || s[0] < '1' || s[0] > '9' {
		return Target{}, fmt.Errorf("%w: %q", ErrInvalidTarget, s)
	}
	for i := 1; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return Target{}, fmt.Errorf("%w: %q", ErrInvalidTarget, s)
		}
	}
	return Target{number: s}, nil
}

// IsSingle reports whether t targets a plan without PR markers.
func (t Target) IsSingle() bool { return t.single }

// Number returns the decimal PR number, or "" for single or the zero value.
func (t Target) Number() string { return t.number }

// String returns "single", the PR number, or "" for the zero value.
func (t Target) String() string {
	if t.single {
		return "single"
	}
	return t.number
}

func (t Target) valid() bool { return t.single || t.number != "" }

// Place is the outcome of looking for a field line of a target. The zero value
// is PlaceMultiple (fail-closed).
type Place int

const (
	// PlaceMultiple reports more than one place, an unclosed fence, a field line
	// inside a fence of the target section, a PR marker heading when target is
	// single, or an invalid target/field.
	PlaceMultiple Place = iota
	// PlaceNoSection reports that the plan has no section for the target.
	PlaceNoSection
	// PlaceAbsent reports that the target section exists but has no field line.
	PlaceAbsent
	// PlaceValue reports exactly one field line in the target section.
	PlaceValue
)

// LocateField finds the line starting with field (such as the implementation
// model requirement prefix) in target's section and returns the place and the
// rest of the line trimmed of ASCII spaces, tabs, and CRs.
//
// Contract: an invalid Target, empty field, unclosed fence, field inside a
// fence in the target section, PR marker heading when target is single, or
// multiple matching sections/values returns PlaceMultiple.
func LocateField(plan []byte, target Target, field []byte) (Place, []byte) {
	if !target.valid() || len(field) == 0 {
		return PlaceMultiple, nil
	}
	lines, unclosed := Lines(plan)
	st := fieldScan{target: target, field: field}
	for _, l := range lines {
		st.step(l)
	}
	return st.result(unclosed)
}

type fieldScan struct {
	target       Target
	field        []byte
	inSec        bool
	inChapter3   bool
	markers      int
	sections     int
	values       int
	fencedValues int
	value        []byte
}

func (s *fieldScan) step(l Line) {
	if l.fenceDelim {
		return
	}
	if l.fenced {
		if s.inSec && bytes.HasPrefix(l.text, s.field) {
			s.fencedValues++
		}
		return
	}
	if s.target.single && isLooseMarkerHeading(l.text) {
		s.markers++
	}
	if isAnyHeading(l.text) {
		s.inSec, s.inChapter3 = stepSection(l.text, s.target, s.inChapter3)
		if s.inSec {
			s.sections++
		}
		return
	}
	if s.inSec && bytes.HasPrefix(l.text, s.field) {
		s.values++
		s.value = trimSpacesTabCR(l.text[len(s.field):])
	}
}

func (s *fieldScan) result(unclosed bool) (Place, []byte) {
	switch {
	case unclosed || s.markers > 0 || s.fencedValues > 0:
		return PlaceMultiple, nil
	case s.sections == 0:
		return PlaceNoSection, nil
	case s.sections > 1 || s.values > 1:
		return PlaceMultiple, nil
	case s.values == 0:
		return PlaceAbsent, nil
	default:
		return PlaceValue, bytes.Clone(s.value)
	}
}

func stepSection(line []byte, target Target, inChapter3 bool) (inSec, nextChapter3 bool) {
	if !target.single {
		return matchesMarkerHeading(line, target.number), inChapter3
	}
	if headingLevel(line) <= chapterLevel {
		return false, isChapterThree(line)
	}
	name := stripHeadingMarker(line)
	name = stripSectionNumber(name)
	return inChapter3 && bytes.Equal(trimSpacesTabCR(name), prStructureHeading), inChapter3
}

func isAnyHeading(line []byte) bool {
	lvl := headingLevel(line)
	return lvl > 0 && lvl < len(line) && (line[lvl] == ' ' || line[lvl] == '\t')
}

func headingLevel(line []byte) int {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	return n
}

func stripHeadingMarker(line []byte) []byte {
	i := headingLevel(line)
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return line[i:]
}

func isChapterThree(line []byte) bool {
	if !bytes.HasPrefix(line, chapterThreePrefix) || len(line) <= len(chapterThreePrefix) {
		return false
	}
	next := line[len(chapterThreePrefix)]
	return next == '.' || next == ' ' || next == '\t'
}

// LooksLikeMarkerHeading reports whether line starts like the heading of a
// PR marker: "### PR-", one or more ASCII digits, and the marker heading
// suffix, followed by anything. Every marker heading (IsMarkerHeading) looks
// like one; what a reader does with a line that looks like one but is not a
// marker heading is its own rule (internal/chief rejects the plan).
//
// Contract: matches raw bytes exactly (the caller strips a trailing CR); it is
// the rule by which LocateField finds a plan with markers for the single
// target.
func LooksLikeMarkerHeading(line []byte) bool { return isLooseMarkerHeading(line) }

func isLooseMarkerHeading(line []byte) bool {
	if !bytes.HasPrefix(line, markerHeadingPrefix) {
		return false
	}
	rest := line[len(markerHeadingPrefix):]
	n := 0
	for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
		n++
	}
	if n == 0 {
		return false
	}
	return bytes.HasPrefix(rest[n:], markerHeadingSuffix)
}

func matchesMarkerHeading(line []byte, num string) bool {
	if !bytes.HasPrefix(line, markerHeadingPrefix) {
		return false
	}
	rest := line[len(markerHeadingPrefix):]
	if !bytes.HasPrefix(rest, []byte(num)) {
		return false
	}
	return isMarkerHeadingTail(rest[len(num):])
}

// IsMarkerHeading reports whether line is the heading of a PR marker of any
// number: "### PR-", one or more ASCII digits, the marker heading suffix
// (a space and the plan's "PR checkpoint" word), then ':' or only spaces and
// tabs to the end of the line.
//
// Contract: matches raw bytes exactly (the caller strips a trailing CR); a
// heading of another level, a number without digits, or other text after the
// suffix is not a marker heading.
func IsMarkerHeading(line []byte) bool {
	rest, ok := bytes.CutPrefix(line, markerHeadingPrefix)
	if !ok {
		return false
	}
	n := 0
	for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
		n++
	}
	return n > 0 && isMarkerHeadingTail(rest[n:])
}

// isMarkerHeadingTail reports whether rest, the text after a marker heading's
// number, is the suffix followed by ':' or only spaces and tabs.
func isMarkerHeadingTail(rest []byte) bool {
	if !bytes.HasPrefix(rest, markerHeadingSuffix) {
		return false
	}
	tail := rest[len(markerHeadingSuffix):]
	if len(tail) > 0 && tail[0] == ':' {
		return true
	}
	return isSpacesAndTabs(tail)
}

// stripSectionNumber removes a leading section number matching
// ^[0-9]+(\.[0-9]+)*\.?[ \t]+ from b; otherwise it returns b unchanged.
func stripSectionNumber(b []byte) []byte {
	i := 0
	for i < len(b) && b[i] >= '0' && b[i] <= '9' {
		i++
	}
	if i == 0 {
		return b
	}
	for i+1 < len(b) && b[i] == '.' && b[i+1] >= '0' && b[i+1] <= '9' {
		i++
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	}
	if i < len(b) && b[i] == '.' {
		i++
	}
	wsStart := i
	for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
		i++
	}
	if i == wsStart {
		return b
	}
	return b[i:]
}

func trimSpacesTabCR(b []byte) []byte {
	start := 0
	for start < len(b) && (b[start] == ' ' || b[start] == '\t' || b[start] == '\r') {
		start++
	}
	end := len(b)
	for end > start && (b[end-1] == ' ' || b[end-1] == '\t' || b[end-1] == '\r') {
		end--
	}
	return b[start:end]
}

func trimSpacesTabs(b []byte) []byte {
	start := 0
	for start < len(b) && (b[start] == ' ' || b[start] == '\t') {
		start++
	}
	end := len(b)
	for end > start && (b[end-1] == ' ' || b[end-1] == '\t') {
		end--
	}
	return b[start:end]
}

func trimRightSpacesTabs(b []byte) []byte {
	end := len(b)
	for end > 0 && (b[end-1] == ' ' || b[end-1] == '\t') {
		end--
	}
	return b[:end]
}

// OldValues maps old implementation model requirement values to their
// canonical values, read from _context.md ("PR marker conventions", part 4).
type OldValues struct {
	values map[string]string
}

// Lookup returns the canonical value for written, or ("", false) when absent.
func (o OldValues) Lookup(written string) (string, bool) {
	v, ok := o.values[written]
	return v, ok
}

// ParseOldValues reads the old-value table from _context.md: unfenced two-cell
// rows inside "### PR marker conventions" whose second cell is one of the
// three canonical values. Old values containing spaces or tabs, or appearing
// more than once, are dropped. An unclosed fence returns an empty OldValues.
func ParseOldValues(contextDoc []byte) OldValues {
	lines, unclosed := Lines(contextDoc)
	if unclosed {
		return OldValues{}
	}
	counts := map[string]int{}
	values := map[string]string{}
	inSection := false
	for _, l := range lines {
		if l.fenced {
			continue
		}
		if isAnyHeading(l.text) {
			inSection = bytes.Equal(trimRightSpacesTabs(l.text), contextMarkerHeader)
			continue
		}
		if !inSection {
			continue
		}
		oldVal, newVal, ok := parseOldValueRow(l.text)
		if !ok {
			continue
		}
		counts[oldVal]++
		values[oldVal] = newVal
	}
	for oldVal, n := range counts {
		if n != 1 {
			delete(values, oldVal)
		}
	}
	return OldValues{values: values}
}

func parseOldValueRow(line []byte) (oldVal, newVal string, ok bool) {
	trimmed := trimSpacesTabs(line)
	rest, ok := bytes.CutPrefix(trimmed, oldRowPrefix)
	if !ok {
		return "", "", false
	}
	inner, ok := bytes.CutSuffix(rest, oldRowSuffix)
	if !ok {
		return "", "", false
	}
	oldBytes, newBytes, found := bytes.Cut(inner, oldRowSep)
	if !found || len(oldBytes) == 0 {
		return "", "", false
	}
	for _, c := range oldBytes {
		if c == '`' || c == ' ' || c == '\t' {
			return "", "", false
		}
	}
	canonical := string(newBytes)
	if !isCanonicalValue(canonical) {
		return "", "", false
	}
	return string(oldBytes), canonical, true
}

func isCanonicalValue(v string) bool {
	return v == ValueHigh || v == ValueStandardHighReview || v == ValueLow
}

// Reading is a plan's implementation model requirement for one target.
type Reading struct {
	place   Place
	value   string
	ok      bool
	written []byte
}

// ReadRequirement reads the implementation model requirement for target from
// plan, mapping old values through old.
func ReadRequirement(plan []byte, target Target, old OldValues) Reading {
	place, written := LocateField(plan, target, requirementField)
	if place != PlaceValue {
		return Reading{place: place}
	}
	s := string(written)
	if isCanonicalValue(s) {
		return Reading{place: PlaceValue, value: s, ok: true, written: written}
	}
	if mapped, ok := old.Lookup(s); ok {
		return Reading{place: PlaceValue, value: mapped, ok: true, written: written}
	}
	return Reading{place: PlaceValue, written: written}
}

// Place returns where the requirement field was found (or why it was not).
func (r Reading) Place() Place { return r.place }

// Value returns the canonical value (high, standard+high-review, or low) and
// true when the written value is canonical or mapped by OldValues.
func (r Reading) Value() (string, bool) { return r.value, r.ok }

// Written returns a copy of the trimmed value text as written in the plan, or
// nil when Place is not PlaceValue.
func (r Reading) Written() []byte { return bytes.Clone(r.written) }

// Checkbox is the kind of a PR progress checkbox line.
type Checkbox int

const (
	// CheckboxNone indicates that a line is not a recognized PR progress checkbox.
	CheckboxNone Checkbox = iota
	// CheckboxGreenGate is the green-gate confirmation checkbox.
	CheckboxGreenGate
	// CheckboxPRCreated is the PR-created checkbox.
	CheckboxPRCreated
	// CheckboxPRMerged is the PR-merged checkbox.
	CheckboxPRMerged
	// CheckboxNextBranch is the switched-to-next-branch checkbox.
	CheckboxNextBranch
)

// ReadCheckbox reports whether line is a PR progress checkbox line, of which
// kind, and its mark (' ', 'x', or '-').
//
// Contract: accepts "- [m] <label>" with one or more ASCII spaces or tabs
// after '-' and after ']', and a mark of ' ', 'x', or '-'. Rejects any other
// list bullet, indentation, mark, or label.
func ReadCheckbox(line []byte) (kind Checkbox, mark byte, ok bool) {
	mark, label, ok := parseCheckboxPrefix(line)
	if !ok {
		return CheckboxNone, 0, false
	}
	kind = classifyCheckboxLabel(label)
	if kind == CheckboxNone {
		return CheckboxNone, 0, false
	}
	return kind, mark, true
}

// CheckboxLabel returns a copy of the label text of a PR progress checkbox of
// kind, the text that follows the checkbox's mark in a plan (for
// CheckboxPRCreated, the text before ": <PR URL>"), so a caller can compare a
// line with the label without holding the plan's text itself. It returns nil
// for CheckboxNone or a value of another kind.
func CheckboxLabel(kind Checkbox) []byte {
	switch kind {
	case CheckboxGreenGate:
		return bytes.Clone(checkboxGreenGate)
	case CheckboxPRCreated:
		return bytes.Clone(checkboxPRCreated)
	case CheckboxPRMerged:
		return bytes.Clone(checkboxPRMerged)
	case CheckboxNextBranch:
		return bytes.Clone(checkboxNextBranch)
	default:
		return nil
	}
}

// IsChecklistMergedLabel reports whether label, the text after a checkbox's
// mark and the spaces that follow it, is the label of a PR's line in a plan's
// PR checklist chapter: "PR-<N>" and checklistMerged, N a positive decimal
// number without a leading zero, followed by the end of the label or by
// fullWidthOpenParen.
func IsChecklistMergedLabel(label []byte) bool {
	rest, ok := bytes.CutPrefix(label, []byte("PR-"))
	if !ok || len(rest) == 0 || rest[0] < '1' || rest[0] > '9' {
		return false
	}
	i := 1
	for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
		i++
	}
	rest, ok = bytes.CutPrefix(rest[i:], checklistMerged)
	return ok && (len(rest) == 0 || bytes.HasPrefix(rest, fullWidthOpenParen))
}

func parseCheckboxPrefix(line []byte) (mark byte, label []byte, ok bool) {
	if len(line) == 0 || line[0] != '-' {
		return 0, nil, false
	}
	i := skipSpacesTabs(line, 1)
	if i == 1 || i+checkboxTokenLen >= len(line) || line[i] != '[' || line[i+2] != ']' {
		return 0, nil, false
	}
	m := line[i+1]
	if m != ' ' && m != 'x' && m != '-' {
		return 0, nil, false
	}
	next := skipSpacesTabs(line, i+checkboxTokenLen)
	if next == i+checkboxTokenLen {
		return 0, nil, false
	}
	return m, line[next:], true
}

func skipSpacesTabs(b []byte, start int) int {
	i := start
	for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
		i++
	}
	return i
}

func classifyCheckboxLabel(label []byte) Checkbox {
	switch {
	case bytes.HasPrefix(label, checkboxGreenGate):
		return CheckboxGreenGate
	case bytes.HasPrefix(label, checkboxPRCreated):
		rest := label[len(checkboxPRCreated):]
		if len(rest) == 0 || bytes.HasPrefix(rest, colonSpace) || bytes.HasPrefix(rest, fullWidthOpenParen) {
			return CheckboxPRCreated
		}
	case bytes.HasPrefix(label, checkboxPRMerged):
		rest := label[len(checkboxPRMerged):]
		if len(rest) == 0 || bytes.HasPrefix(rest, fullWidthOpenParen) {
			return CheckboxPRMerged
		}
	case bytes.HasPrefix(label, checkboxNextBranch):
		return CheckboxNextBranch
	}
	return CheckboxNone
}

// RequirementKind is the kind of a Reading, the distinction a reader of the
// implementation model requirement needs. The zero value is
// RequirementUnreadable (fail-closed).
type RequirementKind int

const (
	// RequirementUnreadable is a value that is neither a value nor an old
	// value, or more than one place that could hold one (PlaceMultiple).
	RequirementUnreadable RequirementKind = iota
	// RequirementCanonical is one of the three values, as written.
	RequirementCanonical
	// RequirementOld is an old value the old-value table maps to a value.
	RequirementOld
	// RequirementAbsent is no value: no section for the target
	// (PlaceNoSection) or a section without the field line (PlaceAbsent).
	RequirementAbsent
)

// ClassifyRequirement returns the kind of r.
//
// Contract: a value line is canonical only when its written text is one of the
// three values, old only when the old-value table mapped it, and unreadable
// otherwise; every place other than one value line or no value is unreadable.
func ClassifyRequirement(r Reading) RequirementKind {
	switch r.place {
	case PlaceNoSection, PlaceAbsent:
		return RequirementAbsent
	case PlaceValue:
		switch {
		case !r.ok:
			return RequirementUnreadable
		case isCanonicalValue(string(r.written)):
			return RequirementCanonical
		default:
			return RequirementOld
		}
	default:
		return RequirementUnreadable
	}
}

// progressLike is any checkbox line with the label of the created or the
// merged checkbox, its spaces loosened (a quote, a numbered list, a
// full-width blank, before the bullet included). Where a PR's progress is
// read, such a line that ReadCheckbox does not read makes the plan unreadable
// rather than read as no checkbox.
var progressLike = regexp.MustCompile(`^[ \t>\x{3000}]*(?:[-*+]|[0-9]+[.)])[ \t\x{3000}]*\[[^\]]*\][ \t\x{3000}]*(?:` +
	looseLabel(checkboxPRCreated) + `|` + looseLabel(checkboxPRMerged) + `)`)

// looseLabel returns label as a regular expression in which each space
// matches any run of blanks, none included.
func looseLabel(label []byte) string {
	words := strings.Split(string(label), " ")
	for i, w := range words {
		words[i] = regexp.QuoteMeta(w)
	}
	return strings.Join(words, `[ \t\x{3000}]*`)
}

// PRProgress is the progress of one PR of a plan: a PR marker, or the plan
// itself when it has no markers.
type PRProgress struct {
	target  Target
	created bool
	merged  bool
}

// Target returns the PR marker's number, or single for a plan without markers.
func (p PRProgress) Target() Target { return p.target }

// Created reports whether the PR's created checkbox is checked or skipped
// ("[x]" or "[-]"); for a plan without markers, false while its single-PR
// record is absent.
func (p PRProgress) Created() bool { return p.created }

// Merged reports whether the PR's merged checkbox is checked or skipped.
func (p PRProgress) Merged() bool { return p.merged }

// Progress is what a plan's PR markers and PR progress checkboxes say.
type Progress struct {
	markers bool
	prs     []PRProgress
}

// HasMarkers reports whether the plan has PR markers.
func (p Progress) HasMarkers() bool { return p.markers }

// PRs returns the plan's PRs in the order of the plan: one per PR marker, or
// the single PR of a plan without markers.
func (p Progress) PRs() []PRProgress { return append([]PRProgress(nil), p.prs...) }

// NextUncreated returns the target of the first PR whose created checkbox is
// neither checked nor skipped: the next PR marker, or, for a plan without
// markers, single while its single-PR record is absent or its created box is
// unchecked (a plan written with the record's unchecked lines in its
// checklist). ok is false when every PR is created.
func (p Progress) NextUncreated() (Target, bool) {
	for _, pr := range p.prs {
		if !pr.created {
			return pr.target, true
		}
	}
	return Target{}, false
}

// ParseProgress reads a plan's PRs and their progress checkboxes.
//
// Contract: a plan that cannot be read in the fixed form (ErrPlanForm) is
// rejected, never read in part. In a PR marker's section (its heading to the
// next heading of any level) the created and the merged checkbox each appear
// exactly once; in a plan without markers the single-PR record is either
// absent or one of each, anywhere outside a code fence. Lines inside a code
// fence are never read.
func ParseProgress(plan []byte) (Progress, error) {
	sc, err := scanPlan(plan)
	if err != nil {
		return Progress{}, err
	}
	return sc.progress, nil
}

// CreatedURLMatch is a created checkbox line that holds a PR's URL, with the
// PR marker whose section holds it.
type CreatedURLMatch struct {
	marker Target
}

// Marker returns the number of the PR marker whose section holds the line, and
// false when no marker section holds it (a plan without markers, or a line
// outside every marker's section).
func (m CreatedURLMatch) Marker() (Target, bool) { return m.marker, m.marker.valid() }

// FindCreatedURLMatches returns, in the order of the plan, the created
// checkbox lines outside a code fence that hold url whole: some occurrence of
// url in the line is not followed by an ASCII digit, so .../pull/41 does not
// match a line that only holds .../pull/410.
//
// Contract: the plan is read in the same fixed form as ParseProgress, and a
// plan it rejects is rejected here (ErrPlanForm) rather than searched in part;
// an empty url is ErrEmptyURL. The caller passes a URL it validated (a PR URL);
// this function checks nothing else about it.
func FindCreatedURLMatches(plan []byte, url string) ([]CreatedURLMatch, error) {
	if url == "" {
		return nil, ErrEmptyURL
	}
	sc, err := scanPlan(plan)
	if err != nil {
		return nil, err
	}
	var matches []CreatedURLMatch
	for i, l := range sc.lines {
		if l.fenced {
			continue
		}
		if kind, _, ok := ReadCheckbox(l.text); !ok || kind != CheckboxPRCreated || !holdsWhole(l.text, []byte(url)) {
			continue
		}
		m := CreatedURLMatch{}
		if owner := sc.owner[i]; owner >= 0 {
			m.marker = sc.progress.prs[owner].target
		}
		matches = append(matches, m)
	}
	return matches, nil
}

// holdsWhole reports whether some occurrence of url in line is not followed
// by an ASCII digit.
func holdsWhole(line, url []byte) bool {
	for start := 0; ; {
		i := bytes.Index(line[start:], url)
		if i < 0 {
			return false
		}
		end := start + i + len(url)
		if end == len(line) || line[end] < '0' || line[end] > '9' {
			return true
		}
		start += i + 1
	}
}

// planScan is a plan read in its fixed form: its lines, the index in
// progress.prs of the marker whose section holds each line (-1 for none), and
// the progress.
type planScan struct {
	lines    []Line
	owner    []int
	progress Progress
}

// prMarks collects the marks of a PR's created and merged checkboxes.
type prMarks struct {
	created []byte
	merged  []byte
}

func scanPlan(plan []byte) (planScan, error) {
	lines, unclosed := Lines(plan)
	if unclosed {
		return planScan{}, fmt.Errorf("%w: unclosed code fence", ErrPlanForm)
	}
	sc := planScan{lines: lines, owner: make([]int, len(lines))}
	var targets []Target
	var marks []prMarks
	var single prMarks
	// singleErr is the first line outside every marker's section that only
	// looks like a progress checkbox. It rejects only a plan without markers,
	// whose progress those lines are: a plan with markers reads its progress
	// from the markers' sections alone.
	var singleErr error
	current := -1
	for i, l := range lines {
		sc.owner[i] = -1
		if l.fenced {
			continue
		}
		if isAnyHeading(l.text) {
			current = -1
			if !isLooseMarkerHeading(l.text) {
				continue
			}
			target, ok := markerHeadingTarget(l.text)
			if !ok {
				return planScan{}, fmt.Errorf("%w: marker heading %q", ErrPlanForm, l.text)
			}
			if slices.Contains(targets, target) {
				return planScan{}, fmt.Errorf("%w: PR-%s twice", ErrPlanForm, target)
			}
			targets = append(targets, target)
			marks = append(marks, prMarks{})
			current = len(targets) - 1
			continue
		}
		sc.owner[i] = current
		if current >= 0 {
			if err := marks[current].read(l.text); err != nil {
				return planScan{}, err
			}
		} else if err := single.read(l.text); err != nil && singleErr == nil {
			singleErr = err
		}
	}
	if len(targets) == 0 {
		if singleErr != nil {
			return planScan{}, singleErr
		}
		pr, err := single.settle(Target{single: true}, false)
		if err != nil {
			return planScan{}, err
		}
		sc.progress = Progress{prs: []PRProgress{pr}}
		return sc, nil
	}
	sc.progress = Progress{markers: true}
	for i, target := range targets {
		pr, err := marks[i].settle(target, true)
		if err != nil {
			return planScan{}, fmt.Errorf("PR-%s: %w", target, err)
		}
		sc.progress.prs = append(sc.progress.prs, pr)
	}
	return sc, nil
}

// read records line's mark when it is a created or a merged checkbox, and
// rejects a line that only looks like one.
func (m *prMarks) read(line []byte) error {
	kind, mark, _ := ReadCheckbox(line)
	switch {
	case kind == CheckboxPRCreated:
		m.created = append(m.created, mark)
	case kind == CheckboxPRMerged:
		m.merged = append(m.merged, mark)
	case progressLike.Match(line):
		return fmt.Errorf("%w: progress checkbox %q", ErrPlanForm, line)
	}
	return nil
}

// settle turns the marks into the PR's progress. In a marker both checkboxes
// must appear once; a single-PR record may be absent, before the PR exists. A
// skipped box ("-") is settled like a done one: the PR is not to be created,
// so it is never the next PR.
func (m prMarks) settle(target Target, marker bool) (PRProgress, error) {
	if !marker && len(m.created) == 0 && len(m.merged) == 0 {
		return PRProgress{target: target}, nil
	}
	if len(m.created) != 1 || len(m.merged) != 1 {
		return PRProgress{}, fmt.Errorf("%w: %d created and %d merged checkboxes", ErrPlanForm, len(m.created), len(m.merged))
	}
	return PRProgress{target: target, created: m.created[0] != ' ', merged: m.merged[0] != ' '}, nil
}

// markerHeadingTarget reads a heading that looks like a PR marker heading as
// the target it names. ok is false when it is not a marker heading
// (IsMarkerHeading) or its number is not a target ParseTarget accepts (a
// leading zero).
func markerHeadingTarget(line []byte) (Target, bool) {
	if !IsMarkerHeading(line) {
		return Target{}, false
	}
	rest := line[len(markerHeadingPrefix):]
	n := 0
	for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
		n++
	}
	target, err := ParseTarget(string(rest[:n]))
	if err != nil {
		return Target{}, false
	}
	return target, true
}
