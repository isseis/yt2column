//go:build test

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func legacyReviewRepo(t *testing.T, n int) *testRepo {
	t.Helper()
	repo := newTestRepo(t)
	_ = repo.Begin()
	commit := func(content string) {
		repo.Write(testFile, content)
		repo.Git("add", "-A")
		repo.Git("commit", "-q", "-m", content)
	}
	commit("phase 4\n")
	repo.Git("push", "-q", "origin", "HEAD:refs/heads/"+testBranch)
	for i := range n {
		commit(fmt.Sprintf("review %d\n", i))
	}
	return repo
}

func cmdReviewRepoShape(t *testing.T, r *testRepo) string {
	t.Helper()
	remote := filepath.Join(filepath.Dir(r.Dir), "remote.git")
	renderRefs := func(dir, prefix string) string {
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
		for ref := range strings.FieldsSeq(r.gitIn(dir, "for-each-ref", "--format=%(refname)")) {
			fmt.Fprintf(&b, "%s %s\n", prefix, ref)
			for c := range strings.FieldsSeq(r.gitIn(dir, "rev-list", "--topo-order", ref)) {
				label := labelOf(c)
				tree := strings.TrimSpace(r.gitIn(dir, "log", "-1", "--format=%T", c))
				ident := strings.TrimSpace(r.gitIn(dir, "log", "-1", "--format=%an <%ae>|%cn <%ce>", c))
				parents := strings.Fields(r.gitIn(dir, "log", "-1", "--format=%P", c))
				parentLabels := make([]string, len(parents))
				for i, p := range parents {
					parentLabels[i] = labelOf(p)
				}
				raw := r.gitIn(dir, "cat-file", "commit", c)
				_, msg, ok := strings.Cut(raw, "\n\n")
				if !ok {
					t.Fatalf("commit %s has no header/body separator", c)
				}
				fmt.Fprintf(&b, "  commit %s tree=%s parents=%v ident=%s msg=%q\n", label, tree, parentLabels, ident, msg)
			}
		}
		return b.String()
	}
	var b strings.Builder
	b.WriteString("local-refs:\n")
	b.WriteString(renderRefs(r.Dir, "REF"))
	b.WriteString("remote-refs:\n")
	b.WriteString(renderRefs(remote, "REMOTE"))
	b.WriteString("head: " + strings.TrimSpace(r.Git("symbolic-ref", "HEAD")) + "\n")
	b.WriteString("index:\n" + r.Git("ls-files", "-s"))
	b.WriteString("files:\n")
	err := filepath.WalkDir(r.Dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(r.Dir, path)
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

// TestCmdFixprguardFastImportMatchesLegacy verifies that fast-import reviewRepo
// matches the legacy git helper in trees, parents, identities, messages,
// local and remote refs, HEAD, index, and work tree.
func TestCmdFixprguardFastImportMatchesLegacy(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 2} {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			t.Parallel()
			fi, _, _ := reviewRepo(t, n)
			leg := legacyReviewRepo(t, n)
			if got, want := cmdReviewRepoShape(t, fi), cmdReviewRepoShape(t, leg); got != want {
				t.Errorf("reviewRepo(%d) differs from legacy:\ngot:\n%s\nwant:\n%s", n, got, want)
			}
		})
	}
}
