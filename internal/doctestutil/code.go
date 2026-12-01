//go:build test

package doctestutil

import (
	"regexp"
	"slices"
	"strings"
)

// codeSpanRE matches one Markdown code span and captures its content. These
// documents do not nest code spans.
var codeSpanRE = regexp.MustCompile("`([^`]*)`")

// CodeTexts returns the code of doc: the lines inside fenced code blocks,
// fences left out, and the contents of the code spans outside the blocks.
func CodeTexts(doc string) (blockLines, spans []string) {
	var prose strings.Builder
	for _, line := range ScanDocLines(slices.Collect(strings.Lines(doc))) {
		switch {
		case line.Fence:
		case line.Block:
			blockLines = append(blockLines, strings.TrimSpace(line.Text))
		default:
			prose.WriteString(line.Text)
			prose.WriteString("\n")
		}
	}
	for _, m := range codeSpanRE.FindAllStringSubmatch(prose.String(), -1) {
		spans = append(spans, strings.TrimSpace(m[1]))
	}
	return blockLines, spans
}

// FirstCodeSpan returns the content of the first code span in cell.
func FirstCodeSpan(cell string) (string, bool) {
	match := codeSpanRE.FindStringSubmatch(cell)
	if match == nil {
		return "", false
	}
	return match[1], true
}
