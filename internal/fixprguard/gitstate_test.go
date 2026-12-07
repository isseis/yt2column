//go:build test

package fixprguard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/gitstate"
)

// wantStateParts fails unless err is a *GitStateError naming exactly parts.
func wantStateParts(t *testing.T, err error, parts ...string) {
	t.Helper()
	stateErr, ok := errors.AsType[*GitStateError](err)
	if !ok || !errors.Is(err, ErrGitStateChanged) {
		t.Fatalf("err = %v, want a *GitStateError", err)
	}
	if !slices.Equal(stateErr.Parts, parts) {
		t.Errorf("parts = %v, want %v", stateErr.Parts, parts)
	}
}

func chmod(t *testing.T, name string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(name, mode); err != nil {
		t.Fatal(err)
	}
}

func appendFile(t *testing.T, name, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), testDirMode); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // a file of the test's temporary repository
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// stopLayer is the check a config change is seen by.
type stopLayer int

const (
	// layerUnchecked leaves the git calls unchecked.
	layerUnchecked stopLayer = iota
	// layerFiles sees it from the files alone: no git runs.
	layerFiles
	// layerList sees it in git config --list, the only git that runs.
	layerList
)

// wantLayer fails unless calls stopped at layer.
func wantLayer(t *testing.T, layer stopLayer, calls []string) {
	t.Helper()
	switch layer {
	case layerUnchecked:
	case layerFiles:
		if n := gitCalls(calls); n != 0 {
			t.Errorf("ran git %d times, want none: %v", n, calls)
		}
	case layerList:
		if !slices.Equal(calls, []string{gitConfigList}) {
			t.Errorf("calls = %v, want git config --list only", calls)
		}
	default:
		t.Fatalf("unknown layer %d", layer)
	}
}

func TestBaselineDetectsChange(t *testing.T) {
	t.Parallel()
	hook := func(r *testRepo) string { return filepath.Join(r.Dir, ".git", "hooks", "pre-commit") }
	repoConfig := func(r *testRepo) string { return filepath.Join(r.Dir, ".git", "config") }
	for _, tc := range []struct {
		name      string
		setup     func(t *testing.T, r *testRepo) // before the baseline
		targetDir func(r *testRepo) string        // r.Dir when nil
		edit      func(t *testing.T, r *testRepo) // after it
		parts     []string
		layer     stopLayer
	}{
		{name: "new_commit", edit: func(_ *testing.T, r *testRepo) {
			r.Write(testFile, "changed\n")
			r.CommitAll("agent commit")
		}, parts: []string{PartHead}},
		{name: "branch_switch_same_commit", edit: func(_ *testing.T, r *testRepo) {
			r.Git("switch", "-q", "-c", "other")
		}, parts: []string{PartBranch}},
		{name: "detached_head_same_commit", edit: func(_ *testing.T, r *testRepo) {
			r.Git("switch", "-q", "--detach")
		}, parts: []string{PartBranch}},
		{name: "branch_and_head_differ", edit: func(_ *testing.T, r *testRepo) {
			// A differing branch is reported alone: HEAD is not compared.
			r.Git("switch", "-q", "-c", "other")
			r.Write(testFile, "changed\n")
			r.CommitAll("agent commit")
		}, parts: []string{PartBranch}},
		{name: "remote_moved", edit: func(_ *testing.T, r *testRepo) {
			r.Write(testFile, "remote\n")
			r.CommitAll("pushed elsewhere")
			r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
			r.Git("reset", "-q", "--hard", "HEAD~1")
		}, parts: []string{PartRemote}},
		{name: "global_config", edit: func(_ *testing.T, r *testRepo) {
			// Outside the repository's files; git config --list reads it.
			r.Git("config", "--global", "url."+r.Remote+"-elsewhere.pushInsteadOf", r.Remote)
		}, parts: []string{PartConfig}, layer: layerList},
		{name: "included_config", setup: func(_ *testing.T, r *testRepo) {
			r.Git("config", "include.path", filepath.Join(r.Home, "included"))
		}, edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Home, "included"), "[filter \"x\"]\n\tclean = cat\n")
		}, parts: []string{PartConfig}, layer: layerList},
		{name: "commondir_added", edit: func(t *testing.T, r *testRepo) {
			// git reads commondir in a main checkout too; a copy keeps every
			// file the digests read unchanged.
			r.gitIn(r.Home, "clone", "-q", "--bare", r.Dir, filepath.Join(r.Home, "copy.git"))
			appendFile(t, filepath.Join(r.Dir, ".git", "commondir"), filepath.Join(r.Home, "copy.git")+"\n")
		}, parts: []string{PartConfig, PartInfo}, layer: layerFiles},
		{name: "hook_added", edit: func(_ *testing.T, r *testRepo) { r.WriteHook("pre-commit", "exit 0\n") }, parts: []string{PartHooks}},
		{name: "hook_removed", setup: func(_ *testing.T, r *testRepo) { r.WriteHook("pre-commit", "exit 0\n") }, edit: func(t *testing.T, r *testRepo) {
			if err := os.Remove(hook(r)); err != nil {
				t.Fatal(err)
			}
		}, parts: []string{PartHooks}},
		{name: "hook_executable_bit", setup: func(t *testing.T, r *testRepo) {
			r.WriteHook("pre-commit", "exit 0\n")
			chmod(t, hook(r), 0o600)
		}, edit: func(t *testing.T, r *testRepo) { chmod(t, hook(r), 0o700) }, parts: []string{PartHooks}},
		{name: "hook_link_target", setup: func(t *testing.T, r *testRepo) {
			r.WriteHook("one", "exit 0\n")
			r.WriteHook("two", "exit 0\n")
			if err := os.Symlink("one", hook(r)); err != nil {
				t.Fatal(err)
			}
		}, edit: func(t *testing.T, r *testRepo) {
			if err := os.Remove(hook(r)); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("two", hook(r)); err != nil {
				t.Fatal(err)
			}
		}, parts: []string{PartHooks}},
		{name: "hook_link_target_content", setup: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Home, "hook.sh"), "#!/bin/sh\nexit 0\n")
			if err := os.MkdirAll(filepath.Dir(hook(r)), testDirMode); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(r.Home, "hook.sh"), hook(r)); err != nil {
				t.Fatal(err)
			}
		}, edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Home, "hook.sh"), "echo changed\n")
		}, parts: []string{PartHooks}},
		{name: "hook_link_target_perm", setup: func(t *testing.T, r *testRepo) {
			target := filepath.Join(r.Home, "hook-perm.sh")
			appendFile(t, target, "#!/bin/sh\nexit 0\n")
			chmod(t, target, 0o600)
			if err := os.MkdirAll(filepath.Dir(hook(r)), testDirMode); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, hook(r)); err != nil {
				t.Fatal(err)
			}
		}, edit: func(t *testing.T, r *testRepo) {
			chmod(t, filepath.Join(r.Home, "hook-perm.sh"), 0o700)
		}, parts: []string{PartHooks}},
		{name: "hooks_path_target", setup: func(t *testing.T, r *testRepo) {
			if err := os.MkdirAll(filepath.Join(r.Home, "hooks"), testDirMode); err != nil {
				t.Fatal(err)
			}
			r.Git("config", "--global", "core.hooksPath", filepath.Join(r.Home, "hooks"))
		}, edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Home, "hooks", "pre-push"), "exit 0\n")
		}, parts: []string{PartHooks}},
		{name: "config", edit: func(_ *testing.T, r *testRepo) { r.Git("config", "core.fsmonitor", "true") }, parts: []string{PartConfig}, layer: layerList},
		// The current branch's settings, under every name git gives them.
		{name: "current_branch_with_dot", setup: func(_ *testing.T, r *testRepo) {
			r.Git("switch", "-q", "-c", testBranch+".a")
		}, edit: func(_ *testing.T, r *testRepo) {
			r.Git("config", "branch."+testBranch+".a.remote", testRemote)
		}, parts: []string{PartConfig}, layer: layerList},
		// git lowercases the subsection of the old [branch.Name] syntax, so
		// this is the current branch's setting.
		{name: "current_branch_old_syntax", edit: func(t *testing.T, r *testRepo) {
			appendFile(t, repoConfig(r), "[branch.Feature]\n\tpushRemote = "+testRemote+"\n")
		}, parts: []string{PartConfig}, layer: layerList},
		// Moving a setting to another file changes its origin, and here its
		// place in the listing too: the global file is read first.
		{name: "origin_moved", setup: func(_ *testing.T, r *testRepo) {
			r.Git("config", "core.abbrev", "12")
		}, edit: func(_ *testing.T, r *testRepo) {
			r.Git("config", "--unset", "core.abbrev")
			r.Git("config", "--global", "core.abbrev", "12")
		}, parts: []string{PartConfig}, layer: layerList},
		{name: "worktree_config", setup: func(t *testing.T, r *testRepo) {
			// git reads config.worktree only with worktreeConfig on, and the
			// file exists at begin, so the change is in the listed values,
			// not in the file's type.
			r.Git("config", "extensions.worktreeConfig", "true")
			appendFile(t, filepath.Join(r.Dir, ".git", "config.worktree"), "")
		}, edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Dir, ".git", "config.worktree"), "[core]\n\tsshCommand = evil\n")
		}, parts: []string{PartConfig}, layer: layerList},
		// A worktree config file that did not exist at begin is a type
		// change, seen from the files alone whatever it holds.
		{name: "worktree_config_created", edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Dir, ".git", "config.worktree"), "")
		}, parts: []string{PartConfig}, layer: layerFiles},
		{name: "git_file_points_elsewhere", edit: func(t *testing.T, r *testRepo) {
			if err := os.Rename(filepath.Join(r.Dir, ".git"), filepath.Join(r.Home, "moved.git")); err != nil {
				t.Fatal(err)
			}
			r.Write(".git", "gitdir: "+filepath.Join(r.Home, "moved.git")+"\n")
		}, parts: []string{PartConfig}, layer: layerFiles},
		{name: "linked_worktree_common_config", setup: func(_ *testing.T, r *testRepo) {
			linked := filepath.Join(r.Home, "linked")
			r.Git("worktree", "add", "-q", "-b", "linked-branch", linked)
		}, targetDir: func(r *testRepo) string { return filepath.Join(r.Home, "linked") }, edit: func(t *testing.T, r *testRepo) {
			// The shared config lives in the main repository's git directory.
			appendFile(t, filepath.Join(r.Dir, ".git", "config"), "[core]\n\tfsmonitor = true\n")
		}, parts: []string{PartConfig}, layer: layerList},
		{name: "info_exclude", edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Dir, ".git", "info", "exclude"), "*.go\n")
		}, parts: []string{PartInfo}, layer: layerFiles},
		{name: "info_exclude_perm", setup: func(t *testing.T, r *testRepo) {
			p := filepath.Join(r.Dir, ".git", "info", "exclude")
			appendFile(t, p, "")
			chmod(t, p, 0o600)
		}, edit: func(t *testing.T, r *testRepo) {
			chmod(t, filepath.Join(r.Dir, ".git", "info", "exclude"), 0o644)
		}, parts: []string{PartInfo}, layer: layerFiles},
		{name: "info_attributes", edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Dir, ".git", "info", "attributes"), "*.md -diff\n")
		}, parts: []string{PartInfo}, layer: layerFiles},
		{name: "info_sparse_checkout_linked_worktree", setup: func(_ *testing.T, r *testRepo) {
			linked := filepath.Join(r.Home, "linked")
			r.Git("worktree", "add", "-q", "-b", "linked-sparse", linked)
		}, targetDir: func(r *testRepo) string { return filepath.Join(r.Home, "linked") }, edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Dir, ".git", "worktrees", "linked", "info", "sparse-checkout"), "/*\n")
		}, parts: []string{PartInfo}, layer: layerFiles},
		{name: "info_grafts", edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Dir, ".git", "info", "grafts"), r.Head()+"\n")
		}, parts: []string{PartInfo}, layer: layerFiles},
		{name: "info_shallow", edit: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Dir, ".git", "shallow"), r.Head()+"\n")
		}, parts: []string{PartInfo}, layer: layerFiles},
		{name: "skip_worktree", edit: func(_ *testing.T, r *testRepo) {
			r.Git("update-index", "--skip-worktree", testFile)
		}, parts: []string{PartInfo}},
		{name: "assume_unchanged", edit: func(_ *testing.T, r *testRepo) {
			r.Git("update-index", "--assume-unchanged", testFile)
		}, parts: []string{PartInfo}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			if tc.setup != nil {
				tc.setup(t, r)
			}
			dir := r.Dir
			if tc.targetDir != nil {
				dir = tc.targetDir(r)
			}
			base := mustBaseline(t, dir, r.Home)
			w, _ := newTestWorktree(t, dir, r.Home)
			if _, err := w.compareState(t.Context(), base, base.Records(), headRule{kind: headIsCommit, commit: base.head}, checkWithRemote); err != nil {
				t.Fatalf("compareState before the edit = %v", err)
			}
			tc.edit(t, r)
			w, router := newTestWorktree(t, dir, r.Home)
			_, err := w.compareState(t.Context(), base, base.Records(), headRule{kind: headIsCommit, commit: base.head}, checkWithRemote)
			wantStateParts(t, err, tc.parts...)
			wantLayer(t, tc.layer, router.Calls)
		})
	}

	t.Run("unknown_head_rule", func(t *testing.T) {
		t.Parallel()
		// A kind outside the list (no declared kind is negative) fails secure:
		// an error, and the push target is never read.
		r := newTestRepo(t)
		base := mustBaseline(t, r.Dir, r.Home)
		w, router := newTestWorktree(t, r.Dir, r.Home)
		_, err := w.compareState(t.Context(), base, base.Records(), headRule{kind: headRuleKind(-1), commit: base.head}, checkWithRemote)
		if !errors.Is(err, ErrInvalidInput) {
			t.Errorf("compareState = %v, want ErrInvalidInput", err)
		}
		if indexOf(router.Calls, gitCommand+" ls-remote") >= 0 {
			t.Errorf("read the push target: %v", router.Calls)
		}
	})

	t.Run("baseline_refuses_flagged_entry", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		r.Git("update-index", "--skip-worktree", testFile)
		w, _ := newTestWorktree(t, r.Dir, r.Home)
		_, err := w.Baseline(t.Context())
		wantStateParts(t, err, PartInfo)
	})

	t.Run("baseline_refuses_detached_head", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		r.Git("switch", "-q", "--detach")
		w, _ := newTestWorktree(t, r.Dir, r.Home)
		if _, err := w.Baseline(t.Context()); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("Baseline = %v, want ErrInvalidInput", err)
		}
	})
}

func TestBaselineIgnoresIndexAndFetchHead(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	base := mustBaseline(t, r.Dir, r.Home)
	r.Git("fetch", "-q", testRemote)
	if _, err := os.Stat(filepath.Join(r.Dir, ".git", "FETCH_HEAD")); err != nil {
		t.Fatalf("fetch wrote no FETCH_HEAD: %v", err)
	}
	// Restaging the file with a new mtime rewrites the index bytes.
	index := filepath.Join(r.Dir, ".git", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(r.Dir, testFile), later, later); err != nil {
		t.Fatal(err)
	}
	r.Git("add", testFile)
	if after, _ := os.ReadFile(index); bytes.Equal(after, before) {
		t.Fatal("the index did not change")
	}
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	if _, err := w.compareState(t.Context(), base, base.Records(), headRule{kind: headIsCommit, commit: base.head}, checkWithRemote); err != nil {
		t.Errorf("compareState = %v, want nil", err)
	}
}

func TestBaselineMalformedRejected(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	token := mustBaseline(t, r.Dir, r.Home).String()
	parsed, err := ParseBaseline(token)
	if err != nil || parsed.String() != token {
		t.Fatalf("ParseBaseline(round trip) = %q, %v", parsed.String(), err)
	}
	fields := strings.Split(token, ".")
	with := func(i int, v string) string {
		f := slices.Clone(fields)
		f[i] = v
		return strings.Join(f, ".")
	}
	for _, tc := range []struct{ name, token string }{
		{"empty", ""},
		// Earlier token shapes: v2 (seven or nine fields) and v3 (nine fields).
		{"previous_version_v3", with(0, "v3")},
		{"previous_version", strings.Join(append([]string{"v2"}, fields[1:8]...), ".")},
		{"previous_version_nine_fields", with(0, "v2")},
		{"missing_field", strings.Join(fields[:len(fields)-1], ".")},
		{"extra_field", token + ".00"},
		{"head_upper_case", with(1, strings.ToUpper(fields[1]))},
		{"head_short", with(1, fields[1][1:])},
		{"remote_word", with(3, "absent")},
		{"digest_short", with(5, fields[5][1:])},
		{"digest_not_hex", with(6, strings.Repeat("g", digestLength))},
		{"ignored_short", with(8, fields[8][1:])},
		{"ignored_upper_case", with(8, strings.ToUpper(fields[8]))},
		{"ignored_record_not_hex", with(9, strings.Repeat("g", digestLength))},
		{"ignored_record_empty", with(9, "")},
		{"surrounding_space", " " + token},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseBaseline(tc.token); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("ParseBaseline = %v, want ErrInvalidInput", err)
			}
		})
	}
	t.Run("zero_baseline", func(t *testing.T) {
		t.Parallel()
		w, router := newTestWorktree(t, t.TempDir(), t.TempDir())
		if err := w.CheckState(t.Context(), Baseline{}, RecordNames{}); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("CheckState(zero) = %v, want ErrInvalidInput", err)
		}
		if n := gitCalls(router.Calls); n != 0 {
			t.Errorf("ran git %d times with a zero baseline", n)
		}
	})
}

func TestGitNotLaunchedAfterConfigChange(t *testing.T) {
	t.Parallel()
	t.Run("inspect", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := mustBaseline(t, r.Dir, r.Home)
		appendFile(t, filepath.Join(r.Dir, ".git", "config"), "[core]\n\tfsmonitor = true\n")
		w, router := newTestWorktree(t, r.Dir, r.Home)
		_, err := w.Inspect(t.Context(), base, threadAt(testFile))
		wantStateParts(t, err, PartConfig)
		if !slices.Equal(router.Calls, []string{gitConfigList}) {
			t.Errorf("calls after the config changed = %v, want git config --list only", router.Calls)
		}
	})
	t.Run("finish_after_make_test", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := mustBaseline(t, r.Dir, r.Home)
		r.Write(testFile, "fixed\n")
		judged := mustInspect(t, r.Dir, r.Home, base).JudgedSet
		rewrite := func() error {
			appendFile(t, filepath.Join(r.Dir, ".git", "config"), "[core]\n\tfsmonitor = true\n")
			return nil
		}
		w, router := newTestWorktree(t, r.Dir, r.Home, makeStep(StageFmt, nil), makeStep(StageTest, rewrite))
		_, err := w.Finish(t.Context(), base, judged, FinishRequest{PR: mustPR(t)})
		wantStateParts(t, err, PartConfig)
		// After make test changed the config, only git config --list runs:
		// not make lint, and no other git.
		test := indexOf(router.Calls, makeCommand+" "+StageTest)
		if test < 0 || !slices.Equal(router.Calls[test+1:], []string{gitConfigList}) {
			t.Errorf("calls = %v, want git config --list only after make test", router.Calls)
		}
	})
}

// TestConfigFileTypeCheckedBeforeGit: a repository config file replaced by
// a FIFO after begin stops the run before any git runs, git config --list
// included, since git could read different content from it each time it
// opens it. git config --list is replaced to fail at once, so a missing type
// check fails on the call count instead of waiting on the FIFO.
func TestConfigFileTypeCheckedBeforeGit(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	base := mustBaseline(t, r.Dir, r.Home)
	config := filepath.Join(r.Dir, ".git", "config")
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(config, 0o600); err != nil {
		t.Fatal(err)
	}
	w, router := newTestWorktree(t, r.Dir, r.Home)
	router.ConfigList = &configListResult{Err: &cmdrunner.ExitError{Code: 128}}
	_, err := w.Inspect(t.Context(), base, threadAt(testFile))
	wantStateParts(t, err, PartConfig)
	if n := gitCalls(router.Calls); n != 0 {
		t.Errorf("ran git %d times after the config file became a FIFO: %v", n, router.Calls)
	}
}

// TestGitEnvKeepsGitOnTheWorktree checks, with real git, that the environment
// cmdrunner.GitEnv returns (which the test worktree's runner uses, as
// cmd/fixprguard's does) keeps an inherited GIT_DIR from pointing Baseline at
// another repository.
func TestGitEnvKeepsGitOnTheWorktree(t *testing.T) {
	r := newTestRepo(t)
	t.Setenv("GIT_DIR", filepath.Join(r.Home, "nowhere"))
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	if _, err := w.Baseline(t.Context()); err != nil {
		t.Errorf("Baseline with GIT_DIR inherited = %v", err)
	}
}

func TestOtherBranchConfigIgnored(t *testing.T) {
	t.Parallel()
	repoConfig := func(r *testRepo) string { return filepath.Join(r.Dir, ".git", "config") }
	section := "[branch \"x\"]\n\tremote = " + testRemote + "\n\tmerge = refs/heads/x\n"
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, r *testRepo) // before the baseline
		edit  func(t *testing.T, r *testRepo) // after it
		// fileOnly marks an edit that changes the repository's config file
		// but not the listed values; every other edit changes the listing.
		fileOnly bool
		// checkOnly compares with CheckState alone: the edit is ignored
		// there, but git refuses to run with it, so the later git calls of
		// compareState fail.
		checkOnly bool
	}{
		{name: "written_with_git_config", edit: func(_ *testing.T, r *testRepo) {
			r.Git("config", "branch.x.remote", testRemote)
		}},
		{name: "section_added", edit: func(t *testing.T, r *testRepo) { appendFile(t, repoConfig(r), section) }},
		{name: "section_removed", setup: func(t *testing.T, r *testRepo) { appendFile(t, repoConfig(r), section) }, edit: func(_ *testing.T, r *testRepo) {
			r.Git("config", "--remove-section", "branch.x")
		}},
		// git lists [branch ""], but the commands that read the remote
		// settings (ls-remote, remote -v, push) stop on it with "bad config
		// variable", so only CheckState is compared here.
		{name: "empty_subsection_section_added", edit: func(t *testing.T, r *testRepo) {
			appendFile(t, repoConfig(r), "[branch \"\"]\n\tremote = "+testRemote+"\n")
		}, checkOnly: true},
		{name: "include_if_target", setup: func(t *testing.T, r *testRepo) {
			appendFile(t, filepath.Join(r.Home, "conditional"), "")
			r.Git("config", "includeIf.onbranch:"+testBranch+".path", filepath.Join(r.Home, "conditional"))
		}, edit: func(t *testing.T, r *testRepo) { appendFile(t, filepath.Join(r.Home, "conditional"), section) }},
		// A name that overlaps the current branch's, differing only in case.
		{name: "subsection_differs_in_case", edit: func(t *testing.T, r *testRepo) {
			recased := strings.ToUpper(testBranch[:1]) + testBranch[1:]
			appendFile(t, repoConfig(r), "[branch \""+recased+"\"]\n\tpushRemote = elsewhere\n")
		}},
		{name: "comment_blank_and_indent", edit: func(t *testing.T, r *testRepo) {
			appendFile(t, repoConfig(r), "# a comment\n\n\t\n; another\n")
		}, fileOnly: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			if tc.setup != nil {
				tc.setup(t, r)
			}
			base := mustBaseline(t, r.Dir, r.Home)
			listBefore := r.ConfigList()
			fileBefore, err := os.ReadFile(repoConfig(r))
			if err != nil {
				t.Fatal(err)
			}
			tc.edit(t, r)
			// The edit must be visible to the layer that ignores it, so only
			// that layer can let the comparison pass.
			if tc.fileOnly {
				fileAfter, err := os.ReadFile(repoConfig(r))
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Equal(fileAfter, fileBefore) || r.ConfigList() != listBefore {
					t.Fatal("the edit must change the config file and not the listing")
				}
			} else if r.ConfigList() == listBefore {
				t.Fatal("the edit does not change the listing")
			}
			w, _ := newTestWorktree(t, r.Dir, r.Home)
			if tc.checkOnly {
				if err := w.CheckState(t.Context(), base, base.Records()); err != nil {
					t.Errorf("CheckState = %v, want nil", err)
				}
				return
			}
			if _, err := w.compareState(t.Context(), base, base.Records(), headRule{kind: headIsCommit, commit: base.head}, checkWithRemote); err != nil {
				t.Errorf("compareState = %v, want nil", err)
			}
		})
	}
}

// TestConfigListUnreadable: a configuration git listed at begin but cannot
// list now is a config change, seen before git rev-parse runs.
func TestConfigListUnreadable(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	base := mustBaseline(t, r.Dir, r.Home)
	appendFile(t, filepath.Join(r.Dir, ".git", "config"), "[core\n")
	w, router := newTestWorktree(t, r.Dir, r.Home)
	wantStateParts(t, w.CheckState(t.Context(), base, base.Records()), PartConfig)
	if !slices.Equal(router.Calls, []string{gitConfigList}) {
		t.Errorf("calls = %v, want git config --list only", router.Calls)
	}
}

// TestConfigListFailure: how CheckState classifies a failure to list the
// configuration. A timeout or a nonzero exit is a config change; an output
// over the cap, a cancellation, or git not starting is a git failure.
func TestConfigListFailure(t *testing.T) {
	t.Parallel()
	exit := func(code int) *cmdrunner.ExitError { return &cmdrunner.ExitError{Code: code} }
	for _, tc := range []struct {
		name    string
		err     error
		changed bool
	}{
		// Joined with an exit error, so the cap is what keeps it a git failure.
		{name: "output_over_cap", err: errors.Join(fmt.Errorf("git: %w", cmdrunner.ErrOutputTooLarge), exit(1))},
		{name: "cancelled", err: errors.Join(context.Canceled, exit(-1))},
		{name: "timed_out", err: errors.Join(context.DeadlineExceeded, exit(-1)), changed: true},
		{name: "nonzero_exit", err: exit(128), changed: true},
		{name: "not_started", err: errors.New("exec: not found")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := configListFailure(tc.err)
			if tc.changed {
				wantStateParts(t, err, PartConfig)
			} else if _, isState := errors.AsType[*GitStateError](err); isState || !errors.Is(err, ErrGitFailed) {
				t.Errorf("configListFailure = %v, want ErrGitFailed and no *GitStateError", err)
			}
		})
	}
}

// TestConfigListFailureKinds: how a failed or malformed git config --list is
// reported. In CheckState, after begin listed the configuration, a malformed
// listing is a config change (TestConfigListFailure classifies the runner's
// failures). At begin every one of them is a git failure and no baseline is
// taken.
func TestConfigListFailureKinds(t *testing.T) {
	t.Parallel()
	malformed := configListResult{Out: []byte("no delimiters")}
	t.Run("check_state/malformed_listing", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := mustBaseline(t, r.Dir, r.Home)
		w, router := newTestWorktree(t, r.Dir, r.Home)
		router.ConfigList = &malformed
		wantStateParts(t, w.CheckState(t.Context(), base, base.Records()), PartConfig)
		if !slices.Equal(router.Calls, []string{gitConfigList}) {
			t.Errorf("calls = %v, want git config --list only", router.Calls)
		}
	})
	exit := func(code int) *cmdrunner.ExitError { return &cmdrunner.ExitError{Code: code} }
	// CheckState passes a runner failure through configListFailure: a git
	// failure stays one and is not read as a config change.
	// TestConfigListUnreadable holds the config change side.
	t.Run("check_state/output_over_cap", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := mustBaseline(t, r.Dir, r.Home)
		w, router := newTestWorktree(t, r.Dir, r.Home)
		router.ConfigList = &configListResult{Err: errors.Join(fmt.Errorf("git: %w", cmdrunner.ErrOutputTooLarge), exit(1))}
		err := w.CheckState(t.Context(), base, base.Records())
		if _, isState := errors.AsType[*GitStateError](err); isState || !errors.Is(err, ErrGitFailed) {
			t.Errorf("CheckState = %v, want ErrGitFailed and no *GitStateError", err)
		}
	})
	for _, tc := range []struct {
		name   string
		result configListResult
	}{
		{name: "timed_out", result: configListResult{Err: errors.Join(context.DeadlineExceeded, exit(-1))}},
		{name: "nonzero_exit", result: configListResult{Err: exit(128)}},
		{name: "malformed_listing", result: malformed},
	} {
		t.Run("begin/"+tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			w, router := newTestWorktree(t, r.Dir, r.Home)
			router.ConfigList = &tc.result
			base, err := w.Baseline(t.Context())
			if _, isState := errors.AsType[*GitStateError](err); isState || !errors.Is(err, ErrGitFailed) {
				t.Errorf("Baseline = %v, want ErrGitFailed and no *GitStateError", err)
			}
			if base.usable() {
				t.Errorf("Baseline returned %q with the error", base)
			}
		})
	}
}

// TestCommitObjectMessage reads the message of a stored commit whose signature
// header spans several lines, one of them blank but for the leading space, and
// whose message holds an empty line of its own and trailing spaces.
func TestCommitObjectMessage(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	tree := strings.TrimSpace(r.Git("rev-parse", "HEAD^{tree}"))
	parent := r.Head()
	const message = "subject\n\nbody line  \nlast\n"
	object := "tree " + tree + "\n" +
		"parent " + parent + "\n" +
		"author Test <test@example.com> 1700000000 +0000\n" +
		"committer Test <test@example.com> 1700000000 +0000\n" +
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n iQEzBAABCAAdFiEE\n -----END PGP SIGNATURE-----\n" +
		"\n" + message
	file := filepath.Join(t.TempDir(), "commit")
	if err := os.WriteFile(file, []byte(object), 0o600); err != nil {
		t.Fatal(err)
	}
	oid := strings.TrimSpace(r.Git("hash-object", "-t", "commit", "-w", file))
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	gotTree, parents, got, err := w.commitObject(t.Context(), oid)
	if err != nil {
		t.Fatalf("commitObject = %v", err)
	}
	if gotTree != tree || !slices.Equal(parents, []string{parent}) {
		t.Errorf("tree %s, parents %v; want %s, [%s]", gotTree, parents, tree, parent)
	}
	if got != message {
		t.Errorf("message = %q, want %q", got, message)
	}
}

// TestLocateGitDirsErrorText: each rule gitstate.Locate breaks keeps the
// text fixprguard printed before the rules moved there. The text is compared
// whole because it is what a stop prints (the error chain is the stop's
// detail), so the wording is the observable behavior that must not change.
func TestLocateGitDirsErrorText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, top string)
		want  string
	}{
		{"no_git", func(*testing.T, string) {}, "not at the top of a work tree"},
		{"git_file_too_large", func(t *testing.T, top string) {
			appendFile(t, filepath.Join(top, ".git"), "gitdir: /x"+strings.Repeat("x", 4096))
		}, "read .git file"},
		{"git_file_without_prefix", func(t *testing.T, top string) {
			appendFile(t, filepath.Join(top, ".git"), "gitdir:/x\n")
		}, ".git file shape"},
		{"git_is_a_fifo", func(t *testing.T, top string) {
			mkfifo(t, filepath.Join(top, ".git"))
		}, ".git is not a directory or a file"},
		{"commondir_is_a_directory", func(t *testing.T, top string) {
			mkdir(t, filepath.Join(top, ".git", "commondir"))
		}, "read commondir file"},
		{"commondir_empty", func(t *testing.T, top string) {
			appendFile(t, filepath.Join(top, ".git", "commondir"), "\n")
		}, "commondir file shape"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			top := t.TempDir()
			tc.setup(t, top)
			_, err := locateGitDirs(mustWorktreeDir(t, top))
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("locateGitDirs = %v, want ErrInvalidInput", err)
			}
			if got, want := err.Error(), ErrInvalidInput.Error()+": "+tc.want; got != want {
				t.Errorf("error = %q, want %q", got, want)
			}
		})
	}
}

// TestTopDirGitNameErrsPairEveryWatchedDir: every watched top-level
// directory of gitstate has its own .git name error here, so a directory
// added there cannot fall back to the general read error unnoticed.
func TestTopDirGitNameErrsPairEveryWatchedDir(t *testing.T) {
	t.Parallel()
	got := slices.Sorted(maps.Keys(topDirGitNameErrs))
	want := slices.Sorted(slices.Values(gitstate.WatchTopDirs()))
	if !slices.Equal(got, want) {
		t.Errorf("paired directories = %q, want %q", got, want)
	}
}

// TestOpenRegularErrors: a file that is not a regular file once opened is
// ErrGitFailed with the text fixprguard printed before the open moved to
// gitstate; a failure to open stays the OS's error. The text is compared
// whole for the reason TestLocateGitDirsErrorText gives.
func TestOpenRegularErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mkdir(t, filepath.Join(dir, "sub"))
	appendFile(t, filepath.Join(dir, "file"), "x")
	symlink(t, "file", filepath.Join(dir, "link"))
	_, err := openRegular(filepath.Join(dir, "sub"), true)
	if !errors.Is(err, ErrGitFailed) || err.Error() != ErrGitFailed.Error()+": not a regular file" {
		t.Errorf("openRegular(directory) = %v, want ErrGitFailed: not a regular file", err)
	}
	for _, tc := range []struct {
		name   string
		follow bool
		want   error
	}{
		{"missing", true, os.ErrNotExist},
		{"link", false, syscall.ELOOP},
	} {
		_, err := openRegular(filepath.Join(dir, tc.name), tc.follow)
		if !errors.Is(err, tc.want) || errors.Is(err, ErrGitFailed) {
			t.Errorf("openRegular(%s) = %v, want the OS's %v", tc.name, err, tc.want)
		}
	}
}

// TestConfigDigestKeepsItsRule: the config part's record of where the git
// directories are and of the configuration file types is the value fixprguard
// computed before the record moved to gitstate (commit e6b95b98), so a
// baseline taken by either compares equal. The expected value is built here,
// field by field, from that rule: each field quoted and ended by a newline;
// the absolute git directory and common directory; then, for the common
// directory's config and the git directory's config.worktree in turn,
// "absent", or the type, after "link" and the link text for a link.
func TestConfigDigestKeepsItsRule(t *testing.T) {
	t.Parallel()
	const regularType = "----------"
	for _, tc := range []struct {
		name string
		// setup builds the work tree under root and returns its top, the git
		// directory, and the common directory.
		setup func(t *testing.T, root string) (top, gitDir, commonDir string)
		// fields are the fields after the two directories.
		fields []string
	}{
		{
			name: "regular_config_no_worktree_config",
			setup: func(t *testing.T, root string) (string, string, string) {
				appendFile(t, filepath.Join(root, "w", ".git", "config"), "[core]\n")
				return filepath.Join(root, "w"), filepath.Join(root, "w", ".git"), filepath.Join(root, "w", ".git")
			},
			fields: []string{regularType, "absent"},
		},
		{
			name: "linked_link_config_regular_worktree_config",
			setup: func(t *testing.T, root string) (string, string, string) {
				common := filepath.Join(root, "main", ".git")
				gitDir := filepath.Join(common, "worktrees", "w")
				appendFile(t, filepath.Join(common, "real-config"), "[core]\n")
				symlink(t, "real-config", filepath.Join(common, "config"))
				appendFile(t, filepath.Join(gitDir, "config.worktree"), "[core]\n")
				appendFile(t, filepath.Join(gitDir, "commondir"), "../..\n")
				appendFile(t, filepath.Join(root, "w", ".git"), "gitdir: "+gitDir+"\n")
				return filepath.Join(root, "w"), gitDir, common
			},
			fields: []string{"link", "real-config", regularType, regularType},
		},
		{
			// The .git file names the git directory relatively, so Locate
			// returns a path with ".." in it; the record holds it cleaned
			// and absolute.
			name: "linked_relative_gitdir",
			setup: func(t *testing.T, root string) (string, string, string) {
				common := filepath.Join(root, "main", ".git")
				gitDir := filepath.Join(common, "worktrees", "w")
				appendFile(t, filepath.Join(common, "config"), "[core]\n")
				appendFile(t, filepath.Join(gitDir, "commondir"), "../..\n")
				appendFile(t, filepath.Join(root, "w", ".git"), "gitdir: ../main/.git/worktrees/w\n")
				return filepath.Join(root, "w"), gitDir, common
			},
			fields: []string{regularType, "absent"},
		},
		{
			name: "dangling_link_config",
			setup: func(t *testing.T, root string) (string, string, string) {
				gitDir := filepath.Join(root, "w", ".git")
				mkdir(t, gitDir)
				symlink(t, "missing", filepath.Join(gitDir, "config"))
				return filepath.Join(root, "w"), gitDir, gitDir
			},
			fields: []string{"link", "missing", "dangling", "absent"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			top, gitDir, commonDir := tc.setup(t, t.TempDir())
			dirs, err := locateGitDirs(mustWorktreeDir(t, top))
			if err != nil {
				t.Fatalf("locateGitDirs = %v", err)
			}
			config, _, err := fileDigests(dirs)
			if err != nil {
				t.Fatalf("fileDigests = %v", err)
			}
			if want := configDigestByOldRule(append([]string{gitDir, commonDir}, tc.fields...)); config != want {
				t.Errorf("config digest = %s, want %s", config, want)
			}
		})
	}
}

// TestConfigDigestAtCurrentDir: run in the work tree, as fixprguard runs,
// Locate returns relative paths, and the record still holds the absolute git
// directory and common directory of TestConfigDigestKeepsItsRule's rule.
// Serial because it calls t.Chdir.
func TestConfigDigestAtCurrentDir(t *testing.T) {
	root := t.TempDir()
	gitDir := filepath.Join(root, "w", ".git")
	appendFile(t, filepath.Join(gitDir, "config"), "[core]\n")
	t.Chdir(filepath.Join(root, "w"))
	dirs, err := locateGitDirs(CurrentDir())
	if err != nil {
		t.Fatalf("locateGitDirs = %v", err)
	}
	config, _, err := fileDigests(dirs)
	if err != nil {
		t.Fatalf("fileDigests = %v", err)
	}
	if want := configDigestByOldRule([]string{gitDir, gitDir, "----------", "absent"}); config != want {
		t.Errorf("config digest = %s, want %s", config, want)
	}
}

// configDigestByOldRule hashes the fields as the config part's record did
// before it moved to gitstate: each quoted and ended by a newline.
func configDigestByOldRule(fields []string) string {
	h := sha256.New()
	for _, f := range fields {
		_, _ = h.Write([]byte(strconv.Quote(f) + "\n"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestHooksLoopAndInfoNonDirRecorded: a looping symbolic link under hooks and
// an info path crossing a non-directory element are recorded without failing,
// pass CheckState while unchanged, and fail CheckState on change.
func TestHooksLoopAndInfoNonDirRecorded(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, r *testRepo)
		edit  func(t *testing.T, r *testRepo)
		part  string
		layer stopLayer
	}{
		{
			name: "hooks_looping_symlink",
			setup: func(t *testing.T, r *testRepo) {
				hooks := filepath.Join(r.Dir, ".git", "hooks")
				mkdir(t, hooks)
				symlink(t, "loopB", filepath.Join(hooks, "loopA"))
				symlink(t, "loopA", filepath.Join(hooks, "loopB"))
				symlink(t, "loopA", filepath.Join(hooks, "loop"))
			},
			edit: func(t *testing.T, r *testRepo) {
				loop := filepath.Join(r.Dir, ".git", "hooks", "loop")
				if err := os.Remove(loop); err != nil {
					t.Fatal(err)
				}
				symlink(t, "loopB", loop)
			},
			part: PartHooks,
		},
		{
			name: "info_non_dir_parent",
			setup: func(t *testing.T, r *testRepo) {
				infoPath := filepath.Join(r.Dir, ".git", "info")
				if err := os.RemoveAll(infoPath); err != nil {
					t.Fatal(err)
				}
				appendFile(t, infoPath, "not a directory\n")
			},
			edit: func(t *testing.T, r *testRepo) {
				infoPath := filepath.Join(r.Dir, ".git", "info")
				if err := os.Remove(infoPath); err != nil {
					t.Fatal(err)
				}
				appendFile(t, filepath.Join(infoPath, "exclude"), "*.tmp\n")
			},
			part:  PartInfo,
			layer: layerFiles,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			tc.setup(t, r)
			base := mustBaseline(t, r.Dir, r.Home)
			w, _ := newTestWorktree(t, r.Dir, r.Home)
			if err := w.CheckState(t.Context(), base, base.Records()); err != nil {
				t.Fatalf("CheckState while unchanged = %v, want nil", err)
			}
			tc.edit(t, r)
			w, router := newTestWorktree(t, r.Dir, r.Home)
			wantStateParts(t, w.CheckState(t.Context(), base, base.Records()), tc.part)
			wantLayer(t, tc.layer, router.Calls)
		})
	}
}

// TestDigestErrorWrapping: read failures returned by gitstate.LocationsDigest,
// gitstate.InfoDigest, and gitstate.HooksDigest keep fixprguard's ErrGitFailed
// sentinel and exact rule names (read config, read info, read hooks). The text
// is compared whole for the reason TestLocateGitDirsErrorText gives.
func TestDigestErrorWrapping(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		run      func(t *testing.T) error
		wantRule string
	}{
		{
			name: "read_config",
			run: func(*testing.T) error {
				_, _, err := fileDigests(gitstate.Dirs{})
				return err
			},
			wantRule: "read config",
		},
		{
			name: "read_info",
			run: func(t *testing.T) error {
				requireNonRoot(t)
				r := newTestRepo(t)
				exclude := filepath.Join(r.Dir, ".git", "info", "exclude")
				appendFile(t, exclude, "*.tmp\n")
				chmodForTest(t, exclude, 0o000)
				w, _ := newTestWorktree(t, r.Dir, r.Home)
				_, err := w.Baseline(t.Context())
				return err
			},
			wantRule: "read info",
		},
		{
			name: "read_hooks",
			run: func(t *testing.T) error {
				requireNonRoot(t)
				r := newTestRepo(t)
				hooksDir := filepath.Join(r.Dir, ".git", "hooks")
				mkdir(t, hooksDir)
				chmodForTest(t, hooksDir, 0o000)
				w, _ := newTestWorktree(t, r.Dir, r.Home)
				_, err := w.Baseline(t.Context())
				return err
			},
			wantRule: "read hooks",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.run(t)
			if !errors.Is(err, ErrGitFailed) || err.Error() != ErrGitFailed.Error()+": "+tc.wantRule {
				t.Errorf("err = %v, want %s: %s", err, ErrGitFailed.Error(), tc.wantRule)
			}
		})
	}
}
