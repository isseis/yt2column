package decide

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/isseis/yt2column/internal/modelpattern"
	"github.com/isseis/yt2column/internal/planmarker"
	"github.com/isseis/yt2column/internal/relayinputs"
)

const (
	familiesColumnCount = 3
)

var (
	familiesSectionHeading = []byte("### Model families")
	familiesHeaderRow      = []byte("| Model pattern | Family | Series |")
	familiesSeparatorRow   = []byte("|---|---|---|")
)

type modelFamilyRow struct {
	rawPattern string
	pattern    modelpattern.Pattern
	family     relayinputs.Family
	series     relayinputs.Series
}

type modelFamilies struct {
	rows []modelFamilyRow
}

// parseModelFamilies validates the entire "### Model families" table of
// origin/main:.claude/commands/_context.md fail-closed.
func parseModelFamilies(contextDoc []byte) (modelFamilies, error) {
	lines, unclosed := planmarker.Lines(contextDoc)
	var rows []modelFamilyRow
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
			if isFamiliesHeading(text) {
				secCount++
				if secCount > 1 {
					return modelFamilies{}, fmt.Errorf("%w: duplicate Model families section", errContextDoc)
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
				return modelFamilies{}, fmt.Errorf("%w: indented table row in Model families", errContextDoc)
			}
			if tableState == tableAfter {
				return modelFamilies{}, fmt.Errorf("%w: multiple tables in Model families", errContextDoc)
			}
			tableState = tableInside
			rowNum++
			row, isData, err := parseFamilyRow(rowNum, text)
			if err != nil {
				return modelFamilies{}, err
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
		return modelFamilies{}, fmt.Errorf("%w: unclosed code fence in _context.md", errContextDoc)
	}
	if secCount == 0 {
		return modelFamilies{}, fmt.Errorf("%w: missing Model families section", errContextDoc)
	}
	if rowNum < mappingMinRowWithData {
		return modelFamilies{}, fmt.Errorf("%w: missing or empty Model families table", errContextDoc)
	}
	if err := checkFamilyOverlaps(rows); err != nil {
		return modelFamilies{}, err
	}
	return modelFamilies{rows: rows}, nil
}

func parseFamilyRow(rowNum int, text []byte) (modelFamilyRow, bool, error) {
	if rowNum == mappingHeaderRowNum {
		if !bytes.Equal(text, familiesHeaderRow) {
			return modelFamilyRow{}, false, fmt.Errorf("%w: invalid Model families header", errContextDoc)
		}
		return modelFamilyRow{}, false, nil
	}
	if rowNum == mappingSeparatorRowNum {
		if !bytes.Equal(text, familiesSeparatorRow) {
			return modelFamilyRow{}, false, fmt.Errorf("%w: invalid Model families separator", errContextDoc)
		}
		return modelFamilyRow{}, false, nil
	}
	rest, ok := bytes.CutPrefix(text, mappingRowPrefix)
	if !ok {
		return modelFamilyRow{}, false, fmt.Errorf("%w: malformed Model families row", errContextDoc)
	}
	inner, ok := bytes.CutSuffix(rest, mappingRowSuffix)
	if !ok {
		return modelFamilyRow{}, false, fmt.Errorf("%w: malformed Model families row", errContextDoc)
	}
	cells := bytes.Split(inner, mappingCellSep)
	if len(cells) != familiesColumnCount {
		return modelFamilyRow{}, false, fmt.Errorf("%w: Model families row must have 3 columns", errContextDoc)
	}
	vals := make([]string, familiesColumnCount)
	for i, cell := range cells {
		if len(cell) < minCodeSpanLen || cell[0] != '`' || cell[len(cell)-1] != '`' {
			return modelFamilyRow{}, false, fmt.Errorf("%w: Model families cell must be a single code span", errContextDoc)
		}
		val := cell[1 : len(cell)-1]
		if bytes.ContainsAny(val, "`|") {
			return modelFamilyRow{}, false, fmt.Errorf("%w: Model families cell contains forbidden character", errContextDoc)
		}
		vals[i] = string(val)
	}

	rawPat := vals[0]
	if err := validateFamilyPattern(rawPat); err != nil {
		return modelFamilyRow{}, false, err
	}
	fam, err := relayinputs.ParseFamily(vals[1])
	if err != nil {
		return modelFamilyRow{}, false, fmt.Errorf("%w: invalid Family in Model families: %s", errContextDoc, vals[1])
	}
	ser, err := relayinputs.ParseSeries(vals[2])
	if err != nil {
		return modelFamilyRow{}, false, fmt.Errorf("%w: invalid Series in Model families: %s", errContextDoc, vals[2])
	}
	return modelFamilyRow{
		rawPattern: rawPat,
		pattern:    modelpattern.New(rawPat),
		family:     fam,
		series:     ser,
	}, true, nil
}

func validateFamilyPattern(pat string) error {
	if prefix, isWild := strings.CutSuffix(pat, "*"); isWild {
		if !modelpattern.ValidPrefix(prefix) {
			return fmt.Errorf("%w: invalid prefix Model pattern in Model families", errContextDoc)
		}
		return nil
	}
	if !modelpattern.ValidLiteral(pat) {
		return fmt.Errorf("%w: invalid literal Model pattern in Model families", errContextDoc)
	}
	return nil
}

func checkFamilyOverlaps(rows []modelFamilyRow) error {
	for i := range rows {
		for j := i + 1; j < len(rows); j++ {
			a, b := rows[i].rawPattern, rows[j].rawPattern
			if a == b {
				return fmt.Errorf("%w: duplicate Model pattern in Model families: %s", errContextDoc, a)
			}
			if patternsOverlap(a, b) {
				return fmt.Errorf("%w: overlapping Model patterns in Model families: %s, %s", errContextDoc, a, b)
			}
		}
	}
	return nil
}

// lookup returns the unique (Family, Series) matching modelID, or ok=false
// when no pattern in the table matches.
func (m modelFamilies) lookup(modelID string) (relayinputs.Family, relayinputs.Series, bool) {
	for _, r := range m.rows {
		if r.pattern.Matches(modelID) {
			return r.family, r.series, true
		}
	}
	return "", relayinputs.Series{}, false
}

func isFamiliesHeading(b []byte) bool {
	end := len(b)
	for end > 0 && (b[end-1] == ' ' || b[end-1] == '\t') {
		end--
	}
	return bytes.Equal(b[:end], familiesSectionHeading)
}
