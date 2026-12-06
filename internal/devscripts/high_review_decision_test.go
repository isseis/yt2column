//go:build test

package devscripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
	"github.com/isseis/yt2column/internal/fastimporttest"
	"github.com/isseis/yt2column/internal/snapshottest"
)

// contextDocRepoPath is the repository path of _context.md.
const contextDocRepoPath = ".claude/commands/_context.md"

// hrdFixture is a fixture repository with origin/main holding _context.md and
// the target plan(s), and a feature branch forked from origin/main.
type hrdFixture struct {
	*gitFixture
	mb string
}

// hrdBase is the value of an hrdFixture's shared state: origin/main's commit
// and the last timestamp used to build it.
type hrdBase struct {
	mb       string
	lastTime int64
}

// hrdFixtureKind is the kind of the shared state every hrdFixture starts
// from; its value is the commit of origin/main. The key is the three contents
// the repository holds, so it is built once per combination and copied into
// each case (TestFixtureSnapshotsMatchRebuilt).
var hrdFixtureKind = snapshottest.NewKind[hrdBase]("hrdFixture", nil)

// loadHRDFixture returns an hrdFixture whose origin/main holds the given
// _context.md and plans (each omitted when "").
func loadHRDFixture(t *testing.T, contextContent, markersPlan, singlePlan string) *hrdFixture {
	t.Helper()
	sn := snapshottest.Load(t, snapshotStore, hrdFixtureKind, []string{contextContent, markersPlan, singlePlan},
		func(bt *testing.T, dir string) hrdBase {
			return buildHRDBase(bt, dir, contextContent, markersPlan, singlePlan)
		})
	base := sn.Value()
	gf := newGitFixtureFromSnapshot(t, sn)
	gf.fastTime = base.lastTime
	gf.onFeature = true
	gf.srcContent = "m0\n"
	gf.srcKnown = true
	gf.setCachedRefs(base.mb, base.mb)
	return &hrdFixture{gitFixture: gf, mb: base.mb}
}

// buildHRDBase builds the repository of an hrdFixture under dir and returns
// the commit of origin/main and the timestamp used.
//
// Invariant: refs, commit trees, parents, author/committer, messages, index,
// and work tree match legacyBuildHRDBase.
func buildHRDBase(t *testing.T, dir, contextContent, markersPlan, singlePlan string) hrdBase {
	t.Helper()
	f := newGitFixtureIn(t, dir)
	entries := []fastimporttest.Entry{
		{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte("m0\n")},
	}
	if contextContent != "" {
		entries = append(entries, fastimporttest.Entry{Path: contextDocRepoPath, Kind: fastimporttest.Regular, Content: []byte(contextContent)})
	}
	if markersPlan != "" {
		entries = append(entries, fastimporttest.Entry{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(markersPlan)})
	}
	if singlePlan != "" {
		entries = append(entries, fastimporttest.Entry{Path: rrSinglePlan, Kind: fastimporttest.Regular, Content: []byte(singlePlan)})
	}
	marks := f.fastImport(
		[]fastimporttest.Commit{{
			Ref:     "refs/heads/main",
			Mark:    1,
			Message: fastMessage("init origin/main"),
			Entries: entries,
		}},
		[]fastReset{
			{ref: "refs/remotes/origin/main", from: fastimporttest.Parent{Mark: 1}},
			{ref: "refs/heads/feature", from: fastimporttest.Parent{Mark: 1}},
		},
		false,
	)
	f.gitIn(f.repo, "checkout", "-q", "-f", "feature")
	f.onFeature = true
	f.srcContent = "m0\n"
	f.srcKnown = true
	f.setCachedRefs(marks[1], marks[1])
	return hrdBase{mb: marks[1], lastTime: f.fastTime}
}

func (f *hrdFixture) work(subject string) string {
	f.t.Helper()
	if f.onFeature && !f.pendingWrites && f.srcKnown {
		f.srcContent += subject + "\n"
		return f.fastCommit(
			"refs/heads/feature",
			[]fastimporttest.Parent{{OID: f.head()}},
			subject,
			[]fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)}},
			true,
		)
	}
	f.syncWorkTree()
	data, err := os.ReadFile(filepath.Join(f.repo, rrSource))
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(rrSource, string(data)+subject+"\n")
	f.commit(subject)
	return f.head()
}

func (f *hrdFixture) record(subject string, body ...string) string {
	f.t.Helper()
	message := subject
	if len(body) > 0 {
		message += "\n\n" + strings.Join(body, "\n")
	}
	if f.onFeature && !f.pendingWrites {
		return f.fastCommit("refs/heads/feature", []fastimporttest.Parent{{OID: f.head()}}, message, nil, true)
	}
	f.syncWorkTree()
	f.gitIn(f.repo, "commit", "-q", "--allow-empty", "-m", message)
	f.invalidateHeadCache()
	return f.head()
}

// run runs decide's high-review subcommand with PLAN, TARGET, and BASE.
func (f *hrdFixture) run(plan, target, base string) scriptRun {
	f.t.Helper()
	return f.runDecide([]string{plan, target, base})
}

// runDecide runs decide's high-review subcommand with args, the commit
// refs/remotes/origin/main names standing for the one the launcher resolves.
func (f *hrdFixture) runDecide(args []string) scriptRun {
	f.t.Helper()
	return f.runDecideTool(f.tryRevCommit(), append([]string{"high-review"}, args...), scriptRunOptions{})
}

func (f *hrdFixture) tryRevCommit() string {
	if f.cachedOriginMainOK {
		return f.cachedOriginMain
	}
	cmd := exec.Command("git", "--no-replace-objects", "rev-parse", "--verify", "--quiet", "refs/remotes/origin/main^{commit}")
	cmd.Dir = f.repo
	cmd.Env = f.env()
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// markersPlanWith replaces both model-requirement values in the markers.md
// sample (both are ": opus") with val, or removes those lines when val is "".
func markersPlanWith(t *testing.T, val string) string {
	t.Helper()
	src := rrPlanSample(t, "markers.md")
	if val != "" {
		if !strings.Contains(src, ": opus") {
			t.Fatal("markers.md sample has no ': opus' value")
		}
		return strings.ReplaceAll(src, ": opus", ": "+val)
	}
	var out []string
	for line := range strings.Lines(src) {
		if strings.Contains(line, ": opus") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "")
}

// singlePlanWith replaces the model-requirement value in the single.md sample
// (": sonnet") with val, or removes that line when val is "".
func singlePlanWith(t *testing.T, val string) string {
	t.Helper()
	src := rrPlanSample(t, "single.md")
	if val != "" {
		if !strings.Contains(src, ": sonnet") {
			t.Fatal("single.md sample has no ': sonnet' value")
		}
		return strings.Replace(src, ": sonnet", ": "+val, 1)
	}
	var out []string
	for line := range strings.Lines(src) {
		if strings.Contains(line, ": sonnet") {
			continue
		}
		out = append(out, line)
	}
	return strings.Join(out, "")
}

// markersPlanWithFencedValue wraps the first requirement value line in a
// fenced code block.
func markersPlanWithFencedValue(t *testing.T) string {
	t.Helper()
	src := rrPlanSample(t, "markers.md")
	var out []string
	wrapped := false
	for line := range strings.Lines(src) {
		if !wrapped && strings.Contains(line, ": opus") {
			out = append(out, "```text\n", line, "```\n")
			wrapped = true
			continue
		}
		out = append(out, line)
	}
	if !wrapped {
		t.Fatal("markers.md sample has no ': opus' line")
	}
	return strings.Join(out, "")
}

// markersPlanWithTwoValues duplicates the first requirement value line.
func markersPlanWithTwoValues(t *testing.T) string {
	t.Helper()
	src := rrPlanSample(t, "markers.md")
	var out []string
	duped := false
	for line := range strings.Lines(src) {
		out = append(out, line)
		if !duped && strings.Contains(line, ": opus") {
			out = append(out, line)
			duped = true
		}
	}
	if !duped {
		t.Fatal("markers.md sample has no ': opus' line")
	}
	return strings.Join(out, "")
}

// replaceMappingSection replaces the ### Harness model mapping section in the
// real _context.md up to the next heading with replacement.
func replaceMappingSection(t *testing.T, contextDoc, replacement string) string {
	t.Helper()
	const heading = "### Harness model mapping\n"
	before, rest, ok := strings.Cut(contextDoc, heading)
	if !ok {
		t.Fatal("_context.md has no ### Harness model mapping section")
	}
	_, after, ok := strings.Cut(rest, "\n### ")
	if !ok {
		t.Fatal("_context.md has no heading after ### Harness model mapping")
	}
	return before + replacement + "### " + after
}

// replaceContextRow replaces one exact row in contextDoc and fails t if the
// row was not found, so a fixture edit cannot silently become a no-op.
func replaceContextRow(t *testing.T, contextDoc, oldRow, newRow string) string {
	t.Helper()
	updated := strings.Replace(contextDoc, oldRow, newRow, 1)
	if updated == contextDoc {
		t.Fatalf("_context.md does not contain row %q", oldRow)
	}
	return updated
}

// mappingValidTable is a mapping section both decide's high-review and
// review-records accept: it has a Claude Code high row with Launch agent
// (high-review needs one) and cross-check, cross-check-light, and high
// patterns (review-records needs all three). Its cross-check rows are the
// final form of the table, in which the Antigravity heavy row is not
// launched (Launch none) and the heavy and light patterns cannot match one
// ID.
const mappingValidTable = "### Harness model mapping\n\n" +
	"| Harness | Role | Launch | Model | Verification pattern |\n" +
	"|---|---|---|---|---|\n" +
	"| `Claude Code` | `high` | `agent` | `opus` | `claude-opus-*` |\n" +
	"| `Claude Code` | `standard` | `agent` | `sonnet` | `claude-sonnet-*` |\n" +
	"| `Claude Code` | `cross-check` | `agent` | `fable` | `claude-fable-*` |\n" +
	"| `Claude Code` | `cross-check-light` | `agent` | `opus` | `claude-opus-*` |\n" +
	"| `Antigravity` | `cross-check` | `none` | `fable` | `-` |\n" +
	"| `Antigravity` | `cross-check-light` | `swarm` | `claude-opus-5-5-high` | `claude-opus-5-5-high` |\n" +
	"| `OpenCode` | `low` | `none` | `DeepSeek` | `-` |\n\n"

// mappingValidTableWithout returns mappingValidTable without its rows of role,
// failing t when it has none, so a case meant to empty one set of patterns
// cannot silently keep the table whole.
func mappingValidTableWithout(t *testing.T, role string) string {
	t.Helper()
	cell := " | `" + role + "` | "
	var kept []string
	for line := range strings.SplitAfterSeq(mappingValidTable, "\n") {
		if strings.HasPrefix(line, "| `") && strings.Contains(line, cell) {
			continue
		}
		kept = append(kept, line)
	}
	table := strings.Join(kept, "")
	if table == mappingValidTable {
		t.Fatalf("mappingValidTable has no %s row", role)
	}
	return table
}

// assertRun checks a decision that exits 0 with wantStdout and no
// diagnostic.
func assertRun(t *testing.T, got scriptRun, wantStdout string) {
	t.Helper()
	if got.code != 0 || got.stdout != wantStdout || got.stderr != "" {
		t.Fatalf("got %v, want exit 0, stdout %q, empty stderr", got, wantStdout)
	}
}

// assertFailureRun checks a fail-closed decision failure. Every failure of
// high-review exits 0 and prints "RUN\n" on stdout, so the stderr diagnostic
// substring is the only observable contract identifying which validation
// rule rejected the input.
func assertFailureRun(t *testing.T, got scriptRun, wantStderrSubstr string) {
	t.Helper()
	if got.code != 0 || got.stdout != "RUN\n" {
		t.Fatalf("got %v, want exit 0 and stdout %q", got, "RUN\n")
	}
	if !strings.Contains(got.stderr, wantStderrSubstr) {
		t.Fatalf("stderr %q does not contain %q", got.stderr, wantStderrSubstr)
	}
}

// TestHighReviewDecision runs decide's high-review subcommand on fixture
// repositories.

func TestHighReviewDecision(t *testing.T) {
	t.Parallel()
	realContext := doctestutil.ReadDoc(t, contextPath)

	const (
		claudeHighRow = "| `Claude Code` | `high` | `agent` | `opus` | `claude-opus-*` |"
		agHighRow     = "| `Antigravity` | `high` | `swarm` | `gemini-4-neon-high` | `gemini-4-neon-high` |"
	)

	t.Run("values", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name   string
			val    string
			single bool
			want   string
		}{
			{"high", "high", false, "RUN\n"},
			{"standard+high-review", "standard+high-review", false, "RUN\n"},
			{"low", "low", false, "NONE value-low\n"},
			{"absent", "", false, "NONE value-absent\n"},
			{"unreadable", "unknown-tier", false, "RUN\n"},
			{"old opus", "opus", false, "RUN\n"},
			{"old sonnet", "sonnet", false, "NONE value-low\n"},
			{"single low", "low", true, "NONE value-low\n"},
			{"single absent", "", true, "NONE value-absent\n"},
			{"single high", "high", true, "RUN\n"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				planPath, target := rrMarkersPlan, "1"
				markers, single := markersPlanWith(t, tc.val), ""
				if tc.single {
					planPath, target = rrSinglePlan, "single"
					markers, single = "", singlePlanWith(t, tc.val)
				}
				f := loadHRDFixture(t, realContext, markers, single)
				f.work("change")
				assertRun(t, f.run(planPath, target, f.mb), tc.want)
			})
		}
	})

	t.Run("all-high agent coverage", func(t *testing.T) {
		t.Parallel()
		t.Run("covered with excludable commits", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			f.srcContent += "step 2\n"
			mid := f.fastImport([]fastimporttest.Commit{
				{
					Ref:     "refs/heads/feature",
					Mark:    1,
					Parents: []fastimporttest.Parent{{OID: c1}},
					Message: fastMessage("record 1\n\nImplementation model: " + f.mb[:12] + ".." + c1[:12] + " claude-opus-4-7"),
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    2,
					Parents: []fastimporttest.Parent{{Mark: 1}},
					Message: fastMessage("step 2"),
					Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)}},
				},
			}, nil, true)
			c2 := mid[2]
			f.fastImport([]fastimporttest.Commit{
				{
					Ref:     "refs/heads/feature",
					Mark:    1,
					Parents: []fastimporttest.Parent{{OID: c2}},
					Message: fastMessage("record 2\n\nImplementation model: " + c1[:12] + ".." + c2[:12] + " claude-opus-4-6, claude-opus-4-7"),
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    2,
					Parents: []fastimporttest.Parent{{Mark: 1}},
					Message: fastMessage("plan only"),
					Entries: []fastimporttest.Entry{{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(markersPlanWith(t, "high") + "\n")}},
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    3,
					Parents: []fastimporttest.Parent{{Mark: 2}},
					Message: fastMessage("readme only"),
					Entries: []fastimporttest.Entry{{Path: "README.en.md", Kind: fastimporttest.Regular, Content: []byte("updated\n")}},
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    4,
					Parents: []fastimporttest.Parent{{Mark: 3}},
					Message: fastMessage("empty only"),
				},
			}, nil, true)
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "NONE all-high\n")
		})

		t.Run("standard+high-review covered by high agent", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "standard+high-review"), "")
			c1 := f.work("step 1")
			f.record("record", "Implementation model: "+f.mb[:12]+".."+c1[:12]+" claude-opus-4-7")
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "NONE all-high\n")
		})

		t.Run("commit covered by both high and non-high records is tainted", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			f.record("sonnet record", "Implementation model: "+f.mb[:12]+".."+c1[:12]+" claude-sonnet-4-6")
			f.record("opus record", "Implementation model: "+f.mb[:12]+".."+c1[:12]+" claude-opus-4-7")
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})

		t.Run("uncovered commit runs", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			f.record("record", "Implementation model: "+f.mb[:12]+".."+c1[:12]+" claude-opus-4-7")
			f.work("step 2 uncovered")
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})

		t.Run("merge commit runs", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			f.srcContent += "feature work\n"
			marks := f.fastImport([]fastimporttest.Commit{
				{
					Ref:     "refs/heads/side",
					Mark:    1,
					Parents: []fastimporttest.Parent{{OID: f.mb}},
					Message: fastMessage("side work"),
					Entries: []fastimporttest.Entry{{Path: "side.txt", Kind: fastimporttest.Regular, Content: []byte("side\n")}},
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    2,
					Parents: []fastimporttest.Parent{{OID: f.mb}},
					Message: fastMessage("feature work"),
					Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)}},
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    3,
					Parents: []fastimporttest.Parent{{Mark: 2}, {Mark: 1}},
					Message: fastMessage("Merge branch 'side' into feature"),
					Entries: []fastimporttest.Entry{{Path: "side.txt", Kind: fastimporttest.Regular, Content: []byte("side\n")}},
				},
			}, nil, true)
			m := marks[3]
			f.record("record", "Implementation model: "+f.mb[:12]+".."+m[:12]+" claude-opus-4-7")
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})
	})

	t.Run("done records", func(t *testing.T) {
		t.Parallel()
		t.Run("new High review done with trailing excludable commits", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			doneLine := "High review: done " + f.mb[:12] + ".." + c1[:12] + " (critical 0, major 0, minor 2)"
			tail := f.fastImport([]fastimporttest.Commit{
				{
					Ref:     "refs/heads/feature",
					Mark:    1,
					Parents: []fastimporttest.Parent{{OID: c1}},
					Message: fastMessage("record high review\n\n" + doneLine),
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    2,
					Parents: []fastimporttest.Parent{{Mark: 1}},
					Message: fastMessage("update readme"),
					Entries: []fastimporttest.Entry{{Path: "README.en.md", Kind: fastimporttest.Regular, Content: []byte("doc\n")}},
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    3,
					Parents: []fastimporttest.Parent{{Mark: 2}},
					Message: fastMessage("update plan"),
					Entries: []fastimporttest.Entry{{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(markersPlanWith(t, "high") + "\n")}},
				},
			}, nil, true)
			want := "SKIP " + doneLine + "\n" +
				tail[1][:12] + " record high review\n" +
				tail[2][:12] + " update readme\n" +
				tail[3][:12] + " update plan\n"
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), want)
		})

		t.Run("legacy Opus review done skips", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			doneLine := "Opus review: done " + f.mb[:12] + ".." + c1[:12] + " (critical 0, major 1, minor 0)"
			rec := f.record("record opus review", doneLine)
			want := "SKIP " + doneLine + "\n" + rec[:12] + " record opus review\n"
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), want)
		})

		t.Run("non-excludable commit after END runs", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			f.record("record high review", "High review: done "+f.mb[:12]+".."+c1[:12]+" (critical 0, major 0, minor 0)")
			f.work("step 2")
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})

		t.Run("filename containing newline after END is not excludable", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			f.record("record high review", "High review: done "+f.mb[:12]+".."+c1[:12]+" (critical 0, major 0, minor 0)")
			f.write("README.en.md\nREADME.en.md", "sneaky\n")
			f.commit("add filename with newline")
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})

		t.Run("indented and malformed done lines ignored", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			f.record("bad done lines",
				"  High review: done "+f.mb[:12]+".."+c1[:12]+" (critical 0, major 0, minor 0)",
				"High review: done "+f.mb[:12]+".."+c1[:12]+" (critical 0, major 0)",
			)
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})

		t.Run("done record starting after BASE ignored", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			c2 := f.work("step 2")
			f.record("narrow done", "High review: done "+c1[:12]+".."+c2[:12]+" (critical 0, major 0, minor 0)")
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})

		t.Run("multiple done records in one commit uses last matching line", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			c1 := f.work("step 1")
			c2 := f.work("step 2")
			firstDone := "High review: done " + c1[:12] + ".." + c2[:12] + " (critical 0, major 0, minor 0)"
			lastDone := "High review: done " + f.mb[:12] + ".." + c2[:12] + " (critical 0, major 0, minor 1)"
			rec := f.record("two done lines", firstDone, lastDone)
			want := "SKIP " + lastDone + "\n" + rec[:12] + " two done lines\n"
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), want)
		})
	})

	t.Run("model record and pattern matching", func(t *testing.T) {
		t.Parallel()
		agAgentContext := replaceContextRow(t, realContext, agHighRow,
			"| `Antigravity` | `high` | `agent` | `gemini-4-neon-high` | `gemini-4-neon-high` |")
		fencedHeadingContext := realContext + "\n```markdown\n### Harness model mapping\n```\n"

		type matchCase struct {
			name   string
			ctx    string
			models string
			want   string
		}
		cases := []matchCase{
			{"mixed high and non-high in one record runs", realContext, "claude-opus-4-7, claude-sonnet-4-6", "RUN\n"},
			{"swarm launch gemini-4-neon-high runs", realContext, "gemini-4-neon-high", "RUN\n"},
			{"mixed agent high and swarm high runs", realContext, "claude-opus-4-7, gemini-4-neon-high", "RUN\n"},
			{"literal pattern with Launch agent satisfies all-high", agAgentContext, "gemini-4-neon-high", "NONE all-high\n"},
			{"fenced Harness model mapping heading ignored", fencedHeadingContext, "claude-opus-4-7", "NONE all-high\n"},
			// high-review reads only the high agent rows, so a table without
			// the light role, which review-records rejects, is accepted.
			{
				"table without cross-check-light rows accepted",
				replaceMappingSection(t, realContext, mappingValidTableWithout(t, "cross-check-light")),
				"claude-opus-4-7", "NONE all-high\n",
			},
		}
		// The pattern-match boundaries themselves are internal/modelpattern's
		// TestPatternMatches.
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				f := loadHRDFixture(t, tc.ctx, markersPlanWith(t, "high"), "")
				c1 := f.work("step 1")
				f.record("record", "Implementation model: "+f.mb[:12]+".."+c1[:12]+" "+tc.models)
				assertRun(t, f.run(rrMarkersPlan, "1", f.mb), tc.want)
			})
		}
	})

	t.Run("fail-closed context validation before early return", func(t *testing.T) {
		t.Parallel()
		// The table grammar cases are internal/decide's
		// TestParseHarnessMappingGrammar. The first two below, a
		// _context.md origin/main does not hold and one of those grammar
		// cases, are kept here to also run on a plan with no value; the
		// last holds only for high-review, which reads the high agent row.
		cases := []struct {
			name       string
			ctx        string
			wantStderr string
		}{
			{"missing _context.md", "", "cannot read origin/main:.claude/commands/_context.md"},
			{
				"regex dot-star metacharacter",
				replaceMappingSection(t, realContext, replaceContextRow(t, mappingValidTable, "`claude-fable-*`", "`.*`")),
				"invalid prefix Verification pattern",
			},
			{
				"no high agent row",
				replaceMappingSection(t, realContext, strings.Replace(mappingValidTable, "| `Claude Code` | `high` | `agent` |", "| `Claude Code` | `high` | `swarm` |", 1)),
				"no high-role agent verification pattern",
			},
		}
		// These cases also run on a plan with no value, to show the table is
		// validated before the early value-absent return.
		alsoAbsent := map[string]struct{}{
			"missing _context.md":          {},
			"regex dot-star metacharacter": {},
		}
		found := 0
		for _, tc := range cases {
			if _, ok := alsoAbsent[tc.name]; ok {
				found++
			}
		}
		if found != len(alsoAbsent) {
			t.Fatalf("found %d of the %d absent-plan cases by name", found, len(alsoAbsent))
		}

		for _, tc := range cases {
			t.Run("low-plan/"+tc.name, func(t *testing.T) {
				t.Parallel()
				f := loadHRDFixture(t, tc.ctx, markersPlanWith(t, "low"), "")
				assertFailureRun(t, f.run(rrMarkersPlan, "1", f.mb), tc.wantStderr)
			})
			if _, ok := alsoAbsent[tc.name]; ok {
				t.Run("absent-plan/"+tc.name, func(t *testing.T) {
					t.Parallel()
					f := loadHRDFixture(t, tc.ctx, markersPlanWith(t, ""), "")
					assertFailureRun(t, f.run(rrMarkersPlan, "1", f.mb), tc.wantStderr)
				})
			}
		}
	})

	t.Run("readings and failures", func(t *testing.T) {
		t.Parallel()
		t.Run("fenced old-value row in _context.md is ignored", func(t *testing.T) {
			t.Parallel()
			fencedOld := replaceContextRow(
				t,
				realContext,
				"| `standard` | `low` |",
				"| `standard` | `low` |\n\n```markdown\n| `fenced-low` | `low` |\n```",
			)
			f := loadHRDFixture(t, fencedOld, markersPlanWith(t, "fenced-low"), "")
			f.work("step 1")
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})

		t.Run("HEAD downgrade from origin/main high to low still runs", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "high"), "")
			f.work("step 1")
			f.write(rrMarkersPlan, markersPlanWith(t, "low"))
			f.commit("downgrade plan to low")
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})

		t.Run("uncommitted work tree downgrade ignored", func(t *testing.T) {
			t.Parallel()
			// origin/main holds low while HEAD holds high, so reading the
			// uncommitted low file from the work tree instead of HEAD would
			// return NONE value-low and fail this test.
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "low"), "")
			f.write(rrMarkersPlan, markersPlanWith(t, "high"))
			f.commit("upgrade plan to high on branch")
			f.work("step 1")
			f.write(rrMarkersPlan, markersPlanWith(t, "low"))
			assertRun(t, f.run(rrMarkersPlan, "1", f.mb), "RUN\n")
		})

		t.Run("bad arguments and git state", func(t *testing.T) {
			t.Parallel()
			f := loadHRDFixture(t, realContext, markersPlanWith(t, "low"), "")
			c1 := f.work("step 1")

			assertFailureRun(t, f.runDecide([]string{rrMarkersPlan, "1"}), "expected 3 arguments")
			assertFailureRun(t, f.run("README.md", "1", f.mb), "PLAN is not")
			assertFailureRun(t, f.run(rrMarkersPlan, "0", f.mb), "TARGET is neither")
			assertFailureRun(t, f.run(rrMarkersPlan, "1", c1), "not the merge-base")

			f2 := loadHRDFixture(t, realContext, markersPlanWith(t, "low"), "")
			f2.git("update-ref", "-d", "refs/remotes/origin/main")
			assertFailureRun(t, f2.run(rrMarkersPlan, "1", f2.mb), "origin/main names no commit")
		})

		t.Run("plan structure failures", func(t *testing.T) {
			t.Parallel()
			cases := []struct {
				name       string
				plan       string
				target     string
				wantStderr string
			}{
				{"missing target marker", markersPlanWith(t, "low"), "99", "no PR-99 marker"},
				{"two value lines", markersPlanWithTwoValues(t), "1", "more than one place"},
				{"fenced value line", markersPlanWithFencedValue(t), "1", "more than one place"},
				{"unclosed fence in plan", markersPlanWith(t, "low") + "\n```text\nunclosed\n", "1", "more than one place"},
				{"single target on markers plan", markersPlanWith(t, "low"), "single", "more than one place"},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					f := loadHRDFixture(t, realContext, tc.plan, "")
					assertFailureRun(t, f.run(rrMarkersPlan, tc.target, f.mb), tc.wantStderr)
				})
			}

			t.Run("symlinked single plan at HEAD without origin/main plan", func(t *testing.T) {
				t.Parallel()
				f := loadHRDFixture(t, realContext, "", "")
				linkPath := filepath.Join(f.repo, rrSinglePlan)
				if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("target.md", linkPath); err != nil {
					t.Fatal(err)
				}
				f.commit("add symlinked single plan")
				assertFailureRun(t, f.run(rrSinglePlan, "single", f.mb), "PLAN at HEAD is not a regular file")
			})

			t.Run("symlinked plan at origin/main", func(t *testing.T) {
				t.Parallel()
				f := loadHRDFixture(t, realContext, "", "")
				linkPath := filepath.Join(f.repo, rrSinglePlan)
				if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("target.md", linkPath); err != nil {
					t.Fatal(err)
				}
				f.commit("add symlinked plan to origin/main")
				f.mb = f.head()
				f.git("update-ref", "refs/remotes/origin/main", f.mb)
				if err := os.Remove(linkPath); err != nil {
					t.Fatal(err)
				}
				f.write(rrSinglePlan, singlePlanWith(t, "low"))
				f.commit("replace symlink with regular low plan")
				assertFailureRun(t, f.run(rrSinglePlan, "single", f.mb), "PLAN at origin/main is not a regular file")
			})
		})
	})
}
