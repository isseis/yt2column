package main

import (
	"io/fs"
	"slices"
	"strings"
)

// Verdict tells whether two findings are the same problem.
type Verdict string

// The verdicts.
const (
	VerdictSame      Verdict = "same"
	VerdictDifferent Verdict = "different"
)

// JudgedKind is the kind of a finding as a table gives it.
type JudgedKind string

// The kinds: a mismatch within the PR's own changes, a conflict with a document
// of another task or a decision record, and an effect on something outside the
// changes.
const (
	JudgedA JudgedKind = "a"
	JudgedB JudgedKind = "b"
	JudgedC JudgedKind = "c"
)

// kindJudgment is what the judgment table says of a finding's kind.
type kindJudgment struct {
	Kind         JudgedKind
	Severity     Severity // SeverityNone when it is not known
	ConflictPath string   // the document in conflict, "" when it is not known
}

// judgments is the content of the judgment table.
type judgments struct {
	// verdicts holds, by the later finding, the verdict on each earlier one.
	verdicts map[FindingID]map[FindingID]Verdict
	kinds    map[FindingID]kindJudgment
}

// The types of the rows of the judgment table.
const (
	rowEarlier = "F-004"
	rowKind    = "F-005"
)

var judgmentColumns = []string{"type", "finding", "earlier", "verdict", "kind", "severity", "conflict", "reason"}

// tableRow is a row below the header of a table file.
type tableRow struct {
	line  int // from 1
	cells []string
}

// tableFile is a table file read so far. bad collects the numbers of the lines
// that do not match the form, so that one stop shows all of them.
type tableFile struct {
	flag, path string
	rows       []tableRow
	bad        []int
}

// readTable reads the only table of a file, whose header is columns. The text
// before the header is skipped; every line after it must be a row.
//
// Contract: no line ends in white space or CR and the last one ends in a line
// feed, so that a table keeps its digest: a commit hook would remove the white
// space and add the line feed, and a checkout may be set to write CRLF. The
// lines that break this, or are no row, are in bad.
func readTable(flag, path string, data []byte, columns []string) (*tableFile, error) {
	file := &tableFile{flag: flag, path: path}
	header := "| " + strings.Join(columns, " | ") + " |"
	separator := strings.Repeat("|---", len(columns)) + "|"
	text, ended := strings.CutSuffix(string(data), "\n")
	lines := strings.Split(text, "\n")
	start := -1
	for i, line := range lines {
		number := i + 1
		if line != strings.TrimRight(line, " \t\r\v\f") || !ended && number == len(lines) {
			file.reject(number)
		}
		switch {
		case start < 0:
			if line == header {
				start = i
			}
		case i == start+1:
			if line != separator {
				file.reject(number)
			}
		default:
			cells, ok := splitRow(line)
			if !ok || len(cells) != len(columns) || line == header {
				file.reject(number)
				continue
			}
			file.rows = append(file.rows, tableRow{line: number, cells: cells})
		}
	}
	if start < 0 || start == len(lines)-1 {
		return nil, &StopError{Rule: ErrBadTableRow, Flag: flag, File: path, Cause: "no table: the header or the line below it is missing", Lines: file.bad}
	}
	return file, nil
}

func (f *tableFile) reject(line int) {
	if !slices.Contains(f.bad, line) {
		f.bad = append(f.bad, line)
	}
}

// stop returns the error for the rejected lines, or nil when there is none.
func (f *tableFile) stop() error {
	if len(f.bad) == 0 {
		return nil
	}
	slices.Sort(f.bad)
	return &StopError{Rule: ErrBadTableRow, Flag: f.flag, File: f.path, Lines: f.bad}
}

// splitRow returns the cells of a Markdown table row, in which "\|" stands for
// "|" and the spaces around a cell are not part of it.
func splitRow(line string) ([]string, bool) {
	rest, ok := strings.CutPrefix(line, "|")
	if !ok {
		return nil, false
	}
	var cells []string
	var cell strings.Builder
	for rest != "" {
		switch {
		case strings.HasPrefix(rest, `\|`):
			cell.WriteByte('|')
			rest = rest[2:]
			continue
		case rest[0] == '|':
			cells = append(cells, strings.Trim(cell.String(), " "))
			cell.Reset()
		default:
			cell.WriteByte(rest[0])
		}
		rest = rest[1:]
	}
	return cells, cell.Len() == 0
}

// readJudgments reads the judgment table. known holds every finding of the
// store by its ID.
//
// Contract: it returns the judgments only when every row has the form of its
// type and names known findings, and no two rows judge the same thing.
// Otherwise it stops with the numbers of all the rows at fault.
func readJudgments(flag, path string, data []byte, known map[FindingID]Finding) (judgments, error) {
	file, err := readTable(flag, path, data, judgmentColumns)
	if err != nil {
		return judgments{}, err
	}
	j := judgments{verdicts: map[FindingID]map[FindingID]Verdict{}, kinds: map[FindingID]kindJudgment{}}
	type subject struct{ rowType, finding, earlier string }
	first := map[subject]int{}
	for _, row := range file.rows {
		c := judgmentCells{
			rowType: row.cells[0], finding: row.cells[1], earlier: row.cells[2], verdict: row.cells[3],
			kind: row.cells[4], severity: row.cells[5], conflict: row.cells[6], reason: row.cells[7],
		}
		if !c.valid(known) {
			file.reject(row.line)
			continue
		}
		about := subject{c.rowType, c.finding, c.earlier}
		if line, ok := first[about]; ok {
			// Neither row tells that it is the one to use.
			file.reject(line)
			file.reject(row.line)
			continue
		}
		first[about] = row.line
		id := FindingID(c.finding)
		if c.rowType == rowKind {
			j.kinds[id] = kindJudgment{Kind: JudgedKind(c.kind), Severity: Severity(c.severity), ConflictPath: c.conflict}
			continue
		}
		if j.verdicts[id] == nil {
			j.verdicts[id] = map[FindingID]Verdict{}
		}
		j.verdicts[id][FindingID(c.earlier)] = Verdict(c.verdict)
	}
	return j, file.stop()
}

// judgmentCells are the cells of a row of the judgment table.
type judgmentCells struct {
	rowType, finding, earlier, verdict, kind, severity, conflict, reason string
}

// valid reports whether the row has the form of its type and names findings of
// known.
func (c judgmentCells) valid(known map[FindingID]Finding) bool {
	finding, ok := known[FindingID(c.finding)]
	if !ok || c.reason == "" {
		return false
	}
	switch c.rowType {
	case rowEarlier:
		earlier, ok := known[FindingID(c.earlier)]
		return ok && earlier.PR == finding.PR && earlier.precedes(finding) &&
			slices.Contains([]Verdict{VerdictSame, VerdictDifferent}, Verdict(c.verdict)) &&
			c.kind == "" && c.severity == "" && c.conflict == ""
	case rowKind:
		return c.earlier == "" && c.verdict == "" &&
			slices.Contains([]JudgedKind{JudgedA, JudgedB, JudgedC}, JudgedKind(c.kind)) &&
			slices.Contains([]Severity{SeverityNone, SeverityCritical, SeverityMajor, SeverityMinor}, Severity(c.severity)) &&
			(c.conflict == "" || JudgedKind(c.kind) == JudgedB && c.conflict != "." && fs.ValidPath(c.conflict))
	default:
		return false
	}
}
