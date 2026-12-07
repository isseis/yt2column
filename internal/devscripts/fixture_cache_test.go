//go:build test

package devscripts

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// TestGitFixtureRefCacheInvalidation verifies that gitFixture caches HEAD and
// refs/remotes/origin/main across named fast-import helpers and shared
// snapshots, and returns fresh OIDs after mutations via generic git, direct
// commit/merge/record-fallback calls, .git/ writes, and decide tool runs.
func TestGitFixtureRefCacheInvalidation(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)

	t.Run("named_methods_keep_cache_matching_git", func(t *testing.T) {
		t.Parallel()
		f := newRRFixture(t, form)
		if !f.cachedHeadOK || !f.cachedOriginMainOK {
			t.Fatalf("newRRFixture cache not seeded: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
		}
		assertMatchesGit := func(step string) {
			t.Helper()
			if !f.cachedHeadOK || !f.cachedOriginMainOK {
				t.Fatalf("%s: expected cached refs, got headOK=%v originMainOK=%v", step, f.cachedHeadOK, f.cachedOriginMainOK)
			}
			if got, want := f.head(), f.rev("HEAD"); got != want {
				t.Errorf("%s: cached head = %s, git rev-parse = %s", step, got, want)
			}
			if got, want := f.originMainOID(), f.rev("refs/remotes/origin/main"); got != want {
				t.Errorf("%s: cached origin/main = %s, git rev-parse = %s", step, got, want)
			}
		}
		assertMatchesGit("initial")
		f.work("c1")
		assertMatchesGit("work")
		f.workPair("c2", "c3")
		assertMatchesGit("workPair")
		f.record("rec", f.seen(f.mb, f.head(), "coderabbit"))
		assertMatchesGit("record")
		f.mainMerge("m1")
		assertMatchesGit("mainMerge")
		f.unconfirmableMerge("octopus")
		assertMatchesGit("octopus")
	})

	t.Run("generic_git_invalidates_rr_cache", func(t *testing.T) {
		t.Parallel()
		f := newRRFixture(t, form)
		c1 := f.work("c1")
		if !f.cachedHeadOK || !f.cachedOriginMainOK {
			t.Fatalf("cache not populated before generic git: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
		}
		if f.head() != c1 || f.originMainOID() != f.mb {
			t.Fatalf("unexpected cached values before write: head=%s originMain=%s", f.head(), f.originMainOID())
		}

		f.git("update-ref", "refs/remotes/origin/main", f.m0)
		f.git("reset", "-q", "--hard", f.m0)
		if f.cachedHeadOK || f.cachedOriginMainOK {
			t.Fatalf("generic git left cache valid: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
		}
		if got := f.originMainOID(); got != f.m0 {
			t.Errorf("originMainOID after update-ref = %s, want %s", got, f.m0)
		}
		if got := f.head(); got != f.m0 {
			t.Errorf("head after reset = %s, want %s", got, f.m0)
		}
	})

	t.Run("generic_git_invalidates_hrd_tryRevCommit", func(t *testing.T) {
		t.Parallel()
		f := loadHRDFixture(t, doctestutil.ReadDoc(t, contextPath), markersPlanWith(t, "high"), "")
		if !f.cachedOriginMainOK || f.tryRevCommit() != f.mb {
			t.Fatalf("hrdFixture cache not seeded: originMainOK=%v got=%s want=%s", f.cachedOriginMainOK, f.tryRevCommit(), f.mb)
		}
		c1 := f.work("c1")
		f.git("update-ref", "refs/remotes/origin/main", c1)
		if f.cachedOriginMainOK {
			t.Fatal("generic git left hrd origin/main cache valid")
		}
		if got := f.tryRevCommit(); got != c1 {
			t.Errorf("tryRevCommit after update-ref = %s, want %s", got, c1)
		}
		// Point origin/main to a tree object; tryRevCommit must return "".
		tree := f.rev(c1 + "^{tree}")
		f.git("update-ref", "refs/remotes/origin/main", tree)
		if got := f.tryRevCommit(); got != "" {
			t.Errorf("tryRevCommit on tree ref = %q, want empty", got)
		}
		// Delete origin/main; tryRevCommit must return "".
		f.git("update-ref", "-d", "refs/remotes/origin/main")
		if got := f.tryRevCommit(); got != "" {
			t.Errorf("tryRevCommit on deleted ref = %q, want empty", got)
		}
	})

	t.Run("shared_snapshot_starts_cached_and_invalidates_on_write", func(t *testing.T) {
		t.Parallel()
		realContext := doctestutil.ReadDoc(t, contextPath)
		rep := representativeCase(t)
		sn := loadRRCase(t, []string{"TestGitFixtureRefCacheInvalidation", rep.name}, rep, form, crossCheckForms{}, realContext)
		f := rrFixtureOverGroup(t, sn, form, crossCheckForms{}, realContext)
		if !f.cachedHeadOK || !f.cachedOriginMainOK {
			t.Fatalf("shared snapshot fixture did not start with cached refs: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
		}
		beforeHead := f.head()
		beforeMain := f.originMainOID()
		if beforeHead != f.rev("HEAD") || beforeMain != f.rev("refs/remotes/origin/main") {
			t.Fatalf("seeded snapshot refs disagree with git: head=%s originMain=%s", beforeHead, beforeMain)
		}

		f.git("update-ref", "refs/remotes/origin/main", f.m0)
		f.git("commit", "-q", "--allow-empty", "-m", "after copy")
		if got := f.originMainOID(); got != f.m0 {
			t.Errorf("originMainOID after write = %s, want %s", got, f.m0)
		}
		if got := f.head(); got == beforeHead || got != f.rev("HEAD") {
			t.Errorf("head after commit = %s, want new HEAD %s (before=%s)", got, f.rev("HEAD"), beforeHead)
		}
	})

	t.Run("direct_commit_merge_and_record_fallback_invalidate_head", func(t *testing.T) {
		t.Parallel()
		f := newRRFixture(t, form)
		before := f.head()
		if !f.cachedHeadOK {
			t.Fatal("cachedHeadOK false before commit")
		}
		f.write("extra.txt", "hello\n")
		f.commit("direct commit")
		if f.cachedHeadOK {
			t.Fatal("commit left cachedHeadOK true")
		}
		afterCommit := f.head()
		if afterCommit == before || afterCommit != f.rev("HEAD") {
			t.Fatalf("head after commit = %s, want %s (before=%s)", afterCommit, f.rev("HEAD"), before)
		}

		// Force record's direct gitIn commit fallback by leaving pendingWrites set.
		if !f.cachedHeadOK {
			t.Fatal("cachedHeadOK false before record fallback")
		}
		f.write("unstaged.txt", "x\n")
		f.record("fallback record")
		if f.cachedHeadOK {
			t.Fatal("record fallback left cachedHeadOK true")
		}
		afterRecord := f.head()
		if afterRecord == afterCommit || afterRecord != f.rev("HEAD") {
			t.Fatalf("head after record fallback = %s, want %s (before=%s)", afterRecord, f.rev("HEAD"), afterCommit)
		}

		// rrFixture.merge moves HEAD while preserving cached origin/main.
		f.side("merge-side", f.mb)
		mergeOID := f.merge("merge-side")
		if mergeOID == afterRecord || mergeOID != f.rev("HEAD") {
			t.Fatalf("head after merge = %s, want %s (before=%s)", mergeOID, f.rev("HEAD"), afterRecord)
		}
		if !f.cachedOriginMainOK || f.originMainOID() != f.mb {
			t.Errorf("merge corrupted origin/main cache: ok=%v got=%s want=%s", f.cachedOriginMainOK, f.originMainOID(), f.mb)
		}

		// hrdFixture.record fallback with pendingWrites set also returns new HEAD.
		hf := loadHRDFixture(t, doctestutil.ReadDoc(t, contextPath), markersPlanWith(t, "high"), "")
		hBefore := hf.head()
		hf.write("unstaged.txt", "y\n")
		hAfter := hf.record("hrd fallback record")
		if hAfter == hBefore || hAfter != hf.rev("HEAD") {
			t.Errorf("hrd record fallback head = %s, want %s (before=%s)", hAfter, hf.rev("HEAD"), hBefore)
		}
	})

	t.Run("gitdir_write_and_tool_run_invalidate_cache", func(t *testing.T) {
		t.Parallel()
		f := newRRFixture(t, form)
		c1 := f.work("c1")
		if !f.cachedHeadOK || !f.cachedOriginMainOK || f.head() != c1 || f.originMainOID() != f.mb {
			t.Fatalf("cache not populated before .git ref write: headOK=%v originMainOK=%v", f.cachedHeadOK, f.cachedOriginMainOK)
		}
		// Mutate loose ref files directly via f.write under .git/ and verify
		// observable reads return the new OIDs rather than cached values.
		f.write(".git/refs/remotes/origin/main", f.m0+"\n")
		if got := f.originMainOID(); got != f.m0 {
			t.Errorf("originMainOID after .git ref write = %s, want %s", got, f.m0)
		}
		// Re-populate HEAD cache before writing the feature ref so the next
		// write is what invalidates cachedHeadOK.
		if got := f.head(); got != c1 || !f.cachedHeadOK {
			t.Fatalf("head before feature ref write = %s (cached=%v), want %s (cached=true)", got, f.cachedHeadOK, c1)
		}
		f.write(".git/refs/heads/feature", f.m0+"\n")
		if got := f.head(); got != f.m0 {
			t.Errorf("head after .git ref write = %s, want %s", got, f.m0)
		}

		f2 := newRRFixture(t, form)
		f2.work("c1")
		if !f2.cachedHeadOK || !f2.cachedOriginMainOK {
			t.Fatal("cache not populated before runDecideTool")
		}
		_ = f2.runReviewRecords([]string{"coverage", "none", f2.head()})
		if f2.cachedHeadOK || f2.cachedOriginMainOK {
			t.Fatalf("runDecideTool left cache valid: headOK=%v originMainOK=%v", f2.cachedHeadOK, f2.cachedOriginMainOK)
		}
	})
}

// TestSharedSnapshotPreservesWorkTreeDirty verifies that a shared case whose
// setup leaves workTreeDirty set via fast-import starts unsynced after copy
// and aligns cleanly to HEAD when f.git triggers syncWorkTree.
func TestSharedSnapshotPreservesWorkTreeDirty(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)
	realContext := doctestutil.ReadDoc(t, contextPath)
	workCase := rrCase{
		name: "work_dirty_snapshot",
		prep: rrPrepShared,
		setup: func(f *rrFixture) []string {
			f.work("dirty-work")
			return []string{"none", f.head()}
		},
	}
	sn := loadRRCase(t, []string{"TestSharedSnapshotPreservesWorkTreeDirty", workCase.name}, workCase, form, crossCheckForms{}, realContext)
	f := rrFixtureOverGroup(t, sn, form, crossCheckForms{}, realContext)
	if before := f.gitRaw("status", "--porcelain"); before == "" {
		t.Fatal("copied snapshot work tree was already clean before syncWorkTree, so test checks nothing")
	}
	if after := f.git("status", "--porcelain"); after != "" {
		t.Errorf("git status after sync on copied snapshot = %q, want clean work tree", after)
	}
}

// TestGitFixtureShadowStateInvalidation verifies fast-import shadow-state
// invalidation across .git/HEAD writes, direct work-tree mutations via
// mutateWorkTree, overlapping paths in mainMergeFiles, and rrSource updates in
// mainMergeFiles.
func TestGitFixtureShadowStateInvalidation(t *testing.T) {
	t.Parallel()
	form := seenRangeForm(t)

	t.Run("gitdir_head_write_invalidates_branch_and_source_state", func(t *testing.T) {
		t.Parallel()
		f := newRRFixture(t, form)
		f.side("other", f.mb)
		c1 := f.work("c1")
		if !f.onFeature || !f.srcKnown || !f.featurePathsKnown {
			t.Fatalf("shadow state not active before .git/HEAD write: onFeature=%v srcKnown=%v featurePathsKnown=%v",
				f.onFeature, f.srcKnown, f.featurePathsKnown)
		}

		f.write(".git/HEAD", "ref: refs/heads/other\n")
		if f.onFeature || f.srcKnown || f.featurePathsKnown {
			t.Fatalf(".git/HEAD write left shadow state valid: onFeature=%v srcKnown=%v featurePathsKnown=%v",
				f.onFeature, f.srcKnown, f.featurePathsKnown)
		}
		f.commit("commit on other")
		f.record("record on other")

		if got, want := f.rev("refs/heads/other"), f.rev("HEAD"); got != want {
			t.Errorf("refs/heads/other = %s, want HEAD %s", got, want)
		}
		if got := f.rev("refs/heads/feature"); got != c1 {
			t.Errorf("refs/heads/feature advanced to %s after .git/HEAD switch, want %s", got, c1)
		}
	})

	t.Run("mutateWorkTree_preserves_direct_edit_across_commit", func(t *testing.T) {
		t.Parallel()
		f := newRRFixture(t, form)
		f.work("c1")
		if !f.workTreeDirty || !f.srcKnown {
			t.Fatalf("expected dirty work tree and known src before mutateWorkTree: dirty=%v srcKnown=%v",
				f.workTreeDirty, f.srcKnown)
		}

		f.mutateWorkTree(func(repo string) {
			if err := os.WriteFile(filepath.Join(repo, rrSource), []byte("direct edit\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		})
		f.commit("direct edit")
		if got := f.gitRaw("show", "HEAD:"+rrSource); got != "direct edit\n" {
			t.Fatalf("HEAD:%s after commit = %q, want %q", rrSource, got, "direct edit\n")
		}

		c2 := f.work("c2")
		if got := f.gitRaw("show", c2+":"+rrSource); got != "direct edit\nc2\n" {
			t.Errorf("%s:%s after work = %q, want %q", c2, rrSource, got, "direct edit\nc2\n")
		}
	})

	t.Run("mainMergeFiles_overlapping_path_falls_back_to_three_way_merge", func(t *testing.T) {
		t.Parallel()
		f := newRRFixture(t, form)
		f.record("feature base")
		f.mainMergeFiles("base", map[string]string{"overlap.txt": "line1\nline2\nline3\nline4\nline5\n"})
		f.write("overlap.txt", "line1\nline2\nline3\nline4\nfeature-line5\n")
		f.commit("feature edit")
		if !f.onFeature || f.pendingWrites || !f.featurePathsKnown || f.mainMerged != f.originMainOID() {
			t.Fatalf("unexpected shadow state before overlapping merge: onFeature=%v pendingWrites=%v featurePathsKnown=%v mainMerged=%s originMain=%s",
				f.onFeature, f.pendingWrites, f.featurePathsKnown, f.mainMerged, f.originMainOID())
		}

		merge := f.mainMergeFiles("main edit", map[string]string{"overlap.txt": "main-line1\nline2\nline3\nline4\nline5\n"})
		want := "main-line1\nline2\nline3\nline4\nfeature-line5\n"
		if got := f.gitRaw("show", merge+":overlap.txt"); got != want {
			t.Errorf("merged overlap.txt = %q, want %q", got, want)
		}
	})

	t.Run("mainMergeFiles_rrSource_invalidates_srcKnown", func(t *testing.T) {
		t.Parallel()
		f := newRRFixture(t, form)
		f.record("feature base")
		f.mainMergeFiles("main updates src", map[string]string{rrSource: "m0\nfrom-main\n"})
		if !f.onFeature {
			t.Fatal("mainMergeFiles fell back to plain git instead of testing fast-import srcKnown invalidation")
		}
		if f.srcKnown {
			t.Fatal("mainMergeFiles writing rrSource left srcKnown true")
		}
		c1 := f.work("c1")
		if got := f.gitRaw("show", c1+":"+rrSource); got != "m0\nfrom-main\nc1\n" {
			t.Errorf("%s:%s after work = %q, want %q", c1, rrSource, got, "m0\nfrom-main\nc1\n")
		}

		f2 := newRRFixture(t, form)
		f2.record("feature base")
		f2.mainMergeFiles("disjoint", map[string]string{"docs/other.md": "ok\n"})
		if !f2.srcKnown {
			t.Error("mainMergeFiles on disjoint path unexpectedly cleared srcKnown")
		}
	})
}
