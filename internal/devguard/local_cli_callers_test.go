//go:build test

package devguard

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// localCLIReviewPath is the shared local CLI review procedure.
const localCLIReviewPath = "../../.claude/commands/_lib/local-cli-review.md"

// localCLIReviewName is the procedure's path as the command documents name
// it; the longer form .claude/commands/_lib/local-cli-review.md ends with it.
const localCLIReviewName = "_lib/local-cli-review.md"

// cliMentionKind is how a command document names the local CLI review
// procedure.
type cliMentionKind int

const (
	// cliReference names the procedure without running it: a section
	// reference, or a mention in a sentence or a table cell.
	cliReference cliMentionKind = iota
	// cliCall runs it in the form the procedure declares ("follow ...").
	cliCall
	// cliUndeclaredCall runs it with another verb, a form the procedure does
	// not declare.
	cliUndeclaredCall
)

// cliRunVerbs are the verbs that run a procedure in a form other than the
// declared one.
var cliRunVerbs = map[string]struct{}{"run": {}, "use": {}, "invoke": {}, "execute": {}, "apply": {}, "call": {}, "perform": {}}

// classifyCLIMentions returns the kind of each mention of the procedure's
// path in text, in order. It compares letters without case and whitespace
// runs, line breaks and blockquote markers included, as one space. A mention
// followed by a section reference (" step <N>", `, "<heading>"`, or
// ` "<heading>"`) is a reference; otherwise the word before it decides: follow
// is a call, a verb of cliRunVerbs an undeclared call, and anything else a
// reference.
func classifyCLIMentions(text string) []cliMentionKind {
	text = strings.ToLower(flat(text))
	var kinds []cliMentionKind
	for rest, before := text, ""; ; {
		at := strings.Index(rest, localCLIReviewName)
		if at < 0 {
			return kinds
		}
		before += rest[:at]
		after := rest[at+len(localCLIReviewName):]
		kinds = append(kinds, classifyCLIMention(before, after))
		before += localCLIReviewName
		rest = after
	}
}

// classifyCLIMention classifies one mention from the text before and after
// the path.
func classifyCLIMention(before, after string) cliMentionKind {
	after = strings.TrimPrefix(after, "`")
	if rest, ok := strings.CutPrefix(after, " step "); ok && rest != "" && unicode.IsDigit(rune(rest[0])) {
		return cliReference
	}
	if strings.HasPrefix(after, `, "`) || strings.HasPrefix(after, ` "`) {
		return cliReference
	}
	before = strings.TrimSuffix(before, ".claude/commands/")
	before = strings.TrimSuffix(before, "`")
	fields := strings.Fields(before)
	if len(fields) == 0 {
		return cliReference
	}
	word := strings.TrimFunc(fields[len(fields)-1], func(r rune) bool { return !unicode.IsLetter(r) })
	if word == "follow" {
		return cliCall
	}
	if _, ok := cliRunVerbs[word]; ok {
		return cliUndeclaredCall
	}
	return cliReference
}

// TestClassifyCLIMentions: each of the three forms is told apart, in either
// spelling of the path and across a line break.
func TestClassifyCLIMentions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		want       []cliMentionKind
	}{
		{"declared_call", "follow `_lib/local-cli-review.md` with BASE", []cliMentionKind{cliCall}},
		{"declared_call_long_path_wrapped", "Follow\n   `.claude/commands/_lib/local-cli-review.md` with", []cliMentionKind{cliCall}},
		{"undeclared_call", "Run `_lib/local-cli-review.md` once", []cliMentionKind{cliUndeclaredCall}},
		{"undeclared_call_use", "use `.claude/commands/_lib/local-cli-review.md`", []cliMentionKind{cliUndeclaredCall}},
		{"undeclared_call_call", "Call `_lib/local-cli-review.md` with BASE", []cliMentionKind{cliUndeclaredCall}},
		{"step_reference_after_follow", "follow `_lib/local-cli-review.md` step 7", []cliMentionKind{cliReference}},
		{"section_reference_after_run", "run `_lib/local-cli-review.md`, \"Triage rules\"", []cliMentionKind{cliReference}},
		{"section_reference_wrapped", "apply `_lib/local-cli-review.md`\n> \"Reading the record lines\"", []cliMentionKind{cliReference}},
		{"mention_in_sentence", "The local CLI review is `.claude/commands/_lib/local-cli-review.md`.", []cliMentionKind{cliReference}},
		{"mention_in_parentheses", "CLI review (`_lib/local-cli-review.md`): none", []cliMentionKind{cliReference}},
		{"two_mentions", "follow `_lib/local-cli-review.md`; see `_lib/local-cli-review.md` step 2", []cliMentionKind{cliCall, cliReference}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := classifyCLIMentions(tc.text); !slices.Equal(got, tc.want) {
				t.Errorf("classifyCLIMentions(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

// cliCaller is a section of a command document that runs the local CLI
// review.
type cliCaller struct {
	name    string
	path    string
	section func(t *testing.T, doc string) string
}

// cliCallers are the callers the procedure lists: runplan.md's step 7.7 and
// B1, and runpr.md's step 1.
var cliCallers = []cliCaller{
	{"runplan.md step 7.7", runplanPath, itemSection("7.7. Local CLI review", "\n7.8. ")},
	{"runplan.md B1", runplanPath, itemSection("B1. **CLI safety net.**", "\nB2. ")},
	{"runpr.md step 1", runprPath, headingSection(runprStep1)},
}

// TestLocalCLIReviewCallers: the command documents run the local CLI review
// only in the declared form and only from the callers the procedure lists.
// Every call in the documents (the procedure itself aside, which quotes the
// form) lies in a section of cliCallers, each of them holds one, no document
// runs it with another verb, the procedure's caller list names the same
// documents as cliCallers, and the Caller column of its RECORD table names
// them as many times as cliCallers does.
func TestLocalCLIReviewCallers(t *testing.T) {
	t.Parallel()
	const root = "../.."
	inSections := map[string]int{}
	for _, c := range cliCallers {
		calls := countCLIMentions(classifyCLIMentions(c.section(t, doctestutil.ReadDoc(t, c.path))), cliCall)
		if calls == 0 {
			t.Errorf("%s does not follow %s", c.name, localCLIReviewName)
		}
		inSections[path.Base(c.path)] += calls
	}
	for _, rel := range doctestutil.CommandDocs(t, root) {
		if strings.HasSuffix(rel, "/"+localCLIReviewName) {
			continue
		}
		kinds := classifyCLIMentions(doctestutil.ReadDoc(t, root+"/"+rel))
		if n := countCLIMentions(kinds, cliUndeclaredCall); n > 0 {
			t.Errorf("%s runs %s %d time(s) in a form other than \"follow\"", rel, localCLIReviewName, n)
		}
		if calls, want := countCLIMentions(kinds, cliCall), inSections[path.Base(rel)]; strings.HasPrefix(rel, ".claude/") && calls != want {
			t.Errorf("%s follows %s %d time(s), %d of them in a caller section", rel, localCLIReviewName, calls, want)
		} else if !strings.HasPrefix(rel, ".claude/") && calls > 0 {
			t.Errorf("%s follows %s outside the command definitions", rel, localCLIReviewName)
		}
	}

	want := map[string]int{}
	for _, c := range cliCallers {
		want[path.Base(c.path)]++
	}
	doc := doctestutil.ReadDoc(t, localCLIReviewPath)
	intro, _, _ := strings.Cut(doc, "\n## ")
	listed := map[string]int{}
	for line := range strings.Lines(intro) {
		if rest, ok := strings.CutPrefix(line, "- "); ok {
			if file, ok := doctestutil.FirstCodeSpan(rest); ok {
				listed[file]++
			}
		}
	}
	if !slices.Equal(slices.Sorted(maps.Keys(listed)), slices.Sorted(maps.Keys(want))) {
		t.Errorf("the caller list names %v, want the documents %v", listed, slices.Sorted(maps.Keys(want)))
	}
	table := doctestutil.FindTable(doc, "Caller")
	if table == nil {
		t.Fatal("local-cli-review.md has no table with a Caller column")
	}
	column := doctestutil.ColumnIndex(table[0], "Caller")
	rows := map[string]int{}
	for _, row := range table[1:] {
		if file, ok := doctestutil.FirstCodeSpan(row[column]); ok {
			rows[file]++
		}
	}
	if !maps.Equal(rows, want) {
		t.Errorf("the RECORD table's Caller column names %v, want %v", rows, want)
	}
}

// countCLIMentions counts the mentions of kind.
func countCLIMentions(kinds []cliMentionKind, kind cliMentionKind) int {
	n := 0
	for _, k := range kinds {
		if k == kind {
			n++
		}
	}
	return n
}
