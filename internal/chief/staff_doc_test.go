//go:build test

package chief

import (
	"maps"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/chief/paneinput"
	"github.com/isseis/yt2column/internal/doctestutil"
	"github.com/isseis/yt2column/internal/fixprguard"
)

// architectureDoc is chief's current specification, relative to this
// package's directory.
var architectureDoc = filepath.Join("..", "..", "docs", "dev", "chief_architecture.md")

// docColumn returns the cells of column of the first table with that column
// in the section under heading, backticks stripped, failing the test when the
// section or the table is missing.
func docColumn(t *testing.T, doc, heading, column string) []string {
	t.Helper()
	section := doctestutil.SectionOutsideBlocks(doc, heading)
	if section == "" {
		t.Fatalf("%s has no heading %q", architectureDoc, heading)
	}
	table := doctestutil.FindTable(section, column)
	if table == nil {
		t.Fatalf("%s: the section %q has no table with a %s column", architectureDoc, heading, column)
	}
	col := doctestutil.ColumnIndex(table[0], column)
	var cells []string
	for _, row := range table[1:] {
		cells = append(cells, doctestutil.StripBackticks(row[col]))
	}
	return cells
}

// jsonNames returns the JSON member names of the struct type of v.
func jsonNames(v any) []string {
	var names []string
	for field := range reflect.TypeOf(v).Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		names = append(names, name)
	}
	return names
}

// sameSet reports a failure when got and want differ as sets.
func sameSet(t *testing.T, what string, got, want []string) {
	t.Helper()
	got, want = slices.Clone(got), slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s: %s lists %q, the code has %q", architectureDoc, what, got, want)
	}
}

// TestStaffAssignmentRecordDocumented: the item tables of the assignment
// records in chapter 6 name exactly the JSON members of the start and end
// records, so a member added to or dropped from a record is not left out of
// the specification chief (#930) reads them by.
func TestStaffAssignmentRecordDocumented(t *testing.T) {
	doc := doctestutil.ReadDoc(t, architectureDoc)
	sameSet(t, "the start record's items", docColumn(t, doc, "#### 6.4.1. 依頼の始めの記録の項目", "項目"), jsonNames(AssignmentStart{}))
	sameSet(t, "the end record's items", docColumn(t, doc, "#### 6.4.2. 依頼の終わりの記録の項目", "項目"), jsonNames(AssignmentEnd{}))
}

// staffRecordNames are the names the staff records accept for each kind the
// document's list of names holds, keyed by that list's kind cell. Each list
// is read from the code: the enumerations by their Name or String up to the
// first value with none, and the record kinds by the constants the record
// checks compare with.
func staffRecordNames() map[string][]string {
	names := map[string][]string{}
	for k := WorkflowRunpr; k.Name() != ""; k++ {
		names["ワークフロー"] = append(names["ワークフロー"], k.Name())
	}
	var steps []string
	for s := WorkflowStepNone + 1; s.Name() != ""; s++ {
		steps = append(steps, s.Name())
	}
	names["手順"] = steps
	// The command names are the commands the workflow's steps send, each
	// once, in the order of the steps.
	for _, name := range steps {
		step, ok := parseWorkflowStep(name)
		spec, declared := runprWorkflow().Step(step)
		if !ok || !declared {
			panic("staff workflow step " + name + " has no declaration")
		}
		if !slices.Contains(names["コマンド"], spec.command.Name()) {
			names["コマンド"] = append(names["コマンド"], spec.command.Name())
		}
	}
	for a := paneinput.AgentClaudeCode; agentLabel(a) != ""; a++ {
		names["エージェント"] = append(names["エージェント"], agentLabel(a))
	}
	for _, c := range fixprClasses {
		names["/fixpr の区分"] = append(names["/fixpr の区分"], c.String())
	}
	for s := StepUnknown + 1; s.String() != ""; s++ {
		if checkInputs("", []string{s.String()}) == nil {
			names["打った入力"] = append(names["打った入力"], s.String())
		}
	}
	names["PR の状態"] = []string{prStateOpen, prStateMerged, prStateClosed}
	names["終わりの結果"] = []string{assignmentResultOutcome, assignmentResultStopped, assignmentResultReleased}
	for o := AssignmentOutcomeUnreadable + 1; ; o++ {
		if _, ok := parseAssignmentOutcome(o.Name()); !ok {
			break
		}
		names["依頼の結果"] = append(names["依頼の結果"], o.Name())
	}
	for _, name := range staffStopNames {
		names["止めた理由"] = append(names["止めた理由"], name)
	}
	names["次"] = append(slices.Clone(steps), staffNextEnd, staffNextStop)
	names["待ちの場面"] = []string{staffWaitBeforeSend, staffWaitAssignmentEnd}
	names["run の結果"] = []string{staffRunEnded, staffRunStopped, staffRunReleased}
	return names
}

// TestStaffRecordNamesDocumented: the document's list of the staff records'
// names has exactly one row for each kind and, in each, exactly the names
// the code accepts.
func TestStaffRecordNamesDocumented(t *testing.T) {
	const heading = "#### 6.4.3. staff の記録の種類の名前"
	doc := doctestutil.ReadDoc(t, architectureDoc)
	kinds := docColumn(t, doc, heading, "種類")
	cells := docColumn(t, doc, heading, "名前")
	want := staffRecordNames()
	got := map[string][]string{}
	for i, kind := range kinds {
		var names []string
		for name := range strings.SplitSeq(cells[i], "・") {
			names = append(names, strings.TrimSpace(doctestutil.StripBackticks(name)))
		}
		key := strings.ReplaceAll(kind, "`", "")
		if _, dup := got[key]; dup {
			t.Errorf("%s: the list of names has more than one row for %s", architectureDoc, key)
		}
		got[key] = names
	}
	sameSet(t, "the kinds of "+heading, slices.Collect(maps.Keys(got)), slices.Collect(maps.Keys(want)))
	for kind, names := range want {
		sameSet(t, "the names of "+kind, got[kind], names)
	}
}

// staffNextKindNames lists the names of every StaffNextKind, read from the
// code: from the zero value (the stop) up to the first value whose Name is
// the stop's again, so a kind added after the last one is listed.
func staffNextKindNames() []string {
	names := []string{StaffNextStopped.Name()}
	for k := StaffNextStopped + 1; k.Name() != StaffNextStopped.Name(); k++ {
		names = append(names, k.Name())
	}
	return names
}

// TestStaffNextOutputNamesDocumented: the tables of StaffNextOutput's kinds
// and stop reasons name exactly the values staff-next outputs.
func TestStaffNextOutputNamesDocumented(t *testing.T) {
	const heading = "#### 5.4.37. `StaffNextOutput`"
	doc := doctestutil.ReadDoc(t, architectureDoc)
	sameSet(t, "the kinds of "+heading, docColumn(t, doc, heading, "kind"), staffNextKindNames())
	var stops []string
	for _, name := range staffStopNames {
		stops = append(stops, name)
	}
	sameSet(t, "the stop reasons of "+heading, docColumn(t, doc, heading, "stop"), stops)
}

// TestRunprStaffArgumentDocumented: the staff mode form step 1 of runpr.md
// resolves is the text staff types (NewStaffRunpr), so a worker reading the
// document runs in staff mode on what staff sends.
func TestRunprStaffArgumentDocumented(t *testing.T) {
	const heading = "## 1. Resolve the PR, and create it for a standalone change"
	const placeholder = "<number>"
	section := doctestutil.SectionOutsideBlocks(doctestutil.ReadDoc(t, runprDoc), heading)
	if section == "" {
		t.Fatalf("%s has no heading %q", runprDoc, heading)
	}
	var forms []string
	for _, span := range codeSpanInProse.FindAllStringSubmatch(section, -1) {
		if strings.Contains(span[1], "--staff") && strings.HasPrefix(span[1], "/runpr ") {
			forms = append(forms, span[1])
		}
	}
	if len(forms) != 1 || !strings.Contains(forms[0], placeholder) {
		t.Fatalf("%s: step 1 names the staff form as %q; want one form with %s", runprDoc, forms, placeholder)
	}
	pr, err := fixprguard.ParsePRNumber("123456789")
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := paneinput.NewStaffRunpr(pr, paneinput.RouteRunpr)
	if err != nil {
		t.Fatal(err)
	}
	text, err := cmd.Text()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Replace(forms[0], placeholder, pr.String(), 1); got != text {
		t.Errorf("%s: step 1's staff form reads %q, staff types %q", runprDoc, got, text)
	}
}

// staffDefinition is the /staff definition, relative to this package's
// directory.
var staffDefinition = filepath.Join("..", "..", ".claude", "commands", "staff.md")

// kindBranch matches a branch of step 5 of the /staff definition: a bullet
// indented under the numbered step, naming the kind in a code span.
var kindBranch = regexp.MustCompile("(?m)^   - `([a-z_]+)`:")

// TestStaffDefinitionNamesToolValues: the /staff definition branches on
// exactly the output kinds the tool returns and gives the human a row for
// exactly the stop reasons it returns, so a kind or a reason added to the
// tool is not left without a handling in the definition.
func TestStaffDefinitionNamesToolValues(t *testing.T) {
	doc := doctestutil.ReadDoc(t, staffDefinition)

	const stopHeading = "## When the workflow stops"
	section := doctestutil.SectionOutsideBlocks(doc, stopHeading)
	table := doctestutil.FindTable(section, "stop")
	if table == nil {
		t.Fatalf("%s: the section %q has no table with a stop column", staffDefinition, stopHeading)
	}
	var stops []string
	for _, row := range table[1:] {
		stops = append(stops, doctestutil.StripBackticks(row[0]))
	}
	var wantStops []string
	for _, name := range staffStopNames {
		wantStops = append(wantStops, name)
	}
	slices.Sort(stops)
	slices.Sort(wantStops)
	if !slices.Equal(stops, wantStops) {
		t.Errorf("%s: the stop table lists %q, the tool has %q", staffDefinition, stops, wantStops)
	}

	var branches []string
	for _, m := range kindBranch.FindAllStringSubmatch(doctestutil.SectionOutsideBlocks(doc, "## Steps"), -1) {
		branches = append(branches, m[1])
	}
	slices.Sort(branches)
	wantKinds := staffNextKindNames()
	slices.Sort(wantKinds)
	if !slices.Equal(branches, wantKinds) {
		t.Errorf("%s: step 5 branches on %q, the tool's kinds are %q", staffDefinition, branches, wantKinds)
	}
}
