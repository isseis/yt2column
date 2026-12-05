package planmarker

import (
	"bytes"
	"errors"
)

// ErrDocForm reports a task document whose status table or change history
// cannot be located in one place: an unclosed code fence, two
// "## Document Status" headings outside code blocks, or a row of a known item
// that appears more than once in the status table.
var ErrDocForm = errors.New("planmarker: task document not in its fixed form")

// Task-document literals matching the Japanese task documents (CLAUDE.md,
// "Go Idioms"): the change history heading, the approval line's fixed parts,
// and the not-yet-filled PR number marker
// (docs/dev/conventions/requirements_process.md, "Change history").
var (
	historyHeading = []byte("## 変更履歴")
	approvalWord   = []byte(" 承認（")
	approvalSep    = []byte("、#")
	approvalClose  = []byte("）")
	unfilledMarker = []byte("#未記入")
	unfilledDigits = []byte("未記入")
	statusHeading  = []byte("## Document Status")
	rowSuffix      = []byte(" |")
	approvalBullet = []byte("- ")
)

const (
	tablePipe       = '|'
	loginMaxLen     = 39
	reviewDateLen   = len("YYYY-MM-DD")
	reviewDateDash1 = 4
	reviewDateDash2 = 7
)

// DocLineKind is the kind of a line of a task document, as /runpr's
// PRE_MERGE bookkeeping touches it. The zero value is a line of no known kind.
type DocLineKind int

const (
	// DocLineOther is any line of no known kind: outside the status table and
	// the change history, a line inside a code block, the status table's
	// header, separator, and rows of other items, and a row of a known item
	// not in its fixed form.
	DocLineOther DocLineKind = iota
	// DocLineStatusRow is the status table's Status row.
	DocLineStatusRow
	// DocLineReviewDateRow is the status table's Review date row.
	DocLineReviewDateRow
	// DocLineReviewerRow is the status table's Reviewer row.
	DocLineReviewerRow
	// DocLineCommentsRow is the status table's Comments row.
	DocLineCommentsRow
	// DocLineProcessRow is the status table's Process row.
	DocLineProcessRow
	// DocLineCreatedRow is the status table's Created row.
	DocLineCreatedRow
	// DocLineHistoryHeading is the heading line of the change history.
	DocLineHistoryHeading
	// DocLineApproval is an approval line of the change history: "- ", a
	// YYYY-MM-DD date, approvalWord, a login, approvalSep, ASCII digits, and
	// approvalClose, or the same line with the not-yet-filled marker in place
	// of "#" and the digits.
	DocLineApproval
	// DocLineHistoryOther is another line of the change history, outside a
	// code block.
	DocLineHistoryOther
)

// rowItems are the status table items of a known kind, with the leading text
// "| <Item> | " that starts their row.
var rowItems = []struct {
	kind DocLineKind
	lead []byte
}{
	{DocLineStatusRow, []byte("| Status | ")},
	{DocLineReviewDateRow, []byte("| Review date | ")},
	{DocLineReviewerRow, []byte("| Reviewer | ")},
	{DocLineCommentsRow, []byte("| Comments | ")},
	{DocLineProcessRow, []byte("| Process | ")},
	{DocLineCreatedRow, []byte("| Created | ")},
}

// DocLine is one line of a task document with its kind; Text keeps the line
// as bytes, its line end included.
type DocLine struct {
	Kind DocLineKind
	Text []byte
}

// Body returns the line without its line end ("\n", "\r\n", or a final
// "\r").
func (l DocLine) Body() []byte {
	b := bytes.TrimSuffix(l.Text, []byte("\n"))
	return bytes.TrimSuffix(b, []byte("\r"))
}

// End returns the line end of the line: the bytes of Text after Body.
func (l DocLine) End() []byte { return l.Text[len(l.Body()):] }

// Cell returns the cell text of a status table row of a known kind: the bytes
// after its leading "| <Item> | " and before its trailing " |"
// (requirements_process.md, "Cell text"). ok is false for any other kind.
func (l DocLine) Cell() (cell []byte, ok bool) {
	for _, it := range rowItems {
		if it.kind != l.Kind {
			continue
		}
		return rowCell(l.Body(), it.lead)
	}
	return nil, false
}

// Unfilled reports whether the line holds the not-yet-filled PR number marker.
func (l DocLine) Unfilled() bool { return bytes.Contains(l.Body(), unfilledMarker) }

// MarkerFilled reports whether after is before with its one not-yet-filled PR
// number marker replaced by '#' and one or more ASCII digits, every other byte,
// the line end included, unchanged. A line holding no marker or two or more
// markers is never filled by this rule.
func MarkerFilled(before, after []byte) bool {
	if bytes.Count(before, unfilledMarker) != 1 {
		return false
	}
	head, tail, _ := bytes.Cut(before, unfilledMarker)
	rest, ok := bytes.CutPrefix(after, head)
	if !ok {
		return false
	}
	rest, ok = bytes.CutPrefix(rest, []byte("#"))
	if !ok {
		return false
	}
	rest, ok = consumeASCIIDigits(rest)
	return ok && bytes.Equal(rest, tail)
}

// IsReviewDate reports whether b has the form YYYY-MM-DD: four, two, and two
// ASCII digits joined by '-'. The calendar is not checked.
func IsReviewDate(b []byte) bool {
	if len(b) != reviewDateLen {
		return false
	}
	for i, c := range b {
		if i == reviewDateDash1 || i == reviewDateDash2 {
			if c != '-' {
				return false
			}
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// IsLogin reports whether b has the form of a GitHub login: 1 to 39 ASCII
// letters, digits, and '-', neither starting nor ending with '-'.
func IsLogin(b []byte) bool {
	if len(b) == 0 || len(b) > loginMaxLen || b[0] == '-' || b[len(b)-1] == '-' {
		return false
	}
	for _, c := range b {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// ReadTaskDoc splits a task document into lines and gives each its kind,
// reading neither code blocks nor anything outside the status table and the
// change history as a known kind.
//
// Contract:
//   - The status table is the first table outside a code block after the one
//     "## Document Status" heading line outside a code block: the run of
//     consecutive lines outside a code block that start with '|'. A row is of
//     a known kind only in the form "| <Item> | <cell> |"; a second row whose
//     line starts with "| <Item> |" for the same item is ErrDocForm.
//   - The change history is the section of the historyHeading line when
//     that line is the last heading of level 1 or 2 outside a code block; it
//     runs to the end of the document.
//   - The line end of every line is kept in Text, so the Texts joined give the
//     document back byte for byte.
//   - An unclosed code fence, or two "## Document Status" heading lines
//     outside code blocks, is ErrDocForm.
func ReadTaskDoc(content []byte) ([]DocLine, error) {
	raw, unclosed := Lines(content)
	if unclosed {
		return nil, ErrDocForm
	}
	finalNL := len(content) > 0 && content[len(content)-1] == '\n'
	lines := make([]DocLine, len(raw))
	for i, l := range raw {
		text := l.Text()
		if l.HasCR() {
			text = append(text, '\r')
		}
		if i < len(raw)-1 || finalNL {
			text = append(text, '\n')
		}
		lines[i] = DocLine{Text: text}
	}
	if err := markStatusTable(raw, lines); err != nil {
		return nil, err
	}
	markHistory(raw, lines)
	return lines, nil
}

// markStatusTable gives the rows of the status table their kinds.
func markStatusTable(raw []Line, lines []DocLine) error {
	heading := -1
	for i, l := range raw {
		if !l.Fenced() && bytes.Equal(l.text, statusHeading) {
			if heading >= 0 {
				return ErrDocForm
			}
			heading = i
		}
	}
	if heading < 0 {
		return nil
	}
	start := -1
	for i := heading + 1; i < len(raw); i++ {
		if !raw[i].Fenced() && isTableLine(raw[i].text) {
			start = i
			break
		}
	}
	if start < 0 {
		return nil
	}
	seen := map[DocLineKind]bool{}
	for i := start; i < len(raw) && !raw[i].Fenced() && isTableLine(raw[i].text); i++ {
		for _, it := range rowItems {
			if !bytes.HasPrefix(raw[i].text, bytes.TrimSuffix(it.lead, []byte(" "))) {
				continue
			}
			if seen[it.kind] {
				return ErrDocForm
			}
			seen[it.kind] = true
			if _, ok := rowCell(raw[i].text, it.lead); ok {
				lines[i].Kind = it.kind
			}
		}
	}
	return nil
}

// markHistory gives the lines of the change history their kinds.
func markHistory(raw []Line, lines []DocLine) {
	last := -1
	for i, l := range raw {
		if l.Fenced() || !isAnyHeading(l.text) || headingLevel(l.text) > chapterLevel {
			continue
		}
		last = i
	}
	if last < 0 || !bytes.Equal(raw[last].text, historyHeading) {
		return
	}
	lines[last].Kind = DocLineHistoryHeading
	for i := last + 1; i < len(raw); i++ {
		switch {
		case raw[i].Fenced():
		case isApprovalLine(raw[i].text):
			lines[i].Kind = DocLineApproval
		default:
			lines[i].Kind = DocLineHistoryOther
		}
	}
}

func isTableLine(b []byte) bool { return len(b) > 0 && b[0] == tablePipe }

// rowCell returns the cell text of body when it starts with lead and ends with
// " |".
func rowCell(body, lead []byte) ([]byte, bool) {
	rest, ok := bytes.CutPrefix(body, lead)
	if !ok {
		return nil, false
	}
	cell, ok := bytes.CutSuffix(rest, rowSuffix)
	if !ok {
		return nil, false
	}
	return bytes.Clone(cell), true
}

// isApprovalLine reports whether body is an approval line (DocLineApproval).
func isApprovalLine(body []byte) bool {
	rest, ok := bytes.CutPrefix(body, approvalBullet)
	if !ok || len(rest) < reviewDateLen || !IsReviewDate(rest[:reviewDateLen]) {
		return false
	}
	rest, ok = bytes.CutPrefix(rest[reviewDateLen:], approvalWord)
	if !ok {
		return false
	}
	login, number, ok := bytes.Cut(rest, approvalSep)
	if !ok || !IsLogin(login) {
		return false
	}
	number, ok = bytes.CutSuffix(number, approvalClose)
	if !ok {
		return false
	}
	if bytes.Equal(number, unfilledDigits) {
		return true
	}
	tail, ok := consumeASCIIDigits(number)
	return ok && len(tail) == 0
}

// consumeASCIIDigits consumes one or more leading ASCII digits of b.
func consumeASCIIDigits(b []byte) ([]byte, bool) {
	n := 0
	for n < len(b) && b[n] >= '0' && b[n] <= '9' {
		n++
	}
	return b[n:], n > 0
}
