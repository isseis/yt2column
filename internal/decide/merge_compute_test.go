//go:build test

package decide

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// mergeShape is a repository where main and feature each moved on from
// base: mainTip is main's commit after base (also refs/remotes/origin/main),
// and p1 is feature's commit after base.
type mergeShape struct {
	f                 *repoFixture
	base, mainTip, p1 string
}

// newMergeShape builds the shape; mainFiles and featureFiles are each side's
// files, written over base's a.txt ("one\ntwo\nthree\n").
func newMergeShape(t *testing.T, mainFiles, featureFiles map[string]string) mergeShape {
	t.Helper()
	f := newRepoFixture(t)
	f.write("a.txt", []byte("one\ntwo\nthree\n"))
	base := f.commit("base")
	for p, c := range mainFiles {
		f.write(p, []byte(c))
	}
	mainTip := f.commit("main moves on")
	f.git("update-ref", "refs/remotes/origin/main", mainTip)
	f.git("switch", "-q", "-c", "feature", base)
	for p, c := range featureFiles {
		f.write(p, []byte(c))
	}
	p1 := f.commit("feature")
	return mergeShape{f: f, base: base, mainTip: mainTip, p1: p1}
}

// mergeWithTree commits a merge of p1 and mainTip whose tree is p1's tree
// with files written over it, and moves feature to it.
func (m mergeShape) mergeWithTree(files map[string]string) string {
	f := m.f
	f.git("switch", "-q", "--detach", m.p1)
	for p, c := range files {
		f.write(p, []byte(c))
	}
	f.git("add", "-A")
	tree := strings.TrimSpace(f.git("write-tree"))
	f.git("reset", "-q", "--hard", m.p1)
	merge := strings.TrimSpace(f.git("commit-tree", tree, "-p", m.p1, "-p", m.mainTip, "-m", "merge main"))
	f.git("switch", "-q", "-C", "feature", merge)
	return merge
}

// cleanMerge commits the merge git itself makes of p1 and mainTip.
func (m mergeShape) cleanMerge() string {
	m.f.git("switch", "-q", "feature")
	m.f.git("reset", "-q", "--hard", m.p1)
	m.f.git("merge", "-q", "--no-ff", "--no-edit", m.mainTip)
	return strings.TrimSpace(m.f.git("rev-parse", "HEAD"))
}

// gitStatus runs git in the fixture's work tree and returns its standard
// output and exit status, without failing the test on a non-zero status.
func (f *repoFixture) gitStatus(args ...string) (string, int) {
	f.t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // git with test fixture arguments
	cmd.Dir = f.dir
	cmd.Env = f.env()
	out, err := cmd.Output()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return string(out), exitErr.ExitCode()
	}
	if err != nil {
		f.t.Fatalf("git %v: %v", args, err)
	}
	return string(out), 0
}

// state loads the branch at head from dir (the work tree's top when "").
func (m mergeShape) state(t *testing.T, dir, head string) *rrState {
	t.Helper()
	inv, _, _ := m.f.inv(m.mainTip)
	if dir != "" {
		inv.Dir = dir
	}
	slot := newBatchSlot(context.Background(), inv)
	t.Cleanup(func() {
		var err error
		slot.closeInto(&err)
	})
	s, err := loadBranch(context.Background(), inv, slot, head, "")
	if err != nil {
		t.Fatalf("loadBranch: %v", err)
	}
	t.Cleanup(func() { _ = s.close() })
	return s
}

// objectFiles lists every file under root (an object directory).
func objectFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files)
	return files
}

// tmpEntries lists the fixture's TMPDIR.
func tmpEntries(t *testing.T, f *repoFixture) []string {
	t.Helper()
	entries, err := os.ReadDir(f.tmp)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestRecomputedSame(t *testing.T) {
	t.Parallel()
	disjointMain := map[string]string{"m.txt": "main\n"}
	disjointFeature := map[string]string{"f.txt": "feature\n"}
	conflictMain := map[string]string{"a.txt": "one\nmain\nthree\n"}
	conflictFeature := map[string]string{"a.txt": "one\nfeature\nthree\n"}
	cases := []struct {
		name             string
		main, feature    map[string]string
		merge            func(m mergeShape) string
		wantSame, wantOK bool
	}{
		{
			name: "clean merge", main: disjointMain, feature: disjointFeature,
			merge:    mergeShape.cleanMerge,
			wantSame: true, wantOK: true,
		},
		{
			name: "change added in the merge", main: disjointMain, feature: disjointFeature,
			merge: func(m mergeShape) string {
				return m.mergeWithTree(map[string]string{"m.txt": "main\n", "f.txt": "feature\nadded in the merge\n"})
			},
			wantOK: true,
		},
		{
			name: "conflict resolved by hand", main: conflictMain, feature: conflictFeature,
			merge: func(m mergeShape) string {
				return m.mergeWithTree(map[string]string{"a.txt": "one\nresolved\nthree\n"})
			},
			wantOK: true,
		},
		{
			name: "conflict committed with one side's text", main: conflictMain, feature: conflictFeature,
			merge: func(m mergeShape) string {
				return m.mergeWithTree(nil)
			},
			wantOK: true,
		},
		{
			name: "conflict markers committed as the merge", main: conflictMain, feature: conflictFeature,
			merge: func(m mergeShape) string {
				// git merge-tree exits 1 on a conflict, with the tree on the
				// first line, which the fixture's git helper takes as failure.
				out, _ := m.f.gitStatus("merge-tree", "--write-tree", m.p1, m.mainTip)
				tree, _, _ := strings.Cut(out, "\n")
				merge := strings.TrimSpace(m.f.git("commit-tree", tree, "-p", m.p1, "-p", m.mainTip, "-m", "merge main"))
				m.f.git("switch", "-q", "-C", "feature", merge)
				return merge
			},
			wantOK: true,
		},
		{
			name: "merge driver attribute on a path both sides changed", main: conflictMain,
			feature: map[string]string{"a.txt": "one\nfeature\nthree\n", ".gitattributes": "a.txt merge=ours\n"},
			merge: func(m mergeShape) string {
				return m.mergeWithTree(nil)
			},
		},
		{
			name: "merge driver attribute added on main", main: map[string]string{"a.txt": "one\nmain\nthree\n", ".gitattributes": "a.txt merge=custom\n"},
			feature: conflictFeature,
			merge: func(m mergeShape) string {
				return m.mergeWithTree(nil)
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			m := newMergeShape(t, c.main, c.feature)
			merge := c.merge(m)
			s := m.state(t, "", merge)
			same, ok, err := s.recomputedSame(context.Background(), merge, m.p1, m.mainTip)
			if err != nil || same != c.wantSame || ok != c.wantOK {
				t.Errorf("recomputedSame = %v, %v, %v; want %v, %v, nil", same, ok, err, c.wantSame, c.wantOK)
			}
		})
	}
}

// TestRecomputedSameRefusedConfig checks that the refusal rules of
// gitmerge's driver configuration make a clean merge unconfirmable.
func TestRecomputedSameRefusedConfig(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		setup func(f *repoFixture)
	}{
		{name: "info/attributes", setup: func(f *repoFixture) {
			f.write(".git/info/attributes", []byte("*.txt merge=union\n"))
		}},
		{name: "merge.default", setup: func(f *repoFixture) {
			f.git("config", "merge.default", "union")
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			m := newMergeShape(t, map[string]string{"m.txt": "main\n"}, map[string]string{"f.txt": "feature\n"})
			merge := m.cleanMerge()
			c.setup(m.f)
			s := m.state(t, "", merge)
			same, ok, err := s.recomputedSame(context.Background(), merge, m.p1, m.mainTip)
			if err != nil || same || ok {
				t.Errorf("recomputedSame = %v, %v, %v; want false, false, nil", same, ok, err)
			}
		})
	}
}

// TestRecomputedSameTwoMergeBases checks that parents with two merge-bases
// (a criss-cross history) make the merge unconfirmable.
func TestRecomputedSameTwoMergeBases(t *testing.T) {
	t.Parallel()
	f := newRepoFixture(t)
	f.write("a.txt", []byte("a\n"))
	base := f.commit("base")
	f.write("x.txt", []byte("x\n"))
	x := f.commit("x")
	f.git("switch", "-q", "-c", "other", base)
	f.write("y.txt", []byte("y\n"))
	y := f.commit("y")
	f.git("merge", "-q", "--no-ff", "--no-edit", x)
	p2 := f.commit("other on")
	f.git("update-ref", "refs/remotes/origin/main", p2)
	f.git("switch", "-q", "main")
	f.git("merge", "-q", "--no-ff", "--no-edit", y)
	f.write("z.txt", []byte("z\n"))
	p1 := f.commit("main on")
	f.git("merge", "-q", "--no-ff", "--no-edit", p2)
	merge := strings.TrimSpace(f.git("rev-parse", "HEAD"))
	m := mergeShape{f: f, base: base, mainTip: p2, p1: p1}
	s := m.state(t, "", merge)
	same, ok, err := s.recomputedSame(context.Background(), merge, p1, p2)
	if err != nil || same || ok {
		t.Errorf("recomputedSame = %v, %v, %v; want false, false, nil", same, ok, err)
	}
}

// TestRecomputedSameWritesNoRepositoryObject checks that the merge
// computation adds no object to the repository's object directory, writes
// its objects to the temporary object directory under TMPDIR, and leaves
// TMPDIR as it found it after close, from the main work tree and from a
// linked worktree.
func TestRecomputedSameWritesNoRepositoryObject(t *testing.T) {
	t.Parallel()
	for _, linked := range []bool{false, true} {
		name := "main work tree"
		if linked {
			name = "linked worktree"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := newMergeShape(t, map[string]string{"m.txt": "main\n"}, map[string]string{"f.txt": "feature\n"})
			// The merge's tree differs from what git computes, so the computed
			// tree is an object the repository does not have.
			merge := m.mergeWithTree(map[string]string{"m.txt": "main\n", "f.txt": "edited\n"})
			dir := ""
			if linked {
				dir = filepath.Join(filepath.Dir(m.f.dir), "linked")
				m.f.git("worktree", "add", "-q", "--detach", dir, merge)
			}
			repoObjects := m.f.path(".git/objects")
			before := objectFiles(t, repoObjects)
			s := m.state(t, dir, merge)
			same, ok, err := s.recomputedSame(context.Background(), merge, m.p1, m.mainTip)
			if err != nil || same || !ok {
				t.Fatalf("recomputedSame = %v, %v, %v; want false, true, nil", same, ok, err)
			}
			if after := objectFiles(t, repoObjects); !slices.Equal(before, after) {
				t.Errorf("repository objects changed:\nbefore %v\nafter  %v", before, after)
			}
			if s.scratch == nil || len(objectFiles(t, s.scratch.dir)) == 0 {
				t.Errorf("no object in the temporary object directory")
			}
			if err := s.close(); err != nil {
				t.Fatalf("close: %v", err)
			}
			if got := tmpEntries(t, m.f); len(got) != 0 {
				t.Errorf("TMPDIR holds %v after close, want nothing", got)
			}
		})
	}
}

// TestRecomputedSameTmpDir checks that an empty or relative TMPDIR fails
// the merge computation instead of falling back to a default directory.
func TestRecomputedSameTmpDir(t *testing.T) {
	t.Parallel()
	for _, tmp := range []string{"", "."} {
		t.Run("TMPDIR="+tmp, func(t *testing.T) {
			t.Parallel()
			m := newMergeShape(t, map[string]string{"m.txt": "main\n"}, map[string]string{"f.txt": "feature\n"})
			merge := m.cleanMerge()
			s := m.state(t, "", merge)
			s.tmpDir = tmp
			_, _, err := s.recomputedSame(context.Background(), merge, m.p1, m.mainTip)
			if !errors.Is(err, errTmpDir) {
				t.Errorf("recomputedSame error = %v, want errTmpDir", err)
			}
		})
	}
}

// TestMergeGateRangeFormLeavesEarlierMerges checks that merge-gate's range
// form does not compute a merge commit before START: with a TMPDIR that
// would fail any merge computation, the commit after a merge of main still
// gets its REVIEW.
func TestMergeGateRangeFormLeavesEarlierMerges(t *testing.T) {
	t.Parallel()
	m := newMergeShape(t, map[string]string{"m.txt": "main\n"}, map[string]string{"f.txt": "feature\n"})
	merge := m.cleanMerge()
	m.f.write("g.txt", []byte("after\n"))
	c := m.f.commit("after the merge")
	s := m.state(t, "", c)
	s.tmpDir = ""
	got, err := s.mergeGateTargets(context.Background(), []string{c}, rrPatterns{}, sideHeavy)
	want := "REVIEW " + merge + " 1 range\ncommit " + c + "\n"
	if err != nil || got != want {
		t.Errorf("mergeGateTargets = %q, %v; want %q, nil", got, err, want)
	}
}
