//go:build test

package main

import (
	"context"
	"errors"
	"testing"
)

func TestGitReadOnly(t *testing.T) {
	repo := newTestRepo(t)
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	before := repoState(t, repo)
	err := withGit(repo, func(git gitClient) error {
		for _, args := range [][]string{
			{},
			{"fetch", "origin"},
			{"update-ref", "refs/heads/x", "HEAD"},
			{"worktree"},
			{"worktree", "prune"},
			{"config", "user.name", "x"},
		} {
			if _, err := git.run(context.Background(), args...); !errors.Is(err, ErrGit) {
				t.Errorf("git %q: got %v, want ErrGit", args, err)
			}
		}
		_, err := git.run(context.Background(), "worktree", "list")
		return err
	})
	if err != nil {
		t.Errorf("a listed subcommand failed: %v", err)
	}
	if names := fileNames(t, temp); len(names) != 0 {
		t.Errorf("temporary directories are left: %q", names)
	}
	if after := repoState(t, repo); after != before {
		t.Errorf("the repository changed from %q to %q", before, after)
	}
}
