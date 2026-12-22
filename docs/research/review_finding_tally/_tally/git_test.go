//go:build test

package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

func TestGitReadOnly(t *testing.T) {
	// The runner would succeed, so only the list of commands can refuse.
	runner := newFakeGitHub(t)
	runner.override = func(queryID, map[string]string) (string, error, bool) { return "", nil, true }
	for _, args := range [][]string{
		{},
		{"fetch", "origin"},
		{"push", "origin"},
		{"update-ref", "refs/heads/x", "HEAD"},
		{"worktree"},
		{"worktree", "prune"},
		{"config", "user.name", "x"},
	} {
		if _, err := (gitClient{path: "git", runner: runner}).run(context.Background(), args...); !errors.Is(err, ErrGit) {
			t.Errorf("git %q: got %v, want ErrGit", args, err)
		}
	}
	if len(runner.calls) != 0 {
		t.Errorf("git was called: %q", runner.calls)
	}
}

func TestWithGit(t *testing.T) {
	repo := newTestRepo(t)
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	err := withGit(repo, func(git gitClient) error {
		if names := fileNames(t, temp); len(names) != 1 {
			t.Errorf("temporary directories %q, want the one HOME", names)
		}
		_, err := git.run(context.Background(), "worktree", "list")
		return err
	})
	if err != nil {
		t.Error(err)
	}
	if names := fileNames(t, temp); len(names) != 0 {
		t.Errorf("temporary directories are left: %q", names)
	}
}

// TestGitDiffRelative calls git in a subdirectory, the only place where
// diff.relative changes the paths. run calls it at the top level.
func TestGitDiffRelative(t *testing.T) {
	f := newFixture(t)
	testGit(t, f.repo, "config", "diff.relative", "true")
	id := f.commit(f.main, at(10, 0), "change", map[string]string{"top.go": "1\n", "sub/a.go": "1\n"})
	err := withGit(filepath.Join(f.repo, "sub"), func(git gitClient) error {
		paths, err := git.changedPaths(t.Context(), id)
		if want := []string{"sub/a.go", "top.go"}; !slices.Equal(paths, want) {
			t.Errorf("got %q, want %q", paths, want)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}
