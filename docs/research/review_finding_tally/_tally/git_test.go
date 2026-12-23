//go:build test

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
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

// TestGitExactPath replaces a file with a directory of the same name and back.
// git's literal pathspec of the file also matches the files below the
// directory, which are other files.
func TestGitExactPath(t *testing.T) {
	f := newFixture(t)
	file := f.commit(f.main, at(10, 0), "add file", map[string]string{"p": "one\ntwo\n"})
	// The old side is removed here, because commit cannot replace a file with a
	// directory. The child is binary, so its record would show in both members.
	remove := func() {
		if err := os.RemoveAll(filepath.Join(f.repo, "p")); err != nil {
			t.Fatal(err)
		}
	}
	remove()
	toDir := f.commit(file, at(11, 0), "file to directory", map[string]string{"p/child": "\x00\n"})
	remove()
	toFile := f.commit(toDir, at(12, 0), "directory to file", map[string]string{"p": "three\n"})
	childOnly := f.commit(toDir, at(13, 0), "change the child", map[string]string{"p/child": "\x00x\n"})
	err := withGit(f.repo, func(git gitClient) error {
		for _, tt := range []struct {
			commit string
			want   oldLines
		}{
			{toDir, oldLines{ranges: []lineRange{{start: 1, count: 2}}}},
			{toFile, oldLines{added: true}},
		} {
			got, err := git.changedOldLines(t.Context(), tt.commit, "p")
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("changedOldLines(%s): got %+v, want %+v", tt.commit, got, tt.want)
			}
		}
		for _, tt := range []struct {
			rev  string
			want []string
		}{
			// childOnly changed only a file below p.
			{childOnly, []string{toDir, file}},
			{toFile, []string{toFile, toDir, file}},
		} {
			got, err := git.lastChanges(t.Context(), tt.rev, "p")
			if err != nil {
				return err
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("lastChanges(%s): got %q, want %q", tt.rev, got, tt.want)
			}
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
}

// TestGitBigFileThreshold sets a threshold under which git reads every file as
// binary.
func TestGitBigFileThreshold(t *testing.T) {
	f := newFixture(t)
	testGit(t, f.repo, "config", "core.bigFileThreshold", "1")
	before := f.commit(f.main, at(10, 0), "add", map[string]string{"a.go": "one\n"})
	after := f.commit(before, at(11, 0), "change", map[string]string{"a.go": "two\n"})
	err := withGit(f.repo, func(git gitClient) error {
		got, err := git.changedOldLines(t.Context(), after, "a.go")
		if want := (oldLines{ranges: []lineRange{{start: 1, count: 1}}}); !reflect.DeepEqual(got, want) {
			t.Errorf("got %+v, want %+v", got, want)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}
