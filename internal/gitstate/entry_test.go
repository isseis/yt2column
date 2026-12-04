//go:build test

package gitstate

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func entryDigest(t *testing.T, name string) (string, Entry) {
	t.Helper()
	h := sha256.New()
	entry, err := WriteEntry(h, name)
	if err != nil {
		t.Fatalf("WriteEntry(%q) = %v", name, err)
	}
	return hex.EncodeToString(h.Sum(nil)), entry
}

// TestDirsPathMatchesGitPath verifies that Dirs.Path agrees with
// `git rev-parse --git-path` (with all GIT_* variables removed) for all five
// info files in both a main repository and a linked worktree.
func TestDirsPathMatchesGitPath(t *testing.T) {
	t.Parallel()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	mkdir(t, home)
	mainDir := filepath.Join(root, "main")
	mkdir(t, mainDir)
	runGit(t, mainDir, home, "init", "-q", "--template=", "-b", "main")
	runGit(t, mainDir, home, "config", "user.name", "Test")
	runGit(t, mainDir, home, "config", "user.email", "test@example.com")
	runGit(t, mainDir, home, "config", "commit.gpgSign", "false")
	writeFile(t, filepath.Join(mainDir, "a.txt"), "hello\n")
	runGit(t, mainDir, home, "add", "a.txt")
	runGit(t, mainDir, home, "commit", "--no-verify", "-q", "-m", "init")

	linkedDir := filepath.Join(root, "linked")
	runGit(t, mainDir, home, "worktree", "add", "-q", "-b", "wt", linkedDir)

	gitPathNames := map[InfoFile]string{
		InfoExclude:        "info/exclude",
		InfoAttributes:     "info/attributes",
		InfoSparseCheckout: "info/sparse-checkout",
		InfoGrafts:         "info/grafts",
		InfoShallow:        "shallow",
	}
	if len(InfoFiles()) != len(gitPathNames) {
		t.Fatalf("InfoFiles() has %d entries, test map has %d", len(InfoFiles()), len(gitPathNames))
	}

	for _, repo := range []struct {
		name string
		dir  string
	}{
		{"main_repo", mainDir},
		{"linked_worktree", linkedDir},
	} {
		t.Run(repo.name, func(t *testing.T) {
			t.Parallel()
			dirs, err := Locate(repo.dir)
			if err != nil {
				t.Fatalf("Locate(%q) = %v", repo.dir, err)
			}
			seen := map[InfoFile]struct{}{}
			for _, f := range InfoFiles() {
				gitName, ok := gitPathNames[f]
				if !ok {
					t.Fatalf("unexpected InfoFile %v from InfoFiles()", f)
				}
				seen[f] = struct{}{}
				got, err := dirs.Path(f)
				if err != nil {
					t.Fatalf("Path(%v) = %v", f, err)
				}
				gitRel := runGit(t, repo.dir, home, "rev-parse", "--git-path", gitName)
				want := gitRel
				if !filepath.IsAbs(want) {
					want = filepath.Join(repo.dir, gitRel)
				}
				want = filepath.Clean(want)
				if filepath.Clean(got) != want {
					t.Errorf("Path(%v) = %q, git rev-parse --git-path %s = %q", f, got, gitName, want)
				}
			}
			if len(seen) != len(gitPathNames) {
				t.Errorf("InfoFiles() covered %d distinct files, want %d", len(seen), len(gitPathNames))
			}
		})
	}

	t.Run("rejects_zero_dirs_and_unknown_info_file", func(t *testing.T) {
		t.Parallel()
		if _, err := (Dirs{}).Path(InfoExclude); !errors.Is(err, ErrRead) {
			t.Errorf("zero Dirs.Path = %v, want ErrRead", err)
		}
		if _, _, err := InfoDigest(Dirs{}); !errors.Is(err, ErrRead) {
			t.Errorf("InfoDigest(zero) = %v, want ErrRead", err)
		}
		dirs, err := Locate(mainDir)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []InfoFile{0, InfoFile(99)} {
			if _, err := dirs.Path(bad); !errors.Is(err, ErrRead) {
				t.Errorf("Path(%d) = %v, want ErrRead", bad, err)
			}
		}
	})
}

// TestInfoDigestDetectsAllFiveFiles verifies that InfoDigest returns five
// entries in InfoFiles order and changes when any of the five files changes
// (including sparse-checkout in the per-worktree git dir of a linked worktree).
func TestInfoDigestDetectsAllFiveFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	common := filepath.Join(root, "main", ".git")
	gitDir := filepath.Join(common, "worktrees", "wt")
	writeFile(t, filepath.Join(gitDir, "commondir"), "../..\n")
	writeFile(t, filepath.Join(root, "wt", ".git"), "gitdir: "+gitDir+"\n")

	dirs, err := Locate(filepath.Join(root, "wt"))
	if err != nil {
		t.Fatal(err)
	}
	wantPaths := []string{
		filepath.Join(common, "info", "exclude"),
		filepath.Join(common, "info", "attributes"),
		filepath.Join(gitDir, "info", "sparse-checkout"),
		filepath.Join(common, "info", "grafts"),
		filepath.Join(common, "shallow"),
	}
	base, entries, err := InfoDigest(dirs)
	if err != nil {
		t.Fatalf("InfoDigest = %v", err)
	}
	if len(entries) != len(wantPaths) {
		t.Fatalf("len(entries) = %d, want %d", len(entries), len(wantPaths))
	}
	for i, e := range entries {
		if e.isLink || e.resolved != KindAbsent {
			t.Errorf("entries[%d] = %+v, want absent non-link", i, e)
		}
	}

	for i, p := range wantPaths {
		writeFile(t, p, "entry\n")
		after, afterEntries, err := InfoDigest(dirs)
		if err != nil {
			t.Fatalf("InfoDigest after writing %s = %v", p, err)
		}
		if after == base {
			t.Errorf("InfoDigest did not change after writing %s", p)
		}
		if afterEntries[i].isLink || afterEntries[i].resolved != KindRegular {
			t.Errorf("entries[%d] = %+v, want regular non-link", i, afterEntries[i])
		}
		base = after
	}
}

// TestWriteEntry covers every row of the entry record specification: absence
// (ENOENT and ENOTDIR), regular files (content, permissions, mtime-invariance),
// directories, symlinks (target text, target content, target permissions,
// unresolved ENOENT/ELOOP/ENOTDIR), FIFOs (non-blocking), and unreadable paths.
func TestWriteEntry(t *testing.T) {
	t.Parallel()

	t.Run("absent_and_enotdir_match_and_change_on_create", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "blocker"), "x")
		absentDig, absentEntry := entryDigest(t, filepath.Join(dir, "missing"))
		enotdirDig, enotdirEntry := entryDigest(t, filepath.Join(dir, "blocker", "child"))
		if !entryIs(absentEntry, false, KindAbsent) || !entryIs(enotdirEntry, false, KindAbsent) {
			t.Errorf("entries = %+v, %+v; want KindAbsent", absentEntry, enotdirEntry)
		}
		if absentDig != enotdirDig {
			t.Errorf("absent %s != enotdir %s", absentDig, enotdirDig)
		}
		writeFile(t, filepath.Join(dir, "missing"), "data")
		createdDig, createdEntry := entryDigest(t, filepath.Join(dir, "missing"))
		if !entryIs(createdEntry, false, KindRegular) {
			t.Errorf("created entry = %+v, want KindRegular", createdEntry)
		}
		if createdDig == absentDig {
			t.Error("creating file did not change digest")
		}
	})

	t.Run("regular_content_perm_and_mtime", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		p := filepath.Join(dir, "file")
		writeFile(t, p, "same")
		base, entry := entryDigest(t, p)
		if !entryIs(entry, false, KindRegular) {
			t.Fatalf("entry = %+v, want KindRegular", entry)
		}
		// Changing only mtime must not change the record.
		later := time.Now().Add(2 * time.Hour)
		if err := os.Chtimes(p, later, later); err != nil {
			t.Fatal(err)
		}
		if afterMtime, _ := entryDigest(t, p); afterMtime != base {
			t.Error("mtime-only change altered digest")
		}
		// Changing permission bits must change the record.
		chmodForTest(t, p, 0o700)
		afterPerm, _ := entryDigest(t, p)
		if afterPerm == base {
			t.Error("permission change did not alter digest")
		}
		// Changing content must change the record.
		writeFile(t, p, "different")
		if afterContent, _ := entryDigest(t, p); afterContent == base || afterContent == afterPerm {
			t.Error("content change did not alter digest")
		}
	})

	t.Run("regular_vs_symlink_same_content_and_link_retarget", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "a"), "identical")
		writeFile(t, filepath.Join(dir, "b"), "identical")
		p := filepath.Join(dir, "subject")
		writeFile(t, p, "identical")
		regDig, _ := entryDigest(t, p)

		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		symlink(t, "a", p)
		linkADig, linkAEntry := entryDigest(t, p)
		if !entryIs(linkAEntry, true, KindRegular) {
			t.Fatalf("entry = %+v, want link to regular", linkAEntry)
		}
		if linkADig == regDig {
			t.Error("replacing regular file with symlink of same content did not alter digest")
		}

		// Retargeting symlink to another file with identical content and perm.
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		symlink(t, "b", p)
		linkBDig, _ := entryDigest(t, p)
		if linkBDig == linkADig {
			t.Error("retargeting symlink to same-content file did not alter digest")
		}

		// Changing target's permission bits without changing link or content.
		chmodForTest(t, filepath.Join(dir, "b"), 0o700)
		linkBPermDig, _ := entryDigest(t, p)
		if linkBPermDig == linkBDig {
			t.Error("changing symlink target permission bits did not alter digest")
		}

		// Changing target's content without changing link.
		writeFile(t, filepath.Join(dir, "b"), "updated")
		linkBContentDig, _ := entryDigest(t, p)
		if linkBContentDig == linkBPermDig {
			t.Error("changing symlink target content did not alter digest")
		}
	})

	t.Run("directory_perm_not_contents", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		sub := filepath.Join(dir, "sub")
		mkdir(t, sub)
		base, entry := entryDigest(t, sub)
		if !entryIs(entry, false, KindDirectory) {
			t.Fatalf("entry = %+v, want KindDirectory", entry)
		}
		writeFile(t, filepath.Join(sub, "child"), "x")
		if withChild, _ := entryDigest(t, sub); withChild != base {
			t.Error("WriteEntry walked directory contents")
		}
		chmodForTest(t, sub, 0o755)
		if afterPerm, _ := entryDigest(t, sub); afterPerm == base {
			t.Error("directory permission change did not alter digest")
		}
	})

	t.Run("symlink_to_directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		target := filepath.Join(dir, "target")
		mkdir(t, target)
		link := filepath.Join(dir, "link")
		symlink(t, target, link)
		base, entry := entryDigest(t, link)
		if !entryIs(entry, true, KindDirectory) {
			t.Fatalf("entry = %+v, want link to directory", entry)
		}
		chmodForTest(t, target, 0o755)
		if after, _ := entryDigest(t, link); after == base {
			t.Error("target directory permission change did not alter link digest")
		}
	})

	t.Run("unresolved_symlinks", func(t *testing.T) {
		t.Parallel()
		runUnresolvedSymlinkCases(t, "link", func(t *testing.T, link string) string {
			d, e := entryDigest(t, link)
			if !entryIs(e, true, KindUnresolved) {
				t.Fatalf("entry = %+v, want unresolved link", e)
			}
			return d
		})
	})

	t.Run("fifo_and_link_to_fifo_do_not_block", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		p := filepath.Join(dir, "item")
		writeFile(t, p, "")
		regDig, _ := entryDigest(t, p)
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
		mkfifo(t, p)
		link := filepath.Join(dir, "link")
		symlink(t, p, link)

		type result struct {
			fifoDig   string
			fifoEntry Entry
			linkDig   string
			linkEntry Entry
			err       error
		}
		done := make(chan result, 1)
		go func() {
			h1 := sha256.New()
			e1, err := WriteEntry(h1, p)
			if err != nil {
				done <- result{err: err}
				return
			}
			h2 := sha256.New()
			e2, err := WriteEntry(h2, link)
			if err != nil {
				done <- result{err: err}
				return
			}
			done <- result{
				fifoDig:   hex.EncodeToString(h1.Sum(nil)),
				fifoEntry: e1,
				linkDig:   hex.EncodeToString(h2.Sum(nil)),
				linkEntry: e2,
			}
		}()
		select {
		case res := <-done:
			if res.err != nil {
				t.Fatalf("WriteEntry on FIFO = %v", res.err)
			}
			if !entryIs(res.fifoEntry, false, KindOther) {
				t.Errorf("fifo entry = %+v, want KindOther", res.fifoEntry)
			}
			if res.fifoDig == regDig {
				t.Error("replacing empty regular file with FIFO did not alter digest")
			}
			if !entryIs(res.linkEntry, true, KindOther) {
				t.Errorf("link-to-fifo entry = %+v, want link KindOther", res.linkEntry)
			}
			if res.linkDig == res.fifoDig {
				t.Error("link to FIFO matched direct FIFO digest")
			}
			chmodForTest(t, p, 0o644)
			afterPermDig, _ := entryDigest(t, p)
			if afterPermDig == res.fifoDig {
				t.Error("changing FIFO permission bits did not alter digest")
			}
			afterPermLinkDig, _ := entryDigest(t, link)
			if afterPermLinkDig == res.linkDig {
				t.Error("changing linked FIFO permission bits did not alter link digest")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("WriteEntry blocked on a FIFO")
		}
	})

	t.Run("unreadable_returns_err_read_and_writes_nothing", func(t *testing.T) {
		t.Parallel()
		requireNonRoot(t)
		emptyHash := hex.EncodeToString(sha256.New().Sum(nil))
		for _, tc := range []struct {
			name  string
			setup func(t *testing.T, dir string) string
		}{
			{
				name: "unreadable_regular_file",
				setup: func(t *testing.T, dir string) string {
					p := filepath.Join(dir, "secret")
					writeFile(t, p, "x")
					chmodForTest(t, p, 0o000)
					return p
				},
			},
			{
				name: "path_in_unreadable_dir",
				setup: func(t *testing.T, dir string) string {
					sub := filepath.Join(dir, "locked")
					p := filepath.Join(sub, "file")
					writeFile(t, p, "x")
					chmodForTest(t, sub, 0o000)
					return p
				},
			},
			{
				name: "symlink_to_unreadable_file",
				setup: func(t *testing.T, dir string) string {
					target := filepath.Join(dir, "secret")
					writeFile(t, target, "x")
					chmodForTest(t, target, 0o000)
					link := filepath.Join(dir, "link")
					symlink(t, target, link)
					return link
				},
			},
			{
				name: "symlink_through_unreadable_dir",
				setup: func(t *testing.T, dir string) string {
					sub := filepath.Join(dir, "locked")
					target := filepath.Join(sub, "file")
					writeFile(t, target, "x")
					chmodForTest(t, sub, 0o000)
					link := filepath.Join(dir, "link")
					symlink(t, target, link)
					return link
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				p := tc.setup(t, t.TempDir())
				h := sha256.New()
				if _, err := WriteEntry(h, p); !errors.Is(err, ErrRead) {
					t.Errorf("WriteEntry = %v, want ErrRead", err)
				}
				if got := hex.EncodeToString(h.Sum(nil)); got != emptyHash {
					t.Errorf("WriteEntry wrote bytes to hash on error")
				}
			})
		}
	})
}

// runUnresolvedSymlinkCases runs the three unresolved symlink kinds (dangling,
// loop, ENOTDIR) against digestFn and verifies that changing the target text
// alters the returned digest.
func runUnresolvedSymlinkCases(t *testing.T, linkName string, digestFn func(t *testing.T, link string) string) {
	t.Helper()
	for _, tc := range []struct {
		name    string
		target1 string
		target2 string
	}{
		{"dangling", "missing1", "missing2"},
		{"loop", "loopA", "loopB"},
		{"enotdir", "file/sub1", "file/sub2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			sub := t.TempDir()
			writeFile(t, filepath.Join(sub, "file"), "x")
			symlink(t, "loopB", filepath.Join(sub, "loopA"))
			symlink(t, "loopA", filepath.Join(sub, "loopB"))
			link := filepath.Join(sub, linkName)
			symlink(t, tc.target1, link)
			d1 := digestFn(t, link)
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			symlink(t, tc.target2, link)
			d2 := digestFn(t, link)
			if d1 == d2 {
				t.Errorf("changing unresolved symlink target (%q -> %q) did not alter digest", tc.target1, tc.target2)
			}
		})
	}
}

func dirDigestNoFollowHex(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
	if err := DirDigest(h, root, false); err != nil {
		t.Fatalf("DirDigest(%q, false) = %v", root, err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestDirDigestAndHooksDigest covers root absence/ENOTDIR, root symlinks
// (followRoot true vs false, dangling/loop/ENOTDIR), directory mutations,
// non-following of symlinks below the root, and unreadable directories/files.
func TestDirDigestAndHooksDigest(t *testing.T) {
	t.Parallel()

	t.Run("absent_and_enotdir_root", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, "file"), "x")
		dAbsent, err := HooksDigest(filepath.Join(dir, "missing"))
		if err != nil {
			t.Fatalf("HooksDigest(missing) = %v", err)
		}
		dEnotdir, err := HooksDigest(filepath.Join(dir, "file", "hooks"))
		if err != nil {
			t.Fatalf("HooksDigest(enotdir) = %v", err)
		}
		if dAbsent != dEnotdir {
			t.Errorf("absent %s != enotdir %s", dAbsent, dEnotdir)
		}
	})

	t.Run("root_symlink_follow_vs_no_follow", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name   string
			suffix string
		}{
			{"plain", ""},
			{"trailing_slash", "/"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				dir := t.TempDir()
				realA := filepath.Join(dir, "realA")
				realB := filepath.Join(dir, "realB")
				writeFile(t, filepath.Join(realA, "pre-commit"), "exit 0\n")
				writeFile(t, filepath.Join(realB, "pre-commit"), "exit 0\n")
				link := filepath.Join(dir, "hooks")
				symlink(t, realA, link)
				root := link + tc.suffix

				followBefore, err := HooksDigest(root)
				if err != nil {
					t.Fatalf("HooksDigest(%q) = %v", root, err)
				}
				if tc.suffix != "" {
					plainBefore, err := HooksDigest(link)
					if err != nil {
						t.Fatalf("HooksDigest(%q) = %v", link, err)
					}
					if followBefore != plainBefore {
						t.Errorf("HooksDigest(%q) != HooksDigest(%q)", root, link)
					}
				}
				noFollowBefore := dirDigestNoFollowHex(t, root)

				// Adding a file inside the target directory must change HooksDigest
				// (followRoot=true) and must NOT change DirDigest(..., false).
				writeFile(t, filepath.Join(realA, "pre-push"), "exit 0\n")
				followAfterAdd, err := HooksDigest(root)
				if err != nil {
					t.Fatal(err)
				}
				if followAfterAdd == followBefore {
					t.Error("HooksDigest did not detect file added inside symlinked root")
				}
				if noFollowAfterAdd := dirDigestNoFollowHex(t, root); noFollowAfterAdd != noFollowBefore {
					t.Error("DirDigest(followRoot=false) followed symlinked root")
				}

				// Retargeting the root symlink to another directory with identical
				// files must change both follow and no-follow digests.
				if err := os.Remove(filepath.Join(realA, "pre-push")); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(link); err != nil {
					t.Fatal(err)
				}
				symlink(t, realB, link)
				followRetarget, err := HooksDigest(root)
				if err != nil {
					t.Fatal(err)
				}
				if followRetarget == followBefore {
					t.Error("retargeting root symlink did not change HooksDigest")
				}
				if noFollowRetarget := dirDigestNoFollowHex(t, root); noFollowRetarget == noFollowBefore {
					t.Error("retargeting root symlink did not change DirDigest(followRoot=false)")
				}
			})
		}
	})

	t.Run("root_symlink_unresolved", func(t *testing.T) {
		t.Parallel()
		runUnresolvedSymlinkCases(t, "hooks", func(t *testing.T, link string) string {
			d, err := HooksDigest(link)
			if err != nil {
				t.Fatalf("HooksDigest(%q) = %v", link, err)
			}
			return d
		})
	})

	t.Run("entries_and_child_symlink_not_followed", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		hooks := filepath.Join(dir, "hooks")
		mkdir(t, hooks)
		outsideDir := filepath.Join(dir, "outside")
		mkdir(t, outsideDir)
		outsideFile := filepath.Join(dir, "script.sh")
		writeFile(t, outsideFile, "#!/bin/sh\n")
		symlink(t, outsideDir, filepath.Join(hooks, "dir-link"))
		symlink(t, outsideFile, filepath.Join(hooks, "pre-commit"))

		base, err := HooksDigest(hooks)
		if err != nil {
			t.Fatal(err)
		}
		// A symlink to a directory below root is not walked.
		writeFile(t, filepath.Join(outsideDir, "extra"), "x")
		if after, err := HooksDigest(hooks); err != nil || after != base {
			t.Errorf("HooksDigest followed child dir symlink: err=%v, changed=%v", err, after != base)
		}
		// Changing permission bits of a linked hook file changes the digest.
		chmodForTest(t, outsideFile, 0o700)
		afterPerm, err := HooksDigest(hooks)
		if err != nil {
			t.Fatal(err)
		}
		if afterPerm == base {
			t.Error("changing linked hook file permission bits did not alter HooksDigest")
		}
		// Adding and removing a file changes the digest.
		added := filepath.Join(hooks, "post-commit")
		writeFile(t, added, "exit 0\n")
		afterAdd, err := HooksDigest(hooks)
		if err != nil {
			t.Fatal(err)
		}
		if afterAdd == afterPerm {
			t.Error("adding file did not alter HooksDigest")
		}
		if err := os.Remove(added); err != nil {
			t.Fatal(err)
		}
		afterRemove, err := HooksDigest(hooks)
		if err != nil {
			t.Fatal(err)
		}
		if afterRemove != afterPerm {
			t.Error("removing added file did not restore HooksDigest")
		}
		// Nested subdirectory files are walked and alter the digest.
		nested := filepath.Join(hooks, "sub", "nested-hook")
		writeFile(t, nested, "exit 0\n")
		afterNested, err := HooksDigest(hooks)
		if err != nil {
			t.Fatal(err)
		}
		if afterNested == afterRemove {
			t.Error("adding file inside nested subdirectory did not alter HooksDigest")
		}
	})

	t.Run("non_directory_roots", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		file := filepath.Join(dir, "MERGE_HEAD")
		writeFile(t, file, "deadbeef\n")
		link := filepath.Join(dir, "MERGE_HEAD_LINK")
		symlink(t, file, link)

		dFile := dirDigestNoFollowHex(t, file)
		dLink := dirDigestNoFollowHex(t, link)
		if dFile == dLink {
			t.Error("regular file root and symlink-to-file root produced identical digests")
		}
		writeFile(t, file, "cafebabe\n")
		if after := dirDigestNoFollowHex(t, file); after == dFile {
			t.Error("editing regular file root did not alter DirDigest")
		}
		if after := dirDigestNoFollowHex(t, link); after == dLink {
			t.Error("editing symlink-to-file root target did not alter DirDigest")
		}
	})

	t.Run("symlink_parent_with_dotdot_root", func(t *testing.T) {
		t.Parallel()
		// A root path like work/link/../hooks where work/link -> other/sub
		// physically names other/hooks, while lexical cleaning yields work/hooks.
		dir := t.TempDir()
		mkdir(t, filepath.Join(dir, "work", "hooks"))
		mkdir(t, filepath.Join(dir, "other", "sub"))
		realHook := filepath.Join(dir, "other", "hooks", "pre-commit")
		writeFile(t, realHook, "exit 0\n")
		symlink(t, filepath.Join(dir, "other", "sub"), filepath.Join(dir, "work", "link"))

		root := filepath.Join(dir, "work", "link") + "/../hooks"
		before, err := HooksDigest(root)
		if err != nil {
			t.Fatalf("HooksDigest(%q) = %v", root, err)
		}
		writeFile(t, realHook, "exit 1\n")
		after, err := HooksDigest(root)
		if err != nil {
			t.Fatalf("HooksDigest(%q) after edit = %v", root, err)
		}
		if after == before {
			t.Error("HooksDigest missed change in physical directory reached via symlink/..")
		}
	})

	t.Run("consecutive_calls_on_shared_hash_do_not_collide", func(t *testing.T) {
		t.Parallel()
		// State A: dir1 contains empty subdir "dir2"; dir2 contains file "z".
		// State B: dir1 is empty; dir2 contains empty subdir "dir2" and file "z".
		// Both must produce distinct hashes when DirDigest is called twice on one hash.Hash.
		build := func(t *testing.T, stateA bool) string {
			t.Helper()
			root := t.TempDir()
			d1 := filepath.Join(root, "dir1")
			d2 := filepath.Join(root, "dir2")
			mkdir(t, d1)
			mkdir(t, d2)
			if stateA {
				mkdir(t, filepath.Join(d1, "dir2"))
			} else {
				mkdir(t, filepath.Join(d2, "dir2"))
			}
			writeFile(t, filepath.Join(d2, "z"), "payload")
			h := sha256.New()
			WriteField(h, "dir1")
			if err := DirDigest(h, d1, false); err != nil {
				t.Fatal(err)
			}
			WriteField(h, "dir2")
			if err := DirDigest(h, d2, false); err != nil {
				t.Fatal(err)
			}
			return hex.EncodeToString(h.Sum(nil))
		}
		if build(t, true) == build(t, false) {
			t.Error("consecutive DirDigest calls on shared hash.Hash collided across directory boundary")
		}
	})

	t.Run("unreadable_directories_and_files_return_err_read", func(t *testing.T) {
		t.Parallel()
		requireNonRoot(t)
		emptyHash := hex.EncodeToString(sha256.New().Sum(nil))
		for _, tc := range []struct {
			name  string
			setup func(t *testing.T, dir string) string
		}{
			{
				name: "unreadable_root_dir",
				setup: func(t *testing.T, dir string) string {
					root := filepath.Join(dir, "hooks")
					mkdir(t, root)
					chmodForTest(t, root, 0o000)
					return root
				},
			},
			{
				name: "unreadable_subdir",
				setup: func(t *testing.T, dir string) string {
					root := filepath.Join(dir, "hooks")
					sub := filepath.Join(root, "sub")
					mkdir(t, sub)
					chmodForTest(t, sub, 0o000)
					return root
				},
			},
			{
				name: "unreadable_file_in_dir",
				setup: func(t *testing.T, dir string) string {
					root := filepath.Join(dir, "hooks")
					f := filepath.Join(root, "pre-commit")
					writeFile(t, f, "exit 0\n")
					chmodForTest(t, f, 0o000)
					return root
				},
			},
			{
				name: "symlink_root_to_unreadable_dir",
				setup: func(t *testing.T, dir string) string {
					target := filepath.Join(dir, "real-hooks")
					mkdir(t, target)
					chmodForTest(t, target, 0o000)
					link := filepath.Join(dir, "hooks")
					symlink(t, target, link)
					return link
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				root := tc.setup(t, t.TempDir())
				h := sha256.New()
				if err := DirDigest(h, root, true); !errors.Is(err, ErrRead) {
					t.Errorf("DirDigest = %v, want ErrRead", err)
				}
				if got := hex.EncodeToString(h.Sum(nil)); got != emptyHash {
					t.Error("DirDigest wrote bytes to caller hash on error")
				}
				if _, err := HooksDigest(root); !errors.Is(err, ErrRead) {
					t.Errorf("HooksDigest = %v, want ErrRead", err)
				}
			})
		}
	})
}

// entryIs reports whether e is what the caller expects, through the accessors
// a caller outside the package reads it by.
func entryIs(e Entry, isLink bool, kind Kind) bool {
	return e.IsLink() == isLink && e.Resolved() == kind
}
