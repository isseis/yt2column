//go:build test

package devguard

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// TestInstructionDocsIncludeSkills: the Antigravity skill entries are
// instruction documents, so TestInstructionDocPaths checks their links.
func TestInstructionDocsIncludeSkills(t *testing.T) {
	t.Parallel()
	var skills int
	for _, rel := range instructionDocs(t) {
		if strings.HasPrefix(rel, ".agents/skills/") {
			skills++
		}
	}
	if want := len(skillCommands(t)); skills != want {
		t.Errorf("instructionDocs lists %d files under .agents/skills, want %d", skills, want)
	}
}

// TestInstructionDocPaths: every path an instruction document writes resolves.
// A relative link must name a file that exists beside the document, and a
// repository path under docs/dev/ written in a code span must name a file that
// exists from the repository root. Each document's link count is checked
// against the extraction, so a link form the helper drops does not go
// unchecked. A branch created before the paths moved would otherwise keep
// pointing the agent at a document that no longer exists.
func TestInstructionDocPaths(t *testing.T) {
	t.Parallel()
	for _, rel := range instructionDocs(t) {
		t.Run(rel, func(t *testing.T) {
			path := filepath.Join(repositoryRoot, rel)
			doc := doctestutil.ReadDoc(t, path)
			doctestutil.CheckLinkCount(t, rel, doc, len(doctestutil.MarkdownLinkTargets(doc)))
			for _, ref := range doctestutil.DocPathRefs(doc) {
				base := repositoryRoot
				verb := "names"
				if ref.Relative {
					base = filepath.Dir(path)
					verb = "links to"
				}
				if _, err := os.Stat(filepath.Join(base, filepath.FromSlash(ref.Path))); err != nil {
					t.Errorf("%s %s %q, which does not exist", rel, verb, ref.Path)
				}
			}
		})
	}
}

// instructionDocs returns the documents that tell an agent what to do, from
// the repository root: CLAUDE.md, AGENTS.md, the command definitions, the
// Antigravity skill entries under .agents/skills, and the
// documents under docs/dev/ other than readmeGuides. Past task documents are
// records of the work when it was done, so they are not targets.
func instructionDocs(t *testing.T) []string {
	t.Helper()
	docs := []string{"CLAUDE.md", "AGENTS.md"}
	for _, root := range []string{".claude/commands", ".agents/skills", "docs/dev"} {
		err := filepath.WalkDir(filepath.Join(repositoryRoot, root), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".md") {
				return nil
			}
			rel, relErr := filepath.Rel(repositoryRoot, path)
			if relErr != nil {
				return relErr
			}
			if rel = filepath.ToSlash(rel); !slices.Contains(readmeGuides, rel) {
				docs = append(docs, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	return docs
}
