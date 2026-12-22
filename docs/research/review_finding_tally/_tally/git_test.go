//go:build test

package main

import (
	"context"
	"errors"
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
