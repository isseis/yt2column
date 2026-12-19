// Package harnessmapping reads the "Harness model mapping" table of
// .claude/commands/_context.md: for each harness and role, how a worker is
// launched, its model, and the pattern its model ID is verified against. It
// validates the whole table fail-closed by _context.md's "Strict grammar"
// rules. The decision tool and the chief tool's staff read the table through
// it, each from origin/main's copy of the file.
package harnessmapping

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/isseis/yt2column/internal/modelpattern"
	"github.com/isseis/yt2column/internal/planmarker"
)

// Role is a Role cell of the table.
type Role string

// The roles the table may name.
const (
	RoleHigh            Role = "high"
	RoleStandard        Role = "standard"
	RoleLow             Role = "low"
	RoleCrossCheck      Role = "cross-check"
	RoleCrossCheckLight Role = "cross-check-light"
)

// Launch is a Launch cell of the table.
type Launch string

// The launch mechanisms the table may name.
const (
	LaunchAgent Launch = "agent"
	LaunchSwarm Launch = "swarm"
	LaunchNone  Launch = "none"
)

// The harnesses the table may name, as its Harness cells write them. Find
// takes one of them as its harness.
const (
	HarnessClaudeCode  = "Claude Code"
	HarnessAntigravity = "Antigravity"
	HarnessOpenCode    = "OpenCode"
)

// noPattern is the Verification pattern of a row whose Launch is none.
const noPattern = "-"

// ErrMapping reports a table that cannot be read. Every error Parse returns
// wraps it, followed by the rule the table broke.
var ErrMapping = errors.New("the Harness model mapping table cannot be read")

// Row is one validated row. Harness is the harness name without its code
// span, compared as bytes; Pattern is "-" for no pattern.
type Row struct {
	Harness string
	Role    Role
	Launch  Launch
	Model   string
	Pattern string
}

// Table is a validated "Harness model mapping" table. Only a Table Parse
// returned without an error holds rows; the zero value has none, so its
// Find reports no row.
type Table struct {
	rows []Row
}

// Rows returns the rows in table order. The caller may change the returned
// slice without changing the table.
func (t Table) Rows() []Row {
	return append([]Row(nil), t.rows...)
}

// Find returns the row of harness and role, and false when the table has
// none. harness is compared as bytes with the Harness cell.
func (t Table) Find(harness string, role Role) (Row, bool) {
	for _, r := range t.rows {
		if r.Harness == harness && r.Role == role {
			return r, true
		}
	}
	return Row{}, false
}

const (
	headerRowNum    = 1
	separatorRowNum = 2
	minRowWithData  = 3
	columnCount     = 5
	minCodeSpanLen  = 3
	printableMin    = 0x20
	printableMax    = 0x7E
)

type tableState int

const (
	tableBefore tableState = iota
	tableInside
	tableAfter
)

var (
	sectionHeading = []byte("### Harness model mapping")
	headerRow      = []byte("| Harness | Role | Launch | Model | Verification pattern |")
	separatorRow   = []byte("|---|---|---|---|---|")
	rowPrefix      = []byte("| ")
	rowSuffix      = []byte(" |")
	cellSep        = []byte(" | ")
)

// Parse validates the entire "### Harness model mapping" table in the bytes
// of _context.md and returns it. Any break of the grammar, anywhere in the
// table, fails the whole table with ErrMapping.
func Parse(contextDoc []byte) (Table, error) {
	lines, unclosed := planmarker.Lines(contextDoc)
	var rows []Row
	seenPairs := map[string]struct{}{}
	secCount := 0
	inSec := false
	state := tableBefore
	rowNum := 0

	for _, l := range lines {
		if l.Fenced() {
			if state == tableInside {
				state = tableAfter
			}
			continue
		}
		text := l.Text()
		if isHeadingLine(text) {
			if isMappingHeading(text) {
				secCount++
				if secCount > 1 {
					return Table{}, fmt.Errorf("%w: duplicate Harness model mapping section", ErrMapping)
				}
				inSec = true
				state = tableBefore
				rowNum = 0
			} else {
				inSec = false
			}
			continue
		}
		if !inSec {
			continue
		}
		if isPipeLine(text) {
			if len(text) == 0 || text[0] != '|' {
				return Table{}, fmt.Errorf("%w: indented table row in Harness model mapping", ErrMapping)
			}
			if state == tableAfter {
				return Table{}, fmt.Errorf("%w: multiple tables in Harness model mapping", ErrMapping)
			}
			state = tableInside
			rowNum++
			row, isData, err := parseRow(rowNum, text, seenPairs)
			if err != nil {
				return Table{}, err
			}
			if isData {
				rows = append(rows, row)
			}
			continue
		}
		if state == tableInside {
			state = tableAfter
		}
	}

	if unclosed {
		return Table{}, fmt.Errorf("%w: unclosed code fence in _context.md", ErrMapping)
	}
	if secCount == 0 {
		return Table{}, fmt.Errorf("%w: missing Harness model mapping section", ErrMapping)
	}
	if rowNum < minRowWithData {
		return Table{}, fmt.Errorf("%w: missing or empty Harness model mapping table", ErrMapping)
	}
	return Table{rows: rows}, nil
}

func parseRow(rowNum int, text []byte, seenPairs map[string]struct{}) (Row, bool, error) {
	if rowNum == headerRowNum {
		if !bytes.Equal(text, headerRow) {
			return Row{}, false, fmt.Errorf("%w: invalid Harness model mapping header", ErrMapping)
		}
		return Row{}, false, nil
	}
	if rowNum == separatorRowNum {
		if !bytes.Equal(text, separatorRow) {
			return Row{}, false, fmt.Errorf("%w: invalid Harness model mapping separator", ErrMapping)
		}
		return Row{}, false, nil
	}
	rest, ok := bytes.CutPrefix(text, rowPrefix)
	if !ok {
		return Row{}, false, fmt.Errorf("%w: malformed Harness model mapping row", ErrMapping)
	}
	inner, ok := bytes.CutSuffix(rest, rowSuffix)
	if !ok {
		return Row{}, false, fmt.Errorf("%w: malformed Harness model mapping row", ErrMapping)
	}
	cells := bytes.Split(inner, cellSep)
	if len(cells) != columnCount {
		return Row{}, false, fmt.Errorf("%w: Harness model mapping row must have 5 columns", ErrMapping)
	}
	vals := make([]string, columnCount)
	for i, cell := range cells {
		if len(cell) < minCodeSpanLen || cell[0] != '`' || cell[len(cell)-1] != '`' {
			return Row{}, false, fmt.Errorf("%w: Harness model mapping cell must be a single code span", ErrMapping)
		}
		val := cell[1 : len(cell)-1]
		if bytes.ContainsAny(val, "`|") {
			return Row{}, false, fmt.Errorf("%w: Harness model mapping cell contains forbidden character", ErrMapping)
		}
		vals[i] = string(val)
	}
	row := Row{
		Harness: vals[0],
		Role:    Role(vals[1]),
		Launch:  Launch(vals[2]),
		Model:   vals[3],
		Pattern: vals[4],
	}
	if err := validateRow(row, seenPairs); err != nil {
		return Row{}, false, err
	}
	return row, true, nil
}

func validateRow(row Row, seenPairs map[string]struct{}) error {
	switch row.Harness {
	case HarnessClaudeCode, HarnessAntigravity, HarnessOpenCode:
	default:
		return fmt.Errorf("%w: unknown Harness in Harness model mapping: %s", ErrMapping, row.Harness)
	}
	switch row.Role {
	case RoleHigh, RoleStandard, RoleLow, RoleCrossCheck, RoleCrossCheckLight:
	default:
		return fmt.Errorf("%w: unknown Role in Harness model mapping: %s", ErrMapping, row.Role)
	}
	switch row.Launch {
	case LaunchAgent, LaunchSwarm, LaunchNone:
	default:
		return fmt.Errorf("%w: unknown Launch in Harness model mapping: %s", ErrMapping, row.Launch)
	}
	if !isValidModelName(row.Model) {
		return fmt.Errorf("%w: invalid Model in Harness model mapping", ErrMapping)
	}
	pair := row.Harness + "\x00" + string(row.Role)
	if _, dup := seenPairs[pair]; dup {
		return fmt.Errorf("%w: duplicate (Harness, Role) in Harness model mapping: %s/%s", ErrMapping, row.Harness, row.Role)
	}
	seenPairs[pair] = struct{}{}
	return validatePattern(row.Launch, row.Pattern)
}

func validatePattern(launch Launch, pat string) error {
	if launch == LaunchNone {
		if pat != noPattern {
			return fmt.Errorf("%w: Launch none row must have Verification pattern -", ErrMapping)
		}
		return nil
	}
	if pat == noPattern {
		return fmt.Errorf("%w: Launch %s row cannot have Verification pattern -", ErrMapping, launch)
	}
	if prefix, isWild := strings.CutSuffix(pat, "*"); isWild {
		if !modelpattern.ValidPrefix(prefix) {
			return fmt.Errorf("%w: invalid prefix Verification pattern in Harness model mapping", ErrMapping)
		}
		return nil
	}
	if !modelpattern.ValidLiteral(pat) {
		return fmt.Errorf("%w: invalid literal Verification pattern in Harness model mapping", ErrMapping)
	}
	return nil
}

func isHeadingLine(b []byte) bool {
	i := 0
	for i < len(b) && b[i] == '#' {
		i++
	}
	return i > 0 && i < len(b) && (b[i] == ' ' || b[i] == '\t')
}

func isMappingHeading(b []byte) bool {
	end := len(b)
	for end > 0 && (b[end-1] == ' ' || b[end-1] == '\t') {
		end--
	}
	return bytes.Equal(b[:end], sectionHeading)
}

func isPipeLine(b []byte) bool {
	i := 0
	for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
		i++
	}
	return i < len(b) && b[i] == '|'
}

func isValidModelName(s string) bool {
	if len(s) == 0 {
		return false
	}
	hasNonSpace := false
	for i := range len(s) {
		c := s[i]
		if c < printableMin || c > printableMax {
			return false
		}
		if c != ' ' {
			hasNonSpace = true
		}
	}
	return hasNonSpace
}
