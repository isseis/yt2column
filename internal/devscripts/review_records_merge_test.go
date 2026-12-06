//go:build test

package devscripts

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/fastimporttest"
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
				"\u00e9ADR-0042\u3002",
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
		// A task document below a subdirectory of its task directory is
		// named by its bare file name in a file of the same task directory.
		{name: "a nested task document by its bare name", setup: func(f *rrFixture) []string {
			f.write("docs/tasks/0007_alpha/02_architecture.md", "see design.md\n")
			f.write("docs/tasks/0008_other/02_architecture.md", "see design.md\n")
			f.commit("pr files")
			return refArgs(f, f.mainMergeFiles("main docs", map[string]string{"docs/tasks/0007_alpha/notes/design.md": "d\n"}))
		}, want: func(*rrFixture) []string {
			return refOutput([]string{"docs/tasks/0007_alpha/notes/design.md"}, []string{"docs/tasks/0007_alpha/02_architecture.md:1"})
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
		// A merge commit of confirmable shape that HEAD does not reach: only
		// the branch check refuses it.
		{name: "MERGE not on the branch", setup: func(f *rrFixture) []string {
			f.work("c1")
			merge := f.mainMerge("m2")
			f.git("reset", "-q", "--hard", "HEAD^1")
			return []string{merge, f.head()}
		}},
		// A criss-cross: the parents of MERGE have two merge-bases.
		{name: "MERGE whose parents have two merge-bases", setup: func(f *rrFixture) []string {
			b1 := f.work("b1")
			f.git("switch", "-q", "-c", "main-side", "refs/remotes/origin/main")
			f.write("m.txt", "m\n")
			f.commit("m1")
			m1 := f.head()
			f.git("merge", "-q", "--no-ff", "--no-edit", b1)
			y := f.head()
			f.git("update-ref", "refs/remotes/origin/main", y)
			f.git("switch", "-q", "-")
			f.git("merge", "-q", "--no-ff", "--no-edit", m1)
			f.git("merge", "-q", "--no-ff", "--no-edit", y)
			return refArgs(f, f.head())
		}},
		{
			name:  "a PR-changed path with a control character fails",
			setup: refOneDoc("a\x01.txt", "ADR-0042\n"),
		},
		{name: "a changed document path with a control character fails", setup: func(f *rrFixture) []string {
			f.write("notes.txt", "ADR-0042\n")
			f.commit("pr file")
			return refArgs(f, f.mainMergeFiles("main docs", map[string]string{"docs/dev/adr/0043-\x01.md": "adr\n"}))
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

// gateArgs returns the merge-gate arguments for LAST_REVIEWED none, HEAD,
// no PLAN, and SIDE heavy.
func gateArgs(f *rrFixture) []string {
	return []string{"none", f.head(), "", "heavy"}
}

// gateOut is a merge-gate REVIEW or WHOLE output: header, then lines.
func gateOut(header string, lines ...string) []string {
	return append([]string{header}, lines...)
}

// gateReview is the REVIEW header for start, the count of lines, and form.
func gateReview(start string, n int, form string) string {
	return "REVIEW " + start + " " + strconv.Itoa(n) + " " + form
}

// mergeBase is the merge-base of origin/main and HEAD.
func (f *rrFixture) mergeBase() string {
	f.t.Helper()
	return strings.TrimSpace(f.gitRaw("merge-base", "refs/remotes/origin/main", "HEAD"))
}

// works commits n source changes in a single fast-import stream.
func (f *rrFixture) works(n int) {
	f.t.Helper()
	if n <= 0 {
		return
	}
	if !f.onFeature || f.pendingWrites || !f.srcKnown {
		for i := range n {
			f.work("c" + strconv.Itoa(i))
		}
		return
	}
	head := f.head()
	commits := make([]fastimporttest.Commit, 0, n)
	content := f.srcContent
	for i := range n {
		subj := "c" + strconv.Itoa(i)
		content += subj + "\n"
		parent := fastimporttest.Parent{Mark: i}
		if i == 0 {
			parent = fastimporttest.Parent{OID: head}
		}
		commits = append(commits, fastimporttest.Commit{
			Ref:     "refs/heads/feature",
			Mark:    i + 1,
			Parents: []fastimporttest.Parent{parent},
			Message: fastMessage(subj),
			Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(content)}},
		})
	}
	f.fastImport(commits, nil, true)
	f.srcContent = content
}

// commitLines are the commit lines of ids.
func commitLines(ids []string) []string {
	lines := make([]string, 0, len(ids))
	for _, id := range ids {
		lines = append(lines, "commit "+id)
	}
	return lines
}

// amendMerge rewrites the merge commit at HEAD with a change of its own,
// so git's merge of its parents is no longer its tree.
func (f *rrFixture) amendMerge() {
	f.t.Helper()
	f.write(rrSource, "edited in the merge\n")
	f.git("add", "-A")
	f.git("commit", "-q", "--amend", "--no-edit")
}

// referencingFile commits a PR file of n lines, each naming ADR-0042.
func (f *rrFixture) referencingFile(n int) {
	f.t.Helper()
	f.write("refs.txt", strings.Repeat("ADR-0042\n", n))
	f.commit("references")
}

// adrMerge merges a commit of main adding the ADR the reference cases name.
func (f *rrFixture) adrMerge() {
	f.t.Helper()
	f.mainMergeFiles("m2", map[string]string{refADR: "adr\n"})
}

// renameDeleteMerge deletes src.txt on the branch (seen by a record), renames
// it on main, and merges main keeping main's renamed file: a hand resolution
// of a rename/delete conflict, whose tree is main's.
func (f *rrFixture) renameDeleteMerge() {
	f.t.Helper()
	f.git("rm", "-q", rrSource)
	f.commit("delete the source")
	f.record("record", f.seen(f.mb, f.head(), "coderabbit"))
	head := f.head()
	f.git("switch", "-q", "-c", "main-side", "refs/remotes/origin/main")
	f.git("mv", rrSource, "moved.txt")
	f.commit("rename the source")
	tip := f.head()
	f.git("update-ref", "refs/remotes/origin/main", tip)
	f.git("switch", "-q", "-")
	merge := strings.TrimSpace(f.git("commit-tree", tip+"^{tree}", "-p", head, "-p", tip, "-m", "merge main"))
	f.git("reset", "-q", "--hard", merge)
}

// craftedCommit commits HEAD's tree as a commit object whose second parent
// header follows the committer line: git reads one parent, the tool's
// header count two.
func (f *rrFixture) craftedCommit() string {
	f.t.Helper()
	head := f.head()
	body := "tree " + f.rev(head+"^{tree}") + "\nparent " + head +
		"\nauthor A <a@example.com> 0 +0000\ncommitter A <a@example.com> 0 +0000\nparent " + head + "\n\ncrafted\n"
	path := filepath.Join(f.t.TempDir(), "crafted")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		f.t.Fatal(err)
	}
	id := strings.TrimSpace(f.git("hash-object", "-t", "commit", "-w", "--literally", path))
	f.git("reset", "-q", "--hard", id)
	return id
}

// placesCase is a branch whose asked merge commit has n reference places
// and no resolution of its own: the file commit, then the merge.
func placesCase(n int) func(f *rrFixture) []string {
	return func(f *rrFixture) []string {
		f.referencingFile(n)
		f.adrMerge()
		return gateArgs(f)
	}
}

// mergeGateCases are the merge-gate mode's cases.
func mergeGateCases() []rrCase {
	return []rrCase{
		{name: "every commit seen", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			return gateArgs(f)
		}, want: func(*rrFixture) []string { return []string{"SKIP none"} }},
		{name: "only a merge commit not asked about after the record", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.mainMerge("m2")
			return gateArgs(f)
		}, want: func(*rrFixture) []string { return []string{"SKIP none"} }},
		{name: "LAST_REVIEWED equal to HEAD", setup: func(f *rrFixture) []string {
			f.work("c1")
			return []string{f.head(), f.head(), "", "heavy"}
		}, want: func(*rrFixture) []string { return []string{"SKIP none"} }},
		{name: "only the gate's own fixes unseen", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("gate fix")
			f.record("record", f.crossCheckRun(f.mb, c1, rrHeavyModel), f.forms.mergeGate, f.mergeGateFixes(c1, fix))
			return gateArgs(f)
		}, want: func(*rrFixture) []string { return []string{"SKIP own-fixes"} }},
		{name: "gate fixes without the mark are not own fixes", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.work("gate fix")
			f.record("record", f.crossCheckRun(f.mb, c1, rrHeavyModel), f.mergeGateFixes(c1, f.rev("HEAD")))
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.rev("HEAD~2"), 2, "range"), commitLines([]string{f.rev("HEAD~1"), f.head()})...)
		}},
		{name: "gate fixes starting elsewhere than the record's END are not own fixes", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			c2 := f.work("c2")
			fix := f.work("gate fix")
			f.record("record", f.crossCheckRun(f.mb, c2, rrHeavyModel), f.forms.mergeGate, f.mergeGateFixes(c1, fix))
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.rev("HEAD~2"), 2, "range"), commitLines([]string{f.rev("HEAD~1"), f.head()})...)
		}},
		{name: "a previous merge gate's not-run record is not seen", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRun(f.mb, c1, "timeout", true), f.forms.mergeGate)
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.mb, 2, "range"), commitLines([]string{f.rev("HEAD~1"), f.head()})...)
		}},
		// SIDE chooses which cross-check records count, as for coverage: a
		// run record of a light model counts at light only.
		{name: "a light model's record at light", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, rrLightModel))
			return []string{"none", f.head(), "", "light"}
		}, want: func(*rrFixture) []string { return []string{"SKIP none"} }},
		{name: "a light model's record at heavy", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, rrLightModel))
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.mb, 2, "range"), commitLines([]string{f.rev("HEAD~1"), f.head()})...)
		}},
		{name: "range after a record", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.work("c2")
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.rev("HEAD~1"), 1, "range"), commitLines([]string{f.head()})...)
		}},
		// The oldest unseen commit's parent is the merge, so START is the
		// merge and no merge commit lies after it.
		{name: "range from a merge not asked about", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.mainMerge("m2")
			f.work("c2")
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.rev("HEAD~1"), 1, "range"), commitLines([]string{f.head()})...)
		}},
		// A merge not asked about after the oldest unseen commit: START is the
		// merge-base, and the commit lines start after the record's range.
		{name: "commits form across a merge not asked about", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.work("c2")
			f.mainMerge("m2")
			f.work("c3")
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.mergeBase(), 3, "commits"),
				commitLines([]string{f.rev("HEAD~3"), f.rev("HEAD~2"), f.head()})...)
		}},
		{name: "commits form with a resolution line", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.mainMerge("m2")
			f.amendMerge()
			f.work("c2")
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.mergeBase(), 3, "commits"),
				"commit "+f.rev("HEAD~2"), "resolution "+f.rev("HEAD~1"), "commit "+f.head())
		}},
		{name: "a merge both resolved and referenced has two lines", setup: func(f *rrFixture) []string {
			f.referencingFile(1)
			f.adrMerge()
			f.amendMerge()
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.mergeBase(), 3, "commits"),
				"commit "+f.rev("HEAD~1"), "resolution "+f.head(), "reference "+f.head())
		}},
		{name: "LAST_REVIEWED does not bound the commits form", setup: func(f *rrFixture) []string {
			f.works(2)
			last := f.head()
			f.work("c2")
			f.mainMerge("m2")
			f.work("c3")
			return []string{last, f.head(), "", "heavy"}
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.mergeBase(), 4, "commits"),
				commitLines([]string{f.rev("HEAD~1^1~2"), f.rev("HEAD~1^1~1"), f.rev("HEAD~1^1"), f.head()})...)
		}},
		{name: "an unseen unconfirmable merge", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.unconfirmableMerge("octopus")
			return gateArgs(f)
		}, want: func(f *rrFixture) []string { return []string{"WHOLE " + f.mergeBase() + " 0"} }},
		{name: "an unseen merge whose merge-reference fails", setup: func(f *rrFixture) []string {
			f.write("big.txt", refSized(refLimitBytes+1, -1))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.adrMerge()
			return gateArgs(f)
		}, want: func(f *rrFixture) []string { return []string{"WHOLE " + f.mergeBase() + " 0"} }},
		// A run record the merge gate's mark holds counts for own fixes only
		// when coverage would count it at SIDE: a light model at heavy does
		// not, nor does a range that fails the checks.
		{name: "gate fixes beside a run record of a light model at heavy", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("seen", f.seen(f.mb, c1, "coderabbit"))
			fix := f.work("gate fix")
			f.record("record", f.forms.mergeGate, f.crossCheckRun(c1, c1, rrLightModel), f.mergeGateFixes(c1, fix))
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.rev("HEAD~2"), 2, "range"), commitLines([]string{f.rev("HEAD~1"), f.head()})...)
		}},
		{name: "gate fixes beside a run record whose range fails the checks", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("seen", f.seen(f.mb, c1, "coderabbit"))
			fix := f.work("gate fix")
			f.record("record", f.forms.mergeGate, f.crossCheckRun(strings.Repeat("0", 40), c1, rrHeavyModel), f.mergeGateFixes(c1, fix))
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.rev("HEAD~2"), 2, "range"), commitLines([]string{f.rev("HEAD~1"), f.head()})...)
		}},
		// A commit git reads with one parent but whose headers name two is
		// not a single-parent commit to the tool: the range form must not
		// drop it.
		{name: "an unseen commit with a parent header after the committer", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.craftedCommit()
			return gateArgs(f)
		}, want: func(f *rrFixture) []string { return []string{"WHOLE " + f.mergeBase() + " 0"} }},
		// A merge whose resolution is known keeps its resolution line when
		// merge-reference fails and makes it unconfirmable.
		{name: "WHOLE keeps the resolution of a merge whose merge-reference fails", setup: func(f *rrFixture) []string {
			f.write("big.txt", refSized(refLimitBytes+1, -1))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.adrMerge()
			f.amendMerge()
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut("WHOLE "+f.mergeBase()+" 1", "resolution "+f.head())
		}},
		// A local merge.renames=false must not turn a hand resolution of a
		// rename/delete conflict into git's own merge.
		{name: "a rename/delete resolution under a local merge.renames=false", setup: func(f *rrFixture) []string {
			f.renameDeleteMerge()
			f.git("config", "merge.renames", "false")
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.mergeBase(), 2, "commits"), "commit "+f.rev("HEAD^1"), "resolution "+f.head())
		}},
		// WHOLE still names the asked merge commits of the branch.
		{name: "WHOLE with an asked merge before an unconfirmable one", setup: func(f *rrFixture) []string {
			f.referencingFile(1)
			f.adrMerge()
			f.unconfirmableMerge("octopus")
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut("WHOLE "+f.mergeBase()+" 1", "reference "+f.rev("HEAD^1"))
		}},
		// The gate's earlier fixes after the oldest unseen commit are commit
		// lines, so they never enter a record range unseen.
		{name: "the gate's own fixes beside another unseen commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("gate fix")
			f.record("record", f.crossCheckRun(f.mb, c1, rrHeavyModel), f.forms.mergeGate, f.mergeGateFixes(c1, fix))
			f.work("c2")
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.rev("HEAD~3"), 3, "range"),
				commitLines([]string{f.rev("HEAD~2"), f.rev("HEAD~1"), f.head()})...)
		}},
		{name: "a seen unconfirmable merge after START", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.side("side", f.mb)
			merge := f.merge("side")
			f.record("record", f.seen(c1, merge, "coderabbit"))
			return gateArgs(f)
		}, want: func(f *rrFixture) []string { return []string{"WHOLE " + f.mergeBase() + " 0"} }},
		{name: "50 commit lines", setup: func(f *rrFixture) []string {
			f.works(50)
			return gateArgs(f)
		}, want: func(f *rrFixture) []string {
			ids := strings.Fields(f.git("rev-list", "--reverse", "HEAD", "^refs/remotes/origin/main"))
			return gateOut(gateReview(f.mb, 50, "range"), commitLines(ids)...)
		}},
		{name: "51 commit lines", setup: func(f *rrFixture) []string {
			f.works(51)
			return gateArgs(f)
		}, want: func(f *rrFixture) []string { return []string{"WHOLE " + f.mb + " 0"} }},
		{name: "200 reference places", setup: placesCase(200), want: func(f *rrFixture) []string {
			return gateOut(gateReview(f.mergeBase(), 2, "commits"), "commit "+f.rev("HEAD~1"), "reference "+f.head())
		}},
		{name: "201 reference places", setup: placesCase(201), want: func(f *rrFixture) []string {
			return []string{"WHOLE " + f.mergeBase() + " 1", "reference " + f.head()}
		}},
		{name: "three arguments", setup: func(f *rrFixture) []string { return []string{"none", f.head(), ""} }},
		{name: "SIDE of another value", setup: func(f *rrFixture) []string { return []string{"none", f.head(), "", "medium"} }},
		{name: "LAST_REVIEWED not an ancestor of HEAD", setup: func(f *rrFixture) []string {
			f.work("c1")
			other := f.side("other", f.mb)
			return []string{other, f.head(), "", "heavy"}
		}},
		{name: "PLAN of another form", setup: func(f *rrFixture) []string { return []string{"none", f.head(), "plan.md", "heavy"} }},
	}
}

// TestReviewRecordsMergeGate runs decide's review-records merge-gate mode
// on fixture repositories.
func TestReviewRecordsMergeGate(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)
	forms := readCrossCheckForms(t)
	runRRCases(t, "merge-gate", "FAIL\n", form, forms, mergeGateCases())
}
