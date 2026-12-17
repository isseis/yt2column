//go:build test

package mergepr

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// newGitDirUnderRoot returns a work root with a git directory in it, where
// Prepare puts the new work directory.
func newGitDirUnderRoot(t *testing.T) (workRoot, gitDir string) {
	t.Helper()
	workRoot = t.TempDir()
	gitDir = filepath.Join(workRoot, ".git")
	if err := os.Mkdir(gitDir, 0o700); err != nil {
		t.Fatalf("create git dir: %v", err)
	}
	return workRoot, gitDir
}

// requireGone fails when path still exists.
func requireGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s exists: %v", path, err)
	}
}

func TestReprepare(t *testing.T) {
	t.Parallel()
	previous, previousState, _, _ := mergeFiles(t)
	workRoot, gitDir := newGitDirUnderRoot(t)
	view := ghStep(testPRJSON, "pr", "view", "42", "--json", prViewFields)
	// The hook runs inside the gh call: the previous preparation must
	// already be gone, before the PR is read.
	previousGoneAtView := false
	view.hook = func([]string) {
		_, err := os.Lstat(previous)
		previousGoneAtView = errors.Is(err, fs.ErrNotExist)
	}
	tool, runner := newTool(t, append([]commandStep{view}, prepareTailSteps(workRoot, gitDir)...)...)
	got, err := tool.Reprepare(t.Context(), "42", previousState)
	if err != nil {
		t.Fatalf("Reprepare error = %v", err)
	}
	runner.done()
	if !previousGoneAtView {
		t.Error("the previous work directory still existed when the PR was read")
	}
	requireGone(t, previous)

	// The result has the form Prepare's has, with the same files.
	otherRoot, otherGit := newGitDirUnderRoot(t)
	other, otherRunner := newTool(t, append([]commandStep{ghStep(testPRJSON, "pr", "view", "42", "--json", prViewFields)}, prepareTailSteps(otherRoot, otherGit)...)...)
	want, err := other.Prepare(t.Context(), "42")
	if err != nil {
		t.Fatalf("Prepare error = %v", err)
	}
	otherRunner.done()
	if filepath.Dir(got.Dir) != gitDir || got.State.WorkDir != got.Dir {
		t.Errorf("Dir = %s, state.WorkDir = %s; want a directory under %s that the state records", got.Dir, got.State.WorkDir, gitDir)
	}
	got.State.WorkDir, want.State.WorkDir = "", ""
	if !reflect.DeepEqual(got.State, want.State) || got.ProtocolCheck != want.ProtocolCheck || got.Accepted != want.Accepted || !reflect.DeepEqual(got.Rejected, want.Rejected) {
		t.Errorf("Reprepare result = %+v, Prepare result = %+v", got, want)
	}
	for _, name := range []string{logFileName, statFileName, bodyFileName, markerFileName, correctionsFileName} {
		if a, b := readFile(t, filepath.Join(got.Dir, name)), readFile(t, filepath.Join(want.Dir, name)); a != b {
			t.Errorf("%s = %q, Prepare wrote %q", name, a, b)
		}
	}
	// The state file sits in the new directory under its own name and holds
	// the state the call returned, so a later call can find the directory.
	saved, err := loadState(filepath.Join(got.Dir, stateFileName))
	if err == nil && saved.WorkDir != got.Dir {
		t.Errorf("saved WorkDir = %s, want %s", saved.WorkDir, got.Dir)
	}
	saved.WorkDir = ""
	if err != nil || !reflect.DeepEqual(saved, got.State) {
		t.Errorf("saved state = %+v, %v; want the returned %+v", saved, err, got.State)
	}
	entries, err := os.ReadDir(got.Dir)
	if err != nil || len(entries) != 6 {
		t.Errorf("new work directory holds %d entries, %v; want the 6 files Prepare writes", len(entries), err)
	}
}

func TestReprepareKeepsPreviousOnStop(t *testing.T) {
	// Serial: the removal case replaces the package's removeAllDir.
	requireSerial(t)
	tests := []struct {
		name  string
		setup func(t *testing.T) (previous, statePath string)
		want  error
	}{
		{"no previous state file", func(t *testing.T) (string, string) {
			dir, _, _, _ := mergeFiles(t)
			return dir, filepath.Join(dir, "gone", stateFileName)
		}, fs.ErrNotExist},
	}
	for name, setup := range forgedWorkDirs(t) {
		tests = append(tests, struct {
			name  string
			setup func(t *testing.T) (previous, statePath string)
			want  error
		}{name, setup, errWorkDirMismatch})
	}
	failed := errors.New("injected removal failure")
	tests = append(tests, struct {
		name  string
		setup func(t *testing.T) (previous, statePath string)
		want  error
	}{"the removal fails", func(t *testing.T) (string, string) {
		dir, statePath, _, _ := mergeFiles(t)
		orig := removeAllDir
		removeAllDir = func(string) error { return failed }
		t.Cleanup(func() { removeAllDir = orig })
		return dir, statePath
	}, failed})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			previous, statePath := tt.setup(t)
			// No scripted command: gh and git must not run, so no PR is read
			// and no new work directory can be located or created.
			tool, runner := newTool(t)
			_, err := tool.Reprepare(t.Context(), "42", statePath)
			runner.done()
			if !errors.Is(err, errPreviousNotDiscarded) || !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want errPreviousNotDiscarded wrapping %v", err, tt.want)
			}
			if _, ok := errors.AsType[*PreviousDiscardedError](err); ok {
				t.Errorf("error %T reports a discarded preparation, want none", err)
			}
			if tt.name == "no previous state file" {
				// The words are the contract: the caller reads the reason's
				// start to tell this from a failed removal.
				if !strings.Contains(err.Error(), "nothing was prepared: previous state file not found") {
					t.Errorf("error = %q, want the reason to start with %q", err, "previous state file not found")
				}
			}
			if _, statErr := os.Stat(previous); statErr != nil {
				t.Errorf("the previous directory was removed: %v", statErr)
			}
		})
	}
}

func TestReprepareReportsDiscardedPrevious(t *testing.T) {
	// Serial: the write-failure cases replace writeFile and removeAllDir.
	requireSerial(t)
	t.Run("the PR is not open", func(t *testing.T) {
		previous, previousState, _, _ := mergeFiles(t)
		closed := `{"number":42,"state":"CLOSED","headRefName":"feature/foo","headRefOid":"` + testHeadOID + `","baseRefName":"main"}`
		tool, runner := newTool(t, ghStep(closed, "pr", "view", "42", "--json", prViewFields))
		_, err := tool.Reprepare(t.Context(), "42", previousState)
		runner.done()
		discarded, ok := errors.AsType[*PreviousDiscardedError](err)
		if !ok || discarded.Dir != previous || discarded.LeftDir != "" {
			t.Fatalf("error = %v, want a *PreviousDiscardedError for %s", err, previous)
		}
		// The wrapped error is the one Prepare returns, found by the same
		// sentinel and printed with the same text.
		prepareTool, prepareRunner := newTool(t, ghStep(closed, "pr", "view", "42", "--json", prViewFields))
		_, prepareErr := prepareTool.Prepare(t.Context(), "42")
		prepareRunner.done()
		if !errors.Is(err, errPRNotOpen) || err.Error() != prepareErr.Error() {
			t.Errorf("error = %q, want it to wrap errPRNotOpen with Prepare's text %q", err, prepareErr)
		}
		requireGone(t, previous)
	})

	for _, stop := range stopErrors {
		t.Run("the protocol check stops: "+stop.name, func(t *testing.T) {
			previous, previousState, _, _ := mergeFiles(t)
			tool, runner, _ := newCheckedTool(t, stop.err,
				ghStep(testPRJSON, "pr", "view", "42", "--json", prViewFields),
				gitStep("", "fetch", "origin"),
				fetchMainStep())
			_, err := tool.Reprepare(t.Context(), "42", previousState)
			runner.done()
			discarded, ok := errors.AsType[*PreviousDiscardedError](err)
			if !ok || discarded.Dir != previous {
				t.Fatalf("error = %v, want a *PreviousDiscardedError for %s", err, previous)
			}
			if !errors.Is(err, stop.err) {
				t.Errorf("error %v does not wrap %v", err, stop.err)
			}
			requireGone(t, previous)
		})
	}

	t.Run("CI fails", func(t *testing.T) {
		previous, previousState, _, _ := mergeFiles(t)
		tool, runner := newTool(t,
			ghStep(testPRJSON, "pr", "view", "42", "--json", prViewFields),
			gitStep("", "fetch", "origin"),
			fetchMainStep())
		tool.ci = newFakeCI(t, ciStops[0].replies...)
		_, err := tool.Reprepare(t.Context(), "42", previousState)
		runner.done()
		discarded, ok := errors.AsType[*PreviousDiscardedError](err)
		if !ok || discarded.Dir != previous || discarded.LeftDir != "" {
			t.Fatalf("error = %v, want a *PreviousDiscardedError for %s", err, previous)
		}
		if !errors.Is(err, errChecksFailed) {
			t.Errorf("error %v does not wrap errChecksFailed", err)
		}
		requireGone(t, previous)
	})

	writeFailure := func(t *testing.T, removeNew bool) (previous string, discarded *PreviousDiscardedError, gitDir string) {
		previous, previousState, _, _ := mergeFiles(t)
		workRoot, gitDir := newGitDirUnderRoot(t)
		errDisk := errors.New("disk full")
		origWrite, origRemove := writeFile, removeAllDir
		t.Cleanup(func() { writeFile, removeAllDir = origWrite, origRemove })
		writeFile = func(string, []byte, os.FileMode) error { return errDisk }
		if !removeNew {
			// The previous preparation is removed; the new one is not.
			removeAllDir = func(path string) error {
				if path == previous {
					return origRemove(path)
				}
				return errors.New("permission denied")
			}
		}
		tool, runner := newTool(t, append([]commandStep{
			ghStep(testPRJSON, "pr", "view", "42", "--json", prViewFields),
		}, prepareTailSteps(workRoot, gitDir)...)...)
		_, err := tool.Reprepare(t.Context(), "42", previousState)
		runner.done()
		if !errors.Is(err, errDisk) {
			t.Fatalf("error = %v, want it to wrap %v", err, errDisk)
		}
		var ok bool
		discarded, ok = errors.AsType[*PreviousDiscardedError](err)
		if !ok {
			t.Fatalf("error = %v, want a *PreviousDiscardedError", err)
		}
		return previous, discarded, gitDir
	}

	t.Run("a write fails and the new directory is removed", func(t *testing.T) {
		previous, discarded, gitDir := writeFailure(t, true)
		if discarded.Dir != previous || discarded.LeftDir != "" {
			t.Errorf("Dir = %q, LeftDir = %q; want %q and none", discarded.Dir, discarded.LeftDir, previous)
		}
		requireGone(t, previous)
		if entries, err := os.ReadDir(gitDir); err != nil || len(entries) != 0 {
			t.Errorf("git dir holds %d entries, %v; want none", len(entries), err)
		}
	})

	t.Run("a write fails and the new directory cannot be removed", func(t *testing.T) {
		previous, discarded, gitDir := writeFailure(t, false)
		entries, err := os.ReadDir(gitDir)
		if err != nil || len(entries) != 1 {
			t.Fatalf("git dir holds %d entries, %v; want the one new directory left", len(entries), err)
		}
		if left := filepath.Join(gitDir, entries[0].Name()); discarded.LeftDir != left || discarded.Dir != previous {
			t.Errorf("Dir = %q, LeftDir = %q; want %q and %q", discarded.Dir, discarded.LeftDir, previous, left)
		}
		if discarded.Error() != discarded.Err.Error() {
			t.Errorf("Error = %q, want the wrapped error's text %q", discarded.Error(), discarded.Err.Error())
		}
	})
}
