//go:build test

package devscripts

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
	"github.com/isseis/yt2column/internal/fastimporttest"
	"github.com/isseis/yt2column/internal/snapshottest"
)

// runReviewRecords runs decide's review-records subcommand with args, the
// commit refs/remotes/origin/main names standing for the one the launcher
// resolves, and returns its run. decide reads no environment of its own;
// TestDecideLauncherEnvAndCacheIsolation checks that the caller's environment
// does not reach the launcher.
func (f *gitFixture) runReviewRecords(args []string) scriptRun {
	f.t.Helper()
	return f.runDecideTool(f.originMainOID(), append([]string{"review-records"}, args...), scriptRunOptions{})
}

// The fixture's plans: one with PR markers and one without. Their contents
// are the samples under testdata/review_records/.
const (
	rrMarkersPlan = "docs/tasks/0001_markers/03_implementation_plan.md"
	rrSinglePlan  = "docs/tasks/0002_single/03_implementation_plan.md"
	rrSource      = "src.txt"
)

// rrPlanSample returns the content of a plan sample.
func rrPlanSample(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "review_records", name))
	if err != nil {
		t.Fatalf("read the plan sample %s: %v", name, err)
	}
	return string(data)
}

// Paths from internal/devscripts to the command documents the script tests read.
// They are copies of the paths internal/devguard's guards keep.
const (
	contextPath     = "../../.claude/commands/_context.md"
	localReviewPath = "../../.claude/commands/_lib/local-cli-review.md"
)

// crossCheckReviewPath is the cross-check partial review's procedure, whose
// "Record lines" define the cross-check records the cross-check mode reads.
const crossCheckReviewPath = "../../.claude/commands/_lib/cross-check-review.md"

// recordTableForm returns the form of the record line named line in a
// record-line table of section: the first code span of the second cell of
// the unique row whose first cell is the code span line and whose form holds
// each of placeholders once. It fails t unless exactly one row matches. The
// fixtures write their lines from the forms, so a form a document changes
// and decide does not follow fails the tests.
func recordTableForm(t *testing.T, where, section, line string, placeholders ...string) string {
	t.Helper()
	var matched []string
	var seen []string
	for row := range strings.Lines(section) {
		cells := strings.Split(strings.TrimSpace(row), " | ")
		if len(cells) < 2 || cells[0] != "| `"+line+"`" {
			continue
		}
		form, ok := doctestutil.FirstCodeSpan(cells[1])
		if !ok {
			continue
		}
		seen = append(seen, form)
		allMatch := true
		for _, placeholder := range placeholders {
			if strings.Count(form, placeholder) != 1 {
				allMatch = false
				break
			}
		}
		if allMatch {
			matched = append(matched, form)
		}
	}
	if len(matched) == 1 {
		return matched[0]
	}
	if len(matched) > 1 {
		t.Fatalf("%s has %d `%s` rows matching placeholders %v: %q", where, len(matched), line, placeholders, matched)
	}
	if len(seen) > 0 {
		t.Fatalf("none of the `%s` forms %q in %s holds each of %v once", line, seen, where, placeholders)
	}
	t.Fatalf("%s has no `%s` row with a form", where, line)
	return ""
}

// localReviewStep7 returns step 7 of local-cli-review.md's procedure, whose
// table defines the local CLI review's record lines.
func localReviewStep7(t *testing.T) string {
	t.Helper()
	procedure := doctestutil.RequireSection(t, "local-cli-review.md", doctestutil.ReadDoc(t, localReviewPath), "## Procedure")
	return doctestutil.ProcedureStep(procedure, 7)
}

// seenRangeForm reads the form of the seen-range line from the table of
// local-cli-review.md step 7.
func seenRangeForm(t *testing.T) string {
	t.Helper()
	return recordTableForm(t, "local-cli-review.md step 7", localReviewStep7(t), "Local CLI reviewed:", "<START12>", "<END12>", "(coderabbit)")
}

// rrFixture is one fixture repository: main has two commits (m0, then mb,
// which adds the plans and _context.md when provided), refs/remotes/origin/main
// points at mb, and the branch feature forks from it.
type rrFixture struct {
	*gitFixture
	form       string
	forms      crossCheckForms
	contextDoc string
	m0, mb     string
	mainMerged string
}

// sibling returns a new fixture with f's forms and contextDoc, for a setup
// that checks first that another layout changes the output.
func (f *rrFixture) sibling() *rrFixture {
	f.t.Helper()
	s := newRRFixtureWithContext(f.t, f.form, f.contextDoc)
	s.forms = f.forms
	return s
}

// probe builds a branch with build on a sibling and returns the first line
// the cross-check mode prints for it at launch.
func (f *rrFixture) probe(build func(s *rrFixture)) string {
	f.t.Helper()
	s := f.sibling()
	build(s)
	run := s.runReviewRecords(append([]string{"cross-check"}, rrFable(s, "launch")...))
	first, _, _ := strings.Cut(run.stdout, "\n")
	return first
}

// requireProbe fails the case unless probe prints want, so a case whose
// layout does not change the output by the rule it checks checks nothing.
func (f *rrFixture) requireProbe(want string, build func(s *rrFixture)) {
	f.t.Helper()
	if got := f.probe(build); got != want {
		f.t.Fatalf("the probe layout printed %q, not %q, so the case checks nothing", got, want)
	}
}

func newRRFixture(t *testing.T, form string) *rrFixture {
	t.Helper()
	return newRRFixtureWithContext(t, form, doctestutil.ReadDoc(t, contextPath))
}

// rrBase is the value of an rrFixture's shared state: the two commits of main
// and the last commit timestamp used to build them.
type rrBase struct {
	m0, mb   string
	lastTime int64
}

// rrFixtureKind is the kind of the shared state every rrFixture starts from.
// Its key is the content of _context.md (the plan samples are fixed files of
// the test binary), so the repository is built once per content and copied
// into each case. A copy is the same state a rebuild gives
// (TestFixtureSnapshotsMatchRebuilt).
var rrFixtureKind = snapshottest.NewKind[rrBase]("rrFixture", nil)

// newRRFixtureWithContext returns a fixture repository whose origin/main holds
// contextDoc at .claude/commands/_context.md (omitted when contextDoc is "").
func newRRFixtureWithContext(t *testing.T, form, contextDoc string) *rrFixture {
	t.Helper()
	sn := loadRRBase(t, contextDoc)
	base := sn.Value()
	gf := newGitFixtureFromSnapshot(t, sn)
	gf.initFeatureShadow(base.lastTime, base.mb, base.mb)
	return &rrFixture{
		gitFixture: gf,
		form:       form, contextDoc: contextDoc, m0: base.m0, mb: base.mb, mainMerged: base.mb,
	}
}

// loadRRBase returns the shared state of an rrFixture with contextDoc.
func loadRRBase(t *testing.T, contextDoc string) snapshottest.Snapshot[rrBase] {
	t.Helper()
	return snapshottest.Load(t, snapshotStore, rrFixtureKind, []string{contextDoc}, func(bt *testing.T, dir string) rrBase {
		return buildRRBase(bt, dir, contextDoc)
	})
}

// buildRRBase builds the repository of an rrFixture under dir: main has two
// commits (m0, then mb, which adds the plans and _context.md when provided),
// refs/remotes/origin/main points at mb, and the branch feature forks from it.
//
// Invariant: refs, commit trees, parents, author/committer, messages, index,
// and work tree match legacyBuildRRBase.
func buildRRBase(t *testing.T, dir, contextDoc string) rrBase {
	t.Helper()
	f := newGitFixtureIn(t, dir)
	mbEntries := []fastimporttest.Entry{
		{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(t, "markers.md"))},
		{Path: rrSinglePlan, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(t, "single.md"))},
	}
	if contextDoc != "" {
		mbEntries = append(mbEntries, fastimporttest.Entry{
			Path:    contextDocRepoPath,
			Kind:    fastimporttest.Regular,
			Content: []byte(contextDoc),
		})
	}
	marks := f.fastImport(
		[]fastimporttest.Commit{
			{
				Ref:     "refs/heads/main",
				Mark:    1,
				Message: fastMessage("m0"),
				Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte("m0\n")}},
			},
			{
				Ref:     "refs/heads/main",
				Mark:    2,
				Parents: []fastimporttest.Parent{{Mark: 1}},
				Message: fastMessage("add the plans"),
				Entries: mbEntries,
			},
		},
		[]fastReset{
			{ref: "refs/remotes/origin/main", from: fastimporttest.Parent{Mark: 2}},
			{ref: "refs/heads/feature", from: fastimporttest.Parent{Mark: 2}},
		},
		false,
	)
	f.gitIn(f.repo, "checkout", "-q", "-f", "feature")
	f.initFeatureShadow(f.fastTime, marks[2], marks[2])
	return rrBase{m0: marks[1], mb: marks[2], lastTime: f.fastTime}
}

// work commits a change to the source file with subject and returns the
// commit.
func (f *rrFixture) work(subject string) string {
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

// workPair commits two consecutive source changes in a single fast-import
// stream and returns both commit IDs.
func (f *rrFixture) workPair(first, second string) (string, string) {
	f.t.Helper()
	if !f.onFeature || f.pendingWrites || !f.srcKnown {
		return f.work(first), f.work(second)
	}
	head := f.head()
	c1Content := f.srcContent + first + "\n"
	c2Content := c1Content + second + "\n"
	marks := f.fastImport([]fastimporttest.Commit{
		{
			Ref:     "refs/heads/feature",
			Mark:    1,
			Parents: []fastimporttest.Parent{{OID: head}},
			Message: fastMessage(first),
			Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(c1Content)}},
		},
		{
			Ref:     "refs/heads/feature",
			Mark:    2,
			Parents: []fastimporttest.Parent{{Mark: 1}},
			Message: fastMessage(second),
			Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(c2Content)}},
		},
	}, nil, true)
	f.srcContent = c2Content
	return marks[1], marks[2]
}

// record makes an empty commit whose message is subject and body.
func (f *rrFixture) record(subject string, body ...string) {
	f.t.Helper()
	message := subject
	if len(body) > 0 {
		message += "\n\n" + strings.Join(body, "\n")
	}
	if f.onFeature && !f.pendingWrites {
		f.fastCommit("refs/heads/feature", []fastimporttest.Parent{{OID: f.head()}}, message, nil, true)
		return
	}
	f.syncWorkTree()
	f.gitIn(f.repo, "commit", "-q", "--allow-empty", "-m", message)
	f.invalidateHeadCache()
}

// seen is a seen-range line for start..end reviewed by cli, in the form of
// local-cli-review.md.
func (f *rrFixture) seen(start, end, cli string) string {
	return strings.NewReplacer("<START12>", start[:12], "<END12>", end[:12], "(coderabbit)", "("+cli+")").Replace(f.form)
}

// plan writes the sample to the plan at path and commits it alone.
func (f *rrFixture) plan(path, sample string) {
	f.t.Helper()
	if f.onFeature && !f.pendingWrites {
		f.fastCommit(
			"refs/heads/feature",
			[]fastimporttest.Parent{{OID: f.head()}},
			"update the plan with "+sample,
			[]fastimporttest.Entry{{Path: path, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(f.t, sample))}},
			true,
		)
		return
	}
	f.write(path, rrPlanSample(f.t, sample))
	f.commit("update the plan with " + sample)
}

// merge merges the branch side into the current branch and returns the merge
// commit.
func (f *rrFixture) merge(side string) string {
	f.t.Helper()
	f.syncWorkTree()
	f.srcKnown = false
	f.featurePathsKnown = false
	f.featurePaths = nil
	f.gitIn(f.repo, "merge", "-q", "--no-ff", "--no-edit", side)
	f.invalidateHeadCache()
	return f.head()
}

// side makes a commit on a new branch name forked from base, with a change
// to its own file, comes back to feature, and returns the commit.
func (f *rrFixture) side(name, base string) string {
	f.t.Helper()
	return f.fastCommit(
		"refs/heads/"+name,
		[]fastimporttest.Parent{{OID: base}},
		name,
		[]fastimporttest.Entry{{Path: name + ".txt", Kind: fastimporttest.Regular, Content: []byte(name + "\n")}},
		false,
	)
}

// mainMerge moves origin/main on by a commit adding docs/<name>.md, merges it
// into feature, and returns the merge commit after checking that it is a
// confirmable merge commit: exactly two parents, the first the branch's head
// before the merge (a branch commit or the merge-base), the second the new
// origin/main.
func (f *rrFixture) mainMerge(name string) string {
	f.t.Helper()
	return f.mainMergeFiles(name, map[string]string{"docs/" + name + ".md": name + "\n"})
}

// mainMergeFiles is mainMerge with origin/main's commit, subject name,
// writing files (path to content) instead.
//
// Invariant: next advances refs/remotes/origin/main with files and merge joins
// feature and next with git merge's default commit message, keeping the
// confirmable-merge premise check intact. Fast-import is used only when on
// feature with no pending writes, oldMain is already merged into feature, and
// every path in files is known not to overlap with any path touched on feature
// since oldMain; otherwise real git merge computes the three-way merge tree.
func (f *rrFixture) mainMergeFiles(name string, files map[string]string) string {
	f.t.Helper()
	first := f.head()
	oldMain := f.originMainOID()
	if oldMain == "" {
		oldMain = f.rev("refs/remotes/origin/main")
	}
	var next, merge string
	if f.onFeature && !f.pendingWrites && f.mainMerged != "" && oldMain == f.mainMerged && f.featurePathsDisjoint(files) {
		entries := fastEntriesSorted(files)
		next = f.fastCommit("refs/remotes/origin/main", []fastimporttest.Parent{{OID: oldMain}}, name, entries, false)
		savedPaths, savedKnown := f.featurePaths, f.featurePathsKnown
		merge = f.fastCommit(
			"refs/heads/feature",
			[]fastimporttest.Parent{{OID: first}, {OID: next}},
			"Merge commit '"+next+"' into feature",
			entries,
			true,
		)
		f.featurePaths = savedPaths
		f.featurePathsKnown = savedKnown
		f.mainMerged = next
	} else {
		f.git("switch", "-q", "-d", oldMain)
		for path, content := range files {
			f.write(path, content)
		}
		f.commit(name)
		next = f.head()
		f.git("update-ref", "refs/remotes/origin/main", next)
		f.git("switch", "-q", "feature")
		f.git("merge", "-q", "--no-ff", "--no-edit", next)
		merge = f.head()
		f.mainMerged = ""
	}
	for path := range files {
		if cleanFixturePath(path) == rrSource {
			f.srcKnown = false
			break
		}
	}
	parents := strings.Fields(f.gitRaw("rev-list", "--parents", "-n", "1", merge))
	branch := strings.Fields(f.gitRaw("rev-list", merge, "^refs/remotes/origin/main"))
	base := strings.TrimSpace(f.gitRaw("merge-base", merge, "refs/remotes/origin/main"))
	if len(parents) != 3 || parents[1] != first || parents[2] != next ||
		(!slices.Contains(branch, first) && first != base) {
		f.t.Fatalf("the merge of origin/main %v is not a confirmable merge commit, so the case checks nothing", parents)
	}
	return merge
}

// unconfirmableMerge commits onto feature a merge commit of a shape the
// merge check cannot take the range of, and returns it: "octopus" has three
// parents (the branch, origin/main moved on, and the old origin/main, so
// only the count of parents tells it from a confirmable one); "main-first"
// has origin/main moved on as its first parent and the branch as its
// second. The third shape, a second parent origin/main does not reach, is
// what merge and side make.
func (f *rrFixture) unconfirmableMerge(shape string) string {
	f.t.Helper()
	head := f.head()
	old := f.originMainOID()
	if old == "" {
		old = f.rev("refs/remotes/origin/main")
	}
	if shape == "octopus" && f.onFeature && !f.pendingWrites {
		marks := f.fastImport([]fastimporttest.Commit{
			{
				Ref:     "refs/remotes/origin/main",
				Mark:    1,
				Parents: []fastimporttest.Parent{{OID: old}},
				Message: fastMessage("main moves on"),
			},
			{
				Ref:     "refs/heads/feature",
				Mark:    2,
				Parents: []fastimporttest.Parent{{OID: head}, {Mark: 1}, {OID: old}},
				Message: fastMessage("merge octopus"),
			},
		}, nil, true)
		f.mainMerged = ""
		return marks[2]
	}
	next := strings.TrimSpace(f.git("commit-tree", f.rev(old+"^{tree}"), "-p", old, "-m", "main moves on"))
	f.git("update-ref", "refs/remotes/origin/main", next)
	var parents []string
	switch shape {
	case "octopus":
		parents = []string{"-p", head, "-p", next, "-p", old}
	case "main-first":
		parents = []string{"-p", next, "-p", head}
	default:
		f.t.Fatalf("unknown merge shape %q", shape)
	}
	args := append([]string{"commit-tree", f.rev(head + "^{tree}")}, parents...)
	merge := strings.TrimSpace(f.git(append(args, "-m", "merge "+shape)...))
	f.git("reset", "-q", "--hard", merge)
	f.mainMerged = ""
	return merge
}

// partial is the output for the unseen commits ids: PARTIAL with their
// count, then each as "<12-hex-id> <subject>" in the order git rev-list
// --reverse lists the branch.
func (f *rrFixture) partial(ids ...string) []string {
	f.t.Helper()
	out := []string{"PARTIAL " + strconv.Itoa(len(ids))}
	for c := range strings.FieldsSeq(f.gitRaw("rev-list", "--reverse", "HEAD", "^refs/remotes/origin/main")) {
		if slices.Contains(ids, c) {
			subject := strings.TrimSpace(f.gitRaw("log", "-1", "--format=%s", c))
			out = append(out, c[:12]+" "+subject)
		}
	}
	if len(out) != len(ids)+1 {
		f.t.Fatalf("partial: some of %v are not on the branch", ids)
	}
	return out
}

// rrCase is one coverage or cross-check case: setup builds the branch and
// returns the arguments after the mode; context, when non-nil, supplies the
// _context.md placed on origin/main (empty string omits it); want is the
// expected output, nil when the run must fail with the mode's fail-closed
// output alone and exit 1.
type rrCase struct {
	name    string
	context func(t *testing.T) string
	setup   func(f *rrFixture) []string
	want    func(f *rrFixture) []string
	prep    rrPrep
}

// rrPrep says how a case's setup runs. The zero value shares it: setup makes
// only git commits, so it is built once per test function, mode, and case as
// a snapshot and the case runs on a copy; a setup that runs decide (a probe)
// runs in the case's own fixture instead.
type rrPrep int

const (
	// rrPrepShared builds the setup once as a snapshot and copies it.
	rrPrepShared rrPrep = iota
	// rrPrepInCase runs the setup in the case's own fixture: it runs decide
	// (requireProbe), which a snapshot build does not.
	rrPrepInCase
)

var rrAll = func(*rrFixture) []string { return []string{"ALL"} }

// rrNone returns the arguments for LAST_REVIEWED none, HEAD, and plan when
// it is not "".
func rrNone(f *rrFixture, plan string) []string {
	args := []string{"none", f.head()}
	if plan != "" {
		args = append(args, plan)
	}
	return args
}

// rrSided returns the arguments for LAST_REVIEWED none, HEAD, PLAN (empty
// when plan is ""), and side.
func rrSided(f *rrFixture, plan, side string) []string {
	return []string{"none", f.head(), plan, side}
}

// The model IDs the cases name: one the heavy (cross-check) pattern of the
// real _context.md matches, and one only a light (cross-check-light) pattern
// matches.
const (
	rrHeavyModel = "claude-fable-example"
	rrLightModel = "claude-opus-example"
)

// rrReq is the requirements document the bookkeeping cases write; it is not
// on origin/main, so a branch commit adds it.
const rrReq = "docs/tasks/0001_markers/01_requirements.md"

// bookkept builds the shape of a PR the bookkeeping cases share: a commit
// that adds the requirements sample before and the source change, a
// seen-range line over it, and the commit that writes the sample after.
// Only the last commit is unseen unless it is a bookkeeping commit.
func bookkept(before, after string) func(f *rrFixture) []string {
	return func(f *rrFixture) []string {
		if f.onFeature && !f.pendingWrites && f.srcKnown {
			f.srcContent += "c1\n"
			c1 := f.fastCommit(
				"refs/heads/feature",
				[]fastimporttest.Parent{{OID: f.head()}},
				"c1",
				[]fastimporttest.Entry{
					{Path: rrReq, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(f.t, before))},
					{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)},
				},
				true,
			)
			marks := f.fastImport([]fastimporttest.Commit{
				{
					Ref:     "refs/heads/feature",
					Mark:    1,
					Parents: []fastimporttest.Parent{{OID: c1}},
					Message: fastMessage("record\n\n" + f.seen(f.mb, c1, "coderabbit")),
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    2,
					Parents: []fastimporttest.Parent{{Mark: 1}},
					Message: fastMessage("bookkeeping"),
					Entries: []fastimporttest.Entry{{Path: rrReq, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(f.t, after))}},
				},
			}, nil, true)
			return []string{"none", marks[2]}
		}
		f.write(rrReq, rrPlanSample(f.t, before))
		c1 := f.work("c1")
		f.record("record", f.seen(f.mb, c1, "coderabbit"))
		f.write(rrReq, rrPlanSample(f.t, after))
		f.commit("bookkeeping")
		return rrNone(f, "")
	}
}

// rrLast is the output naming HEAD alone as unseen.
func rrLast(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }

// bookkeepingCases are the coverage cases of the bookkeeping commits. In
// each, the commit under test changes the Status table, which neither an
// empty commit nor a plan checkbox commit does, and no range line holds it,
// so only the bookkeeping rule can see it.
func bookkeepingCases() []rrCase {
	return []rrCase{
		{name: "bookkeeping commit", setup: bookkept("bk-req-draft.md", "bk-req-approved.md"), want: rrAll},
		{name: "bookkeeping marker fill only", setup: bookkept("bk-req-draft.md", "bk-req-filled.md"), want: rrAll},
		{name: "bookkeeping creates the change history", setup: bookkept("bk-req-nohist-draft.md", "bk-req-nohist-approved.md"), want: rrAll},
		{name: "bookkeeping sets Comments to text", setup: bookkept("bk-req-draft.md", "bk-req-comments-text.md"), want: rrLast},
		{name: "bookkeeping sets Reviewer to a non-login", setup: bookkept("bk-req-draft.md", "bk-req-reviewer-text.md"), want: rrLast},
		{name: "bookkeeping sets Review date in another form", setup: bookkept("bk-req-draft.md", "bk-req-date-form.md"), want: rrLast},
		{name: "bookkeeping appends an unfilled approval line", setup: bookkept("bk-req-draft.md", "bk-req-approval-unfilled.md"), want: rrLast},
		// A document with a change history gets an approval line with its approval.
		{name: "bookkeeping approves without an approval line", setup: bookkept("bk-req-draft.md", "bk-req-no-approval-line.md"), want: rrLast},
		// The task directory is not of the task directory form.
		{name: "bookkeeping outside a task directory", setup: func(f *rrFixture) []string {
			const req = "docs/tasks/notes/01_requirements.md"
			f.write(req, rrPlanSample(f.t, "bk-req-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(req, rrPlanSample(f.t, "bk-req-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, "")
		}, want: rrLast},
		// The document's mode changes with its bookkeeping lines.
		{name: "bookkeeping changes the mode", setup: func(f *rrFixture) []string {
			f.write(rrReq, rrPlanSample(f.t, "bk-req-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(rrReq, rrPlanSample(f.t, "bk-req-approved.md"))
			f.git("add", "-A")
			f.git("update-index", "--chmod=+x", rrReq)
			f.git("commit", "-q", "-m", "bookkeeping")
			return rrNone(f, "")
		}, want: rrLast},
		// The document came from origin/main and only a marker fill, itself
		// of the shape, changed it on the branch: neither commit touched it.
		// A content commit between them keeps the fill out of the walk from
		// HEAD, so only the shape of the fill keeps it from touching.
		{name: "bookkeeping after only a marker fill", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.git("switch", "-q", "--detach", "refs/remotes/origin/main")
			f.write(rrReq, rrPlanSample(f.t, "bk-req-draft.md"))
			f.commit("main adds the requirements")
			next := f.head()
			f.git("switch", "-q", "feature")
			f.git("update-ref", "refs/remotes/origin/main", next)
			f.merge(next)
			f.write(rrReq, rrPlanSample(f.t, "bk-req-filled.md"))
			f.commit("fill the PR number")
			fill := f.head()
			c2 := f.work("c2")
			f.record("record", f.seen(fill, c2, "coderabbit"))
			f.write(rrReq, rrPlanSample(f.t, "bk-req-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~3"), f.rev("HEAD")) }},
		// The plan came from origin/main and only the PR record of a plan
		// without PR markers, a plan checkbox commit, changed it on the
		// branch: that commit touched it no more than a review record does.
		{name: "bookkeeping after only a plan checkbox commit", setup: func(f *rrFixture) []string {
			const plan = "docs/tasks/0003_single/03_implementation_plan.md"
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.git("switch", "-q", "--detach", "refs/remotes/origin/main")
			f.write(plan, rrPlanSample(f.t, "bk-single-draft.md"))
			f.commit("main adds the plan")
			next := f.head()
			f.git("switch", "-q", "feature")
			f.git("update-ref", "refs/remotes/origin/main", next)
			f.merge(next)
			f.write(plan, rrPlanSample(f.t, "bk-single-recorded-draft.md"))
			f.commit("record the PR")
			f.write(plan, rrPlanSample(f.t, "bk-single-recorded-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, plan)
		}, want: rrLast},
		// A checkbox line marked outside a PR marker's section.
		{name: "bookkeeping marks a checkbox outside a PR marker", setup: func(f *rrFixture) []string {
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-outside-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-outside-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, rrMarkersPlan)
		}, want: rrLast},
		// The checklist chapter of a plan with PR markers takes only a PR's
		// merged line, as a plan checkbox commit does: a "PR created" line
		// marked there with its URL is not a bookkeeping change.
		{name: "bookkeeping marks PR created in the checklist chapter of a plan with markers", setup: func(f *rrFixture) []string {
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-outside-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-section6-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, rrMarkersPlan)
		}, want: rrLast},
		{name: "bookkeeping marks a PR merged line in the checklist chapter of a plan with markers", setup: func(f *rrFixture) []string {
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-outside-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-section6-merged-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
		{name: "bookkeeping sets another Status", setup: bookkept("bk-req-draft.md", "bk-req-status-other.md"), want: rrLast},
		{name: "bookkeeping edits a change history line", setup: bookkept("bk-req-draft.md", "bk-req-history-edited.md"), want: rrLast},
		{name: "bookkeeping changes the Process row", setup: bookkept("bk-req-draft.md", "bk-req-process.md"), want: rrLast},
		{name: "bookkeeping date without Status", setup: bookkept("bk-req-draft.md", "bk-req-date-only.md"), want: rrLast},
		{name: "bookkeeping approval without Status", setup: bookkept("bk-req-draft.md", "bk-req-append-only.md"), want: rrLast},
		{name: "bookkeeping two approval lines", setup: bookkept("bk-req-draft.md", "bk-req-two-approvals.md"), want: rrLast},
		{name: "bookkeeping created history with a moved line", setup: bookkept("bk-req-nohist-draft.md", "bk-req-nohist-moved.md"), want: rrLast},
		{name: "bookkeeping created history over an old Comments", setup: bookkept("bk-req-nohist-commented.md", "bk-req-nohist-approved.md"), want: rrLast},
		// A document without a change history gets one with its approval.
		{name: "bookkeeping approves without creating the change history", setup: bookkept("bk-req-nohist-draft.md", "bk-req-nohist-nohistory.md"), want: rrLast},
		{name: "bookkeeping clears an old Comments without a change history", setup: bookkept("bk-req-nohist-commented.md", "bk-req-nohist-nohistory.md"), want: rrLast},
		{name: "bookkeeping created history after another line", setup: bookkept("bk-req-nohist-draft.md", "bk-req-nohist-extra-before.md"), want: rrLast},
		{name: "bookkeeping created history with a line after it", setup: bookkept("bk-req-nohist-draft.md", "bk-req-nohist-trailing.md"), want: rrLast},
		{name: "bookkeeping approves another Status", setup: bookkept("bk-req-withdrawn.md", "bk-req-approved.md"), want: rrLast},
		{name: "bookkeeping Reviewer without Status", setup: bookkept("bk-req-draft.md", "bk-req-reviewer-only.md"), want: rrLast},
		{name: "bookkeeping Comments without Status", setup: bookkept("bk-req-draft.md", "bk-req-comments-only.md"), want: rrLast},
		// Of the task directory form, but not under docs/tasks/.
		{name: "bookkeeping outside docs/tasks", setup: func(f *rrFixture) []string {
			const req = "0001_markers/01_requirements.md"
			f.write(req, rrPlanSample(f.t, "bk-req-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(req, rrPlanSample(f.t, "bk-req-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, "")
		}, want: rrLast},
		// One commit approves a document the PR touched and one it did not.
		{name: "bookkeeping of a touched and an untouched document", setup: func(f *rrFixture) []string {
			const arch = "docs/tasks/0001_markers/02_architecture.md"
			f.write(rrReq, rrPlanSample(f.t, "bk-req-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.git("switch", "-q", "--detach", "refs/remotes/origin/main")
			f.write(arch, rrPlanSample(f.t, "bk-req-draft.md"))
			f.commit("main adds the architecture")
			next := f.head()
			f.git("switch", "-q", "feature")
			f.git("update-ref", "refs/remotes/origin/main", next)
			f.merge(next)
			f.write(rrReq, rrPlanSample(f.t, "bk-req-approved.md"))
			f.write(arch, rrPlanSample(f.t, "bk-req-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, "")
		}, want: rrLast},
		// A merge commit after it ends the walk from HEAD.
		{name: "bookkeeping before a merge commit", setup: func(f *rrFixture) []string {
			bookkept("bk-req-draft.md", "bk-req-approved.md")(f)
			f.git("switch", "-q", "--detach", "refs/remotes/origin/main")
			f.write("main.txt", "main\n")
			f.commit("main moves")
			next := f.head()
			f.git("switch", "-q", "feature")
			f.git("update-ref", "refs/remotes/origin/main", next)
			f.merge(next)
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		// The Status row changes as the rule allows, and its line end too.
		{name: "bookkeeping changes a line end", setup: func(f *rrFixture) []string {
			f.write(rrReq, rrPlanSample(f.t, "bk-req-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(rrReq, strings.Replace(rrPlanSample(f.t, "bk-req-approved.md"), "| Status | `approved` |\n", "| Status | `approved` |\r\n", 1))
			f.commit("bookkeeping")
			return rrNone(f, "")
		}, want: rrLast},
		// The appended approval line would join the last line, which has no
		// newline. The line-end check of the kept lines rejects it, as in the
		// case above; the case pins the contract's sentence that the line
		// before what is appended ends with a newline.
		{name: "bookkeeping after a last line without a newline", setup: func(f *rrFixture) []string {
			f.write(rrReq, strings.TrimSuffix(rrPlanSample(f.t, "bk-req-draft.md"), "\n"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(rrReq, strings.TrimSuffix(rrPlanSample(f.t, "bk-req-approved.md"), "\n"))
			f.commit("bookkeeping")
			return rrNone(f, "")
		}, want: rrLast},
		// The other file changes as a task document's bookkeeping would, but
		// it is not one of the three task documents.
		{name: "bookkeeping with another file", setup: func(f *rrFixture) []string {
			const notes = "docs/tasks/0001_markers/04_notes.md"
			f.write(rrReq, rrPlanSample(f.t, "bk-req-draft.md"))
			f.write(notes, rrPlanSample(f.t, "bk-req-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(rrReq, rrPlanSample(f.t, "bk-req-approved.md"))
			f.write(notes, rrPlanSample(f.t, "bk-req-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, "")
		}, want: rrLast},
		// A bookkeeping shape followed by a content commit is not at the end.
		{name: "bookkeeping before a content commit", setup: func(f *rrFixture) []string {
			bookkept("bk-req-draft.md", "bk-req-approved.md")(f)
			f.work("c2")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1"), f.rev("HEAD")) }},
		// An empty commit after it keeps it at the end.
		{name: "bookkeeping before an empty commit", setup: func(f *rrFixture) []string {
			bookkept("bk-req-draft.md", "bk-req-approved.md")(f)
			f.record("note")
			return rrNone(f, "")
		}, want: rrAll},
		// The document came from origin/main through a merge, so no
		// single-parent branch commit touched it.
		{name: "bookkeeping of a document the PR did not touch", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.git("switch", "-q", "--detach", "refs/remotes/origin/main")
			f.write(rrReq, rrPlanSample(f.t, "bk-req-draft.md"))
			f.commit("main adds the requirements")
			next := f.head()
			f.git("switch", "-q", "feature")
			f.git("update-ref", "refs/remotes/origin/main", next)
			f.merge(next)
			f.write(rrReq, rrPlanSample(f.t, "bk-req-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, "")
		}, want: rrLast},
		// The plan's Status table and a PR progress checkbox in one commit;
		// the checkbox is read only with PLAN.
		{name: "bookkeeping of the plan with a checkbox", setup: func(f *rrFixture) []string {
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
		{name: "bookkeeping of the plan with a checkbox without PLAN", setup: func(f *rrFixture) []string {
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-draft.md"))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-approved.md"))
			f.commit("bookkeeping")
			return rrNone(f, "")
		}, want: rrLast},
		// Two bookkeeping commits in a row at the end.
		{name: "two bookkeeping commits", setup: func(f *rrFixture) []string {
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-draft.md"))
			bookkept("bk-req-draft.md", "bk-req-approved.md")(f)
			f.write(rrMarkersPlan, rrPlanSample(f.t, "bk-plan-approved.md"))
			f.commit("bookkeeping of the plan")
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
	}
}

// rrSubmodule commits a submodule sub at m0 with the .gitmodules gitmodules,
// records the commit as seen, and commits a move of sub to mb, checking that
// plain git with the fixture's settings shows no change in the move.
func rrSubmodule(f *rrFixture, gitmodules string) {
	f.t.Helper()
	f.write(".gitmodules", gitmodules)
	f.git("add", ".gitmodules")
	f.git("update-index", "--add", "--cacheinfo", "160000,"+f.m0+",sub")
	f.git("commit", "-q", "-m", "add sub")
	f.record("record", f.seen(f.mb, f.head(), "coderabbit"))
	f.git("update-index", "--cacheinfo", "160000,"+f.mb+",sub")
	f.git("commit", "-q", "-m", "move sub")
	if f.git("diff-tree", "--no-commit-id", "-r", "HEAD~1", "HEAD") != "" {
		f.t.Fatal("plain git shows the move of sub, so the case checks nothing")
	}
}

func coverageCases() []rrCase {
	// unseenAfterSeen is a branch whose first commit a seen-range line covers
	// and whose last commit nothing covers.
	unseenAfterSeen := func(f *rrFixture) []string {
		c1 := f.work("c1")
		f.record("record", f.seen(f.mb, c1, "coderabbit"))
		f.work("c2")
		return rrNone(f, "")
	}
	return []rrCase{
		// The commits judged.
		{name: "no commits", setup: func(f *rrFixture) []string { return rrNone(f, "") }, want: rrAll},
		// coverage reads the cross-check patterns from origin/main's
		// _context.md, so without it the judgment fails, even when only a
		// seen-range line is on the branch.
		{name: "without _context.md", context: func(*testing.T) string { return "" }, setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			return rrNone(f, "")
		}},
		// A Harness model mapping table without a cross-check-light pattern
		// fails it too: the patterns cannot be read.
		{name: "_context.md without cross-check-light patterns", context: func(t *testing.T) string {
			return replaceMappingSection(t, doctestutil.ReadDoc(t, contextPath), mappingValidTableWithout(t, "cross-check-light"))
		}, setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			return rrNone(f, "")
		}},
		{name: "unseen commit", setup: func(f *rrFixture) []string {
			f.work("c1")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "seen by coderabbit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			return rrNone(f, "")
		}, want: rrAll},
		{name: "codex reviewer", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "codex"))
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "reviewer case mismatch", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record",
				f.seen(f.mb, c1, "CodeRabbit"),
				f.seen(f.mb, c1, "CODERABBIT"))
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "reviewer with extra whitespace", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			trailing := f.seen(f.mb, c1, "coderabbit") + " "
			msg := "record\n\n" + strings.Join([]string{
				f.seen(f.mb, c1, " coderabbit"),
				f.seen(f.mb, c1, "coderabbit "),
				trailing,
			}, "\n") + "\n"
			// Use --cleanup=verbatim so git does not strip the trailing space
			// from the commit object before decide reads it.
			f.git("commit", "-q", "--allow-empty", "--cleanup=verbatim", "-m", msg)
			if !strings.Contains(f.git("cat-file", "commit", f.head()), trailing+"\n") {
				f.t.Fatal("trailing space was stripped from commit object, so the case checks nothing")
			}
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "codex line alongside valid coderabbit line in same commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record",
				f.seen(f.mb, c1, "codex"),
				f.seen(f.mb, c1, "coderabbit"))
			return rrNone(f, "")
		}, want: rrAll},
		{name: "codex line alongside valid coderabbit line on same branch", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			// Commit coderabbit first and codex second so newest-first branch
			// iteration visits the codex commit before the valid coderabbit commit.
			f.record("coderabbit record", f.seen(f.mb, c1, "coderabbit"))
			f.record("codex record", f.seen(f.mb, c1, "codex"))
			return rrNone(f, "")
		}, want: rrAll},
		{name: "partial overlap between coderabbit and codex ranges", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			c2 := f.work("c2")
			f.record("record",
				f.seen(f.mb, c2, "codex"),
				f.seen(f.mb, c1, "coderabbit"))
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "commit after the seen range", setup: unseenAfterSeen, want: func(f *rrFixture) []string {
			return f.partial(f.rev("HEAD"))
		}},
		{name: "LAST_REVIEWED limits the commits judged", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			c2 := f.work("c2")
			f.record("record", f.seen(c1, c2, "coderabbit"))
			return []string{c1, f.head()}
		}, want: rrAll},
		{name: "LAST_REVIEWED is HEAD", setup: func(f *rrFixture) []string {
			f.work("c1")
			return []string{f.head(), f.head()}
		}, want: rrAll},
		// A rewritten history cannot be judged, even when the commits after
		// the fork are seen.
		{name: "LAST_REVIEWED is not an ancestor of HEAD", setup: func(f *rrFixture) []string {
			other := f.side("other", f.mb)
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			return []string{other, f.head()}
		}},
		// HEAD went back behind LAST_REVIEWED: LAST_REVIEWED..HEAD is empty,
		// yet what the PR review saw is not what is merged.
		{name: "HEAD behind LAST_REVIEWED", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			back := f.head()
			f.work("c2")
			return []string{f.head(), back}
		}},
		{name: "empty commit", setup: func(f *rrFixture) []string {
			f.record("empty")
			return rrNone(f, "")
		}, want: rrAll},
		// A replace ref makes c1 read as an empty commit to plain git.
		{name: "replace ref", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			tree := f.rev(f.mb + "^{tree}")
			empty := strings.TrimSpace(f.git("commit-tree", tree, "-p", f.mb, "-m", "c1"))
			f.git("replace", c1, empty)
			if strings.TrimSpace(f.git("diff-tree", "--no-commit-id", "-r", f.mb, c1)) != "" {
				f.t.Fatal("the replace ref does not hide c1's change from plain git, so the case checks nothing")
			}
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		// The branch's .gitmodules asks git to ignore the submodule, which
		// hides a move of its commit from plain git.
		{name: "submodule ignored by .gitmodules", setup: func(f *rrFixture) []string {
			rrSubmodule(f, "[submodule \"sub\"]\n\tpath = sub\n\turl = ./sub\n\tignore = all\n")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "submodule ignored by the configuration", setup: func(f *rrFixture) []string {
			f.git("config", "submodule.sub.ignore", "all")
			rrSubmodule(f, "[submodule \"sub\"]\n\tpath = sub\n\turl = ./sub\n")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		// A merge commit inside a counted range is seen.
		{name: "merge commit inside a seen range", setup: func(f *rrFixture) []string {
			f.side("side", f.mb)
			merge := f.merge("side")
			f.record("record", f.seen(f.mb, merge, "coderabbit"))
			return rrNone(f, "")
		}, want: rrAll},
		{name: "not run lines do not cancel a seen range", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record",
				"Local CLI review: not run "+f.mb[:12]+".."+c1[:12]+" (coderabbit: other)",
				f.seen(f.mb, c1, "coderabbit"))
			return rrNone(f, "")
		}, want: rrAll},
		{name: "not run line alone", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", "Local CLI review: not run "+f.mb[:12]+".."+c1[:12]+" (coderabbit: other)")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		// The checks of a seen-range line.
		{name: "indented and quoted lines", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", "  "+f.seen(f.mb, c1, "coderabbit"), "see "+f.seen(f.mb, c1, "coderabbit"))
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "text after the form", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit")+" and more")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "START outside the branch", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.m0, c1, "coderabbit"))
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		// START is not an ancestor of END, yet END..START would cover c1.
		{name: "START not an ancestor of END", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			s1 := f.side("side", f.mb)
			f.merge("side")
			f.record("record", f.seen(s1, c1, "coderabbit"))
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string {
			return f.partial(f.rev("HEAD~2"), f.rev("HEAD~1^2"), f.rev("HEAD~1"))
		}},
		// END is on a side branch that is merged only after the line.
		{name: "END not an ancestor of the line's commit", setup: func(f *rrFixture) []string {
			s1 := f.side("side", f.mb)
			f.record("record", f.seen(f.mb, s1, "coderabbit"))
			f.merge("side")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD^2"), f.rev("HEAD")) }},
		// A branch whose name is c1's abbreviation points at origin/main;
		// resolving the name would make the line cover c1 and c2.
		{name: "abbreviation that is also a branch name", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			c2 := f.work("c2")
			f.git("branch", c1[:12], f.mb)
			f.record("record", f.seen(c1, c2, "coderabbit"))
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~2"), f.rev("HEAD~1")) }},
		// A line on origin/main is not read; the END checks back this up,
		// since a commit origin/main reaches cannot have a branch commit as
		// an ancestor.
		{name: "line on origin/main", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			tree := f.rev(f.mb + "^{tree}")
			onMain := strings.TrimSpace(f.git("commit-tree", tree, "-p", f.mb, "-m", "main record\n\n"+f.seen(f.mb, c1, "coderabbit")))
			f.git("update-ref", "refs/remotes/origin/main", onMain)
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		// The shape of PR #987: a merge of origin/main moves the merge-base
		// past the line's START. The widened START check reads the line, so
		// c1 is seen; the merge commit, outside the range, is one coverage
		// does not ask about (git merges it into its own tree, and main
		// changes no document), so it is not judged.
		{name: "seen range from the old merge-base before a merge", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.mainMerge("m2")
			return rrNone(f, "")
		}, want: rrAll},
		// One seen-range line over the whole branch sees the commits of the
		// earlier phase groups, which no record of their own covers.
		{name: "branch-wide seen range over earlier phase groups", setup: func(f *rrFixture) []string {
			head := f.head()
			s1 := f.srcContent + "group 1\n"
			s2 := s1 + "group 2\n"
			marks := f.fastImport([]fastimporttest.Commit{
				{
					Ref:     "refs/heads/feature",
					Mark:    1,
					Parents: []fastimporttest.Parent{{OID: head}},
					Message: fastMessage("group 1"),
					Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(s1)}},
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    2,
					Parents: []fastimporttest.Parent{{Mark: 1}},
					Message: fastMessage("implementation record\n\nImplementation model: x"),
				},
				{
					Ref:     "refs/heads/feature",
					Mark:    3,
					Parents: []fastimporttest.Parent{{Mark: 2}},
					Message: fastMessage("group 2"),
					Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(s2)}},
				},
			}, nil, true)
			f.srcContent = s2
			rec := f.fastCommit("refs/heads/feature", []fastimporttest.Parent{{OID: marks[3]}}, "record\n\n"+f.seen(f.mb, marks[3], "coderabbit"), nil, true)
			return []string{"none", rec}
		}, want: rrAll},
		// The cross-check records coverage counts, by SIDE.
		{name: "heavy run record at heavy", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, rrHeavyModel))
			return rrSided(f, "", "heavy")
		}, want: rrAll},
		{name: "legacy Fable run record at heavy", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.fableRunModel(f.mb, c1, rrHeavyModel))
			return rrSided(f, "", "heavy")
		}, want: rrAll},
		{name: "light run record at heavy", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, rrLightModel))
			return rrSided(f, "", "heavy")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "light run record at light", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, rrLightModel))
			return rrSided(f, rrMarkersPlan, "light")
		}, want: rrAll},
		// A run record of a model no cross-check pattern matches counts at
		// neither side.
		{name: "run record of another model at light", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, "gemini-4-neon-high"))
			return rrSided(f, "", "light")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		// Without SIDE, coverage judges by the heavy side.
		{name: "light run record without SIDE", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, rrLightModel))
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "heavy run record without SIDE", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, rrHeavyModel))
			return rrNone(f, "")
		}, want: rrAll},
		{name: "no-target record with a heavy model at heavy", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRunModel(f.mb, c1, "no-target", rrHeavyModel, true))
			return rrSided(f, "", "heavy")
		}, want: rrAll},
		{name: "no-target record with a light model at heavy", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRunModel(f.mb, c1, "no-target", rrLightModel, true))
			return rrSided(f, "", "heavy")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "no-target record without a model at heavy", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRun(f.mb, c1, "no-target", true))
			return rrSided(f, "", "heavy")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		{name: "no-target record without a model at light", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRun(f.mb, c1, "no-target", false))
			return rrSided(f, "", "light")
		}, want: rrAll},
		{name: "no-target record with a light model at light", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRunModel(f.mb, c1, "no-target", rrLightModel, true))
			return rrSided(f, "", "light")
		}, want: rrAll},
		// A not-run record of another reason saw nothing.
		{name: "not-run record of another reason at light", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record",
				f.crossCheckNotRun(f.mb, c1, "unavailable", true),
				f.fableNotRun(f.mb, c1, "timeout", false))
			return rrSided(f, "", "light")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		// The fix-range lines declare fixes; no review saw them.
		{name: "fix-range lines do not count", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record",
				f.crossCheckFixes(f.mb, c1),
				f.mergeGateFixes(f.mb, c1),
				f.localFixesAfterAttempt(f.mb, c1))
			return rrSided(f, "", "light")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		// The range a local CLI review did not see lies inside a later
		// cross-check run record's range.
		{name: "local not-run range inside a cross-check run range", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("cli record", f.localNotRun(f.mb, c1))
			f.work("c2")
			f.record("record", f.crossCheckRun(f.mb, f.head(), rrHeavyModel))
			return rrSided(f, "", "heavy")
		}, want: rrAll},
		// A cross-check record's range passes the same checks as a
		// seen-range line: coverage must run it through checkedRange.
		{name: "cross-check record with START outside the branch", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.m0, c1, rrHeavyModel))
			return rrSided(f, "", "heavy")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
		// A record written before a merge of origin/main still counts; the
		// merge commit after it is not asked about, so it is not judged.
		{name: "cross-check record before a merge", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, rrHeavyModel))
			f.mainMerge("m2")
			return rrSided(f, "", "heavy")
		}, want: rrAll},
		// The merge commits coverage asks about after a seen range: one whose
		// tree is not git's merge of its parents, and one whose main side
		// changes a document a PR-changed file names. Each is unseen.
		{name: "asked merge with a resolution of its own", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.mainMerge("m2")
			f.amendMerge()
			return rrNone(f, "")
		}, want: rrLast},
		{name: "asked merge whose main side changes a document the PR names", setup: func(f *rrFixture) []string {
			f.write("notes.txt", "see ADR-0042\n")
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.adrMerge()
			return rrNone(f, "")
		}, want: rrLast},
		// A merge commit coverage cannot confirm is unseen: one whose merge
		// git would run a configured driver for, and one of three parents.
		{name: "unconfirmable merge refused by merge.default", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.mainMerge("m2")
			f.git("config", "merge.default", "union")
			return rrNone(f, "")
		}, want: rrLast},
		{name: "unconfirmable merge of three parents", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.unconfirmableMerge("octopus")
			return rrNone(f, "")
		}, want: rrLast},
		// A clean merge whose merge-reference fails (a PR-changed text file
		// over the size cap) is unconfirmable, not a merge without places.
		{name: "unconfirmable merge whose merge-reference fails", setup: func(f *rrFixture) []string {
			f.write("big.txt", refSized(refLimitBytes+1, -1))
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.adrMerge()
			return rrNone(f, "")
		}, want: rrLast},
		{name: "merge commit inside a cross-check range", setup: func(f *rrFixture) []string {
			f.side("side", f.mb)
			merge := f.merge("side")
			f.record("record", f.crossCheckRun(f.mb, merge, rrHeavyModel))
			return rrSided(f, "", "heavy")
		}, want: rrAll},
		// The plan checkbox commits.
		{name: "green gate confirmed in a marker section", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-greengate.md")
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
		{name: "green gate text reworded", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-greengate-reworded.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "PR created in a marker section", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-created.md")
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
		// runpr.md marks these two boxes in its pre-merge commit, together
		// with the checklist chapter's line, after the escalation has run;
		// the case checks the marking rule, and that commit stays unseen.
		{name: "PR merged and next branch in a marker section", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-created.md")
			f.plan(rrMarkersPlan, "markers-merged.md")
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
		{name: "next branch not applicable", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-skipped.md")
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
		{name: "single-PR record added", setup: func(f *rrFixture) []string {
			f.plan(rrSinglePlan, "single-recorded.md")
			return rrNone(f, rrSinglePlan)
		}, want: rrAll},
		{name: "single-PR record merged", setup: func(f *rrFixture) []string {
			f.plan(rrSinglePlan, "single-recorded.md")
			f.plan(rrSinglePlan, "single-merged.md")
			return rrNone(f, rrSinglePlan)
		}, want: rrAll},
		{name: "PLAN not passed", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-created.md")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "PLAN names another task's plan", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-created.md")
			return rrNone(f, "docs/tasks/0009_missing/03_implementation_plan.md")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "checkbox in a code fence", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-fenced.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "checkbox in the checklist chapter of a plan with markers", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-section6.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		// runpr.md's PRE_MERGE also marks the PR's line of the checklist
		// chapter; only that mark, with the rest of the line kept, is one.
		{name: "PR merged line in the checklist chapter of a plan with markers", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-section6-merged.md")
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
		{name: "PR merged line reworded in the checklist chapter", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-section6-merged-reworded.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "PR merged line with another checklist chapter change", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-section6-merged-mixed.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "checkbox in another chapter", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-other-chapter.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "checkbox text reworded", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-reworded.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "next branch text reworded", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-next-reworded.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "list prefix changed", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-prefix-changed.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "single-PR record with a URL of another site", setup: func(f *rrFixture) []string {
			f.plan(rrSinglePlan, "single-recorded-bad-url.md")
			return rrNone(f, rrSinglePlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "single-PR record with another second line", setup: func(f *rrFixture) []string {
			f.plan(rrSinglePlan, "single-recorded-wrong-second.md")
			return rrNone(f, rrSinglePlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "single-PR record of three lines", setup: func(f *rrFixture) []string {
			f.plan(rrSinglePlan, "single-recorded-three.md")
			return rrNone(f, rrSinglePlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "single-PR record and another line", setup: func(f *rrFixture) []string {
			f.plan(rrSinglePlan, "single-recorded-and-more.md")
			return rrNone(f, rrSinglePlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "URL of another site", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-bad-url.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		// A plan with CRLF line ends is read like one with LF ends, as the
		// Opus review's decision reads it.
		{name: "CRLF plan", setup: func(f *rrFixture) []string {
			crlf := func(sample string) string {
				return strings.ReplaceAll(rrPlanSample(f.t, sample), "\n", "\r\n")
			}
			f.write(rrMarkersPlan, crlf("markers.md"))
			f.commit("CRLF plan")
			f.record("record", f.seen(f.mb, f.head(), "coderabbit"))
			f.write(rrMarkersPlan, crlf("markers-created.md"))
			f.commit("CRLF checkbox")
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
		// A checkbox commit that also turns every line end into CRLF.
		{name: "checkbox and line ends", setup: func(f *rrFixture) []string {
			f.write(rrMarkersPlan, strings.ReplaceAll(rrPlanSample(f.t, "markers-created.md"), "\n", "\r\n"))
			f.commit("checkbox and CRLF")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		// The lines read the same with or without the final newline, so no
		// checkbox changes: a change must mark one.
		{name: "final newline only", setup: func(f *rrFixture) []string {
			f.write(rrMarkersPlan, strings.TrimSuffix(rrPlanSample(f.t, "markers.md"), "\n"))
			f.commit("drop the final newline")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "checkbox and another line", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-created-other.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "checkbox and another file", setup: func(f *rrFixture) []string {
			f.write(rrMarkersPlan, rrPlanSample(f.t, "markers-created.md"))
			f.write(rrSource, "m0\nchanged\n")
			f.commit("checkbox and source")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "unclosed fence", setup: func(f *rrFixture) []string {
			f.plan(rrMarkersPlan, "markers-unclosed.md")
			f.record("record", f.seen(f.mb, f.head(), "coderabbit"))
			f.plan(rrMarkersPlan, "markers-unclosed-created.md")
			return rrNone(f, rrMarkersPlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "single-PR record in another chapter", setup: func(f *rrFixture) []string {
			f.plan(rrSinglePlan, "single-recorded-section7.md")
			return rrNone(f, rrSinglePlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "single-PR record unchecked", setup: func(f *rrFixture) []string {
			f.plan(rrSinglePlan, "single-recorded-unchecked.md")
			return rrNone(f, rrSinglePlan)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		// A plan the branch marks binary, or gives a diff driver, is read the
		// same: decide reads blobs, not diffs.
		{name: "attributes of the branch", setup: func(f *rrFixture) []string {
			f.write(".gitattributes", "*.md binary\n")
			f.commit("attributes")
			f.record("record", f.seen(f.mb, f.head(), "coderabbit"))
			f.plan(rrMarkersPlan, "markers-created.md")
			if !strings.Contains(f.git("diff", "HEAD~1", "HEAD"), "Binary") {
				f.t.Fatal("the attributes do not make plain git show the plan as binary, so the case checks nothing")
			}
			return rrNone(f, rrMarkersPlan)
		}, want: rrAll},
		// The inputs and the failures.
		{name: "LAST_REVIEWED of another form", setup: func(f *rrFixture) []string {
			return []string{"HEAD", f.head()}
		}},
		{name: "HEAD of another form", setup: func(*rrFixture) []string {
			return []string{"none", "HEAD"}
		}},
		{name: "HEAD abbreviated", setup: func(f *rrFixture) []string {
			return []string{"none", f.head()[:12]}
		}},
		{name: "HEAD names no commit", setup: func(*rrFixture) []string {
			return []string{"none", strings.Repeat("0", 40)}
		}},
		{name: "LAST_REVIEWED names no commit", setup: func(f *rrFixture) []string {
			return []string{strings.Repeat("0", 40), f.head()}
		}},
		// A tree or a blob as HEAD also stops git merge-base later; a tag
		// of a commit is stopped only by the check of HEAD's object type,
		// since git peels it everywhere else.
		{name: "HEAD names a tree", setup: func(f *rrFixture) []string {
			return []string{"none", f.rev("HEAD^{tree}")}
		}},
		{name: "HEAD names a blob", setup: func(f *rrFixture) []string {
			return []string{"none", f.rev("HEAD:" + rrSource)}
		}},
		{name: "HEAD names a tag of a commit", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.git("tag", "-a", "-m", "tag", "head-tag", "HEAD")
			return []string{"none", f.rev("refs/tags/head-tag")}
		}},
		{name: "LAST_REVIEWED names a tag of a commit", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.git("tag", "-a", "-m", "tag", "last-tag", "HEAD")
			f.work("c2")
			return []string{f.rev("refs/tags/last-tag"), f.head()}
		}},
		{name: "PLAN of another form", setup: func(f *rrFixture) []string {
			return rrNone(f, "../"+rrMarkersPlan)
		}},
		{name: "too many arguments", setup: func(f *rrFixture) []string {
			return append(rrNone(f, rrMarkersPlan), "extra")
		}},
		{name: "five arguments", setup: func(f *rrFixture) []string {
			return append(rrSided(f, rrMarkersPlan, "heavy"), "extra")
		}},
		{name: "SIDE of another form", setup: func(f *rrFixture) []string {
			return rrSided(f, rrMarkersPlan, "Heavy")
		}},
		{name: "empty SIDE", setup: func(f *rrFixture) []string {
			return rrSided(f, rrMarkersPlan, "")
		}},
		{name: "too few arguments", setup: func(*rrFixture) []string { return []string{"none"} }},
		{name: "no origin/main", setup: func(f *rrFixture) []string {
			f.git("update-ref", "-d", "refs/remotes/origin/main")
			return rrNone(f, "")
		}},
		{name: "origin/main names a tree", setup: func(f *rrFixture) []string {
			f.git("update-ref", "refs/remotes/origin/main", f.rev(f.mb+"^{tree}"))
			return rrNone(f, "")
		}},
	}
}

// rrConfigScenario is a git setting a user could have that changes what
// plain git prints, with the plain git command whose output it changes.
type rrConfigScenario struct {
	name   string
	config [2]string
	plain  []string
}

func rrConfigScenarios() []rrConfigScenario {
	diffLast := []string{"diff", "HEAD~1", "HEAD"}
	return []rrConfigScenario{
		{name: "diff.noprefix", config: [2]string{"diff.noprefix", "true"}, plain: diffLast},
		{name: "color.diff", config: [2]string{"color.diff", "always"}, plain: diffLast},
		{name: "diff.external", config: [2]string{"diff.external", "true"}, plain: diffLast},
		{name: "core.abbrev", config: [2]string{"core.abbrev", "20"}, plain: []string{"log", "-1", "--format=%h"}},
		{name: "diff.relative", config: [2]string{"diff.relative", "true"}, plain: []string{"-C", "docs", "diff", "--name-only", "HEAD~4", "HEAD~3"}},
		{name: "diff driver", config: [2]string{"diff.upper.textconv", "tr a-z A-Z <"}, plain: []string{"diff", "HEAD~4", "HEAD~3"}},
		{name: "i18n.logOutputEncoding", config: [2]string{"i18n.logOutputEncoding", "ISO-8859-1"}, plain: []string{"log", "-1", "--format=%s"}},
		{name: "core.quotePath", config: [2]string{"core.quotePath", "false"}, plain: []string{"diff", "--name-only", "HEAD~1", "HEAD"}},
	}
}

// rrConfigBranch builds the branch the configuration scenarios run on: a
// plan checkbox commit, a seen commit, and an unseen commit whose file name
// and subject are not ASCII (so core.quotePath and i18n.logOutputEncoding
// change plain git's output).
//
// Invariant: commits, messages, author/committer, index, and work tree match
// legacyRRConfigBranch.
func rrConfigBranch(f *rrFixture) []string {
	if !f.srcKnown {
		f.syncWorkTree()
		data, err := os.ReadFile(filepath.Join(f.repo, rrSource))
		if err != nil {
			f.t.Fatal(err)
		}
		f.srcContent = string(data)
		f.srcKnown = true
	}
	// The attribute names a driver only the diff driver scenario defines.
	attrOID := f.fastCommit(
		"refs/heads/feature",
		[]fastimporttest.Parent{{OID: f.head()}},
		"attributes",
		[]fastimporttest.Entry{{Path: ".gitattributes", Kind: fastimporttest.Regular, Content: []byte("*.md diff=upper\n")}},
		true,
	)
	f.srcContent += "c1\n"
	mid := f.fastImport([]fastimporttest.Commit{
		{
			Ref:     "refs/heads/feature",
			Mark:    1,
			Parents: []fastimporttest.Parent{{OID: attrOID}},
			Message: fastMessage("record\n\n" + f.seen(f.mb, attrOID, "coderabbit")),
		},
		{
			Ref:     "refs/heads/feature",
			Mark:    2,
			Parents: []fastimporttest.Parent{{Mark: 1}},
			Message: fastMessage("update the plan with markers-created.md"),
			Entries: []fastimporttest.Entry{{Path: rrMarkersPlan, Kind: fastimporttest.Regular, Content: []byte(rrPlanSample(f.t, "markers-created.md"))}},
		},
		{
			Ref:     "refs/heads/feature",
			Mark:    3,
			Parents: []fastimporttest.Parent{{Mark: 2}},
			Message: fastMessage("c1"),
			Entries: []fastimporttest.Entry{{Path: rrSource, Kind: fastimporttest.Regular, Content: []byte(f.srcContent)}},
		},
	}, nil, true)
	tail := f.fastImport([]fastimporttest.Commit{
		{
			Ref:     "refs/heads/feature",
			Mark:    1,
			Parents: []fastimporttest.Parent{{OID: mid[3]}},
			Message: fastMessage("record\n\n" + f.seen(f.mb, mid[3], "coderabbit")),
		},
		{
			Ref:     "refs/heads/feature",
			Mark:    2,
			Parents: []fastimporttest.Parent{{Mark: 1}},
			Message: fastMessage("unseen caf\u00e9"),
			Entries: []fastimporttest.Entry{{Path: "caf\u00e9.txt", Kind: fastimporttest.Regular, Content: []byte("x\n")}},
		},
	}, nil, true)
	f.syncWorkTree()
	return []string{"none", tail[2], rrMarkersPlan}
}

// rrConfigGroup is the shared state of one group of configuration scenarios:
// the branch the build made, the arguments it returned, the commits of the
// fixture it started from, and the fixture metadata (cached refs and lazy
// fast-import state) observed at the end of the build. The repository is
// under "state/repo" of the snapshot's directory.
type rrConfigGroup struct {
	args              []string
	m0, mb            string
	head              string
	originMain        string
	mainMerged        string
	fastTime          int64
	workTreeDirty     bool
	pendingWrites     bool
	onFeature         bool
	srcContent        string
	srcKnown          bool
	featurePaths      map[string]struct{}
	featurePathsKnown bool
}

func snapshotConfigGroup(f *rrFixture, args []string) rrConfigGroup {
	g := rrConfigGroup{
		args:              args,
		m0:                f.m0,
		mb:                f.mb,
		mainMerged:        f.mainMerged,
		fastTime:          f.fastTime,
		workTreeDirty:     f.workTreeDirty,
		pendingWrites:     f.pendingWrites,
		onFeature:         f.onFeature,
		srcContent:        f.srcContent,
		srcKnown:          f.srcKnown,
		featurePaths:      maps.Clone(f.featurePaths),
		featurePathsKnown: f.featurePathsKnown,
	}
	if f.cachedHeadOK {
		g.head = f.cachedHead
	}
	if f.cachedOriginMainOK {
		g.originMain = f.cachedOriginMain
	}
	return g
}

func applyConfigGroupState(gf *gitFixture, g rrConfigGroup) {
	gf.fastTime = g.fastTime
	gf.workTreeDirty = g.workTreeDirty
	gf.pendingWrites = g.pendingWrites
	gf.onFeature = g.onFeature
	gf.srcContent = g.srcContent
	gf.srcKnown = g.srcKnown
	gf.featurePaths = maps.Clone(g.featurePaths)
	gf.featurePathsKnown = g.featurePathsKnown
	gf.setCachedRefs(g.head, g.originMain)
}

func cloneConfigGroup(g rrConfigGroup) rrConfigGroup {
	g.args = slices.Clone(g.args)
	g.featurePaths = maps.Clone(g.featurePaths)
	return g
}

// rrConfigGroupKind is the kind of the group branches. Decide is not run
// while one is built (the build only makes commits).
var rrConfigGroupKind = snapshottest.NewKind("rrConfigBranch", cloneConfigGroup)

// rrBeforeRunKind is the kind of the runs without a setting: what decide
// printed and returned on a group's branch, run once per group.
var rrBeforeRunKind = snapshottest.NewKind[scriptRun]("rrConfigBeforeRun", nil)

// loadRRConfigGroup returns the shared branch of the group groupKey names,
// built by build over a copy of the rrFixture state with contextDoc.
func loadRRConfigGroup(t *testing.T, groupKey []string, form string, forms crossCheckForms, contextDoc string,
	build func(*rrFixture) []string,
) snapshottest.Snapshot[rrConfigGroup] {
	t.Helper()
	return snapshottest.Load(t, snapshotStore, rrConfigGroupKind, groupKey, func(bt *testing.T, dir string) rrConfigGroup {
		f := newRRBuildFixture(bt, dir, form, forms, contextDoc)
		args := build(f)
		return snapshotConfigGroup(f, args)
	})
}

// newRRBuildFixture returns the fixture a shared state is built on: a copy of
// the rrFixture state with contextDoc under "state" of dir, with the builder's
// own HOME and TMPDIR.
func newRRBuildFixture(bt *testing.T, dir, form string, forms crossCheckForms, contextDoc string) *rrFixture {
	bt.Helper()
	bs := loadRRBase(bt, contextDoc)
	stateDir := filepath.Join(dir, "state")
	bs.CopyTo(bt, stateDir)
	b := bs.Value()
	gf := &gitFixture{
		t: bt, home: bt.TempDir(), tmp: bt.TempDir(), repo: filepath.Join(stateDir, "repo"),
	}
	gf.initFeatureShadow(b.lastTime, b.mb, b.mb)
	return &rrFixture{
		gitFixture: gf,
		form:       form, forms: forms, contextDoc: contextDoc, m0: b.m0, mb: b.mb, mainMerged: b.mb,
	}
}

// rrFixtureOverGroup returns a fixture of t over a copy of the group branch.
func rrFixtureOverGroup(t *testing.T, sn snapshottest.Snapshot[rrConfigGroup], form string, forms crossCheckForms, contextDoc string) *rrFixture {
	t.Helper()
	g := sn.Value()
	gf := newGitFixtureFromSnapshotAt(t, sn, "state/repo")
	applyConfigGroupState(gf, g)
	return &rrFixture{
		gitFixture: gf,
		form:       form, forms: forms, contextDoc: contextDoc, m0: g.m0, mb: g.mb, mainMerged: g.mainMerged,
	}
}

// checkConfigScenarios runs mode on the branch build makes, in a fixture
// started from the real _context.md, without and with each git configuration
// scenario in each scope, and checks that the setting changes plain git's
// output but not decide's. base is the start of the output without the
// setting; a branch on which decide prints another output fails the
// scenario, so a branch that no longer exercises the reading does not pass
// with nothing compared.
//
// The branch is built once per group and copied into each scenario. The run
// without a setting is made once per group on a copy of the branch; each
// scenario compares its own run with it.
func checkConfigScenarios(t *testing.T, name string, form string, forms crossCheckForms,
	mode string, build func(*rrFixture) []string, base func(*rrFixture) string,
) {
	t.Helper()
	contextDoc := doctestutil.ReadDoc(t, contextPath)
	top, _, _ := strings.Cut(t.Name(), "/")
	groupKey := []string{top, name, mode}
	// The branch is requested here, before the scenarios start, so a scenario
	// never holds a parallel slot while it waits for it.
	group := loadRRConfigGroup(t, groupKey, form, forms, contextDoc, build)
	for _, scope := range []string{"repository", "global"} {
		for _, s := range rrConfigScenarios() {
			t.Run(name+"/"+scope+"/"+s.name, func(t *testing.T) {
				t.Parallel()
				want := snapshottest.Load(t, snapshotStore, rrBeforeRunKind, groupKey,
					func(bt *testing.T, dir string) scriptRun {
						f := rrFixtureOverGroupAt(bt, group, dir, form, forms, contextDoc)
						args := append([]string{mode}, group.Value().args...)
						want := f.runReviewRecords(args)
						if prefix := base(f); want.code != 0 || !strings.HasPrefix(want.stdout, prefix) {
							bt.Fatalf("without a setting decide did not print %q, so the scenarios of %s checks nothing: %v", prefix, name, want)
						}
						return want
					}).Value()
				f := rrFixtureOverGroup(t, group, form, forms, contextDoc)
				args := append([]string{mode}, group.Value().args...)
				plainBefore := f.git(s.plain...)
				file := filepath.Join(f.repo, ".git", "config")
				if scope == "global" {
					file = filepath.Join(f.home, ".gitconfig")
				}
				f.git("config", "--file", file, s.config[0], s.config[1])
				if after := f.git(s.plain...); after == plainBefore {
					t.Fatalf("%s does not change plain git's output %q, so the scenario checks nothing", s.name, plainBefore)
				}
				if got := f.runReviewRecords(args); got != want {
					t.Errorf("with %s set decide printed %v, without it %v", s.name, got, want)
				}
			})
		}
	}
}

// rrFixtureOverGroupAt is rrFixtureOverGroup for a build: the copy is made
// under dir, which the snapshot being built keeps, and runs git as bt.
func rrFixtureOverGroupAt(bt *testing.T, sn snapshottest.Snapshot[rrConfigGroup], dir, form string, forms crossCheckForms, contextDoc string) *rrFixture {
	bt.Helper()
	copyDir := filepath.Join(dir, "state")
	sn.CopyTo(bt, copyDir)
	g := sn.Value()
	gf := &gitFixture{t: bt, home: bt.TempDir(), tmp: bt.TempDir(), repo: filepath.Join(copyDir, "state", "repo")}
	applyConfigGroupState(gf, g)
	return &rrFixture{
		gitFixture: gf,
		form:       form, forms: forms, contextDoc: contextDoc, m0: g.m0, mb: g.mb, mainMerged: g.mainMerged,
	}
}

// runRRCases executes every case in cases under mode, checking
// fail-closed output failOut (exit 1 with diagnostic) when want is nil and
// exact stdout (exit 0) otherwise.
func runRRCases(t *testing.T, mode, failOut, form string, forms crossCheckForms, cases []rrCase) {
	t.Helper()
	seen := make(map[string]struct{}, len(cases))
	for _, c := range cases {
		// Two cases with one name would share one prepared state, and the
		// later one would pass without its own setup being checked.
		if _, dup := seen[c.name]; dup {
			t.Fatalf("two cases are named %q", c.name)
		}
		seen[c.name] = struct{}{}
	}
	top, _, _ := strings.Cut(t.Name(), "/")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			contextDoc := doctestutil.ReadDoc(t, contextPath)
			if c.context != nil {
				contextDoc = c.context(t)
			}
			var f *rrFixture
			var setupArgs []string
			switch c.prep {
			case rrPrepInCase:
				f = newRRFixtureWithContext(t, form, contextDoc)
				f.forms = forms
				setupArgs = c.setup(f)
			case rrPrepShared:
				sn := loadRRCase(t, []string{top, mode, c.name, contextDoc}, c, form, forms, contextDoc)
				f = rrFixtureOverGroup(t, sn, form, forms, contextDoc)
				setupArgs = sn.Value().args
			default:
				t.Fatalf("case %q has an unknown preparation kind %d", c.name, c.prep)
			}
			args := append([]string{mode}, setupArgs...)
			run := f.runReviewRecords(args)
			// The mode removes the temporary object directory of its merge
			// computation before it ends, whatever its result.
			if left, err := os.ReadDir(f.tmp); err != nil || len(left) != 0 {
				t.Errorf("TMPDIR after the run holds %v (read error %v), want nothing", left, err)
			}
			if c.want == nil {
				if run.code != 1 || run.stdout != failOut || run.stderr == "" {
					t.Errorf("got %v, want exit 1, output %q alone, and a diagnostic", run, failOut)
				}
				return
			}
			want := strings.Join(c.want(f), "\n") + "\n"
			if run.code != 0 || run.stdout != want {
				t.Errorf("got %v, want output %q and exit 0", run, want)
			}
		})
	}
}

// loadRRCase returns the shared prepared state of the case c: a copy of the
// rrFixture state with contextDoc on which c.setup ran once.
func loadRRCase(t *testing.T, key []string, c rrCase, form string, forms crossCheckForms, contextDoc string) snapshottest.Snapshot[rrConfigGroup] {
	t.Helper()
	return snapshottest.Load(t, snapshotStore, rrCaseKind, key, func(bt *testing.T, dir string) rrConfigGroup {
		bf := newRRBuildFixture(bt, dir, form, forms, contextDoc)
		args := c.setup(bf)
		return snapshotConfigGroup(bf, args)
	})
}

// rrCaseKind is the kind of the prepared state of a shared case; it reuses
// rrConfigGroup's shape (the arguments setup returned and the fixture's
// commits).
var rrCaseKind = snapshottest.NewKind("rrCase", cloneConfigGroup)

// patternOverlapCase is a _context.md whose heavy (cross-check) and light
// (cross-check-light) patterns either can match one model ID (overlap) or
// cannot.
type patternOverlapCase struct {
	name    string
	ctx     string
	overlap bool
}

// patternOverlapCases returns the real _context.md and tables built from
// mappingValidTable by changing the heavy Antigravity row into a launched
// row with a given pattern, so that pattern is the only one that can meet
// the light patterns claude-opus-* and claude-opus-5-5-high. The literal
// pair also makes the Claude Code light pattern a literal, so the
// literal-to-literal check alone can find it. The accepted cases are the
// bounds of matches_pattern: an empty suffix, a 49-character suffix, and
// prefixes whose lengths differ by more than 47.
func patternOverlapCases(t *testing.T, realContext string) []patternOverlapCase {
	t.Helper()
	const heavyRow = "| `Antigravity` | `cross-check` | `none` | `fable` | `-` |"
	const lightRow = "| `Claude Code` | `cross-check-light` | `agent` | `opus` | `claude-opus-*` |"
	heavy := func(pattern string) string {
		return replaceContextRow(t, mappingValidTable, heavyRow,
			"| `Antigravity` | `cross-check` | `swarm` | `m` | `"+pattern+"` |")
	}
	table := func(s string) string { return replaceMappingSection(t, realContext, s) }
	// literal makes every light pattern a literal, so a heavy pattern can
	// meet one only through the literal checks.
	literal := func(heavyPattern string) string {
		return replaceContextRow(t, heavy(heavyPattern), lightRow,
			"| `Claude Code` | `cross-check-light` | `agent` | `opus` | `claude-opus-5-5` |")
	}
	// shorterHeavy meets claude-opus-* through a heavy prefix shorter than
	// the light one; the Antigravity light literal is moved out of its way.
	shorterHeavy := replaceContextRow(t, heavy("claude-o*"),
		"| `Antigravity` | `cross-check-light` | `swarm` | `claude-opus-5-5-high` | `claude-opus-5-5-high` |",
		"| `Antigravity` | `cross-check-light` | `swarm` | `gemini-x` | `gemini-x` |")
	return []patternOverlapCase{
		// The plan's explicit control that the real table is accepted.
		{"real _context.md accepted", realContext, false},
		{"shorter heavy prefix overlap", table(shorterHeavy), true},
		{"prefix and prefix overlap", table(heavy("claude-opus-x*")), true},
		{"prefixes 47 characters apart overlap", table(heavy("claude-opus-" + strings.Repeat("a", 47) + "*")), true},
		{"prefixes 48 characters apart accepted", table(heavy("claude-opus-" + strings.Repeat("a", 48) + "*")), false},
		{"literal and prefix overlap", table(heavy("claude-opus-5-5-medium")), true},
		{"literal equal to a prefix's stem accepted", table(heavy("claude-opus-")), false},
		{"literal with a 49-character suffix accepted", table(heavy("claude-opus-" + strings.Repeat("a", 49))), false},
		{"literal and literal overlap", table(literal("claude-opus-5-5-high")), true},
		{"prefix and literal overlap", table(literal("claude-opus-5-5-*")), true},
	}
}

// checkOverlapRun checks a cross-check run on an overlap case: an
// overlapping table fails closed with the overlap diagnostic and MISSING,
// and any other table is judged as usual. The diagnostic is matched as a
// substring because every failure prints the same MISSING line, so only
// stderr tells this check from an earlier one.
func checkOverlapRun(t *testing.T, run scriptRun, tc patternOverlapCase) {
	t.Helper()
	const accepted, failed = "VALID\n", "MISSING\n"
	if tc.overlap {
		if run.code != 1 || run.stdout != failed || !strings.Contains(run.stderr, "can match one model ID") {
			t.Errorf("got %v, want exit 1, stdout %q, stderr naming the overlap", run, failed)
		}
		return
	}
	if run.code != 0 || run.stdout != accepted || run.stderr != "" {
		t.Errorf("got %v, want exit 0, stdout %q, empty stderr", run, accepted)
	}
}

// TestReviewRecordsCoverage runs decide's review-records coverage mode on
// fixture repositories: the commits judged, the checks of a seen-range line,
// the plan checkbox commits, the failures, and that the caller's git
// configuration changes nothing (TestDecideLauncherEnvAndCacheIsolation
// checks that the caller's environment does not reach decide).
//
// Some guards back each other, so breaking one alone fails no case: reading
// lines only
// from origin/main..HEAD (END must be a branch commit and an ancestor of
// the line's commit), the check that END is a branch commit (a range whose
// END origin/main reaches covers no branch commit), resolving a prefix only
// as an ID (the ref check rejects a prefix a ref is named after), the check
// that PLAN is given (the changed path must equal it), and the check that
// END is not the line's own commit (a message cannot name its own commit).
//
// Most configuration scenarios and the attributes case guard the reading
// through plumbing commands, which no such setting reaches today: they fail
// only when decide starts reading through a porcelain diff. Only
// core.abbrev and i18n.logOutputEncoding reach a command decide runs (git
// log for the listed subjects).
func TestReviewRecordsCoverage(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is not on PATH: %v", err)
	}
	form := seenRangeForm(t)
	runRRCases(t, "coverage", "PARTIAL\n", form, readCrossCheckForms(t), append(coverageCases(), bookkeepingCases()...))
	checkConfigScenarios(t, "git config", form, crossCheckForms{},
		"coverage", rrConfigBranch, func(*rrFixture) string { return "PARTIAL 1\n" })
}

// unreviewedOverrides are the outputs of the reused coverage cases that
// unreviewed judges differently: unreviewed judges every merge commit, a
// merge commit coverage does not ask about included.
var unreviewedOverrides = map[string]func(*rrFixture) []string{
	"seen range from the old merge-base before a merge": rrLast,
}

// unreviewedCases are the cases of the unreviewed mode beyond the coverage
// cases it reuses. Their setups return the arguments of unreviewed.
func unreviewedCases() []rrCase {
	head := func(f *rrFixture) []string { return []string{f.head()} }
	return []rrCase{
		// The cross-check records coverage counts at either side are not
		// read: unreviewed lists the commits only the local CLI review's
		// lines did not see.
		{name: "cross-check records do not count", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, rrHeavyModel))
			c2 := f.work("c2")
			f.record("record", f.crossCheckNotRunModel(c1, c2, "no-target", rrHeavyModel, true))
			return head(f)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~3"), f.rev("HEAD~1")) }},
		// unreviewed lists a bookkeeping commit, which coverage counts.
		{name: "bookkeeping commit is listed", setup: func(f *rrFixture) []string {
			bookkept("bk-req-draft.md", "bk-req-approved.md")(f)
			return head(f)
		}, want: rrLast},
		// unreviewed does not read origin/main's _context.md.
		{name: "without _context.md", context: func(*testing.T) string { return "" }, setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			return head(f)
		}, want: rrAll},
		// A line from the old merge-base whose END is after the merge holds
		// main's commits, so it is not read.
		{name: "seen range from the old merge-base ending after a merge", setup: func(f *rrFixture) []string {
			f.work("c1")
			merge := f.mainMerge("m2")
			f.record("record", f.seen(f.mb, merge, "coderabbit"))
			return head(f)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1^1"), f.rev("HEAD~1")) }},
		// The checkpoint mark, which makes the fable mode cover what follows
		// it, does not make unreviewed count the merge and the fix after it
		// as seen; the mark itself is an empty commit.
		{name: "merge after the checkpoint mark", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.record("mark", f.forms.checkpoint)
			f.mainMerge("m2")
			f.work("checks fix")
			return head(f)
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1"), f.rev("HEAD")) }},
		// The standalone path's fix, which its local CLI review saw.
		{name: "fix seen by the standalone path's review", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			r := f.head()
			fix := f.work("fable fix")
			f.record("record", f.seen(r, fix, "coderabbit"))
			return head(f)
		}, want: rrAll},
		// A commit that changes README.en.md alone and a CHECKS fix are
		// listed when no CLI saw them.
		{name: "README.en.md and a CHECKS fix after the record", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.readme("one\n")
			f.work("checks fix")
			return []string{f.head(), rrMarkersPlan}
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1"), f.rev("HEAD")) }},
	}
}

// TestReviewRecordsUnreviewed runs decide's review-records unreviewed mode.
// It reuses the small set of coverage cases that exercise unreviewed's
// own differences and argument checks (dropping the leading "none" argument),
// plus unreviewedCases for the unreviewed-specific behaviors. The shared
// reading of the seen-range lines and of the branch, and the git-config
// guarantees, are verified by TestReviewRecordsCoverage.
func TestReviewRecordsUnreviewed(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)
	forms := readCrossCheckForms(t)
	reused := map[string]struct{}{
		"merge commit inside a seen range":                  {},
		"seen range from the old merge-base before a merge": {},
		"START outside the branch":                          {},
		"HEAD of another form":                              {},
		"PLAN of another form":                              {},
		"too many arguments":                                {},
	}
	var cases []rrCase
	usedOverrides := map[string]struct{}{}
	usedReused := map[string]struct{}{}
	for _, c := range coverageCases() {
		if _, ok := reused[c.name]; !ok {
			continue
		}
		usedReused[c.name] = struct{}{}
		if want, ok := unreviewedOverrides[c.name]; ok {
			c.want = want
			usedOverrides[c.name] = struct{}{}
		}
		setup := c.setup
		c.setup = func(f *rrFixture) []string {
			args := setup(f)
			if len(args) == 0 || args[0] != "none" {
				f.t.Fatalf("reused case %q returned args %v without leading \"none\"", c.name, args)
			}
			return args[1:]
		}
		cases = append(cases, c)
	}
	for name := range reused {
		if _, ok := usedReused[name]; !ok {
			t.Fatalf("unreviewed reused list names %q, which is no coverage case", name)
		}
	}
	for name := range unreviewedOverrides {
		if _, ok := usedOverrides[name]; !ok {
			t.Fatalf("unreviewedOverrides names %q, which is not in the reused coverage cases", name)
		}
	}
	cases = append(cases, unreviewedCases()...)
	runRRCases(t, "unreviewed", "PARTIAL\n", form, forms, cases)
}

// TestReviewRecordsMode checks that a mode other than coverage, unreviewed,
// cross-check, its compatibility alias fable, review-range, cli-attempts,
// and cross-check-fixes fails with no output, so a caller reads it as the
// failure of its mode.
func TestReviewRecordsMode(t *testing.T) {
	t.Parallel()
	for _, mode := range [][]string{nil, {"Coverage"}, {"Unreviewed"}, {"Cross-check"}, {"Fable"}, {"Review-range"}, {"Cli-attempts"}, {"Cross-check-fixes"}, {"Merge-reference"}, {"Merge-gate"}} {
		f := newRRFixture(t, "")
		run := f.runReviewRecords(mode)
		if run.code != 1 || run.stdout != "" || run.stderr == "" {
			t.Errorf("mode %q: got %v, want exit 1, no output, and a diagnostic", mode, run)
		}
	}
}

// crossCheckForms are the record line forms the cross-check, cli-attempts,
// and cross-check-fixes modes read, from the documents that define them: the
// cross-check records, the fix-range lines, the checkpoint mark, the handoff
// mark, and the merge check records of cross-check-review.md's "Record
// lines", and the not-run and attempt-started lines of local-cli-review.md
// step 7. The legacy Fable lines older branches wrote are made from them by
// legacyFable.
type crossCheckForms struct {
	run, notRun, checkpoint, handoff, crossCheckFixes, mergeGateFixes string
	mergeGate                                                         string
	localNotRun, localFixesAfterAttempt, attemptStarted               string
	mergeRun, mergeNotRun                                             string
}

func readCrossCheckForms(t *testing.T) crossCheckForms {
	t.Helper()
	records := doctestutil.RequireSection(t, "cross-check-review.md", doctestutil.ReadDoc(t, crossCheckReviewPath), "## Record lines")
	where := "cross-check-review.md \"Record lines\""
	step7 := localReviewStep7(t)
	return crossCheckForms{
		run: recordTableForm(t, where, records, "Cross-check review: run",
			"<START12>", "<END12>", "<model-id>", "<seconds>", "<tokens>"),
		notRun: recordTableForm(t, where, records, "Cross-check review: not run",
			"<START12>", "<END12>", "<reason>", "[; model <model-id>]", "[; <seconds>s, tokens <tokens>]"),
		checkpoint: recordTableForm(t, where, records, "Cross-check review: checkpoint"),
		handoff:    recordTableForm(t, where, records, "Cross-check review: handoff"),
		mergeGate:  recordTableForm(t, where, records, "Cross-check review: merge-gate"),
		crossCheckFixes: recordTableForm(t, where, records, "Cross-check fixes:",
			"<START12>", "<END12>"),
		mergeGateFixes: recordTableForm(t, where, records, "Merge gate fixes:",
			"<START12>", "<END12>"),
		localNotRun: recordTableForm(t, "local-cli-review.md step 7", step7, "Local CLI review: not run",
			"<START12>", "<END12>", "(coderabbit: <kind>)"),
		localFixesAfterAttempt: recordTableForm(t, "local-cli-review.md step 7", step7, "Local CLI review: not run",
			"<START12>", "<END12>", "(fixes after the attempt)"),
		attemptStarted: recordTableForm(t, "local-cli-review.md step 7", step7, "Local CLI review: attempt started"),
		mergeRun: recordTableForm(t, where, records, "Merge check: run",
			"<MERGE>", "<model-id>", "<seconds>", "<tokens>"),
		mergeNotRun: recordTableForm(t, where, records, "Merge check: not run",
			"<MERGE>", "<reason>", "[; <seconds>s, tokens <tokens>]"),
	}
}

// mergeRun is a merge check run record naming the commit merge with the
// default Claude Code high model, every count and the cost filled in.
func (f *rrFixture) mergeRun(merge string) string {
	return f.mergeRunModel(merge, "claude-opus-example")
}

// mergeRunModel is a merge check run record naming merge with model.
func (f *rrFixture) mergeRunModel(merge, model string) string {
	return strings.NewReplacer("<MERGE>", merge, "<model-id>", model, "<n>", "0", "<seconds>", "90", "<tokens>", "1234").
		Replace(f.forms.mergeRun)
}

// mergeNotRun is a merge check not-run record naming the commit merge with
// reason, without the cost.
func (f *rrFixture) mergeNotRun(merge, reason string) string {
	return strings.NewReplacer("<MERGE>", merge, "<reason>", reason, "[; <seconds>s, tokens <tokens>]", "").
		Replace(f.forms.mergeNotRun)
}

// rrRange replaces the range placeholders of form with start and end.
func rrRange(form, start, end string) string {
	return strings.NewReplacer("<START12>", start[:12], "<END12>", end[:12]).Replace(form)
}

// legacyFable turns a cross-check record line into the legacy Fable line of
// the same meaning older branches wrote.
func legacyFable(line string) string {
	return strings.Replace(line, "Cross-check review:", "Fable review:", 1)
}

// fableRun is a legacy Fable run record for start..end, every count and the
// cost filled in.
func (f *rrFixture) fableRun(start, end string) string {
	return f.fableRunModel(start, end, "claude-fable-example")
}

// fableRunModel is a legacy Fable run record for start..end with model.
func (f *rrFixture) fableRunModel(start, end, model string) string {
	return legacyFable(f.crossCheckRun(start, end, model))
}

// crossCheckRun is a new Cross-check run record for start..end with model.
func (f *rrFixture) crossCheckRun(start, end, model string) string {
	return strings.NewReplacer("<model-id>", model, "<n>", "1", "<seconds>", "120", "<tokens>", "4567").
		Replace(rrRange(f.forms.run, start, end))
}

// fableNotRun is a legacy Fable not-run record for start..end with reason,
// with the cost when withCost is true and without it otherwise.
func (f *rrFixture) fableNotRun(start, end, reason string, withCost bool) string {
	return legacyFable(f.crossCheckNotRun(start, end, reason, withCost))
}

// crossCheckNotRun is a new Cross-check not-run record for start..end with
// reason (without model), with the cost when withCost is true and without it
// otherwise.
func (f *rrFixture) crossCheckNotRun(start, end, reason string, withCost bool) string {
	return f.crossCheckNotRunModel(start, end, reason, "", withCost)
}

// crossCheckNotRunModel is a new Cross-check not-run record for start..end
// with reason, optional model, and optional cost, built from the table form.
func (f *rrFixture) crossCheckNotRunModel(start, end, reason, model string, withCost bool) string {
	line := strings.Replace(rrRange(f.forms.notRun, start, end), "<reason>", reason, 1)
	if model != "" {
		line = strings.Replace(line, "[; model <model-id>]", "; model "+model, 1)
	} else {
		line = strings.Replace(line, "[; model <model-id>]", "", 1)
	}
	if withCost {
		line = strings.Replace(line, "[; <seconds>s, tokens <tokens>]", "; 75s, tokens unknown", 1)
	} else {
		line = strings.Replace(line, "[; <seconds>s, tokens <tokens>]", "", 1)
	}
	return line
}

// crossCheckFixes is a Cross-check fixes range line for start..end.
func (f *rrFixture) crossCheckFixes(start, end string) string {
	return rrRange(f.forms.crossCheckFixes, start, end)
}

// mergeGateFixes is a Merge gate fixes range line for start..end.
func (f *rrFixture) mergeGateFixes(start, end string) string {
	return rrRange(f.forms.mergeGateFixes, start, end)
}

// fableCheckpoint is the legacy Fable checkpoint mark line.
func (f *rrFixture) fableCheckpoint() string {
	return legacyFable(f.forms.checkpoint)
}

// localNotRun is a local CLI review not-run line for start..end with kind
// "other".
func (f *rrFixture) localNotRun(start, end string) string {
	return f.localNotRunKind(start, end, "other")
}

// localNotRunKind is a local CLI review not-run line for start..end with the
// given failure kind.
func (f *rrFixture) localNotRunKind(start, end, kind string) string {
	return strings.ReplaceAll(rrRange(f.forms.localNotRun, start, end), "<kind>", kind)
}

// localFixesAfterAttempt is a local CLI review fixes-after-the-attempt line
// for start..end.
func (f *rrFixture) localFixesAfterAttempt(start, end string) string {
	return rrRange(f.forms.localFixesAfterAttempt, start, end)
}

// readme commits a change to README.en.md alone.
func (f *rrFixture) readme(content string) {
	f.t.Helper()
	if f.onFeature && !f.pendingWrites {
		f.fastCommit(
			"refs/heads/feature",
			[]fastimporttest.Parent{{OID: f.head()}},
			"sync README.en.md",
			[]fastimporttest.Entry{{Path: "README.en.md", Kind: fastimporttest.Regular, Content: []byte(content)}},
			true,
		)
		return
	}
	f.write("README.en.md", content)
	f.commit("sync README.en.md")
}

// rrFable returns the fable mode's arguments for entry, HEAD, and the
// fixture's plan with PR markers.
func rrFable(f *rrFixture, entry string) []string {
	return []string{entry, f.head(), rrMarkersPlan}
}

// rrValid is the output of a valid record.
var rrValid = func(*rrFixture) []string { return []string{"VALID"} }

// rrMissing returns the output MISSING from the commit name resolves to.
func rrMissing(name string) func(f *rrFixture) []string {
	return func(f *rrFixture) []string { return []string{"MISSING " + f.rev(name)} }
}

// crossCheckCases are the cross-check mode's cases; a case whose setup does
// not pass an entry runs at launch.
func crossCheckCases() []rrCase {
	launch := func(f *rrFixture) []string { return rrFable(f, "launch") }
	// recorded adds one work commit c1 and a run record of merge-base..c1
	// in the empty commit after it.
	recorded := func(f *rrFixture) {
		c1 := f.work("c1")
		f.record("record", f.fableRun(f.mb, c1))
	}
	// sided returns the arguments at launch with the side argument.
	sided := func(f *rrFixture, side string) []string { return append(rrFable(f, "launch"), side) }
	// recordRun adds one work commit c1 and a run record of merge-base..c1
	// by model.
	recordRun := func(f *rrFixture, model string) {
		c1 := f.work("c1")
		f.record("record", f.crossCheckRun(f.mb, c1, model))
	}
	missingMB := func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }
	// unseenAfterRecord adds a work commit after a valid record.
	unseenAfterRecord := func(f *rrFixture) []string {
		recorded(f)
		f.work("c2")
		return launch(f)
	}
	return []rrCase{
		// The record (both new Cross-check and legacy Fable prefixes, and
		// both Claude Code and Antigravity cross-check model IDs).
		{name: "no commits", setup: launch, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		{name: "no record", setup: func(f *rrFixture) []string {
			f.work("c1")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		{name: "legacy Fable run record", setup: func(f *rrFixture) []string {
			recorded(f)
			return launch(f)
		}, want: rrValid},
		{name: "new Cross-check run record with Antigravity model", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-opus-5-5-medium"))
			return launch(f)
		}, want: rrValid},
		{name: "not run record with its cost", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.fableNotRun(f.mb, c1, "timeout", true))
			return launch(f)
		}, want: rrValid},
		{name: "not run record without a cost", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.fableNotRun(f.mb, c1, "agent-cannot-call", false))
			return launch(f)
		}, want: rrValid},
		{name: "new Cross-check not run with wrong-model", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRun(f.mb, c1, "wrong-model", true))
			return launch(f)
		}, want: rrValid},
		{name: "new Cross-check not run with legacy not-fable", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRun(f.mb, c1, "not-fable", false))
			return launch(f)
		}, want: rrValid},
		{name: "not run record of another reason", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.fableNotRun(f.mb, c1, "busy", false))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		// no-target not-run lines: new form with model, legacy Fable prefix
		// with model, old forms with and without cost, and malformed variants.
		{name: "no-target not run with model", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRunModel(f.mb, c1, "no-target", "claude-fable-example", true))
			return launch(f)
		}, want: rrValid},
		{name: "legacy Fable no-target not run with model", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", legacyFable(f.crossCheckNotRunModel(f.mb, c1, "no-target", "claude-fable-example", true)))
			return launch(f)
		}, want: rrValid},
		{name: "old no-target not run with cost", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRun(f.mb, c1, "no-target", true))
			return launch(f)
		}, want: rrValid},
		{name: "old no-target not run without cost", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRun(f.mb, c1, "no-target", false))
			return launch(f)
		}, want: rrValid},
		{name: "no-target not run with malformed model field rejected", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record",
				f.crossCheckNotRunModel(f.mb, c1, "no-target", "claude-fable-example", false),
				strings.Replace(f.crossCheckNotRunModel(f.mb, c1, "no-target", "x", true), "; model x;", "; model ;", 1),
				f.crossCheckNotRunModel(f.mb, c1, "no-target", "bad id", true),
				f.crossCheckNotRunModel(f.mb, c1, "no-target", "bad,id", true),
				f.crossCheckNotRunModel(f.mb, c1, "no-target", "bad(id", true),
				f.crossCheckNotRunModel(f.mb, c1, "no-target", "bad)id", true),
				f.crossCheckNotRunModel(f.mb, c1, "timeout", "claude-fable-example", true),
				strings.Replace(f.crossCheckNotRun(f.mb, c1, "no-target", true), ")", "; model claude-fable-example)", 1))
			return launch(f)
		}, want: missingMB},
		{name: "work after the record", setup: unseenAfterRecord, want: rrMissing("HEAD~1")},
		{name: "indented and quoted records", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", "  "+f.fableRun(f.mb, c1), "see "+f.fableRun(f.mb, c1))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		{name: "checkpoint mark alone", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.record("mark", f.forms.checkpoint)
			return rrFable(f, "checkpoint")
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		// The handoff mark is not a record: a branch that stopped for the
		// handoff and was run again without /crosscheck stops again.
		{name: "handoff mark alone at launch", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.record("handoff", f.forms.handoff)
			return sided(f, "heavy")
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		{name: "handoff mark alone at the checkpoint", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.record("handoff", f.forms.handoff)
			return []string{"checkpoint", f.head(), rrMarkersPlan, "heavy"}
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		// After /crosscheck: its fix and record commit follow the handoff
		// mark, the run again leaves the checkpoint mark, and a CHECKS fix
		// after that mark does not invalidate the record. It is the run
		// again after the handoff: what it adds to the rule-3 cases is a
		// record whose END is the handoff mark.
		{name: "handoff, crosscheck, checkpoint mark, and a fix", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.record("handoff", f.forms.handoff)
			mark := f.head()
			fix := f.work("crosscheck fix")
			f.record("record", f.crossCheckRun(f.mb, mark, "claude-fable-example"), f.seen(mark, fix, "coderabbit"))
			f.record("mark", f.forms.checkpoint)
			f.work("checks fix")
			return []string{"checkpoint", f.head(), rrMarkersPlan, "heavy"}
		}, want: rrValid},
		// A record whose range fails the checks is ignored. START m0 is a
		// commit origin/main reaches, but the range holds mb, which
		// origin/main reaches too, so the widened START check fails as well.
		{name: "record with START outside the branch", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.fableRun(f.m0, c1))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		{name: "record naming its own commit's descendant", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			c2 := f.work("c2")
			f.git("reset", "-q", "--hard", c1)
			f.record("record", f.fableRun(f.mb, c2))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		// The last record decides, in either order.
		{name: "last of two records valid", setup: func(f *rrFixture) []string {
			recorded(f)
			r1 := f.head()
			c2 := f.work("c2")
			f.record("record", f.fableRun(r1, c2))
			return launch(f)
		}, want: rrValid},
		{name: "last of two records invalid", setup: func(f *rrFixture) []string {
			recorded(f)
			r1 := f.head()
			c2 := f.work("c2")
			f.record("record", f.fableRun(r1, c2))
			f.work("c3")
			return launch(f)
		}, want: rrMissing("HEAD~1")},
		{name: "last record covers less than an earlier one", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			c2 := f.work("c2")
			f.record("record", f.fableRun(f.mb, c2))
			f.record("record", f.fableRun(f.mb, c1))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.rev("HEAD~3")} }},
		// The fixes of the same run.
		{name: "fix inside a seen range of the record's commit", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "coderabbit"))
			return launch(f)
		}, want: rrValid},
		{name: "fix inside a not-run line of the record's commit", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.fableRun(f.mb, c1), f.localNotRun(c1, fix))
			return launch(f)
		}, want: rrValid},
		{name: "fix inside a fixes-after-the-attempt line of the record's commit", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"), f.localFixesAfterAttempt(c1, fix))
			return launch(f)
		}, want: rrValid},
		{name: "fix inside a Cross-check fixes line of the record's commit", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"), f.crossCheckFixes(c1, fix))
			return launch(f)
		}, want: rrValid},
		{name: "fix inside a Cross-check fixes line before a merge", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"), f.crossCheckFixes(f.mb, fix))
			f.mainMerge("m2")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		{name: "fix inside a Merge gate fixes line of the record's commit rejected", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"), f.mergeGateFixes(c1, fix))
			return launch(f)
		}, want: rrMissing("HEAD~2")},
		{name: "fix inside a malformed Cross-check fixes line rejected", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			line := f.crossCheckFixes(c1, fix)
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"),
				"  "+line, line+" extra", "see "+line)
			return launch(f)
		}, want: rrMissing("HEAD~2")},
		{name: "fix inside a local not-run line with nested parentheses", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"),
				f.localNotRunKind(c1, fix, "other (retry)"))
			return launch(f)
		}, want: rrValid},
		{name: "fix inside a malformed local not-run line rejected", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			base := f.localNotRun(c1, fix)
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"),
				strings.TrimSuffix(base, ")"),
				base+" extra")
			return launch(f)
		}, want: rrMissing("HEAD~2")},
		{name: "fix inside a Cross-check fixes line of a later commit rejected", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"))
			f.record("fixes", f.crossCheckFixes(c1, fix))
			return launch(f)
		}, want: rrMissing("HEAD~3")},
		{name: "fix inside a codex seen range of the record's commit", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "codex"))
			return launch(f)
		}, want: rrMissing("HEAD~2")},
		{name: "fix with codex and coderabbit seen ranges on the record's commit", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "codex"), f.seen(f.mb, fix, "coderabbit"))
			return launch(f)
		}, want: rrValid},
		{name: "fix with codex seen range and not-run line on the record's commit", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "codex"), f.localNotRun(c1, fix))
			return launch(f)
		}, want: rrValid},
		{name: "fix outside every range of the record's commit", setup: func(f *rrFixture) []string {
			c1, _ := f.workPair("c1", "fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, c1, "coderabbit"))
			return launch(f)
		}, want: rrMissing("HEAD~2")},
		{name: "fix inside a range of a later commit", setup: func(f *rrFixture) []string {
			c1, fix := f.workPair("c1", "fix")
			f.record("record", f.fableRun(f.mb, c1))
			f.record("record", f.seen(f.mb, fix, "coderabbit"))
			return launch(f)
		}, want: rrMissing("HEAD~3")},
		// The side commit is inside the record's line by its IDs, and the
		// merge of the side branch is unconfirmable, so the record is not
		// valid whether or not the line counts; the case pins START, the
		// merge-base because a merge commit follows END. The check that a
		// line's END is an ancestor of its commit is held by "record naming
		// its own commit's descendant" and coverage's "END not an ancestor of
		// the line's commit".
		{name: "range of the record's commit beyond it", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			s1 := f.side("side", c1)
			f.record("record", f.fableRun(f.mb, c1), f.seen(c1, s1, "coderabbit"))
			f.merge("side")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		// The record starts inside the branch, so it stays valid after
		// origin/main moves to m3. x, the first commit it misses, has the
		// parent m2, which origin/main reaches behind the merge-base m3.
		// START is the merge-base because merge commits follow END; the
		// fallback for a parent outside the branch is no longer reached,
		// since without a merge commit after END that parent is END or a
		// commit after it.
		{name: "parent of the first missing commit behind the merge-base", setup: func(f *rrFixture) []string {
			c0 := f.work("c0")
			c1 := f.work("c1")
			f.record("record", f.fableRun(c0, c1))
			tree := f.rev(f.mb + "^{tree}")
			m2 := strings.TrimSpace(f.git("commit-tree", tree, "-p", f.mb, "-m", "m2"))
			m3 := strings.TrimSpace(f.git("commit-tree", tree, "-p", m2, "-m", "m3"))
			f.git("update-ref", "refs/remotes/origin/main", m3)
			f.side("x", m2)
			f.merge("x")
			f.git("merge", "-q", "--no-ff", "--no-edit", m3)
			if f.rev("x^1") != m2 || strings.TrimSpace(f.git("merge-base", "HEAD", m3)) != m3 {
				f.t.Fatal("x's parent is not m2 or the merge-base is not m3, so the case checks nothing")
			}
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		// A merge of origin/main moves the merge-base past a record that
		// starts at the old one (the shape of PR #987). The record passes the
		// widened START check, so it is read, and the merge waits for the
		// merge check.
		{name: "record from a merge-base origin/main moved past", setup: func(f *rrFixture) []string {
			recorded(f)
			f.mainMerge("m2")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		// The commits without content. These stay covered at the pre-push
		// entry too.
		{name: "README.en.md after the record", setup: func(f *rrFixture) []string {
			f.readme("one\n")
			recorded(f)
			f.readme("two\n")
			return launch(f)
		}, want: rrValid},
		{name: "README.en.md created after the record", setup: func(f *rrFixture) []string {
			recorded(f)
			f.readme("one\n")
			return launch(f)
		}, want: rrMissing("HEAD~1")},
		{name: "README.en.md and another file", setup: func(f *rrFixture) []string {
			f.readme("one\n")
			recorded(f)
			f.write("README.en.md", "two\n")
			f.write(rrSource, "changed\n")
			f.commit("README.en.md and source")
			return launch(f)
		}, want: rrMissing("HEAD~1")},
		{name: "plan checkbox after the record", setup: func(f *rrFixture) []string {
			recorded(f)
			f.plan(rrMarkersPlan, "markers-created.md")
			return launch(f)
		}, want: rrValid},
		{name: "plan checkbox and README.en.md together", setup: func(f *rrFixture) []string {
			f.readme("one\n")
			recorded(f)
			f.write(rrMarkersPlan, rrPlanSample(f.t, "markers-created.md"))
			f.write("README.en.md", "two\n")
			f.commit("checkbox and README.en.md")
			return launch(f)
		}, want: rrValid},
		{name: "another line of the plan", setup: func(f *rrFixture) []string {
			recorded(f)
			f.plan(rrMarkersPlan, "markers-created-other.md")
			return launch(f)
		}, want: rrMissing("HEAD~1")},
		{name: "checkbox of another task's plan", setup: func(f *rrFixture) []string {
			recorded(f)
			f.plan(rrSinglePlan, "single-recorded.md")
			return launch(f)
		}, want: rrMissing("HEAD~1")},
		{name: "plan absent", setup: func(f *rrFixture) []string {
			f.readme("one\n")
			recorded(f)
			f.readme("two\n")
			return []string{"launch", f.head(), "docs/tasks/0009_missing/03_implementation_plan.md"}
		}, want: rrValid},
		// The merge brings in an empty commit, so it changes nothing against
		// its first parent. Its second parent is a side branch origin/main
		// does not reach, so it is an unconfirmable merge commit: it
		// invalidates the record even though a merge check record names it,
		// and START is the merge-base because a merge commit follows END.
		{name: "merge after the record", setup: func(f *rrFixture) []string {
			recorded(f)
			f.git("switch", "-q", "-c", "side")
			f.record("empty side")
			f.git("switch", "-q", "feature")
			merge := f.merge("side")
			f.record("check", f.mergeRun(merge))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		{name: "attributes of the branch", setup: func(f *rrFixture) []string {
			f.write(".gitattributes", "*.md binary\n")
			f.commit("attributes")
			recorded(f)
			f.plan(rrMarkersPlan, "markers-created.md")
			if !strings.Contains(f.git("diff", "HEAD~1", "HEAD"), "Binary") {
				f.t.Fatal("the attributes do not make plain git show the plan as binary, so the case checks nothing")
			}
			return launch(f)
		}, want: rrValid},
		{name: "run record of another form", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", strings.Replace(f.fableRun(f.mb, c1), ", invalid 1", "", 1))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		// Without the side, a run record counts when its model matches the
		// heavy or the light role's patterns of the real table.
		{name: "run record of another model", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", strings.Replace(f.fableRun(f.mb, c1), "claude-fable-example", "claude-sonnet-example", 1))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		{name: "run record of the light model without the side", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-opus-example"))
			return launch(f)
		}, want: rrValid},
		// The checkpoint mark.
		// The last mark decides: the fix between the two marks is after the
		// first one only.
		{name: "work between two marks", setup: func(f *rrFixture) []string {
			recorded(f)
			f.record("mark", f.forms.checkpoint)
			f.work("gate fix")
			f.record("mark", f.forms.checkpoint)
			f.work("later fix")
			return rrFable(f, "checkpoint")
		}, want: rrMissing("HEAD~3")},
		// The shape of a task-document PR's CHECKS fix after its mark.
		{name: "work after the legacy mark at the checkpoint", setup: func(f *rrFixture) []string {
			recorded(f)
			f.record("mark", f.fableCheckpoint())
			f.work("gate fix")
			return rrFable(f, "checkpoint")
		}, want: rrValid},
		{name: "work after the Cross-check mark at the checkpoint", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-opus-5-5-medium"))
			f.record("mark", f.forms.checkpoint)
			f.work("gate fix")
			return rrFable(f, "checkpoint")
		}, want: rrValid},
		{name: "work after the mark at launch", setup: func(f *rrFixture) []string {
			recorded(f)
			f.record("mark", f.forms.checkpoint)
			f.work("gate fix")
			return launch(f)
		}, want: rrMissing("HEAD~1")},
		{name: "work before the mark", setup: func(f *rrFixture) []string {
			recorded(f)
			f.work("phase group")
			f.record("mark", f.forms.checkpoint)
			return rrFable(f, "checkpoint")
		}, want: rrMissing("HEAD~2")},
		{name: "implementation record after the mark", setup: func(f *rrFixture) []string {
			recorded(f)
			f.record("mark", f.forms.checkpoint)
			f.work("phase group")
			f.record("record", "Implementation model: "+f.mb[:12]+".."+f.head()[:12]+" claude-opus-example")
			return rrFable(f, "checkpoint")
		}, want: rrMissing("HEAD~2")},
		{name: "mark in a commit with content", setup: func(f *rrFixture) []string {
			recorded(f)
			f.write(rrSource, "marked\n")
			f.commit("mark\n\n" + f.forms.checkpoint)
			return rrFable(f, "checkpoint")
		}, want: rrMissing("HEAD~1")},
		// A commit with content before the mark invalidates the record even
		// when the CHECKS fix after the mark does not.
		{name: "work before the mark and a fix after it", setup: func(f *rrFixture) []string {
			recorded(f)
			f.work("manual work")
			f.record("mark", f.forms.checkpoint)
			f.work("checks fix")
			return rrFable(f, "checkpoint")
		}, want: rrMissing("HEAD~3")},
		{name: "merge after the mark", setup: func(f *rrFixture) []string {
			recorded(f)
			f.record("mark", f.forms.checkpoint)
			f.mainMerge("m2")
			return rrFable(f, "checkpoint")
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		// The fix of the merge check after the mark is covered by the mark,
		// whatever its seen ranges say.
		{name: "merge after the mark and an unseen fix", setup: func(f *rrFixture) []string {
			recorded(f)
			f.record("mark", f.forms.checkpoint)
			merge := f.mainMerge("m2")
			f.work("merge fix")
			f.record("check", f.mergeRun(merge))
			return rrFable(f, "checkpoint")
		}, want: rrValid},
		// The merge commits after the record.
		{name: "merge after a record from a branch commit", setup: func(f *rrFixture) []string {
			c0 := f.work("c0")
			c1 := f.work("c1")
			f.record("record", f.fableRun(c0, c1))
			f.mainMerge("m2")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		{name: "two merges after the record", setup: func(f *rrFixture) []string {
			recorded(f)
			f.mainMerge("m2")
			f.mainMerge("m3")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 2", f.rev("HEAD^1"), f.head()} }},
		// The merge came after Fable was launched and before its record was
		// committed: it is after END, before the record's commit.
		{name: "merge between the launch and the record", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.mainMerge("m2")
			f.record("record", f.fableRun(f.mb, c1))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.rev("HEAD^1")} }},
		{name: "merge check after the merge", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			f.record("check", f.mergeRun(merge))
			return launch(f)
		}, want: rrValid},
		{name: "merge check after the merge with Antigravity high model", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			f.record("check", f.mergeRunModel(merge, "gemini-4-neon-high"))
			return launch(f)
		}, want: rrValid},
		{name: "merge check after the merge with non-high model ignored", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			f.record("check", f.mergeRunModel(merge, "claude-fable-example"))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.rev("HEAD^1")} }},
		{name: "not run merge check after the merge", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			f.record("check", f.mergeNotRun(merge, "agent-cannot-call"))
			return launch(f)
		}, want: rrValid},
		{name: "not run merge check with wrong-model and legacy not-opus", setup: func(f *rrFixture) []string {
			recorded(f)
			m1 := f.mainMerge("m2")
			f.record("check 1", f.mergeNotRun(m1, "wrong-model"))
			m2 := f.mainMerge("m3")
			f.record("check 2", f.mergeNotRun(m2, "not-opus"))
			return launch(f)
		}, want: rrValid},
		// The merge check record names a merge commit before its own commit,
		// so it can share that commit with the Fable record.
		{name: "Fable record and merge check in one commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			merge := f.mainMerge("m2")
			f.record("record", f.fableRun(f.mb, c1), f.mergeRun(merge))
			return launch(f)
		}, want: rrValid},
		// A fix of the same run made before the merge: the record's own
		// seen range starts at the old merge-base, which the widened START
		// check accepts.
		{name: "fix of the same run before a merge", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "coderabbit"))
			f.mainMerge("m2")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		// Rule 4: a fix after the merge inside a seen range of the merge
		// check's commit.
		{name: "fix of the merge check seen by a CLI", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			fix := f.work("merge fix")
			f.record("check", f.mergeRun(merge), f.seen(merge, fix, "coderabbit"))
			return launch(f)
		}, want: rrValid},
		{name: "fix of the merge check under a not-run line", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			fix := f.work("merge fix")
			f.record("check", f.mergeRun(merge), f.localNotRun(merge, fix))
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		{name: "fix of the merge check under a fixes-after-the-attempt line", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			fix := f.work("merge fix")
			f.record("check", f.mergeRun(merge), f.localFixesAfterAttempt(merge, fix))
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		{name: "fix of the merge check under a Cross-check fixes line", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			fix := f.work("merge fix")
			f.record("check", f.mergeRun(merge), f.crossCheckFixes(merge, fix))
			return launch(f)
		}, want: rrValid},
		{name: "fix of the merge check under a Cross-check fixes line kept after a second merge", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			fix := f.work("merge fix")
			f.record("check", f.mergeRun(merge), f.crossCheckFixes(f.rev(merge+"^2"), fix))
			f.mainMerge("m3")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		{name: "fix of the merge check under a Merge gate fixes line rejected", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			fix := f.work("merge fix")
			f.record("check", f.mergeRun(merge), f.mergeGateFixes(merge, fix))
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		{name: "Cross-check fixes of the merge check holding a commit before the merge", setup: func(f *rrFixture) []string {
			recorded(f)
			r := f.head()
			f.work("x")
			merge := f.mainMerge("m2")
			f.record("check", f.mergeRun(merge), f.crossCheckFixes(r, merge))
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		{name: "fix of the merge check under a codex seen range", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			fix := f.work("merge fix")
			f.record("check", f.mergeRun(merge), f.seen(merge, fix, "codex"))
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		{name: "fix of the merge check with codex and coderabbit seen ranges", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			fix := f.work("merge fix")
			f.record("check", f.mergeRun(merge), f.seen(merge, fix, "codex"), f.seen(merge, fix, "coderabbit"))
			return launch(f)
		}, want: rrValid},
		// X is inside the seen range of the merge check's commit but before
		// the merge, so rule 4 does not cover it, and START is the new
		// merge-base because a merge commit follows END.
		{name: "seen range of the merge check holding a commit before the merge", setup: func(f *rrFixture) []string {
			recorded(f)
			r := f.head()
			f.work("x")
			merge := f.mainMerge("m2")
			f.record("check", f.mergeRun(merge), f.seen(r, merge, "coderabbit"))
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		// A commit with content before the merge invalidates the record, and
		// Fable then sees the whole PR from the new merge-base, whether the
		// record started at the old merge-base or at a branch commit. Without
		// x the same layout waits for the merge check, so the record is read.
		{name: "work then merge after a record from the merge-base", prep: rrPrepInCase, setup: func(f *rrFixture) []string {
			f.requireProbe("MERGE 1", func(s *rrFixture) {
				recorded(s)
				s.mainMerge("m2")
			})
			recorded(f)
			f.work("x")
			f.mainMerge("m2")
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		{name: "work then merge after a record from a branch commit", prep: rrPrepInCase, setup: func(f *rrFixture) []string {
			build := func(s *rrFixture, x bool) {
				c0 := s.work("c0")
				c1 := s.work("c1")
				s.record("record", s.fableRun(c0, c1))
				if x {
					s.work("x")
				}
				s.mainMerge("m2")
			}
			f.requireProbe("MERGE 1", func(s *rrFixture) { build(s, false) })
			build(f, true)
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		// A record from the old merge-base whose END is after the merge
		// holds main's commits, so it is not read; the same record from the
		// new merge-base is.
		{name: "record from the old merge-base ending after the merge", prep: rrPrepInCase, setup: func(f *rrFixture) []string {
			f.requireProbe("VALID", func(s *rrFixture) {
				s.work("c1")
				merge := s.mainMerge("m2")
				s.record("record", s.fableRun(s.rev("refs/remotes/origin/main"), merge))
			})
			f.work("c1")
			merge := f.mainMerge("m2")
			f.record("record", f.fableRun(f.mb, merge))
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		// The names of a merge check record. N is not a merge commit: were
		// the name counted, rule 4 would cover x, as it does when N is a
		// confirmable merge commit.
		{name: "merge check naming a commit that is not a merge", prep: rrPrepInCase, setup: func(f *rrFixture) []string {
			build := func(s *rrFixture, n func() string) {
				recorded(s)
				named := n()
				x := s.work("x")
				s.record("check", s.mergeRun(named), s.seen(named, x, "coderabbit"))
			}
			f.requireProbe("VALID", func(s *rrFixture) {
				build(s, func() string { return s.mainMerge("m2") })
			})
			build(f, func() string {
				f.record("n")
				return f.head()
			})
			return launch(f)
		}, want: rrMissing("HEAD~2")},
		// A merge check record confirms only the merge of its ID: the record
		// naming the first merge leaves the second waiting.
		{name: "merge check naming another merge", setup: func(f *rrFixture) []string {
			recorded(f)
			first := f.mainMerge("m2")
			f.record("check", f.mergeRun(first))
			f.mainMerge("m3")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		// mm is a merge commit of origin/main, outside the branch, named with
		// a seen range over x after the branch's merge: counting the name
		// would cover x by rule 4, as naming the branch's merge does. mm's
		// first parent is not the merge-base either, so the case holds the
		// branch condition and the first-parent condition together.
		{name: "merge check naming a merge outside the branch", prep: rrPrepInCase, setup: func(f *rrFixture) []string {
			build := func(s *rrFixture, outside bool) {
				tree := s.rev(s.mb + "^{tree}")
				m2 := strings.TrimSpace(s.git("commit-tree", tree, "-p", s.mb, "-m", "m2"))
				mm := strings.TrimSpace(s.git("commit-tree", tree, "-p", s.mb, "-p", m2, "-m", "main merge"))
				s.git("update-ref", "refs/remotes/origin/main", mm)
				recorded(s)
				merge := s.mainMerge("m3")
				s.record("check", s.mergeRun(merge))
				x := s.work("x")
				named := merge
				if outside {
					named = mm
				}
				s.record("check", s.mergeRun(named), s.seen(merge, x, "coderabbit"))
			}
			f.requireProbe("VALID", func(s *rrFixture) { build(s, false) })
			build(f, true)
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		// C merges origin/main's B into the fork point A: its second parent
		// is origin/main, but its first is behind the merge-base B. Named
		// with a seen range over x, it would cover x by rule 4, as a merge
		// whose first parent is a branch commit does.
		{name: "merge check naming a merge whose first parent is behind the merge-base", prep: rrPrepInCase, setup: func(f *rrFixture) []string {
			build := func(s *rrFixture, branchFirst bool) {
				tree := s.rev(s.mb + "^{tree}")
				b := strings.TrimSpace(s.git("commit-tree", tree, "-p", s.mb, "-m", "B"))
				s.git("update-ref", "refs/remotes/origin/main", b)
				first := s.mb
				if branchFirst {
					first = s.work("c0")
				}
				c := strings.TrimSpace(s.git("commit-tree", tree, "-p", first, "-p", b, "-m", "merge B"))
				s.git("reset", "-q", "--hard", c)
				c1 := s.work("c1")
				s.record("record", s.fableRun(b, c1))
				x := s.work("x")
				s.record("check", s.mergeRun(c), s.seen(c1, x, "coderabbit"))
			}
			f.requireProbe("VALID", func(s *rrFixture) { build(s, true) })
			build(f, false)
			return launch(f)
		}, want: rrMissing("HEAD~2")},
		// The seen range of y starts at the merge's second parent, the
		// merge-base until the second merge moves it; the widened START check
		// keeps the line, so y stays covered by rule 4.
		{name: "fix of a merge check kept after a second merge", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			y := f.work("merge fix")
			f.record("check", f.mergeRun(merge), f.seen(f.rev(merge+"^2"), y, "coderabbit"))
			f.mainMerge("m3")
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		{name: "merge check lines of another form", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			f.record("check",
				strings.Replace(f.mergeRun(merge), merge, merge[:12], 1),
				"  "+f.mergeRun(merge),
				"see "+f.mergeRun(merge),
				strings.Replace(f.mergeRun(merge), "claude-opus-example", "claude-sonnet-example", 1),
				f.mergeNotRun(merge, "no-target"))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.rev("HEAD^1")} }},
		// A name of no object, and a name of a tree, are read past without
		// failing.
		{name: "merge check naming no object and a tree", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.mainMerge("m2")
			f.record("check", f.mergeRun(strings.Repeat("0", 40)), f.mergeRun(f.rev(merge+"^{tree}")))
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.rev("HEAD^1")} }},
		// The unconfirmable merge commits invalidate the record even when a
		// merge check record names them; "merge after the record" is the
		// third shape.
		{name: "octopus merge after the record", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.unconfirmableMerge("octopus")
			f.record("check", f.mergeRun(merge))
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		{name: "merge with main's side first after the record", setup: func(f *rrFixture) []string {
			recorded(f)
			merge := f.unconfirmableMerge("main-first")
			f.record("check", f.mergeRun(merge))
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		// A replace ref makes the side merge's second parent origin/main to
		// plain git, which would make it confirmable.
		{name: "replace ref making a merge look confirmable", setup: func(f *rrFixture) []string {
			recorded(f)
			r := f.head()
			f.git("switch", "-q", "-c", "side")
			f.record("empty side")
			f.git("switch", "-q", "feature")
			merge := f.merge("side")
			f.record("check", f.mergeRun(merge))
			f.git("replace", "--graft", merge, r, f.mb)
			if f.rev(merge+"^2") != f.mb {
				f.t.Fatal("the replace ref does not change the merge's second parent for plain git, so the case checks nothing")
			}
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		// A grafts file does the same for plain git as the replace ref.
		{name: "grafts file making a merge look confirmable", setup: func(f *rrFixture) []string {
			recorded(f)
			r := f.head()
			f.git("switch", "-q", "-c", "side")
			f.record("empty side")
			f.git("switch", "-q", "feature")
			merge := f.merge("side")
			f.record("check", f.mergeRun(merge))
			f.write(".git/info/grafts", merge+" "+r+" "+f.mb+"\n")
			if f.rev(merge+"^2") != f.mb {
				f.t.Fatal("the grafts file does not change the merge's second parent for plain git, so the case checks nothing")
			}
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		// A commit object whose second "parent" line stands after the
		// committer: git reads one parent, so it is a commit with content, not
		// a confirmable merge, though its header holds two parent lines.
		{name: "parent line after the committer making a commit look confirmable", setup: func(f *rrFixture) []string {
			recorded(f)
			r := f.head()
			old := f.rev("refs/remotes/origin/main")
			next := strings.TrimSpace(f.git("commit-tree", f.rev(old+"^{tree}"), "-p", old, "-m", "main moves on"))
			f.git("update-ref", "refs/remotes/origin/main", next)
			f.write("crafted.txt", "crafted\n")
			f.git("add", "crafted.txt")
			tree := strings.TrimSpace(f.git("write-tree"))
			object := "tree " + tree + "\nparent " + r +
				"\nauthor Octo User <octo@example.invalid> 0 +0000\ncommitter Octo User <octo@example.invalid> 0 +0000\nparent " + next + "\n\ncrafted\n"
			file := filepath.Join(f.t.TempDir(), "crafted")
			if err := os.WriteFile(file, []byte(object), 0o600); err != nil {
				f.t.Fatalf("write the crafted commit: %v", err)
			}
			crafted := strings.TrimSpace(f.git("hash-object", "-t", "commit", "-w", "--literally", file))
			f.git("reset", "-q", "--hard", crafted)
			f.record("check", f.mergeRun(crafted))
			if parents := strings.Fields(f.git("rev-list", "--parents", "-n", "1", crafted)); len(parents) != 2 {
				f.t.Fatalf("git reads %d parents of the crafted commit, not one, so the case checks nothing", len(parents)-1)
			}
			return launch(f)
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		// The inputs and the failures.
		{name: "ENTRY of another form", setup: func(f *rrFixture) []string { return rrFable(f, "Launch") }},
		{name: "HEAD of another form", setup: func(*rrFixture) []string {
			return []string{"launch", "HEAD", rrMarkersPlan}
		}},
		{name: "PLAN of another form", setup: func(f *rrFixture) []string {
			return []string{"launch", f.head(), "../" + rrMarkersPlan}
		}},
		{name: "PLAN not passed", setup: func(f *rrFixture) []string { return []string{"launch", f.head()} }},
		{name: "too many arguments", setup: func(f *rrFixture) []string { return append(rrFable(f, "launch"), "heavy", "extra") }},
		// The side. At heavy only a heavy role's run record counts; at light
		// and with the side left out, a run record of either role counts.
		{name: "heavy side with a light model alone", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-opus-example")
			return sided(f, "heavy")
		}, want: missingMB},
		{name: "heavy side with the Antigravity light model alone", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-opus-5-5-high")
			return sided(f, "heavy")
		}, want: missingMB},
		{name: "heavy side with the pre-switch Antigravity model", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-opus-5-5-medium")
			return sided(f, "heavy")
		}, want: missingMB},
		{name: "heavy side with a heavy model", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-fable-example")
			return sided(f, "heavy")
		}, want: rrValid},
		{name: "light side with a heavy model", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-fable-example")
			return sided(f, "light")
		}, want: rrValid},
		{name: "light side with a light model", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-opus-example")
			return sided(f, "light")
		}, want: rrValid},
		{name: "light side with the pre-switch Antigravity model", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-opus-5-5-medium")
			return sided(f, "light")
		}, want: rrValid},
		{name: "no side with the pre-switch Antigravity model", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-opus-5-5-medium")
			return launch(f)
		}, want: rrValid},
		{name: "heavy side with a not run record", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRun(f.mb, c1, "timeout", true))
			return sided(f, "heavy")
		}, want: rrValid},
		{name: "light side with a not run record", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckNotRun(f.mb, c1, "timeout", true))
			return sided(f, "light")
		}, want: rrValid},
		// The light record after the heavy one is not counted at heavy, so the
		// earlier record decides and the work between them invalidates it.
		{name: "heavy side skips a later light record", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-fable-example")
			c2 := f.work("c2")
			f.record("record", f.crossCheckRun(f.mb, c2, "claude-opus-example"))
			return sided(f, "heavy")
		}, want: rrMissing("HEAD~2")},
		{name: "light side counts a later light record", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-fable-example")
			c2 := f.work("c2")
			f.record("record", f.crossCheckRun(f.mb, c2, "claude-opus-example"))
			return sided(f, "light")
		}, want: rrValid},
		{name: "heavy side with a merge waiting", setup: func(f *rrFixture) []string {
			recorded(f)
			f.mainMerge("m2")
			return sided(f, "heavy")
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		{name: "light side with a merge waiting", setup: func(f *rrFixture) []string {
			recorded(f)
			f.mainMerge("m2")
			return sided(f, "light")
		}, want: func(f *rrFixture) []string { return []string{"MERGE 1", f.head()} }},
		// A side of another form fails, an empty one included: only leaving
		// it out reads as no side.
		{name: "SIDE empty", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-fable-example")
			return sided(f, "")
		}},
		{name: "SIDE capitalized", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-fable-example")
			return sided(f, "Heavy")
		}},
		{name: "SIDE with a trailing space", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-fable-example")
			return sided(f, "heavy ")
		}},
		{name: "SIDE of another value", setup: func(f *rrFixture) []string {
			recordRun(f, "claude-fable-example")
			return sided(f, "medium")
		}},
	}
}

// TestReviewRecordsCrossCheck runs decide's review-records cross-check mode
// on fixture repositories: the last record (both Cross-check and legacy
// Fable prefixes), the fixes of the same run, the commits without content, the
// checkpoint mark, the merge commits and the merge check records, the
// overlap of the heavy and light patterns, the _context.md checks only
// review-records makes, and the mode-specific input failures. Shared branch-loading failures and git
// configuration scenarios are verified by TestReviewRecordsCoverage.
//
// Some conditions are backed by others, so breaking one alone fails no case:
// that a widened START is a commit origin/main reaches (START must be an
// ancestor of END, a branch commit, and the range must hold no commit
// origin/main reaches); that a merge check record's name is a branch commit
// (a confirmable merge commit origin/main reaches would have the merge-base
// as its first parent and be a common ancestor descending from it, which
// cannot be); that the name is not the record's own commit (a message cannot
// name its own commit); that the name is a proper ancestor of the record's
// commit (rule 4 needs it to be an ancestor of the record's
// commit, and a merge after END that is not one reaches the branch only
// through a merge that is unconfirmable); and that a rule 4 commit is an
// ancestor of the merge check's commit (a seen range's END is a proper
// ancestor of it).
func TestReviewRecordsCrossCheck(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)
	forms := readCrossCheckForms(t)
	realContext := doctestutil.ReadDoc(t, contextPath)

	runRRCases(t, "cross-check", "MISSING\n", form, forms, crossCheckCases())

	t.Run("heavy and light pattern overlap", func(t *testing.T) {
		t.Parallel()
		for _, tc := range patternOverlapCases(t, realContext) {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				f := newRRFixtureWithContext(t, form, tc.ctx)
				f.forms = forms
				c1 := f.work("c1")
				f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"))
				run := f.runReviewRecords(append([]string{"cross-check"}, rrFable(f, "launch")...))
				checkOverlapRun(t, run, tc)
			})
		}
	})

	t.Run("fail-closed context validation", func(t *testing.T) {
		t.Parallel()
		// Positive control: mappingValidTable itself passes so each
		// mutation below proves its single change caused the failure.
		t.Run("valid mapping table control", func(t *testing.T) {
			t.Parallel()
			f := newRRFixtureWithContext(t, form, replaceMappingSection(t, realContext, mappingValidTable))
			f.forms = forms
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-opus-5-5-medium"))
			run := f.runReviewRecords(append([]string{"cross-check"}, rrFable(f, "launch")...))
			if run.code != 0 || run.stdout != "VALID\n" || run.stderr != "" {
				t.Errorf("got %v, want exit 0, stdout VALID, empty stderr", run)
			}
		})

		// The table grammar cases are internal/decide's
		// TestParseHarnessMappingGrammar, which parses a table it is given;
		// a _context.md origin/main does not hold is read here, and one
		// grammar case shows that review-records fails closed on a table
		// the parser rejects. The three after it hold only for
		// review-records, which needs all three sets. Each table empties one set alone, so each case fails only by
		// the check of that set.
		without := func(role string) string {
			return replaceMappingSection(t, realContext, mappingValidTableWithout(t, role))
		}
		cases := []struct {
			name       string
			ctx        string
			wantStderr string
		}{
			{"missing _context.md", "", "cannot read origin/main:.claude/commands/_context.md"},
			{"regex dot-star metacharacter", replaceMappingSection(t, realContext, replaceContextRow(t, mappingValidTable, "`claude-fable-*`", "`.*`")), "invalid prefix Verification pattern"},
			{"zero cross-check patterns", without("cross-check"), "no cross-check verification pattern"},
			{"zero high patterns", without("high"), "no high-role verification pattern"},
			{"zero cross-check-light patterns", without("cross-check-light"), "no cross-check-light verification pattern"},
		}
		// Every fail-closed rejection exits 1 with "MISSING\n" on
		// stdout, so matching the stderr diagnostic substring is the
		// only way to verify that each malformed fixture triggered the
		// specific validation rule under test rather than an earlier one.
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				f := newRRFixtureWithContext(t, form, tc.ctx)
				f.forms = forms
				c1 := f.work("c1")
				f.record("record", f.crossCheckRun(f.mb, c1, "claude-opus-5-5-medium"))
				run := f.runReviewRecords(append([]string{"cross-check"}, rrFable(f, "launch")...))
				if run.code != 1 || run.stdout != "MISSING\n" || !strings.Contains(run.stderr, tc.wantStderr) {
					t.Errorf("got %v, want exit 1, stdout MISSING, stderr containing %q", run, tc.wantStderr)
				}
			})
		}

		t.Run("symlinked _context.md on origin/main", func(t *testing.T) {
			t.Parallel()
			f := newRRFixtureWithContext(t, form, "")
			f.symlink(contextDocRepoPath, "target.md")
			f.commit("add symlinked context")
			f.mb = f.head()
			f.git("update-ref", "refs/remotes/origin/main", f.mb)
			run := f.runReviewRecords(append([]string{"cross-check"}, rrFable(f, "launch")...))
			if run.code != 1 || run.stdout != "MISSING\n" || !strings.Contains(run.stderr, "not a regular file") {
				t.Errorf("got %v, want exit 1, stdout MISSING, stderr containing %q", run, "not a regular file")
			}
		})
	})
}

// TestReviewRecordsFableAlias checks that the migration compatibility alias
// mode "fable" dispatches to the same cross-check logic and fail-closed output
// (representative VALID and fail-closed cases).
func TestReviewRecordsFableAlias(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)
	forms := readCrossCheckForms(t)
	cases := []rrCase{
		{name: "VALID with Cross-check record", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-opus-5-5-medium"))
			return rrFable(f, "launch")
		}, want: rrValid},
		{name: "heavy side as for cross-check", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckRun(f.mb, c1, "claude-opus-example"))
			return append(rrFable(f, "launch"), "heavy")
		}, want: func(f *rrFixture) []string { return []string{"MISSING " + f.mb} }},
		{name: "fail-closed on missing _context.md", context: func(*testing.T) string { return "" }, setup: func(f *rrFixture) []string {
			f.work("c1")
			return rrFable(f, "launch")
		}},
	}
	runRRCases(t, "fable", "MISSING\n", form, forms, cases)
}

// rrRangeCase is one review-range case: setup builds the branch and returns
// the arguments after the mode; lastRun says whether the last record the
// side counts on that branch is a run record; want is the expected output,
// nil when the run must fail with FAIL alone and exit 1.
type rrRangeCase struct {
	name    string
	context func(t *testing.T) string
	setup   func(f *rrFixture) []string
	lastRun bool
	want    func(f *rrFixture) []string
	// launch, when not "", is the first line the cross-check mode at launch
	// must print on the branch.
	launch string
	// wantStderr, when not "", is a substring the diagnostic of a failure
	// case must hold, so the case fails for its own check.
	wantStderr string
}

// reviewRangeCases are the review-range mode's cases.
func reviewRangeCases() []rrRangeCase {
	args := func(f *rrFixture, side string) []string { return []string{f.head(), rrMarkersPlan, side} }
	review := func(name string) func(f *rrFixture) []string {
		return func(f *rrFixture) []string { return []string{"REVIEW " + f.rev(name)} }
	}
	reviewMB := func(f *rrFixture) []string { return []string{"REVIEW " + f.mb} }
	// reviewMovedMB is REVIEW from the merge-base after a merge of
	// origin/main moved it.
	reviewMovedMB := func(f *rrFixture) []string {
		return []string{"REVIEW " + strings.TrimSpace(f.git("merge-base", "refs/remotes/origin/main", "HEAD"))}
	}
	skip := func(*rrFixture) []string { return []string{"SKIP"} }
	// run adds a work commit and a run record of start..it by model, and
	// returns the work commit.
	run := func(f *rrFixture, start, subject, model string) string {
		c := f.work(subject)
		f.record("record", f.crossCheckRun(start, c, model))
		return c
	}
	// notRun adds a work commit and a not-run record of start..it.
	notRun := func(f *rrFixture, start, subject string) {
		c := f.work(subject)
		f.record("record", f.crossCheckNotRun(start, c, "timeout", true))
	}
	return []rrRangeCase{
		{name: "no record", setup: func(f *rrFixture) []string {
			f.work("c1")
			return args(f, "light")
		}, want: reviewMB},
		{name: "run record and contentless commits after it", setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-opus-example")
			f.record("empty")
			return args(f, "light")
		}, lastRun: true, want: skip},
		{name: "run record and work after it", setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-fable-example")
			f.work("c2")
			return args(f, "heavy")
		}, lastRun: true, want: review("HEAD~2")},
		// The not-run record starts at its first parent, a descendant of the
		// run record's END, so the review starts at that END.
		{name: "not run record after a run record", setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-opus-example")
			notRun(f, f.head(), "c2")
			return args(f, "light")
		}, want: review("HEAD~3")},
		{name: "not run record starting at the run record's END", setup: func(f *rrFixture) []string {
			c1 := run(f, f.mb, "c1", "claude-opus-example")
			notRun(f, c1, "c2")
			return args(f, "light")
		}, want: review("HEAD~3")},
		// The not-run record starts at a proper ancestor of the run record's
		// END, so a review from END would leave c1 of its range out.
		{name: "not run record starting before the run record's END", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			run(f, f.mb, "c2", "claude-opus-example")
			notRun(f, c1, "c3")
			return args(f, "light")
		}, want: reviewMB},
		{name: "two not run records after a run record", setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-opus-example")
			notRun(f, f.head(), "c2")
			notRun(f, f.head(), "c3")
			return args(f, "light")
		}, want: review("HEAD~5")},
		// A not-run record before the last run record does not move START.
		{name: "not run record before the run record", setup: func(f *rrFixture) []string {
			notRun(f, f.mb, "c1")
			run(f, f.head(), "c2", "claude-opus-example")
			f.work("c3")
			return args(f, "light")
		}, lastRun: true, want: review("HEAD~2")},
		{name: "two not run records alone", setup: func(f *rrFixture) []string {
			notRun(f, f.mb, "c1")
			notRun(f, f.head(), "c2")
			return args(f, "light")
		}, want: reviewMB},
		{name: "confirmable merge alone after the run record", setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-fable-example")
			f.mainMerge("m2")
			return args(f, "heavy")
		}, lastRun: true, want: skip, launch: "MERGE 1"},
		{name: "merge and work after the run record", setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-fable-example")
			f.mainMerge("m2")
			f.work("c2")
			return args(f, "light")
		}, lastRun: true, want: reviewMovedMB},
		{name: "merge and a not run record after the run record", setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-fable-example")
			f.mainMerge("m2")
			notRun(f, f.head(), "c2")
			return args(f, "light")
		}, want: reviewMovedMB},
		// At heavy the later light run record is not counted, so the heavy
		// one is the last run record and the work after it is reviewed.
		{name: "heavy side with a light run record last", setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-fable-example")
			run(f, f.head(), "c2", "claude-opus-5-5-medium")
			return args(f, "heavy")
		}, lastRun: true, want: review("HEAD~3")},
		// The commit after the mark invalidates the record at launch, which
		// review-range judges by, though not at checkpoint.
		{name: "work after the checkpoint mark", setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-opus-example")
			f.record("mark", f.forms.checkpoint)
			f.work("c2")
			return args(f, "light")
		}, lastRun: true, want: review("HEAD~3")},
		// A branch that stopped for the handoff: /crosscheck reviews the
		// whole PR. Read as a run record from the merge-base to the commit
		// before it, the mark would make this SKIP.
		{name: "handoff mark alone", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.record("handoff", f.forms.handoff)
			return args(f, "heavy")
		}, want: reviewMB},
		// A not-run record starting before the last run record's END pulls
		// review-range back to the merge-base; the same layout with a
		// malformed no-target model leaves the record ignored so review-range
		// starts at the run record's END instead.
		{name: "no-target not run with model starting before run record END", setup: func(f *rrFixture) []string {
			c0 := f.work("c0")
			run(f, c0, "c1", "claude-opus-example")
			c2 := f.work("c2")
			f.record("record", f.crossCheckNotRunModel(f.mb, c2, "no-target", "claude-opus-example", true))
			return args(f, "light")
		}, want: reviewMB},
		{name: "old no-target not run without model starting before run record END", setup: func(f *rrFixture) []string {
			c0 := f.work("c0")
			run(f, c0, "c1", "claude-opus-example")
			c2 := f.work("c2")
			f.record("record", f.crossCheckNotRun(f.mb, c2, "no-target", true))
			return args(f, "light")
		}, want: reviewMB},
		{name: "malformed no-target not run ignored by review-range", setup: func(f *rrFixture) []string {
			c0 := f.work("c0")
			run(f, c0, "c1", "claude-opus-example")
			c2 := f.work("c2")
			f.record("record", f.crossCheckNotRunModel(f.mb, c2, "no-target", "claude-opus-example", false))
			return args(f, "light")
		}, lastRun: true, want: review("HEAD~3")},
		// The failures.
		{name: "SIDE left out", setup: func(f *rrFixture) []string { return []string{f.head(), rrMarkersPlan} }},
		{name: "four arguments", setup: func(f *rrFixture) []string { return append(args(f, "light"), "extra") }},
		{name: "HEAD of another form", setup: func(*rrFixture) []string { return []string{"HEAD", rrMarkersPlan, "light"} }},
		{name: "PLAN of another form", setup: func(f *rrFixture) []string { return []string{f.head(), "../" + rrMarkersPlan, "light"} }},
		{name: "SIDE empty", setup: func(f *rrFixture) []string { return args(f, "") }},
		{name: "SIDE of another value", setup: func(f *rrFixture) []string { return args(f, "Light") }},
		{name: "no cross-check-light patterns", context: func(t *testing.T) string {
			return replaceMappingSection(t, doctestutil.ReadDoc(t, contextPath), mappingValidTableWithout(t, "cross-check-light"))
		}, setup: func(f *rrFixture) []string {
			f.work("c1")
			return args(f, "light")
		}},
		// The pre-switch Antigravity heavy pattern meets claude-opus-*.
		{name: "heavy and light patterns overlap", context: func(t *testing.T) string {
			return replaceMappingSection(t, doctestutil.ReadDoc(t, contextPath), replaceContextRow(t, mappingValidTable,
				"| `Antigravity` | `cross-check` | `none` | `fable` | `-` |",
				"| `Antigravity` | `cross-check` | `swarm` | `claude-opus-5-5-medium` | `claude-opus-5-5-medium` |"))
		}, setup: func(f *rrFixture) []string {
			run(f, f.mb, "c1", "claude-fable-example")
			return args(f, "light")
		}, wantStderr: "can match one model ID"},
	}
}

// TestReviewRecordsReviewRange runs the review-range mode on fixture
// repositories. On each branch it also runs the cross-check mode at launch
// and at checkpoint with the same side, and checks the two agreements
// review-range relies on: SKIP exactly when the last record counted is a run
// record and launch prints VALID or MERGE, and checkpoint VALID whenever
// launch is.
func TestReviewRecordsReviewRange(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)
	forms := readCrossCheckForms(t)
	cases := reviewRangeCases()
	names := make(map[string]struct{}, len(cases))
	for _, c := range cases {
		if _, dup := names[c.name]; dup {
			t.Fatalf("two cases are named %q", c.name)
		}
		names[c.name] = struct{}{}
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			contextDoc := doctestutil.ReadDoc(t, contextPath)
			if c.context != nil {
				contextDoc = c.context(t)
			}
			f := newRRFixtureWithContext(t, form, contextDoc)
			f.forms = forms
			args := c.setup(f)
			got := f.runReviewRecords(append([]string{"review-range"}, args...))
			if c.want == nil {
				if got.code != 1 || got.stdout != "FAIL\n" || got.stderr == "" || !strings.Contains(got.stderr, c.wantStderr) {
					t.Errorf("got %v, want exit 1, output FAIL alone, and a diagnostic", got)
				}
				return
			}
			want := strings.Join(c.want(f), "\n") + "\n"
			if got.code != 0 || got.stdout != want {
				t.Fatalf("got %v, want output %q and exit 0", got, want)
			}
			judge := func(entry string) string {
				run := f.runReviewRecords([]string{"cross-check", entry, args[0], args[1], args[2]})
				if run.code != 0 {
					t.Fatalf("cross-check %s: got %v, want exit 0", entry, run)
				}
				first, _, _ := strings.Cut(run.stdout, "\n")
				return first
			}
			launch, checkpoint := judge("launch"), judge("checkpoint")
			if c.launch != "" && launch != c.launch {
				t.Errorf("launch printed %q, want %q", launch, c.launch)
			}
			covered := launch == "VALID" || strings.HasPrefix(launch, "MERGE ")
			if (got.stdout == "SKIP\n") != (c.lastRun && covered) {
				t.Errorf("review-range printed %q, but the last record counted is a run record: %v, and launch printed %q", got.stdout, c.lastRun, launch)
			}
			if launch == "VALID" && checkpoint != "VALID" {
				t.Errorf("launch printed VALID but checkpoint printed %q", checkpoint)
			}
		})
	}
}

// TestCrossCheckKindTable checks the values of the PR kind table of
// cross-check-review.md against what reads them: each Role must be a Role of
// the real _context.md's "Harness model mapping" table, so no PR kind names
// a role no harness has a row for (which the launch entry would record as
// not run agent-cannot-call, opening every such PR without a review); each
// SIDE must go with its Role (heavy with cross-check, light with
// cross-check-light), since the validity decision counts a record at a side
// by the model of that side's role; and each SIDE must be a value decide's
// review-records accepts as the side of the cross-check, coverage, and
// merge-gate modes, which the procedures pass it to. The side is checked by
// running decide, not against a copy of the accepted values.
func TestCrossCheckKindTable(t *testing.T) {
	t.Parallel()
	section := doctestutil.RequireSection(t, "cross-check-review.md", doctestutil.ReadDoc(t, crossCheckReviewPath), "### The PR kind")
	table := doctestutil.FindTable(section, "SIDE")
	if table == nil {
		t.Fatal(`cross-check-review.md "The PR kind" has no table with a SIDE column`)
	}
	commandCol, sideCol, roleCol := doctestutil.ColumnIndex(table[0], "COMMAND"), doctestutil.ColumnIndex(table[0], "SIDE"), doctestutil.ColumnIndex(table[0], "Role")
	if commandCol < 0 || sideCol < 0 || roleCol < 0 || len(table) < 2 {
		t.Fatalf("the PR kind table has no COMMAND, SIDE, or Role column, or no row: %q", table)
	}
	mapping := doctestutil.FindTable(doctestutil.RequireSection(t, "_context.md", doctestutil.ReadDoc(t, contextPath), "### Harness model mapping"), "Verification pattern")
	if mapping == nil {
		t.Fatal(`_context.md has no "Harness model mapping" table`)
	}
	mappingRoleCol := doctestutil.ColumnIndex(mapping[0], "Role")
	if mappingRoleCol < 0 {
		t.Fatal(`_context.md's "Harness model mapping" table has no Role column`)
	}
	roles := make(map[string]struct{})
	for _, row := range mapping[1:] {
		roles[doctestutil.StripBackticks(row[mappingRoleCol])] = struct{}{}
	}
	form := seenRangeForm(t)
	for _, row := range table[1:] {
		command := doctestutil.StripBackticks(row[commandCol])
		if _, ok := roles[doctestutil.StripBackticks(row[roleCol])]; !ok {
			t.Errorf("PR kind %s names the role %s, which no row of _context.md's mapping table has", command, row[roleCol])
		}
		side, role := doctestutil.StripBackticks(row[sideCol]), doctestutil.StripBackticks(row[roleCol])
		if want := map[string]string{"heavy": "cross-check", "light": "cross-check-light"}[side]; want != role {
			t.Errorf("PR kind %s names the side %q with the role %q; that side goes with the role %q", command, side, role, want)
		}
		f := newRRFixture(t, form)
		f.work("c1")
		for _, args := range [][]string{
			{"cross-check", "launch", f.head(), rrMarkersPlan, side},
			{"coverage", "none", f.head(), rrMarkersPlan, side},
			{"merge-gate", "none", f.head(), rrMarkersPlan, side},
		} {
			if run := f.runReviewRecords(args); run.code != 0 {
				t.Errorf("PR kind %s names the side %q, which the %s mode rejects: %v", command, side, args[0], run)
			}
		}
	}
}

// cliAttemptsCases are the cli-attempts mode's cases.
func cliAttemptsCases() []rrCase {
	headArg := func(f *rrFixture) []string { return []string{f.head()} }
	none := func(*rrFixture) []string { return []string{"NONE"} }
	some := func(*rrFixture) []string { return []string{"SOME"} }
	return []rrCase{
		{name: "no commits", setup: headArg, want: none},
		{name: "work commit without attempt lines", setup: func(f *rrFixture) []string {
			f.work("c1")
			return headArg(f)
		}, want: none},
		{name: "Local CLI reviewed line", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			return headArg(f)
		}, want: some},
		// Range checks are not performed by cli-attempts: a syntactically
		// valid line counts even when its SHAs resolve to nothing.
		{name: "Local CLI reviewed line with unresolvable SHAs", setup: func(f *rrFixture) []string {
			f.record("record", f.seen("000000000000", "111111111111", "coderabbit"))
			return headArg(f)
		}, want: some},
		{name: "Local CLI review not run coderabbit failure", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.localNotRunKind(f.mb, c1, "rate_limit"))
			return headArg(f)
		}, want: some},
		{name: "Local CLI review not run coderabbit reason with spaces and parens", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.localNotRunKind(f.mb, c1, "rate limit (retry)"))
			return headArg(f)
		}, want: some},
		{name: "Local CLI review attempt started line", setup: func(f *rrFixture) []string {
			f.record("start", f.forms.attemptStarted)
			return headArg(f)
		}, want: some},
		// An attempt record on an ancestor commit (not HEAD) still reports SOME.
		{name: "attempt record on ancestor commit before later work", setup: func(f *rrFixture) []string {
			f.record("start", f.forms.attemptStarted)
			f.work("later work")
			return headArg(f)
		}, want: some},
		// Fix-range lines do not count as attempt records.
		{name: "fix-range lines only", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("fixes",
				f.localFixesAfterAttempt(c1, fix),
				strings.Replace(f.localNotRun(c1, fix), "(coderabbit: other)", "(after the second attempt, reviewed by coderabbit)", 1),
				f.crossCheckFixes(c1, fix),
				f.mergeGateFixes(c1, fix))
			return headArg(f)
		}, want: none},
		{name: "indented, quoted, and malformed attempt lines ignored", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("noise",
				"  "+f.forms.attemptStarted,
				f.forms.attemptStarted+" extra",
				"see "+f.forms.attemptStarted,
				"  "+f.seen(f.mb, c1, "coderabbit"),
				f.seen(f.mb, c1, "codex"),
				strings.Replace(f.localNotRun(f.mb, c1), "(coderabbit: other)", "(coderabbit)", 1),
				strings.TrimSuffix(f.localNotRun(f.mb, c1), ")"))
			return headArg(f)
		}, want: none},
		// Attempt lines on origin/main are outside origin/main..HEAD.
		{name: "attempt line on origin/main only", setup: func(f *rrFixture) []string {
			f.git("switch", "-q", "--detach", "refs/remotes/origin/main")
			f.record("main attempt", f.forms.attemptStarted)
			newMain := f.head()
			f.git("update-ref", "refs/remotes/origin/main", newMain)
			f.git("switch", "-q", "-C", "feature", newMain)
			f.work("c1")
			return headArg(f)
		}, want: none},
		{name: "without _context.md", context: func(*testing.T) string { return "" }, setup: func(f *rrFixture) []string {
			f.work("c1")
			return headArg(f)
		}, want: none},
		// Argument failures.
		{name: "no arguments", setup: func(*rrFixture) []string { return nil }},
		{name: "too many arguments", setup: func(f *rrFixture) []string { return []string{f.head(), "extra"} }},
		{name: "HEAD of another form", setup: func(*rrFixture) []string { return []string{"HEAD"} }},
		{name: "HEAD names no commit", setup: func(*rrFixture) []string { return []string{strings.Repeat("0", 40)} }},
	}
}

// TestReviewRecordsCliAttempts runs decide's review-records cli-attempts mode
// on fixture repositories.
func TestReviewRecordsCliAttempts(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)
	forms := readCrossCheckForms(t)
	runRRCases(t, "cli-attempts", "FAIL\n", form, forms, cliAttemptsCases())
}

// crossCheckFixesCases are the cross-check-fixes mode's cases.
func crossCheckFixesCases() []rrCase {
	headArg := func(f *rrFixture) []string { return []string{f.head()} }
	none := func(*rrFixture) []string { return []string{"NONE"} }
	list := func(f *rrFixture, ids ...string) []string {
		out := []string{"LIST " + strconv.Itoa(len(ids))}
		for _, id := range ids {
			subject := strings.TrimSpace(f.gitRaw("log", "-1", "--format=%s", id))
			out = append(out, id[:12]+" "+subject)
		}
		return out
	}
	return []rrCase{
		{name: "no commits", setup: headArg, want: none},
		{name: "no Cross-check fixes lines", setup: func(f *rrFixture) []string {
			f.work("c1")
			return headArg(f)
		}, want: none},
		{name: "single fix commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix 1")
			f.record("record", f.crossCheckFixes(c1, fix))
			return headArg(f)
		}, want: func(f *rrFixture) []string { return list(f, f.rev("HEAD~1")) }},
		{name: "multiple overlapping fix ranges deduplicated in reverse topo order", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix1 := f.work("fix 1")
			fix2 := f.work("fix 2")
			f.record("record 1", f.crossCheckFixes(c1, fix2), f.crossCheckFixes(fix1, fix2))
			r1 := f.head()
			fix3 := f.work("fix 3")
			f.record("record 2", f.crossCheckFixes(r1, fix3))
			return headArg(f)
		}, want: func(f *rrFixture) []string { return list(f, f.rev("HEAD~4"), f.rev("HEAD~3"), f.rev("HEAD~1")) }},
		{name: "widened START before a merge of origin/main", setup: func(f *rrFixture) []string {
			f.work("c1")
			fix := f.work("fix before merge")
			f.record("record", f.crossCheckFixes(f.mb, fix))
			f.mainMerge("m2")
			return headArg(f)
		}, want: func(f *rrFixture) []string { return list(f, f.rev("HEAD~3"), f.rev("HEAD~2")) }},
		// Merge commits inside a valid Cross-check fixes range are omitted:
		// only single-parent commits are listed.
		{name: "merge commit inside range excluded", setup: func(f *rrFixture) []string {
			f.work("c1")
			f.mainMerge("m2")
			fix := f.work("fix after merge")
			mb := strings.TrimSpace(f.git("merge-base", "refs/remotes/origin/main", "HEAD"))
			f.record("record", f.crossCheckFixes(mb, fix))
			return headArg(f)
		}, want: func(f *rrFixture) []string { return list(f, f.rev("HEAD~3"), f.rev("HEAD~1")) }},
		{name: "empty range and merge-only range return NONE", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			merge := f.mainMerge("m2")
			f.record("record", f.crossCheckFixes(c1, c1), f.crossCheckFixes(c1, merge))
			return headArg(f)
		}, want: none},
		{name: "Merge gate fixes and local not-run lines ignored", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("record",
				f.mergeGateFixes(c1, fix),
				f.localNotRun(c1, fix),
				f.localFixesAfterAttempt(c1, fix),
				f.seen(c1, fix, "coderabbit"))
			return headArg(f)
		}, want: none},
		{name: "indented, quoted, and malformed Cross-check fixes lines ignored", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			line := f.crossCheckFixes(c1, fix)
			f.record("noise", "  "+line, line+" extra", "see "+line, strings.Replace(line, c1[:12], "not-hex", 1))
			return headArg(f)
		}, want: none},
		{name: "Cross-check fixes line on origin/main ignored", setup: func(f *rrFixture) []string {
			f.git("switch", "-q", "--detach", "refs/remotes/origin/main")
			c1 := f.work("main fix")
			f.record("main record", f.crossCheckFixes(f.mb, c1))
			newMain := f.head()
			f.git("update-ref", "refs/remotes/origin/main", newMain)
			f.git("switch", "-q", "-C", "feature", newMain)
			f.work("branch work")
			return headArg(f)
		}, want: none},
		{name: "without _context.md", context: func(*testing.T) string { return "" }, setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("record", f.crossCheckFixes(c1, fix))
			return headArg(f)
		}, want: func(f *rrFixture) []string { return list(f, f.rev("HEAD~1")) }},
		// Range-check failures fail closed even when another valid line is present.
		// Individual checkedRange/resolve12 sub-checks are covered by
		// TestReviewRecordsCoverage.
		{name: "unresolvable SHA fails even alongside valid line", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("record", f.crossCheckFixes(c1, fix), f.crossCheckFixes("000000000000", "111111111111"))
			return headArg(f)
		}},
		{name: "START outside branch including origin/main fails", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.crossCheckFixes(f.m0, c1))
			return headArg(f)
		}},
		// Argument failures.
		{name: "no arguments", setup: func(*rrFixture) []string { return nil }},
		{name: "too many arguments", setup: func(f *rrFixture) []string { return []string{f.head(), "extra"} }},
		{name: "HEAD of another form", setup: func(*rrFixture) []string { return []string{"HEAD"} }},
		{name: "HEAD names no commit", setup: func(*rrFixture) []string { return []string{strings.Repeat("0", 40)} }},
	}
}

// TestReviewRecordsCrossCheckFixes runs decide's review-records
// cross-check-fixes mode on fixture repositories.
func TestReviewRecordsCrossCheckFixes(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)
	forms := readCrossCheckForms(t)
	runRRCases(t, "cross-check-fixes", "FAIL\n", form, forms, crossCheckFixesCases())
}
