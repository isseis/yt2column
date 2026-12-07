//go:build test

package gitstate

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestLocate: the git directories are found from the .git and commondir
// files; the join with the top is not cleaned, a relative commondir is.
func TestLocate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		// setup builds the work tree under root and returns its top.
		setup                  func(t *testing.T, root string) string
		wantGitDir, wantCommon func(root string) string
	}{
		{
			name: "git_directory",
			setup: func(t *testing.T, root string) string {
				mkdir(t, root+"/w/.git")
				return root + "/w"
			},
			wantGitDir: func(root string) string { return root + "/w/.git" },
			wantCommon: func(root string) string { return root + "/w/.git" },
		},
		{
			name: "linked_worktree_absolute_gitdir_relative_commondir",
			setup: func(t *testing.T, root string) string {
				writeFile(t, root+"/main/.git/worktrees/w/commondir", "../..\n")
				writeFile(t, root+"/w/.git", "gitdir: "+root+"/main/.git/worktrees/w\n")
				return root + "/w"
			},
			wantGitDir: func(root string) string { return root + "/main/.git/worktrees/w" },
			wantCommon: func(root string) string { return root + "/main/.git" },
		},
		{
			// A relative gitdir is joined with the top and left uncleaned.
			name: "relative_gitdir_absolute_commondir",
			setup: func(t *testing.T, root string) string {
				writeFile(t, root+"/main/.git/worktrees/w/commondir", root+"/main/.git\n")
				writeFile(t, root+"/w/.git", "gitdir: ../main/.git/worktrees/w")
				return root + "/w"
			},
			wantGitDir: func(root string) string { return root + "/w/../main/.git/worktrees/w" },
			wantCommon: func(root string) string { return root + "/main/.git" },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			dirs, err := Locate(tc.setup(t, root))
			if err != nil {
				t.Fatalf("Locate = %v", err)
			}
			if got, want := dirs.GitDir(), tc.wantGitDir(root); got != want {
				t.Errorf("GitDir = %q, want %q", got, want)
			}
			if got, want := dirs.CommonDir(), tc.wantCommon(root); got != want {
				t.Errorf("CommonDir = %q, want %q", got, want)
			}
		})
	}
}

// TestLocateCurrentDir: with the top ".", the paths are the names themselves,
// as fixprguard opens them when it runs in the work tree.
func TestLocateCurrentDir(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root+"/main/.git/worktrees/w/commondir", "../..\n")
	writeFile(t, root+"/w/.git", "gitdir: ../main/.git/worktrees/w\n")
	t.Chdir(root + "/w")
	dirs, err := Locate(".")
	if err != nil {
		t.Fatalf("Locate = %v", err)
	}
	if got, want := dirs.GitDir(), "../main/.git/worktrees/w"; got != want {
		t.Errorf("GitDir = %q, want %q", got, want)
	}
	if got, want := dirs.CommonDir(), "../main/.git"; got != want {
		t.Errorf("CommonDir = %q, want %q", got, want)
	}
}

// TestLocateReasons: each rule Locate checks fails with its own reason.
func TestLocateReasons(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, top string)
		want  LocateReason
	}{
		{"no_git", func(*testing.T, string) {}, LocateNotTop},
		{"git_file_too_large", func(t *testing.T, top string) {
			writeFile(t, top+"/.git", "gitdir: /x"+strings.Repeat("x", maxGitFileBytes))
		}, LocateReadGitFile},
		{"git_file_without_prefix", func(t *testing.T, top string) {
			writeFile(t, top+"/.git", "gitdir:/x\n")
		}, LocateGitFileShape},
		{"git_file_empty_target", func(t *testing.T, top string) {
			writeFile(t, top+"/.git", "gitdir: \n")
		}, LocateGitFileShape},
		{"git_file_two_lines", func(t *testing.T, top string) {
			writeFile(t, top+"/.git", "gitdir: /x\n/y\n")
		}, LocateGitFileShape},
		{"git_is_a_link", func(t *testing.T, top string) {
			mkdir(t, top+"/real")
			if err := os.Symlink("real", top+"/.git"); err != nil {
				t.Fatal(err)
			}
		}, LocateGitNotDirOrFile},
		{"commondir_is_a_directory", func(t *testing.T, top string) {
			mkdir(t, top+"/.git/commondir")
		}, LocateReadCommondir},
		{"commondir_empty", func(t *testing.T, top string) {
			writeFile(t, top+"/.git/commondir", "\n")
		}, LocateCommondirShape},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			top := t.TempDir()
			tc.setup(t, top)
			_, err := Locate(top)
			if !errors.Is(err, ErrLocate) {
				t.Fatalf("Locate = %v, want ErrLocate", err)
			}
			if le, ok := errors.AsType[*LocateError](err); !ok || le.Reason != tc.want {
				t.Errorf("Locate = %v, want reason %v", err, tc.want)
			}
		})
	}
}

// TestLocationsDigestRejectsZeroDirs: only Locate makes a usable Dirs.
func TestLocationsDigestRejectsZeroDirs(t *testing.T) {
	t.Parallel()
	if _, err := LocationsDigest(Dirs{}); !errors.Is(err, ErrRead) {
		t.Errorf("LocationsDigest(Dirs{}) = %v, want ErrRead", err)
	}
}

// TestOpsDigestRejectsZeroDirs: OpsDigest, like the other readers of a
// Dirs, refuses the zero value instead of reading the current directory.
func TestOpsDigestRejectsZeroDirs(t *testing.T) {
	t.Parallel()
	if _, err := OpsDigest(Dirs{}); !errors.Is(err, ErrRead) {
		t.Errorf("OpsDigest(Dirs{}) = %v, want ErrRead", err)
	}
}

// TestOpenRegular: a FIFO is refused without waiting, a link is refused
// unless followed, and a missing file keeps the OS's error.
func TestOpenRegular(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/file", "x")
	if err := os.Symlink("file", dir+"/link"); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(dir+"/fifo", 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		f, err := OpenRegular(dir+"/fifo", true)
		if err == nil {
			_ = f.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrNotRegular) {
			t.Errorf("OpenRegular(FIFO) = %v, want ErrNotRegular", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OpenRegular blocked on a FIFO")
	}
	if _, err := OpenRegular(dir+"/link", false); !errors.Is(err, syscall.ELOOP) {
		t.Errorf("OpenRegular(link, false) = %v, want ELOOP", err)
	}
	f, err := OpenRegular(dir+"/link", true)
	if err != nil {
		t.Fatalf("OpenRegular(link, true) = %v", err)
	}
	_ = f.Close()
	if _, err := OpenRegular(dir+"/missing", true); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("OpenRegular(missing) = %v, want fs.ErrNotExist", err)
	}
}
