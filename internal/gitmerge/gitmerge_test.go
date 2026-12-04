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

	t.Run("clean_repo_passes", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		if err := CheckDriverConfig(t.Context(), r.GitFunc("")); err != nil {
			t.Fatalf("CheckDriverConfig on clean repo = %v, want nil", err)
		}
	})

	t.Run("empty_info_attributes_passes", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		r.WriteFile(".git/info/attributes", "")
		if err := CheckDriverConfig(t.Context(), r.GitFunc("")); err != nil {
			t.Fatalf("CheckDriverConfig with empty info/attributes = %v, want nil", err)
		}
	})

	t.Run("non_empty_info_attributes_refused", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		r.WriteFile(".git/info/attributes", "*.go merge=union\n")
		err := CheckDriverConfig(t.Context(), r.GitFunc(""))
		refusal, ok := errors.AsType[*RefusalError](err)
		if !ok || refusal.Reason != RefusalInfoAttributes {
			t.Fatalf("CheckDriverConfig = %v, want RefusalInfoAttributes", err)
		}
	})

	t.Run("directory_at_info_attributes_refused", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		if err := os.MkdirAll(filepath.Join(r.Dir, ".git", "info", "attributes"), 0o700); err != nil {
			t.Fatalf("mkdir info/attributes: %v", err)
		}
		err := CheckDriverConfig(t.Context(), r.GitFunc(""))
		refusal, ok := errors.AsType[*RefusalError](err)
		if !ok || refusal.Reason != RefusalInfoAttributes {
			t.Fatalf("CheckDriverConfig with dir at info/attributes = %v, want RefusalInfoAttributes", err)
		}
	})

	t.Run("merge_default_refused", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		r.Git("config", "merge.default", "keep")
		err := CheckDriverConfig(t.Context(), r.GitFunc(""))
		refusal, ok := errors.AsType[*RefusalError](err)
		if !ok || refusal.Reason != RefusalMergeDefault {
			t.Fatalf("CheckDriverConfig with merge.default = %v, want RefusalMergeDefault", err)
		}
	})

	t.Run("subdirectory_detects_info_attributes", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		sub := filepath.Join(r.Dir, "nested", "dir")
		if err := os.MkdirAll(sub, 0o750); err != nil {
			t.Fatalf("mkdir subdir: %v", err)
		}
		r.WriteFile(".git/info/attributes", "*.go merge=union\n")
		err := CheckDriverConfig(t.Context(), r.GitFunc(sub))
		refusal, ok := errors.AsType[*RefusalError](err)
		if !ok || refusal.Reason != RefusalInfoAttributes {
			t.Fatalf("CheckDriverConfig from subdir = %v, want RefusalInfoAttributes", err)
		}
	})

	t.Run("linked_worktree_detects_common_info_attributes", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := r.Commit("base", map[string]string{"a.txt": "a\n"})
		r.Git("update-ref", "refs/heads/main", base)
		wt := filepath.Join(filepath.Dir(r.Dir), "wt")
		r.Git("worktree", "add", "-q", "-b", "feature", wt, base)
		r.WriteFile(".git/info/attributes", "*.txt merge=union\n")
		err := CheckDriverConfig(t.Context(), r.GitFunc(wt))
		refusal, ok := errors.AsType[*RefusalError](err)
		if !ok || refusal.Reason != RefusalInfoAttributes {
			t.Fatalf("CheckDriverConfig from linked worktree = %v, want RefusalInfoAttributes", err)
		}
	})

	t.Run("nil_git_func_refused", func(t *testing.T) {
		t.Parallel()
		err := CheckDriverConfig(t.Context(), nil)
		refusal, ok := errors.AsType[*RefusalError](err)
		if !ok || refusal.Reason != RefusalGitFailed || !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("CheckDriverConfig(nil) = %v, want RefusalGitFailed wrapping ErrInvalidArgument", err)
		}
	})
}

func TestCheckMergeDrivers(t *testing.T) {
	t.Parallel()

	t.Run("default_and_explicit_text_merge_pass", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := r.Commit("base", map[string]string{
			".gitattributes": "text.go merge\n",
			"a.go":           "base\n",
			"text.go":        "base\n",
		})
		ours := r.Commit("ours", map[string]string{
			".gitattributes": "text.go merge\n",
			"a.go":           "ours\n",
			"text.go":        "ours\n",
		}, base)
		theirs := r.Commit("theirs", map[string]string{
			".gitattributes": "text.go merge\n",
			"a.go":           "theirs\n",
			"text.go":        "theirs\n",
		}, base)
		if err := CheckMergeDrivers(t.Context(), r.GitFunc(""), base, ours, theirs); err != nil {
			t.Fatalf("CheckMergeDrivers = %v, want nil", err)
		}
	})

	t.Run("custom_driver_on_single_side_change_passes", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		base := r.Commit("base", map[string]string{
			".gitattributes": "only_ours.go merge=union\n",
			"only_ours.go":   "base\n",
			"other.go":       "base\n",
		})
		ours := r.Commit("ours", map[string]string{
			".gitattributes": "only_ours.go merge=union\n",
			"only_ours.go":   "ours\n",
			"other.go":       "base\n",
		}, base)
		theirs := r.Commit("theirs", map[string]string{
			".gitattributes": "only_ours.go merge=union\n",
			"only_ours.go":   "base\n",
			"other.go":       "theirs\n",
		}, base)
		if err := CheckMergeDrivers(t.Context(), r.GitFunc(""), base, ours, theirs); err != nil {
			t.Fatalf("CheckMergeDrivers = %v, want nil", err)
		}
	})

	for _, tc := range []struct {
		name      string
		base      map[string]string
		ours      map[string]string
		theirs    map[string]string
		wantPaths []string
	}{
		{
			name: "union_driver_in_ours",
			base: map[string]string{
				".gitattributes": "main.go merge=union\n",
				"main.go":        "base\n",
			},
			ours: map[string]string{
				".gitattributes": "main.go merge=union\n",
				"main.go":        "ours\n",
			},
			theirs: map[string]string{
				".gitattributes": "main.go merge=union\n",
				"main.go":        "theirs\n",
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
			name: "union_driver_on_rename_destination",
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
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			base := r.Commit("base", tc.base)
			ours := r.Commit("ours", tc.ours, base)
			theirs := r.Commit("theirs", tc.theirs, base)
			err := CheckMergeDrivers(t.Context(), r.GitFunc(""), base, ours, theirs)
			refusal, ok := errors.AsType[*RefusalError](err)
			if !ok || refusal.Reason != RefusalMergeDriver {
				t.Fatalf("CheckMergeDrivers = %v, want RefusalMergeDriver", err)
			}
			if !slices.Equal(refusal.Paths, tc.wantPaths) {
				t.Errorf("Paths = %v, want %v", refusal.Paths, tc.wantPaths)
			}
		})
	}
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
	r.Git("config", "filter.marker.clean", "sh "+script+" "+marker)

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
		if !isObjectID(res.Tree) {
			t.Errorf("Tree = %q, want valid object ID", res.Tree)
		}
		if len(res.Conflicts) != 0 {
			t.Errorf("Conflicts = %v, want empty", res.Conflicts)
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
		if !isObjectID(res.Tree) {
			t.Errorf("Tree = %q, want valid object ID", res.Tree)
		}
		stages := res.Conflicts["a.txt"]
		if len(stages) != 3 {
			t.Fatalf("Conflicts[a.txt] = %+v, want 3 stages", stages)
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
}

func TestHelpers(t *testing.T) {
	t.Parallel()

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
		got, err := ParseStageEntries([][]byte{
			[]byte("100644 " + oid + " 2\tfile.go"),
			[]byte("100755 " + oid + " 3\tfile.go"),
		})
		if err != nil {
			t.Fatalf("ParseStageEntries = %v", err)
		}
		want := map[string][]StageEntry{
			"file.go": {
				{Mode: "100644", OID: oid, Stage: 2},
				{Mode: "100755", OID: oid, Stage: 3},
			},
		}
		if !maps.EqualFunc(got, want, slices.Equal) {
			t.Errorf("ParseStageEntries = %+v, want %+v", got, want)
		}
		for _, bad := range [][]byte{
			[]byte("no-tab-here"),
			[]byte("100644 " + oid + " 2\t"),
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
}
