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
// OID when embedded in docs/notes/review.md), parents, author/committer
// identities, commit message bytes, local and remote refs, HEAD, index, and
// work-tree files so fast-import and legacy git helpers can be compared.
func reviewRepoHistoryShape(t *testing.T, r *testRepo) string {
	t.Helper()
	var b strings.Builder
	commitShape := func(dir, c string) string {
		ident := strings.TrimSpace(r.gitIn(dir, "log", "-1", "--format=%an <%ae>|%cn <%ce>", c))
		parents := strings.Fields(r.gitIn(dir, "log", "-1", "--format=%P", c))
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
		return fmt.Sprintf("  commit parents=%d ident=%s msg=%q\n%s", len(parents), ident, msg, treeBuf.String())
	}

	b.WriteString("local-refs:\n")
	for ref := range strings.FieldsSeq(r.Git("for-each-ref", "--format=%(refname)")) {
		fmt.Fprintf(&b, "REF %s\n", ref)
		for c := range strings.FieldsSeq(r.Git("rev-list", "--topo-order", ref)) {
			b.WriteString(commitShape(r.Dir, c))
		}
	}
	b.WriteString("remote-refs:\n")
	for ref := range strings.FieldsSeq(r.gitIn(r.Remote, "for-each-ref", "--format=%(refname)")) {
		fmt.Fprintf(&b, "REMOTE %s\n", ref)
		for c := range strings.FieldsSeq(r.gitIn(r.Remote, "rev-list", "--topo-order", ref)) {
			b.WriteString(commitShape(r.Remote, c))
		}
	}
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
// parents, identities, messages, local and remote refs, HEAD, index, and work tree.
func TestFixprguardFastImportMatchesLegacy(t *testing.T) {
	t.Parallel()

	t.Run("newReviewRound_0", func(t *testing.T) {
		t.Parallel()
		fi := newReviewRound(t, newTestRepo(t), 0)
		leg := legacyNewReviewRound(t, newTestRepo(t), 0)
		if got, want := reviewRepoHistoryShape(t, fi.r), reviewRepoHistoryShape(t, leg.r); got != want {
			t.Errorf("newReviewRound(0) differs from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("newReviewRound_3_and_addReviewCommits", func(t *testing.T) {
		t.Parallel()
		fi := newReviewRound(t, newTestRepo(t), 3)
		fi.addReviewCommits(2)
		leg := legacyNewReviewRound(t, newTestRepo(t), 3)
		legacyAddReviewCommits(leg, 2)
		if got, want := reviewRepoHistoryShape(t, fi.r), reviewRepoHistoryShape(t, leg.r); got != want {
			t.Errorf("newReviewRound(3)+addReviewCommits(2) differs from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("mergeOnHead_and_addReviewCommits", func(t *testing.T) {
		t.Parallel()
		fi := newReviewRound(t, newTestRepo(t), 0)
		fi.mergeOnHead()
		fi.addReviewCommits(1)
		leg := legacyNewReviewRound(t, newTestRepo(t), 0)
		legacyMergeOnHead(leg)
		legacyAddReviewCommits(leg, 1)
		if got, want := reviewRepoHistoryShape(t, fi.r), reviewRepoHistoryShape(t, leg.r); got != want {
			t.Errorf("mergeOnHead+addReviewCommits differs from legacy:\ngot:\n%s\nwant:\n%s", got, want)
		}
	})
}
