//go:build test

package fixprguard

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/relayinputs"
)

var (
	resultTestBase   = strings.Repeat("a", 40)
	resultTestHead   = strings.Repeat("b", 40)
	resultTestCommit = strings.Repeat("c", 40)
	resultTestRange  = resultTestBase + ".." + resultTestHead
)

const resultTestPrompt = "relay-0123456789abcdef"

func resultTestValues(t *testing.T) relayValues {
	t.Helper()
	id, err := ParseRelayPromptID(resultTestPrompt)
	if err != nil {
		t.Fatal(err)
	}
	return relayValues{prompt: id, rng: relayinputs.CommitRange{Base: resultTestBase, Head: resultTestHead}}
}

// capPath and overCapPath are known paths of the longest location and one
// byte longer, so only the length cap tells them apart.
// spacedPath ends in a space, which no location may hold.
const spacedPath = "docs/a.md" + " "

var (
	capPath     = "p/" + strings.Repeat("d", maxRelayLocationLength-5) + ".md"
	overCapPath = "p/" + strings.Repeat("d", maxRelayLocationLength-4) + ".md"
)

func resultTestLocations() relayLocations {
	return relayLocations{
		paths: map[string]struct{}{
			"docs/a.md": {}, "internal/x/x.go": {}, "dir/with:colon": {}, capPath: {}, overCapPath: {},
			// Paths a location's form rejects, listed so the form alone
			// rejects them, not their absence from git.
			spacedPath: {}, "docs/\u00e4.md": {}, "docs/a@b.md": {}, "docs/[a].md": {},
			"docs/../docs/a.md": {}, "./docs/a.md": {}, "/docs/a.md": {}, "docs//a.md": {},
		},
		commits: map[string]struct{}{resultTestCommit: {}},
	}
}

// resultHeader is a header with every item valid, in the order given.
func resultHeader(items ...string) string {
	values := map[string]string{
		relayHeaderModel:  "gemini-3-pro",
		relayHeaderFamily: "Gemini",
		relayHeaderRange:  resultTestRange,
		relayHeaderPrompt: resultTestPrompt,
	}
	var b strings.Builder
	for _, item := range items {
		fmt.Fprintf(&b, "%s: %s\n", item, values[item])
	}
	b.WriteString(relayHeaderEnd + "\n")
	return b.String()
}

// validHeader is the header in the prompt's order.
func validHeader() string { return resultHeader(relayHeaderItems()...) }

// finding is a well-formed finding n at location, with every field.
func finding(n int, location string) string {
	return fmt.Sprintf("### F%d\nLocation: %s\nProblem: p\nIntroduced: this-pr\nHarm: h\nVerification: v\nSeverity: critical\nSuggestion: s\n", n, location)
}

// findings is n well-formed findings at docs/a.md:1.
func findings(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(finding(i+1, "docs/a.md:1"))
	}
	return b.String()
}

func checkResult(t *testing.T, data string) (relayResult, error) {
	t.Helper()
	return checkRelayResult([]byte(data), resultTestValues(t), resultTestLocations())
}

// TestRelayResultAccepted: a file built only from the definitions the
// prompt's format section shows, using every location kind and every field,
// is accepted with each finding's location and severity.
func TestRelayResultAccepted(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString(validHeader())
	b.WriteString("\n")
	locations := []string{
		relayLocationPRBody,
		relayLocationCommitPrefix + resultTestCommit,
		"docs/a.md:3-7",
		"internal/x/x.go:12",
		"internal/x/x.go",
		"dir/with:colon",
	}
	for i, loc := range locations {
		fmt.Fprintf(&b, "%s%d\n", relayFindingPrefix, i+1)
		for _, f := range relayFields() {
			value := "value of " + f.name
			switch f.name {
			case relayFieldLocation:
				value = loc
			case relayFieldSeverity:
				value = relaySeverities()[i%len(relaySeverities())].value
			}
			fmt.Fprintf(&b, "%s: %s\n", f.name, value)
		}
	}
	got, err := checkResult(t, b.String())
	if err != nil {
		t.Fatalf("checkRelayResult: %v", err)
	}
	want := []FindingIndex{
		{Number: 1, Kind: LocationPRBody, Severity: "critical"},
		{Number: 2, Kind: LocationCommit, Commit: resultTestCommit, Severity: "medium"},
		{Number: 3, Kind: LocationFileLines, Path: "docs/a.md", Start: 3, End: 7, Severity: "minor"},
		{Number: 4, Kind: LocationFileLines, Path: "internal/x/x.go", Start: 12, End: 12, Severity: "critical"},
		{Number: 5, Kind: LocationFile, Path: "internal/x/x.go", Severity: "medium"},
		{Number: 6, Kind: LocationFile, Path: "dir/with:colon", Severity: "minor"},
	}
	if !slices.Equal(got.findings, want) || got.malformed != nil || got.model != "gemini-3-pro" || got.family != relayinputs.FamilyGemini {
		t.Errorf("result = %+v", got)
	}
	if len(got.bodies) != len(want) || !strings.HasPrefix(got.bodies[2], "Location: docs/a.md:3-7\n") {
		t.Errorf("bodies = %q", got.bodies)
	}
}

func TestRelayResultAcceptedShapes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		data string
		want int
	}{
		{"no_findings", validHeader() + relayNoFindings + "\n", 0},
		{"no_findings_empty_lines", validHeader() + "\n\n" + relayNoFindings + "\n\n", 0},
		{"header_in_any_order", resultHeader(relayHeaderPrompt, relayHeaderRange, relayHeaderFamily, relayHeaderModel) + findings(1), 1},
		{"no_final_line_feed", validHeader() + strings.TrimSuffix(findings(1), "\n"), 1},
		{"thirty_findings", validHeader() + findings(maxRelayFindings), maxRelayFindings},
		{"model_at_length_cap", strings.Replace(validHeader(), "gemini-3-pro", strings.Repeat("m", maxRelayModelLength), 1) + findings(1), 1},
		{"model_with_spaces", strings.Replace(validHeader(), "gemini-3-pro", "Big Pickle", 1) + findings(1), 1},
		{"tab", validHeader() + strings.Replace(findings(1), "Problem: p", "Problem: p\tq", 1), 1},
		// Inside a code block, no line is read as a delimiter, a field, a
		// header item, or the no-findings line.
		{"code_block_hides_lines", validHeader() + finding(1, "docs/a.md:1") +
			"```\n### F5\nUnknown: x\nRelay-Review-End\nRelay-Review-Model: m\nNo findings.\n```\n", 1},
		{"tilde_block_closed_by_longer_run", validHeader() + finding(1, "docs/a.md:1") + "~~~~ text\n### F9\n~~~~~~\n", 1},
		{"backtick_block_not_closed_by_tilde", validHeader() + finding(1, "docs/a.md:1") + "```\n~~~\n### F2\n```\n", 1},
		{"heading_with_space_continues", validHeader() + strings.Replace(finding(1, "docs/a.md:1"), "Harm: h", "Harm: h\nRoot Cause: c", 1), 1},
		{"lower_case_word_continues", validHeader() + strings.Replace(finding(1, "docs/a.md:1"), "Harm: h", "Harm: h\nnote: c", 1), 1},
		{"optional_fields_left_out", validHeader() + "### F1\nLocation: pr-body\nProblem: p\nIntroduced: pre-existing\nHarm: h\nVerification: v\n", 1},
		{"empty_lines_before_first_field", validHeader() + "### F1\n\nLocation: pr-body\nProblem: p\nIntroduced: x\nHarm: h\nVerification: v\n", 1},
		{"location_at_length_cap", validHeader() + finding(1, capPath), 1},
		{"line_at_digit_cap", validHeader() + finding(1, "docs/a.md:"+strings.Repeat("9", maxRelayLineDigits)), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := checkResult(t, tc.data)
			if err != nil {
				t.Fatalf("checkRelayResult: %v", err)
			}
			if len(got.findings) != tc.want || got.malformed != nil {
				t.Errorf("findings = %+v, malformed = %v", got.findings, got.malformed)
			}
		})
	}
	t.Run("size_at_the_cap", func(t *testing.T) {
		t.Parallel()
		data := validHeader() + finding(1, "docs/a.md:1")
		data += strings.Repeat("x", maxRelayResultBytes-len(data)-1) + "\n"
		if len(data) != maxRelayResultBytes {
			t.Fatalf("size = %d", len(data))
		}
		// A nil error alone would pass a take that sorted the only finding
		// into malformed; F1 must be taken.
		got, err := checkResult(t, data)
		if err != nil {
			t.Fatalf("checkRelayResult = %v", err)
		}
		if len(got.findings) != 1 || got.findings[0].Number != 1 || got.malformed != nil {
			t.Errorf("findings = %+v, malformed = %v", got.findings, got.malformed)
		}
	})
	t.Run("other_severity_dropped", func(t *testing.T) {
		t.Parallel()
		got, err := checkResult(t, validHeader()+strings.Replace(finding(1, "docs/a.md:1"), "Severity: critical", "Severity: high", 1))
		if err != nil || len(got.findings) != 1 || got.findings[0].Severity != "" {
			t.Fatalf("result = %+v, %v", got, err)
		}
	})
}

// TestRelayResultRejected: each input breaks one rule only, and is rejected
// by that rule's name.
func TestRelayResultRejected(t *testing.T) {
	t.Parallel()
	good := validHeader() + findings(1)
	for _, tc := range []struct {
		name string
		data string
		want RelayRejection
	}{
		{"not_utf8", good + "\xff\n", RejectEncoding},
		{"bom", utf8BOM + good, RejectEncoding},
		{"nul", good + "a\x00b\n", RejectEncoding},
		{"carriage_return", strings.ReplaceAll(good, "\n", "\r\n"), RejectEncoding},
		{"delete", good + "a\x7fb\n", RejectEncoding},
		{"c1_control", good + "a\u0085b\n", RejectEncoding},
		{"over_the_size_cap", good + strings.Repeat("x", maxRelayResultBytes), RejectTooLarge},
		{"no_header", findings(1), RejectHeader},
		{"empty_file", "", RejectHeader},
		{"item_missing", resultHeader(relayHeaderModel, relayHeaderFamily, relayHeaderRange) + findings(1), RejectHeader},
		{"item_repeated", resultHeader(relayHeaderModel, relayHeaderModel, relayHeaderFamily, relayHeaderRange, relayHeaderPrompt) + findings(1), RejectHeader},
		{"unknown_item", "Relay-Review-Series: x\n" + good, RejectHeader},
		{"no_end_line", strings.Replace(good, relayHeaderEnd+"\n", "", 1), RejectHeader},
		{"empty_line_in_header", "\n" + good, RejectHeader},
		{"no_space_after_colon", strings.Replace(good, relayHeaderModel+": ", relayHeaderModel+":", 1), RejectHeader},
		{"model_over_the_cap", strings.Replace(good, "gemini-3-pro", strings.Repeat("m", maxRelayModelLength+1), 1), RejectHeader},
		{"model_empty", strings.Replace(good, "gemini-3-pro", "", 1), RejectHeader},
		{"model_leading_space", strings.Replace(good, "gemini-3-pro", " gemini", 1), RejectHeader},
		{"model_trailing_space", strings.Replace(good, "gemini-3-pro", "gemini ", 1), RejectHeader},
		{"model_mention", strings.Replace(good, "gemini-3-pro", "@gemini", 1), RejectHeader},
		{"model_closing_reference", strings.Replace(good, "gemini-3-pro", "fixes https://github.com/o/r/issues/1", 1), RejectHeader},
		{"family_spelling", strings.Replace(good, ": Gemini", ": gemini", 1), RejectHeader},
		{"range_short", strings.Replace(good, resultTestRange, resultTestBase[:12]+".."+resultTestHead, 1), RejectHeader},
		{"range_upper_case", strings.Replace(good, resultTestRange, strings.ToUpper(resultTestRange), 1), RejectHeader},
		{"prompt_form", strings.Replace(good, resultTestPrompt, "relay-0123", 1), RejectHeader},
		{"other_prompt", strings.Replace(good, resultTestPrompt, "relay-fedcba9876543210", 1), RejectPromptID},
		{"other_range", strings.Replace(good, resultTestRange, resultTestBase+".."+resultTestCommit, 1), RejectRange},
		{"nothing_after_header", validHeader(), RejectFindings},
		{"only_empty_lines", validHeader() + "\n\n", RejectFindings},
		{"thirty_one_findings", validHeader() + findings(maxRelayFindings+1), RejectFindings},
		{"first_is_not_one", validHeader() + finding(2, "docs/a.md:1"), RejectFindings},
		{"number_skipped", validHeader() + finding(1, "docs/a.md:1") + finding(3, "docs/a.md:1"), RejectFindings},
		{"leading_zero", validHeader() + strings.Replace(findings(1), "### F1", "### F01", 1), RejectFindings},
		{"leading_zero_after_a_finding", validHeader() + findings(1) + "### F02\n", RejectFindings},
		{"ten_digits_after_a_finding", validHeader() + findings(1) + "### F0000000002\n", RejectFindings},
		{"no_findings_then_finding", validHeader() + relayNoFindings + "\n" + findings(1), RejectFindings},
		{"text_after_no_findings", validHeader() + relayNoFindings + "\nmore\n", RejectFindings},
		{"text_before_first_finding", validHeader() + "Summary\n" + findings(1), RejectFindings},
		{"header_item_in_finding", good + relayHeaderModel + ": m\n", RejectFindings},
		{"unknown_header_form_in_finding", good + "Relay-Review-Extra: m\n", RejectFindings},
		{"end_line_in_finding", good + relayHeaderEnd + "\n", RejectFindings},
		{"no_findings_in_finding", good + relayNoFindings + "\n", RejectFindings},
		{"code_block_left_open", good + "```\ncode\n", RejectFindings},
		{"code_block_closed_by_shorter_run", good + "````\ncode\n```\n", RejectFindings},
		// A run after a field heading is not at the start of the line, so it
		// opens no block, and the run below it opens one left open.
		{"fence_after_field_heading", validHeader() + strings.Replace(findings(1), "Harm: h", "Harm: ```\nx\n```", 1), RejectFindings},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := checkResult(t, tc.data)
			rej, ok := errors.AsType[*ResultRejectedError](err)
			if !ok || !errors.Is(err, ErrResultRejected) {
				t.Fatalf("checkRelayResult = %v, want a rejection", err)
			}
			if rej.Rule != tc.want {
				t.Errorf("rule = %q, want %q", rej.Rule, tc.want)
			}
		})
	}
}

// TestRelayResultMalformed: a finding whose fields or location do not pass is
// returned by number, and the others are still read.
func TestRelayResultMalformed(t *testing.T) {
	t.Parallel()
	field := func(from, to string) string { return strings.Replace(finding(2, "docs/a.md:1"), from, to, 1) }
	loc := func(l string) string { return finding(2, l) }
	for _, tc := range []struct{ name, second string }{
		{"required_missing", field("Harm: h\n", "")},
		{"field_repeated", field("Problem: p\n", "Problem: p\nProblem: q\n")},
		{"unknown_field", field("Harm: h\n", "Harm: h\nCause: c\n")},
		{"blank_value", field("Problem: p", "Problem:  ")},
		{"blank_severity", field("Severity: critical", "Severity:  ")},
		{"text_before_first_field", field("Location:", "Intro\nLocation:")},
		{"location_space", loc("docs/a.md :1")},
		{"location_two_lines", field("Location: docs/a.md:1", "Location: docs/a.md:1\nmore")},
		{"location_non_ascii", loc("docs/ä.md")},
		{"location_at_sign", loc("docs/a@b.md")},
		{"location_bracket", loc("docs/[a].md")},
		{"location_over_cap", loc(overCapPath)},
		{"line_zero", loc("docs/a.md:0")},
		{"line_leading_zero", loc("docs/a.md:01")},
		{"line_over_digit_cap", loc("docs/a.md:1" + strings.Repeat("0", maxRelayLineDigits))},
		{"start_after_end", loc("docs/a.md:5-3")},
		{"path_unknown", loc("docs/b.md:1")},
		{"path_unknown_file", loc("docs/b.md")},
		{"path_dot_dot", loc("docs/../docs/a.md")},
		{"path_dot", loc("./docs/a.md")},
		{"path_leading_slash", loc("/docs/a.md")},
		{"path_empty_element", loc("docs//a.md")},
		{"commit_not_in_range", loc(relayLocationCommitPrefix + resultTestBase)},
		// pr-body is matched whole: with a line it is not the PR body.
		{"pr_body_with_line", loc(relayLocationPRBody + ":1")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			data := validHeader() + finding(1, "docs/a.md:1") + tc.second + finding(3, "pr-body")
			got, err := checkResult(t, data)
			if err != nil {
				t.Fatalf("checkRelayResult: %v", err)
			}
			if !slices.Equal(got.malformed, []int{2}) {
				t.Errorf("malformed = %v, want [2]", got.malformed)
			}
			if len(got.findings) != 2 || got.findings[0].Number != 1 || got.findings[1].Number != 3 {
				t.Errorf("findings = %+v", got.findings)
			}
		})
	}
}

func TestCompareFamilyAndSeries(t *testing.T) {
	t.Parallel()
	m := func(f relayinputs.Family, s string) relayModel {
		return relayModel{family: f, series: mustSeries(t, s)}
	}
	a, g, o := relayinputs.FamilyAnthropic, relayinputs.FamilyGemini, relayinputs.FamilyOther
	opus, sonnet := mustSeries(t, "opus"), mustSeries(t, "sonnet")
	for _, tc := range []struct {
		name       string
		reviewer   relayinputs.Family
		chosen     relayinputs.Family // the reviewer's family when empty
		series     relayinputs.Series
		models     []relayModel
		wantFamily Comparison
		wantSeries Comparison
	}{
		{"no_model", a, "", opus, nil, ComparisonNone, ComparisonNone},
		{"no_model_series_unknown", a, "", relayinputs.Series{}, nil, ComparisonNone, ComparisonNone},
		// The series answer was for the chosen family, so a reviewer that
		// declares another family is incomparable by series on either side.
		{"declared_not_chosen_same_family", g, a, opus, []relayModel{m(g, "opus")}, ComparisonSame, ComparisonIncomparable},
		{"declared_not_chosen_other_family", g, a, opus, []relayModel{m(a, "opus")}, ComparisonDifferent, ComparisonIncomparable},
		{"declared_not_chosen_no_model", g, a, opus, nil, ComparisonNone, ComparisonNone},
		{"different", g, "", relayinputs.Series{}, []relayModel{m(a, "opus")}, ComparisonDifferent, ComparisonIncomparable},
		{"different_with_series", g, "", opus, []relayModel{m(a, "opus")}, ComparisonDifferent, ComparisonDifferent},
		{"same_series", a, "", opus, []relayModel{m(a, "opus")}, ComparisonSame, ComparisonSame},
		{"same_family_other_series", a, "", sonnet, []relayModel{m(a, "opus")}, ComparisonSame, ComparisonDifferent},
		{"same_family_series_unknown", a, "", relayinputs.Series{}, []relayModel{m(a, "opus")}, ComparisonSame, ComparisonIncomparable},
		{"any_model_same", a, "", opus, []relayModel{m(g, "pro"), m(a, "opus")}, ComparisonSame, ComparisonSame},
		{"reviewer_other", o, "", opus, []relayModel{m(a, "opus")}, ComparisonIncomparable, ComparisonIncomparable},
		{"both_other", o, "", opus, []relayModel{m(o, "opus")}, ComparisonIncomparable, ComparisonIncomparable},
		{"model_other", g, "", relayinputs.Series{}, []relayModel{m(o, "x")}, ComparisonIncomparable, ComparisonIncomparable},
		{"same_beats_other", a, "", opus, []relayModel{m(o, "x"), m(a, "opus")}, ComparisonSame, ComparisonSame},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := compareFamily(tc.reviewer, tc.models); got != tc.wantFamily {
				t.Errorf("compareFamily = %v, want %v", got, tc.wantFamily)
			}
			chosen := tc.chosen
			if chosen == "" {
				chosen = tc.reviewer
			}
			if got := compareSeries(tc.reviewer, chosen, tc.series, tc.models); got != tc.wantSeries {
				t.Errorf("compareSeries = %v, want %v", got, tc.wantSeries)
			}
		})
	}
}

// TestFormatRelayFindings: each well-formed finding's text is fenced, and a
// malformed finding is left out.
func TestFormatRelayFindings(t *testing.T) {
	t.Parallel()
	got, err := checkResult(t, validHeader()+finding(1, "docs/a.md:1")+finding(2, "nowhere.md"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := formatRelayFindings(got, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("F1\n"+fenceBeginPrefix)) || bytes.Contains(data, []byte("F2\n")) {
		t.Errorf("findings file = %q", data)
	}
	if !bytes.Contains(data, []byte("Harm: h\n")) {
		t.Errorf("the finding's text is not in the file: %q", data)
	}
}

// TestRelayFormatSectionAccepted: a result file made from the text the
// prompt's format section shows (its header block with the placeholders
// filled in, and a finding with every field the section lists) is accepted,
// so the section and the check cannot drift apart.
func TestRelayFormatSectionAccepted(t *testing.T) {
	t.Parallel()
	values := resultTestValues(t)
	section := relayFormatSection(values, "build/x-result.md")
	_, rest, ok := strings.Cut(section, "```\n")
	header, rest, ok2 := strings.Cut(rest, "```\n")
	if !ok || !ok2 {
		t.Fatalf("no header block in %q", section)
	}
	header = strings.NewReplacer("<your model>", "gemini-3-pro", "<your family>", "Gemini").Replace(header)
	var finding strings.Builder
	finding.WriteString(relayFindingPrefix + "1\n")
	fieldLine := regexp.MustCompile(`(?m)^- ([A-Z][A-Za-z-]*) \((required|optional)\): `)
	matches := fieldLine.FindAllStringSubmatch(rest, -1)
	if len(matches) != len(relayFields()) {
		t.Fatalf("the section lists %d fields, want %d", len(matches), len(relayFields()))
	}
	for _, m := range matches {
		value := "text"
		switch m[1] {
		case relayFieldLocation:
			value = relayLocationPRBody
		case relayFieldSeverity:
			value = relaySeverities()[0].value
		}
		fmt.Fprintf(&finding, "%s: %s\n", m[1], value)
	}
	// A second finding holds only the fields the section marks required.
	fmt.Fprintf(&finding, "%s2\n", relayFindingPrefix)
	for _, m := range matches {
		if m[2] != "required" {
			continue
		}
		value := "text"
		if m[1] == relayFieldLocation {
			value = relayLocationPRBody
		}
		fmt.Fprintf(&finding, "%s: %s\n", m[1], value)
	}
	got, err := checkRelayResult([]byte(header+"\n"+finding.String()), values, resultTestLocations())
	if err != nil {
		t.Fatalf("checkRelayResult: %v", err)
	}
	if len(got.findings) != 2 || got.malformed != nil {
		t.Errorf("result = %+v", got)
	}
}
