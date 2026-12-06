//go:build test

package fixprguard

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func legacyNewReviewRound(t *testing.T, r *testRepo, n int) reviewRound {
	t.Helper()
	r.Write("docs/notes/base.md", "base\n")
	r.CommitAll("base")
	r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
	base := mustBaseline(t, r.Dir, r.Home)
	r.Write(testFile, "phase 4\n")
	r.CommitAll("phase 4")
	phase4 := r.Head()
	r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
	round := reviewRound{r: r, base: base, phase4: phase4}
	legacyAddReviewCommits(round, n)
	return round
}

func legacyAddReviewCommits(p reviewRound, n int) {
	for i := range n {
		p.r.Write("docs/notes/review.md", fmt.Sprintf("review %d after %s\n", i, p.r.Head()))
		p.r.CommitAll("review")
	}
}

func legacyMergeOnHead(p reviewRound) {
	p.r.Git("switch", "-q", "-c", "side")
	p.r.Write("docs/notes/side.md", "side\n")
	p.r.CommitAll("side")
	p.r.Git("switch", "-q", testBranch)
	p.r.Write("docs/notes/main.md", "main\n")
	p.r.CommitAll("main")
	p.r.Git("merge", "-q", "--no-ff", "-m", "merge", "side")
}

// reviewRepoHistoryShape renders trees (normalizing each commit's own parent
// OID when embedded in docs/notes/review.md), ordered DAG parent labels,
// author/committer identities, commit message bytes, local and remote refs,
// HEAD, index, and work-tree files so fast-import and legacy git helpers can
// be compared.
func reviewRepoHistoryShape(t *testing.T, r *testRepo) string {
	t.Helper()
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
				var treeBuf strings.Builder
				for line := range strings.SplitSeq(strings.TrimSuffix(r.gitIn(dir, "ls-tree", "-r", c), "\n"), "\n") {
					if line == "" {
						continue
					}
					meta, path, ok := strings.Cut(line, "\t")
					if !ok {
						t.Fatalf("unexpected ls-tree line %q", line)
					}
					fields := strings.Fields(meta)
					if path == "docs/notes/review.md" && len(parents) == 1 {
						content := r.gitIn(dir, "cat-file", "blob", fields[2])
						content = strings.ReplaceAll(content, parents[0], "<PARENT_OID>")
						fmt.Fprintf(&treeBuf, "    %s %s %s=%q\n", fields[0], fields[1], path, content)
						continue
					}
					fmt.Fprintf(&treeBuf, "    %s %s %s %s\n", fields[0], fields[1], fields[2], path)
				}
				fmt.Fprintf(&b, "  commit %s parents=%v ident=%s msg=%q\n%s", label, parentLabels, ident, msg, treeBuf.String())
			}
		}
		return b.String()
	}

	var b strings.Builder
	b.WriteString("local-refs:\n")
	b.WriteString(renderRefs(r.Dir, "REF"))
	b.WriteString("remote-refs:\n")
	b.WriteString(renderRefs(r.Remote, "REMOTE"))
	b.WriteString("head: " + strings.TrimSpace(r.Git("symbolic-ref", "HEAD")) + "\n")
	headParents := strings.Fields(r.Git("log", "-1", "--format=%P", "HEAD"))
	b.WriteString("index:\n")
	for line := range strings.SplitSeq(strings.TrimSuffix(r.Git("ls-files", "-s"), "\n"), "\n") {
		if line == "" {
			continue
		}
		meta, path, ok := strings.Cut(line, "\t")
		if !ok {
			t.Fatalf("unexpected ls-files line %q", line)
		}
		fields := strings.Fields(meta)
		if path == "docs/notes/review.md" && len(headParents) == 1 {
			content := r.Git("cat-file", "blob", fields[1])
			content = strings.ReplaceAll(content, headParents[0], "<PARENT_OID>")
			fmt.Fprintf(&b, "  %s %s %s=%q\n", fields[0], fields[2], path, content)
			continue
		}
		fmt.Fprintf(&b, "  %s %s\n", meta, path)
	}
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
		content := string(data)
		slashRel := filepath.ToSlash(rel)
		if slashRel == "docs/notes/review.md" && len(headParents) == 1 {
			content = strings.ReplaceAll(content, headParents[0], "<PARENT_OID>")
		}
		fmt.Fprintf(&b, "%s:%q\n", slashRel, content)
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
	return b.String()
}

// TestFixprguardFastImportMatchesLegacy verifies that fast-import review round,
// review commit, and merge helpers match the legacy git helpers in trees,
// ordered DAG parents, identities, messages, local and remote refs, HEAD,
// index, and work tree.
func TestFixprguardFastImportMatchesLegacy(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		build func(t *testing.T) (fi, leg *testRepo)
	}{
		{
			name: "newReviewRound_0",
			build: func(t *testing.T) (*testRepo, *testRepo) {
				t.Helper()
				return newReviewRound(t, newTestRepo(t), 0).r, legacyNewReviewRound(t, newTestRepo(t), 0).r
			},
		},
		{
			name: "newReviewRound_3_and_addReviewCommits",
			build: func(t *testing.T) (*testRepo, *testRepo) {
				t.Helper()
				fi := newReviewRound(t, newTestRepo(t), 3)
				fi.addReviewCommits(2)
				leg := legacyNewReviewRound(t, newTestRepo(t), 3)
				legacyAddReviewCommits(leg, 2)
				return fi.r, leg.r
			},
		},
		{
			name: "mergeOnHead_and_addReviewCommits",
			build: func(t *testing.T) (*testRepo, *testRepo) {
				t.Helper()
				fi := newReviewRound(t, newTestRepo(t), 0)
				fi.mergeOnHead()
				fi.addReviewCommits(1)
				leg := legacyNewReviewRound(t, newTestRepo(t), 0)
				legacyMergeOnHead(leg)
				legacyAddReviewCommits(leg, 1)
				return fi.r, leg.r
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fi, leg := tc.build(t)
			if got, want := reviewRepoHistoryShape(t, fi), reviewRepoHistoryShape(t, leg); got != want {
				t.Errorf("%s differs from legacy:\ngot:\n%s\nwant:\n%s", tc.name, got, want)
			}
		})
	}
}
