package decide

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/isseis/yt2column/internal/planmarker"
)

const (
	mappingHeaderRowNum    = 1
	mappingSeparatorRowNum = 2
	mappingMinRowWithData  = 3
	mappingColumnCount     = 5
	maxLiteralPatternLen   = 64
	maxPrefixPatternLen    = 63
	maxSuffixLen           = 48
	minCodeSpanLen         = 3
	asciiPrintableMin      = 0x20
	asciiPrintableMax      = 0x7E
)

// The Role and Launch values of the Harness model mapping table the
// subcommands select rows by.
const (
	roleHigh            = "high"
	roleCrossCheck      = "cross-check"
	roleCrossCheckLight = "cross-check-light"
	launchAgent         = "agent"
	launchNone          = "none"
)

type mappingTableState int

const (
	tableBefore mappingTableState = iota
	tableInside
	tableAfter
)

var (
	mappingSectionHeading = []byte("### Harness model mapping")
	mappingHeaderRow      = []byte("| Harness | Role | Launch | Model | Verification pattern |")
	mappingSeparatorRow   = []byte("|---|---|---|---|---|")
	mappingRowPrefix      = []byte("| ")
	mappingRowSuffix      = []byte(" |")
	mappingCellSep        = []byte(" | ")
)

type harnessRow struct {
	harness string
	role    string
	launch  string
	model   string
	pattern string
}

type harnessMapping struct {
	rows []harnessRow
}

// modelPattern is a validated Verification pattern from the Harness model
// mapping table: either a literal exact match or a trailing-wildcard prefix.
type modelPattern struct {
	raw    string
	prefix string
	isWild bool
}

func newModelPattern(pat string) modelPattern {
	if prefix, ok := strings.CutSuffix(pat, "*"); ok {
		return modelPattern{raw: pat, prefix: prefix, isWild: true}
	}
	return modelPattern{raw: pat}
}

// matches checks id against p without regex or glob evaluation: "." matches
// only a literal ".", and a trailing-* suffix must match ^[a-z0-9.-]{1,48}$.
func (p modelPattern) matches(id string) bool {
	if !p.isWild {
		return id == p.raw
	}
	if len(id) <= len(p.prefix) || !strings.HasPrefix(id, p.prefix) {
		return false
	}
	suffix := id[len(p.prefix):]
	if len(suffix) < 1 || len(suffix) > maxSuffixLen {
		return false
	}
	for i := range len(suffix) {
		if !isPatternBodyChar(suffix[i]) {
			return false
		}
	}
	return true
}

func matchesAnyPattern(id string, pats []modelPattern) bool {
	for _, p := range pats {
		if p.matches(id) {
			return true
		}
	}
	return false
}

// parseHarnessMapping validates the entire "### Harness model mapping" table
// of origin/main:.claude/commands/_context.md fail-closed per _context.md's
// "Strict grammar" rules.
func parseHarnessMapping(contextDoc []byte) (harnessMapping, error) {
	lines, unclosed := planmarker.Lines(contextDoc)
	var rows []harnessRow
	seenPairs := map[string]struct{}{}
	secCount := 0
	inSec := false
	tableState := tableBefore
	rowNum := 0

	for _, l := range lines {
		if l.Fenced() {
			if tableState == tableInside {
				tableState = tableAfter
			}
			continue
		}
		text := l.Text()
		if isHeadingLine(text) {
			if isMappingHeading(text) {
				secCount++
				if secCount > 1 {
					return harnessMapping{}, fmt.Errorf("%w: duplicate Harness model mapping section", errContextDoc)
				}
				inSec = true
				tableState = tableBefore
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
				return harnessMapping{}, fmt.Errorf("%w: indented table row in Harness model mapping", errContextDoc)
			}
			if tableState == tableAfter {
				return harnessMapping{}, fmt.Errorf("%w: multiple tables in Harness model mapping", errContextDoc)
			}
			tableState = tableInside
			rowNum++
			row, isData, err := parseMappingRow(rowNum, text, seenPairs)
			if err != nil {
				return harnessMapping{}, err
			}
			if isData {
				rows = append(rows, row)
			}
			continue
		}
		if tableState == tableInside {
			tableState = tableAfter
		}
	}

	if unclosed {
		return harnessMapping{}, fmt.Errorf("%w: unclosed code fence in _context.md", errContextDoc)
	}
	if secCount == 0 {
		return harnessMapping{}, fmt.Errorf("%w: missing Harness model mapping section", errContextDoc)
	}
	if rowNum < mappingMinRowWithData {
		return harnessMapping{}, fmt.Errorf("%w: missing or empty Harness model mapping table", errContextDoc)
	}
	return harnessMapping{rows: rows}, nil
}

func parseMappingRow(rowNum int, text []byte, seenPairs map[string]struct{}) (harnessRow, bool, error) {
	if rowNum == mappingHeaderRowNum {
		if !bytes.Equal(text, mappingHeaderRow) {
			return harnessRow{}, false, fmt.Errorf("%w: invalid Harness model mapping header", errContextDoc)
		}
		return harnessRow{}, false, nil
	}
	if rowNum == mappingSeparatorRowNum {
		if !bytes.Equal(text, mappingSeparatorRow) {
			return harnessRow{}, false, fmt.Errorf("%w: invalid Harness model mapping separator", errContextDoc)
		}
		return harnessRow{}, false, nil
	}
	rest, ok := bytes.CutPrefix(text, mappingRowPrefix)
	if !ok {
		return harnessRow{}, false, fmt.Errorf("%w: malformed Harness model mapping row", errContextDoc)
	}
	inner, ok := bytes.CutSuffix(rest, mappingRowSuffix)
	if !ok {
		return harnessRow{}, false, fmt.Errorf("%w: malformed Harness model mapping row", errContextDoc)
	}
	cells := bytes.Split(inner, mappingCellSep)
	if len(cells) != mappingColumnCount {
		return harnessRow{}, false, fmt.Errorf("%w: Harness model mapping row must have 5 columns", errContextDoc)
	}
	vals := make([]string, mappingColumnCount)
	for i, cell := range cells {
		if len(cell) < minCodeSpanLen || cell[0] != '`' || cell[len(cell)-1] != '`' {
			return harnessRow{}, false, fmt.Errorf("%w: Harness model mapping cell must be a single code span", errContextDoc)
		}
		val := cell[1 : len(cell)-1]
		if bytes.ContainsAny(val, "`|") {
			return harnessRow{}, false, fmt.Errorf("%w: Harness model mapping cell contains forbidden character", errContextDoc)
		}
		vals[i] = string(val)
	}
	row := harnessRow{
		harness: vals[0],
		role:    vals[1],
		launch:  vals[2],
		model:   vals[3],
		pattern: vals[4],
	}
	if err := validateMappingRow(row, seenPairs); err != nil {
		return harnessRow{}, false, err
	}
	return row, true, nil
}

func validateMappingRow(row harnessRow, seenPairs map[string]struct{}) error {
	switch row.harness {
	case "Claude Code", "Antigravity", "OpenCode":
	default:
		return fmt.Errorf("%w: unknown Harness in Harness model mapping: %s", errContextDoc, row.harness)
	}
	switch row.role {
	case roleHigh, "standard", "low", roleCrossCheck, roleCrossCheckLight:
	default:
		return fmt.Errorf("%w: unknown Role in Harness model mapping: %s", errContextDoc, row.role)
	}
	switch row.launch {
	case launchAgent, "swarm", launchNone:
	default:
		return fmt.Errorf("%w: unknown Launch in Harness model mapping: %s", errContextDoc, row.launch)
	}
	if !isValidModelName(row.model) {
		return fmt.Errorf("%w: invalid Model in Harness model mapping", errContextDoc)
	}
	pair := row.harness + "\x00" + row.role
	if _, dup := seenPairs[pair]; dup {
		return fmt.Errorf("%w: duplicate (Harness, Role) in Harness model mapping: %s/%s", errContextDoc, row.harness, row.role)
	}
	seenPairs[pair] = struct{}{}
	return validateMappingPattern(row.launch, row.pattern)
}

func validateMappingPattern(launch, pat string) error {
	if launch == launchNone {
		if pat != "-" {
			return fmt.Errorf("%w: Launch none row must have Verification pattern -", errContextDoc)
		}
		return nil
	}
	if pat == "-" {
		return fmt.Errorf("%w: Launch %s row cannot have Verification pattern -", errContextDoc, launch)
	}
	if prefix, isWild := strings.CutSuffix(pat, "*"); isWild {
		if len(prefix) < 1 || len(prefix) > maxPrefixPatternLen || !isValidPatternCore(prefix) {
			return fmt.Errorf("%w: invalid prefix Verification pattern in Harness model mapping", errContextDoc)
		}
		return nil
	}
	if len(pat) < 1 || len(pat) > maxLiteralPatternLen || !isValidPatternCore(pat) {
		return fmt.Errorf("%w: invalid literal Verification pattern in Harness model mapping", errContextDoc)
	}
	return nil
}

// highAgentPatterns returns verification patterns for Role == high and
// Launch == agent (self-verifying harnesses). Fails closed if none exist.
func (m harnessMapping) highAgentPatterns() ([]modelPattern, error) {
	var pats []modelPattern
	for _, r := range m.rows {
		if r.role == roleHigh && r.launch == launchAgent {
			pats = append(pats, newModelPattern(r.pattern))
		}
	}
	if len(pats) == 0 {
		return nil, fmt.Errorf("%w: no high-role agent verification pattern in Harness model mapping", errContextDoc)
	}
	return pats, nil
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
	return bytes.Equal(b[:end], mappingSectionHeading)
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
		if c < asciiPrintableMin || c > asciiPrintableMax {
			return false
		}
		if c != ' ' {
			hasNonSpace = true
		}
	}
	return hasNonSpace
}

func isValidPatternCore(s string) bool {
	if len(s) == 0 || !isLowerAlnum(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isPatternBodyChar(s[i]) {
			return false
		}
	}
	return true
}

func isLowerAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

func isPatternBodyChar(c byte) bool {
	return isLowerAlnum(c) || c == '.' || c == '-'
}
