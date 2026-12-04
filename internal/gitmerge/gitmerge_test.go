//go:build test

package gitmerge

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

func TestCheckDriverConfig(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		setup      func(t *testing.T, r *testRepo) string // returns runDir (empty = r.Dir)
		wantReason RefusalReason                          // RefusalUnknown expects nil error
	}{
		{
			name: "clean_repo_passes",
			setup: func(*testing.T, *testRepo) string {
				return ""
			},
		},
		{
			name: "empty_info_attributes_passes",
			setup: func(_ *testing.T, r *testRepo) string {
				r.WriteFile(".git/info/attributes", "")
				return ""
			},
		},
		{
			name: "non_empty_info_attributes_refused",
			setup: func(_ *testing.T, r *testRepo) string {
				r.WriteFile(".git/info/attributes", "*.go merge=union\n")
				return ""
			},
			wantReason: RefusalInfoAttributes,
		},
		{
			name: "directory_at_info_attributes_refused",
			setup: func(t *testing.T, r *testRepo) string {
				if err := os.MkdirAll(filepath.Join(r.Dir, ".git", "info", "attributes"), 0o700); err != nil {
					t.Fatalf("mkdir info/attributes: %v", err)
				}
				return ""
			},
			wantReason: RefusalInfoAttributes,
		},
		{
			name: "merge_default_refused",
			setup: func(_ *testing.T, r *testRepo) string {
				r.Git("config", "merge.default", "keep")
				return ""
			},
			wantReason: RefusalMergeDefault,
		},
		{
			name: "merge_set_driver_refused",
			setup: func(_ *testing.T, r *testRepo) string {
				r.Git("config", "merge.set.driver", "true")
				return ""
			},
			wantReason: RefusalMergeDefault,
		},
		{
			name: "merge_unspecified_driver_refused",
			setup: func(_ *testing.T, r *testRepo) string {
				r.Git("config", "merge.unspecified.driver", "true")
				return ""
			},
			wantReason: RefusalMergeDefault,
		},
		{
			name: "subdirectory_detects_info_attributes",
			setup: func(t *testing.T, r *testRepo) string {
				sub := filepath.Join(r.Dir, "nested", "dir")
				if err := os.MkdirAll(sub, 0o750); err != nil {
					t.Fatalf("mkdir subdir: %v", err)
				}
				r.WriteFile(".git/info/attributes", "*.go merge=union\n")
				return sub
			},
			wantReason: RefusalInfoAttributes,
		},
		{
			name: "linked_worktree_detects_common_info_attributes",
			setup: func(_ *testing.T, r *testRepo) string {
				base := r.Commit("base", map[string]string{"a.txt": "a\n"})
				r.Git("update-ref", "refs/heads/main", base)
				wt := filepath.Join(filepath.Dir(r.Dir), "wt")
				r.Git("worktree", "add", "-q", "-b", "feature", wt, base)
				r.WriteFile(".git/info/attributes", "*.txt merge=union\n")
				return wt
			},
			wantReason: RefusalInfoAttributes,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			runDir := tc.setup(t, r)
			err := CheckDriverConfig(t.Context(), r.GitFunc(runDir))
			if tc.wantReason == RefusalUnknown {
				if err != nil {
					t.Fatalf("CheckDriverConfig = %v, want nil", err)
				}
				return
			}
			refusal, ok := errors.AsType[*RefusalError](err)
			if !ok || refusal.Reason != tc.wantReason {
				t.Fatalf("CheckDriverConfig = %v, want %v", err, tc.wantReason)
			}
		})
	}

	revParseExitErr := &cmdrunner.ExitError{Code: 128, Stderr: []byte("fatal: not a repo")}
	configExit128Err := &cmdrunner.ExitError{Code: 128, Stderr: []byte("fatal: bad config")}
	configExit1StdoutErr := &cmdrunner.ExitError{Code: 1, Stdout: []byte("keep\n")}
	configExit1StderrErr := &cmdrunner.ExitError{Code: 1, Stderr: []byte("warning: unreadable config")}
	configExit1CancelErr := &cmdrunner.ExitError{Code: 1}

	for _, tc := range []struct {
		name        string
		cancel      bool
		git         func(t *testing.T) GitFunc
		wantErr     error
		wantPathErr bool
	}{
		{
			name:    "nil_git_func",
			git:     func(*testing.T) GitFunc { return nil },
			wantErr: ErrInvalidArgument,
		},
		{
			name: "rev_parse_error",
			git: func(*testing.T) GitFunc {
				return func(context.Context, ...string) ([]byte, error) {
					return nil, revParseExitErr
				}
			},
			wantErr: revParseExitErr,
		},
		{
			name: "rev_parse_missing_newline",
			git: func(*testing.T) GitFunc {
				return func(context.Context, ...string) ([]byte, error) {
					return []byte("/tmp/repo/.git/info/attributes"), nil
				}
			},
			wantErr: ErrUnexpectedGitOutput,
		},
		{
			name: "rev_parse_relative_path",
			git: func(*testing.T) GitFunc {
				return func(context.Context, ...string) ([]byte, error) {
					return []byte(".git/info/attributes\n"), nil
				}
			},
			wantErr: ErrUnexpectedGitOutput,
		},
		{
			name: "rev_parse_multiline",
			git: func(*testing.T) GitFunc {
				return func(context.Context, ...string) ([]byte, error) {
					return []byte("/tmp/a\n/tmp/b\n"), nil
				}
			},
			wantErr: ErrUnexpectedGitOutput,
		},
		{
			name: "non_exist_stat_error_refused_as_git_failed",
			git: func(t *testing.T) GitFunc {
				// Return a path whose parent is a regular file so os.Stat fails
				// with ENOTDIR (*fs.PathError) rather than fs.ErrNotExist.
				notADir := filepath.Join(t.TempDir(), "not-a-dir")
				if err := os.WriteFile(notADir, []byte("file\n"), 0o600); err != nil { //nolint:gosec // path inside t.TempDir()
					t.Fatalf("write file: %v", err)
				}
				badPath := filepath.Join(notADir, "attributes") + "\n"
				return func(_ context.Context, args ...string) ([]byte, error) {
					if len(args) > 0 && args[0] == "rev-parse" {
						return []byte(badPath), nil
					}
					t.Fatalf("unexpected git call after stat error: %v", args)
					return nil, nil
				}
			},
			wantPathErr: true,
		},
		{
			name: "config_exit_128_fails_closed",
			git: func(t *testing.T) GitFunc {
				absent := filepath.Join(t.TempDir(), "absent-attributes") + "\n"
				return func(_ context.Context, args ...string) ([]byte, error) {
					if len(args) > 0 && args[0] == "rev-parse" {
						return []byte(absent), nil
					}
					return nil, configExit128Err
				}
			},
			wantErr: configExit128Err,
		},
		{
			name: "config_exit_1_with_stdout_fails_closed",
			git: func(t *testing.T) GitFunc {
				absent := filepath.Join(t.TempDir(), "absent-attributes") + "\n"
				return func(_ context.Context, args ...string) ([]byte, error) {
					if len(args) > 0 && args[0] == "rev-parse" {
						return []byte(absent), nil
					}
					return nil, configExit1StdoutErr
				}
			},
			wantErr: configExit1StdoutErr,
		},
		{
			name: "config_exit_1_with_stderr_fails_closed",
			git: func(t *testing.T) GitFunc {
				absent := filepath.Join(t.TempDir(), "absent-attributes") + "\n"
				return func(_ context.Context, args ...string) ([]byte, error) {
					if len(args) > 0 && args[0] == "rev-parse" {
						return []byte(absent), nil
					}
					return nil, configExit1StderrErr
				}
			},
			wantErr: configExit1StderrErr,
		},
		{
			name:   "config_exit_1_with_canceled_context_fails_closed",
			cancel: true,
			git: func(t *testing.T) GitFunc {
				absent := filepath.Join(t.TempDir(), "absent-attributes") + "\n"
				return func(_ context.Context, args ...string) ([]byte, error) {
					if len(args) > 0 && args[0] == "rev-parse" {
						return []byte(absent), nil
					}
					return nil, configExit1CancelErr
				}
			},
			wantErr: configExit1CancelErr,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			if tc.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			err := CheckDriverConfig(ctx, tc.git(t))
			refusal, ok := errors.AsType[*RefusalError](err)
			if !ok || refusal.Reason != RefusalGitFailed {
				t.Fatalf("CheckDriverConfig = %v, want RefusalGitFailed", err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("CheckDriverConfig error = %v, want wrapping %v", err, tc.wantErr)
			}
			if tc.wantPathErr {
				if _, ok := errors.AsType[*fs.PathError](err); !ok {
					t.Errorf("CheckDriverConfig error = %v, want *fs.PathError from os.Stat", err)
				}
			}
		})
	}
}

func TestCheckMergeDrivers(t *testing.T) {
	t.Parallel()

	t.Run("driver_config_refused_even_when_no_overlap", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := r.Commit("base", map[string]string{"a.go": "base\n", "b.go": "base\n"})
		ours := r.Commit("ours", map[string]string{"a.go": "ours\n", "b.go": "base\n"}, base)
		theirs := r.Commit("theirs", map[string]string{"a.go": "base\n", "b.go": "theirs\n"}, base)
		r.Git("config", "merge.default", "keep")
		err := CheckMergeDrivers(t.Context(), r.GitFunc(""), base, ours, theirs)
		refusal, ok := errors.AsType[*RefusalError](err)
		if !ok || refusal.Reason != RefusalMergeDefault {
			t.Fatalf("CheckMergeDrivers = %v, want RefusalMergeDefault", err)
		}
	})

	for _, tc := range []struct {
		name      string
		subdir    string
		base      map[string]string
		ours      map[string]string
		theirs    map[string]string
		wantPaths []string // empty expects nil error
	}{
		{
			name: "default_and_explicit_text_merge_pass",
			base: map[string]string{
				".gitattributes": "text.go merge\n",
				"a.go":           "base\n",
				"text.go":        "base\n",
			},
			ours: map[string]string{
				".gitattributes": "text.go merge\n",
				"a.go":           "ours\n",
				"text.go":        "ours\n",
			},
			theirs: map[string]string{
				".gitattributes": "text.go merge\n",
				"a.go":           "theirs\n",
				"text.go":        "theirs\n",
			},
		},
		{
			name: "custom_driver_on_single_side_change_passes",
			base: map[string]string{
				".gitattributes": "only_ours.go merge=union\n",
				"only_ours.go":   "base\n",
				"other.go":       "base\n",
			},
			ours: map[string]string{
				".gitattributes": "only_ours.go merge=union\n",
				"only_ours.go":   "ours\n",
				"other.go":       "base\n",
			},
			theirs: map[string]string{
				".gitattributes": "only_ours.go merge=union\n",
				"only_ours.go":   "base\n",
				"other.go":       "theirs\n",
			},
		},
		{
			name: "union_driver_added_only_in_ours",
			base: map[string]string{
				"main.go": "base\n",
			},
			ours: map[string]string{
				".gitattributes": "main.go merge=union\n",
				"main.go":        "ours\n",
			},
			theirs: map[string]string{
				"main.go": "theirs\n",
			},
			wantPaths: []string{"main.go"},
		},
		{
			name: "unset_merge_attribute",
			base: map[string]string{
				".gitattributes": "main.go -merge\n",
				"main.go":        "base\n",
			},
			ours: map[string]string{
				".gitattributes": "main.go -merge\n",
				"main.go":        "ours\n",
			},
			theirs: map[string]string{
				".gitattributes": "main.go -merge\n",
				"main.go":        "theirs\n",
			},
			wantPaths: []string{"main.go"},
		},
		{
			name: "union_driver_added_only_in_theirs",
			base: map[string]string{
				"main.go": "base\n",
			},
			ours: map[string]string{
				"main.go": "ours\n",
			},
			theirs: map[string]string{
				".gitattributes": "main.go merge=union\n",
				"main.go":        "theirs\n",
			},
			wantPaths: []string{"main.go"},
		},
		{
			name: "deduplicated_and_sorted_across_ours_and_theirs",
			base: map[string]string{
				".gitattributes": "z.go merge=union\nboth.go merge=union\n",
				"a.go":           "base\n",
				"both.go":        "base\n",
				"z.go":           "base\n",
			},
			ours: map[string]string{
				".gitattributes": "z.go merge=union\nboth.go merge=union\n",
				"a.go":           "ours\n",
				"both.go":        "ours\n",
				"z.go":           "ours\n",
			},
			theirs: map[string]string{
				".gitattributes": "a.go merge=union\nboth.go merge=union\n",
				"a.go":           "theirs\n",
				"both.go":        "theirs\n",
				"z.go":           "theirs\n",
			},
			wantPaths: []string{"a.go", "both.go", "z.go"},
		},
		{
			name: "union_driver_on_rename_destination_in_ours",
			base: map[string]string{
				".gitattributes": "dst.go merge=union\n",
				"src.go":         "line 1\nline 2\nline 3\nline 4\nline 5\n",
			},
			ours: map[string]string{
				".gitattributes": "dst.go merge=union\n",
				"dst.go":         "line 1\nline 2\nline 3\nline 4\nline 5\n",
			},
			theirs: map[string]string{
				".gitattributes": "dst.go merge=union\n",
				"src.go":         "line 1\nline 2\nline 3\nline 4\nline 5\n",
			},
			wantPaths: []string{"dst.go"},
		},
		{
			name: "union_driver_on_rename_source_in_theirs",
			base: map[string]string{
				".gitattributes": "src.go merge=union\n",
				"src.go":         "line 1\nline 2\nline 3\nline 4\nline 5\n",
			},
			ours: map[string]string{
				".gitattributes": "src.go merge=union\n",
				"src.go":         "line 1\nline 2\nline 3\nline 4\nline 5\n",
			},
			theirs: map[string]string{
				".gitattributes": "src.go merge=union\n",
				"dst.go":         "line 1\nline 2\nline 3\nline 4\nline 5\n",
			},
			wantPaths: []string{"src.go"},
		},
		{
			name:   "subdirectory_evaluates_root_anchored_path_qualified_and_nested_gitattributes",
			subdir: "nested/dir",
			base: map[string]string{
				".gitattributes":     "/main.go merge=union\npkg/a.go merge=union\n",
				"pkg/.gitattributes": "b.go merge=union\n",
				"main.go":            "base\n",
				"pkg/a.go":           "base\n",
				"pkg/b.go":           "base\n",
				"nested/dir/keep.go": "base\n",
			},
			ours: map[string]string{
				".gitattributes":     "/main.go merge=union\npkg/a.go merge=union\n",
				"pkg/.gitattributes": "b.go merge=union\n",
				"main.go":            "ours\n",
				"pkg/a.go":           "ours\n",
				"pkg/b.go":           "ours\n",
				"nested/dir/keep.go": "base\n",
			},
			theirs: map[string]string{
				".gitattributes":     "/main.go merge=union\npkg/a.go merge=union\n",
				"pkg/.gitattributes": "b.go merge=union\n",
				"main.go":            "theirs\n",
				"pkg/a.go":           "theirs\n",
				"pkg/b.go":           "theirs\n",
				"nested/dir/keep.go": "base\n",
			},
			wantPaths: []string{"main.go", "pkg/a.go", "pkg/b.go"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			base := r.Commit("base", tc.base)
			ours := r.Commit("ours", tc.ours, base)
			theirs := r.Commit("theirs", tc.theirs, base)
			runDir := ""
			if tc.subdir != "" {
				runDir = filepath.Join(r.Dir, filepath.FromSlash(tc.subdir))
				if err := os.MkdirAll(runDir, 0o750); err != nil {
					t.Fatalf("mkdir subdir: %v", err)
				}
			}
			err := CheckMergeDrivers(t.Context(), r.GitFunc(runDir), base, ours, theirs)
			if len(tc.wantPaths) == 0 {
				if err != nil {
					t.Fatalf("CheckMergeDrivers = %v, want nil", err)
				}
				return
			}
			refusal, ok := errors.AsType[*RefusalError](err)
			if !ok || refusal.Reason != RefusalMergeDriver {
				t.Fatalf("CheckMergeDrivers = %v, want RefusalMergeDriver", err)
			}
			if !slices.Equal(refusal.Paths, tc.wantPaths) {
				t.Errorf("Paths = %v, want %v", refusal.Paths, tc.wantPaths)
			}
			if !strings.Contains(refusal.Detail, "renamed") {
				t.Errorf("Detail = %q, want wording covering both changed and renamed paths", refusal.Detail)
			}
		})
	}

	t.Run("merge_set_driver_shadowing_check_attr_refused", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := r.Commit("base", map[string]string{
			".gitattributes": "a.txt merge=set\n",
			"a.txt":          "base\n",
		})
		ours := r.Commit("ours", map[string]string{
			".gitattributes": "a.txt merge=set\n",
			"a.txt":          "ours\n",
		}, base)
		theirs := r.Commit("theirs", map[string]string{
			".gitattributes": "a.txt merge=set\n",
			"a.txt":          "theirs\n",
		}, base)
		r.Git("config", "merge.set.driver", "true")
		err := CheckMergeDrivers(t.Context(), r.GitFunc(""), base, ours, theirs)
		refusal, ok := errors.AsType[*RefusalError](err)
		if !ok || refusal.Reason != RefusalMergeDefault {
			t.Fatalf("CheckMergeDrivers = %v, want RefusalMergeDefault", err)
		}
	})

	t.Run("invalid_arguments_rejected", func(t *testing.T) {
		t.Parallel()
		noop := func(context.Context, ...string) ([]byte, error) { return nil, nil }
		for _, tc := range []struct {
			name               string
			git                GitFunc
			base, ours, theirs string
		}{
			{"nil_git", nil, "a", "b", "c"},
			{"empty_base", noop, "", "b", "c"},
			{"flag_ours", noop, "a", "-flag", "c"},
			{"flag_theirs", noop, "a", "b", "--opt"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				err := CheckMergeDrivers(t.Context(), tc.git, tc.base, tc.ours, tc.theirs)
				refusal, ok := errors.AsType[*RefusalError](err)
				if !ok || refusal.Reason != RefusalGitFailed || !errors.Is(err, ErrInvalidArgument) {
					t.Fatalf("CheckMergeDrivers = %v, want RefusalGitFailed wrapping ErrInvalidArgument", err)
				}
			})
		}
	})
}

// TestMergeConfigPreventsRenormalizeCleanFilter verifies by effect that
// MergeConfig sets merge.renormalize=false: even when the repository enables
// merge.renormalize=true and configures a clean filter attached via the
// attrTree commit's .gitattributes, MergeTree does not invoke the clean filter.
func TestMergeConfigPreventsRenormalizeCleanFilter(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	base := r.Commit("base", map[string]string{
		".gitattributes": "data.txt filter=marker\n",
		"data.txt":       "base\n",
	})
	ours := r.Commit("ours", map[string]string{
		".gitattributes": "data.txt filter=marker\n",
		"data.txt":       "ours\n",
	}, base)
	theirs := r.Commit("theirs", map[string]string{
		".gitattributes": "data.txt filter=marker\n",
		"data.txt":       "theirs\n",
	}, base)

	marker := filepath.Join(t.TempDir(), "clean-filter-ran")
	script := filepath.Join(t.TempDir(), "clean.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho ran > \"$1\"\ncat\n"), 0o600); err != nil { //nolint:gosec // script inside t.TempDir()
		t.Fatalf("write clean script: %v", err)
	}
	r.Git("config", "merge.renormalize", "true")
	r.Git("config", "filter.marker.clean", "sh "+shellSingleQuote(script)+" "+shellSingleQuote(marker))

	res, err := MergeTree(t.Context(), r.GitFunc(""), ours, theirs, ours)
	if err != nil {
		t.Fatalf("MergeTree = %v", err)
	}
	if !res.Conflicted {
		t.Fatal("expected conflict on data.txt")
	}
	if _, err := os.Stat(marker); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("clean filter ran during MergeTree (marker stat err = %v)", err)
	}
}

// TestMergeConfigDisablesDirectoryRenames verifies by effect that MergeConfig
// sets merge.directoryRenames=false: even when the repository configures
// merge.directoryRenames=true, a file added to olddir/ on ours stays in
// olddir/ instead of moving into newdir/ when theirs renames olddir/ to newdir/.
func TestMergeConfigDisablesDirectoryRenames(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	base := r.Commit("base", map[string]string{
		"olddir/a.txt": "alpha content\n",
		"olddir/b.txt": "beta content\n",
	})
	ours := r.Commit("ours", map[string]string{
		"olddir/a.txt": "alpha content\n",
		"olddir/b.txt": "beta content\n",
		"olddir/c.txt": "gamma content\n",
	}, base)
	theirs := r.Commit("theirs", map[string]string{
		"newdir/a.txt": "alpha content\n",
		"newdir/b.txt": "beta content\n",
	}, base)

	r.Git("config", "merge.directoryRenames", "true")

	res, err := MergeTree(t.Context(), r.GitFunc(""), ours, theirs, ours)
	if err != nil {
		t.Fatalf("MergeTree = %v", err)
	}
	if res.Conflicted {
		t.Fatalf("MergeTree conflicted unexpectedly: %+v", res.Conflicts)
	}
	paths := strings.Split(r.Git("ls-tree", "-r", "--name-only", res.Tree), "\n")
	if !slices.Contains(paths, "olddir/c.txt") {
		t.Errorf("merged tree paths = %v, want olddir/c.txt kept in olddir/", paths)
	}
	if slices.Contains(paths, "newdir/c.txt") {
		t.Errorf("merged tree paths = %v, must not move olddir/c.txt to newdir/c.txt", paths)
	}
}

// TestMergeConfigIgnoresExternalAttributes verifies by effect that
// MergeConfig ignores core.attributesFile and untracked worktree
// .gitattributes independently, reading attributes only from attrTree.
func TestMergeConfigIgnoresExternalAttributes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, r *testRepo)
	}{
		{
			name: "ignores_core_attributes_file",
			setup: func(t *testing.T, r *testRepo) {
				userAttrs := filepath.Join(t.TempDir(), "user-attrs")
				if err := os.WriteFile(userAttrs, []byte("main.go merge=union\n"), 0o600); err != nil { //nolint:gosec // temp file inside t.TempDir()
					t.Fatalf("write user attrs: %v", err)
				}
				r.Git("config", "core.attributesFile", userAttrs)
			},
		},
		{
			name: "ignores_worktree_gitattributes",
			setup: func(_ *testing.T, r *testRepo) {
				r.WriteFile(".gitattributes", "main.go merge=union\n")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			base := r.Commit("base", map[string]string{"main.go": "base\n"})
			ours := r.Commit("ours", map[string]string{"main.go": "ours\n"}, base)
			theirs := r.Commit("theirs", map[string]string{"main.go": "theirs\n"}, base)
			tc.setup(t, r)

			if err := CheckMergeDrivers(t.Context(), r.GitFunc(""), base, ours, theirs); err != nil {
				t.Fatalf("CheckMergeDrivers = %v, want nil (external attributes ignored)", err)
			}
			res, err := MergeTree(t.Context(), r.GitFunc(""), ours, theirs, ours)
			if err != nil {
				t.Fatalf("MergeTree = %v", err)
			}
			if !res.Conflicted {
				t.Fatal("MergeTree = clean, want conflict (union driver from external attributes must not apply)")
			}
		})
	}
}

// TestRenameConfigOverridesLowRepoLimit verifies by effect that both settings
// in RenameConfig (diff.renameLimit and merge.renameLimit) independently
// override a low repository rename limit of 1.
func TestRenameConfigOverridesLowRepoLimit(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	// Two files modified slightly during rename defeat exact-hash matching and
	// require inexact rename detection, which diff.renameLimit=1 /
	// merge.renameLimit=1 would skip.
	base := r.Commit("base", map[string]string{
		".gitattributes": "dst2.txt merge=union\n",
		"src1.txt":       "alpha 1\nalpha 2\nalpha 3\nalpha 4\nalpha 5\n",
		"src2.txt":       "beta 1\nbeta 2\nbeta 3\nbeta 4\nbeta 5\n",
	})
	ours := r.Commit("ours", map[string]string{
		".gitattributes": "dst2.txt merge=union\n",
		"dst1.txt":       "alpha 1\nalpha 2\nalpha 3\nalpha 4\nalpha 5 changed\n",
		"dst2.txt":       "beta 1\nbeta 2\nbeta 3\nbeta 4\nbeta 5 changed\n",
	}, base)
	theirs := r.Commit("theirs", map[string]string{
		".gitattributes": "dst2.txt merge=union\n",
		"src1.txt":       "alpha 1 theirs\nalpha 2\nalpha 3\nalpha 4\nalpha 5\n",
		"src2.txt":       "beta 1 theirs\nbeta 2\nbeta 3\nbeta 4\nbeta 5\n",
	}, base)

	r.Git("config", "diff.renameLimit", "1")
	r.Git("config", "merge.renameLimit", "1")

	// Verify diff.renameLimit in RenameConfig directly (without passing -l to
	// diff-tree, so -l cannot mask a missing diff.renameLimit override).
	diffArgs := slices.Concat(RenameConfig(), []string{"diff-tree", "-r", "-z", "-M", "--name-status", base, ours})
	diffOut, err := r.GitFunc("")(t.Context(), diffArgs...)
	if err != nil {
		t.Fatalf("diff-tree with RenameConfig = %v", err)
	}
	if !strings.Contains(string(diffOut), "dst2.txt") || !strings.Contains(string(diffOut), "R") {
		t.Fatalf("diff-tree with RenameConfig did not detect inexact rename: %q", diffOut)
	}

	// Verify CheckMergeDrivers catches the renamed union-driver destination.
	err = CheckMergeDrivers(t.Context(), r.GitFunc(""), base, ours, theirs)
	refusal, ok := errors.AsType[*RefusalError](err)
	if !ok || refusal.Reason != RefusalMergeDriver {
		t.Fatalf("CheckMergeDrivers = %v, want RefusalMergeDriver", err)
	}
	if !slices.Equal(refusal.Paths, []string{"dst2.txt"}) {
		t.Errorf("Paths = %v, want [dst2.txt]", refusal.Paths)
	}

	// Verify merge.renameLimit in MergeConfig via MergeTree: without it,
	// merge.renameLimit=1 leaves modify/delete conflicts on src1.txt/src2.txt
	// instead of cleanly merging the non-overlapping edits into dst1.txt/dst2.txt.
	res, err := MergeTree(t.Context(), r.GitFunc(""), ours, theirs, base)
	if err != nil {
		t.Fatalf("MergeTree = %v", err)
	}
	if res.Conflicted {
		t.Fatalf("MergeTree conflicted = true (conflicts=%+v), want clean rename merge", res.Conflicts)
	}
	paths := strings.Split(r.Git("ls-tree", "-r", "--name-only", res.Tree), "\n")
	if !slices.Contains(paths, "dst1.txt") || slices.Contains(paths, "src1.txt") {
		t.Errorf("merged tree paths = %v, want dst1.txt without src1.txt", paths)
	}
}

func TestMergeTree(t *testing.T) {
	t.Parallel()

	t.Run("clean_merge", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := r.Commit("base", map[string]string{"a.txt": "base\n", "b.txt": "base\n"})
		ours := r.Commit("ours", map[string]string{"a.txt": "ours\n", "b.txt": "base\n"}, base)
		theirs := r.Commit("theirs", map[string]string{"a.txt": "base\n", "b.txt": "theirs\n"}, base)

		res, err := MergeTree(t.Context(), r.GitFunc(""), ours, theirs, ours)
		if err != nil {
			t.Fatalf("MergeTree = %v", err)
		}
		if res.Conflicted {
			t.Fatalf("Conflicted = true, want false")
		}
		if len(res.Conflicts) != 0 {
			t.Errorf("Conflicts = %v, want empty", res.Conflicts)
		}
		if got := r.Git("show", res.Tree+":a.txt"); got != "ours" {
			t.Errorf("merged a.txt = %q, want %q", got, "ours")
		}
		if got := r.Git("show", res.Tree+":b.txt"); got != "theirs" {
			t.Errorf("merged b.txt = %q, want %q", got, "theirs")
		}
	})

	t.Run("conflicted_merge", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := r.Commit("base", map[string]string{"a.txt": "base\n"})
		ours := r.Commit("ours", map[string]string{"a.txt": "ours\n"}, base)
		theirs := r.Commit("theirs", map[string]string{"a.txt": "theirs\n"}, base)

		res, err := MergeTree(t.Context(), r.GitFunc(""), ours, theirs, ours)
		if err != nil {
			t.Fatalf("MergeTree = %v", err)
		}
		if !res.Conflicted {
			t.Fatal("Conflicted = false, want true")
		}
		if got := r.Git("cat-file", "-t", res.Tree); got != "tree" {
			t.Errorf("cat-file -t %s = %q, want tree", res.Tree, got)
		}
		if len(res.Conflicts) != 1 {
			t.Fatalf("len(Conflicts) = %d, want 1 (%+v)", len(res.Conflicts), res.Conflicts)
		}
		var gotStages []int
		for _, e := range res.Conflicts["a.txt"] {
			gotStages = append(gotStages, e.Stage)
		}
		if !slices.Equal(gotStages, []int{1, 2, 3}) {
			t.Fatalf("Conflicts[a.txt] stages = %v, want [1 2 3]", gotStages)
		}
	})

	t.Run("missing_commits_exit_1_without_tree_is_unexpected_output", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		_, err := MergeTree(t.Context(), r.GitFunc(""), "0000000000000000000000000000000000000000", "1111111111111111111111111111111111111111", "HEAD")
		if !errors.Is(err, ErrUnexpectedGitOutput) {
			t.Fatalf("MergeTree on missing commits = %v, want ErrUnexpectedGitOutput", err)
		}
	})

	t.Run("non_repo_dir_returns_exit_error", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		nonRepo := t.TempDir()
		_, err := MergeTree(t.Context(), r.GitFunc(nonRepo), "HEAD", "HEAD", "HEAD")
		if exitErr, ok := errors.AsType[*cmdrunner.ExitError](err); !ok || exitErr.Code == 1 {
			t.Fatalf("MergeTree outside repo = %v, want non-1 *cmdrunner.ExitError", err)
		}
	})

	oid := strings.Repeat("a", 40)
	canceledExit1Err := &cmdrunner.ExitError{Code: 1, Stdout: []byte(oid + "\x00")}
	for _, tc := range []struct {
		name               string
		cancel             bool
		git                GitFunc
		ours, theirs, attr string
		wantErr            error
	}{
		{
			name:    "nil_git_func",
			git:     nil,
			ours:    "HEAD",
			theirs:  "HEAD",
			attr:    "HEAD",
			wantErr: ErrInvalidArgument,
		},
		{
			name:    "empty_attr_tree",
			git:     func(context.Context, ...string) ([]byte, error) { return nil, nil },
			ours:    "HEAD",
			theirs:  "HEAD",
			attr:    "",
			wantErr: ErrInvalidArgument,
		},
		{
			name:    "flag_like_ours",
			git:     func(context.Context, ...string) ([]byte, error) { return nil, nil },
			ours:    "--write-tree",
			theirs:  "HEAD",
			attr:    "HEAD",
			wantErr: ErrInvalidArgument,
		},
		{
			name: "clean_exit_0_with_extra_records",
			git: func(context.Context, ...string) ([]byte, error) {
				return []byte(oid + "\x00100644 " + oid + " 2\ta.txt\x00"), nil
			},
			ours:    "HEAD",
			theirs:  "HEAD",
			attr:    "HEAD",
			wantErr: ErrUnexpectedGitOutput,
		},
		{
			name: "exit_1_with_non_oid_first_record",
			git: func(context.Context, ...string) ([]byte, error) {
				return nil, &cmdrunner.ExitError{Code: 1, Stdout: []byte("not-an-oid\x00")}
			},
			ours:    "HEAD",
			theirs:  "HEAD",
			attr:    "HEAD",
			wantErr: ErrUnexpectedGitOutput,
		},
		{
			name: "exit_1_with_malformed_stage_entry",
			git: func(context.Context, ...string) ([]byte, error) {
				return nil, &cmdrunner.ExitError{Code: 1, Stdout: []byte(oid + "\x00bad-stage\x00")}
			},
			ours:    "HEAD",
			theirs:  "HEAD",
			attr:    "HEAD",
			wantErr: ErrUnexpectedGitOutput,
		},
		{
			name:   "exit_1_with_canceled_context_returns_error",
			cancel: true,
			git: func(context.Context, ...string) ([]byte, error) {
				return nil, canceledExit1Err
			},
			ours:    "HEAD",
			theirs:  "HEAD",
			attr:    "HEAD",
			wantErr: canceledExit1Err,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			if tc.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			_, err := MergeTree(ctx, tc.git, tc.ours, tc.theirs, tc.attr)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("MergeTree error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestHelpers(t *testing.T) {
	t.Parallel()

	t.Run("MergeConfig", func(t *testing.T) {
		t.Parallel()
		got, err := MergeConfig("HEAD")
		if err != nil {
			t.Fatalf("MergeConfig(HEAD) = %v, want nil", err)
		}
		if !slices.Contains(got, "attr.tree=HEAD") {
			t.Errorf("MergeConfig(HEAD) = %v, want attr.tree=HEAD", got)
		}
		for _, bad := range []string{"", "-flag", "--opt"} {
			if args, err := MergeConfig(bad); !errors.Is(err, ErrInvalidArgument) || args != nil {
				t.Errorf("MergeConfig(%q) = (%v, %v), want (nil, ErrInvalidArgument)", bad, args, err)
			}
		}
	})

	t.Run("SplitNUL", func(t *testing.T) {
		t.Parallel()
		if got, err := SplitNUL(nil); err != nil || got != nil {
			t.Fatalf("SplitNUL(nil) = (%v, %v), want (nil, nil)", got, err)
		}
		got, err := SplitNUL([]byte("a\x00b\x00"))
		if err != nil || len(got) != 2 || string(got[0]) != "a" || string(got[1]) != "b" {
			t.Fatalf("SplitNUL(valid) = (%q, %v)", got, err)
		}
		if _, err := SplitNUL([]byte("unterminated")); !errors.Is(err, ErrUnexpectedGitOutput) {
			t.Fatalf("SplitNUL(unterminated) = %v, want ErrUnexpectedGitOutput", err)
		}
	})

	t.Run("ParseStageEntries", func(t *testing.T) {
		t.Parallel()
		oid := strings.Repeat("a", 40)
		oid256 := strings.Repeat("b", 64)
		got, err := ParseStageEntries([][]byte{
			[]byte("100644 " + oid + " 0\tclean.go"),
			[]byte("100644 " + oid + " 2\tfile.go"),
			[]byte("100755 " + oid256 + " 3\tfile.go"),
		})
		if err != nil {
			t.Fatalf("ParseStageEntries = %v", err)
		}
		want := map[string][]StageEntry{
			"clean.go": {
				{Mode: "100644", OID: oid, Stage: 0},
			},
			"file.go": {
				{Mode: "100644", OID: oid, Stage: 2},
				{Mode: "100755", OID: oid256, Stage: 3},
			},
		}
		if !maps.EqualFunc(got, want, slices.Equal) {
			t.Errorf("ParseStageEntries = %+v, want %+v", got, want)
		}
		for _, bad := range [][]byte{
			[]byte("no-tab-here"),
			[]byte("100644 " + oid + " 2\t"),
			[]byte(" " + oid + " 2\tfile.go"),
			[]byte("100648 " + oid + " 2\tfile.go"),
			[]byte("10064 " + oid + " 2\tfile.go"),
			[]byte("100644 not-an-oid 2\tfile.go"),
			[]byte("100644 " + oid + " 4\tfile.go"),
			[]byte("100644 " + oid + "\tfile.go"),
		} {
			if _, err := ParseStageEntries([][]byte{bad}); !errors.Is(err, ErrUnexpectedGitOutput) {
				t.Errorf("ParseStageEntries(%q) = %v, want ErrUnexpectedGitOutput", bad, err)
			}
		}
	})

	t.Run("MergeAttributes_empty_paths_does_not_call_git", func(t *testing.T) {
		t.Parallel()
		called := false
		fakeGit := func(context.Context, ...string) ([]byte, error) {
			called = true
			return nil, nil
		}
		got, err := MergeAttributes(t.Context(), fakeGit, "HEAD", "", nil)
		if err != nil || len(got) != 0 || called {
			t.Fatalf("MergeAttributes(empty) = (%v, %v), called=%v", got, err, called)
		}
	})

	t.Run("MergeAttributes_flag_source_rejected", func(t *testing.T) {
		t.Parallel()
		noop := func(context.Context, ...string) ([]byte, error) { return nil, nil }
		if _, err := MergeAttributes(t.Context(), noop, "HEAD", "--bad", []string{"a.go"}); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("MergeAttributes(flag source) = %v, want ErrInvalidArgument", err)
		}
	})

	t.Run("MergeAttributes_malformed_output_rejected", func(t *testing.T) {
		t.Parallel()
		validTop := []byte("/tmp/repo\n")
		validAttr := []byte("a.go\x00merge\x00unspecified\x00")
		for _, tc := range []struct {
			name        string
			prefixOut   []byte
			toplevelOut []byte
			attrOut     []byte
		}{
			{"prefix_missing_newline", []byte("sub/"), validTop, validAttr},
			{"prefix_multiline", []byte("sub/\nextra\n"), validTop, validAttr},
			{"toplevel_missing_newline", []byte("sub/\n"), []byte("/tmp/repo"), validAttr},
			{"toplevel_relative", []byte("sub/\n"), []byte("repo\n"), validAttr},
			{"toplevel_multiline", []byte("sub/\n"), []byte("/tmp/a\n/tmp/b\n"), validAttr},
			{"not_divisible_by_3", []byte("\n"), validTop, []byte("a.go\x00merge\x00")},
			{"wrong_attribute_name", []byte("\n"), validTop, []byte("a.go\x00diff\x00unspecified\x00")},
			{"missing_requested_path", []byte("\n"), validTop, []byte("other.go\x00merge\x00unspecified\x00")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				fakeGit := func(_ context.Context, args ...string) ([]byte, error) {
					if len(args) >= 2 && args[0] == "rev-parse" {
						if args[1] == "--show-prefix" {
							return tc.prefixOut, nil
						}
						if args[1] == "--show-toplevel" {
							return tc.toplevelOut, nil
						}
					}
					return tc.attrOut, nil
				}
				if _, err := MergeAttributes(t.Context(), fakeGit, "HEAD", "", []string{"a.go"}); !errors.Is(err, ErrUnexpectedGitOutput) {
					t.Errorf("MergeAttributes(%s) = %v, want ErrUnexpectedGitOutput", tc.name, err)
				}
			})
		}
	})

	t.Run("RenamedPaths_malformed_output_rejected", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name   string
			output []byte
		}{
			{"truncated_rename", []byte("R100\x00src.go\x00")},
			{"empty_status", []byte("\x00a.go\x00")},
			{"truncated_modify", []byte("M\x00")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				fakeGit := func(context.Context, ...string) ([]byte, error) {
					return tc.output, nil
				}
				if _, err := RenamedPaths(t.Context(), fakeGit, "base", "side"); !errors.Is(err, ErrUnexpectedGitOutput) {
					t.Errorf("RenamedPaths(%s) = %v, want ErrUnexpectedGitOutput", tc.name, err)
				}
			})
		}
	})
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
