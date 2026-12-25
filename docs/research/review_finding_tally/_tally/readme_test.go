//go:build test

package main

import (
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// readmeTallyDir is how the commands of the research record name the program.
const readmeTallyDir = "./docs/research/review_finding_tally/_tally"

// placeholder is a value the reader of a command fills in.
var placeholder = regexp.MustCompile(`<[^<>|]+>`)

// TestReadmeCommands parses every tally command of the research record with the
// program's own flags. The commands stop for another reason, outside a
// repository, so a usage error is a command that the program does not accept.
func TestReadmeCommands(t *testing.T) {
	doc, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]struct{}{}
	for _, block := range doctestutil.FencedCommandBlocks(string(doc)) {
		if !block.Closed {
			t.Fatal("unclosed code block")
		}
		// A backslash continues a command onto the next line.
		text := strings.ReplaceAll(strings.Join(block.Lines, "\n"), "\\\n", " ")
		for line := range strings.SplitSeq(text, "\n") {
			// Quotes keep the boundary characters of a placeholder out of the
			// command split.
			line = placeholder.ReplaceAllStringFunc(line, func(name string) string {
				if name == "<owner/name>" {
					return testRepo
				}
				return "value"
			})
			for _, args := range doctestutil.CommandArgs(line, "go") {
				if len(args) < 3 || args[0] != "run" || args[1] != readmeTallyDir {
					continue
				}
				args = args[2:]
				found[args[0]] = struct{}{}
				if r := runTally(t, t.TempDir(), newFakeGitHub(t), args...); r.code == exitUsage {
					t.Errorf("%s: %s", strings.Join(args, " "), r.stderr)
				}
			}
		}
	}
	for _, command := range []string{"fetch", "refspecs", "run"} {
		if _, ok := found[command]; !ok {
			t.Errorf("the record has no %s command; found %v", command, slices.Sorted(maps.Keys(found)))
		}
	}
}
