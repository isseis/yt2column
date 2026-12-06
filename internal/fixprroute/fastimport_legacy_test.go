//go:build test

package fixprroute

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/snapshottest"
)

func TestMain(m *testing.M) {
	os.Exit(runWithSnapshotStore(m))
}

func runWithSnapshotStore(m *testing.M) int {
	root, err := os.MkdirTemp("", "yt2column-fixprroute-snapshots-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create snapshot store directory: %v\n", err)
		return 1
	}
	snapshotStore = snapshottest.NewStore(root)
	code := m.Run()
	if err := snapshotStore.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "close snapshot store: %v\n", err)
		code = 1
	}
	if err := os.RemoveAll(root); err != nil {
		fmt.Fprintf(os.Stderr, "remove %s: %v\n", root, err)
		code = 1
	}
	return code
}

func legacyNewRepo(t *testing.T) *repo {
	t.Helper()
	root := t.TempDir()
	r := &repo{t: t, dir: filepath.Join(root, "repo"), home: filepath.Join(root, "home")}
	for _, d := range []string{r.dir, r.home} {
		if err := os.MkdirAll(d, repoDirMode); err != nil {
			t.Fatal(err)
		}
	}
	r.git("init", "-q", "-b", "main")
	r.git("config", "gc.auto", "0")
	r.git("config", "maintenance.auto", "false")
	r.write(contextPath, testContext)
	return r
}

func legacyScenarioBuild(t *testing.T, s scenario) *repo {
	t.Helper()
	r := legacyNewRepo(t)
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
	r.commit("branch")
	return r
}

func legacyBuildDocScenario(t *testing.T, path, change string) *repo {
	t.Helper()
	r := legacyNewRepo(t)
	if change != "add" {
		r.write(path, "before\n")
	}
	c := r.commit("main")
	r.setOriginMain(c)
	r.branch()
	switch change {
	case "add":
		r.write(path, "new\n")
	case "modify":
		r.write(path, "after\n")
	case "type change":
		r.remove(path)
		link := strings.TrimSpace(r.gitInput("README.md", "hash-object", "-w", "--stdin"))
		r.git("update-index", "--add", "--cacheinfo", "120000,"+link+","+path)
		r.git("commit", "-q", "-m", "symlink")
		// update-index only modifies the index; check out HEAD so work tree matches.
		r.git("checkout", "-q", "-f", "HEAD")
		return r
	}
	r.commit("branch")
	return r
}

func repoHistoryShape(t *testing.T, r *repo) string {
	t.Helper()
	r.syncWorkTree()
	var b strings.Builder
	b.WriteString("refs:\n")
	for ref := range strings.FieldsSeq(r.git("for-each-ref", "--format=%(refname)")) {
		fmt.Fprintf(&b, "REF %s\n", ref)
		for c := range strings.FieldsSeq(r.git("rev-list", "--topo-order", ref)) {
			tree := strings.TrimSpace(r.git("log", "-1", "--format=%T", c))
			ident := strings.TrimSpace(r.git("log", "-1", "--format=%an <%ae>|%cn <%ce>", c))
			parents := strings.Fields(r.git("log", "-1", "--format=%P", c))
			parentTrees := make([]string, len(parents))
			for i, p := range parents {
				parentTrees[i] = strings.TrimSpace(r.git("log", "-1", "--format=%T", p))
			}
			raw := r.git("cat-file", "commit", c)
			_, msg, ok := strings.Cut(raw, "\n\n")
			if !ok {
				t.Fatalf("commit %s has no header/body separator", c)
			}
			fmt.Fprintf(&b, "  commit tree=%s parents=%v ident=%s msg=%q\n", tree, parentTrees, ident, msg)
		}
	}
	b.WriteString("head: " + strings.TrimSpace(r.git("symbolic-ref", "HEAD")) + "\n")
	b.WriteString("config:\n" + r.git("config", "--local", "--list"))
	b.WriteString("index:\n" + r.git("ls-files", "-s"))
	b.WriteString("files:\n")
	err := filepath.WalkDir(r.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(r.dir, path)
		if err != nil {
			return err
		}
		if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			fmt.Fprintf(&b, "%s->%q\n", filepath.ToSlash(rel), target)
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

// TestFixprrouteFastImportMatchesLegacy verifies that fast-import scenario and
// doc-scenario builders produce the same commits, identities, messages, refs,
// HEAD, index, and work tree as the legacy git helpers.
func TestFixprrouteFastImportMatchesLegacy(t *testing.T) {
	t.Parallel()
	w := readPlanWords(t)

	t.Run("scenario_modify_plan", func(t *testing.T) {
		t.Parallel()
		s := scenario{cPlan: threeMarkers(w, "high", "", ""), hPlan: threeMarkers(w, "high", testURL, "")}
		fi, _, _ := s.build(t)
		leg := legacyScenarioBuild(t, s)
		if got, want := repoHistoryShape(t, fi), repoHistoryShape(t, leg); got != want {
			t.Errorf("scenario.build differs from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("scenario_delete_plan", func(t *testing.T) {
		t.Parallel()
		s := scenario{cPlan: threeMarkers(w, "high", "", "")}
		fi, _, _ := s.build(t)
		leg := legacyScenarioBuild(t, s)
		if got, want := repoHistoryShape(t, fi), repoHistoryShape(t, leg); got != want {
			t.Errorf("scenario.build (delete) differs from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	for _, change := range []string{"add", "modify", "type change"} {
		t.Run("doc_"+change, func(t *testing.T) {
			t.Parallel()
			const p = "docs/tasks/0100_sample/01_requirements.md"
			fi, _, _ := buildDocScenario(t, p, change)
			leg := legacyBuildDocScenario(t, p, change)
			if got, want := repoHistoryShape(t, fi), repoHistoryShape(t, leg); got != want {
				t.Errorf("buildDocScenario(%s) differs from legacy:\ngot:\n%s\nwant:\n%s", change, got, want)
			}
		})
	}
}
