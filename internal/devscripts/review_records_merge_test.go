//go:build test

package devscripts

import (
	"strconv"
	"strings"
	"testing"
)

// The documents main's side changes in the merge-reference cases, one under
// each directory whose documents are matched, and their reference words.
const (
	refTaskDoc    = "docs/tasks/0007_alpha/01_requirements.md"
	refADR        = "docs/dev/adr/0042-beta.md"
	refCommand    = ".claude/commands/_lib/gamma.md"
	refOtherDoc   = "docs/other.md"
	refLimitBytes = 4 << 20
	refProbeBytes = 8000
)

// refMainDocs are main's side of the merge in the word cases: the three
// documents and a file outside their directories.
var refMainDocs = map[string]string{
	refTaskDoc:  "requirements\n",
	refADR:      "adr\n",
	refCommand:  "command\n",
	refOtherDoc: "other\n",
}

// refArgs returns the arguments MERGE and HEAD.
func refArgs(f *rrFixture, merge string) []string {
	return []string{merge, f.head()}
}

// refOutput is the merge-reference output for changed and places.
func refOutput(changed, places []string) []string {
	out := append([]string{"CHANGED " + strconv.Itoa(len(changed))}, changed...)
	out = append(out, "PLACES "+strconv.Itoa(len(places)))
	return append(out, places...)
}

// refSized returns a file of exactly size bytes: a first line naming the
// ADR document, then filler bytes, with a NUL at offset nul when nul is not
// negative.
func refSized(size, nul int) string {
	const line = "ADR-0042\n"
	b := []byte(line + strings.Repeat("x", size-len(line)))
	if nul >= 0 {
		b[nul] = 0
	}
	return string(b)
}

// refOneDoc commits a PR file at path holding content, merges main's change
// of the ADR document, and returns the arguments.
func refOneDoc(path, content string) func(f *rrFixture) []string {
	return func(f *rrFixture) []string {
		f.write(path, content)
		f.commit("pr file")
		merge := f.mainMergeFiles("main docs", map[string]string{refADR: "adr\n"})
		return refArgs(f, merge)
	}
}

// refADROnly is the output naming the ADR document changed with places.
func refADROnly(places ...string) func(*rrFixture) []string {
	return func(*rrFixture) []string { return refOutput([]string{refADR}, places) }
}

// mergeReferenceCases are the merge-reference mode's cases.
func mergeReferenceCases() []rrCase {
	return []rrCase{
		{name: "reference words and delimiters", setup: func(f *rrFixture) []string {
			f.write("notes.txt", strings.Join([]string{
				"(" + refTaskDoc + ")",
				"task 0007_alpha here",
				"see ADR-0042 for it",
				"0042-beta.md",
				"_lib/gamma.md",
				"01_requirements.md alone",
				"numbers 0042 and 0007",
				"xADR-0042",
				"ADR-00421",
				"ADR-0042-beta",
				"日本語ADR-0042。",
				"foo_lib/gamma.md",
				"ADR-0042.",
				"",
			}, "\n"))
			f.write("docs/tasks/0007_alpha/02_architecture.md", "see 01_requirements.md\n")
			f.write("docs/tasks/0008_other/02_architecture.md", "see 01_requirements.md\n")
			f.commit("pr files")
			merge := f.mainMergeFiles("main docs", refMainDocs)
			f.write("after.txt", "line\n.claude/commands/_lib/gamma.md\n")
			f.commit("pr file after the merge")
			return refArgs(f, merge)
		}, want: func(*rrFixture) []string {
			return refOutput(
				[]string{refCommand, refADR, refTaskDoc},
				[]string{
					"after.txt:2", "docs/tasks/0007_alpha/02_architecture.md:1",
					"notes.txt:1", "notes.txt:2", "notes.txt:3", "notes.txt:4", "notes.txt:5", "notes.txt:11",
				})
		}},
		{name: "no document changed on main", setup: func(f *rrFixture) []string {
			f.write("notes.txt", refOtherDoc+"\n")
			f.commit("pr file")
			return refArgs(f, f.mainMerge("plain"))
		}, want: func(*rrFixture) []string { return refOutput(nil, nil) }},
		{
			name:  "a file whose NUL is the 8000th byte is skipped whatever its size",
			setup: refOneDoc("big.bin", refSized(refLimitBytes+1, refProbeBytes-1)),
			want:  refADROnly(),
		},
		{
			name:  "a file whose NUL is the 8001st byte is read and over the limit",
			setup: refOneDoc("big.bin", refSized(refLimitBytes+1, refProbeBytes)),
		},
		{
			name:  "a text file of exactly 4 MiB is read",
			setup: refOneDoc("big.txt", refSized(refLimitBytes, -1)),
			want:  refADROnly("big.txt:1"),
		},
		{
			name:  "a text file one byte over 4 MiB fails",
			setup: refOneDoc("big.txt", refSized(refLimitBytes+1, -1)),
		},
		{name: "merge.default set is refused", setup: func(f *rrFixture) []string {
			args := refOneDoc("notes.txt", "ADR-0042\n")(f)
			f.git("config", "merge.default", "union")
			return args
		}},
		{name: "MERGE not on the branch", setup: func(f *rrFixture) []string {
			f.work("c1")
			return []string{f.mb, f.head()}
		}},
		{name: "MERGE with one parent", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			return []string{c1, f.head()}
		}},
		{name: "MERGE unconfirmable", setup: func(f *rrFixture) []string {
			f.work("c1")
			return refArgs(f, f.unconfirmableMerge("octopus"))
		}},
		{name: "no arguments", setup: func(*rrFixture) []string { return nil }},
		{name: "one argument", setup: func(f *rrFixture) []string { return []string{f.head()} }},
		{name: "MERGE of another form", setup: func(f *rrFixture) []string { return []string{"HEAD", f.head()} }},
		{name: "HEAD of another form", setup: func(f *rrFixture) []string {
			f.work("c1")
			return []string{f.mainMerge("plain"), "HEAD"}
		}},
	}
}

// TestReviewRecordsMergeReference runs decide's review-records
// merge-reference mode on fixture repositories.
func TestReviewRecordsMergeReference(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)
	forms := readCrossCheckForms(t)
	runRRCases(t, "merge-reference", "FAIL\n", form, forms, mergeReferenceCases())
}
