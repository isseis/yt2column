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
		{"step_reference_after_follow", "follow `_lib/local-cli-review.md` step 7", []cliMentionKind{cliReference}},
		{"section_reference_after_run", "run `_lib/local-cli-review.md`, \"Triage rules\"", []cliMentionKind{cliReference}},
		{"section_reference_wrapped", "apply `_lib/local-cli-review.md`\n> \"Reading the record lines\"", []cliMentionKind{cliReference}},
		{"mention_in_sentence", "The local CLI review is `.claude/commands/_lib/local-cli-review.md`.", []cliMentionKind{cliReference}},
		{"mention_at_start", "`_lib/local-cli-review.md` defines it", []cliMentionKind{cliReference}},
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
// review. label is the section's identifier as the procedure's caller list
// and RECORD table write it after the document's name.
type cliCaller struct {
	label   string
	path    string
	section func(t *testing.T, doc string) string
}

// name is the caller as the messages name it: its document and its section.
func (c cliCaller) name() string { return path.Base(c.path) + " " + c.label }

// cliCallers are the callers the procedure lists: runplan.md's step 7.7 and
// B1, runpr.md's step 1, and pr-review-request.md's review of the fixes.
var cliCallers = []cliCaller{
	{"step 7.7", runplanPath, runplanStep77},
	{"B1", runplanPath, runplanB1},
	{"step 1", runprPath, headingSection(runprStep1)},
	{strings.TrimPrefix(requestLocalCLI, "### "), prReviewRequestPath, headingSection(requestLocalCLI)},
}

// callerPairs returns, for an entry of the procedure that names callers (a
// caller list item or a RECORD table cell), the callers of cliCallers it
// names: those whose document is the entry's first code span and whose label
// follows it as a whole identifier. ok is false when the entry's first code
// span is not a caller's document, or names a caller's document but none of
// its sections, so neither an entry naming another document nor one whose
// section identifier changed is read as naming nothing.
func callerPairs(entry string) (names []string, ok bool) {
	entry = flat(entry)
	file, found := doctestutil.FirstCodeSpan(entry)
	if !found {
		return nil, true
	}
	_, rest, _ := strings.Cut(entry, "`"+file+"`")
	callerDoc := false
	for _, c := range cliCallers {
		if path.Base(c.path) != file {
			continue
		}
		callerDoc = true
		if containsIdentifier(rest, c.label) {
			names = append(names, c.name())
		}
	}
	return names, callerDoc && len(names) > 0
}

// containsIdentifier reports whether label occurs in text with no letter or
// digit right before it, and neither a letter or digit nor a '.' followed by
// a digit right after it, so "step 1" matches neither "step 10" nor
// "step 1.2".
func containsIdentifier(text, label string) bool {
	for from := 0; ; {
		at := strings.Index(text[from:], label)
		if at < 0 {
			return false
		}
		start, end := from+at, from+at+len(label)
		before := start == 0 || !isIdentRune(rune(text[start-1]))
		after := end == len(text) || !isIdentRune(rune(text[end])) &&
			(text[end] != '.' || end+1 == len(text) || !unicode.IsDigit(rune(text[end+1])))
		if before && after {
			return true
		}
		from = start + 1
	}
}

// isIdentRune reports whether r continues a section identifier.
func isIdentRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// TestCallerPairs: an entry names a caller only by its document and its
// section identifier together.
func TestCallerPairs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, entry string
		want        []string
		ok          bool
	}{
		{"two_sections_wrapped", "`runplan.md` step 7.7, and \"Before\n  the PR\", B1 (the net)", []string{"runplan.md step 7.7", "runplan.md B1"}, true},
		{"one_section", "`runpr.md` step 1 (a standalone change)", []string{"runpr.md step 1"}, true},
		{"longer_step_number", "`runpr.md` step 10", nil, false},
		{"sub_step", "`runpr.md` step 1.2", nil, false},
		{"section_renamed", "`runplan.md` step 7.8", nil, false},
		{"other_document", "`fixpr.md` step 1", nil, false},
		{"no_document", "none", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := callerPairs(tc.entry)
			if !slices.Equal(got, tc.want) || ok != tc.ok {
				t.Errorf("callerPairs(%q) = %v, %v, want %v, %v", tc.entry, got, ok, tc.want, tc.ok)
			}
		})
	}
}

// listItems returns the items of the bulleted lists in text, each with its
// indented continuation lines.
func listItems(text string) []string {
	var items []string
	open := false
	for line := range strings.Lines(text) {
		switch {
		case strings.HasPrefix(line, "- "):
			items = append(items, strings.TrimPrefix(line, "- "))
			open = true
		case open && strings.HasPrefix(line, "  "):
			items[len(items)-1] += line
		default:
			open = false
		}
	}
	return items
}

// TestLocalCLIReviewCallers: the command documents run the local CLI review
// only in the declared form and only from the callers the procedure lists, as
// far as the word right before a mention tells: a call whose verb is
// separated from the path (for example by a parenthesis) reads as a
// reference and is left to the review. Every call in the documents (the procedure itself aside, which quotes the
// form) lies in a section of cliCallers, each of them holds one, no mention
// directly follows another run verb, and the procedure's caller list and the
// Caller column of its RECORD table each name every caller of cliCallers,
// by its document and its section, exactly once and no other section of a
// caller's document.
func TestLocalCLIReviewCallers(t *testing.T) {
	t.Parallel()
	const root = "../.."
	inSections := map[string]int{}
	for _, c := range cliCallers {
		calls := countCLIMentions(classifyCLIMentions(c.section(t, doctestutil.ReadDoc(t, c.path))), cliCall)
		if calls == 0 {
			t.Errorf("%s does not follow %s", c.name(), localCLIReviewName)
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
		want[c.name()] = 1
	}
	doc := doctestutil.ReadDoc(t, localCLIReviewPath)
	intro, _, _ := strings.Cut(doc, "\n## ")
	listed := map[string]int{}
	for _, item := range listItems(intro) {
		names, ok := callerPairs(item)
		if !ok {
			t.Errorf("the caller list item %q names no caller section of a caller's document", flat(item))
		}
		for _, n := range names {
			listed[n]++
		}
	}
	if !maps.Equal(listed, want) {
		t.Errorf("the caller list names %v, want %v", listed, want)
	}
	table := doctestutil.FindTable(doc, "Caller")
	if table == nil {
		t.Fatal("local-cli-review.md has no table with a Caller column")
	}
	column := doctestutil.ColumnIndex(table[0], "Caller")
	rows := map[string]int{}
	for _, row := range table[1:] {
		names, ok := callerPairs(row[column])
		if !ok {
			t.Errorf("the RECORD table's Caller cell %q names no caller section of a caller's document", row[column])
		}
		for _, n := range names {
			rows[n]++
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
