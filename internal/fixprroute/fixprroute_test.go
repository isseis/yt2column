//go:build test

package fixprroute

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/fastimporttest"
	"github.com/isseis/yt2column/internal/planmarker"
)

// scenario is one decision: C holds cPlan at testPlan (none when nil), the
// branch testBranch commits hPlan there (removing it when nil), and edit, when
// set, changes the branch further before its commit.
type scenario struct {
	cPlan []byte
	hPlan []byte
	edit  func(r *repo)
}

// run builds the scenario and classifies the test PR at H with C.
func (s scenario) run(t *testing.T) Classification {
	t.Helper()
	r, h, c := s.build(t)
	return Classify(context.Background(), r.runner(""), facts(t, h), h, c)
}

func (s scenario) build(t *testing.T) (*repo, CommitID, CommitID) {
	t.Helper()
	if s.edit == nil {
		r := newEmptyRepo(t)
		mainEntries := []fastimporttest.Entry{
			{Path: "README.md", Kind: fastimporttest.Regular, Content: []byte("readme\n")},
		}
		if s.cPlan != nil {
			mainEntries = append(mainEntries, fastimporttest.Entry{Path: testPlan, Kind: fastimporttest.Regular, Content: s.cPlan})
		}
		var branchEntries []fastimporttest.Entry
		switch {
		case s.hPlan != nil:
			branchEntries = append(branchEntries, fastimporttest.Entry{Path: testPlan, Kind: fastimporttest.Regular, Content: s.hPlan})
		case s.cPlan != nil:
			branchEntries = append(branchEntries, fastimporttest.Entry{Path: testPlan, Kind: fastimporttest.Delete})
		}
		h, c := r.fastBuildTwoCommits(mainEntries, branchEntries, "branch")
		return r, h, c
	}
	r := newRepo(t)
	r.write("README.md", "readme\n")
	if s.cPlan != nil {
		r.write(testPlan, string(s.cPlan))
	}
	c := r.commit("main")
	r.setOriginMain(c)
	r.branch()
	switch {
	case s.hPlan != nil:
		r.write(testPlan, string(s.hPlan))
	case s.cPlan != nil:
		r.remove(testPlan)
	}
	s.edit(r)
	return r, r.commit("branch"), c
}

// threeMarkers is a plan whose PR-1 is created and merged and whose PR-2 and
// PR-3 are not created; value2 is PR-2's requirement, and the URL lines are
// put where url1, url2, and url3 say.
func threeMarkers(w planWords, value2, url2, url3 string) []byte {
	created2 := " "
	if url2 != "" {
		created2 = "x"
	}
	return w.plan().
		marker(1, "high", "x", "https://github.com/example/repo/pull/7", "x").
		marker(2, value2, created2, url2, " ").
		marker(3, "low", " ", url3, " ").
		bytes()
}

func wantClass(t *testing.T, got Classification, class Class, other OtherReason) {
	t.Helper()
	if got.Class() != class || got.Other() != other || got.Undecided() != UndecidedNone {
		t.Fatalf("got (%q, %q, undecided %q), want (%q, %q)", got.Class(), got.Other(), got.Undecided(), class, other)
	}
}

func wantUndecided(t *testing.T, got Classification, reason UndecidedReason) {
	t.Helper()
	if got.Class() != ClassUnknown || got.Other() != OtherNone || got.Undecided() != reason {
		t.Fatalf("got (%q, %q, undecided %q), want undecided %q", got.Class(), got.Other(), got.Undecided(), reason)
	}
	if _, _, _, _, ok := got.Plan(); ok {
		t.Fatal("an undecided classification has a bound plan")
	}
}

// TestClassifyPlanPR decides plan PRs by the value of origin/main's next PR
// marker, old values mapped by origin/main's _context.md, and for a plan
// without markers by its PR structure section.
func TestClassifyPlanPR(t *testing.T) {
	t.Parallel()
	w := readPlanWords(t)
	single := func(value, createdMark, url string) []byte {
		return w.plan().structure(value).checklist(createdMark, url).bytes()
	}
	tests := []struct {
		name       string
		cPlan      []byte
		hPlan      []byte
		class      Class
		target     string
		wantValue  string
		wantKind   planmarker.RequirementKind
		wantString string
	}{
		{"high", threeMarkers(w, "high", "", ""), threeMarkers(w, "high", testURL, ""), ClassHigh, "2", "high", planmarker.RequirementCanonical, "high"},
		{"standard+high-review", threeMarkers(w, "standard+high-review", "", ""), threeMarkers(w, "standard+high-review", testURL, ""), ClassStandardHighReview, "2", "standard+high-review", planmarker.RequirementCanonical, "standard+high-review"},
		{"low", threeMarkers(w, "low", "", ""), threeMarkers(w, "low", testURL, ""), ClassLow, "2", "low", planmarker.RequirementCanonical, "low"},
		{"old value read through origin/main's table", threeMarkers(w, "opus", "", ""), threeMarkers(w, "opus", testURL, ""), ClassHigh, "2", "high", planmarker.RequirementOld, "opus"},
		{"single plan with no record on origin/main", single("low", "", ""), single("low", "x", testURL), ClassLow, "single", "low", planmarker.RequirementCanonical, "low"},
		{"single plan with an unchecked record on origin/main", single("standard+high-review", " ", ""), single("standard+high-review", "x", testURL), ClassStandardHighReview, "single", "standard+high-review", planmarker.RequirementCanonical, "standard+high-review"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := scenario{cPlan: tt.cPlan, hPlan: tt.hPlan}.run(t)
			wantClass(t, got, tt.class, OtherNone)
			task, target, path, value, ok := got.Plan()
			if !ok || task.String() != "0100" || target.String() != tt.target || path != testPlan {
				t.Fatalf("Plan() = (%q, %q, %q, ok=%v), want (0100, %s, %s, true)", task, target, path, ok, tt.target, testPlan)
			}
			v, _ := value.Value()
			if v != tt.wantValue || planmarker.ClassifyRequirement(value) != tt.wantKind || string(value.Written()) != tt.wantString {
				t.Fatalf("value = (%q, kind %d, written %q)", v, planmarker.ClassifyRequirement(value), value.Written())
			}
		})
	}
}

// TestClassifyOtherReasons decides ClassOther, with its reason, for a line
// that does not bind to origin/main's next PR marker and for a bound marker
// without a readable value.
func TestClassifyOtherReasons(t *testing.T) {
	t.Parallel()
	w := readPlanWords(t)
	allCreated := w.plan().marker(1, "high", "x", "https://github.com/example/repo/pull/7", " ").bytes()
	tests := []struct {
		name   string
		s      scenario
		reason OtherReason
		bound  bool
	}{
		{"line in another task's plan", scenario{cPlan: threeMarkers(w, "low", "", ""), hPlan: threeMarkers(w, "low", "", ""), edit: func(r *repo) {
			r.write(otherPlan, string(threeMarkers(w, "low", testURL, "")))
		}}, OtherAnotherTask, false},
		{"plan not on origin/main", scenario{hPlan: threeMarkers(w, "low", testURL, "")}, OtherNoPlanOnMain, false},
		{"line outside every marker", scenario{cPlan: threeMarkers(w, "low", "", ""), hPlan: append(threeMarkers(w, "low", "", ""), w.plan().checklist("x", testURL).bytes()...)}, OtherNotNextMarker, false},
		{"every marker created on origin/main", scenario{cPlan: allCreated, hPlan: w.plan().marker(1, "high", "x", testURL, " ").bytes()}, OtherNotNextMarker, false},
		{"single PR created on origin/main", scenario{
			cPlan: w.plan().structure("low").checklist("x", "https://github.com/example/repo/pull/7").bytes(),
			hPlan: w.plan().structure("low").checklist("x", testURL).bytes(),
		}, OtherNotNextMarker, false},
		{"value of another form", scenario{cPlan: threeMarkers(w, "medium", "", ""), hPlan: threeMarkers(w, "medium", testURL, "")}, OtherValueUnreadable, true},
		{"two value lines", scenario{cPlan: threeMarkers(w, "low\n\n"+w.requirement+": high", "", ""), hPlan: threeMarkers(w, "low", testURL, "")}, OtherValueUnreadable, true},
		{"no value line", scenario{cPlan: threeMarkers(w, "", "", ""), hPlan: threeMarkers(w, "", testURL, "")}, OtherValueAbsent, true},
		{"single plan without a PR structure section", scenario{
			cPlan: w.plan().checklist("", "").bytes(),
			hPlan: w.plan().checklist("x", testURL).bytes(),
		}, OtherValueAbsent, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.s.run(t)
			wantClass(t, got, ClassOther, tt.reason)
			if _, _, _, _, ok := got.Plan(); ok != tt.bound {
				t.Fatalf("Plan() ok = %v, want %v", ok, tt.bound)
			}
		})
	}
}

// TestClassifyDocumentsPR decides a documents PR for a PR without a URL line
// that adds, modifies, or changes the type of one of the three task documents.
func TestClassifyDocumentsPR(t *testing.T) {
	t.Parallel()
	for _, name := range taskDocumentNames {
		for _, change := range []string{"add", "modify", "type change"} {
			t.Run(name+" "+change, func(t *testing.T) {
				t.Parallel()
				r, h, c := buildDocScenario(t, "docs/tasks/0100_sample/"+name, change)
				wantClass(t, Classify(context.Background(), r.runner(""), facts(t, h), h, c), ClassDocuments, OtherNone)
			})
		}
	}
}

// buildDocScenario makes C (with path when change is not "add") and H, which
// changes path as change says, with no URL line anywhere.
func buildDocScenario(t *testing.T, path, change string) (*repo, CommitID, CommitID) {
	t.Helper()
	r := newEmptyRepo(t)
	var mainEntries []fastimporttest.Entry
	if change != "add" {
		mainEntries = append(mainEntries, fastimporttest.Entry{Path: path, Kind: fastimporttest.Regular, Content: []byte("before\n")})
	}
	var branchEntries []fastimporttest.Entry
	branchMsg := "branch"
	switch change {
	case "add":
		branchEntries = append(branchEntries, fastimporttest.Entry{Path: path, Kind: fastimporttest.Regular, Content: []byte("new\n")})
	case "modify":
		branchEntries = append(branchEntries, fastimporttest.Entry{Path: path, Kind: fastimporttest.Regular, Content: []byte("after\n")})
	case "type change":
		branchEntries = append(branchEntries, fastimporttest.Entry{Path: path, Kind: fastimporttest.Symlink, Content: []byte("README.md")})
		branchMsg = "symlink"
	default:
		t.Fatalf("unknown change %q", change)
	}
	h, c := r.fastBuildTwoCommits(mainEntries, branchEntries, branchMsg)
	return r, h, c
}

// TestClassifyStandaloneAndDeletedDoc decides ClassOther (no_plan_line) for a
// PR without a URL line whose changes add or modify no task document: a
// standalone change, a deletion of a task document, and documents outside the
// task form.
func TestClassifyStandaloneAndDeletedDoc(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		main   map[string]string
		branch []fastimporttest.Entry
	}{
		{"code only", nil, []fastimporttest.Entry{{Path: "internal/x/x.go", Kind: fastimporttest.Regular, Content: []byte("package x\n")}}},
		{"task document deleted", map[string]string{"docs/tasks/0100_sample/01_requirements.md": "req\n"}, []fastimporttest.Entry{{Path: "docs/tasks/0100_sample/01_requirements.md", Kind: fastimporttest.Delete}}},
		{"directory not of the task form", nil, []fastimporttest.Entry{{Path: "docs/tasks/Sample/01_requirements.md", Kind: fastimporttest.Regular, Content: []byte("x\n")}}},
		{"document nested deeper", nil, []fastimporttest.Entry{{Path: "docs/tasks/0100_sample/old/02_architecture.md", Kind: fastimporttest.Regular, Content: []byte("x\n")}}},
		{"another file in the task directory", nil, []fastimporttest.Entry{{Path: "docs/tasks/0100_sample/design_handoff.md", Kind: fastimporttest.Regular, Content: []byte("x\n")}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newEmptyRepo(t)
			h, c := r.fastBuildTwoCommits(sortedRegularEntries(tt.main), tt.branch, "branch")
			wantClass(t, Classify(context.Background(), r.runner(""), facts(t, h), h, c), ClassOther, OtherNoPlanLine)
		})
	}
}

// TestClassifyBranchEditsCannotLowerClass shows that an edit of the branch
// selects no value but origin/main's next marker's: a value rewritten on the
// branch is not read, nor is an old-value table rewritten on the branch, nor a
// replace ref of the repository; a line moved to another marker binds to none,
// and a forged marker heading repeating the next marker's number is rejected.
func TestClassifyBranchEditsCannotLowerClass(t *testing.T) {
	t.Parallel()
	w := readPlanWords(t)
	main := threeMarkers(w, "high", "", "")
	t.Run("value rewritten on the branch", func(t *testing.T) {
		t.Parallel()
		wantClass(t, scenario{cPlan: main, hPlan: threeMarkers(w, "low", testURL, "")}.run(t), ClassHigh, OtherNone)
	})
	t.Run("old-value table rewritten on the branch", func(t *testing.T) {
		t.Parallel()
		// C maps opus to high; the branch maps it to low.
		s := scenario{cPlan: threeMarkers(w, "opus", "", ""), hPlan: threeMarkers(w, "opus", testURL, ""), edit: func(r *repo) {
			r.write(contextPath, strings.Replace(testContext, "| `opus` | `high` |", "| `opus` | `low` |", 1))
		}}
		wantClass(t, s.run(t), ClassHigh, OtherNone)
	})
	t.Run("replace ref of C's plan", func(t *testing.T) {
		t.Parallel()
		r, h, c := scenario{cPlan: main, hPlan: threeMarkers(w, "high", testURL, "")}.build(t)
		blob := strings.TrimSpace(r.git("rev-parse", c.String()+":"+testPlan))
		low := strings.TrimSpace(r.gitInput(string(threeMarkers(w, "low", "", "")), "hash-object", "-w", "--stdin"))
		r.git("replace", blob, low)
		wantClass(t, Classify(context.Background(), r.runner(""), facts(t, h), h, c), ClassHigh, OtherNone)
	})
	t.Run("line moved under a low marker", func(t *testing.T) {
		t.Parallel()
		wantClass(t, scenario{cPlan: main, hPlan: threeMarkers(w, "high", "", testURL)}.run(t), ClassOther, OtherNotNextMarker)
	})
	t.Run("forged heading repeating the next marker's number", func(t *testing.T) {
		t.Parallel()
		forged := append(threeMarkers(w, "high", "", ""), w.plan().marker(2, "low", "x", testURL, " ").bytes()...)
		wantUndecided(t, scenario{cPlan: main, hPlan: forged}.run(t), UndecidedPlanUnreadable)
	})
}

// TestClassifyLineMatching counts only created lines outside a code fence
// that hold the whole URL, in plans directly inside a task directory.
func TestClassifyLineMatching(t *testing.T) {
	t.Parallel()
	w := readPlanWords(t)
	main := threeMarkers(w, "low", "", "")
	fenced := append(threeMarkers(w, "low", "", ""), w.plan().line("```text").created("x", testURL).merged("x").line("```").bytes()...)
	tests := []struct {
		name  string
		s     scenario
		class Class
		other OtherReason
	}{
		// The plan is modified, so without a counted line the PR is a
		// documents PR.
		{"line inside a code fence", scenario{cPlan: main, hPlan: fenced}, ClassDocuments, OtherNone},
		{"a longer PR number", scenario{cPlan: main, hPlan: threeMarkers(w, "low", testURL+"0", "")}, ClassDocuments, OtherNone},
		{"the URL followed by a non-digit", scenario{cPlan: main, hPlan: threeMarkers(w, "low", testURL+")", "")}, ClassLow, OtherNone},
		{"a plan nested deeper", scenario{cPlan: main, edit: func(r *repo) {
			r.write("docs/tasks/0100_sample/old/"+planName, string(threeMarkers(w, "low", testURL, "")))
		}}, ClassOther, OtherNoPlanLine},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.s.hPlan == nil {
				tt.s.hPlan = tt.s.cPlan
			}
			wantClass(t, tt.s.run(t), tt.class, tt.other)
		})
	}
}

// TestClassifyUndecidedReasons decides no class for each reason Classify
// gives, each with an input that only that reason acts on: the other inputs
// would decide ClassLow when H has the URL line, and ClassOther with
// no_plan_line when it has none (checked by the two control rows).
func TestClassifyUndecidedReasons(t *testing.T) {
	t.Parallel()
	w := readPlanWords(t)
	cPlan := threeMarkers(w, "low", "", "")
	hPlan := threeMarkers(w, "low", testURL, "")
	classify := func(t *testing.T, s scenario, mod func(r *repo, git GitRunner, pr PRFacts, h, c CommitID) (GitRunner, PRFacts, CommitID, CommitID)) Classification {
		t.Helper()
		r, h, c := s.build(t)
		git := GitRunner(r.runner(""))
		pr := facts(t, h)
		if mod != nil {
			git, pr, h, c = mod(r, git, pr, h, c)
		}
		return Classify(context.Background(), git, pr, h, c)
	}
	t.Run("control", func(t *testing.T) {
		t.Parallel()
		wantClass(t, classify(t, scenario{cPlan: cPlan, hPlan: hPlan}, nil), ClassLow, OtherNone)
	})
	t.Run("control without a line", func(t *testing.T) {
		t.Parallel()
		wantClass(t, classify(t, scenario{cPlan: cPlan, hPlan: cPlan}, nil), ClassOther, OtherNoPlanLine)
	})
	tests := []struct {
		name   string
		s      scenario
		mod    func(r *repo, git GitRunner, pr PRFacts, h, c CommitID) (GitRunner, PRFacts, CommitID, CommitID)
		reason UndecidedReason
	}{
		{"base branch not main", scenario{cPlan: cPlan, hPlan: hPlan}, func(_ *repo, git GitRunner, pr PRFacts, h, c CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			p, _ := NewPRFacts(pr.Number(), pr.URL(), pr.Head(), pr.HeadRef(), "release")
			return git, p, h, c
		}, UndecidedBaseNotMain},
		{"head not the PR's head", scenario{cPlan: cPlan, hPlan: hPlan}, func(_ *repo, git GitRunner, pr PRFacts, _, c CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			return git, pr, c, c
		}, UndecidedHeadMismatch},
		{"a git read fails", scenario{cPlan: cPlan, hPlan: hPlan}, func(_ *repo, git GitRunner, pr PRFacts, h, c CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			return failingGit{inner: git, sub: "ls-tree", err: errors.New("killed")}, pr, h, c
		}, UndecidedGit},
		{"a git read exits with a failure", scenario{cPlan: cPlan, hPlan: hPlan}, func(_ *repo, git GitRunner, pr PRFacts, h, c CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			return failingGit{inner: git, sub: "grep", exit: 128}, pr, h, c
		}, UndecidedGit},
		{"plan of H over the cap", scenario{cPlan: cPlan, hPlan: append(append([]byte{}, hPlan...), strings.Repeat("x\n", planMaxOutput/2)...)}, nil, UndecidedTooLarge},
		{"change list over the cap", scenario{cPlan: cPlan, hPlan: cPlan}, func(_ *repo, git GitRunner, pr PRFacts, h, c CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			return failingGit{inner: git, sub: "diff", err: fmt.Errorf("diff: %w", ErrOutputTooLarge)}, pr, h, c
		}, UndecidedTooLarge},
		{"no single merge base", scenario{cPlan: cPlan, hPlan: cPlan}, func(r *repo, git GitRunner, pr PRFacts, h, _ CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			r.git("switch", "-q", "--orphan", "unrelated")
			r.write("other.txt", "x\n")
			return git, pr, h, r.commit("unrelated root")
		}, UndecidedMergeBases},
		{"two merge bases", scenario{cPlan: cPlan, hPlan: cPlan}, func(r *repo, git GitRunner, pr PRFacts, h, _ CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			// A criss-cross merge: main and the branch each merge the
			// other's commit, so both commits are merge bases.
			r.git("switch", "-q", "main")
			r.write("main.txt", "x\n")
			x := r.commit("main side")
			r.git("merge", "-q", "--no-ff", "-m", "take the branch", h.String())
			c2 := r.head()
			r.git("switch", "-q", testBranch)
			r.git("merge", "-q", "--no-ff", "-m", "take main", x.String())
			h2 := r.head()
			p, _ := NewPRFacts(pr.Number(), pr.URL(), h2, pr.HeadRef(), "main")
			return git, p, h2, c2
		}, UndecidedMergeBases},
		{"plan of C over the cap", scenario{cPlan: append(append([]byte{}, cPlan...), strings.Repeat("x\n", planMaxOutput/2)...), hPlan: hPlan}, nil, UndecidedTooLarge},
		{"_context.md of C not a file", scenario{cPlan: cPlan, hPlan: hPlan}, func(r *repo, git GitRunner, pr PRFacts, h, _ CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			r.git("switch", "-q", "main")
			r.remove(contextPath)
			r.write(contextPath+"/x", "x\n")
			return git, pr, h, r.commit("context as a directory")
		}, UndecidedPlanUnreadable},
		{"two lines in one plan", scenario{cPlan: cPlan, hPlan: threeMarkers(w, "low", testURL, testURL)}, nil, UndecidedSeveralLines},
		{"lines in two plans", scenario{cPlan: cPlan, hPlan: hPlan, edit: func(r *repo) {
			r.write(otherPlan, string(threeMarkers(w, "low", testURL, "")))
		}}, nil, UndecidedSeveralLines},
		{"plan of H with an unclosed fence", scenario{cPlan: cPlan, hPlan: append(append([]byte{}, hPlan...), "```\n"...)}, nil, UndecidedPlanUnreadable},
		{"plan of C with an unclosed fence", scenario{cPlan: append(append([]byte{}, cPlan...), "```\n"...), hPlan: hPlan}, nil, UndecidedPlanUnreadable},
		{"plan of C a symbolic link", scenario{cPlan: cPlan, hPlan: hPlan}, func(r *repo, git GitRunner, pr PRFacts, h, _ CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			r.git("switch", "-q", "main")
			r.write("plan.md", string(cPlan))
			r.symlink("../../../plan.md", testPlan)
			return git, pr, h, r.commit("plan as a link")
		}, UndecidedPlanUnreadable},
		{"_context.md of C a symbolic link", scenario{cPlan: cPlan, hPlan: hPlan}, func(r *repo, git GitRunner, pr PRFacts, h, _ CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			r.git("switch", "-q", "main")
			r.write("context.md", testContext)
			r.symlink("../../context.md", contextPath)
			return git, pr, h, r.commit("context as a link")
		}, UndecidedPlanUnreadable},
		{"_context.md of C with an unclosed fence", scenario{cPlan: cPlan, hPlan: hPlan}, func(r *repo, git GitRunner, pr PRFacts, h, _ CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			r.git("switch", "-q", "main")
			r.write(contextPath, testContext+"```\n")
			return git, pr, h, r.commit("context with an open fence")
		}, UndecidedPlanUnreadable},
		{"_context.md missing on C", scenario{cPlan: cPlan, hPlan: hPlan}, func(r *repo, git GitRunner, pr PRFacts, h, _ CommitID) (GitRunner, PRFacts, CommitID, CommitID) {
			r.git("switch", "-q", "main")
			r.remove(contextPath)
			c2 := r.commit("drop context")
			return git, pr, h, c2
		}, UndecidedPlanUnreadable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			wantUndecided(t, classify(t, tt.s, tt.mod), tt.reason)
		})
	}
}

// TestClassifyReadsCommittedTreeAndEveryChange reads the committed tree of H only and
// every changed path, however many: an uncommitted or staged task document
// does not make a documents PR, and a task document after hundreds of other
// changes does.
func TestClassifyReadsCommittedTreeAndEveryChange(t *testing.T) {
	t.Parallel()
	t.Run("uncommitted and staged changes are not read", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		c := r.commit("main")
		r.setOriginMain(c)
		r.branch()
		r.write("internal/x/x.go", "package x\n")
		h := r.commit("branch")
		r.write("docs/tasks/0100_sample/01_requirements.md", "staged\n")
		r.git("add", "-A")
		r.write("docs/tasks/0100_sample/02_architecture.md", "untracked\n")
		wantClass(t, Classify(context.Background(), r.runner(""), facts(t, h), h, c), ClassOther, OtherNoPlanLine)
	})
	t.Run("every change is read", func(t *testing.T) {
		t.Parallel()
		r := newEmptyRepo(t)
		entries := make([]fastimporttest.Entry, 0, 401)
		for i := range 400 {
			entries = append(entries, fastimporttest.Entry{
				Path:    fmt.Sprintf("a/f%03d.txt", i),
				Kind:    fastimporttest.Regular,
				Content: []byte("x\n"),
			})
		}
		entries = append(entries, fastimporttest.Entry{
			Path:    "docs/tasks/0100_sample/02_architecture.md",
			Kind:    fastimporttest.Regular,
			Content: []byte("arch\n"),
		})
		h, c := r.fastBuildTwoCommits(nil, entries, "branch")
		wantClass(t, Classify(context.Background(), r.runner(""), facts(t, h), h, c), ClassDocuments, OtherNone)
	})
}

// TestClassifyIgnoresGitConfiguration decides the same classes when the
// repository's configuration turns on rename and copy detection, relative
// diffs, an order file that does not exist, ignored submodule changes, short
// grep paths, and Perl patterns, and git runs in a subdirectory. Without grep -F, the Perl pattern would also find a plan
// holding the URL with another character for each ".", and that plan, over
// its cap, would decide no class.
func TestClassifyIgnoresGitConfiguration(t *testing.T) {
	t.Parallel()
	w := readPlanWords(t)
	configure := func(t *testing.T, r *repo) {
		t.Helper()
		for _, kv := range [][2]string{
			{"diff.renames", "copies"},
			{"diff.relative", "true"},
			{"diff.ignoreSubmodules", "all"},
			{"grep.patternType", "perl"},
			{"grep.fullName", "false"},
			{"color.grep", "always"},
			{"color.diff", "always"},
		} {
			r.git("config", kv[0], kv[1])
		}
		r.write("sub/keep.txt", "x\n")
		// The order file exists while the fixture commits and is gone when
		// Classify runs (see classify below).
		order := filepath.Join(r.home, "order")
		if err := os.WriteFile(order, []byte("*\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r.git("config", "diff.orderFile", order)
	}
	classify := func(t *testing.T, r *repo, h, c CommitID) Classification {
		t.Helper()
		if err := os.Remove(filepath.Join(r.home, "order")); err != nil {
			t.Fatal(err)
		}
		return Classify(context.Background(), r.runner(r.dir+"/sub"), facts(t, h), h, c)
	}
	t.Run("plan PR", func(t *testing.T) {
		t.Parallel()
		r, h, c := scenario{cPlan: threeMarkers(w, "low", "", ""), hPlan: threeMarkers(w, "low", testURL, ""), edit: func(r *repo) {
			configure(t, r)
			near := strings.ReplaceAll(testURL, ".", "x")
			r.write(otherPlan, string(threeMarkers(w, "low", near, ""))+strings.Repeat("x\n", planMaxOutput/2))
		}}.build(t)
		wantClass(t, classify(t, r, h, c), ClassLow, OtherNone)
	})
	t.Run("a renamed task document is still added", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		configure(t, r)
		r.write("notes/req.md", strings.Repeat("same content\n", 20))
		c := r.commit("main")
		r.setOriginMain(c)
		r.branch()
		r.write("docs/tasks/0100_sample/keep.txt", "x\n")
		r.git("add", "-A")
		r.git("mv", "notes/req.md", "docs/tasks/0100_sample/01_requirements.md")
		h := r.commit("rename")
		wantClass(t, classify(t, r, h, c), ClassDocuments, OtherNone)
	})
	t.Run("a submodule entry at a task document is still modified", func(t *testing.T) {
		t.Parallel()
		r := newRepo(t)
		configure(t, r)
		doc := "docs/tasks/0100_sample/01_requirements.md"
		gitlink := func(oid CommitID) {
			r.git("update-index", "--add", "--cacheinfo", "160000,"+oid.String()+","+doc)
		}
		gitlink(r.commit("first"))
		r.git("commit", "-q", "-m", "main")
		c := r.head()
		r.setOriginMain(c)
		r.branch()
		gitlink(c)
		r.git("commit", "-q", "-m", "move the entry")
		h := r.head()
		wantClass(t, classify(t, r, h, c), ClassDocuments, OtherNone)
	})
}

// TestUndecidedKeepsOnlyNamedReasons makes the caller's classification for
// each reason and none for a reason outside them.
func TestUndecidedKeepsOnlyNamedReasons(t *testing.T) {
	t.Parallel()
	for _, r := range []UndecidedReason{UndecidedFetch, UndecidedPRView} {
		got := Undecided(r)
		if got.Undecided() != r || got.Class() != ClassUnknown {
			t.Errorf("Undecided(%q) = (%q, %q)", r, got.Class(), got.Undecided())
		}
	}
	for _, r := range []UndecidedReason{UndecidedNone, UndecidedPlanUnreadable + 1, -1} {
		if got := Undecided(r); got.Undecided() != UndecidedNone || got.Class() != ClassUnknown {
			t.Errorf("Undecided(%d) = (%q, %q), want the zero classification", r, got.Class(), got.Undecided())
		}
	}
}

// TestDecidedRejectsInconsistentVerdicts decides no class for a verdict that
// would name no class, or another reason with a class other than ClassOther,
// or ClassOther without a reason.
func TestDecidedRejectsInconsistentVerdicts(t *testing.T) {
	t.Parallel()
	for _, v := range []struct {
		c Class
		o OtherReason
	}{{ClassUnknown, OtherNone}, {ClassLow, OtherValueAbsent}, {ClassOther, OtherNone}} {
		if got := decided(v.c, v.o, nil); got.class != ClassUnknown || got.undecided != UndecidedGit {
			t.Errorf("decided(%q, %q) = %+v, want undecided git_failed", v.c, v.o, got)
		}
	}
	if got := decided(ClassOther, OtherValueAbsent, nil); got.class != ClassOther || got.other != OtherValueAbsent || got.undecided != UndecidedNone {
		t.Errorf("decided(other, value_absent) = %+v", got)
	}
}

// TestRoutingRow maps each class to its routing-table row and no other value
// to a row.
func TestRoutingRow(t *testing.T) {
	t.Parallel()
	want := map[Class]string{
		ClassDocuments:          "fixpr-documents",
		ClassHigh:               "fixpr-high",
		ClassStandardHighReview: "fixpr-standard+high-review",
		ClassLow:                "fixpr-low",
		ClassOther:              "fixpr-other",
		ClassUnknown:            "",
		ClassOther + 1:          "",
		-1:                      "",
	}
	for c, row := range want {
		if got := c.RoutingRow(); got != row {
			t.Errorf("Class(%d).RoutingRow() = %q, want %q", c, got, row)
		}
	}
}

// TestResolveCommits resolves HEAD and origin/main, and fails for a missing
// ref and for output of another form.
func TestResolveCommits(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	c := r.commit("main")
	git := r.runner("")
	if _, err := ResolveOriginMain(context.Background(), git); !errors.Is(err, ErrGit) {
		t.Fatalf("ResolveOriginMain without the ref: err = %v, want ErrGit", err)
	}
	r.setOriginMain(c)
	r.branch()
	h := r.commit("branch")
	if got, err := ResolveHead(context.Background(), git); err != nil || got != h {
		t.Fatalf("ResolveHead = (%s, %v), want %s", got, err, h)
	}
	if got, err := ResolveOriginMain(context.Background(), git); err != nil || got != c {
		t.Fatalf("ResolveOriginMain = (%s, %v), want %s", got, err, c)
	}
	for name, bad := range map[string]failingGit{
		"no newline":     {sub: "rev-parse", out: []byte(h.String())},
		"short ID":       {sub: "rev-parse", out: []byte(h.String()[:12] + "\n")},
		"two lines":      {sub: "rev-parse", out: []byte(h.String() + "\n" + c.String() + "\n")},
		"run failure":    {sub: "rev-parse", err: errors.New("signal")},
		"too large":      {sub: "rev-parse", err: ErrOutputTooLarge},
		"failure status": {sub: "rev-parse", exit: 1},
	} {
		bad.inner = git
		_, err := ResolveHead(context.Background(), bad)
		if !errors.Is(err, ErrGit) {
			t.Errorf("%s: err = %v, want ErrGit", name, err)
		}
		// The decision tool reads an over-cap output as too_large.
		if errors.Is(err, ErrOutputTooLarge) != (name == "too large") {
			t.Errorf("%s: err = %v, ErrOutputTooLarge kept only for an over-cap output", name, err)
		}
	}
}

// TestNewPRFacts accepts the five facts of one PR and rejects each of another
// form.
func TestNewPRFacts(t *testing.T) {
	t.Parallel()
	head, _ := ParseCommitID(strings.Repeat("a", 40))
	if _, err := NewPRFacts(41, "https://github.com/octo-org/my.repo_x/pull/41", head, testBranch, "main"); err != nil {
		t.Fatalf("valid facts rejected: %v", err)
	}
	var zero CommitID
	tests := []struct {
		name    string
		number  int
		url     string
		head    CommitID
		headRef string
		baseRef string
	}{
		{"number zero", 0, "https://github.com/o/r/pull/0", head, testBranch, "main"},
		{"URL of another number", 41, "https://github.com/o/r/pull/410", head, testBranch, "main"},
		{"URL with a leading zero", 41, "https://github.com/o/r/pull/041", head, testBranch, "main"},
		{"URL of another host", 41, "https://example.com/o/r/pull/41", head, testBranch, "main"},
		{"URL with a trailing slash", 41, "https://github.com/o/r/pull/41/", head, testBranch, "main"},
		{"URL of an issue", 41, "https://github.com/o/r/issues/41", head, testBranch, "main"},
		{"URL with a dot-dot repository", 41, "https://github.com/o/../pull/41", head, testBranch, "main"},
		{"URL with a space in the owner", 41, "https://github.com/o o/r/pull/41", head, testBranch, "main"},
		{"no head commit", 41, testURL, zero, testBranch, "main"},
		{"empty head branch", 41, testURL, head, "", "main"},
		{"head branch with a newline", 41, testURL, head, testBranch + "\n", "main"},
		{"empty base branch", 41, testURL, head, testBranch, ""},
	}
	for _, tt := range tests {
		if _, err := NewPRFacts(tt.number, tt.url, tt.head, tt.headRef, tt.baseRef); !errors.Is(err, ErrPRFacts) {
			t.Errorf("%s: err = %v, want ErrPRFacts", tt.name, err)
		}
	}
}

// TestParsePRViewRejectsUntrustedTextFields reads exactly the five members and
// rejects any output with another member, such as a title or a body, so text
// the PR's author can rewrite never reaches the decision.
func TestParsePRViewRejectsUntrustedTextFields(t *testing.T) {
	t.Parallel()
	const head = "0123456789abcdef0123456789abcdef01234567"
	valid := `{"number":41,"url":"https://github.com/example/repo/pull/41","headRefOid":"` + head + `","headRefName":"octo/0100-sample-02","baseRefName":"main"}`
	got, err := ParsePRView([]byte(valid))
	if err != nil {
		t.Fatalf("valid output rejected: %v", err)
	}
	if got.Number() != 41 || got.URL() != testURL || got.Head().String() != head || got.HeadRef() != testBranch || got.BaseRef() != "main" {
		t.Fatalf("ParsePRView = %+v", got)
	}
	without := func(member string) string {
		return strings.Replace(valid, member, "", 1)
	}
	for name, out := range map[string]string{
		"title":              strings.Replace(valid, "{", `{"title":"docs(0143): x",`, 1),
		"body":               strings.Replace(valid, "{", `{"body":"plan",`, 1),
		"reviews":            strings.Replace(valid, "{", `{"reviews":[],`, 1),
		"duplicate number":   strings.Replace(valid, "{", `{"number":41,`, 1),
		"missing baseRef":    without(`,"baseRefName":"main"`),
		"number as a string": strings.Replace(valid, `"number":41`, `"number":"41"`, 1),
		"negative number":    strings.Replace(valid, `"number":41`, `"number":-41`, 1),
		"URL of another PR":  strings.Replace(valid, "pull/41", "pull/42", 1),
		"short head":         strings.Replace(valid, head, head[:12], 1),
		"uppercase head":     strings.Replace(valid, head, strings.ToUpper(head), 1),
		"null head branch":   strings.Replace(valid, `"octo/0100-sample-02"`, "null", 1),
		"trailing data":      valid + "{}",
		"an array":           "[" + valid + "]",
		"unpaired surrogate": strings.Replace(valid, "octo/", `octo\ud800/`, 1),
	} {
		if _, err := ParsePRView([]byte(out)); !errors.Is(err, ErrPRFacts) {
			t.Errorf("%s: err = %v, want ErrPRFacts", name, err)
		}
	}
}

// TestPRURLRepository returns the owner and repository of the PR's URL, and
// nothing for another PR's.
func TestPRURLRepository(t *testing.T) {
	t.Parallel()
	owner, repo, ok := PRURLRepository("https://github.com/octo-org/my.repo_x/pull/41", 41)
	if !ok || owner != "octo-org" || repo != "my.repo_x" {
		t.Errorf("got %q %q %v", owner, repo, ok)
	}
	if owner, repo, ok := PRURLRepository("https://github.com/octo-org/r/pull/410", 41); ok || owner != "" || repo != "" {
		t.Errorf("another PR's URL: got %q %q %v", owner, repo, ok)
	}
}
