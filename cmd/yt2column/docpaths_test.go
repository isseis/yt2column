//go:build test

package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// readmeGuides are the developer guides split out of the README. TestReadmeLinks
// checks their links, anchors included, and their code-span paths, so
// instructionDocs leaves them out.
var readmeGuides = []string{generationGuide, cliGuide, developmentGuide}

// The developer guides' paths from the repository root.
const (
	generationGuide  = "docs/dev/guides/generation.md"
	cliGuide         = "docs/dev/guides/cli.md"
	developmentGuide = "docs/dev/guides/development.md"
)

// TestDocPathRefs: the extraction keeps the paths a document must resolve and
// drops the forms that are not references to a file.
func TestDocPathRefs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		doc  string
		want []doctestutil.DocRef
	}{
		{
			name: "relative link",
			doc:  "[a](docs/dev/security.md)",
			want: []doctestutil.DocRef{{Path: "docs/dev/security.md", Relative: true}},
		},
		{
			name: "link with an anchor",
			doc:  "[a](../project_overview.md#top)",
			want: []doctestutil.DocRef{{Path: "../project_overview.md", Relative: true}},
		},
		{
			name: "external URL, mailto, anchor and placeholder",
			doc:  "[a](https://example.com/x.md) [b](mailto:someone@example.com) [c](#section) [d](<url>)",
		},
		{
			name: "link written in a code span",
			doc:  "`[a](docs/dev/missing.md)` is an example",
		},
		{
			name: "fenced code block",
			doc:  "```text\n[a](docs/dev/missing.md)\n`docs/dev/missing.md`\n```",
		},
		{
			name: "repository path in a code span",
			doc:  "`docs/dev/security.md`",
			want: []doctestutil.DocRef{{Path: "docs/dev/security.md"}},
		},
		{
			name: "repository path with a line or a line range",
			doc:  "`docs/dev/conventions/requirements_process.md:12` `docs/dev/guides/cli.md:3-5`",
			want: []doctestutil.DocRef{
				{Path: "docs/dev/conventions/requirements_process.md"},
				{Path: "docs/dev/guides/cli.md"},
			},
		},
		{
			name: "directory path in a code span",
			doc:  "`docs/dev/`",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := doctestutil.DocPathRefs(tc.doc)
			slices.SortFunc(got, compareDocRef)
			want := slices.Clone(tc.want)
			slices.SortFunc(want, compareDocRef)
			if !slices.Equal(got, want) {
				t.Errorf("doctestutil.DocPathRefs = %v, want %v", got, tc.want)
			}
		})
	}
}

// compareDocRef orders refs by path, then by whether the path is relative.
func compareDocRef(a, b doctestutil.DocRef) int {
	if c := strings.Compare(a.Path, b.Path); c != 0 {
		return c
	}
	switch {
	case a.Relative == b.Relative:
		return 0
	case a.Relative:
		return -1
	default:
		return 1
	}
}
