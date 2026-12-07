//go:build test

package decide

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/relayinputs"
)

const relayValidContext = minimalValidContext + "\n" +
	"### Model families\n\n" +
	"| Model pattern | Family | Series |\n" +
	"|---|---|---|\n" +
	"| `claude-opus-*` | `Anthropic` | `Opus` |\n" +
	"| `claude-sonnet-*` | `Anthropic` | `Sonnet` |\n" +
	"| `claude-fable-*` | `Anthropic` | `Fable` |\n" +
	"| `gemini-4-neon-*` | `Gemini` | `Neon` |\n"

func mustRelaySeries(t *testing.T, s string) relayinputs.Series {
	t.Helper()
	got, err := relayinputs.ParseSeries(s)
	if err != nil {
		t.Fatalf("ParseSeries(%q): %v", s, err)
	}
	return got
}

func runRelayInputsParsed(t *testing.T, f *repoFixture, originMain, head string) relayinputs.Inputs {
	t.Helper()
	inv, stdout, stderr := f.inv(originMain, "relay-inputs", head)
	code, err := runWithErr(context.Background(), inv)
	if code != exitOK || err != nil || stderr.Len() != 0 {
		t.Fatalf("relay-inputs = code %d, err %v, stdout %q, stderr %q", code, err, stdout.String(), stderr.String())
	}
	got, parseErr := relayinputs.ParseInputs(stdout.Bytes())
	if parseErr != nil {
		t.Fatalf("ParseInputs() error = %v\nraw:\n%s", parseErr, stdout.String())
	}
	return got
}

func TestRelayInputsRecordsAndContentless(t *testing.T) {
	t.Parallel()

	const planPath = "docs/tasks/0001_sample/03_implementation_plan.md"

	f := newRepoFixture(t)
	f.write(contextDocRepoPath, []byte(relayValidContext))
	f.write(planPath, readTestdata(t, "markers_high.md"))
	f.write("README.en.md", []byte("en\n"))
	f.write("internal/foo/a.go", []byte("package foo\n"))
	f.write("internal/foo/b.go", []byte("package foo\n"))
	f.write("internal/foo/notes.txt", []byte("notes\n"))
	base := f.commit("base")

	f.git("switch", "-q", "-c", "feature")

	// Commit 1 & 2: covered by multi-ID Implementation model record (one known, one unknown).
	f.write("internal/foo/a.go", []byte("package foo\n// v1\n"))
	c1 := f.commit("feat: step 1")
	f.write("internal/foo/a.go", []byte("package foo\n// v2\n"))
	c2 := f.commit("feat: step 2")
	_ = f.commit(fmt.Sprintf(
		"chore: record impl and cross-check\n\n"+
			"Implementation model: %s..%s claude-opus-4-7, custom-unknown-1\n"+
			"Cross-check review: run %s..%s (model claude-fable-1; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 10s, tokens 100)\n"+
			"Cross-check scope: in internal/foo/a.go:1-2 (trust-boundary)\n",
		base[:12], c2[:12], base[:12], c2[:12],
	))

	// Contentless commits after the run record: empty, README.en.md only, plan checkbox only.
	_ = f.commit("chore: empty checkpoint")
	f.write("README.en.md", []byte("en updated\n"))
	_ = f.commit("docs: sync README.en.md")
	f.write(planPath, readTestdata(t, "markers_high_created.md"))
	_ = f.commit("docs: mark PR created")

	// Contentful commits after the run record: non-checkbox plan edit and code fix.
	planExtra := append(readTestdata(t, "markers_high_created.md"), []byte("\nextra note\n")...)
	f.write(planPath, planExtra)
	cPlanContent := f.commit("docs: edit plan prose")
	f.write("internal/foo/a.go", []byte("package foo\n// v3\n"))
	cAfter := f.commit("fix: after run")

	// Not-run cross-check record covering c1..cPlanContent with a scope-in line
	// that MUST NOT be emitted.
	head := f.commit(fmt.Sprintf(
		"chore: cross-check not run\n\n"+
			"Cross-check review: not run %s..%s (timeout; 1800s, tokens unknown)\n"+
			"Cross-check scope: in internal/foo/a.go:3 (trust-boundary)\n",
		c1[:12], cPlanContent[:12],
	))

	got := runRelayInputsParsed(t, f, base, head)

	if got.Range != (relayinputs.CommitRange{Base: base, Head: head}) {
		t.Errorf("Range = %+v, want %s..%s", got.Range, base, head)
	}
	wantKinds := []relayinputs.PRKind{relayinputs.PRKindCode, relayinputs.PRKindDocs}
	if !slices.Equal(got.Kinds, wantKinds) {
		t.Errorf("Kinds = %v, want %v", got.Kinds, wantKinds)
	}
	wantAuthors := []relayinputs.ModelRecord{
		{
			Model:  "claude-opus-4-7",
			Known:  true,
			Family: relayinputs.FamilyAnthropic,
			Series: mustRelaySeries(t, "Opus"),
			Range:  relayinputs.ShortRange{Start: base[:12], End: c2[:12]},
		},
		{
			Model: "custom-unknown-1",
			Known: false,
			Range: relayinputs.ShortRange{Start: base[:12], End: c2[:12]},
		},
	}
	if !reflect.DeepEqual(got.Authors, wantAuthors) {
		t.Errorf("Authors = %+v, want %+v", got.Authors, wantAuthors)
	}
	wantMissing := []string{cPlanContent, cAfter}
	if !slices.Equal(got.MissingAuthors, wantMissing) {
		t.Errorf("MissingAuthors = %v, want %v", got.MissingAuthors, wantMissing)
	}
	wantRuns := []relayinputs.ModelRecord{
		{
			Model:  "claude-fable-1",
			Known:  true,
			Family: relayinputs.FamilyAnthropic,
			Series: mustRelaySeries(t, "Fable"),
			Range:  relayinputs.ShortRange{Start: base[:12], End: c2[:12]},
		},
	}
	if !reflect.DeepEqual(got.CrossCheckRuns, wantRuns) {
		t.Errorf("CrossCheckRuns = %+v, want %+v", got.CrossCheckRuns, wantRuns)
	}
	wantNotRuns := []relayinputs.CrossCheckNotRun{
		{Reason: "timeout", Range: relayinputs.ShortRange{Start: c1[:12], End: cPlanContent[:12]}},
	}
	if !reflect.DeepEqual(got.CrossCheckNotRun, wantNotRuns) {
		t.Errorf("CrossCheckNotRun = %+v, want %+v", got.CrossCheckNotRun, wantNotRuns)
	}
	// Only scope-in from the run commit is emitted, never from the not-run commit.
	wantScopes := []relayinputs.ScopeIn{
		{Range: relayinputs.ShortRange{Start: base[:12], End: c2[:12]}, Location: "internal/foo/a.go:1-2"},
	}
	if !reflect.DeepEqual(got.ScopeIns, wantScopes) {
		t.Errorf("ScopeIns = %+v, want %+v", got.ScopeIns, wantScopes)
	}
	// must-see includes c2 (from not-run range c1..cPlanContent) plus cPlanContent and cAfter (after last run end c2).
	wantMustSee := []string{c2, cPlanContent, cAfter}
	if !slices.Equal(got.MustSee, wantMustSee) {
		t.Errorf("MustSee = %v, want %v", got.MustSee, wantMustSee)
	}
	// Nearby includes sibling .go file b.go, excludes changed a.go and different-ext notes.txt.
	if !slices.Contains(got.Nearby, "internal/foo/b.go") {
		t.Errorf("Nearby = %v, want internal/foo/b.go", got.Nearby)
	}
	if slices.Contains(got.Nearby, "internal/foo/a.go") || slices.Contains(got.Nearby, "internal/foo/notes.txt") {
		t.Errorf("Nearby = %v, must exclude changed files and different extensions", got.Nearby)
	}
}

func TestRelayInputsLegacyFableLines(t *testing.T) {
	t.Parallel()

	f := newRepoFixture(t)
	f.write(contextDocRepoPath, []byte(relayValidContext))
	f.write("a.go", []byte("package a\n"))
	base := f.commit("base")

	f.git("switch", "-q", "-c", "feature")
	f.write("a.go", []byte("package a\n// 1\n"))
	c1 := f.commit("c1")
	_ = f.commit(fmt.Sprintf(
		"chore: legacy fable run\n\n"+
			"Fable review: run %s..%s (model claude-fable-1; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 12s, tokens 500)\n"+
			"Fable scope: in a.go:1-2 (trust-boundary)\n",
		base[:12], c1[:12],
	))
	f.write("a.go", []byte("package a\n// 2\n"))
	c2 := f.commit("c2")
	// Legacy not-run covers base..c1 (so c1 enters MustSee solely via notRunCommits)
	// while c2 follows c1 (so c2 enters MustSee solely via afterLastRun).
	head := f.commit(fmt.Sprintf(
		"chore: legacy fable not run\n\n"+
			"Fable review: not run %s..%s (not-fable; 5s, tokens 10)\n",
		base[:12], c1[:12],
	))

	got := runRelayInputsParsed(t, f, base, head)
	if len(got.CrossCheckRuns) != 1 || got.CrossCheckRuns[0].Model != "claude-fable-1" {
		t.Errorf("CrossCheckRuns = %+v, want 1 legacy run record", got.CrossCheckRuns)
	}
	if len(got.CrossCheckNotRun) != 1 || got.CrossCheckNotRun[0].Reason != "not-fable" {
		t.Errorf("CrossCheckNotRun = %+v, want 1 legacy not-run record", got.CrossCheckNotRun)
	}
	wantScopes := []relayinputs.ScopeIn{
		{Range: relayinputs.ShortRange{Start: base[:12], End: c1[:12]}, Location: "a.go:1-2"},
	}
	if !reflect.DeepEqual(got.ScopeIns, wantScopes) {
		t.Errorf("ScopeIns = %+v, want %+v", got.ScopeIns, wantScopes)
	}
	if !slices.Equal(got.MustSee, []string{c1, c2}) {
		t.Errorf("MustSee = %v, want [%s %s]", got.MustSee, c1, c2)
	}
}

func TestRelayInputsTwoChangedPlansNotContentless(t *testing.T) {
	t.Parallel()

	const (
		planA = "docs/tasks/0001_a/03_implementation_plan.md"
		planB = "docs/tasks/0002_b/03_implementation_plan.md"
	)
	f := newRepoFixture(t)
	f.write(contextDocRepoPath, []byte(relayValidContext))
	f.write(planA, readTestdata(t, "markers_high.md"))
	f.write(planB, readTestdata(t, "markers_high.md"))
	base := f.commit("base")

	f.git("switch", "-q", "-c", "feature")
	f.write(planA, readTestdata(t, "markers_high_created.md"))
	cA := f.commit("mark plan A")
	f.write(planB, readTestdata(t, "markers_high_created.md"))
	cB := f.commit("mark plan B")

	got := runRelayInputsParsed(t, f, base, cB)
	if !slices.Equal(got.MissingAuthors, []string{cA, cB}) {
		t.Errorf("MissingAuthors = %v, want both commits [%s %s] when 2 plan files change", got.MissingAuthors, cA, cB)
	}
}

func TestRelayInputsReadmeEnOnlyCommit(t *testing.T) {
	t.Parallel()

	f := newRepoFixture(t)
	f.write(contextDocRepoPath, []byte(relayValidContext))
	f.write("README.en.md", []byte("old\n"))
	base := f.commit("base")

	f.git("switch", "-q", "-c", "feature")
	f.write("README.en.md", []byte("new\n"))
	head := f.commit("docs: sync README.en.md")

	got := runRelayInputsParsed(t, f, base, head)
	if len(got.MissingAuthors) != 0 {
		t.Errorf("MissingAuthors = %v, want empty for README.en.md-only commit", got.MissingAuthors)
	}
	if !slices.Equal(got.Kinds, []relayinputs.PRKind{relayinputs.PRKindDocs}) {
		t.Errorf("Kinds = %v, want [docs]", got.Kinds)
	}
}

func TestRelayInputsPRKinds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		paths []string
		want  []relayinputs.PRKind
	}{
		{"claude dir", []string{".claude/commands/relayreview.md"}, []relayinputs.PRKind{relayinputs.PRKindInstructions}},
		{"agents dir", []string{".agents/skills/relayreview/SKILL.md"}, []relayinputs.PRKind{relayinputs.PRKindInstructions}},
		{"conventions md wins over docs", []string{"docs/dev/conventions/adr.md"}, []relayinputs.PRKind{relayinputs.PRKindInstructions}},
		{"top-level CLAUDE.md", []string{"CLAUDE.md"}, []relayinputs.PRKind{relayinputs.PRKindInstructions}},
		{"top-level AGENTS.md", []string{"AGENTS.md"}, []relayinputs.PRKind{relayinputs.PRKindInstructions}},
		{"task checks md wins over docs", []string{"docs/tasks/0154_relay_review/_checks/readme.md"}, []relayinputs.PRKind{relayinputs.PRKindCode}},
		{"task checks sh", []string{"docs/tasks/0154_relay_review/_checks/check.sh"}, []relayinputs.PRKind{relayinputs.PRKindCode}},
		{"task doc", []string{"docs/tasks/0154_relay_review/01_requirements.md"}, []relayinputs.PRKind{relayinputs.PRKindDocs}},
		{"docs non-md", []string{"docs/dev/data.txt"}, []relayinputs.PRKind{relayinputs.PRKindDocs}},
		{"INSTALL.md", []string{"INSTALL.md"}, []relayinputs.PRKind{relayinputs.PRKindDocs}},
		{"README.md", []string{"README.md"}, []relayinputs.PRKind{relayinputs.PRKindDocs}},
		{"nested CLAUDE.md is docs", []string{"subdir/CLAUDE.md"}, []relayinputs.PRKind{relayinputs.PRKindDocs}},
		{"go source", []string{"internal/decide/relay_inputs.go"}, []relayinputs.PRKind{relayinputs.PRKindCode}},
		{"Makefile", []string{"Makefile"}, []relayinputs.PRKind{relayinputs.PRKindCode}},
		{
			"mixed all three",
			[]string{"CLAUDE.md", "docs/dev/guides/review_system.md", "internal/decide/decide.go"},
			[]relayinputs.PRKind{relayinputs.PRKindCode, relayinputs.PRKindDocs, relayinputs.PRKindInstructions},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newRepoFixture(t)
			f.write(contextDocRepoPath, []byte(relayValidContext))
			base := f.commit("base")
			f.git("switch", "-q", "-c", "feature")
			for _, p := range tc.paths {
				f.write(p, []byte("x\n"))
			}
			head := f.commit("change")

			got := runRelayInputsParsed(t, f, base, head)
			if !slices.Equal(got.Kinds, tc.want) {
				t.Errorf("Kinds(%v) = %v, want %v", tc.paths, got.Kinds, tc.want)
			}
		})
	}
}

func TestRelayInputsNearbyCapAndDeleted(t *testing.T) {
	t.Parallel()

	cases := []struct {
		count         int
		wantNearbyLen int
		wantTruncated int
	}{
		{count: 100, wantNearbyLen: 100, wantTruncated: 0},
		{count: 101, wantNearbyLen: 100, wantTruncated: 1},
	}

	for _, tc := range cases {
		t.Run(fmt.Sprintf("nearby_%d", tc.count), func(t *testing.T) {
			t.Parallel()
			f := newRepoFixture(t)
			f.write(contextDocRepoPath, []byte(relayValidContext))
			f.write("pkg/changed.go", []byte("package pkg\n"))
			f.write("del/removed.go", []byte("package del\n"))
			f.write("del/sibling.go", []byte("package del\n"))
			for i := range tc.count {
				f.write(fmt.Sprintf("pkg/f%03d.go", i), []byte("package pkg\n"))
			}
			base := f.commit("base")

			f.git("switch", "-q", "-c", "feature")
			f.write("pkg/changed.go", []byte("package pkg\n// edited\n"))
			f.git("rm", "-q", "del/removed.go")
			head := f.commit("edit and delete")

			got := runRelayInputsParsed(t, f, base, head)
			wantChanged := []string{"del/removed.go", "pkg/changed.go"}
			if !slices.Equal(got.Changed, wantChanged) {
				t.Errorf("Changed = %v, want %v", got.Changed, wantChanged)
			}
			if len(got.Nearby) != tc.wantNearbyLen {
				t.Errorf("len(Nearby) = %d, want %d", len(got.Nearby), tc.wantNearbyLen)
			}
			if got.NearbyTruncated != tc.wantTruncated {
				t.Errorf("NearbyTruncated = %d, want %d", got.NearbyTruncated, tc.wantTruncated)
			}
			// Deleted file's sibling must not be selected as nearby.
			if slices.Contains(got.Nearby, "del/sibling.go") {
				t.Errorf("Nearby unexpectedly includes sibling of deleted file")
			}
		})
	}
}

func TestRelayInputsFailures(t *testing.T) {
	t.Parallel()

	t.Run("bad arguments", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		f.write(contextDocRepoPath, []byte(relayValidContext))
		base := f.commit("base")

		for _, args := range [][]string{
			{"relay-inputs"},
			{"relay-inputs", "not-a-hex"},
			{"relay-inputs", base, base},
		} {
			inv, stdout, stderr := f.inv(base, args...)
			code, err := runWithErr(context.Background(), inv)
			if code != exitFail || !errors.Is(err, errUsage) || stdout.String() != relayInputsFailOut || stderr.Len() == 0 {
				t.Errorf("args %v = code %d, err %v, stdout %q, stderr %q", args, code, err, stdout.String(), stderr.String())
			}
		}
	})

	t.Run("malformed model families table", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		badCtx := minimalValidContext + "\n### Model families\n\n| Model pattern | Family | Series |\n|---|---|---|\n| `claude-opus-*` | `BadFamily` | `Opus` |\n"
		f.write(contextDocRepoPath, []byte(badCtx))
		base := f.commit("base")
		f.git("switch", "-q", "-c", "feature")
		f.write("a.go", []byte("package a\n"))
		head := f.commit("change")

		inv, stdout, stderr := f.inv(base, "relay-inputs", head)
		code, err := runWithErr(context.Background(), inv)
		if code != exitFail || !errors.Is(err, errContextDoc) || stdout.String() != relayInputsFailOut || stderr.Len() == 0 {
			t.Errorf("malformed table = code %d, err %v, stdout %q, stderr %q", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("no changed files in range", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		f.write(contextDocRepoPath, []byte(relayValidContext))
		base := f.commit("base")

		inv, stdout, stderr := f.inv(base, "relay-inputs", base)
		code, err := runWithErr(context.Background(), inv)
		if code != exitFail || !errors.Is(err, errRelayNoChanges) || stdout.String() != relayInputsFailOut || stderr.Len() == 0 {
			t.Errorf("no changes = code %d, err %v, stdout %q, stderr %q", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("stdout write failure returns exitFail without appending FAIL", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		f.write(contextDocRepoPath, []byte(relayValidContext))
		base := f.commit("base")
		f.git("switch", "-q", "-c", "feature")
		f.write("a.go", []byte("package a\n"))
		head := f.commit("change")

		inv, _, stderr := f.inv(base, "relay-inputs", head)
		fw := &countingFailWriter{}
		inv.Stdout = fw
		code, err := runWithErr(context.Background(), inv)
		if code != exitFail || !errors.Is(err, errClosed) || fw.writes != 1 || stderr.Len() == 0 {
			t.Errorf("stdout failure = code %d, err %v, writes %d, stderr %q", code, err, fw.writes, stderr.String())
		}
	})
}

type countingFailWriter struct {
	writes int
}

func (w *countingFailWriter) Write(p []byte) (int, error) {
	w.writes++
	return failingWriter{}.Write(p)
}

func TestRelayInputsRecordValidationAndBoundaries(t *testing.T) {
	t.Parallel()

	t.Run("malformed cross-check model IDs are ignored", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		f.write(contextDocRepoPath, []byte(relayValidContext))
		base := f.commit("base")

		f.git("switch", "-q", "-c", "feature")
		f.write("a.go", []byte("package a\n"))
		c1 := f.commit("c1")
		f.commit("chore: valid cc\n\nCross-check review: run " + base[:12] + ".." + c1[:12] +
			" (model claude-opus-4-7; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 5s, tokens 100)")
		f.write("b.go", []byte("package a\n"))
		c2 := f.commit("c2")
		// Space and control byte in model must be ignored rather than failing or advancing lastRunEnd.
		head := f.commit("chore: bad cc\n\n" +
			"Cross-check review: run " + c1[:12] + ".." + c2[:12] +
			" (model DeepSeek V4.1; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 5s, tokens 100)\n" +
			"Cross-check review: run " + c1[:12] + ".." + c2[:12] +
			" (model bad\x01id; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 5s, tokens 100)\n" +
			"Cross-check scope: in b.go:1-2 (trust-boundary)")

		got := runRelayInputsParsed(t, f, base, head)
		if len(got.CrossCheckRuns) != 1 || got.CrossCheckRuns[0].Model != "claude-opus-4-7" {
			t.Errorf("CrossCheckRuns = %+v, want only claude-opus-4-7", got.CrossCheckRuns)
		}
		if len(got.ScopeIns) != 0 {
			t.Errorf("ScopeIns = %+v, want none from malformed run commit", got.ScopeIns)
		}
		if !slices.Equal(got.MustSee, []string{c2}) {
			t.Errorf("MustSee = %v, want [%s]", got.MustSee, c2)
		}
	})

	t.Run("reads context doc only from origin/main", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		f.write(contextDocRepoPath, []byte(relayValidContext))
		base := f.commit("base")

		f.git("switch", "-q", "-c", "feature")
		// Break _context.md both in HEAD and in the working tree.
		f.write(contextDocRepoPath, []byte("broken context on branch\n"))
		c1 := f.commit("edit context on branch")
		head := f.commit("chore: impl\n\nImplementation model: " + base[:12] + ".." + c1[:12] + " claude-opus-4-7")
		f.write(contextDocRepoPath, []byte("broken context in worktree\n"))

		got := runRelayInputsParsed(t, f, base, head)
		if len(got.Authors) != 1 || got.Authors[0].Family != relayinputs.FamilyAnthropic || got.Authors[0].Series != mustRelaySeries(t, "Opus") {
			t.Errorf("Authors = %+v, want Anthropic Opus from origin/main _context.md", got.Authors)
		}
		if len(got.MustSee) != 0 {
			t.Errorf("MustSee = %v, want empty when no cross-check record exists", got.MustSee)
		}
	})

	t.Run("invalid ranges and their scope-in are skipped", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		f.write(contextDocRepoPath, []byte(relayValidContext))
		base := f.commit("base")

		f.git("switch", "-q", "-c", "feature")
		f.write("a.go", []byte("package a\n"))
		c1 := f.commit("c1")
		// Reversed range c1..base fails checkedRange.
		head := f.commit("chore: bad ranges\n\n" +
			"Implementation model: " + c1[:12] + ".." + base[:12] + " claude-opus-4-7\n" +
			"Cross-check review: run " + c1[:12] + ".." + base[:12] +
			" (model claude-opus-4-7; fixed 0, rejected 0, deferred 0, unclear 0, invalid 0; 5s, tokens 100)\n" +
			"Cross-check scope: in a.go:1-2 (trust-boundary)")

		got := runRelayInputsParsed(t, f, base, head)
		if len(got.Authors) != 0 || len(got.CrossCheckRuns) != 0 || len(got.ScopeIns) != 0 {
			t.Errorf("got authors=%+v runs=%+v scopes=%+v, want all empty", got.Authors, got.CrossCheckRuns, got.ScopeIns)
		}
		if !slices.Equal(got.MissingAuthors, []string{c1}) {
			t.Errorf("MissingAuthors = %v, want [%s]", got.MissingAuthors, c1)
		}
	})

	t.Run("merge commit is non-contentless and widened START still validates", func(t *testing.T) {
		t.Parallel()
		f := newRepoFixture(t)
		f.write(contextDocRepoPath, []byte(relayValidContext))
		base := f.commit("base")

		f.git("switch", "-q", "-c", "feature")
		f.write("feat.go", []byte("package feat\n"))
		c1 := f.commit("feat 1")
		// Record made against pre-merge base.
		f.commit("chore: impl\n\nImplementation model: " + base[:12] + ".." + c1[:12] + " claude-sonnet-4-6")

		// Advance main and merge into feature.
		f.git("switch", "-q", "main")
		f.write("main.txt", []byte("from main\n"))
		newMain := f.commit("main advance")

		f.git("switch", "-q", "feature")
		f.git("merge", "-q", "--no-ff", "-m", "merge main", "main")
		mergeCommit := strings.TrimSpace(f.git("rev-parse", "HEAD"))

		got := runRelayInputsParsed(t, f, newMain, mergeCommit)
		if got.Range.Base != newMain || got.Range.Head != mergeCommit {
			t.Errorf("Range = %+v, want %s..%s", got.Range, newMain, mergeCommit)
		}
		// Pre-merge Implementation model record still validates via widened START.
		if len(got.Authors) != 1 || got.Authors[0].Model != "claude-sonnet-4-6" {
			t.Errorf("Authors = %+v, want pre-merge claude-sonnet-4-6", got.Authors)
		}
		// c1 is covered by the widened record; mergeCommit is non-contentless and uncovered.
		if !slices.Equal(got.MissingAuthors, []string{mergeCommit}) {
			t.Errorf("MissingAuthors = %v, want [%s]", got.MissingAuthors, mergeCommit)
		}
	})
}

func TestParseCrossCheckScopeIn(t *testing.T) {
	t.Parallel()

	cases := []struct {
		line    string
		wantOK  bool
		wantLoc string
	}{
		{"Cross-check scope: in internal/decide/decide.go:10-20 (trust-boundary)", true, "internal/decide/decide.go:10-20"},
		{"Fable scope: in docs/a.md section 1 (prior-docs)", true, "docs/a.md section 1"},
		{"Cross-check scope: out internal/foo.go (unchanged)", false, ""},
		{"Cross-check scope: in missing-paren", false, ""},
		{"Cross-check scope: in  (trust-boundary)", false, ""},
		{"Cross-check scope: in   (trust-boundary)", false, ""},
		{"Cross-check scope: in  a.go (trust-boundary)", false, ""},
		{"Cross-check scope: in a.go  (trust-boundary)", false, ""},
		{"Cross-check scope: in a.go ()", false, ""},
		{"Cross-check scope: in a.go (bad space)", false, ""},
		{"Cross-check scope: in a.go (\x00)", false, ""},
		{"Cross-check scope: in a.go (\xff)", false, ""},
		{"Cross-check scope: in a.go (Upper)", false, ""},
	}
	for _, tc := range cases {
		loc, ok := parseCrossCheckScopeIn([]byte(tc.line))
		if ok != tc.wantOK || string(loc) != tc.wantLoc {
			t.Errorf("parseCrossCheckScopeIn(%q) = (%q, %v), want (%q, %v)", tc.line, string(loc), ok, tc.wantLoc, tc.wantOK)
		}
	}
}
