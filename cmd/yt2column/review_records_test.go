//go:build test

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
	"github.com/isseis/yt2column/internal/snapshottest"
)

// reviewRecordsPath is the work tree's copy of the review records script.
// The tests run it directly to check its behavior; that the command
// documents run only origin/main's copy is TestReviewRecordsCallSite's
// concern.
const reviewRecordsPath = "../../.claude/commands/_lib/review-records.sh"

// runReviewRecords runs the review records script with bash and decide's
// review-records subcommand on the same arguments, the commit
// refs/remotes/origin/main names standing for the one the launcher resolves.
// It fails t unless both print the same standard output, both exit 0 or both
// exit with another status, and both write to standard error or neither
// does, and returns decide's run, so every case of the script's tables
// checks decide's output against its expected values as well. opts.extraEnv reaches the script only; decide reads
// no environment of its own, so a case that adds environment checks decide
// only against a clean run (TestDecideLauncherEnvAndCacheIsolation checks
// that the caller's environment does not reach it).
func (f *gitFixture) runReviewRecords(bash scriptBash, args []string, opts scriptRunOptions) scriptRun {
	f.t.Helper()
	scriptRes := f.runScript(bash, reviewRecordsPath, args, opts)
	decideRes := f.runDecideTool(f.originMainOID(), append([]string{"review-records"}, args...), opts)
	if decideRes.stdout != scriptRes.stdout || (decideRes.code == 0) != (scriptRes.code == 0) {
		f.t.Fatalf("decide.Run mismatch vs review-records.sh for %q:\n  script: %v\n  decide: %v", args, scriptRes, decideRes)
	}
	if (decideRes.stderr == "") != (scriptRes.stderr == "") {
		f.t.Fatalf("decide.Run stderr presence mismatch vs review-records.sh for %q:\n  script: %v\n  decide: %v", args, scriptRes, decideRes)
	}
	return decideRes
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

// crossCheckReviewPath is the cross-check partial review's procedure, whose
// "Record lines" define the cross-check records the cross-check mode reads.
const crossCheckReviewPath = "../../.claude/commands/_lib/cross-check-review.md"

// crosscheckPath is the standalone cross-check command, which runs the
// review-range mode.
const crosscheckPath = "../../.claude/commands/crosscheck.md"

// recordTableForm returns the form of the record line named line in a
// record-line table of section: the first code span of the second cell of
// the row whose first cell is the code span line. It fails t unless the form
// holds each of placeholders once. The fixtures write their lines from the
// forms, so a form a document changes and the script does not follow fails
// the tests.
func recordTableForm(t *testing.T, where, section, line string, placeholders ...string) string {
	t.Helper()
	for row := range strings.Lines(section) {
		cells := strings.Split(strings.TrimSpace(row), " | ")
		if len(cells) < 2 || cells[0] != "| `"+line+"`" {
			continue
		}
		form, ok := firstCodeSpan(cells[1])
		if !ok {
			break
		}
		for _, placeholder := range placeholders {
			if strings.Count(form, placeholder) != 1 {
				t.Fatalf("the form %q of %s does not hold %s once", form, line, placeholder)
			}
		}
		return form
	}
	t.Fatalf("%s has no `%s` row with a form", where, line)
	return ""
}

// localReviewStep7 returns step 7 of local-cli-review.md's procedure, whose
// table defines the local CLI review's record lines.
func localReviewStep7(t *testing.T) string {
	t.Helper()
	procedure := requireSection(t, "local-cli-review.md", doctestutil.ReadDoc(t, localReviewPath), "## Procedure")
	return procedureStep(procedure, 7)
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
	bash       scriptBash
	contextDoc string
	m0, mb     string
}

// sibling returns a new fixture with f's forms, bash, and contextDoc, for a
// setup that checks first that another layout changes the output.
func (f *rrFixture) sibling() *rrFixture {
	f.t.Helper()
	s := newRRFixtureWithContext(f.t, f.form, f.contextDoc)
	s.forms, s.bash = f.forms, f.bash
	s.noScripts = f.noScripts
	return s
}

// probe builds a branch with build on a sibling and returns the first line
// the cross-check mode prints for it at launch.
func (f *rrFixture) probe(build func(s *rrFixture)) string {
	f.t.Helper()
	s := f.sibling()
	build(s)
	run := s.runReviewRecords(s.bash, append([]string{"cross-check"}, rrFable(s, "launch")...), scriptRunOptions{})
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

// rrBase is the value of an rrFixture's shared state: the two commits of main.
type rrBase struct{ m0, mb string }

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
	return &rrFixture{
		gitFixture: newGitFixtureFromSnapshot(t, sn),
		form:       form, contextDoc: contextDoc, m0: base.m0, mb: base.mb,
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
func buildRRBase(t *testing.T, dir, contextDoc string) rrBase {
	t.Helper()
	f := newGitFixtureIn(t, dir)
	f.write(rrSource, "m0\n")
	f.commit("m0")
	m0 := f.rev("HEAD")
	f.write(rrMarkersPlan, rrPlanSample(t, "markers.md"))
	f.write(rrSinglePlan, rrPlanSample(t, "single.md"))
	if contextDoc != "" {
		f.write(contextDocRepoPath, contextDoc)
	}
	f.commit("add the plans")
	mb := f.rev("HEAD")
	f.git("update-ref", "refs/remotes/origin/main", mb)
	f.git("switch", "-q", "-c", "feature")
	return rrBase{m0: m0, mb: mb}
}

func (f *rrFixture) head() string {
	f.t.Helper()
	return f.rev("HEAD")
}

// work commits a change to the source file with subject and returns the
// commit.
func (f *rrFixture) work(subject string) string {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.repo, rrSource))
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(rrSource, string(data)+subject+"\n")
	f.commit(subject)
	return f.head()
}

// record makes an empty commit whose message is subject and body.
func (f *rrFixture) record(subject string, body ...string) {
	f.t.Helper()
	message := subject
	if len(body) > 0 {
		message += "\n\n" + strings.Join(body, "\n")
	}
	f.git("commit", "-q", "--allow-empty", "-m", message)
}

// seen is a seen-range line for start..end reviewed by cli, in the form of
// local-cli-review.md.
func (f *rrFixture) seen(start, end, cli string) string {
	return strings.NewReplacer("<START12>", start[:12], "<END12>", end[:12], "(coderabbit)", "("+cli+")").Replace(f.form)
}

// plan writes the sample to the plan at path and commits it alone.
func (f *rrFixture) plan(path, sample string) {
	f.t.Helper()
	f.write(path, rrPlanSample(f.t, sample))
	f.commit("update the plan with " + sample)
}

// merge merges the branch side into the current branch and returns the merge
// commit.
func (f *rrFixture) merge(side string) string {
	f.t.Helper()
	f.git("merge", "-q", "--no-ff", "--no-edit", side)
	return f.head()
}

// side makes a commit on a new branch name forked from base, with a change
// to its own file, comes back to feature, and returns the commit.
func (f *rrFixture) side(name, base string) string {
	f.t.Helper()
	f.git("switch", "-q", "-c", name, base)
	f.write(name+".txt", name+"\n")
	f.commit(name)
	commit := f.head()
	f.git("switch", "-q", "feature")
	return commit
}

// mainMerge moves origin/main on by a commit adding docs/<name>.md, merges it
// into feature, and returns the merge commit after checking that it is a
// confirmable merge commit: exactly two parents, the first the branch's head
// before the merge (a branch commit or the merge-base), the second the new
// origin/main.
func (f *rrFixture) mainMerge(name string) string {
	f.t.Helper()
	first := f.head()
	f.git("switch", "-q", "--detach", "refs/remotes/origin/main")
	f.write("docs/"+name+".md", name+"\n")
	f.commit(name)
	next := f.head()
	f.git("switch", "-q", "feature")
	f.git("update-ref", "refs/remotes/origin/main", next)
	merge := f.merge(next)
	parents := strings.Fields(f.git("rev-list", "--parents", "-n", "1", merge))
	branch := strings.Fields(f.git("rev-list", merge, "^refs/remotes/origin/main"))
	base := strings.TrimSpace(f.git("merge-base", merge, "refs/remotes/origin/main"))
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
	old := f.rev("refs/remotes/origin/main")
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
	return merge
}

// partial is the output for the unseen commits ids: PARTIAL with their
// count, then each as "<12-hex-id> <subject>" in the order git rev-list
// --reverse lists the branch.
func (f *rrFixture) partial(ids ...string) []string {
	f.t.Helper()
	out := []string{"PARTIAL " + strconv.Itoa(len(ids))}
	for c := range strings.FieldsSeq(f.git("rev-list", "--reverse", "HEAD", "^refs/remotes/origin/main")) {
		if slices.Contains(ids, c) {
			subject := strings.TrimSpace(f.git("log", "-1", "--format=%s", c))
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
	env     func(f *rrFixture) []string
	want    func(f *rrFixture) []string
	prep    rrPrep
}

// rrPrep says how a case's setup runs. The zero value shares it: setup makes
// only git commits, so it is built once per test function, mode, and case,
// and each bash copies the result; a setup that runs the script (a probe)
// fails the case instead of running in an arbitrary bash.
type rrPrep int

const (
	// rrPrepShared builds the setup once and copies it for each bash.
	rrPrepShared rrPrep = iota
	// rrPrepPerBash runs the setup in each bash's case: it runs the script
	// (requireProbe), so its result depends on the bash.
	rrPrepPerBash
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
		// coverage (and unreviewed) must not depend on origin/main:_context.md.
		{name: "without _context.md", context: func(*testing.T) string { return "" }, setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			return rrNone(f, "")
		}, want: rrAll},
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
			// from the commit object before review-records.sh reads it.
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
		{name: "merge commit inside a seen range", setup: func(f *rrFixture) []string {
			f.side("side", f.mb)
			merge := f.merge("side")
			f.record("record", f.seen(f.mb, merge, "coderabbit"))
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~1")) }},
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
		// past the line's START. coverage keeps its START check, so the line
		// is not read and c1 is unseen, as is the merge commit.
		{name: "seen range from the old merge-base before a merge", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.record("record", f.seen(f.mb, c1, "coderabbit"))
			f.mainMerge("m2")
			return rrNone(f, "")
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD~2"), f.rev("HEAD")) }},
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
		// Opus review's decision script reads it.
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
		// same: the script reads blobs, not diffs.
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
		{name: "PLAN of another form", setup: func(f *rrFixture) []string {
			return rrNone(f, "../"+rrMarkersPlan)
		}},
		{name: "too many arguments", setup: func(f *rrFixture) []string {
			return append(rrNone(f, rrMarkersPlan), "extra")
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
		// The environment. GIT_DIR and GIT_WORK_TREE name a second fixture,
		// which has no HEAD commit of this one, so a script that honored
		// them would fail.
		{name: "GIT_ variables", setup: unseenAfterSeen, env: func(f *rrFixture) []string {
			other := newRRFixture(f.t, f.form)
			return []string{"GIT_DIR=" + filepath.Join(other.repo, ".git"), "GIT_WORK_TREE=" + other.repo}
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		// A function named command, which only env -i drops, would stop every
		// git the script runs.
		{name: "clean environment variable preset", setup: unseenAfterSeen, env: func(*rrFixture) []string {
			return []string{
				"REVIEW_RECORDS_CLEAN_ENV=1", "BASH_FUNC_command%%=() { return 0; }",
			}
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "exported functions", setup: unseenAfterSeen, env: func(*rrFixture) []string {
			return []string{
				"BASH_FUNC_git%%=() { return 0; }",
				"BASH_FUNC_awk%%=() { return 0; }",
				"BASH_FUNC_printf%%=() { builtin printf 'ALL\\n'; }",
			}
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
		{name: "BASH_ENV", setup: unseenAfterSeen, env: func(f *rrFixture) []string {
			bashEnv := filepath.Join(f.home, "bash-env")
			// command is not one of the functions the script unsets, so
			// only env -i (which drops BASH_ENV) keeps it out.
			fake := "command() { return 0; }\n"
			if err := os.WriteFile(bashEnv, []byte(fake), 0o600); err != nil {
				f.t.Fatalf("write BASH_ENV: %v", err)
			}
			return []string{"BASH_ENV=" + bashEnv}
		}, want: func(f *rrFixture) []string { return f.partial(f.rev("HEAD")) }},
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
func rrConfigBranch(f *rrFixture) []string {
	// The attribute names a driver only the diff driver scenario defines.
	f.write(".gitattributes", "*.md diff=upper\n")
	f.commit("attributes")
	f.record("record", f.seen(f.mb, f.head(), "coderabbit"))
	f.plan(rrMarkersPlan, "markers-created.md")
	c := f.work("c1")
	f.record("record", f.seen(f.mb, c, "coderabbit"))
	f.write("caf\u00e9.txt", "x\n")
	f.commit("unseen caf\u00e9")
	return rrNone(f, rrMarkersPlan)
}

// rrConfigGroup is the shared state of one group of configuration scenarios:
// the branch the build made, the arguments it returned, and the commits of
// the fixture it started from. The repository is under "state/repo" of the
// snapshot's directory.
type rrConfigGroup struct {
	args   []string
	m0, mb string
}

// rrConfigGroupKind is the kind of the group branches. A group's branch does
// not depend on the bash, so both bashes of a test share it. The scripts are
// not run while it is built (the build only makes commits).
var rrConfigGroupKind = snapshottest.NewKind("rrConfigBranch", func(g rrConfigGroup) rrConfigGroup {
	g.args = slices.Clone(g.args)
	return g
})

// rrBeforeRun is the shared result of the script run without any setting, in
// one bash: which bash ran it, and what it printed and returned.
type rrBeforeRun struct {
	bashPath string
	run      scriptRun
}

// rrBeforeRunKind is the kind of the runs without a setting. Its key holds
// the bash's name, so each bash runs the script itself once per group.
var rrBeforeRunKind = snapshottest.NewKind[rrBeforeRun]("rrConfigBeforeRun", nil)

// loadRRConfigGroup returns the shared branch of the group groupKey names,
// built by build over a copy of the rrFixture state with contextDoc.
func loadRRConfigGroup(t *testing.T, groupKey []string, form string, forms crossCheckForms, contextDoc string,
	build func(*rrFixture) []string,
) snapshottest.Snapshot[rrConfigGroup] {
	t.Helper()
	return snapshottest.Load(t, snapshotStore, rrConfigGroupKind, groupKey, func(bt *testing.T, dir string) rrConfigGroup {
		f := newRRBuildFixture(bt, dir, form, forms, contextDoc)
		args := build(f)
		return rrConfigGroup{args: args, m0: f.m0, mb: f.mb}
	})
}

// newRRBuildFixture returns the fixture a shared state is built on: a copy of
// the rrFixture state with contextDoc under "state" of dir, with the builder's
// own HOME and TMPDIR, and marked so that it cannot run a script.
func newRRBuildFixture(bt *testing.T, dir, form string, forms crossCheckForms, contextDoc string) *rrFixture {
	bt.Helper()
	bs := loadRRBase(bt, contextDoc)
	stateDir := filepath.Join(dir, "state")
	bs.CopyTo(bt, stateDir)
	b := bs.Value()
	return &rrFixture{
		gitFixture: &gitFixture{t: bt, home: bt.TempDir(), tmp: bt.TempDir(), repo: filepath.Join(stateDir, "repo"), noScripts: true},
		form:       form, forms: forms, contextDoc: contextDoc, m0: b.m0, mb: b.mb,
	}
}

// rrFixtureOverGroup returns a fixture of t over a copy of the group branch.
func rrFixtureOverGroup(t *testing.T, sn snapshottest.Snapshot[rrConfigGroup], form string, forms crossCheckForms, contextDoc string) *rrFixture {
	t.Helper()
	g := sn.Value()
	return &rrFixture{
		gitFixture: newGitFixtureFromSnapshotAt(t, sn, "state/repo"),
		form:       form, forms: forms, contextDoc: contextDoc, m0: g.m0, mb: g.mb,
	}
}

// checkConfigScenarios runs mode on the branch build makes, in a fixture
// started from the real _context.md, without and with each git configuration
// scenario in each scope, and checks that the setting changes plain git's
// output but not the script's. base is the start of the output without the
// setting; a branch on which the script prints another output fails the
// scenario, so a branch that no longer exercises the reading does not pass
// with nothing compared.
//
// The branch is built once per group and copied into each scenario. The run
// without a setting is made once per group and bash, in that bash, on a copy
// of the branch; each scenario compares its own run in its own bash with it.
func checkConfigScenarios(t *testing.T, name string, bash scriptBash, form string, forms crossCheckForms,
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
				before := snapshottest.Load(t, snapshotStore, rrBeforeRunKind, append(slices.Clone(groupKey), bash.name),
					func(bt *testing.T, dir string) rrBeforeRun {
						f := rrFixtureOverGroupAt(bt, group, dir, form, forms, contextDoc)
						args := append([]string{mode}, group.Value().args...)
						want := f.runReviewRecords(bash, args, scriptRunOptions{})
						if prefix := base(f); want.code != 0 || !strings.HasPrefix(want.stdout, prefix) {
							bt.Fatalf("without a setting the script did not print %q, so the scenarios of %s checks nothing: %v", prefix, name, want)
						}
						return rrBeforeRun{bashPath: bash.path, run: want}
					}).Value()
				if before.bashPath != bash.path {
					t.Fatalf("the run without a setting used %s, not this scenario's %s", before.bashPath, bash.path)
				}
				f := rrFixtureOverGroup(t, group, form, forms, contextDoc)
				args := append([]string{mode}, group.Value().args...)
				want := before.run
				plainBefore := f.git(s.plain...)
				file := filepath.Join(f.repo, ".git", "config")
				if scope == "global" {
					file = filepath.Join(f.home, ".gitconfig")
				}
				f.git("config", "--file", file, s.config[0], s.config[1])
				if after := f.git(s.plain...); after == plainBefore {
					t.Fatalf("%s does not change plain git's output %q, so the scenario checks nothing", s.name, plainBefore)
				}
				if got := f.runReviewRecords(bash, args, scriptRunOptions{}); got != want {
					t.Errorf("with %s set the script printed %v, without it %v", s.name, got, want)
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
	return &rrFixture{
		gitFixture: &gitFixture{t: bt, home: bt.TempDir(), tmp: bt.TempDir(), repo: filepath.Join(copyDir, "state", "repo")},
		form:       form, forms: forms, contextDoc: contextDoc, m0: g.m0, mb: g.mb,
	}
}

// runRRCases executes every case in cases under mode and bash, checking
// fail-closed output failOut (exit 1 with diagnostic) when want is nil and
// exact stdout (exit 0) otherwise.
func runRRCases(t *testing.T, bash scriptBash, mode, failOut, form string, forms crossCheckForms, cases []rrCase) {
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
			case rrPrepPerBash:
				f = newRRFixtureWithContext(t, form, contextDoc)
				f.forms, f.bash = forms, bash
				setupArgs = c.setup(f)
			case rrPrepShared:
				sn := loadRRCase(t, []string{top, mode, c.name, contextDoc}, c, form, forms, contextDoc)
				f = rrFixtureOverGroup(t, sn, form, forms, contextDoc)
				f.bash = bash
				setupArgs = sn.Value().args
			default:
				t.Fatalf("case %q has an unknown preparation kind %d", c.name, c.prep)
			}
			args := append([]string{mode}, setupArgs...)
			var opts scriptRunOptions
			if c.env != nil {
				opts.extraEnv = c.env(f)
			}
			run := f.runReviewRecords(bash, args, opts)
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
		return rrConfigGroup{args: c.setup(bf), m0: bf.m0, mb: bf.mb}
	})
}

// rrCaseKind is the kind of the prepared state of a shared case; it reuses
// rrConfigGroup's shape (the arguments setup returned and the fixture's
// commits).
var rrCaseKind = snapshottest.NewKind("rrCase", func(g rrConfigGroup) rrConfigGroup {
	g.args = slices.Clone(g.args)
	return g
})

// TestReviewRecordsCoverage runs the coverage mode of the review records
// script on fixture repositories: the commits judged, the checks of a
// seen-range line, the plan checkbox commits, the failures, and that the
// caller's environment and git configuration change nothing. Each case runs
// with each bash scriptBashes returns.
//
// Some guards back each other, so breaking one alone fails no case:
// unsetting the GIT_ variables (env -i drops them too), reading lines only
// from origin/main..HEAD (END must be a branch commit and an ancestor of
// the line's commit), the check that END is a branch commit (a range whose
// END origin/main reaches covers no branch commit), resolving a prefix only
// as an ID (the ref check rejects a prefix a ref is named after), the check
// that PLAN is given (the changed path must equal it), and the check that
// END is not the line's own commit (a message cannot name its own commit).
//
// Most configuration scenarios and the attributes case guard the reading
// through plumbing commands, which no such setting reaches today: they fail
// only when the script starts reading through a porcelain diff. Only
// core.abbrev and i18n.logOutputEncoding reach a command the script runs
// (git log for the listed subjects).
// filterBash3Cases returns cases unchanged for path-bash or when bash3AllEnabled()
// is set; for bin-bash-3 by default, it returns only the representative cases in
// keep. It always checks that every name in keep exists in cases so renamed or
// removed cases fail immediately on every platform.
func filterBash3Cases(t *testing.T, bash scriptBash, cases []rrCase, keep map[string]struct{}) []rrCase {
	t.Helper()
	found := make(map[string]struct{}, len(keep))
	var filtered []rrCase
	for _, c := range cases {
		if _, ok := keep[c.name]; ok {
			found[c.name] = struct{}{}
			filtered = append(filtered, c)
		}
	}
	for name := range keep {
		if _, ok := found[name]; !ok {
			t.Fatalf("bin-bash-3 subset names %q, which is not in cases", name)
		}
	}
	if bash.name != "bin-bash-3" || bash3AllEnabled() {
		return cases
	}
	return filtered
}

var (
	bash3CoverageSubset = map[string]struct{}{
		"seen by coderabbit":                            {},
		"commit after the seen range":                   {},
		"PR created in a marker section":                {},
		"PR merged and next branch in a marker section": {},
		"CRLF plan": {},
		"abbreviation that is also a branch name":  {},
		"LAST_REVIEWED limits the commits judged":  {},
		"LAST_REVIEWED is not an ancestor of HEAD": {},
		"HEAD of another form":                     {},
		"PLAN of another form":                     {},
		"no origin/main":                           {},
		"START outside the branch":                 {},
		"GIT_ variables":                           {},
		"clean environment variable preset":        {},
		"exported functions":                       {},
		"BASH_ENV":                                 {},
	}

	bash3UnreviewedSubset = map[string]struct{}{
		"merge commit inside a seen range":                  {},
		"seen range from the old merge-base before a merge": {},
		"README.en.md and a CHECKS fix after the record":    {},
		"HEAD of another form":                              {},
	}

	bash3CrossCheckSubset = map[string]struct{}{
		"no record":               {},
		"legacy Fable run record": {},
		"new Cross-check run record with Antigravity model":                      {},
		"not run record with its cost":                                           {},
		"not run record without a cost":                                          {},
		"work after the record":                                                  {},
		"README.en.md after the record":                                          {},
		"plan checkbox after the record":                                         {},
		"fix inside a not-run line of the record's commit":                       {},
		"work after the Cross-check mark at the checkpoint":                      {},
		"implementation record after the mark":                                   {},
		"merge check after the merge":                                            {},
		"not run merge check with wrong-model and legacy not-opus":               {},
		"fix of the merge check seen by a CLI":                                   {},
		"record from a merge-base origin/main moved past":                        {},
		"parent of the first missing commit behind the merge-base":               {},
		"merge check naming a merge whose first parent is behind the merge-base": {},
		"ENTRY of another form":                                                  {},
		"heavy side with a light model alone":                                    {},
		"heavy side skips a later light record":                                  {},
		"SIDE empty":                                                             {},
	}

	bash3PatternSubset = map[string]struct{}{
		"48-char suffix accepted":          {},
		"49-char suffix rejected":          {},
		"empty suffix rejected":            {},
		"uppercase suffix rejected":        {},
		"prefix dot is not regex wildcard": {},
		"exact dot literal matches":        {},
	}

	bash3GrammarSubset = map[string]struct{}{
		"wrong header":        {},
		"missing _context.md": {},
		"zero high patterns":  {},
	}

	bash3FableAliasSubset = map[string]struct{}{
		"VALID with Cross-check record":      {},
		"fail-closed on missing _context.md": {},
	}

	bash3OverlapSubset = map[string]struct{}{
		"literal and prefix overlap":            {},
		"prefixes 48 characters apart accepted": {},
	}
)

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

// filterOverlapCases keeps bash3OverlapSubset alone for bin-bash-3, as
// filterBash3Cases does for rrCase.
func filterOverlapCases(t *testing.T, bash scriptBash, cases []patternOverlapCase) []patternOverlapCase {
	t.Helper()
	var kept []patternOverlapCase
	for _, c := range cases {
		if _, ok := bash3OverlapSubset[c.name]; ok {
			kept = append(kept, c)
		}
	}
	if len(kept) != len(bash3OverlapSubset) {
		t.Fatalf("bin-bash-3 overlap subset names a case that is not in cases")
	}
	if bash.name != "bin-bash-3" || bash3AllEnabled() {
		return cases
	}
	return kept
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

func TestReviewRecordsCoverage(t *testing.T) {
	t.Parallel()
	for _, tool := range []string{"git", "awk", "tr"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s is not on PATH: %v", tool, err)
		}
	}
	form := seenRangeForm(t)
	for _, bash := range scriptBashes(t) {
		t.Run(bash.name, func(t *testing.T) {
			t.Parallel()
			runRRCases(t, bash, "coverage", "PARTIAL\n", form, crossCheckForms{},
				filterBash3Cases(t, bash, coverageCases(), bash3CoverageSubset))
			if bash.name != "bin-bash-3" || bash3AllEnabled() {
				checkConfigScenarios(t, "git config", bash, form, crossCheckForms{},
					"coverage", rrConfigBranch, func(*rrFixture) string { return "PARTIAL 1\n" })
			}
		})
	}
}

// unreviewedOverrides are the outputs of the coverage cases that the two
// differences of unreviewed change.
var unreviewedOverrides = map[string]func(*rrFixture) []string{
	// A merge commit inside a seen range is seen.
	"merge commit inside a seen range": rrAll,
	// The widened START check reads the line, so only the merge is unseen
	// (the shape of PR #987).
	"seen range from the old merge-base before a merge": func(f *rrFixture) []string {
		return f.partial(f.rev("HEAD"))
	},
}

// unreviewedCases are the cases of the unreviewed mode beyond the coverage
// cases it reuses. Their setups return the arguments of unreviewed.
func unreviewedCases() []rrCase {
	head := func(f *rrFixture) []string { return []string{f.head()} }
	return []rrCase{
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

// TestReviewRecordsUnreviewed runs the unreviewed mode of the review records
// script. It reuses the small set of coverage cases that exercise unreviewed's
// own differences and argument checks (dropping the leading "none" argument),
// plus unreviewedCases for the unreviewed-specific behaviors. Shared judge_seen,
// load_branch, environment, and git-config guarantees are verified by
// TestReviewRecordsCoverage. Each case runs with each bash scriptBashes returns.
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
	for _, bash := range scriptBashes(t) {
		t.Run(bash.name, func(t *testing.T) {
			t.Parallel()
			runRRCases(t, bash, "unreviewed", "PARTIAL\n", form, forms,
				filterBash3Cases(t, bash, cases, bash3UnreviewedSubset))
		})
	}
}

// TestReviewRecordsMode checks that a mode other than coverage, unreviewed,
// cross-check, its compatibility alias fable, and review-range fails with no
// output, so a caller reads it as the failure of its mode.
func TestReviewRecordsMode(t *testing.T) {
	t.Parallel()
	for _, bash := range scriptBashes(t) {
		for _, mode := range [][]string{nil, {"Coverage"}, {"Unreviewed"}, {"Cross-check"}, {"Fable"}, {"Review-range"}} {
			f := newRRFixture(t, "")
			run := f.runReviewRecords(bash, mode, scriptRunOptions{})
			if run.code != 1 || run.stdout != "" || run.stderr == "" {
				t.Errorf("%s with mode %q: got %v, want exit 1, no output, and a diagnostic", bash.name, mode, run)
			}
		}
	}
}

// crossCheckForms are the record line forms the cross-check mode reads, from
// the documents that define them: the cross-check records, the checkpoint
// mark, the handoff mark, and the merge check records of
// cross-check-review.md's "Record lines", and the not-run line of
// local-cli-review.md step 7. The legacy Fable lines older branches wrote are
// made from them by legacyFable.
type crossCheckForms struct {
	run, notRun, checkpoint, handoff, localNotRun, mergeRun, mergeNotRun string
}

func readCrossCheckForms(t *testing.T) crossCheckForms {
	t.Helper()
	records := requireSection(t, "cross-check-review.md", doctestutil.ReadDoc(t, crossCheckReviewPath), "## Record lines")
	where := "cross-check-review.md \"Record lines\""
	return crossCheckForms{
		run: recordTableForm(t, where, records, "Cross-check review: run",
			"<START12>", "<END12>", "<model-id>", "<seconds>", "<tokens>"),
		notRun: recordTableForm(t, where, records, "Cross-check review: not run",
			"<START12>", "<END12>", "<reason>", "[; <seconds>s, tokens <tokens>]"),
		checkpoint: recordTableForm(t, where, records, "Cross-check review: checkpoint"),
		handoff:    recordTableForm(t, where, records, "Cross-check review: handoff"),
		localNotRun: recordTableForm(t, "local-cli-review.md step 7", localReviewStep7(t), "Local CLI review: not run",
			"<START12>", "<END12>"),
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
// reason, with the cost when withCost is true and without it otherwise.
func (f *rrFixture) crossCheckNotRun(start, end, reason string, withCost bool) string {
	line := strings.Replace(rrRange(f.forms.notRun, start, end), "<reason>", reason, 1)
	if withCost {
		line = strings.NewReplacer("[", "", "]", "", "<seconds>", "75", "<tokens>", "unknown").Replace(line)
	} else {
		line = strings.Replace(line, "[; <seconds>s, tokens <tokens>]", "", 1)
	}
	return line
}

// fableCheckpoint is the legacy Fable checkpoint mark line.
func (f *rrFixture) fableCheckpoint() string {
	return legacyFable(f.forms.checkpoint)
}

// localNotRun is a local CLI review not-run line for start..end.
func (f *rrFixture) localNotRun(start, end string) string {
	return strings.ReplaceAll(rrRange(f.forms.localNotRun, start, end), "<kind>", "other")
}

// readme commits a change to README.en.md alone.
func (f *rrFixture) readme(content string) {
	f.t.Helper()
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
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "coderabbit"))
			return launch(f)
		}, want: rrValid},
		{name: "fix inside a not-run line of the record's commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("record", f.fableRun(f.mb, c1), f.localNotRun(c1, fix))
			return launch(f)
		}, want: rrValid},
		{name: "fix inside a codex seen range of the record's commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "codex"))
			return launch(f)
		}, want: rrMissing("HEAD~2")},
		{name: "fix with codex and coderabbit seen ranges on the record's commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "codex"), f.seen(f.mb, fix, "coderabbit"))
			return launch(f)
		}, want: rrValid},
		{name: "fix with codex seen range and not-run line on the record's commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, fix, "codex"), f.localNotRun(c1, fix))
			return launch(f)
		}, want: rrValid},
		{name: "fix outside every range of the record's commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			f.work("fix")
			f.record("record", f.fableRun(f.mb, c1), f.seen(f.mb, c1, "coderabbit"))
			return launch(f)
		}, want: rrMissing("HEAD~2")},
		{name: "fix inside a range of a later commit", setup: func(f *rrFixture) []string {
			c1 := f.work("c1")
			fix := f.work("fix")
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
		{name: "work then merge after a record from the merge-base", prep: rrPrepPerBash, setup: func(f *rrFixture) []string {
			f.requireProbe("MERGE 1", func(s *rrFixture) {
				recorded(s)
				s.mainMerge("m2")
			})
			recorded(f)
			f.work("x")
			f.mainMerge("m2")
			return launch(f)
		}, want: rrMissing("refs/remotes/origin/main")},
		{name: "work then merge after a record from a branch commit", prep: rrPrepPerBash, setup: func(f *rrFixture) []string {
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
		{name: "record from the old merge-base ending after the merge", prep: rrPrepPerBash, setup: func(f *rrFixture) []string {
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
		{name: "merge check naming a commit that is not a merge", prep: rrPrepPerBash, setup: func(f *rrFixture) []string {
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
		{name: "merge check naming a merge outside the branch", prep: rrPrepPerBash, setup: func(f *rrFixture) []string {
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
		{name: "merge check naming a merge whose first parent is behind the merge-base", prep: rrPrepPerBash, setup: func(f *rrFixture) []string {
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

// TestReviewRecordsCrossCheck runs the cross-check mode of the review records
// script on fixture repositories: the last record (both Cross-check and legacy
// Fable prefixes), the fixes of the same run, the commits without content, the
// checkpoint mark, the merge commits and the merge check records, model
// pattern matching boundaries, fail-closed _context.md validation, and the
// mode-specific input failures. Shared environment isolation, branch-loading
// failures, and git configuration scenarios are verified by
// TestReviewRecordsCoverage. Each case runs with each bash scriptBashes
// returns (bash 3.2 and bash 4+).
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

	const claudeCrossCheckRow = "| `Claude Code` | `cross-check` | `agent` | `fable` | `claude-fable-*` |"

	for _, bash := range scriptBashes(t) {
		t.Run(bash.name, func(t *testing.T) {
			t.Parallel()
			runRRCases(t, bash, "cross-check", "MISSING\n", form, forms,
				filterBash3Cases(t, bash, crossCheckCases(), bash3CrossCheckSubset))

			t.Run("pattern matching", func(t *testing.T) {
				t.Parallel()
				fencedHeadingContext := realContext + "\n```markdown\n### Harness model mapping\n```\n"

				type matchCase struct {
					name  string
					ctx   string
					model string
					valid bool
				}
				cases := []matchCase{
					{"fenced Harness model mapping heading ignored", fencedHeadingContext, "claude-opus-5-5-medium", true},
				}
				// The pattern cases are shared with TestHighReviewDecision.
				for _, mc := range mappingMatchCases() {
					ctx := replaceContextRow(t, realContext, claudeCrossCheckRow,
						"| `Claude Code` | `cross-check` | `agent` | `fable` | `"+mc.pattern+"` |")
					cases = append(cases, matchCase{mc.name, ctx, mc.model, mc.match})
				}
				foundPat := make(map[string]struct{}, len(bash3PatternSubset))
				for _, tc := range cases {
					if _, ok := bash3PatternSubset[tc.name]; ok {
						foundPat[tc.name] = struct{}{}
					}
				}
				for name := range bash3PatternSubset {
					if _, ok := foundPat[name]; !ok {
						t.Fatalf("bin-bash-3 pattern subset names %q, which is not in cases", name)
					}
				}
				for _, tc := range cases {
					if bash.name == "bin-bash-3" && !bash3AllEnabled() {
						if _, ok := bash3PatternSubset[tc.name]; !ok {
							continue
						}
					}
					t.Run(tc.name, func(t *testing.T) {
						t.Parallel()
						f := newRRFixtureWithContext(t, form, tc.ctx)
						f.forms = forms
						c1 := f.work("c1")
						f.record("record", f.crossCheckRun(f.mb, c1, tc.model))
						run := f.runReviewRecords(bash, append([]string{"cross-check"}, rrFable(f, "launch")...), scriptRunOptions{})
						want := "MISSING " + f.mb + "\n"
						if tc.valid {
							want = "VALID\n"
						}
						if run.code != 0 || run.stdout != want {
							t.Errorf("got %v, want output %q and exit 0", run, want)
						}
					})
				}
			})

			t.Run("heavy and light pattern overlap", func(t *testing.T) {
				t.Parallel()
				for _, tc := range filterOverlapCases(t, bash, patternOverlapCases(t, realContext)) {
					t.Run(tc.name, func(t *testing.T) {
						t.Parallel()
						f := newRRFixtureWithContext(t, form, tc.ctx)
						f.forms = forms
						c1 := f.work("c1")
						f.record("record", f.crossCheckRun(f.mb, c1, "claude-fable-example"))
						run := f.runReviewRecords(bash, append([]string{"cross-check"}, rrFable(f, "launch")...), scriptRunOptions{})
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
					run := f.runReviewRecords(bash, append([]string{"cross-check"}, rrFable(f, "launch")...), scriptRunOptions{})
					if run.code != 0 || run.stdout != "VALID\n" || run.stderr != "" {
						t.Errorf("got %v, want exit 0, stdout VALID, empty stderr", run)
					}
				})

				// The grammar cases are shared with TestHighReviewDecision; the
				// three below hold only for this script, which needs all three
				// sets. Each table empties one set alone, so each case fails
				// only by the check of that set.
				without := func(role string) string {
					return replaceMappingSection(t, realContext, mappingValidTableWithout(t, role))
				}
				cases := append(mappingGrammarCases(t, realContext),
					mappingGrammarCase{"zero cross-check patterns", without("cross-check"), "no cross-check verification pattern"},
					mappingGrammarCase{"zero high patterns", without("high"), "no high-role verification pattern"},
					mappingGrammarCase{"zero cross-check-light patterns", without("cross-check-light"), "no cross-check-light verification pattern"},
				)
				foundGram := make(map[string]struct{}, len(bash3GrammarSubset))
				for _, tc := range cases {
					if _, ok := bash3GrammarSubset[tc.name]; ok {
						foundGram[tc.name] = struct{}{}
					}
				}
				for name := range bash3GrammarSubset {
					if _, ok := foundGram[name]; !ok {
						t.Fatalf("bin-bash-3 grammar subset names %q, which is not in cases", name)
					}
				}
				// Every fail-closed rejection exits 1 with "MISSING\n" on
				// stdout, so matching the stderr diagnostic substring is the
				// only way to verify that each malformed fixture triggered the
				// specific validation rule under test rather than an earlier one.
				for _, tc := range cases {
					if bash.name == "bin-bash-3" && !bash3AllEnabled() {
						if _, ok := bash3GrammarSubset[tc.name]; !ok {
							continue
						}
					}
					t.Run(tc.name, func(t *testing.T) {
						t.Parallel()
						f := newRRFixtureWithContext(t, form, tc.ctx)
						f.forms = forms
						c1 := f.work("c1")
						f.record("record", f.crossCheckRun(f.mb, c1, "claude-opus-5-5-medium"))
						run := f.runReviewRecords(bash, append([]string{"cross-check"}, rrFable(f, "launch")...), scriptRunOptions{})
						if run.code != 1 || run.stdout != "MISSING\n" || !strings.Contains(run.stderr, tc.wantStderr) {
							t.Errorf("got %v, want exit 1, stdout MISSING, stderr containing %q", run, tc.wantStderr)
						}
					})
				}

				t.Run("symlinked _context.md on origin/main", func(t *testing.T) {
					t.Parallel()
					f := newRRFixtureWithContext(t, form, "")
					linkPath := filepath.Join(f.repo, filepath.FromSlash(contextDocRepoPath))
					if err := os.MkdirAll(filepath.Dir(linkPath), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink("target.md", linkPath); err != nil {
						t.Fatal(err)
					}
					f.commit("add symlinked context")
					f.mb = f.head()
					f.git("update-ref", "refs/remotes/origin/main", f.mb)
					run := f.runReviewRecords(bash, append([]string{"cross-check"}, rrFable(f, "launch")...), scriptRunOptions{})
					if run.code != 1 || run.stdout != "MISSING\n" || !strings.Contains(run.stderr, "not a regular file") {
						t.Errorf("got %v, want exit 1, stdout MISSING, stderr containing %q", run, "not a regular file")
					}
				})
			})
		})
	}
}

// TestReviewRecordsFableAlias checks that the migration compatibility alias
// mode "fable" dispatches to the same cross-check logic and fail-closed output
// across both bash 3.2 and bash 4+ (representative VALID and fail-closed
// cases).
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
	for _, bash := range scriptBashes(t) {
		t.Run(bash.name, func(t *testing.T) {
			t.Parallel()
			runRRCases(t, bash, "fable", "MISSING\n", form, forms,
				filterBash3Cases(t, bash, cases, bash3FableAliasSubset))
		})
	}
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

var bash3ReviewRangeSubset = map[string]struct{}{
	"no record": {},
	"run record and contentless commits after it":         {},
	"not run record starting before the run record's END": {},
	"confirmable merge alone after the run record":        {},
	"SIDE left out": {},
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
	for _, bash := range scriptBashes(t) {
		t.Run(bash.name, func(t *testing.T) {
			t.Parallel()
			found := make(map[string]struct{}, len(bash3ReviewRangeSubset))
			for _, c := range cases {
				if _, ok := bash3ReviewRangeSubset[c.name]; ok {
					found[c.name] = struct{}{}
				}
			}
			if len(found) != len(bash3ReviewRangeSubset) {
				t.Fatalf("bin-bash-3 review-range subset names %d cases, %d of them in cases", len(bash3ReviewRangeSubset), len(found))
			}
			for _, c := range cases {
				if bash.name == "bin-bash-3" && !bash3AllEnabled() {
					if _, ok := bash3ReviewRangeSubset[c.name]; !ok {
						continue
					}
				}
				t.Run(c.name, func(t *testing.T) {
					t.Parallel()
					contextDoc := doctestutil.ReadDoc(t, contextPath)
					if c.context != nil {
						contextDoc = c.context(t)
					}
					f := newRRFixtureWithContext(t, form, contextDoc)
					f.forms, f.bash = forms, bash
					args := c.setup(f)
					got := f.runReviewRecords(bash, append([]string{"review-range"}, args...), scriptRunOptions{})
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
						run := f.runReviewRecords(bash, []string{"cross-check", entry, args[0], args[1], args[2]}, scriptRunOptions{})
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
		})
	}
}

// The code block lines a command document may write the review records
// script in: the reading of origin/main's commit, by its full reference so a
// local branch named origin/main cannot stand in; the write-out of that
// commit's copy to <records-script>, by the commit ID the reading printed;
// and the run of that copy.
const (
	reviewRecordsRef           = "git rev-parse --verify 'refs/remotes/origin/main^{commit}'"
	reviewRecordsShow          = "git --no-replace-objects show <origin-main-commit>:.claude/commands/_lib/review-records.sh > <records-script>"
	reviewRecordsRunCoverage   = "bash <records-script> coverage <LAST_REVIEWED> <HEAD> [<PLAN>]"
	reviewRecordsRunRemaining  = "bash <records-script> coverage none <HEAD> [<PLAN>]"
	reviewRecordsRunUnreviewed = "bash <records-script> unreviewed <HEAD> <PLAN>"
	reviewRecordsRunCrossCheck = "bash <records-script> cross-check <ENTRY> <HEAD> <PLAN> <SIDE>"
	reviewRecordsRunRange      = "bash <records-script> review-range <HEAD> <PLAN> <SIDE>"
)

// reviewRecordsNames are the code spans that only name the review records
// script or its placeholder.
var reviewRecordsNames = []string{
	".claude/commands/_lib/review-records.sh", "_lib/review-records.sh", "<records-script>",
}

// TestCrossCheckKindTable checks the values of the PR kind table of
// cross-check-review.md against what reads them: each Role must be a Role of
// the real _context.md's "Harness model mapping" table, so no PR kind names
// a role no harness has a row for (which the launch entry would record as
// not run agent-cannot-call, opening every such PR without a review), and
// each SIDE must be a value the review records script accepts as the
// cross-check mode's fourth argument. The side is checked by running the
// script, not against a copy of the accepted values.
func TestCrossCheckKindTable(t *testing.T) {
	t.Parallel()
	section := requireSection(t, "cross-check-review.md", doctestutil.ReadDoc(t, crossCheckReviewPath), "### The PR kind")
	table := doctestutil.FindTable(section, "SIDE")
	if table == nil {
		t.Fatal(`cross-check-review.md "The PR kind" has no table with a SIDE column`)
	}
	commandCol, sideCol, roleCol := doctestutil.ColumnIndex(table[0], "COMMAND"), doctestutil.ColumnIndex(table[0], "SIDE"), doctestutil.ColumnIndex(table[0], "Role")
	if commandCol < 0 || sideCol < 0 || roleCol < 0 || len(table) < 2 {
		t.Fatalf("the PR kind table has no COMMAND, SIDE, or Role column, or no row: %q", table)
	}
	mapping := doctestutil.FindTable(requireSection(t, "_context.md", doctestutil.ReadDoc(t, contextPath), "### Harness model mapping"), "Verification pattern")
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
	var bash scriptBash
	for _, b := range scriptBashes(t) {
		if b.name == "path-bash" {
			bash = b
		}
	}
	if bash.name == "" {
		t.Fatal("scriptBashes returned no path-bash")
	}
	form := seenRangeForm(t)
	for _, row := range table[1:] {
		command := doctestutil.StripBackticks(row[commandCol])
		if _, ok := roles[doctestutil.StripBackticks(row[roleCol])]; !ok {
			t.Errorf("PR kind %s names the role %s, which no row of _context.md's mapping table has", command, row[roleCol])
		}
		side := doctestutil.StripBackticks(row[sideCol])
		f := newRRFixture(t, form)
		f.work("c1")
		run := f.runReviewRecords(bash, []string{"cross-check", "launch", f.head(), rrMarkersPlan, side}, scriptRunOptions{})
		if run.code != 0 {
			t.Errorf("PR kind %s names the side %q, which the cross-check mode rejects: %v", command, side, run)
		}
	}
}

// TestReviewRecordsCallSite checks that the command documents run the review
// records script only as origin/main's copy: every line of a backquote-fenced
// block that names the script or its placeholder is the write-out or a run,
// and every code span that names them is the name alone. Running the work
// tree's copy would let the branch under review change the decision that
// lets it skip a PR review or a cross-check partial review. The cross-check
// mode is run only by its own name, never by its compatibility alias fable.
// task-pr-handoff.md's Part B step 2.5 and step 3, runpr.md's step 3, and
// cross-check-review.md's
// validity decision, which the launch, checkpoint, and pre-push entries run,
// and crosscheck.md's decision, which runs the review-range mode, have the reading of the reference, the write-out, and the run on
// consecutive lines, so a renamed form does not pass by matching nothing.
// A line that names neither the script nor its placeholder, or a block
// fenced otherwise, is out of its reach.
func TestReviewRecordsCallSite(t *testing.T) {
	t.Parallel()
	for _, rel := range doctestutil.CommandDocs(t, repositoryRoot) {
		blockLines, spans := codeTexts(doctestutil.ReadDoc(t, filepath.Join(repositoryRoot, rel)))
		for i, code := range slices.Concat(blockLines, spans) {
			if !strings.Contains(code, "review-records") && !strings.Contains(code, "<records-script>") {
				continue
			}
			inBlock := i < len(blockLines)
			switch {
			case inBlock && (code == reviewRecordsShow || code == reviewRecordsRunCoverage || code == reviewRecordsRunRemaining || code == reviewRecordsRunUnreviewed || code == reviewRecordsRunCrossCheck || code == reviewRecordsRunRange):
			case !inBlock && slices.Contains(reviewRecordsNames, code):
			default:
				t.Errorf("%s has %q, which neither names the review records script nor writes out or runs origin/main's copy", rel, code)
			}
		}
	}
	for _, site := range []struct {
		name, path, run string
		section         func(*testing.T, string) string
	}{
		{"handoff step 2.5", handoffPath, reviewRecordsRunRemaining, itemSection("\n2.5. ", "\n2.6. ")},
		{"handoff step 3", handoffPath, reviewRecordsRunUnreviewed, itemSection("3. Push and create the PR for the current branch.", "\n4. Run AFTER_CREATE")},
		{"runpr.md's step 3", runprPath, reviewRecordsRunCoverage, headingSection(runprStep3)},
		{"cross-check-review.md's validity decision", crossCheckReviewPath, reviewRecordsRunCrossCheck, headingSection("## The validity decision")},
		{"crosscheck.md's decision", crosscheckPath, reviewRecordsRunRange, headingSection("## Procedure")},
	} {
		blockLines, _ := codeTexts(site.section(t, doctestutil.ReadDoc(t, site.path)))
		if i := slices.Index(blockLines, reviewRecordsShow); i < 1 || i+1 >= len(blockLines) ||
			blockLines[i-1] != reviewRecordsRef || blockLines[i+1] != site.run {
			t.Errorf("%s has no code block lines %q, %q, %q in this order",
				site.name, reviewRecordsRef, reviewRecordsShow, site.run)
		}
	}
}

// Paths of the other documents that define or write record lines.
const (
	highReviewPath = "../../.claude/commands/_lib/high-review.md"
	runplanPath    = "../../.claude/commands/runplan.md"
)

// recordPrefix is a record line's prefix: its text up to and including the
// first colon.
func recordPrefix(t *testing.T, where, line string) string {
	t.Helper()
	prefix, _, ok := strings.Cut(line, ":")
	if !ok {
		t.Fatalf("%s has the record line %q, which has no colon", where, line)
	}
	return prefix + ":"
}

// tableLinePrefixes returns the prefixes of the record lines named in the
// first column of the record-line tables in section, the tables whose
// header's first cell is "Line".
func tableLinePrefixes(t *testing.T, where, section string) []string {
	t.Helper()
	var prefixes []string
	inTable := false
	for row := range strings.Lines(section) {
		trimmed := strings.TrimSpace(row)
		if !strings.HasPrefix(trimmed, "|") {
			inTable = false
			continue
		}
		first, _, ok := strings.Cut(strings.TrimPrefix(trimmed, "| "), " | ")
		if first == "Line" {
			inTable = true
			continue
		}
		if !inTable || !ok || !strings.HasPrefix(first, "`") {
			continue
		}
		if line, found := firstCodeSpan(first); found {
			prefixes = append(prefixes, recordPrefix(t, where, line))
		}
	}
	return prefixes
}

// TestRecordLinePrefixesDistinct checks that the record lines the
// cross-check partial review, the merge check, and the seen-range line add
// cannot be read as an existing record line or as one another: no new prefix
// equals an existing one or another new one, and neither starts with the
// other. The existing prefixes are those of local-cli-review.md step 7's
// table (the seen-range line aside), of the code blocks of high-review.md's
// "Record lines", which _lib/high-review-decision.sh and the local CLI
// review's readers read, and the legacy prefixes the readers still accept
// (legacyRecordPrefixes); the new ones are those of cross-check-review.md's
// "Record lines" table and the seen-range line.
func TestRecordLinePrefixesDistinct(t *testing.T) {
	t.Parallel()
	const seenPrefix = "Local CLI reviewed:"
	existing := map[string]struct{}{}
	var added []string
	for _, prefix := range tableLinePrefixes(t, "local-cli-review.md step 7", localReviewStep7(t)) {
		if prefix == seenPrefix {
			added = append(added, prefix)
			continue
		}
		existing[prefix] = struct{}{}
	}
	localCount := len(existing)
	high := requireSection(t, "high-review.md", doctestutil.ReadDoc(t, highReviewPath), "## Record lines")
	blockLines, _ := codeTexts(high)
	for _, line := range blockLines {
		existing[recordPrefix(t, "high-review.md \"Record lines\"", line)] = struct{}{}
	}
	highCount := len(existing) - localCount
	for _, prefix := range legacyRecordPrefixes {
		existing[prefix] = struct{}{}
	}
	crossCheck := requireSection(t, "cross-check-review.md", doctestutil.ReadDoc(t, crossCheckReviewPath), "## Record lines")
	// The table's rows are of two families, the cross-check lines and the
	// merge check lines. The rows of one family may share a prefix (three
	// rows are "Cross-check review:"), so each distinct prefix is compared
	// once; the families give the lower bounds, so a merge check row moved
	// into the cross-check family's prefixes fails them.
	families := map[bool]map[string]struct{}{false: {}, true: {}}
	for _, prefix := range tableLinePrefixes(t, "cross-check-review.md \"Record lines\"", crossCheck) {
		families[strings.HasPrefix(prefix, mergeCheckFamily)][prefix] = struct{}{}
	}
	for _, family := range families {
		for prefix := range family {
			added = append(added, prefix)
		}
	}
	// The lower bounds keep a table the reading misses from passing with
	// nothing compared.
	if localCount < 3 || highCount < 2 || len(families[false]) < 3 || len(families[true]) < 3 ||
		!slices.Contains(added, seenPrefix) {
		t.Fatalf("read %d prefixes from local-cli-review.md step 7, %d more from high-review.md, %d cross-check and %d merge check prefixes from cross-check-review.md, and the seen-range line %v; want at least 3, 2, 3, 3, and true",
			localCount, highCount, len(families[false]), len(families[true]), slices.Contains(added, seenPrefix))
	}
	for i, n := range added {
		for e := range existing {
			if strings.HasPrefix(n, e) || strings.HasPrefix(e, n) {
				t.Errorf("the new record line prefix %q overlaps the existing prefix %q", n, e)
			}
		}
		for _, o := range added[i+1:] {
			if strings.HasPrefix(n, o) || strings.HasPrefix(o, n) {
				t.Errorf("the new record line prefixes %q and %q overlap", n, o)
			}
		}
	}
}

// legacyRecordPrefixes are the prefixes of the legacy record lines older
// branches wrote, which the readers still accept with the meaning of the new
// line (high-review.md's and cross-check-review.md's "Record lines"). A new
// prefix that overlaps one of them would be read as the legacy line. The
// list is kept by hand: it follows the legacy forms the "Record lines"
// sections name and _lib/review-records.sh and _lib/high-review-decision.sh
// accept, and changes with them.
var legacyRecordPrefixes = []string{"Opus review:", "Fable review:", "Fable scope:", "Fable finding:"}

// mergeCheckFamily starts the prefix of every merge check line in
// cross-check-review.md's "Record lines".
const mergeCheckFamily = "Merge check"

// mentionCheckReference is how a section names the mention check that runs
// before a commit of record lines.
const mentionCheckReference = "`_lib/local-cli-review.md` step 7, \"Mention check\""

// TestRecordCommitsCheckMention checks that each section that makes a commit
// holding a cross-check, merge check, or high-model review line runs the
// mention check first: it holds the check's command or names
// local-cli-review.md step 7's "Mention check". Such a line carries the
// session's summaries of findings, which may hold the mention.
func TestRecordCommitsCheckMention(t *testing.T) {
	t.Parallel()
	runplan := doctestutil.ReadDoc(t, runplanPath)
	var step78 string
	for line := range strings.Lines(runplan) {
		if strings.HasPrefix(line, "7.8. ") {
			step78 = line
		}
	}
	crossCheck := doctestutil.ReadDoc(t, crossCheckReviewPath)
	for _, site := range []struct{ name, text string }{
		{"local-cli-review.md step 7", localReviewStep7(t)},
		{"runplan.md step 7.8", step78},
		{"cross-check-review.md \"Record lines\"", requireSection(t, "cross-check-review.md", crossCheck, "## Record lines")},
		{"cross-check-review.md \"The standalone path\"", requireSection(t, "cross-check-review.md", crossCheck, "## The standalone path")},
		{"cross-check-review.md \"The merge check\"", requireSection(t, "cross-check-review.md", crossCheck, "## The merge check")},
		{"cross-check-review.md \"The handoff stop\"", requireSection(t, "cross-check-review.md", crossCheck, "## The handoff stop")},
		{"high-review.md \"Record lines\"", requireSection(t, "high-review.md", doctestutil.ReadDoc(t, highReviewPath), "## Record lines")},
	} {
		text := flat(site.text)
		if text == "" {
			t.Errorf("%s is missing", site.name)
			continue
		}
		if !strings.Contains(text, mentionCheckCommand) && !strings.Contains(text, flat(mentionCheckReference)) {
			t.Errorf("%s neither runs %s nor names %s", site.name, mentionCheckCommand, mentionCheckReference)
		}
	}
}
