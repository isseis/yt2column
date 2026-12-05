package planmarker_test

import (
	"bytes"
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/planmarker"
)

// taskDocKinds are the kinds of testdata/taskdoc.md's lines that are not
// DocLineOther, by line number (1-based).
var taskDocKinds = map[int]planmarker.DocLineKind{
	13: planmarker.DocLineStatusRow,
	14: planmarker.DocLineProcessRow,
	15: planmarker.DocLineCreatedRow,
	16: planmarker.DocLineReviewDateRow,
	17: planmarker.DocLineReviewerRow,
	18: planmarker.DocLineCommentsRow,
	33: planmarker.DocLineHistoryHeading,
	34: planmarker.DocLineHistoryOther,
	35: planmarker.DocLineHistoryOther,
	// The copied approval line carries no PR number.
	36: planmarker.DocLineHistoryOther,
	37: planmarker.DocLineApproval,
	38: planmarker.DocLineHistoryOther,
	// The not-yet-filled marker in place of the PR number.
	39: planmarker.DocLineApproval,
	// More than one space after the bullet, and a login of another form.
	40: planmarker.DocLineHistoryOther,
	41: planmarker.DocLineHistoryOther,
	42: planmarker.DocLineHistoryOther,
	// Lines 43 to 45 are a code block inside the change history.
	46: planmarker.DocLineHistoryOther,
	// A deeper heading stays inside the change history.
	47: planmarker.DocLineHistoryOther,
	// PR numbers of other forms: no digits, a letter after the digits,
	// full-width digits, and no closing parenthesis.
	48: planmarker.DocLineHistoryOther,
	49: planmarker.DocLineHistoryOther,
	50: planmarker.DocLineHistoryOther,
	51: planmarker.DocLineHistoryOther,
}

func kindsOf(lines []planmarker.DocLine) map[int]planmarker.DocLineKind {
	got := map[int]planmarker.DocLineKind{}
	for i, l := range lines {
		if l.Kind != planmarker.DocLineOther {
			got[i+1] = l.Kind
		}
	}
	return got
}

func TestReadTaskDoc(t *testing.T) {
	t.Parallel()
	sample := readTestdata(t, "taskdoc.md")
	crlf := bytes.ReplaceAll(sample, []byte("\n"), []byte("\r\n"))

	cases := []struct {
		name string
		doc  []byte
		want map[int]planmarker.DocLineKind
	}{
		{"sample", sample, taskDocKinds},
		{"CRLF line ends", crlf, taskDocKinds},
		{"no final newline", bytes.TrimSuffix(sample, []byte("\n")), taskDocKinds},
		// The change history must be the last section of level 1 or 2.
		{"change history not the last section", append(bytes.Clone(sample), "\n## Appendix\n"...), func() map[int]planmarker.DocLineKind {
			want := map[int]planmarker.DocLineKind{}
			for k, v := range taskDocKinds {
				if k <= 18 {
					want[k] = v
				}
			}
			return want
		}()},
		{"no status heading", []byte("# t\n\n| Status | `draft` |\n"), map[int]planmarker.DocLineKind{}},
		// A heading between the status heading and the first table does not
		// end the search for the table.
		{
			"table after another heading", []byte("## Document Status\n\n### x\n\n| Status | `draft` |\n| Reviewer |-|\n"),
			map[int]planmarker.DocLineKind{5: planmarker.DocLineStatusRow},
		},
		// A table inside a code block after the status heading is not the
		// status table.
		{
			"fenced table after the status heading", []byte("## Document Status\n\n```\n| Status | `approved` |\n```\n\n| Status | `draft` |\n"),
			map[int]planmarker.DocLineKind{7: planmarker.DocLineStatusRow},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lines, err := planmarker.ReadTaskDoc(c.doc)
			if err != nil {
				t.Fatalf("ReadTaskDoc: %v", err)
			}
			if got := kindsOf(lines); !maps.Equal(got, c.want) {
				t.Errorf("kinds = %v, want %v", got, c.want)
			}
			var joined []byte
			for _, l := range lines {
				joined = append(joined, l.Text...)
			}
			if !bytes.Equal(joined, c.doc) {
				t.Errorf("the lines' Text joined differ from the document")
			}
		})
	}
}

func TestReadTaskDocRejects(t *testing.T) {
	t.Parallel()
	sample := readTestdata(t, "taskdoc.md")
	cases := map[string][]byte{
		"unclosed fence":                append(bytes.Clone(sample), "```\n"...),
		"two status headings":           append(bytes.Clone(sample), "\n## Document Status\n"...),
		"status row twice":              bytes.Replace(sample, []byte("| Comments | - |\n"), []byte("| Comments | - |\n| Status |`approved`|\n"), 1),
		"reviewer row twice, same form": bytes.Replace(sample, []byte("| Comments | - |\n"), []byte("| Comments | - |\n| Reviewer | x |\n"), 1),
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := planmarker.ReadTaskDoc(doc); !errors.Is(err, planmarker.ErrDocForm) {
				t.Errorf("ReadTaskDoc error = %v, want ErrDocForm", err)
			}
		})
	}
}

func TestDocLineParts(t *testing.T) {
	t.Parallel()
	doc := []byte("## Document Status\n\n| Status | `draft` |\r\n| Comments | a | b |\n| Reviewer |  |")
	lines, err := planmarker.ReadTaskDoc(doc)
	if err != nil {
		t.Fatalf("ReadTaskDoc: %v", err)
	}
	cases := []struct {
		line       int
		body, end  string
		cell       string
		cellExists bool
	}{
		{0, "## Document Status", "\n", "", false},
		{2, "| Status | `draft` |", "\r\n", "`draft`", true},
		// The cell text is not split on '|'.
		{3, "| Comments | a | b |", "\n", "a | b", true},
		{4, "| Reviewer |  |", "", "", true},
	}
	for _, c := range cases {
		l := lines[c.line]
		if string(l.Body()) != c.body || string(l.End()) != c.end {
			t.Errorf("line %d: Body %q End %q, want %q %q", c.line, l.Body(), l.End(), c.body, c.end)
		}
		cell, ok := l.Cell()
		if string(cell) != c.cell || ok != c.cellExists {
			t.Errorf("line %d: Cell = %q, %v; want %q, %v", c.line, cell, ok, c.cell, c.cellExists)
		}
	}
}

// TestMarkerFilled reads testdata/marker_filled.txt: each line is the
// expected result, the line before, and the line after, separated by tabs.
func TestMarkerFilled(t *testing.T) {
	t.Parallel()
	var n int
	for row := range strings.Lines(string(readTestdata(t, "marker_filled.txt"))) {
		fields := strings.Split(strings.TrimSuffix(row, "\n"), "\t")
		if len(fields) != 3 {
			t.Fatalf("marker_filled.txt row %q does not have three fields", row)
		}
		want := fields[0] == "yes"
		for _, end := range []string{"\n", "\r\n", ""} {
			before, after := fields[1]+end, fields[2]+end
			if got := planmarker.MarkerFilled([]byte(before), []byte(after)); got != want {
				t.Errorf("MarkerFilled(%q, %q) = %v, want %v", before, after, got, want)
			}
		}
		// A changed line end is not a fill-in.
		if planmarker.MarkerFilled([]byte(fields[1]+"\n"), []byte(fields[2]+"\r\n")) {
			t.Errorf("MarkerFilled accepted a changed line end in %q", row)
		}
		n++
	}
	if n == 0 {
		t.Fatal("marker_filled.txt has no rows")
	}
}

func TestUnfilled(t *testing.T) {
	t.Parallel()
	lines, err := planmarker.ReadTaskDoc(readTestdata(t, "taskdoc.md"))
	if err != nil {
		t.Fatalf("ReadTaskDoc: %v", err)
	}
	for i, l := range lines {
		if want := i+1 == 39; l.Unfilled() != want {
			t.Errorf("line %d: Unfilled = %v, want %v", i+1, l.Unfilled(), want)
		}
	}
}

func TestIsReviewDateAndIsLogin(t *testing.T) {
	t.Parallel()
	dates := map[string]bool{
		"2026-12-05": true, "9999-99-99": true,
		"2026-12-5": false, "2026/12/05": false, "2026-12-055": false, "-": false, "": false,
	}
	for in, want := range dates {
		if got := planmarker.IsReviewDate([]byte(in)); got != want {
			t.Errorf("IsReviewDate(%q) = %v, want %v", in, got, want)
		}
	}
	logins := map[string]bool{
		"isseis": true, "a": true, "A-b-9": true, strings.Repeat("a", 39): true,
		strings.Repeat("a", 40): false, "": false, "-a": false, "a-": false, "a_b": false, "a b": false, "-": false,
	}
	for in, want := range logins {
		if got := planmarker.IsLogin([]byte(in)); got != want {
			t.Errorf("IsLogin(%q) = %v, want %v", in, got, want)
		}
	}
}
