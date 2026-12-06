//go:build test

package coveragecompare

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func legacyNewTestRepo(t *testing.T) *testRepo {
	t.Helper()
	r := &testRepo{t: t, dir: filepath.Join(resolvedTempDir(t), "repo")}
	r.gitIn(filepath.Dir(r.dir), "init", "-q", "--template=", "-b", "main", r.dir)
	r.git("config", "user.name", "Test")
	r.git("config", "user.email", "test@example.com")
	r.git("config", "commit.gpgSign", "false")
	r.git("config", "tag.gpgSign", "false")
	return r
}

func legacyGoRepo(t *testing.T) *testRepo {
	t.Helper()
	r := legacyNewTestRepo(t)
	r.write("go.mod", "module "+judgeModule+"\n\ngo 1.21\n")
	r.write(judgeGoFile, goBaseText)
	r.commitAll("base")
	r.write(judgeGoFile, goHeadText)
	r.commitAll("head")
	return r
}

func legacyExtRepo(t *testing.T) *testRepo {
	t.Helper()
	r := legacyNewTestRepo(t)
	r.write(".gitignore", "extension/node_modules/\n")
	r.write(nodeVersionFile, strings.TrimPrefix(fakeNodeVersion, "v")+"\n")
	r.write(packageJSONFile, `{"packageManager":"npm@`+fakeNpmVersion+`"}`+"\n")
	r.write(lockfileFile, "{}\n")
	r.write(judgeExtFile, extBaseText)
	r.commitAll("base")
	r.write(judgeExtFile, extHeadText)
	r.commitAll("head")
	r.write("extension/node_modules/"+installedLockName, "{}\n")
	r.write("extension/node_modules/typescript/package.json", "{}\n")
	return r
}

func legacyTwoDeletionsRepo(t *testing.T) *testRepo {
	t.Helper()
	r := legacyNewTestRepo(t)
	r.write("go.mod", "module "+judgeModule+"\n\ngo 1.21\n")
	r.write(judgeGoFile, joinLines(
		"package x", "",
		"func A() int {", "\treturn 1", "}", "",
		"func B() int {", "\treturn 2", "}", "",
		"func C() int { return 3 }", "",
		"func D() int {", "\treturn 4", "}",
	))
	r.commitAll("base")
	r.write(judgeGoFile, joinLines(
		"package x", "",
		"func A() int {", "\treturn 1", "}", "",
		"func C() int { return 3 }",
	))
	r.commitAll("delete B and D")
	return r
}

func legacyNewGoModCommits(r *testRepo, baseLine, headLine string) {
	r.t.Helper()
	r.write("go.mod", "module "+judgeModule+"\n\n"+baseLine)
	r.commitAll("BASE go.mod")
	r.write("go.mod", "module "+judgeModule+"\n\n"+headLine)
	r.write(judgeGoFile, goHeadText+"\n")
	r.commitAll("HEAD go.mod")
}

func legacyAbsentGoModCommits(r *testRepo) {
	r.t.Helper()
	r.git("rm", "-q", "go.mod")
	r.commitAll("no go.mod")
	r.write("go.mod", "module "+judgeModule+"\n\ngo 1.21\n")
	r.commitAll("go.mod again")
}

func coverageRepoHistoryShape(t *testing.T, r *testRepo) string {
	t.Helper()
	var b strings.Builder
	labels := make(map[string]string)
	labelOf := func(oid string) string {
		if l, ok := labels[oid]; ok {
			return l
		}
		l := fmt.Sprintf("c%d", len(labels))
		labels[oid] = l
		return l
	}
	b.WriteString("refs:\n")
	for ref := range strings.FieldsSeq(r.git("for-each-ref", "--format=%(refname)")) {
		fmt.Fprintf(&b, "REF %s\n", ref)
		for c := range strings.FieldsSeq(r.git("rev-list", "--topo-order", ref)) {
			label := labelOf(c)
			tree := strings.TrimSpace(r.git("log", "-1", "--format=%T", c))
			ident := strings.TrimSpace(r.git("log", "-1", "--format=%an <%ae>|%cn <%ce>", c))
			parents := strings.Fields(r.git("log", "-1", "--format=%P", c))
			parentLabels := make([]string, len(parents))
			for i, p := range parents {
				parentLabels[i] = labelOf(p)
			}
			raw := r.git("cat-file", "commit", c)
			_, msg, ok := strings.Cut(raw, "\n\n")
			if !ok {
				t.Fatalf("commit %s has no header/body separator", c)
			}
			fmt.Fprintf(&b, "  commit %s tree=%s parents=%v ident=%s msg=%q\n", label, tree, parentLabels, ident, msg)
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

// TestCoveragecompareFastImportMatchesLegacy verifies that fast-import and
// snapshot-backed repository builders match the legacy git helpers in trees,
// parents, identities, messages, refs, HEAD, config, index, and work tree.
func TestCoveragecompareFastImportMatchesLegacy(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		build func(t *testing.T) (fi, leg *testRepo)
	}{
		{
			name: "goRepo",
			build: func(t *testing.T) (*testRepo, *testRepo) {
				t.Helper()
				fi, _ := goRepo(t)
				return fi, legacyGoRepo(t)
			},
		},
		{
			name: "extRepo",
			build: func(t *testing.T) (*testRepo, *testRepo) {
				t.Helper()
				fi, _ := extRepo(t)
				return fi, legacyExtRepo(t)
			},
		},
		{
			name: "twoDeletionsRepo",
			build: func(t *testing.T) (*testRepo, *testRepo) {
				t.Helper()
				fi, _, _, _ := twoDeletionsRepo(t)
				return fi, legacyTwoDeletionsRepo(t)
			},
		},
		{
			name: "newGoModCommits",
			build: func(t *testing.T) (*testRepo, *testRepo) {
				t.Helper()
				fi, _ := goRepo(t)
				newGoModCommits(fi, "go 1.21\n", "go 1.99\n")
				leg := legacyGoRepo(t)
				legacyNewGoModCommits(leg, "go 1.21\n", "go 1.99\n")
				return fi, leg
			},
		},
		{
			name: "absentGoModCommits",
			build: func(t *testing.T) (*testRepo, *testRepo) {
				t.Helper()
				fi, _ := goRepo(t)
				absentGoModCommits(fi)
				leg := legacyGoRepo(t)
				legacyAbsentGoModCommits(leg)
				return fi, leg
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fi, leg := tc.build(t)
			if got, want := coverageRepoHistoryShape(t, fi), coverageRepoHistoryShape(t, leg); got != want {
				t.Errorf("%s differs from legacy:\ngot:\n%s\nwant:\n%s", tc.name, got, want)
			}
		})
	}
}
