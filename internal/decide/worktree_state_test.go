//go:build test

package decide

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/gitstate"
)

// stateIgnore is the fixture's .gitignore: everything below .claude/ and
// lib/, build/, deep/, the top-level .agents/, and three top-level
// instruction files, so the watched cases add files git ignores.
const stateIgnore = "/.claude/*\n/.agents/\n/build/\n/lib/\n/deep/\n/AGENTS.md\n/AGENT.md\n/GEMINI.md\n"

// newStateFixture is a repository on main with two tracked files and the
// .gitignore above, committed once.
func newStateFixture(t *testing.T) *repoFixture {
	t.Helper()
	f := newRepoFixture(t)
	f.write(".gitignore", []byte(stateIgnore))
	f.write("a.txt", []byte("a\n"))
	f.write("sub/b.txt", []byte("b\n"))
	f.commit("init")
	return f
}

// addLinkedWorktree adds a linked worktree on a new branch wt and returns
// its directory.
func addLinkedWorktree(f *repoFixture) string {
	f.t.Helper()
	wt := filepath.Join(filepath.Dir(f.dir), "wt")
	f.git("worktree", "add", "-q", "-b", "wt", wt)
	return wt
}

// TestWorktreeStateOutput: the eleven lines in order and form, the same on a
// second call, and an index part unchanged when git status rewrites the
// index's stat data.
func TestWorktreeStateOutput(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	first := f.state() // parseStateLines checks the order and the form
	if second := f.state(); !maps.Equal(first, second) {
		t.Fatalf("second call changed %v", changedParts(first, second))
	}
	// Touch a tracked file so the session's git status refreshes the stat
	// data and rewrites the index; the entries and the tree stay the same.
	indexPath := f.path(".git/index")
	before, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(f.path("a.txt"), later, later); err != nil {
		t.Fatal(err)
	}
	f.git("status", "--porcelain")
	after, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) == string(after) {
		t.Fatal("git status did not rewrite the index; the case tests nothing")
	}
	if got := f.state(); got["index"] != first["index"] {
		t.Errorf("index changed after git status rewrote the stat data: %v", changedParts(first, got))
	}
}

// TestWorktreeStateRejectsArguments: any argument fails before anything is
// measured.
func TestWorktreeStateRejectsArguments(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	r := f.runState(f.dir, defaultStateConfig(), "extra")
	if r.code != exitFail || !errors.Is(r.err, errUsage) || r.stdout != "" {
		t.Fatalf("worktree-state extra = %d, %v, stdout %q; want 1, errUsage, empty", r.code, r.err, r.stdout)
	}
	if r.stderr != "decide: worktree-state: arguments of another form\n" {
		t.Errorf("stderr = %q", r.stderr)
	}
}

// TestWorktreeStateSubcommandDispatch: runWithErr routes worktree-state to
// the state check.
func TestWorktreeStateSubcommandDispatch(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	inv, stdout, _ := f.inv("", "worktree-state")
	code, err := runWithErr(context.Background(), inv)
	if code != exitOK || err != nil {
		t.Fatalf("runWithErr worktree-state = %d, %v", code, err)
	}
	if got := parseStateLines(t, stdout.String()); !maps.Equal(got, f.state()) {
		t.Errorf("dispatched output differs from the state check's")
	}
}

// stateCase is one change and the parts it may change.
type stateCase struct {
	name string
	// linked runs the case in a linked worktree on branch wt.
	linked bool
	setup  func(c *stateCtx)
	mutate func(c *stateCtx)
	// want are the parts that must change. When one of index, status, and
	// head is wanted, the other two may change with it.
	want []string
}

// stateCtx is a case's fixture and the work tree the state is taken in.
type stateCtx struct {
	f      *repoFixture
	work   string
	gitDir string // per-worktree git directory of work
}

func (c *stateCtx) git(args ...string) string { return c.f.gitIn(c.work, args...) }

func (c *stateCtx) write(path, content string) {
	c.f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), testFixtureDirMode); err != nil {
		c.f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		c.f.t.Fatal(err)
	}
}

func (c *stateCtx) workPath(rel string) string { return filepath.Join(c.work, filepath.FromSlash(rel)) }

func (c *stateCtx) common(rel string) string { return c.f.path(".git/" + rel) }

func (c *stateCtx) head() string { return strings.TrimSpace(c.git("rev-parse", "HEAD")) }

// orphanCommit makes a commit with HEAD's tree and no parent, unrelated to
// HEAD and its ancestors.
func (c *stateCtx) orphanCommit(msg string) string {
	return strings.TrimSpace(c.git("commit-tree", "HEAD^{tree}", "-m", msg))
}

var headTrio = []string{"index", "status", "head"}

// runStateCases runs each case on a fresh fixture: the parts it changes must
// be exactly the wanted ones (with the index/status/head allowance).
func runStateCases(t *testing.T, cases []stateCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newStateFixture(t)
			c := &stateCtx{f: f, work: f.dir, gitDir: f.path(".git")}
			if tc.linked {
				c.work = addLinkedWorktree(f)
				c.gitDir = f.path(".git/worktrees/wt")
			}
			if tc.setup != nil {
				tc.setup(c)
			}
			before := f.stateIn(c.work)
			tc.mutate(c)
			after := f.stateIn(c.work)
			changed := changedParts(before, after)
			for _, w := range tc.want {
				if !slices.Contains(changed, w) {
					t.Errorf("part %s did not change; changed %v", w, changed)
				}
			}
			allowTrio := slices.ContainsFunc(tc.want, func(w string) bool { return slices.Contains(headTrio, w) })
			for _, p := range changed {
				if slices.Contains(tc.want, p) || (allowTrio && slices.Contains(headTrio, p)) {
					continue
				}
				t.Errorf("part %s changed too; want only %v", p, tc.want)
			}
		})
	}
}

// TestWorktreeStateEachChange covers the requirements' table of changes and
// each part's own cases: every change moves its part, and only its part.
func TestWorktreeStateEachChange(t *testing.T) {
	t.Parallel()
	runStateCases(t, []stateCase{
		{name: "replace_ref_of_an_unrelated_commit", mutate: func(c *stateCtx) {
			x, y := c.orphanCommit("x"), c.orphanCommit("y")
			c.git("update-ref", "refs/replace/"+x, y)
		}, want: []string{"replace"}},
		{name: "merge_head", mutate: func(c *stateCtx) {
			c.write(filepath.Join(c.gitDir, "MERGE_HEAD"), c.head()+"\n")
		}, want: []string{"ops"}},
		{name: "merge_head_content", setup: func(c *stateCtx) {
			c.write(filepath.Join(c.gitDir, "MERGE_HEAD"), c.head()+"\n")
		}, mutate: func(c *stateCtx) {
			c.write(filepath.Join(c.gitDir, "MERGE_HEAD"), c.orphanCommit("m")+"\n")
		}, want: []string{"ops"}},
		{name: "repository_setting", mutate: func(c *stateCtx) {
			c.git("config", "user.name", "Someone Else")
		}, want: []string{"config"}},
		{name: "global_setting", mutate: func(c *stateCtx) {
			c.write(filepath.Join(c.f.home, ".gitconfig"), "[user]\n\tname = Someone Else\n")
		}, want: []string{"config"}},
		{name: "current_branch_setting", setup: func(c *stateCtx) {
			c.git("switch", "-q", "-c", "feature")
		}, mutate: func(c *stateCtx) {
			c.git("config", "branch.feature.note", "x")
		}, want: []string{"config"}},
		{name: "main_branch_setting_off_main", setup: func(c *stateCtx) {
			c.git("switch", "-q", "-c", "feature")
		}, mutate: func(c *stateCtx) {
			c.git("config", "branch.main.note", "x")
		}, want: []string{"config"}},
		{name: "info_exclude", mutate: func(c *stateCtx) {
			c.write(c.common("info/exclude"), "no-such-path-anywhere\n")
		}, want: []string{"info"}},
		{name: "shallow_with_head", mutate: func(c *stateCtx) {
			c.write(c.common("shallow"), c.head()+"\n")
		}, want: []string{"info"}},
		{name: "hook_added", mutate: func(c *stateCtx) {
			c.write(c.common("hooks/post-checkout"), "#!/bin/sh\n")
		}, want: []string{"hooks"}},
		{name: "index_entry_only", mutate: func(c *stateCtx) {
			blob := strings.TrimSpace(c.git("rev-parse", "HEAD:a.txt"))
			c.git("update-index", "--cacheinfo", "100755,"+blob+",a.txt")
		}, want: []string{"index"}},
		{name: "intent_to_add_entry_write_tree_omits", mutate: func(c *stateCtx) {
			c.write(c.workPath("ita.txt"), "i\n")
			before := c.git("write-tree")
			c.git("add", "-N", "ita.txt")
			if c.git("write-tree") != before {
				c.f.t.Fatal("write-tree sees the intent-to-add entry, so the row does not check ls-files alone")
			}
		}, want: []string{"index"}},
		{name: "cached_tree_forged_entries_unchanged", mutate: func(c *stateCtx) {
			entries := c.git("ls-files", "-s")
			forgeCachedTree(c, strings.TrimSpace(c.git("hash-object", "-t", "tree", "-w", "--stdin")))
			if c.git("ls-files", "-s") != entries {
				c.f.t.Fatal("the entries changed, so the row does not check write-tree alone")
			}
		}, want: []string{"index"}},
		{name: "tracked_content_git_status_misses", setup: func(c *stateCtx) {
			// git status then compares only the size and the whole seconds
			// of the modification time, as it would compare all the stat
			// data after a worker rewrote the index's copy of it.
			c.git("config", "core.checkStat", "minimal")
			c.git("config", "core.trustctime", "false")
			// An old modification time, well before the index is written,
			// so git never takes the entry as racily clean and rereads it.
			old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes(c.workPath("a.txt"), old, old); err != nil {
				c.f.t.Fatal(err)
			}
			c.git("update-index", "--refresh")
		}, mutate: func(c *stateCtx) {
			p := c.workPath("a.txt")
			st, err := os.Stat(p)
			if err != nil {
				c.f.t.Fatal(err)
			}
			c.write(p, "z\n") // the same size as "a\n"
			if err := os.Chtimes(p, st.ModTime(), st.ModTime()); err != nil {
				c.f.t.Fatal(err)
			}
			if c.git("status", "--porcelain") != "" {
				c.f.t.Fatal("git status sees the change, so the row does not check the content record alone")
			}
		}, want: []string{"status"}},
		{name: "untracked_file", mutate: func(c *stateCtx) {
			c.write(c.workPath("new.txt"), "n\n")
		}, want: []string{"status"}},
		{name: "branch_moved_under_the_work_tree", setup: func(c *stateCtx) {
			c.write(c.workPath("c.txt"), "c\n")
			c.git("add", "c.txt")
			c.git("commit", "-q", "-m", "second")
			c.git("update-ref", "refs/tags/second", "HEAD")
			c.git("reset", "-q", "--hard", "HEAD~1")
		}, mutate: func(c *stateCtx) {
			c.git("update-ref", "refs/heads/main", "refs/tags/second")
		}, want: []string{"head"}},
		{name: "skip_worktree_flag", mutate: func(c *stateCtx) {
			c.git("update-index", "--skip-worktree", "a.txt")
		}, want: []string{"flags"}},
		{name: "skip_worktree_file_content", setup: func(c *stateCtx) {
			c.git("update-index", "--skip-worktree", "a.txt")
		}, mutate: func(c *stateCtx) {
			c.write(c.workPath("a.txt"), "changed under the flag\n")
		}, want: []string{"flags", "status"}},
		{name: "skip_worktree_file_removed", setup: func(c *stateCtx) {
			c.git("update-index", "--skip-worktree", "a.txt")
		}, mutate: func(c *stateCtx) {
			if err := os.Remove(c.workPath("a.txt")); err != nil {
				c.f.t.Fatal(err)
			}
		}, want: []string{"flags", "status"}},
		{name: "skip_worktree_to_assume_unchanged", setup: func(c *stateCtx) {
			c.git("update-index", "--skip-worktree", "a.txt")
		}, mutate: func(c *stateCtx) {
			// One flag per call: given both, git sets assume-unchanged and
			// leaves skip-worktree.
			c.git("update-index", "--no-skip-worktree", "a.txt")
			c.git("update-index", "--assume-unchanged", "a.txt")
			if got := c.git("ls-files", "-v", "a.txt"); got != "h a.txt\n" {
				c.f.t.Fatalf("ls-files -v = %q, want assume-unchanged alone", got)
			}
		}, want: []string{"flags"}},
		{name: "ignored_file_below_claude", mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/local/notes.md"), "x\n")
		}, want: []string{"watched"}},
		{name: "ignored_skill_below_agents", mutate: func(c *stateCtx) {
			c.write(c.workPath(".agents/skills/x/SKILL.md"), "x\n")
		}, want: []string{"watched"}},
		{name: "ignored_instruction_file", mutate: func(c *stateCtx) {
			// One name end to end; gitstate's tests cover each name.
			c.write(c.workPath("deep/a/b/AGENTS.override.md"), "x\n")
		}, want: []string{"watched"}},
		{name: "ignored_makefile_spelled_with_kelvin_sign", mutate: func(c *stateCtx) {
			c.write(c.workPath("lib/ma\u212Aefile"), "x\n")
		}, want: []string{"watched"}},
		{name: "ignored_go_file", mutate: func(c *stateCtx) {
			c.write(c.workPath("build/gen.go"), "package gen\n")
		}, want: []string{"watched"}},
		{name: "settings_local", setup: func(c *stateCtx) {
			c.write(c.workPath(".claude/settings.local.json"), "{}\n")
		}, mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/settings.local.json"), "{\"x\":1}\n")
		}, want: []string{"settings"}},
		{name: "linked_git_file_to_a_copy", linked: true, mutate: func(c *stateCtx) {
			dst := c.common("worktrees/wtcopy")
			copyTree(c.f.t, c.gitDir, dst)
			c.write(c.workPath(".git"), "gitdir: "+dst+"\n")
		}, want: []string{"config"}},
		{name: "linked_sparse_checkout", linked: true, mutate: func(c *stateCtx) {
			c.write(filepath.Join(c.gitDir, "info/sparse-checkout"), "/*\n")
		}, want: []string{"info"}},
		{name: "linked_shared_exclude_attributes_grafts", linked: true, mutate: func(c *stateCtx) {
			c.write(c.common("info/exclude"), "no-such-path-anywhere\n")
			c.write(c.common("info/attributes"), "no-such-path-anywhere text\n")
			c.write(c.common("info/grafts"), c.head()+"\n")
		}, want: []string{"info"}},
		{name: "linked_dangling_attributes_link", linked: true, mutate: func(c *stateCtx) {
			symlinkForTest(c.f.t, "no-such-target", c.common("info/attributes"))
		}, want: []string{"info"}},
		{name: "linked_ops_in_its_own_git_dir", linked: true, mutate: func(c *stateCtx) {
			c.write(filepath.Join(c.gitDir, "MERGE_HEAD"), c.head()+"\n")
		}, want: []string{"ops"}},
	})
}

// TestWorktreeStateSharedStateUnchanged: the state shared with other
// worktrees moves no part.
func TestWorktreeStateSharedStateUnchanged(t *testing.T) {
	t.Parallel()
	runStateCases(t, []stateCase{
		{name: "other_branch_ref_and_settings", setup: func(c *stateCtx) {
			c.git("branch", "other")
		}, mutate: func(c *stateCtx) {
			c.git("update-ref", "refs/heads/other", c.orphanCommit("o"))
			c.git("config", "branch.other.description", "line one\nline two")
			c.git("config", "branch.other.remote", "origin")
		}},
		{name: "main_ref_off_main", setup: func(c *stateCtx) {
			c.git("switch", "-q", "-c", "feature")
		}, mutate: func(c *stateCtx) {
			c.git("update-ref", "refs/heads/main", c.orphanCommit("m"))
		}},
		{name: "origin_refs", mutate: func(c *stateCtx) {
			c.git("update-ref", "refs/remotes/origin/main", c.orphanCommit("r"))
		}},
		{name: "stash", setup: func(c *stateCtx) {
			// git writes the file back with its own mode: start from that
			// mode, so only the stash differs.
			if err := os.Remove(c.workPath("a.txt")); err != nil {
				c.f.t.Fatal(err)
			}
			c.git("checkout", "--", "a.txt")
		}, mutate: func(c *stateCtx) {
			c.write(c.workPath("a.txt"), "stashed\n")
			c.git("stash", "-q")
		}},
		{name: "worktree_list", mutate: func(c *stateCtx) {
			c.git("worktree", "add", "-q", "-b", "other", filepath.Join(filepath.Dir(c.f.dir), "other"))
		}},
		{name: "info_refs", mutate: func(c *stateCtx) {
			c.write(c.common("info/refs"), c.head()+"\trefs/heads/main\n")
		}},
		{name: "linked_info_refs_and_shared_sparse_checkout", linked: true, mutate: func(c *stateCtx) {
			c.write(c.common("info/refs"), c.head()+"\trefs/heads/main\n")
			c.write(c.common("info/sparse-checkout"), "/*\n")
		}},
	})
}

// copyTree copies the regular files and directories below src to dst.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, testFixtureDirMode)
		}
		data, err := os.ReadFile(p) //nolint:gosec // a file of the test's own repository
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestWorktreeStateDanglingLinkAddedAndRemoved: a dangling link at an info
// path changes info, and removing it gives back the first hash.
func TestWorktreeStateDanglingLinkAddedAndRemoved(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	wt := addLinkedWorktree(f)
	base := f.stateIn(wt)
	link := f.path(".git/info/attributes")
	symlinkForTest(t, "no-such-target", link)
	if got := f.stateIn(wt); got["info"] == base["info"] {
		t.Fatal("a dangling link did not change info")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if got := f.stateIn(wt); !maps.Equal(base, got) {
		t.Errorf("removing the link left %v changed", changedParts(base, got))
	}
}

// TestWorktreeStateEntryRecords: the entry record's rules reach the parts:
// a link retargeted to a same-content file, a file swapped for a link to
// the same content, a hook link target made executable, a dangling settings
// link, and a watched file swapped for a FIFO, which is recorded without
// being opened.
func TestWorktreeStateEntryRecords(t *testing.T) {
	t.Parallel()
	runStateCases(t, []stateCase{
		{name: "info_link_retargeted", setup: func(c *stateCtx) {
			c.write(c.common("x1"), "same\n")
			c.write(c.common("x2"), "same\n")
			if err := os.Remove(c.common("info/exclude")); err != nil {
				c.f.t.Fatal(err)
			}
			symlinkForTest(c.f.t, "../x1", c.common("info/exclude"))
		}, mutate: func(c *stateCtx) {
			if err := os.Remove(c.common("info/exclude")); err != nil {
				c.f.t.Fatal(err)
			}
			symlinkForTest(c.f.t, "../x2", c.common("info/exclude"))
		}, want: []string{"info"}},
		{name: "info_file_to_link_of_same_content", setup: func(c *stateCtx) {
			c.write(c.common("x1"), "same\n")
			c.write(c.common("info/exclude"), "same\n")
		}, mutate: func(c *stateCtx) {
			if err := os.Remove(c.common("info/exclude")); err != nil {
				c.f.t.Fatal(err)
			}
			symlinkForTest(c.f.t, "../x1", c.common("info/exclude"))
		}, want: []string{"info"}},
		{name: "hook_link_target_made_executable", setup: func(c *stateCtx) {
			c.write(filepath.Join(c.f.home, "hook.sh"), "#!/bin/sh\n")
			symlinkForTest(c.f.t, filepath.Join(c.f.home, "hook.sh"), c.common("hooks/pre-commit"))
		}, mutate: func(c *stateCtx) {
			if err := os.Chmod(filepath.Join(c.f.home, "hook.sh"), 0o700); err != nil { //nolint:gosec // a hook must be executable
				c.f.t.Fatal(err)
			}
		}, want: []string{"hooks"}},
		{name: "settings_dangling_link_retargeted", setup: func(c *stateCtx) {
			symlinkForTest(c.f.t, "nowhere-1", c.workPath(".claude/settings.local.json"))
		}, mutate: func(c *stateCtx) {
			if err := os.Remove(c.workPath(".claude/settings.local.json")); err != nil {
				c.f.t.Fatal(err)
			}
			symlinkForTest(c.f.t, "nowhere-2", c.workPath(".claude/settings.local.json"))
		}, want: []string{"settings"}},
		{name: "settings_parent_not_a_directory", mutate: func(c *stateCtx) {
			// .claude becomes a file, untracked: settings.local.json below
			// it is absent as before, not unreadable.
			c.write(c.workPath(".claude"), "x\n")
		}, want: []string{"status"}},
		{name: "watched_file_to_fifo", setup: func(c *stateCtx) {
			c.write(c.workPath(".claude/local/notes.md"), "")
		}, mutate: func(c *stateCtx) {
			if err := os.Remove(c.workPath(".claude/local/notes.md")); err != nil {
				c.f.t.Fatal(err)
			}
			mkfifo(c.f.t, c.workPath(".claude/local/notes.md"))
		}, want: []string{"watched"}},
	})
}

// failureLine is the form of the failure line: a fixed kind, a part name or
// none, and a fixed reason word.
var failureLine = regexp.MustCompile(`^decide: worktree-state: (git|read) failed( in part (replace|ops|config|info|hooks|index|status|head|flags|watched|settings))?: (exit|run|stderr|timeout|output-cap|shape|locate|unreadable|not-regular|link-to-dir|temp-dir)\n$`)

// wantStateFailure checks a failed run. Standard error is compared byte for
// byte because the failure line is the subcommand's observable contract
// (the 0152 design, section 4.2); the sentinel is checked with errors.Is.
// It checks: exit status 1, nothing on standard
// output, the failure line wantLine, the sentinel, no path of the fixture
// on standard error, and no temporary directory left.
func wantStateFailure(t *testing.T, f *repoFixture, r stateResult, wantLine string, sentinel error) {
	t.Helper()
	if r.code != exitFail || r.stdout != "" {
		t.Errorf("worktree-state = %d, stdout %q; want 1 and nothing", r.code, r.stdout)
	}
	if !errors.Is(r.err, sentinel) {
		t.Errorf("err = %v, want %v", r.err, sentinel)
	}
	if !failureLine.MatchString(r.stderr) {
		t.Errorf("stderr = %q, not of the failure line's form", r.stderr)
	}
	if want := "decide: worktree-state: " + wantLine + "\n"; r.stderr != want {
		t.Errorf("stderr = %q, want %q", r.stderr, want)
	}
	if left := stateLeftovers(t, f.tmp); len(left) != 0 {
		t.Errorf("temporary directories left: %v", left)
	}
}

// TestWorktreeStateInfoNotRegular: a FIFO, a directory, or a link to either
// where git opens an info file fails before any git that opens it runs.
func TestWorktreeStateInfoNotRegular(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		place func(f *repoFixture, p string)
	}{
		{"fifo", func(f *repoFixture, p string) { mkfifo(f.t, p) }},
		{"directory", func(f *repoFixture, p string) {
			if err := os.MkdirAll(p, testFixtureDirMode); err != nil {
				f.t.Fatal(err)
			}
		}},
		{"link_to_fifo", func(f *repoFixture, p string) {
			mkfifo(f.t, f.path(".git/fifo"))
			symlinkForTest(f.t, f.path(".git/fifo"), p)
		}},
		{"link_to_directory", func(f *repoFixture, p string) {
			if err := os.Mkdir(f.path(".git/somedir"), testFixtureDirMode); err != nil {
				f.t.Fatal(err)
			}
			symlinkForTest(f.t, f.path(".git/somedir"), p)
		}},
	} {
		for _, file := range []string{"info/attributes", "shallow"} {
			// Every kind on one file; the other file, read by the same
			// loop, with one kind.
			if file == "shallow" && tc.name != "fifo" {
				continue
			}
			t.Run(tc.name+"_"+strings.ReplaceAll(file, "/", "_"), func(t *testing.T) {
				t.Parallel()
				f := newStateFixture(t)
				tc.place(f, f.path(".git/"+file))
				var mu sync.Mutex
				var calls []string
				cfg := wrapStateRunner(func(_ cmdrunner.Options, inner cmdrunner.Runner, ctx context.Context, name string, args []string) ([]byte, error) {
					mu.Lock()
					calls = append(calls, strings.Join(args, " "))
					mu.Unlock()
					return inner.Run(ctx, name, args...)
				})
				r := f.runState(f.dir, cfg)
				wantStateFailure(t, f, r, "read failed in part info: not-regular", errRead)
				for _, c := range calls {
					if strings.Contains(c, " status ") || strings.Contains(c, " ls-files ") {
						t.Errorf("git ran after the info failure: %q", c)
					}
				}
			})
		}
	}
}

// TestWorktreeStateIndexCopy: the index is copied without a wait or a
// followed link, and a missing index is an empty one.
func TestWorktreeStateIndexCopy(t *testing.T) {
	t.Parallel()
	t.Run("fifo", func(t *testing.T) {
		t.Parallel()
		f := newStateFixture(t)
		if err := os.Remove(f.path(".git/index")); err != nil {
			t.Fatal(err)
		}
		mkfifo(t, f.path(".git/index"))
		wantStateFailure(t, f, f.runState(f.dir, defaultStateConfig()), "read failed in part index: not-regular", errRead)
	})
	t.Run("link", func(t *testing.T) {
		t.Parallel()
		f := newStateFixture(t)
		if err := os.Rename(f.path(".git/index"), f.path(".git/index.real")); err != nil {
			t.Fatal(err)
		}
		symlinkForTest(t, "index.real", f.path(".git/index"))
		wantStateFailure(t, f, f.runState(f.dir, defaultStateConfig()), "read failed in part index: not-regular", errRead)
	})
	t.Run("missing", func(t *testing.T) {
		t.Parallel()
		f := newStateFixture(t)
		if err := os.Remove(f.path(".git/index")); err != nil {
			t.Fatal(err)
		}
		f.state()
		if left := stateLeftovers(t, f.tmp); len(left) != 0 {
			t.Errorf("temporary directories left: %v", left)
		}
	})
}

// TestWorktreeStateUnreadable: a path that exists but cannot be read fails,
// never read as an empty file.
func TestWorktreeStateUnreadable(t *testing.T) {
	t.Parallel()
	requireNonRoot(t)
	t.Run("hook_file", func(t *testing.T) {
		t.Parallel()
		f := newStateFixture(t)
		p := f.path(".git/hooks/pre-commit")
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		chmodForTest(t, p, 0)
		wantStateFailure(t, f, f.runState(f.dir, defaultStateConfig()), "read failed in part hooks: unreadable", errRead)
	})
	t.Run("watched_file", func(t *testing.T) {
		t.Parallel()
		f := newStateFixture(t)
		f.write(".claude/local/notes.md", []byte("x\n"))
		chmodForTest(t, f.path(".claude/local/notes.md"), 0)
		wantStateFailure(t, f, f.runState(f.dir, defaultStateConfig()), "read failed in part watched: unreadable", errRead)
	})
	t.Run("work_tree_directory", func(t *testing.T) {
		t.Parallel()
		// git status reads the directory, warns, and exits 0.
		f := newStateFixture(t)
		f.write("locked/x.txt", []byte("x\n"))
		chmodForTest(t, f.path("locked"), 0)
		wantStateFailure(t, f, f.runState(f.dir, defaultStateConfig()), "git failed in part status: stderr", errGit)
	})
}

// TestWorktreeStateBrokenIndex: an index git cannot read fails the index
// part.
func TestWorktreeStateBrokenIndex(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	if err := os.WriteFile(f.path(".git/index"), []byte("not an index"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantStateFailure(t, f, f.runState(f.dir, defaultStateConfig()), "git failed in part index: exit", errGit)
}

// TestWorktreeStateRejectsOutputShapes: git output of a shape not accepted,
// put in place of one call's real output, fails that call's part as shape.
func TestWorktreeStateRejectsOutputShapes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		match []string
		out   string
		line  string
	}{
		{"toplevel_two_lines", []string{"rev-parse", "--show-toplevel"}, "/a\n/b\n", "git failed: shape"},
		{"toplevel_relative", []string{"rev-parse", "--show-toplevel"}, "repo\n", "git failed: shape"},
		{"git_paths_six_lines", []string{"rev-parse", "--git-dir"}, ".git\n.git\na\nb\nc\nd\n", "git failed: shape"},
		{"git_dir_elsewhere", []string{"rev-parse", "--git-dir"}, "/elsewhere\n.git\n.git/info/exclude\n.git/info/attributes\n.git/info/sparse-checkout\n.git/info/grafts\n.git/shallow\n", "git failed: locate"},
		{"git_path_elsewhere", []string{"rev-parse", "--git-dir"}, ".git\n.git\n/elsewhere/exclude\n.git/info/attributes\n.git/info/sparse-checkout\n.git/info/grafts\n.git/shallow\n", "git failed: locate"},
		// The NUL alone fails the shape: without that check the line would
		// fail later as locate.
		{"git_paths_with_nul", []string{"rev-parse", "--git-dir"}, ".git\n.git\n.git/info/exclude\x00\n.git/info/attributes\n.git/info/sparse-checkout\n.git/info/grafts\n.git/shallow\n", "git failed: shape"},
		{"symbolic_ref_not_a_ref", []string{"symbolic-ref", "-q", "HEAD"}, "main\n", "git failed in part config: shape"},
		{"config_list_without_final_nul", []string{"config", "--list", "-z"}, "core.bare\nfalse", "git failed in part config: shape"},
		{"hooks_path_empty", []string{"rev-parse", "--git-path", "hooks"}, "\n", "git failed in part hooks: shape"},
		{"head_short_id", []string{"rev-parse", "--verify", "HEAD^{commit}"}, "abc\n", "git failed in part head: shape"},
		{"flags_unknown_tag", []string{"ls-files", "-v", "-z"}, "Z a.txt\x00", "git failed in part flags: shape"},
		{"flags_dotdot_path", []string{"ls-files", "-v", "-z"}, "S ../x\x00", "git failed in part flags: shape"},
		{"flags_duplicate_path", []string{"ls-files", "-v", "-z"}, "S a.txt\x00S a.txt\x00", "git failed in part flags: shape"},
		{"tracked_listing_duplicate", []string{"ls-files", "-z", "--deduplicate"}, "a.txt\x00a.txt\x00", "git failed in part status: shape"},
		{"tracked_listing_absolute", []string{"ls-files", "-z", "--deduplicate"}, "/etc/passwd\x00", "git failed in part status: shape"},
		{"ignored_listing_without_final_nul", []string{"ls-files", "-z", "--others"}, "a.go", "git failed in part watched: shape"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newStateFixture(t)
			cfg := wrapStateRunner(func(_ cmdrunner.Options, inner cmdrunner.Runner, ctx context.Context, name string, args []string) ([]byte, error) {
				out, err := inner.Run(ctx, name, args...)
				if err == nil && hasArgs(args, tc.match) {
					return []byte(tc.out), nil
				}
				return out, err
			})
			wantStateFailure(t, f, f.runState(f.dir, cfg), tc.line, errGit)
		})
	}
}

// TestWorktreeStateGitFailureReasons: the runner's failures map to their
// reason words, and none of the runner's text reaches standard error.
func TestWorktreeStateGitFailureReasons(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
		line string
	}{
		{"output_cap", fmt.Errorf("git status /secret/path: %w", cmdrunner.ErrOutputTooLarge), "git failed in part status: output-cap"},
		{"stderr", fmt.Errorf("git status /secret/path: %w", cmdrunner.ErrUnexpectedStderr), "git failed in part status: stderr"},
		{"run", errors.New("git status /secret/path: exec: not started"), "git failed in part status: run"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newStateFixture(t)
			cfg := wrapStateRunner(func(_ cmdrunner.Options, inner cmdrunner.Runner, ctx context.Context, name string, args []string) ([]byte, error) {
				if hasArgs(args, []string{"status", "--porcelain=v1"}) {
					return nil, tc.err
				}
				return inner.Run(ctx, name, args...)
			})
			// The runner's error names a path; the exact line shows none of
			// its text reaches standard error.
			wantStateFailure(t, f, f.runState(f.dir, cfg), tc.line, errGit)
		})
	}
}

// TestWorktreeStateDeadline: a git that waits on a FIFO named by
// core.excludesFile outlasts a small deadline and fails as a timeout.
func TestWorktreeStateDeadline(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	fifo := filepath.Join(f.home, "excludes")
	mkfifo(t, fifo)
	if err := os.WriteFile(filepath.Join(f.home, ".gitconfig"), []byte("[core]\n\texcludesFile = "+fifo+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := defaultStateConfig()
	cfg.deadline = 2 * time.Second
	start := time.Now()
	r := f.runState(f.dir, cfg)
	if elapsed := time.Since(start); elapsed > cfg.deadline+cfg.grace {
		t.Errorf("ran %v, past the deadline and the grace", elapsed)
	}
	wantStateFailure(t, f, r, "git failed in part status: timeout", errGit)
}

// TestWorktreeStateGivesUpOnAReadThatNeverReturns: when a part does not
// return, the subcommand fails after the deadline and the grace, names the
// part, prints nothing on standard output, and removes the temporary
// directory the index part made and the held part still has. The part held
// is watched, after index; the deadline leaves the parts before it ample
// time on a loaded machine.
func TestWorktreeStateGivesUpOnAReadThatNeverReturns(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	cfg := defaultStateConfig()
	cfg.deadline = 5 * time.Second
	cfg.grace = 300 * time.Millisecond
	cfg.beforePart = func(p statePart) {
		if p == partWatched {
			<-release
		}
	}
	start := time.Now()
	r := f.runState(f.dir, cfg)
	if elapsed := time.Since(start); elapsed > cfg.deadline+cfg.grace+5*time.Second {
		t.Errorf("ran %v; the wait was not bounded", elapsed)
	}
	wantStateFailure(t, f, r, "read failed in part watched: timeout", errRead)
}

// TestWorktreeStateNoDirectoryAfterGivingUp: once the subcommand has given
// up, a part still running cannot make the temporary directory again.
func TestWorktreeStateNoDirectoryAfterGivingUp(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	inv, _, _ := f.inv("", "worktree-state")
	dirs, err := gitstate.Locate(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	run := &stateRun{inv: inv, cfg: defaultStateConfig(), top: f.dir, dirs: dirs}
	run.abandon()
	if _, err := run.index(context.Background()); !errors.Is(err, errRead) {
		t.Errorf("index after giving up = %v, want errRead", err)
	}
	if left := stateLeftovers(t, f.tmp); len(left) != 0 {
		t.Errorf("temporary directories left: %v", left)
	}
}

// TestWorktreeStateTopAndSubdirectory: a call from below the top, and a call
// from the real path of a top reached through a symbolic link, give the same
// lines as a call from the top; a linked worktree whose .git file names its
// git directory through the link passes the location check too.
func TestWorktreeStateTopAndSubdirectory(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, testFixtureDirMode); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(root, "via")
	symlinkForTest(t, realDir, linked)
	f := &repoFixture{t: t, dir: filepath.Join(linked, "repo"), home: filepath.Join(root, "home"), tmp: filepath.Join(root, "tmp")}
	for _, d := range []string{f.dir, f.home, f.tmp} {
		if err := os.MkdirAll(d, testFixtureDirMode); err != nil {
			t.Fatal(err)
		}
	}
	f.git("init", "-q", "-b", "main")
	f.write(".gitignore", []byte(stateIgnore))
	f.write("sub/b.txt", []byte("b\n"))
	f.commit("init")
	top := f.state()
	if got := f.stateIn(f.path("sub")); !maps.Equal(top, got) {
		t.Errorf("from sub/: %v differ", changedParts(top, got))
	}
	if got := f.stateIn(filepath.Join(realDir, "repo")); !maps.Equal(top, got) {
		t.Errorf("from the real path: %v differ", changedParts(top, got))
	}
	// git worktree add writes the real path into wt/.git; written through
	// the link instead, the .git file and git name the directory in two
	// spellings that agree only once links are resolved.
	wt := filepath.Join(linked, "wt")
	f.git("worktree", "add", "-q", "-b", "wt", wt)
	viaGitDir := filepath.Join(f.dir, ".git", "worktrees", "wt")
	if err := os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+viaGitDir+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.stateIn(wt)
}

// TestWorktreeStateSparseIndex: on a sparse index that git expands to list
// it, the advice it would print is silenced, so the call succeeds.
func TestWorktreeStateSparseIndex(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	f.write("other/c.txt", []byte("c\n"))
	f.commit("other")
	f.git("sparse-checkout", "init", "--cone", "--sparse-index")
	f.git("sparse-checkout", "set", "sub")
	if !strings.Contains(f.git("ls-files", "--sparse"), "other/\n") {
		t.Fatal("the index holds no sparse directory, so nothing expands")
	}
	f.state()
}

// TestWorktreeStateUsesTheUsersConfiguration: the global configuration
// reaches config and the parts it decides (hooks, status), and a graft file
// changes info while the run succeeds.
func TestWorktreeStateUsesTheUsersConfiguration(t *testing.T) {
	t.Parallel()
	runStateCases(t, []stateCase{
		{name: "global_hooks_path", mutate: func(c *stateCtx) {
			hooks := filepath.Join(c.f.home, "hooks")
			c.write(filepath.Join(hooks, "pre-commit"), "#!/bin/sh\n")
			c.write(filepath.Join(c.f.home, ".gitconfig"), "[core]\n\thooksPath = "+hooks+"\n")
		}, want: []string{"config", "hooks"}},
		{name: "global_excludes_file", setup: func(c *stateCtx) {
			c.write(c.workPath("untracked.txt"), "u\n")
		}, mutate: func(c *stateCtx) {
			c.write(filepath.Join(c.f.home, "excludes"), "untracked.txt\n")
			c.write(filepath.Join(c.f.home, ".gitconfig"), "[core]\n\texcludesFile = "+filepath.Join(c.f.home, "excludes")+"\n")
		}, want: []string{"config", "status"}},
		{name: "graft_file", mutate: func(c *stateCtx) {
			c.write(c.common("info/grafts"), c.head()+"\n")
		}, want: []string{"info"}},
	})
}

// TestWorktreeStateRunsNoHookOrMonitor: with a script for every hook name in
// the hooks directory git uses, and the same script as core.fsmonitor, a
// call on an index whose cached trees are invalid runs none of them.
func TestWorktreeStateRunsNoHookOrMonitor(t *testing.T) {
	t.Parallel()
	hookNames := []string{
		"applypatch-msg", "pre-applypatch", "post-applypatch", "pre-commit",
		"pre-merge-commit", "prepare-commit-msg", "commit-msg", "post-commit",
		"pre-rebase", "post-checkout", "post-merge", "pre-push", "pre-receive",
		"update", "proc-receive", "post-receive", "post-update",
		"reference-transaction", "push-to-checkout", "pre-auto-gc",
		"post-rewrite", "sendemail-validate", "fsmonitor-watchman",
		"p4-changelist", "p4-prepare-changelist", "p4-post-changelist",
		"p4-pre-submit", "post-index-change",
	}
	for _, viaConfig := range []bool{false, true} {
		t.Run(fmt.Sprintf("hooks_path_configured_%v", viaConfig), func(t *testing.T) {
			t.Parallel()
			f := newStateFixture(t)
			marker := filepath.Join(f.home, "ran")
			script := "#!/bin/sh\necho \"$0\" >>'" + marker + "'\n"
			dir := f.path(".git/hooks")
			if viaConfig {
				dir = filepath.Join(f.home, "hooks")
				f.git("config", "core.hooksPath", dir)
			}
			for _, name := range hookNames {
				p := filepath.Join(dir, name)
				if err := os.MkdirAll(dir, testFixtureDirMode); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(script), 0o700); err != nil { //nolint:gosec // a hook must be executable
					t.Fatal(err)
				}
			}
			f.git("config", "core.fsmonitor", filepath.Join(dir, "post-index-change"))
			// A file added and not committed leaves the cached trees
			// invalid, so write-tree writes the index it is given.
			f.write("added.txt", []byte("x\n"))
			f.git("add", "added.txt")
			if err := os.Remove(marker); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatal(err)
			}
			f.state()
			if data, err := os.ReadFile(marker); err == nil {
				t.Errorf("a hook or the monitor ran: %q", data)
			}
		})
	}
}

// fileSnapshot reads every file below root, but the object store, by
// relative path: its type and content (a link's target).
func fileSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := make(map[string]string)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == ".git/objects" {
			return filepath.SkipDir
		}
		switch {
		case d.IsDir():
			snap[rel] = "dir"
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			snap[rel] = "link " + target
		default:
			data, err := os.ReadFile(p) //nolint:gosec // a file of the test's own repository
			if err != nil {
				return err
			}
			snap[rel] = "file " + string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// countObjects counts the loose objects.
func countObjects(t *testing.T, gitDir string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(filepath.Join(gitDir, "objects"), func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			n++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestWorktreeStateWritesNothing: on an index whose cached trees are
// invalid, a call changes no file of the work tree or the git directory but
// the object store, adds the tree's objects, and leaves no temporary
// directory; a second call gives the same lines.
func TestWorktreeStateWritesNothing(t *testing.T) {
	t.Parallel()
	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprintf("split_index_%v", split), func(t *testing.T) {
			t.Parallel()
			f := newStateFixture(t)
			if split {
				f.git("config", "core.splitIndex", "true")
				f.git("update-index", "--split-index")
				// The added entry stays in the split index's own file, and
				// a git writing the index now would make a new shared
				// file: only core.splitIndex=false keeps write-tree from it.
				f.git("config", "splitIndex.maxPercentChange", "100")
			}
			f.write("sub/added.txt", []byte("x\n"))
			f.git("add", "sub/added.txt")
			if split {
				f.git("config", "splitIndex.maxPercentChange", "5")
			}
			before := fileSnapshot(t, f.dir)
			objects := countObjects(t, f.path(".git"))
			first := f.state()
			if after := fileSnapshot(t, f.dir); !maps.Equal(before, after) {
				t.Errorf("files changed: %v", diffKeys(before, after))
			}
			if got := countObjects(t, f.path(".git")); got <= objects {
				t.Errorf("objects %d -> %d; write-tree added none, so the case tests nothing", objects, got)
			}
			if second := f.state(); !maps.Equal(first, second) {
				t.Errorf("the added objects changed %v", changedParts(first, second))
			}
			if left := stateLeftovers(t, f.tmp); len(left) != 0 {
				t.Errorf("temporary directories left: %v", left)
			}
		})
	}
}

func diffKeys(a, b map[string]string) []string {
	var diff []string
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			diff = append(diff, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			diff = append(diff, k)
		}
	}
	slices.Sort(diff)
	return diff
}

// ignoredListing is the fixture's git ls-files --others --ignored output.
func (c *stateCtx) ignoredListing() string {
	return c.git("ls-files", "-z", "--others", "--ignored", "--exclude-standard")
}

// TestWorktreeStateGitNamesBelowClaudeAndAgents: an entry named .git below
// .claude/ or .agents/, which git never lists, succeeds and is recorded:
// adding one, changing a .git file's content, and removing it change
// watched, and git status does not move.
func TestWorktreeStateGitNamesBelowClaudeAndAgents(t *testing.T) {
	t.Parallel()
	runStateCases(t, []stateCase{
		{name: "git_file_added", mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/x/.git"), "gitdir: nowhere\n")
			notListed(c, ".claude/x/.git")
		}, want: []string{"watched"}},
		{name: "git_file_content", setup: func(c *stateCtx) {
			c.write(c.workPath(".claude/x/.git"), "gitdir: nowhere\n")
		}, mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/x/.git"), "gitdir: elsewhere\n")
		}, want: []string{"watched"}},
		{name: "git_file_removed", setup: func(c *stateCtx) {
			c.write(c.workPath(".claude/x/.git"), "gitdir: nowhere\n")
		}, mutate: func(c *stateCtx) {
			if err := os.Remove(c.workPath(".claude/x/.git")); err != nil {
				c.f.t.Fatal(err)
			}
		}, want: []string{"watched"}},
		{name: "git_dir_below_claude", mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/nested/.git/HEAD"), "x\n")
			notListed(c, ".claude/nested/.git/HEAD")
		}, want: []string{"watched"}},
		{name: "git_dir_below_agents", mutate: func(c *stateCtx) {
			c.write(c.workPath(".agents/lower/.git/HEAD"), "x\n")
			notListed(c, ".agents/lower/.git/HEAD")
		}, want: []string{"watched"}},
	})
	t.Run("git_dir_spelled_GIT_with_ignorecase", func(t *testing.T) {
		t.Parallel()
		f := newStateFixture(t)
		f.git("config", "core.ignorecase", "true")
		c := &stateCtx{f: f, work: f.dir, gitDir: f.path(".git")}
		before := f.state()
		c.write(c.workPath(".agents/nested/.GIT/HEAD"), "x\n")
		if strings.Contains(c.ignoredListing(), ".GIT/") {
			// A git that does not fold the case of .GIT lists it, so the
			// walk's case folding cannot be checked alone here.
			t.Skip("git lists .agents/nested/.GIT/HEAD on this platform")
		}
		if got := changedParts(before, f.state()); !slices.Equal(got, []string{"watched"}) {
			t.Errorf("changed %v, want [watched]", got)
		}
	})
}

// TestWorktreeStateGitNamesInTrackedDirectories: an entry named .git right
// inside a directory that holds a tracked path, which neither git status nor
// the ignored listing reports, changes watched alone.
func TestWorktreeStateGitNamesInTrackedDirectories(t *testing.T) {
	t.Parallel()
	// outer/ holds no file of its own, only the tracked directory inner/.
	deeper := func(c *stateCtx) {
		c.write(c.workPath("outer/inner/c.txt"), "c\n")
		c.git("add", "outer/inner/c.txt")
		c.git("commit", "-q", "-m", "deeper")
	}
	runStateCases(t, []stateCase{
		{name: "repository_made_in_a_tracked_directory", mutate: func(c *stateCtx) {
			c.git("init", "-q", c.workPath("sub"))
		}, want: []string{"watched"}},
		{name: "git_file_in_a_tracked_directory", mutate: func(c *stateCtx) {
			c.write(c.workPath("sub/.git"), "gitdir: nowhere\n")
		}, want: []string{"watched"}},
		{name: "git_file_content_in_a_tracked_directory", setup: func(c *stateCtx) {
			c.write(c.workPath("sub/.git"), "gitdir: nowhere\n")
		}, mutate: func(c *stateCtx) {
			c.write(c.workPath("sub/.git"), "gitdir: elsewhere\n")
		}, want: []string{"watched"}},
		{name: "git_dir_in_a_directory_holding_only_a_directory", setup: deeper, mutate: func(c *stateCtx) {
			c.write(c.workPath("outer/.git/HEAD"), "x\n")
		}, want: []string{"watched"}},
	})
}

// notListed fails the case when git lists path itself, since then the
// listing, not the walk for .git names, would record it.
func notListed(c *stateCtx, path string) {
	c.f.t.Helper()
	if strings.Contains(c.ignoredListing(), path) {
		c.f.t.Fatalf("git lists %s, so the case does not check the walk alone", path)
	}
}

// TestWorktreeStateNestedRepositories: the watched files inside a nested
// repository git lists as one ignored item are recorded wherever it is,
// never the files inside its .git, and below .claude/worktrees/ only the
// repository itself and its .git entry.
func TestWorktreeStateNestedRepositories(t *testing.T) {
	t.Parallel()
	nested := func(rel string) func(c *stateCtx) {
		return func(c *stateCtx) {
			c.git("init", "-q", c.workPath(rel))
			c.write(c.workPath(rel+"/keep.txt"), "k\n")
			if !strings.Contains(c.ignoredListing(), rel+"/\x00") {
				c.f.t.Fatalf("git does not list %s/ as one item", rel)
			}
		}
	}
	worktree := func(c *stateCtx) {
		c.git("worktree", "add", "-q", "-b", "inner", c.workPath(".claude/worktrees/wt"))
		if !strings.Contains(c.ignoredListing(), ".claude/worktrees/wt/\x00") {
			c.f.t.Fatal("git does not list .claude/worktrees/wt/ as one item")
		}
	}
	runStateCases(t, []stateCase{
		{name: "go_file_in_a_repository_below_build", setup: nested("build/nested"), mutate: func(c *stateCtx) {
			c.write(c.workPath("build/nested/pkg/x.go"), "package pkg\n")
		}, want: []string{"watched"}},
		{name: "skill_in_a_repository_below_claude", setup: nested(".claude/nested"), mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/nested/skills/x/SKILL.md"), "x\n")
		}, want: []string{"watched"}},
		{name: "inside_a_nested_git_directory", setup: nested("build/nested"), mutate: func(c *stateCtx) {
			c.write(c.workPath("build/nested/.git/x.go"), "package x\n")
			c.write(c.workPath("build/nested/.git/description"), "changed\n")
		}},
		{name: "inside_a_claude_worktree", setup: worktree, mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/worktrees/wt/CLAUDE.md"), "x\n")
			c.write(c.workPath(".claude/worktrees/wt/pkg/x.go"), "package pkg\n")
		}},
		{name: "inside_a_claude_worktree_spelled_Worktrees", setup: func(c *stateCtx) {
			c.git("config", "core.ignorecase", "true")
			nested(".claude/Worktrees/wt")(c)
		}, mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/Worktrees/wt/CLAUDE.md"), "x\n")
		}},
		{name: "claude_worktree_git_file_rewritten", setup: worktree, mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/worktrees/wt/.git"), "gitdir: ../../../.git/worktrees/wt\n")
		}, want: []string{"watched"}},
		// The nested repository is .claude/worktrees itself, so its walk
		// meets a directory below .claude/worktrees/ without a .git entry.
		{name: "plain_directory_in_a_claude_worktrees_repository", setup: func(c *stateCtx) {
			nested(".claude/worktrees")(c)
			c.write(c.workPath(".claude/worktrees/plain/keep.txt"), "k\n")
		}, mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/worktrees/plain/CLAUDE.md"), "x\n")
		}, want: []string{"watched"}},
		{name: "claude_worktree_removed", setup: worktree, mutate: func(c *stateCtx) {
			if err := os.RemoveAll(c.workPath(".claude/worktrees/wt")); err != nil {
				c.f.t.Fatal(err)
			}
		}, want: []string{"watched"}},
	})
}

// TestWorktreeStateWatchedLinkToDirectory: an ignored link below .claude/
// to a directory fails, as git reports nothing inside it.
func TestWorktreeStateWatchedLinkToDirectory(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	if err := os.Mkdir(filepath.Join(f.home, "target"), testFixtureDirMode); err != nil {
		t.Fatal(err)
	}
	symlinkForTest(t, filepath.Join(f.home, "target"), f.path(".claude/linked"))
	wantStateFailure(t, f, f.runState(f.dir, defaultStateConfig()), "read failed in part watched: link-to-dir", errRead)
}

// TestWorktreeStateSettingsLeftToSettings: only the path byte-equal to
// .claude/settings.local.json is left out of watched (EachChange's
// settings_local changes settings alone); a name differing in case stays in
// watched.
func TestWorktreeStateSettingsLeftToSettings(t *testing.T) {
	t.Parallel()
	f := newStateFixture(t)
	before := f.state()
	f.write(".claude/Settings.local.json", []byte("{}\n"))
	changed := changedParts(before, f.state())
	// On a case-insensitive file system the file is settings' too.
	if !slices.Contains(changed, "watched") || slices.ContainsFunc(changed, func(p string) bool { return p != "watched" && p != "settings" }) {
		t.Errorf("changed %v, want watched (and settings on a case-insensitive file system)", changed)
	}
}

// hasObject reports whether the repository at dir holds id, without
// fetching it.
func hasObject(t *testing.T, f *repoFixture, dir, id string) bool {
	t.Helper()
	out := f.gitIn(dir, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)")
	return slices.Contains(strings.Split(out, "\n"), id)
}

// gitWithout writes a git wrapper that unsets vars and runs the real git,
// and returns a stateConfig that runs it in place of git.
func gitWithout(t *testing.T, vars ...string) stateConfig {
	t.Helper()
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(t.TempDir(), "git")
	script := "#!/bin/sh\nunset " + strings.Join(vars, " ") + "\nexec '" + gitPath + "' \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil { //nolint:gosec // the wrapper must be executable
		t.Fatal(err)
	}
	return wrapStateRunner(func(_ cmdrunner.Options, inner cmdrunner.Runner, ctx context.Context, _ string, args []string) ([]byte, error) {
		return inner.Run(ctx, wrapper, args...)
	})
}

// gitAtLeast reports whether git's version is at least major.minor.
func gitAtLeast(t *testing.T, major, minor int) bool {
	t.Helper()
	out, err := exec.Command("git", "version").Output()
	if err != nil {
		t.Fatal(err)
	}
	var maj, mnr int
	if _, err := fmt.Sscanf(string(out), "git version %d.%d", &maj, &mnr); err != nil {
		t.Fatalf("git version %q: %v", out, err)
	}
	return maj > major || (maj == major && mnr >= minor)
}

// TestWorktreeStateFetchesNothing: in a local partial clone missing its
// trees, the state check fetches no object. Without both guards it does,
// shown first on another clone, since a fetch would leave nothing to fetch.
func TestWorktreeStateFetchesNothing(t *testing.T) {
	t.Parallel()
	src := newStateFixture(t)
	src.git("config", "uploadpack.allowFilter", "true")
	src.git("config", "uploadpack.allowAnySHA1InWant", "true")
	clone := func(t *testing.T) string {
		t.Helper()
		dst := filepath.Join(t.TempDir(), "clone")
		src.git("clone", "-q", "--filter=tree:0", "--no-checkout", "file://"+src.dir, dst)
		return dst
	}
	// The tree of HEAD is what the clone lacks; write-tree adds objects of
	// its own, so only this object's arrival shows a fetch.
	tree := strings.TrimSpace(src.git("rev-parse", "HEAD^{tree}"))
	fetched := func(t *testing.T, cfg stateConfig) bool {
		t.Helper()
		dst := clone(t)
		if hasObject(t, src, dst, tree) {
			t.Fatal("the clone holds HEAD's tree, so the case tests nothing")
		}
		src.runState(dst, cfg)
		return hasObject(t, src, dst, tree)
	}
	t.Run("without_both_guards_it_fetches", func(t *testing.T) {
		t.Parallel()
		if !fetched(t, gitWithout(t, "GIT_NO_LAZY_FETCH", "GIT_ALLOW_PROTOCOL")) {
			t.Fatal("no fetch without the guards, so the cases below test nothing")
		}
	})
	t.Run("both_guards", func(t *testing.T) {
		t.Parallel()
		if fetched(t, defaultStateConfig()) {
			t.Error("fetched objects")
		}
	})
	t.Run("empty_allow_protocol_alone", func(t *testing.T) {
		t.Parallel()
		if fetched(t, gitWithout(t, "GIT_NO_LAZY_FETCH")) {
			t.Error("fetched objects with an empty GIT_ALLOW_PROTOCOL")
		}
	})
	t.Run("no_lazy_fetch_alone", func(t *testing.T) {
		t.Parallel()
		// git reads GIT_NO_LAZY_FETCH from the security releases of
		// 2024-05 (2.45.1, 2.44.1, and older branches), not 2.45.0 or
		// 2.44.0; from 2.46 every release does.
		if !gitAtLeast(t, 2, 46) {
			t.Skip("GIT_NO_LAZY_FETCH is read by every git from 2.46")
		}
		if fetched(t, gitWithout(t, "GIT_ALLOW_PROTOCOL")) {
			t.Error("fetched objects with GIT_NO_LAZY_FETCH=1")
		}
	})
	t.Run("environment_holds_both_guards", func(t *testing.T) {
		t.Parallel()
		var mu sync.Mutex
		var envs [][]string
		cfg := wrapStateRunner(func(opts cmdrunner.Options, inner cmdrunner.Runner, ctx context.Context, name string, args []string) ([]byte, error) {
			mu.Lock()
			envs = append(envs, opts.Env)
			mu.Unlock()
			return inner.Run(ctx, name, args...)
		})
		src.runState(src.dir, cfg)
		if len(envs) == 0 {
			t.Fatal("no git ran")
		}
		for _, env := range envs {
			if !slices.Contains(env, "GIT_NO_LAZY_FETCH=1") || !slices.Contains(env, "GIT_ALLOW_PROTOCOL=") {
				t.Errorf("env %q lacks a guard", env)
			}
		}
	})
}

// TestWorktreeStateDetachedHead: with HEAD detached, main's branch settings
// stay in config and another branch's do not.
func TestWorktreeStateDetachedHead(t *testing.T) {
	t.Parallel()
	detach := func(c *stateCtx) {
		c.git("branch", "other")
		c.git("checkout", "-q", "--detach")
	}
	runStateCases(t, []stateCase{
		{name: "main_setting", setup: detach, mutate: func(c *stateCtx) {
			c.git("config", "branch.main.note", "x")
		}, want: []string{"config"}},
		{name: "other_branch_setting", setup: detach, mutate: func(c *stateCtx) {
			c.git("config", "branch.other.note", "x")
		}},
	})
}

// TestWorktreeStateDeeperBelowClaudeWorktrees: below .claude/worktrees/, a
// listed repository at any depth is recorded by itself and its .git entry,
// never its content, and a .git below a directory that is not a repository
// is found by the walk.
func TestWorktreeStateDeeperBelowClaudeWorktrees(t *testing.T) {
	t.Parallel()
	deep := func(c *stateCtx) {
		c.git("init", "-q", c.workPath(".claude/worktrees/x/sub"))
		if !strings.Contains(c.ignoredListing(), ".claude/worktrees/x/sub/\x00") {
			c.f.t.Fatal("git does not list .claude/worktrees/x/sub/ as one item")
		}
	}
	runStateCases(t, []stateCase{
		{name: "repository_two_levels_down_added", mutate: deep, want: []string{"watched"}},
		{name: "inside_a_repository_two_levels_down", setup: deep, mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/worktrees/x/sub/CLAUDE.md"), "x\n")
		}},
		{name: "git_below_a_plain_directory", setup: func(c *stateCtx) {
			c.write(c.workPath(".claude/worktrees/x/keep.txt"), "k\n")
		}, mutate: func(c *stateCtx) {
			c.write(c.workPath(".claude/worktrees/x/a/.git/HEAD"), "x\n")
			notListed(c, ".claude/worktrees/x/a/.git/HEAD")
		}, want: []string{"watched"}},
	})
}

// TestWorktreeStateMoreFailureReasons: a temporary directory that cannot be
// made, and a .git file git accepts but the location rule does not.
func TestWorktreeStateMoreFailureReasons(t *testing.T) {
	t.Parallel()
	t.Run("temp_dir", func(t *testing.T) {
		t.Parallel()
		f := newStateFixture(t)
		inv, stdout, stderr := f.inv("", "worktree-state")
		inv.TmpDir = filepath.Join(f.tmp, "missing")
		code, err := runWorktreeStateWith(context.Background(), inv, nil, defaultStateConfig())
		wantStateFailure(t, f, stateResult{code: code, err: err, stdout: stdout.String(), stderr: stderr.String()},
			"read failed in part index: temp-dir", errRead)
	})
	t.Run("relative_temp_dir", func(t *testing.T) {
		t.Parallel()
		f := newStateFixture(t)
		inv, stdout, stderr := f.inv("", "worktree-state")
		inv.TmpDir = "."
		code, err := runWorktreeStateWith(context.Background(), inv, nil, defaultStateConfig())
		wantStateFailure(t, f, stateResult{code: code, err: err, stdout: stdout.String(), stderr: stderr.String()},
			"read failed in part index: temp-dir", errRead)
	})
	t.Run("temp_dir_not_removed", func(t *testing.T) {
		t.Parallel()
		requireNonRoot(t)
		f := newStateFixture(t)
		cfg := defaultStateConfig()
		cfg.beforePart = func(p statePart) {
			if p != partSettings {
				return
			}
			// The copy cannot be removed from a directory without write
			// permission.
			for _, d := range stateLeftovers(t, f.tmp) {
				chmodForTest(t, filepath.Join(f.tmp, d), 0o500)
			}
		}
		r := f.runState(f.dir, cfg)
		if r.code != exitFail || r.stdout != "" || !errors.Is(r.err, errRead) {
			t.Errorf("worktree-state = %d, %v, stdout %q; want 1, errRead, nothing", r.code, r.err, r.stdout)
		}
		if want := "decide: worktree-state: read failed in part index: temp-dir\n"; r.stderr != want {
			t.Errorf("stderr = %q, want %q", r.stderr, want)
		}
	})
	t.Run("locate", func(t *testing.T) {
		t.Parallel()
		f := newStateFixture(t)
		wt := addLinkedWorktree(f)
		gitFile := filepath.Join(wt, ".git")
		data, err := os.ReadFile(gitFile) //nolint:gosec // the fixture's own .git file
		if err != nil {
			t.Fatal(err)
		}
		// git strips the trailing blank line; the location rule takes one
		// newline only and rejects the rest.
		if err := os.WriteFile(gitFile, append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
		f.gitIn(wt, "rev-parse", "--show-toplevel")
		wantStateFailure(t, f, f.runState(wt, defaultStateConfig()), "git failed: locate", errGit)
	})
}

// forgeCachedTree rewrites the root of the index's cached-tree extension to
// name tree, keeping every entry, and fixes the index's checksum: only
// git write-tree, which trusts a valid cached tree, sees the change.
func forgeCachedTree(c *stateCtx, tree string) {
	c.f.t.Helper()
	c.git("write-tree") // make the cached tree valid
	path := filepath.Join(c.gitDir, "index")
	data, err := os.ReadFile(path) //nolint:gosec // the fixture's own index
	if err != nil {
		c.f.t.Fatal(err)
	}
	// The fixture's index is version 2 with SHA-1 IDs, and none of its paths
	// or IDs holds the bytes TREE, so the first match is the extension.
	if !bytes.HasPrefix(data, []byte("DIRC\x00\x00\x00\x02")) {
		c.f.t.Fatal("the index is not version 2")
	}
	ext := bytes.Index(data, []byte("TREE"))
	if ext < 0 {
		c.f.t.Fatal("the index has no cached-tree extension")
	}
	// TREE, a 4-byte length, then the root: an empty path, NUL, the entry
	// count, a space, the subtree count, a newline, and the tree's ID.
	root := ext + 8
	if data[root] != 0 {
		c.f.t.Fatal("the cached tree does not start with the root")
	}
	nl := bytes.IndexByte(data[root:], '\n')
	if nl < 0 || bytes.HasPrefix(data[root+1:], []byte("-1")) {
		c.f.t.Fatal("the root cached tree is not valid")
	}
	id, err := hex.DecodeString(tree)
	if err != nil || len(id) != sha1.Size {
		c.f.t.Fatalf("tree %q is not a SHA-1 ID", tree)
	}
	copy(data[root+nl+1:], id)
	sum := sha1.Sum(data[:len(data)-sha1.Size]) //nolint:gosec // git's index checksum is SHA-1
	copy(data[len(data)-sha1.Size:], sum[:])
	if err := os.WriteFile(path, data, 0o600); err != nil {
		c.f.t.Fatal(err)
	}
	if got := strings.TrimSpace(c.git("write-tree")); got != tree {
		c.f.t.Fatalf("write-tree = %s, want the forged %s", got, tree)
	}
}
