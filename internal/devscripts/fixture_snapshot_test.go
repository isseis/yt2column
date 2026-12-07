//go:build test

package devscripts

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// The shared fixture states are copied instead of rebuilt in every case, which
// is only sound while a copy is the same state a rebuild gives. These tests
// build each shared state the way the cases used to (the build function, run
// in a fresh directory, with no sharing) and compare it with a case's copy.

// repoShape describes the repository of f by what its copy must preserve: the
// refs with the tree, subject, and parent count of the commit each names (the
// commit IDs differ with the commit time, and a parent is named by one), the local configuration, the index
// entries, the work tree files with their content, and MERGE_HEAD. It fails
// t when copied is set and a file of the repository holds the name of a
// snapshot builder's directory (a rebuilt state has no builder).
func repoShape(t *testing.T, f *gitFixture, copied bool) string {
	t.Helper()
	var b strings.Builder
	refs := strings.Fields(f.git("for-each-ref", "--format=%(refname)"))
	b.WriteString("refs:\n")
	for _, ref := range refs {
		// The commit ID differs with the commit time, and so does a parent's
		// ID, so the shape holds the tree, the subject, and the parent count.
		parents := len(strings.Fields(f.git("log", "-1", "--format=%P", ref)))
		fmt.Fprintf(&b, "%s %s|%d parents\n", ref, strings.TrimSpace(f.git("log", "-1", "--format=%T|%s", ref)), parents)
	}
	b.WriteString("head: " + strings.TrimSpace(f.git("symbolic-ref", "HEAD")) + "\n")
	b.WriteString("config:\n" + f.git("config", "--local", "--list"))
	b.WriteString("index:\n" + f.git("ls-files", "-s"))
	if _, err := os.Stat(filepath.Join(f.repo, ".git", "MERGE_HEAD")); err == nil {
		b.WriteString("MERGE_HEAD present\n")
	}
	b.WriteString("files:\n")
	err := filepath.WalkDir(f.repo, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path) //nolint:gosec // a file of the test's own fixture repository
		if err != nil {
			return err
		}
		if copied && bytes.Contains(data, []byte(snapshotRootPrefix)) {
			t.Errorf("%s holds the path of a snapshot builder's directory", path)
		}
		rel, err := filepath.Rel(f.repo, path)
		if err != nil {
			return err
		}
		// Git's own object and bookkeeping files differ in names and times
		// between builds; their content is compared through the commands above.
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			return nil
		}
		b.WriteString(filepath.ToSlash(rel) + "\n" + string(data) + "\n")
		return nil
	})
	if err != nil {
		t.Fatalf("read the repository: %v", err)
	}
	return b.String()
}

// rebuiltFixture builds a state with build in a fresh directory, as a case
// did before states were shared, and returns a fixture over its repository.
func rebuiltFixture(t *testing.T, build func(bt *testing.T, dir string)) *gitFixture {
	t.Helper()
	dir := t.TempDir()
	build(t, dir)
	return &gitFixture{t: t, home: filepath.Join(dir, "home"), tmp: filepath.Join(dir, "tmp"), repo: filepath.Join(dir, "repo")}
}

func TestFixtureSnapshotsMatchRebuilt(t *testing.T) {
	t.Parallel()
	realContext := doctestutil.ReadDoc(t, contextPath)
	markers := markersPlanWith(t, "high")
	single := rrPlanSample(t, "single.md")
	cases := []struct {
		name    string
		copied  func(t *testing.T) (*gitFixture, string)
		rebuilt func(t *testing.T) *gitFixture
	}{
		{
			name: "rr_fixture_with_context",
			copied: func(t *testing.T) (*gitFixture, string) {
				f := newRRFixtureWithContext(t, "", realContext)
				requireRRCommits(t, f)
				return f.gitFixture, f.mb
			},
			rebuilt: func(t *testing.T) *gitFixture {
				return rebuiltFixture(t, func(bt *testing.T, dir string) { buildRRBase(bt, dir, realContext) })
			},
		},
		{
			name: "rr_fixture_without_context",
			copied: func(t *testing.T) (*gitFixture, string) {
				f := newRRFixtureWithContext(t, "", "")
				requireRRCommits(t, f)
				return f.gitFixture, f.mb
			},
			rebuilt: func(t *testing.T) *gitFixture {
				return rebuiltFixture(t, func(bt *testing.T, dir string) { buildRRBase(bt, dir, "") })
			},
		},
		{
			name: "rr_config_branch",
			copied: func(t *testing.T) (*gitFixture, string) {
				form := seenRangeForm(t)
				sn := loadRRConfigGroup(t, []string{"TestFixtureSnapshotsMatchRebuilt", "git config", "coverage"}, form, crossCheckForms{}, realContext, rrConfigBranch)
				f := rrFixtureOverGroup(t, sn, form, crossCheckForms{}, realContext)
				requireRRCommits(t, f)
				return f.gitFixture, f.mb
			},
			rebuilt: func(t *testing.T) *gitFixture {
				form := seenRangeForm(t)
				return rebuiltFixture(t, func(bt *testing.T, dir string) {
					b := buildRRBase(bt, dir, realContext)
					gf := &gitFixture{
						t: bt, home: filepath.Join(dir, "home"), tmp: filepath.Join(dir, "tmp"), repo: filepath.Join(dir, "repo"),
					}
					gf.initFeatureShadow(b.lastTime, b.mb, b.mb)
					f := &rrFixture{
						gitFixture: gf,
						form:       form, contextDoc: realContext, m0: b.m0, mb: b.mb, mainMerged: b.mb,
					}
					rrConfigBranch(f)
				})
			},
		},
		{
			name: "rr_shared_case",
			copied: func(t *testing.T) (*gitFixture, string) {
				form := seenRangeForm(t)
				sn := loadRRCase(t, []string{"TestFixtureSnapshotsMatchRebuilt", "coverage", representativeCase(t).name, realContext}, representativeCase(t), form, crossCheckForms{}, realContext)
				f := rrFixtureOverGroup(t, sn, form, crossCheckForms{}, realContext)
				requireRRCommits(t, f)
				return f.gitFixture, f.mb
			},
			rebuilt: func(t *testing.T) *gitFixture {
				form := seenRangeForm(t)
				return rebuiltFixture(t, func(bt *testing.T, dir string) {
					b := buildRRBase(bt, dir, realContext)
					gf := &gitFixture{
						t: bt, home: filepath.Join(dir, "home"), tmp: filepath.Join(dir, "tmp"), repo: filepath.Join(dir, "repo"),
					}
					gf.initFeatureShadow(b.lastTime, b.mb, b.mb)
					f := &rrFixture{
						gitFixture: gf,
						form:       form, contextDoc: realContext, m0: b.m0, mb: b.mb, mainMerged: b.mb,
					}
					representativeCase(bt).setup(f)
				})
			},
		},
		{
			name: "hrd_fixture",
			copied: func(t *testing.T) (*gitFixture, string) {
				f := loadHRDFixture(t, realContext, markers, single)
				return f.gitFixture, f.mb
			},
			rebuilt: func(t *testing.T) *gitFixture {
				return rebuiltFixture(t, func(bt *testing.T, dir string) { buildHRDBase(bt, dir, realContext, markers, single) })
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f, mb := tc.copied(t)
			if got := f.rev("refs/remotes/origin/main"); got != mb {
				t.Errorf("the fixture's mb %s is not origin/main %s", mb, got)
			}
			got, want := repoShape(t, f, true), repoShape(t, tc.rebuilt(t), false)
			if got != want {
				t.Errorf("the copy differs from the rebuilt state\ncopy:\n%s\nrebuilt:\n%s", got, want)
			}
		})
	}
}

// TestGitFixtureDisablesAutoMaintenance checks that a case's copy of a shared
// fixture repository has git's automatic maintenance turned off, so a
// background run cannot write into the snapshot while the copy is made.
func TestGitFixtureDisablesAutoMaintenance(t *testing.T) {
	t.Parallel()
	f := newGitFixtureFromSnapshot(t, loadRRBase(t, doctestutil.ReadDoc(t, contextPath)))
	for _, tc := range []struct{ key, want string }{
		{"gc.auto", "0"},
		{"maintenance.auto", "false"},
	} {
		if got := strings.TrimSpace(f.git("config", "--get", tc.key)); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.key, got, tc.want)
		}
	}
}

// requireRRCommits fails t unless the fixture's m0 and mb are the commits of
// main they name: mb is origin/main and m0 is its parent.
func requireRRCommits(t *testing.T, f *rrFixture) {
	t.Helper()
	if got := f.rev("refs/remotes/origin/main~1"); got != f.m0 {
		t.Errorf("the fixture's m0 %s is not the parent of origin/main (%s)", f.m0, got)
	}
}

// representativeCase is a coverage case whose setup builds a side branch and
// merges it into the branch, so its copy holds a merge commit. A case that
// moves origin/main (mainMerge) is not used: the merge subject names a commit
// ID, which differs between a copy and a rebuild.
func representativeCase(t *testing.T) rrCase {
	t.Helper()
	const name = "merge commit inside a seen range"
	for _, c := range coverageCases() {
		if c.name == name {
			return c
		}
	}
	t.Fatalf("no coverage case is named %q", name)
	return rrCase{}
}
