package decide

// The pieces of a Markdown table row the subcommands' table readers share
// (the Model families table and the record tables): the row numbers of a
// table's header and separator, the cell delimiters, the code span a cell
// is wrapped in, and the printable ASCII range a cell value is checked
// against.
const (
	mappingHeaderRowNum    = 1
	mappingSeparatorRowNum = 2
	mappingMinRowWithData  = 3
	minCodeSpanLen         = 3
	asciiPrintableMin      = 0x20
	asciiPrintableMax      = 0x7E
)

type mappingTableState int

const (
	tableBefore mappingTableState = iota
	tableInside
	tableAfter
)

var (
	mappingRowPrefix = []byte("| ")
	mappingRowSuffix = []byte(" |")
	mappingCellSep   = []byte(" | ")
)

func isHeadingLine(b []byte) bool {
	i := 0
	for i < len(b) && b[i] == '#' {
		i++
	}
	return i > 0 && i < len(b) && (b[i] == ' ' || b[i] == '\t')
}

func isPipeLine(b []byte) bool {
	i := 0
	for i < len(b) && (b[i] == ' ' || b[i] == '\t') {
		i++
	}
	return i < len(b) && b[i] == '|'
}
