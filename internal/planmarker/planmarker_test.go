package planmarker_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/planmarker"
)

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read testdata/%s: %v", name, err)
	}
	return b
}

func TestLines(t *testing.T) {
	t.Parallel()

	t.Run("empty document", func(t *testing.T) {
		t.Parallel()
		lines, unclosed := planmarker.Lines(nil)
		if len(lines) != 0 || unclosed {
			t.Fatalf("Lines(nil) = (%d lines, unclosed=%v), want (0, false)", len(lines), unclosed)
		}
	})

	t.Run("fences, indentation, CRLF, invalid UTF-8, and lines over 64 KiB", func(t *testing.T) {
		t.Parallel()
		longLine := bytes.Repeat([]byte("a"), 70*1024)
		invalidUTF8 := []byte("bad-\xff-\xfe-bytes")
		var doc bytes.Buffer
		doc.WriteString("plain\r\n")
		doc.WriteString("   ````markdown\n")
		doc.WriteString("```\n") // too short to close 4-backtick fence
		doc.WriteString("~~~~\n")
		doc.WriteString("```` trailing text\n") // non-blank tail does not close
		doc.WriteString("   ````` \t\r\n")      // closes 4-backtick fence
		doc.WriteString("    ```\n")            // 4-space indent is not a fence
		doc.WriteString("\t```\n")              // tab indent is not a fence
		doc.Write(invalidUTF8)
		doc.WriteByte('\n')
		doc.Write(longLine)
		doc.WriteByte('\n')

		lines, unclosed := planmarker.Lines(doc.Bytes())
		if unclosed {
			t.Fatal("unclosed = true, want false")
		}
		if len(lines) != 10 {
			t.Fatalf("len(lines) = %d, want 10", len(lines))
		}
		wantFenced := []bool{false, true, true, true, true, true, false, false, false, false}
		wantCR := []bool{true, false, false, false, false, true, false, false, false, false}
		for i, l := range lines {
			if l.Fenced() != wantFenced[i] {
				t.Errorf("line %d (%q) Fenced = %v, want %v", i, l.Text(), l.Fenced(), wantFenced[i])
			}
			if l.HasCR() != wantCR[i] {
				t.Errorf("line %d (%q) HasCR = %v, want %v", i, l.Text(), l.HasCR(), wantCR[i])
			}
		}
		if !bytes.Equal(lines[8].Text(), invalidUTF8) {
			t.Errorf("invalid UTF-8 modified: got %x, want %x", lines[8].Text(), invalidUTF8)
		}
		if !bytes.Equal(lines[9].Text(), longLine) {
			t.Errorf("long line length = %d, want %d", len(lines[9].Text()), len(longLine))
		}
	})

	t.Run("unclosed tilde fence", func(t *testing.T) {
		t.Parallel()
		_, unclosed := planmarker.Lines([]byte("before\n~~~\ninside\n"))
		if !unclosed {
			t.Fatal("unclosed = false, want true")
		}
	})

	t.Run("only one trailing CR stripped", func(t *testing.T) {
		t.Parallel()
		lines, unclosed := planmarker.Lines([]byte("a\r\r\n"))
		if unclosed || len(lines) != 1 {
			t.Fatalf("got (%d, %v), want (1, false)", len(lines), unclosed)
		}
		if !lines[0].HasCR() || !bytes.Equal(lines[0].Text(), []byte("a\r")) {
			t.Errorf("got (%q, hasCR=%v), want (%q, true)", lines[0].Text(), lines[0].HasCR(), "a\r")
		}
	})
}

func TestParseTarget(t *testing.T) {
	t.Parallel()

	single, err := planmarker.ParseTarget("single")
	if err != nil || !single.IsSingle() || single.Number() != "" || single.String() != "single" {
		t.Fatalf("ParseTarget(single) = (%+v, %v)", single, err)
	}

	huge := "123456789012345678901234567890"
	num, err := planmarker.ParseTarget(huge)
	if err != nil || num.IsSingle() || num.Number() != huge || num.String() != huge {
		t.Fatalf("ParseTarget(%q) = (%+v, %v)", huge, num, err)
	}

	for _, bad := range []string{"", "0", "01", "-1", "+1", "1a", "single ", " single"} {
		if _, err := planmarker.ParseTarget(bad); !errors.Is(err, planmarker.ErrInvalidTarget) {
			t.Errorf("ParseTarget(%q) error = %v, want ErrInvalidTarget", bad, err)
		}
	}
}

func TestParseOldValues(t *testing.T) {
	t.Parallel()

	doc := []byte(strings.Join([]string{
		"### Other section",
		"| `outside` | `low` |",
		"",
		"### PR marker conventions  ",
		"| `opus` | `high` |",
		"| `sonnet` | `low` |",
		"| `dup` | `high` |",
		"| `dup` | `low` |",
		"| `has space` | `low` |",
		"| `has\ttab` | `low` |",
		"| `bad` | `unknown` |",
		"| ` |",
		"```markdown",
		"| `fenced` | `low` |",
		"```",
		"### Next section",
		"| `after` | `high` |",
		"",
	}, "\r\n"))

	old := planmarker.ParseOldValues(doc)
	if v, ok := old.Lookup("opus"); !ok || v != planmarker.ValueHigh {
		t.Errorf("Lookup(opus) = (%q, %v), want (%q, true)", v, ok, planmarker.ValueHigh)
	}
	if v, ok := old.Lookup("sonnet"); !ok || v != planmarker.ValueLow {
		t.Errorf("Lookup(sonnet) = (%q, %v), want (%q, true)", v, ok, planmarker.ValueLow)
	}
	for _, rejected := range []string{"outside", "dup", "has space", "has\ttab", "bad", "fenced", "after"} {
		if v, ok := old.Lookup(rejected); ok {
			t.Errorf("Lookup(%q) = (%q, true), want absent", rejected, v)
		}
	}

	unclosed := append(bytes.Clone(doc), []byte("\n```text\nunclosed\n")...)
	if v, ok := planmarker.ParseOldValues(unclosed).Lookup("opus"); ok {
		t.Errorf("unclosed fence Lookup(opus) = (%q, true), want absent", v)
	}
}

func TestLocateFieldAndReadRequirement(t *testing.T) {
	t.Parallel()

	markers := readTestdata(t, "markers.md")
	single := readTestdata(t, "single.md")
	old := opusOldValues()

	t.Run("markers canonical, old value, absent, no section", func(t *testing.T) {
		t.Parallel()
		r1 := planmarker.ReadRequirement(markers, mustTarget(t, "1"), old)
		if v, ok := r1.Value(); r1.Place() != planmarker.PlaceValue || !ok || v != planmarker.ValueHigh || string(r1.Written()) != "high" {
			t.Errorf("PR-1 reading = (place=%v, val=%q, ok=%v, written=%q)", r1.Place(), v, ok, r1.Written())
		}
		r2 := planmarker.ReadRequirement(markers, mustTarget(t, "2"), old)
		if v, ok := r2.Value(); r2.Place() != planmarker.PlaceValue || !ok || v != planmarker.ValueHigh || string(r2.Written()) != "opus" {
			t.Errorf("PR-2 reading = (place=%v, val=%q, ok=%v, written=%q)", r2.Place(), v, ok, r2.Written())
		}
		r3 := planmarker.ReadRequirement(markers, mustTarget(t, "3"), old)
		if r3.Place() != planmarker.PlaceAbsent || r3.Written() != nil {
			t.Errorf("PR-3 reading = (place=%v, written=%q), want PlaceAbsent", r3.Place(), r3.Written())
		}
		r9 := planmarker.ReadRequirement(markers, mustTarget(t, "9"), old)
		if r9.Place() != planmarker.PlaceNoSection {
			t.Errorf("PR-9 place = %v, want PlaceNoSection", r9.Place())
		}
	})

	t.Run("single plan and single target on markers plan", func(t *testing.T) {
		t.Parallel()
		rs := planmarker.ReadRequirement(single, mustTarget(t, "single"), old)
		if v, ok := rs.Value(); rs.Place() != planmarker.PlaceValue || !ok || v != planmarker.ValueStandardHighReview {
			t.Errorf("single reading = (place=%v, val=%q, ok=%v)", rs.Place(), v, ok)
		}
		rm := planmarker.ReadRequirement(markers, mustTarget(t, "single"), old)
		if rm.Place() != planmarker.PlaceMultiple {
			t.Errorf("single on markers plan place = %v, want PlaceMultiple", rm.Place())
		}
	})

	t.Run("unreadable value and invalid UTF-8 preserved in Written", func(t *testing.T) {
		t.Parallel()
		rawVal := []byte("tier-\xff-x")
		mod := bytes.Replace(markers, []byte(": high"), append([]byte(": "), rawVal...), 1)
		r := planmarker.ReadRequirement(mod, mustTarget(t, "1"), old)
		if _, ok := r.Value(); r.Place() != planmarker.PlaceValue || ok || !bytes.Equal(r.Written(), rawVal) {
			t.Errorf("unreadable reading = (place=%v, ok=%v, written=%x), want (PlaceValue, false, %x)", r.Place(), ok, r.Written(), rawVal)
		}
	})

	t.Run("PlaceMultiple cases and zero Target", func(t *testing.T) {
		t.Parallel()
		// Zero target and empty field fail closed.
		if p, _ := planmarker.LocateField(markers, planmarker.Target{}, []byte("x")); p != planmarker.PlaceMultiple {
			t.Errorf("zero target place = %v, want PlaceMultiple", p)
		}
		if p, _ := planmarker.LocateField(markers, mustTarget(t, "1"), nil); p != planmarker.PlaceMultiple {
			t.Errorf("empty field place = %v, want PlaceMultiple", p)
		}
		// Unclosed fence.
		unclosed := append(bytes.Clone(markers), []byte("\n```text\nunclosed\n")...)
		if r := planmarker.ReadRequirement(unclosed, mustTarget(t, "1"), old); r.Place() != planmarker.PlaceMultiple {
			t.Errorf("unclosed fence place = %v, want PlaceMultiple", r.Place())
		}
		// Duplicate section.
		dupSec := append(bytes.Clone(markers), markers...)
		if r := planmarker.ReadRequirement(dupSec, mustTarget(t, "1"), old); r.Place() != planmarker.PlaceMultiple {
			t.Errorf("duplicate section place = %v, want PlaceMultiple", r.Place())
		}
		// Fenced value line inside target section.
		var fencedVal bytes.Buffer
		for line := range bytes.SplitAfterSeq(markers, []byte("\n")) {
			if bytes.Contains(line, []byte(": high")) {
				fencedVal.WriteString("```text\n")
				fencedVal.Write(line)
				fencedVal.WriteString("```\n")
				continue
			}
			fencedVal.Write(line)
		}
		if r := planmarker.ReadRequirement(fencedVal.Bytes(), mustTarget(t, "1"), old); r.Place() != planmarker.PlaceMultiple {
			t.Errorf("fenced value place = %v, want PlaceMultiple", r.Place())
		}
	})
}

func TestReadCheckbox(t *testing.T) {
	t.Parallel()

	kindByName := map[string]planmarker.Checkbox{
		"green":   planmarker.CheckboxGreenGate,
		"created": planmarker.CheckboxPRCreated,
		"merged":  planmarker.CheckboxPRMerged,
		"next":    planmarker.CheckboxNextBranch,
		"none":    planmarker.CheckboxNone,
	}

	raw := readTestdata(t, "checkboxes.txt")
	for i, line := range bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n")) {
		parts := bytes.SplitN(line, []byte("|"), 3)
		if len(parts) != 3 {
			t.Fatalf("checkboxes.txt line %d malformed: %q", i+1, line)
		}
		wantKind, exists := kindByName[string(parts[0])]
		if !exists {
			t.Fatalf("checkboxes.txt line %d unknown kind %q", i+1, parts[0])
		}
		wantOK := wantKind != planmarker.CheckboxNone
		var wantMark byte
		if len(parts[1]) == 1 {
			wantMark = parts[1][0]
		}
		gotKind, gotMark, gotOK := planmarker.ReadCheckbox(parts[2])
		if gotKind != wantKind || gotMark != wantMark || gotOK != wantOK {
			t.Errorf("line %d (%q): got (%v, %q, %v), want (%v, %q, %v)",
				i+1, parts[2], gotKind, gotMark, gotOK, wantKind, wantMark, wantOK)
		}
	}
}

// TestMarkerHeadingRules reads marker_headings.txt, whose lines are "yes" (a
// marker heading), "loose" (one that only looks like a marker heading), or
// "no", then "|" and the line, with both IsMarkerHeading and
// LooksLikeMarkerHeading.
func TestMarkerHeadingRules(t *testing.T) {
	t.Parallel()

	raw := readTestdata(t, "marker_headings.txt")
	for i, line := range bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n")) {
		want, heading, found := bytes.Cut(line, []byte("|"))
		if !found || (string(want) != "yes" && string(want) != "loose" && string(want) != "no") {
			t.Fatalf("marker_headings.txt line %d malformed: %q", i+1, line)
		}
		if got := planmarker.IsMarkerHeading(heading); got != (string(want) == "yes") {
			t.Errorf("line %d (%q): IsMarkerHeading = %v, want %s", i+1, heading, got, want)
		}
		if got := planmarker.LooksLikeMarkerHeading(heading); got != (string(want) != "no") {
			t.Errorf("line %d (%q): LooksLikeMarkerHeading = %v, want %s", i+1, heading, got, want)
		}
		// Trailing spaces and tabs keep a marker heading one. They are added
		// here because the repository's hooks strip them from the file.
		if string(want) == "yes" {
			padded := append(bytes.Clone(heading), " \t"...)
			if !planmarker.IsMarkerHeading(padded) {
				t.Errorf("line %d with trailing white space (%q): IsMarkerHeading = false, want yes", i+1, padded)
			}
		}
	}
}

// TestIsChecklistMergedLabel: the label of a PR's line in the checklist
// chapter is read with and without its parenthesis, and any other number,
// spacing, or ending is not.
func TestIsChecklistMergedLabel(t *testing.T) {
	t.Parallel()
	raw := readTestdata(t, "checklist_merged.txt")
	for i, line := range bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n")) {
		want, label, ok := bytes.Cut(line, []byte("|"))
		if !ok || (string(want) != "yes" && string(want) != "no") {
			t.Fatalf("checklist_merged.txt line %d malformed: %q", i+1, line)
		}
		if got := planmarker.IsChecklistMergedLabel(label); got != (string(want) == "yes") {
			t.Errorf("IsChecklistMergedLabel(%q) = %v, want %s", label, got, want)
		}
	}
}

// TestCheckboxLabel checks that each kind's label, written as an unchecked
// checkbox line, reads back as that kind, and that CheckboxNone has no label.
func TestCheckboxLabel(t *testing.T) {
	t.Parallel()

	for _, kind := range []planmarker.Checkbox{
		planmarker.CheckboxGreenGate, planmarker.CheckboxPRCreated,
		planmarker.CheckboxPRMerged, planmarker.CheckboxNextBranch,
	} {
		label := planmarker.CheckboxLabel(kind)
		if gotKind, gotMark, ok := planmarker.ReadCheckbox(append([]byte("- [ ] "), label...)); gotKind != kind || gotMark != ' ' || !ok {
			t.Errorf("CheckboxLabel(%v) = %q reads back as (%v, %q, %v)", kind, label, gotKind, gotMark, ok)
		}
	}
	if label := planmarker.CheckboxLabel(planmarker.CheckboxNone); label != nil {
		t.Errorf("CheckboxLabel(CheckboxNone) = %q, want nil", label)
	}
}

// opusOldValues is an old-value table that maps the old value in markers.md.
func opusOldValues() planmarker.OldValues {
	return planmarker.ParseOldValues([]byte("### PR marker conventions\n| `opus` | `high` |\n"))
}

func mustTarget(t *testing.T, s string) planmarker.Target {
	t.Helper()
	tgt, err := planmarker.ParseTarget(s)
	if err != nil {
		t.Fatal(err)
	}
	return tgt
}

// rejectedPlans reads progress_rejects.txt: plans that each break the fixed
// form in one way, each after a "%%% <name>" line.
func rejectedPlans(t *testing.T) map[string][]byte {
	t.Helper()
	plans := map[string][]byte{}
	var name string
	for line := range bytes.SplitAfterSeq(readTestdata(t, "progress_rejects.txt"), []byte("\n")) {
		if rest, ok := bytes.CutPrefix(line, []byte("%%% ")); ok {
			name = string(bytes.TrimSuffix(rest, []byte("\n")))
			plans[name] = nil
			continue
		}
		if name == "" {
			t.Fatalf("progress_rejects.txt: text before the first case: %q", line)
		}
		plans[name] = append(plans[name], line...)
	}
	return plans
}

// TestParseProgress checks the PRs, their progress, and the next PR of plans
// with and without markers.
func TestParseProgress(t *testing.T) {
	t.Parallel()

	type pr struct {
		target          string
		created, merged bool
	}
	single := readTestdata(t, "single.md")
	noRecord, _, found := bytes.Cut(single, []byte("## 6."))
	if !found {
		t.Fatal("single.md has no chapter 6")
	}
	cases := map[string]struct {
		plan    []byte
		markers bool
		prs     []pr
		next    string // "" when every PR is created
	}{
		// A skipped box counts as checked; lines in a code fence and lines
		// outside every marker (a look-alike checkbox included) are not read.
		"markers": {
			plan: readTestdata(t, "progress.md"), markers: true,
			prs:  []pr{{"1", true, true}, {"2", true, true}, {"3", false, false}, {"4", false, false}},
			next: "3",
		},
		"markers all created": {
			plan: bytes.ReplaceAll(readTestdata(t, "progress.md"), []byte("- [ ] PR"), []byte("- [x] PR")), markers: true,
			prs: []pr{{"1", true, true}, {"2", true, true}, {"3", true, true}, {"4", true, true}},
		},
		// The CR of a CRLF line is not part of a checkbox's label.
		"markers crlf": {
			plan: bytes.ReplaceAll(readTestdata(t, "progress.md"), []byte("\n"), []byte("\r\n")), markers: true,
			prs:  []pr{{"1", true, true}, {"2", true, true}, {"3", false, false}, {"4", false, false}},
			next: "3",
		},
		"single created":   {plan: single, prs: []pr{{"single", true, false}}},
		"single no record": {plan: noRecord, prs: []pr{{"single", false, false}}, next: "single"},
		// A plan is written with its unchecked record in the checklist before
		// its PR exists: the PR is still to be created.
		"single unchecked":   {plan: bytes.Replace(single, []byte("- [x] PR"), []byte("- [ ] PR"), 1), prs: []pr{{"single", false, false}}, next: "single"},
		"single real record": {plan: bytes.Replace(single, []byte("- [ ] PR"), []byte("- [x] PR"), 1), prs: []pr{{"single", true, true}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, err := planmarker.ParseProgress(c.plan)
			if err != nil {
				t.Fatalf("ParseProgress: %v", err)
			}
			var got []pr
			for _, x := range p.PRs() {
				got = append(got, pr{x.Target().String(), x.Created(), x.Merged()})
			}
			if p.HasMarkers() != c.markers || !slices.Equal(got, c.prs) {
				t.Errorf("ParseProgress = (markers=%v, %v), want (%v, %v)", p.HasMarkers(), got, c.markers, c.prs)
			}
			next, ok := p.NextUncreated()
			if next.String() != c.next || ok != (c.next != "") {
				t.Errorf("NextUncreated = %q, %v; want %q", next, ok, c.next)
			}
		})
	}
}

// TestPlanFormRejects checks that every plan of progress_rejects.txt is
// rejected by both readers of the fixed form.
func TestPlanFormRejects(t *testing.T) {
	t.Parallel()

	plans := rejectedPlans(t)
	// Guards the "%%%" split: a lost or merged case changes the count.
	if len(plans) != 12 {
		t.Fatalf("progress_rejects.txt has %d cases, want 12", len(plans))
	}
	for name, plan := range plans {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := planmarker.ParseProgress(plan); !errors.Is(err, planmarker.ErrPlanForm) {
				t.Errorf("ParseProgress error = %v, want ErrPlanForm", err)
			}
			if _, err := planmarker.FindCreatedURLMatches(plan, "https://github.com/example/repo/pull/41"); !errors.Is(err, planmarker.ErrPlanForm) {
				t.Errorf("FindCreatedURLMatches error = %v, want ErrPlanForm", err)
			}
		})
	}
}

// TestFindCreatedURLMatches checks which created checkbox lines hold a URL
// whole and the marker that holds each.
func TestFindCreatedURLMatches(t *testing.T) {
	t.Parallel()

	const repo = "https://github.com/example/repo/pull/"
	// markers holds the number of the marker holding each match, "" for none.
	cases := []struct {
		plan    string
		url     string
		markers []string
	}{
		// Not the fenced line, nor the lines holding .../pull/410 or 4100.
		{"progress.md", repo + "41", []string{"1"}},
		// Followed by a full-width parenthesis, a byte above '9'.
		{"progress.md", repo + "410", []string{"2"}},
		// A line outside every marker of a plan with markers.
		{"progress.md", repo + "42", []string{""}},
		{"progress.md", repo + "43", []string{""}},
		// A look-alike checkbox is not a created checkbox.
		{"progress.md", repo + "44", nil},
		// Only on a merged and a next-branch checkbox, not a created one.
		{"progress.md", repo + "47", nil},
		// Every occurrence is followed by a digit.
		{"progress.md", repo + "4", nil},
		// A line whose first occurrence is followed by a digit and a later
		// one is not.
		{"progress.md", repo + "45", []string{"4"}},
		// Two lines, in the order of the plan: one outside every marker, then
		// one in a marker section.
		{"progress.md", repo + "46", []string{"", "2"}},
		{"single.md", repo + "1", []string{""}},
	}
	for _, c := range cases {
		t.Run(c.plan+" "+c.url, func(t *testing.T) {
			t.Parallel()
			checkURLMatches(t, readTestdata(t, c.plan), c.url, c.markers)
		})
	}
	if _, err := planmarker.FindCreatedURLMatches(readTestdata(t, "single.md"), ""); !errors.Is(err, planmarker.ErrEmptyURL) {
		t.Errorf("empty URL error = %v, want ErrEmptyURL", err)
	}
}

func checkURLMatches(t *testing.T, plan []byte, url string, want []string) {
	t.Helper()
	matches, err := planmarker.FindCreatedURLMatches(plan, url)
	if err != nil {
		t.Fatalf("FindCreatedURLMatches: %v", err)
	}
	var got []string
	for _, m := range matches {
		target, ok := m.Marker()
		if ok != (target.String() != "") {
			t.Errorf("Marker() = %q, %v: the boolean does not match the marker", target, ok)
		}
		got = append(got, target.String())
	}
	if !slices.Equal(got, want) {
		t.Errorf("markers = %q, want %q", got, want)
	}
}

// TestClassifyRequirement checks the kind of each reading.
func TestClassifyRequirement(t *testing.T) {
	t.Parallel()

	markers := readTestdata(t, "markers.md")
	old := opusOldValues()
	cases := map[string]struct {
		reading planmarker.Reading
		want    planmarker.RequirementKind
	}{
		"canonical":              {planmarker.ReadRequirement(markers, mustTarget(t, "1"), old), planmarker.RequirementCanonical},
		"old value":              {planmarker.ReadRequirement(markers, mustTarget(t, "2"), old), planmarker.RequirementOld},
		"old value not in table": {planmarker.ReadRequirement(markers, mustTarget(t, "2"), planmarker.OldValues{}), planmarker.RequirementUnreadable},
		"no field line":          {planmarker.ReadRequirement(markers, mustTarget(t, "3"), old), planmarker.RequirementAbsent},
		"no section":             {planmarker.ReadRequirement(markers, mustTarget(t, "9"), old), planmarker.RequirementAbsent},
		"several places":         {planmarker.ReadRequirement(markers, mustTarget(t, "single"), old), planmarker.RequirementUnreadable},
		"zero reading":           {planmarker.Reading{}, planmarker.RequirementUnreadable},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := planmarker.ClassifyRequirement(c.reading); got != c.want {
				t.Errorf("ClassifyRequirement = %d, want %d", got, c.want)
			}
		})
	}
}
