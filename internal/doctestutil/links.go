//go:build test

package doctestutil

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// markdownLinkRE matches an inline Markdown link and captures its text and
// target. These documents use no reference links, and a link text or target
// holds no nested bracket or closing parenthesis.
var markdownLinkRE = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]+)\)`)

// MarkdownLinkTargets returns the target of every inline Markdown link outside
// a fenced code block in text, in order. A link-like string inside an example
// is not a link.
func MarkdownLinkTargets(text string) []string {
	var targets []string
	for _, line := range ScanDocLines(slices.Collect(strings.Lines(text))) {
		if line.Block {
			continue
		}
		for _, match := range markdownLinkRE.FindAllStringSubmatch(line.Text, -1) {
			targets = append(targets, match[2])
		}
	}
	return targets
}

// linkOpenerCount returns how many Markdown link openers doc has outside
// fenced code blocks. A link form the extraction drops would leave the count
// above the number of targets it found.
func linkOpenerCount(doc string) int {
	openers := 0
	for _, line := range ScanDocLines(slices.Collect(strings.Lines(doc))) {
		if !line.Block {
			openers += strings.Count(line.Text, "](")
		}
	}
	return openers
}

// CheckLinkCount checks that the number of Markdown link openers outside code
// blocks in doc equals the number of targets the extraction found, so a link
// form it drops cannot go unchecked.
func CheckLinkCount(t testing.TB, name, doc string, targets int) {
	t.Helper()
	if openers := linkOpenerCount(doc); openers != targets {
		t.Errorf("%s has %d link openers outside code blocks but the extraction found %d targets; a link form it drops would go unchecked", name, openers, targets)
	}
}

// DocRef is one path a document must resolve: a relative Markdown link
// target, or a repository path written in a code span. Relative tells the
// caller which directory the path is written from.
type DocRef struct {
	Path     string
	Relative bool
}

// repoDocPathRE matches a repository path in a code span, with an optional
// line or line-range suffix.
var repoDocPathRE = regexp.MustCompile(`^docs/dev/[A-Za-z0-9_./-]+\.md(?::[0-9]+(?:-[0-9]+)?)?$`)

// lineSuffixRE matches a line or line-range suffix on a repository path.
var lineSuffixRE = regexp.MustCompile(`:[0-9]+(?:-[0-9]+)?$`)

// DocPathRefs returns the paths outside fenced code blocks that doc must
// resolve: the target of each relative Markdown link, without its anchor, and
// each path under docs/dev/ written in a code span. A link to an external URL,
// a mailto: link, an anchor in the same document, a <...> placeholder, and a
// link or path written inside a code span or a code block are examples, not
// references.
func DocPathRefs(doc string) []DocRef {
	var refs []DocRef
	for _, line := range ScanDocLines(slices.Collect(strings.Lines(doc))) {
		if line.Block {
			continue
		}
		spans := codeSpanRE.FindAllStringSubmatchIndex(line.Text, -1)
		for _, match := range markdownLinkRE.FindAllStringSubmatchIndex(line.Text, -1) {
			if inCodeSpan(spans, match[0]) {
				continue
			}
			target := line.Text[match[4]:match[5]]
			if !isRelativeLinkTarget(target) {
				continue
			}
			file, _, _ := strings.Cut(target, "#")
			refs = append(refs, DocRef{Path: file, Relative: true})
		}
		for _, span := range spans {
			content := strings.TrimSpace(line.Text[span[0]+1 : span[1]-1])
			if !repoDocPathRE.MatchString(content) {
				continue
			}
			refs = append(refs, DocRef{Path: lineSuffixRE.ReplaceAllString(content, "")})
		}
	}
	return refs
}

// isRelativeLinkTarget reports whether target is a link to a path relative to
// the linking document.
func isRelativeLinkTarget(target string) bool {
	switch {
	case strings.HasPrefix(target, "#"),
		strings.HasPrefix(target, "<"),
		strings.HasPrefix(target, "mailto:"),
		strings.Contains(target, "://"):
		return false
	}
	return true
}

// inCodeSpan reports whether offset lies inside one of spans, the index
// pairs FindAllStringSubmatchIndex returns for the code spans of a line.
func inCodeSpan(spans [][]int, offset int) bool {
	for _, span := range spans {
		if offset >= span[0] && offset < span[1] {
			return true
		}
	}
	return false
}
