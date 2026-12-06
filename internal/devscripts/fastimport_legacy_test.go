//go:build test

package devscripts

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

var (
	hex40Re = regexp.MustCompile(`\b[0-9a-f]{40}\b`)
	hex12Re = regexp.MustCompile(`\b[0-9a-f]{12}\b`)
)

// legacyBuildRRBase is the original git-based implementation of buildRRBase,
// kept here so TestDevscriptsFastImportMatchesLegacy compares every tree,
// parent, commit message, author/committer identity, index, and work tree.
func legacyBuildRRBase(t *testing.T, dir, contextDoc string) (*gitFixture, rrBase) {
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
	return f, rrBase{m0: m0, mb: mb}
}

// legacyBuildHRDBase is the original git-based implementation of buildHRDBase.
func legacyBuildHRDBase(t *testing.T, dir, contextContent, markersPlan, singlePlan string) (*gitFixture, string) {
	t.Helper()
	f := newGitFixtureIn(t, dir)
	f.write(rrSource, "m0\n")
	if contextContent != "" {
		f.write(contextDocRepoPath, contextContent)
	}
	if markersPlan != "" {
		f.write(rrMarkersPlan, markersPlan)
	}
	if singlePlan != "" {
		f.write(rrSinglePlan, singlePlan)
	}
	f.commit("init origin/main")
	mb := f.rev("HEAD")
	f.git("update-ref", "refs/remotes/origin/main", mb)
	f.git("switch", "-q", "-c", "feature")
	return f, mb
}

// legacyRRConfigBranch is the original git-based implementation of
// rrConfigBranch.
func legacyRRConfigBranch(f *rrFixture) {
	f.t.Helper()
	f.write(".gitattributes", "*.md diff=upper\n")
	f.commit("attributes")
	attrOID := f.rev("HEAD")
	f.git("commit", "-q", "--allow-empty", "-m", "record\n\n"+f.seen(f.mb, attrOID, "coderabbit"))
	f.write(rrMarkersPlan, rrPlanSample(f.t, "markers-created.md"))
	f.commit("update the plan with markers-created.md")
	data, err := os.ReadFile(filepath.Join(f.repo, rrSource))
	if err != nil {
		f.t.Fatal(err)
	}
	f.write(rrSource, string(data)+"c1\n")
	f.commit("c1")
	c := f.rev("HEAD")
	f.git("commit", "-q", "--allow-empty", "-m", "record\n\n"+f.seen(f.mb, c, "coderabbit"))
	f.write("caf\u00e9.txt", "x\n")
	f.commit("unseen caf\u00e9")
}

// fullRepoHistoryShape describes every ref, every reachable commit's symbolic
// DAG label, tree, ordered parent labels, author/committer name+email, exact
// message bytes (with 12-hex and 40-hex commit IDs normalized), HEAD symbolic
// ref, index, and work tree files.
func fullRepoHistoryShape(t *testing.T, f *gitFixture) string {
	t.Helper()
	f.syncWorkTree()
	var b strings.Builder
	const shortOIDLen = 12
	labels := make(map[string]string)
	shortLabels := make(map[string]string)
	labelOf := func(oid string) string {
		if l, ok := labels[oid]; ok {
			return l
		}
		l := fmt.Sprintf("c%d", len(labels))
		labels[oid] = l
		if len(oid) >= shortOIDLen {
			short := oid[:shortOIDLen]
			if prev, exists := shortLabels[short]; exists && prev != l {
				t.Fatalf("ambiguous 12-hex prefix %s for %s and %s", short, prev, l)
			}
			shortLabels[short] = l
		}
		return l
	}
	refs := strings.Fields(f.git("for-each-ref", "--format=%(refname)"))
	commitsByRef := make([][]string, len(refs))
	for i, ref := range refs {
		commits := strings.Fields(f.git("rev-list", "--topo-order", ref))
		commitsByRef[i] = commits
		for _, c := range commits {
			labelOf(c)
		}
	}
	b.WriteString("refs:\n")
	for i, ref := range refs {
		fmt.Fprintf(&b, "REF %s\n", ref)
		for _, c := range commitsByRef[i] {
			label := labelOf(c)
			tree := strings.TrimSpace(f.git("log", "-1", "--format=%T", c))
			ident := strings.TrimSpace(f.git("log", "-1", "--format=%an <%ae>|%cn <%ce>", c))
			parents := strings.Fields(f.git("log", "-1", "--format=%P", c))
			parentLabels := make([]string, len(parents))
			for j, p := range parents {
				parentLabels[j] = labelOf(p)
			}
			raw := f.git("cat-file", "commit", c)
			_, msg, ok := strings.Cut(raw, "\n\n")
			if !ok {
				t.Fatalf("commit %s has no header/body separator", c)
			}
			msg = hex40Re.ReplaceAllStringFunc(msg, func(s string) string {
				if l, ok := labels[s]; ok {
					return "<OID40:" + l + ">"
				}
				return "<OID40>"
			})
			msg = hex12Re.ReplaceAllStringFunc(msg, func(s string) string {
				if l, ok := shortLabels[s]; ok {
					return "<OID12:" + l + ">"
				}
				return "<OID12>"
			})
			fmt.Fprintf(&b, "  commit %s tree=%s parents=%v ident=%s msg=%q\n", label, tree, parentLabels, ident, msg)
		}
	}
	b.WriteString("head: " + strings.TrimSpace(f.git("symbolic-ref", "HEAD")) + "\n")
	b.WriteString("index:\n" + f.git("ls-files", "-s"))
	b.WriteString("files:\n")
	err := filepath.WalkDir(f.repo, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(f.repo, path)
		if err != nil {
			return err
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			return nil
		}
		data, err := os.ReadFile(path) //nolint:gosec // test fixture repository file
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s:%q\n", filepath.ToSlash(rel), string(data))
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
	return b.String()
}

// TestDevscriptsFastImportMatchesLegacy verifies that every fast-import-based
// devscripts fixture helper produces the exact same history, author/committer
// identities, commit message bytes, index, and work tree as the legacy git
// helper.
func TestDevscriptsFastImportMatchesLegacy(t *testing.T) {
	t.Parallel()
	realContext := doctestutil.ReadDoc(t, contextPath)
	form := seenRangeForm(t)

	for _, tc := range []struct {
		name string
		ctx  string
	}{
		{"buildRRBase_with_context", realContext},
		{"buildRRBase_without_context", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fiDir := t.TempDir()
			buildRRBase(t, fiDir, tc.ctx)
			fi := &gitFixture{t: t, home: filepath.Join(fiDir, "home"), tmp: filepath.Join(fiDir, "tmp"), repo: filepath.Join(fiDir, "repo")}

			leg, _ := legacyBuildRRBase(t, t.TempDir(), tc.ctx)
			if got, want := fullRepoHistoryShape(t, fi), fullRepoHistoryShape(t, leg); got != want {
				t.Errorf("%s differs from legacy:\ngot:\n%s\nwant:\n%s", tc.name, got, want)
			}
		})
	}

	t.Run("buildHRDBase", func(t *testing.T) {
		t.Parallel()
		markers := markersPlanWith(t, "high")
		single := rrPlanSample(t, "single.md")
		fiDir := t.TempDir()
		buildHRDBase(t, fiDir, realContext, markers, single)
		fi := &gitFixture{t: t, home: filepath.Join(fiDir, "home"), tmp: filepath.Join(fiDir, "tmp"), repo: filepath.Join(fiDir, "repo")}

		leg, _ := legacyBuildHRDBase(t, t.TempDir(), realContext, markers, single)
		if got, want := fullRepoHistoryShape(t, fi), fullRepoHistoryShape(t, leg); got != want {
			t.Errorf("buildHRDBase differs from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("rrConfigBranch", func(t *testing.T) {
		t.Parallel()
		fi := newRRFixtureWithContext(t, form, realContext)
		rrConfigBranch(fi)
		if fi.workTreeDirty {
			t.Fatal("rrConfigBranch left workTreeDirty = true")
		}

		legGF, legBase := legacyBuildRRBase(t, t.TempDir(), realContext)
		leg := &rrFixture{gitFixture: legGF, form: form, contextDoc: realContext, m0: legBase.m0, mb: legBase.mb}
		legacyRRConfigBranch(leg)

		if got, want := fullRepoHistoryShape(t, fi.gitFixture), fullRepoHistoryShape(t, leg.gitFixture); got != want {
			t.Errorf("rrConfigBranch differs from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("work_record_plan_readme_side_mainMerge_bookkept", func(t *testing.T) {
		t.Parallel()
		fi := newRRFixtureWithContext(t, form, realContext)
		bookkept("bk-req-draft.md", "bk-req-approved.md")(fi)
		c2, c3 := fi.workPair("c2", "c3")
		fi.record("rec", fi.seen(fi.mb, c2, "coderabbit"), fi.seen(c2, c3, "coderabbit"))
		fi.plan(rrMarkersPlan, "markers-created.md")
		fi.readme("hello\n")
		fi.side("side", fi.mb)
		fi.mainMerge("m2")
		fi.works(3)

		legGF, legBase := legacyBuildRRBase(t, t.TempDir(), realContext)
		leg := &rrFixture{gitFixture: legGF, form: form, contextDoc: realContext, m0: legBase.m0, mb: legBase.mb}
		leg.write(rrReq, rrPlanSample(t, "bk-req-draft.md"))
		leg.write(rrSource, "m0\nc1\n")
		leg.commit("c1")
		lc1 := leg.rev("HEAD")
		leg.git("commit", "-q", "--allow-empty", "-m", "record\n\n"+leg.seen(leg.mb, lc1, "coderabbit"))
		leg.write(rrReq, rrPlanSample(t, "bk-req-approved.md"))
		leg.commit("bookkeeping")
		leg.write(rrSource, "m0\nc1\nc2\n")
		leg.commit("c2")
		lc2 := leg.rev("HEAD")
		leg.write(rrSource, "m0\nc1\nc2\nc3\n")
		leg.commit("c3")
		lc3 := leg.rev("HEAD")
		leg.git("commit", "-q", "--allow-empty", "-m", "rec\n\n"+leg.seen(leg.mb, lc2, "coderabbit")+"\n"+leg.seen(lc2, lc3, "coderabbit"))
		leg.write(rrMarkersPlan, rrPlanSample(t, "markers-created.md"))
		leg.commit("update the plan with markers-created.md")
		leg.write("README.en.md", "hello\n")
		leg.commit("sync README.en.md")
		leg.git("switch", "-q", "-c", "side", leg.mb)
		leg.write("side.txt", "side\n")
		leg.commit("side")
		leg.git("switch", "-q", "feature")
		leg.git("switch", "-q", "--detach", "refs/remotes/origin/main")
		leg.write("docs/m2.md", "m2\n")
		leg.commit("m2")
		next := leg.rev("HEAD")
		leg.git("switch", "-q", "feature")
		leg.git("update-ref", "refs/remotes/origin/main", next)
		leg.git("merge", "-q", "--no-ff", "--no-edit", next)
		for i := range 3 {
			data, err := os.ReadFile(filepath.Join(leg.repo, rrSource))
			if err != nil {
				t.Fatal(err)
			}
			subj := fmt.Sprintf("c%d", i)
			leg.write(rrSource, string(data)+subj+"\n")
			leg.commit(subj)
		}

		if got, want := fullRepoHistoryShape(t, fi.gitFixture), fullRepoHistoryShape(t, leg.gitFixture); got != want {
			t.Errorf("rrFixture fast-import helpers differ from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("unconfirmableMerge_octopus", func(t *testing.T) {
		t.Parallel()
		fi := newRRFixtureWithContext(t, form, realContext)
		fi.work("c1")
		fi.unconfirmableMerge("octopus")

		legGF, legBase := legacyBuildRRBase(t, t.TempDir(), realContext)
		leg := &rrFixture{gitFixture: legGF, form: form, contextDoc: realContext, m0: legBase.m0, mb: legBase.mb}
		leg.write(rrSource, "m0\nc1\n")
		leg.commit("c1")
		head := leg.rev("HEAD")
		old := leg.rev("refs/remotes/origin/main")
		next := strings.TrimSpace(leg.git("commit-tree", leg.rev(old+"^{tree}"), "-p", old, "-m", "main moves on"))
		leg.git("update-ref", "refs/remotes/origin/main", next)
		merge := strings.TrimSpace(leg.git("commit-tree", leg.rev(head+"^{tree}"), "-p", head, "-p", next, "-p", old, "-m", "merge octopus"))
		leg.git("reset", "-q", "--hard", merge)

		if got, want := fullRepoHistoryShape(t, fi.gitFixture), fullRepoHistoryShape(t, leg.gitFixture); got != want {
			t.Errorf("unconfirmableMerge(octopus) differs from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("hrdFixture_work_and_record", func(t *testing.T) {
		t.Parallel()
		markers := markersPlanWith(t, "high")
		single := rrPlanSample(t, "single.md")
		fi := loadHRDFixture(t, realContext, markers, single)
		fi.work("w1")
		fi.work("w2")
		fi.record("rec", "Implementation model: "+fi.mb[:12]+".."+fi.head()[:12]+" claude-opus-example")

		legGF, legMB := legacyBuildHRDBase(t, t.TempDir(), realContext, markers, single)
		legGF.write(rrSource, "m0\nw1\n")
		legGF.commit("w1")
		legGF.write(rrSource, "m0\nw1\nw2\n")
		legGF.commit("w2")
		legGF.git("commit", "-q", "--allow-empty", "-m", "rec\n\nImplementation model: "+legMB[:12]+".."+legGF.rev("HEAD")[:12]+" claude-opus-example")

		if got, want := fullRepoHistoryShape(t, fi.gitFixture), fullRepoHistoryShape(t, legGF); got != want {
			t.Errorf("hrdFixture work/record differs from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})
}
