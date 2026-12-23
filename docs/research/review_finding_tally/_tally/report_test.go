//go:build test

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

var updateGolden = flag.Bool("update", false, "write the expected output of TestRunEndToEnd")

// bodyMark is in every text of the fixture's material that must not reach an
// output.
const bodyMark = "BODY-MARK"

// newFullFixture has PR 3, whose material uses every kind of source, with a
// requested review that completed and an automatic one, PR 2 of another author,
// PR 1 without records, which adds a plan and has two threads, PR 4 with reviews that did not run
// or not complete and with more kept or fixed findings than its records judged,
// and PR 5, of the group and kind of PR 3, whose requested review found nothing.
func newFullFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	m := f.addPR(3, owner)
	m.Body = bodyMark
	m.Files = []changedFile{{Path: "a.go", ChangeType: "MODIFIED"}}
	comments := func(items ...conversation) []conversation {
		for i := range items {
			items[i].ID, items[i].UpdatedAt, items[i].EditedAt = fmt.Sprintf("C%d", i), items[i].CreatedAt, []time.Time{}
		}
		return items
	}
	m.Comments = comments(conversationOf(owner, at(10, 1), bodyMark), conversationOf(owner, at(10, 4), "@coderabbitai review"),
		conversationOf(sourcery, at(10, 5), sourceryCompletion+"\n"+bodyMark))
	finished := func(title string) checkRun {
		started, done := at(10, 4), at(10, 5)
		return checkRun{
			AppSlug: "coderabbitai", Name: "CodeRabbit", Status: "COMPLETED", Conclusion: "SUCCESS", Title: title,
			StartedAt: &started, CompletedAt: &done,
		}
	}
	finding := func(prefix, severity, handling string) string {
		local := " kind=go severity=" + severity + " local=none"
		if prefix == "Merge check" {
			local = " severity=" + severity
		}
		return prefix + " finding: a.go:1-2 criterion=exclusion-error" + local + " handling=" + handling + ": " + bodyMark
	}
	heavy := strings.Replace(testRun, "claude-opus-5-5", "claude-fable-5-1", 1)
	lines := func(l ...string) string { return "subject " + bodyMark + "\n\n" + strings.Join(l, "\n") + "\n" }
	f.addCommit(m, at(9, 0), lines(
		heavy, finding("Cross-check", "major", "fixed"), finding("Cross-check", "unreadable", "invalid"),
		"Cross-check review: run "+bodyMark,
		"Local CLI reviewed: "+testRange+" (coderabbit)",
		"CodeRabbit local review: rejected a.go:3: "+bodyMark, "CodeRabbit local review: "+bodyMark,
		"High review: done "+testRange+" (critical 0, major 2, minor 1)", "High review: kept a.go:4 (major; rejected by human) "+bodyMark,
		relayLine("necessary 1, optional 1, rejected 1, unverified 1, malformed 1; fixed F1"),
	), map[string]string{"a.go": "1\n"})
	m.Commits[0].CheckRuns = []checkRun{finished("Finished"), finished(bodyMark)}
	f.addCommit(m, at(10, 6), "fix: address PR #3 review comments\n\n"+bodyMark, map[string]string{"a.go": "2\n"})
	f.addCommit(m, at(10, 8), lines(testRun, finding("Cross-check", "minor", "deferred")), nil)
	f.addCommit(m, at(10, 9), lines(testRun, "Cross-check review: merge-gate", finding("Cross-check", "critical", "unclear")), nil)
	f.addCommit(m, at(10, 10), lines(
		"Merge check: run "+testOID+" (model claude-opus-5-5; fixed 0, rejected 1, deferred 0, unclear 0, invalid 0; 1s, tokens 1)",
		finding("Merge check", "minor", "rejected"),
	), nil)
	thread := func(id, path string, resolved bool, authors ...actor) threadItem {
		item := threadItem{ID: id, Path: path, Resolved: resolved, Line: 1}
		for i, a := range authors {
			c := comment(a, at(10, 5+2*i))
			c.ID, c.Body = id, bodyMark
			item.Comments = append(item.Comments, c)
		}
		return item
	}
	m.Threads = []threadItem{
		thread("T1", "a.go", true, coderabbit, owner),
		thread("T2", "", true, coderabbit, owner),
		thread("T3", "b.go", false, owner),
		thread("T4", "a.go", false, coderabbit, actor{Login: "stranger", Kind: "User"}),
		thread("T5", "a.go", false, sourcery),
		thread("T6", "a.go", true, coderabbit, owner),
		thread("T8", "a.go", true, coderabbit, owner),
		thread("T9", "a.go", true, coderabbit, owner),
	}
	m.Threads[6].Line = 9
	// T1 was found earlier, T5 was not, T8 has no candidate, and T9 is unjudged.
	first, second := recordFindingID(3, m.Commits[0].OID, 4), recordFindingID(3, m.Commits[0].OID, 5)
	f.judge(earlierRow("3:tT1", first, VerdictSame), earlierRow("3:tT5", first, VerdictDifferent), earlierRow("3:tT5", second, VerdictDifferent),
		kindRow("3:tT1", JudgedA, SeverityMinor), kindRow("3:tT5", JudgedC, SeverityCritical), kindRow("1:tT10", JudgedB, SeverityMajor), kindRow("1:tT11", JudgedC, SeverityMajor), kindRow(first, JudgedC, SeverityMinor))
	// T6 is fixed too, but of an automatic review before the request.
	early := review(coderabbit, at(10, 3))
	early.ID = "R0"
	m.Threads[5].Comments[0].ReviewID = early.ID
	m.Reviews = []reviewItem{review(coderabbit, at(10, 5)), early}
	f.addPR(2, actor{Login: "stranger", Kind: "User"})
	m = f.addPR(1, owner)
	m.Files = []changedFile{{Path: "docs/tasks/0001_a_task/" + planFile, ChangeType: "ADDED"}}
	m.Threads = []threadItem{thread("T10", m.Files[0].Path, false, owner), thread("T11", m.Files[0].Path, false, coderabbit)}
	m.Reviews = []reviewItem{review(coderabbit, at(10, 5))}
	m = f.addPR(5, owner)
	f.addCommit(m, at(9, 0), lines(heavy), nil)
	m.Commits[0].CheckRuns = []checkRun{finished("Finished")}
	m.Comments = comments(conversationOf(owner, at(10, 4), "@coderabbitai review"))
	m = f.addPR(4, owner)
	m.Comments = comments(conversationOf(owner, at(10, 4), "@sourcery-ai review"))
	m.Threads = []threadItem{thread("T7", "a.go", false, sourcery)}
	// The review of a reply in a thread, which is no completion.
	m.Reviews = []reviewItem{review(sourcery, at(10, 5))}
	m.Reviews[0].BodyEmpty = true
	f.addCommit(m, at(9, 0), lines("Cross-check review: not run "+testRange+" (no-target; model claude-opus-5-5; 12s, tokens 500)",
		"Cross-check review: not run "+testRange+" (timeout)", "Local CLI review: not run "+testRange+" (coderabbit: rate_limit)",
		"High review: done "+testRange+" (critical 0, major 0, minor 0)", "High review: kept a.go:4 (major; decision change declined)",
		relayLine("necessary 1, optional 0, rejected 0, unverified 0, malformed 0; fixed F1,F2"),
		relayLine("necessary 0, optional 1, rejected 0, unverified 0, malformed 0; fixed F1,F2")), nil)
	f.addCommit(m, at(10, 1), lines("Cross-check review: run "+bodyMark), nil)
	f.leak(
		leakOf(StatusLeak, "3", RouteNextTask, SeverityMajor, JudgedB, "#1"),
		leakOf(StatusLeak, "1", RoutePRReview, SeverityMinor, JudgedC, "#5"),
		leakOf(StatusLeak, "999", RouteOther, SeverityNone, JudgedA, "#998"),
		leakOf(StatusNotLeak, "3", RouteHumanReview, SeverityMajor, JudgedC, "#4"),
	)
	f.save()
	return f
}

func TestRunEndToEnd(t *testing.T) {
	f := newFullFixture(t)
	before := repoState(t, f.repo)
	r := f.run(f.repo)
	if r.code != exitOK || r.stdout != "" || r.stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if after := repoState(t, f.repo); after != before {
		t.Errorf("the repository changed from %q to %q", before, after)
	}
	names := map[string][]string{f.out: {perPRFile, summaryFile}, f.work: {candidatesFile, leakFile, toJudgeFile, unreadableFile}}
	for dir, want := range names {
		if got := fileNames(t, dir); !slices.Equal(got, want) {
			t.Errorf("%s holds %q, want %q", dir, got, want)
		}
		for _, name := range want {
			got, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			golden := filepath.Join("testdata", "expected_"+name)
			if *updateGolden {
				if err := os.WriteFile(golden, got, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			expected, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(expected) {
				t.Errorf("%s differs from %s:\n%s", name, golden, got)
			}
			if regexp.MustCompile(`(?m)[ \t\r]+$`).Match(got) || !strings.HasSuffix(string(got), "\n") {
				t.Errorf("%s has a trailing space or no final newline", name)
			}
		}
	}
}

func TestRunDeterministic(t *testing.T) {
	f := newFullFixture(t)
	// Fix PRs whose candidates depend on the flags of diff and blame. The lines
	// 1 and 5 of hunks.txt are of PR 11, its line 3 of PR 12: joined hunks would
	// reach it. Myers removes line 1 of algorithm.txt, which is of PR 13, and
	// patience removes line 3, which is of PR 14. Myers gives line 1 of blame.txt
	// to the push, patience to PR 17.
	hunkLines := func(first, third, fifth string) string {
		return "alpha " + first + "\nbravo two\ncharlie " + third + "\ndelta four\necho " + fifth + "\n"
	}
	f.push(at(2, 0), map[string]string{
		"hunks.txt": hunkLines("one", "three", "five"), "algorithm.txt": "x\nb\ny\na\n", "blame.txt": "a\nc\nc\nc\n",
	})
	hunks := f.land(11, "feat(0001): the ends", map[string]string{"hunks.txt": hunkLines("one again", "three", "five again")})
	f.land(12, "feat(0001): the middle", map[string]string{"hunks.txt": hunkLines("one again", "three again", "five again")})
	f.land(13, "feat(0001): the first", map[string]string{"algorithm.txt": "c\nb\ny\na\n"})
	f.land(14, "feat(0001): the third", map[string]string{"algorithm.txt": "c\nb\nb\na\n"})
	f.land(16, "feat(0001): blame base", map[string]string{"blame.txt": "b\na\nc\nc\n"})
	f.land(17, "feat(0001): blame top", map[string]string{"blame.txt": "c\na\nc\n"})
	f.land(15, "fix(0001): all", map[string]string{
		"hunks.txt": hunkLines("once more", "three again", "once more"), "algorithm.txt": "b\nc\nb\na\n", "blame.txt": "z\na\nc\n",
	})
	f.save()
	ignored := filepath.Join(t.TempDir(), "ignored")
	f.write(ignored, hunks+"\n")
	// A textconv of blame.txt that would reorder the lines blame reads.
	f.write(filepath.Join(f.repo, ".git", "info", "attributes"), "blame.txt diff=reversed\n")
	run := func(dir string) string {
		t.Helper()
		if r := f.run(dir); r.code != exitOK {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		return f.results()
	}
	clean := run(f.repo)
	code := filepath.Join(f.repo, filepath.FromSlash(testCodeDir))
	f.write(filepath.Join(code, "main_test.go"), "package main // changed\n")
	if got := run(f.repo); got != clean {
		t.Errorf("a change of a test file changed the output:\n%s", got)
	}

	written, err := os.ReadFile(filepath.Join(f.work, leakFile))
	if err != nil {
		t.Fatal(err)
	}
	// The settings below have something to change only if the fix PR 15 gives
	// candidates.
	for _, row := range []string{"| 11 | 15 | fix-pr |", "| 13 | 15 | fix-pr |"} {
		if !strings.Contains(string(written), row) {
			t.Fatalf("no %q in:\n%s", row, written)
		}
	}
	leaks, err := os.ReadFile(f.leaks)
	if err != nil {
		t.Fatal(err)
	}

	judged, err := os.ReadFile(f.judgments)
	if err != nil {
		t.Fatal(err)
	}
	// The main checkout has a changed and an untracked file from here on.
	seen := []string{clean}
	for _, edit := range []struct{ path, content string }{
		{filepath.Join(code, "main.go"), "package main // 1\n"},
		{filepath.Join(code, "main.go"), "package main // 2\n"},
		{filepath.Join(code, "extra.go"), "package main\n"},
		{f.judgments, "text\n\n" + string(judged)}, // the same rows, so only the digest tells
		{f.leaks, "text\n\n" + string(leaks)},      // the same rows again
	} {
		f.write(edit.path, edit.content)
		got := run(f.repo)
		if slices.Contains(seen, got) {
			t.Errorf("the output does not show the change of %s", filepath.Base(edit.path))
		}
		seen = append(seen, got)
	}
	if again := run(f.repo); again != seen[len(seen)-1] {
		t.Errorf("a second run differs:\n%s", again)
	}

	if err := os.Remove(filepath.Join(code, "extra.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(code, "main.go")); err != nil {
		t.Fatal(err)
	}
	want := run(f.repo)
	if !strings.Contains(want, "after the commit: sha256") {
		t.Errorf("the output does not show that a code file is missing:\n%s", want)
	}
	for _, setting := range [][2]string{
		{"log.showSignature", "true"},
		{"diff.orderFile", filepath.Join(f.repo, "missing")},
		{"diff.relative", "true"},
		{"diff.interHunkContext", "50"},
		{"diff.noprefix", "true"}, // no patch header is read, so this changes nothing
		{"diff.algorithm", "patience"},
		{"blame.ignoreRevsFile", ignored},
		{"diff.reversed.textconv", "sort -r"},
	} {
		testGit(t, f.repo, "config", setting[0], setting[1])
	}
	local := time.Local
	t.Cleanup(func() { time.Local = local })
	time.Local = time.FixedZone("test", -(3*60+30)*60)
	if got := run(code); got != want {
		t.Errorf("the settings, the directory, or the time zone changed the output:\n%s", got)
	}
}

func TestRunOutputDir(t *testing.T) {
	f := newFullFixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	testGit(t, f.repo, "worktree", "add", "--quiet", "--detach", linked)
	if r := f.run(f.repo); r.code != exitOK {
		t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
	}
	first := f.results()
	leftover := []string{filepath.Join(f.out, tempPrefix+"1"), filepath.Join(f.work, tempPrefix+"2")}
	stops := func(name string, rule error, flag, file string) {
		t.Helper()
		r := f.run(f.repo)
		stop, ok := errors.AsType[*StopError](r.err)
		if r.code != exitStop || !ok || stop.Rule != rule || stop.Flag != flag || stop.File != file {
			t.Errorf("%s: exit %d, %v, want %v of %s %q", name, r.code, r.err, rule, flag, file)
		}
	}

	// A new run would now give another result.
	f.judge()
	for _, path := range leftover {
		f.write(path, "")
	}
	state := f.results()
	names := func() []string { return slices.Concat(fileNames(t, f.out), fileNames(t, f.work)) }
	for flag, dir := range map[string]string{"--out": f.out, "--work": f.work} {
		for _, name := range []string{"notes.md", "candidates"} {
			f.write(filepath.Join(dir, name), "")
			before := names()
			stops(name+" in "+filepath.Base(dir), ErrOutNotEmpty, flag, dir)
			if after := names(); !slices.Equal(after, before) || f.results() != state {
				t.Errorf("a stopped run changed the files from %q to %q", before, after)
			}
			if err := os.Remove(filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A name run writes, but not a file.
	perPR, aside := filepath.Join(f.out, perPRFile), filepath.Join(t.TempDir(), "aside")
	if err := errors.Join(os.Rename(perPR, aside), os.Mkdir(perPR, 0o700)); err != nil {
		t.Fatal(err)
	}
	stops("a directory named "+perPRFile, ErrOutNotEmpty, "--out", f.out)
	if err := errors.Join(os.Remove(perPR), os.Rename(aside, perPR)); err != nil {
		t.Fatal(err)
	}
	work := f.work
	for _, inside := range []string{f.repo, linked} {
		f.work = filepath.Join(inside, "work")
		r := f.run(f.repo)
		if stop, ok := errors.AsType[*StopError](r.err); !ok || stop.Rule != ErrOutInWorktree || stop.Flag != "--work" {
			t.Errorf("work in %s: %v", inside, r.err)
		}
		if _, err := os.Lstat(f.work); !os.IsNotExist(err) {
			t.Errorf("%s was created", f.work)
		}
		if !slices.Contains(fileNames(t, f.out), tempPrefix+"1") {
			t.Errorf("a stopped run removed a file of %s", f.out)
		}
	}
	f.work = work

	failAt := func(step writeStep, file string) {
		f.beforeWrite = func(s writeStep, name string) error {
			if s == step && name == file {
				return errors.New("failed")
			}
			return nil
		}
	}
	failAt(stepTemp, unreadableFile) // the last one written
	stops("writing a temporary file", ErrOutWrite, "--work", filepath.Join(f.work, unreadableFile))
	if want := []string{perPRFile, summaryFile, candidatesFile, leakFile, toJudgeFile, unreadableFile}; !slices.Equal(names(), want) || f.results() != first {
		t.Errorf("a run that failed before the renames left %q:\n%s", names(), f.results())
	}
	failAt(stepRename, summaryFile) // the first one renamed
	r := f.run(f.repo)
	if stop, ok := errors.AsType[*StopError](r.err); !ok || stop.Rule != ErrOutWrite || stop.Cause != "" || stop.Flag != "--out" || stop.File != filepath.Join(f.out, summaryFile) || f.results() != first {
		t.Errorf("a failed first rename: %v:\n%s", r.err, f.results())
	}
	failAt(stepRename, unreadableFile)
	r = f.run(f.repo)
	stop, ok := errors.AsType[*StopError](r.err)
	if !ok || stop.Rule != ErrOutWrite || stop.Cause == "" || stop.Flag != "--work" || len(names()) != 6 {
		t.Errorf("a failed rename: %v, files %q", r.err, names())
	}
	f.beforeWrite = nil
	// The failed run already replaced two files, so only a new input shows that
	// the next run writes all of them.
	f.write(f.judgments, "text\n\n"+table(judgmentColumns, nil))
	var digest string
	if _, err := readInput("--judgments", f.judgments, &digest); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.results(), digest) {
		t.Fatal("a failed run already wrote the digest of the new judgments")
	}
	if r := f.run(f.repo); r.code != exitOK || len(names()) != 6 {
		t.Errorf("a run after a failed one: exit %d, stderr %q, files %q", r.code, r.stderr, names())
	}
	for _, path := range []string{filepath.Join(f.out, summaryFile), filepath.Join(f.out, perPRFile), filepath.Join(f.work, candidatesFile), filepath.Join(f.work, leakFile), filepath.Join(f.work, toJudgeFile), filepath.Join(f.work, unreadableFile)} {
		if data, err := os.ReadFile(path); err != nil || !strings.Contains(string(data), digest) {
			t.Errorf("a run after a failed one did not rewrite %s: %v", path, err)
		}
	}

	out, both := f.out, t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(both, link); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(both, "in")
	for _, dirs := range [][2]string{{both, link}, {both, in}, {in, both}, {in, in}, {in, filepath.Join(in, "in")}} {
		f.out, f.work = dirs[0], dirs[1]
		stops("out "+f.out+" and work "+f.work, ErrOutWrite, "", f.work)
		if left, err := os.ReadDir(both); err != nil || len(left) != 0 {
			t.Errorf("out %s and work %s: a stopped run left %v, %v", f.out, f.work, left, err)
		}
	}
	// The second directory cannot be created: its parent does not exist.
	f.out, f.work = in, filepath.Join(both, "missing", "work")
	stops("a work directory without a parent", ErrOutWrite, "--work", f.work)
	if left, err := os.ReadDir(both); err != nil || len(left) != 0 {
		t.Errorf("a run stopped by its second directory left %v, %v", left, err)
	}
	f.out, f.work = out, work

	for flag, path := range map[string]*string{"--judgments": &f.judgments, "--leaks": &f.leaks} {
		given := *path
		*path = filepath.Join(both, "missing.md")
		stops("no file for "+flag, ErrInputRead, flag, *path)
		*path = given
	}

	// The results are committed, so their directory is in a work tree.
	t.Chdir(f.repo)
	f.out = "results"
	if r := f.run(f.repo); r.code != exitOK {
		t.Errorf("results in the work tree: exit %d, stderr %q", r.code, r.stderr)
	}
}

func TestNoBodyInOutput(t *testing.T) {
	f := newFullFixture(t)
	if r := f.run(f.repo); r.code != exitOK || strings.Contains(r.stdout+r.stderr, bodyMark) {
		t.Fatalf("exit %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
	}
	if got := f.results(); got == "" || strings.Contains(got, bodyMark) {
		t.Errorf("no output, or a text of the material in it:\n%s", got)
	}
	// This rule stops the run after it has read all the texts.
	f.write(filepath.Join(f.out, "notes.md"), "")
	if r := f.run(f.repo); !errors.Is(r.err, ErrOutNotEmpty) || strings.Contains(r.stdout+r.stderr, bodyMark) {
		t.Errorf("%v, stdout %q, stderr %q", r.err, r.stdout, r.stderr)
	}
}

func TestCellEscape(t *testing.T) {
	cells := map[string]string{"a|b": `a\|b`, "a\nb\x1b\u0085": `a\x0ab\x1b\x85`, "docs/\u6f22.md": "docs/\u6f22.md"}
	for value, want := range cells {
		want = "| h |\n|---|\n| " + want + " |\n"
		if got := table([]string{"h"}, [][]string{{value}}); got != want {
			t.Errorf("%q: got %q, want %q", value, got, want)
		}
	}
}
