//go:build test

package testsplit

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/godepstest"
)

// TestClassifierDirsCoverDeps checks that ClassifierDirs holds every module
// package the two classifier commands build from, so a change to a package the
// classifier runs on cannot be classified by the classifier it changed
// (rule R1). The listing is the host build without the test tag: the
// non-test code that `go run ./cmd/testsplit` and `go run ./cmd/ciskip` compile.
func TestClassifierDirsCoverDeps(t *testing.T) {
	root, err := godepstest.Root()
	if err != nil {
		t.Fatal(err)
	}
	commands := []string{"./cmd/testsplit", "./cmd/ciskip"}
	for _, command := range commands {
		// Reading the dependencies' sources through godepstest keys go test's
		// result cache on them, so a new import of a package that no other
		// file of this test binary imports cannot pass from a cached result.
		deps, err := godepstest.List(root, command)
		if err != nil {
			t.Fatal(err)
		}
		if err := deps.Require(godepstest.MustPackagePath(t, "./internal/cmdrunner")); err != nil {
			t.Fatalf("the listing of %s lacks a dependency every classifier command has: %v", command, err)
		}
	}

	lister, err := NewLister(root, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	// Both host operating systems, so a dependency added in a file only one of
	// them builds is covered whichever machine runs the test.
	var dirs []string
	for _, goos := range []string{"linux", "darwin"} {
		host := buildConfig{platform: platform{GOOS: goos, GOARCH: runtime.GOARCH}}
		got, err := lister.listDirs(context.Background(), host, []string{"-deps"}, commands)
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, got...)
	}
	for _, want := range []string{"cmd/testsplit/", "cmd/ciskip/", "internal/testsplit/", "internal/ciskip/"} {
		if !slices.Contains(dirs, want) {
			t.Fatalf("the dependency listing %q lacks %q: it did not list the classifier commands", dirs, want)
		}
	}
	declared := ClassifierDirs()
	for _, dir := range dirs {
		if !slices.Contains(declared, dir) {
			t.Errorf("%q is built into a classifier command but is not in ClassifierDirs %q", dir, declared)
		}
	}
}

// TestCIWorkflowClassifierPaths checks that the fixed list of rule R1 paths in
// the "Classify changed files" step of ci.yml is the set the classifier
// declares: the build configuration files, the two classifier scripts, the
// workflow directory, and every directory of ClassifierDirs. The step checks
// that list itself, so the classifier cannot drop its own files from a change.
func TestCIWorkflowClassifierPaths(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	const caseLine = `case "$path" in`
	if n := strings.Count(string(data), caseLine); n != 1 {
		t.Fatalf("ci.yml has %d lines with %q, want 1", n, caseLine)
	}
	_, after, _ := strings.Cut(string(data), caseLine)
	var patterns []string
	for line := range strings.Lines(after) {
		line = strings.TrimSpace(line)
		line, closed := strings.CutSuffix(line, ")")
		line = strings.TrimSpace(strings.TrimSuffix(line, `\`))
		for pattern := range strings.SplitSeq(line, "|") {
			if pattern = strings.TrimSpace(pattern); pattern != "" {
				patterns = append(patterns, pattern)
			}
		}
		if closed {
			break
		}
	}

	want := slices.Concat(buildConfigFiles, classifierScripts, []string{workflowsDir + "*"})
	for _, dir := range ClassifierDirs() {
		want = append(want, dir+"*")
	}
	slices.Sort(want)
	slices.Sort(patterns)
	if !slices.Equal(patterns, want) {
		t.Errorf("ci.yml classifier paths = %q, want %q", patterns, want)
	}
}
