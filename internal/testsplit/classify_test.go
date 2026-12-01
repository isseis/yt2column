//go:build test

package testsplit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
)

const (
	testBase      = "origin/main"
	testMergeBase = "1111111111111111111111111111111111111111"
	testTreeA     = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	testTreeB     = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// gitStep is one scripted git call, with the hardening options the tool puts
// before every subcommand.
func gitStep(out string, err error, args ...string) cmdrunnertestutil.Step {
	return cmdrunnertestutil.Step{Name: "git", Args: append(cmdrunner.GitHardening(), args...), Out: out, Err: err}
}

func mergeBaseStep(out string, err error) cmdrunnertestutil.Step {
	return gitStep(out, err, "merge-base", "--end-of-options", testBase, "HEAD")
}

func diffStep(out string, err error) cmdrunnertestutil.Step {
	return gitStep(out, err, "-c", "core.quotePath=false", "diff", "-z", "--no-renames", "--ignore-submodules=none", "--name-only", testMergeBase, "HEAD", "--")
}

func treeStep(rev, out string, err error) cmdrunnertestutil.Step {
	return gitStep(out, err, "rev-parse", "--verify", rev+"^{tree}")
}

func lsTreeStep(out string, err error) cmdrunnertestutil.Step {
	return gitStep(out, err, "ls-tree", "-r", "-z", "--name-only", "--full-tree", testMergeBase)
}

// healthyBaseTree is a base tree with a package (internal/gone) that HEAD no
// longer has.
const healthyBaseTree = "cmd/p/main.go\x00internal/gone/a.go\x00"

// smallBaseTree has the same deleted package within the small limits of
// TestClassifyFallback (19 bytes, one entry).
const smallBaseTree = "internal/gone/a.go\x00"

// testRepo returns a Repo over the fake module with the scripted git calls.
func testRepo(l *Lister, roots Roots, git cmdrunner.Runner, limits repoLimits) *Repo {
	return &Repo{
		git:    git,
		lists:  func(ctx context.Context) (Lists, error) { return ComputeLists(ctx, l, roots) },
		roots:  roots,
		limits: limits,
	}
}

// failingLister returns the fake module's lister whose js/wasm listing
// answers with out and err in place of the module's answer.
func failingLister(m *fakeModule, out string, err error) *Lister {
	l := m.lister()
	healthy := l.runner
	l.runner = func(p platform) cmdrunner.Runner {
		if p.GOOS == "js" {
			return fakeRunnerFunc(func(context.Context, string, ...string) ([]byte, error) {
				if err != nil {
					return nil, err
				}
				return []byte(out), nil
			})
		}
		return healthy(p)
	}
	return l
}

// blockingRunner waits until its context ends.
var blockingRunner = fakeRunnerFunc(func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
})

// readOutputs writes res to fresh files and returns their contents.
func readOutputs(t *testing.T, res Result) (result, head, deleted string) {
	t.Helper()
	dir := t.TempDir()
	files := OutputFiles{
		Result:         filepath.Join(dir, "result"),
		PkgDirs:        filepath.Join(dir, "pkg-dirs"),
		DeletedPkgDirs: filepath.Join(dir, "deleted-pkg-dirs"),
	}
	if err := WriteOutputs(files, res); err != nil {
		t.Fatalf("WriteOutputs: %v", err)
	}
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	return read(files.Result), read(files.PkgDirs), read(files.DeletedPkgDirs)
}

func TestClassifyFallback(t *testing.T) {
	m := newFakeModule(t)
	tenBytePath := strings.Repeat("x", 9) + "\x00" // 10 bytes
	small := defaultRepoLimits()
	small.maxListBytes = 20
	small.maxListEntries = 2

	ok := func(steps ...cmdrunnertestutil.Step) []cmdrunnertestutil.Step { return steps }
	healthy := func(diff string) []cmdrunnertestutil.Step {
		return ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep(diff, nil), lsTreeStep(healthyBaseTree, nil))
	}
	exit1 := errors.New("exit status 1")
	declaredWithoutD := fakeRoots
	declaredWithoutD.DevCommands = nil

	cases := []struct {
		name   string
		steps  []cmdrunnertestutil.Step
		lister *Lister
		roots  Roots
		limits repoLimits
		want   Reason
		jobs   Jobs
	}{
		{name: "classified", steps: healthy("internal/hp/a.go\x00"), want: ReasonNone, jobs: Jobs{Product: true}},
		{name: "merge_base_failed", steps: ok(mergeBaseStep("", exit1)), want: ReasonDiffFailed},
		{name: "merge_base_malformed", steps: ok(mergeBaseStep(testMergeBase, nil)), want: ReasonDiffFailed},
		{name: "merge_base_uppercase", steps: ok(mergeBaseStep(strings.ToUpper("abcdef"+testMergeBase[6:])+"\n", nil)), want: ReasonDiffFailed},
		{name: "diff_failed", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("", exit1)), want: ReasonDiffFailed},
		{name: "diff_without_final_nul", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("a.go", nil)), want: ReasonDiffFailed},
		{name: "diff_with_empty_path", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("a.go\x00\x00", nil)), want: ReasonDiffFailed},
		{name: "diff_over_runner_cap", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("", cmdrunner.ErrOutputTooLarge)), want: ReasonDiffTooLarge},
		// Two 10-byte paths sit exactly at both limits; one more byte or one
		// more path is over.
		{name: "diff_at_limits", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep(tenBytePath+tenBytePath, nil), lsTreeStep(smallBaseTree, nil)), limits: small, want: ReasonNone, jobs: Jobs{Product: true, Dev: true}},
		{name: "diff_one_byte_over", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep(tenBytePath+"y"+tenBytePath, nil)), limits: small, want: ReasonDiffTooLarge},
		{name: "diff_one_path_over", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("a\x00b\x00c\x00", nil)), limits: small, want: ReasonDiffTooLarge},
		{name: "empty_diff_same_trees", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("", nil), treeStep(testMergeBase, testTreeA+"\n", nil), treeStep("HEAD", testTreeA+"\n", nil), lsTreeStep(healthyBaseTree, nil)), want: ReasonNone},
		{name: "empty_diff_trees_differ", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("", nil), treeStep(testMergeBase, testTreeA+"\n", nil), treeStep("HEAD", testTreeB+"\n", nil)), want: ReasonDiffFailed},
		// Two equal but malformed tree lines must not read as "no change".
		{name: "empty_diff_trees_malformed", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("", nil), treeStep(testMergeBase, "\n", nil)), want: ReasonDiffFailed},
		{name: "empty_diff_head_tree_unreadable", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("", nil), treeStep(testMergeBase, testTreeA+"\n", nil), treeStep("HEAD", "", exit1)), want: ReasonDiffFailed},
		{name: "empty_diff_head_tree_malformed", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("", nil), treeStep(testMergeBase, testTreeA+"\n", nil), treeStep("HEAD", testTreeA, nil)), want: ReasonDiffFailed},
		{name: "empty_diff_tree_unreadable", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("", nil), treeStep(testMergeBase, "", exit1)), want: ReasonDiffFailed},
		{name: "ls_tree_over_runner_cap", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("a.md\x00", nil), lsTreeStep("", cmdrunner.ErrOutputTooLarge)), want: ReasonTreeFailed},
		{name: "ls_tree_failed", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("a.md\x00", nil), lsTreeStep("", exit1)), want: ReasonTreeFailed},
		{name: "ls_tree_malformed", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("a.md\x00", nil), lsTreeStep("a.go", nil)), want: ReasonTreeFailed},
		{name: "ls_tree_over_limit", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("a.md\x00", nil), lsTreeStep("a\x00b\x00c\x00", nil)), limits: small, want: ReasonTreeFailed},
		{name: "go_file_at_base_root", steps: ok(mergeBaseStep(testMergeBase+"\n", nil), diffStep("a.md\x00", nil), lsTreeStep("main.go\x00", nil)), want: ReasonTreeFailed},
		{name: "go_list_failed", steps: healthy("a.md\x00"), lister: failingLister(m, "", exit1), want: ReasonGoListFailed},
		{name: "go_list_outside", steps: healthy("a.md\x00"), lister: failingLister(m, filepath.Dir(m.root)+"\n", nil), want: ReasonGoListOutside},
		{name: "go_list_too_large", steps: healthy("a.md\x00"), lister: failingLister(m, "", cmdrunner.ErrOutputTooLarge), want: ReasonGoListTooLarge},
		{name: "undeclared_command", steps: healthy("a.md\x00"), roots: declaredWithoutD, want: ReasonUndeclaredCmd},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lister, roots, limits := tc.lister, tc.roots, tc.limits
			if lister == nil {
				lister = m.lister()
			}
			if roots.Product == nil {
				roots = fakeRoots
			}
			if limits == (repoLimits{}) {
				limits = defaultRepoLimits()
			}
			res := testRepo(lister, roots, cmdrunnertestutil.New(t, tc.steps...), limits).Classify(t.Context(), testBase)
			if res.Reason != tc.want {
				t.Fatalf("Reason = %q, want %q (detail %s)", res.Reason, tc.want, res.detail)
			}
			jobs := tc.jobs
			if tc.want != ReasonNone {
				jobs = Jobs{Product: true, Dev: true}
			}
			if res.Jobs != jobs {
				t.Errorf("Jobs = %+v, want %+v", res.Jobs, jobs)
			}
			_, head, deleted := readOutputs(t, res)
			switch {
			case tc.want != ReasonNone && (head != "" || deleted != ""):
				t.Errorf("lists after %s = %q, %q, want both empty", tc.want, head, deleted)
			case tc.want == ReasonNone && (head == "" || deleted != "internal/gone/\n"):
				t.Errorf("lists = %q, %q, want the HEAD list and \"internal/gone/\\n\"", head, deleted)
			}
		})
	}

	// Each subtest lets only the bound it checks end the hanging command in
	// time: the other bound is an hour. Classify runs in its own goroutine,
	// so its git runner is a plain function, never the fake that calls
	// t.Fatalf.
	within := func(t *testing.T, r *Repo) {
		t.Helper()
		done := make(chan Result, 1)
		go func() { done <- r.Classify(t.Context(), testBase) }()
		select {
		case res := <-done:
			if res.Reason != ReasonTimeout || res.Jobs != (Jobs{Product: true, Dev: true}) {
				t.Errorf("Classify = %q %+v, want timeout and both jobs", res.Reason, res.Jobs)
			}
		case <-time.After(30 * time.Second):
			t.Fatal("Classify did not stop at its time limit")
		}
	}

	t.Run("git_command_timeout", func(t *testing.T) {
		limits := defaultRepoLimits()
		limits.commandTimeout = time.Millisecond
		limits.totalTimeout = time.Hour
		within(t, testRepo(m.lister(), fakeRoots, blockingRunner, limits))
	})

	t.Run("tree_comparison_timeout", func(t *testing.T) {
		// An empty diff leads to the tree comparison, whose git hangs.
		git := fakeRunnerFunc(func(ctx context.Context, _ string, args ...string) ([]byte, error) {
			switch args[len(cmdrunner.GitHardening())] {
			case "merge-base":
				return []byte(testMergeBase + "\n"), nil
			case "rev-parse":
				<-ctx.Done()
				return nil, ctx.Err()
			default:
				return nil, nil
			}
		})
		limits := defaultRepoLimits()
		limits.commandTimeout = time.Millisecond
		limits.totalTimeout = time.Hour
		within(t, testRepo(m.lister(), fakeRoots, git, limits))
	})

	t.Run("total_timeout", func(t *testing.T) {
		l := m.lister()
		l.runner = func(platform) cmdrunner.Runner { return blockingRunner }
		l.limits.commandTimeout = time.Hour
		limits := defaultRepoLimits()
		limits.totalTimeout = 10 * time.Millisecond
		// git answers at once; go list hangs.
		git := fakeRunnerFunc(func(_ context.Context, _ string, args ...string) ([]byte, error) {
			switch args[len(cmdrunner.GitHardening())] {
			case "merge-base":
				return []byte(testMergeBase + "\n"), nil
			case "ls-tree":
				return []byte(healthyBaseTree), nil
			default:
				return []byte("a.md\x00"), nil
			}
		})
		within(t, testRepo(l, fakeRoots, git, limits))
	})
}

func TestClassifyOutputFiles(t *testing.T) {
	m := newFakeModule(t)
	steps := []cmdrunnertestutil.Step{mergeBaseStep(testMergeBase+"\n", nil), diffStep("internal/hd/a.go\x00", nil), lsTreeStep(healthyBaseTree, nil)}
	res := testRepo(m.lister(), fakeRoots, cmdrunnertestutil.New(t, steps...), defaultRepoLimits()).Classify(t.Context(), testBase)

	t.Run("written", func(t *testing.T) {
		result, head, _ := readOutputs(t, res)
		if want := "product=false\ndev=true\nreason=none\n"; result != want {
			t.Errorf("result = %q, want %q", result, want)
		}
		// The deleted list is checked by every classified row of
		// TestClassifyFallback.
		if !strings.Contains(head, "internal/hd/\n") || !strings.HasPrefix(head, "cmd/d/\n") {
			t.Errorf("HEAD list = %q, want the module's directories, sorted", head)
		}
	})

	t.Run("failure_always_runs_both", func(t *testing.T) {
		// A failure that says it runs no job is still written as both.
		result, _, _ := readOutputs(t, Result{Reason: ReasonTimeout})
		if want := "product=true\ndev=true\nreason=timeout\n"; result != want {
			t.Errorf("result = %q, want %q", result, want)
		}
	})

	t.Run("same_file_refused", func(t *testing.T) {
		// Each case returns the three paths under its own directory; the
		// files the case makes exist, the others are written fresh.
		file := func(t *testing.T, path string) string {
			t.Helper()
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			return path
		}
		link := func(t *testing.T, target, path string) string {
			t.Helper()
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			return path
		}
		cases := map[string]func(t *testing.T, dir string) OutputFiles{
			"same_spelling": func(_ *testing.T, dir string) OutputFiles {
				return OutputFiles{Result: dir + "/result", PkgDirs: dir + "/h", DeletedPkgDirs: dir + "/h"}
			},
			"unclean_spelling": func(_ *testing.T, dir string) OutputFiles {
				return OutputFiles{Result: dir + "/result", PkgDirs: dir + "/h", DeletedPkgDirs: dir + "/./x/../h"}
			},
			"relative_and_absolute": func(t *testing.T, dir string) OutputFiles {
				t.Chdir(dir)
				return OutputFiles{Result: dir + "/result", PkgDirs: "h", DeletedPkgDirs: dir + "/h"}
			},
			"linked_directory_new_file": func(t *testing.T, dir string) OutputFiles {
				if err := os.Mkdir(dir+"/real", 0o700); err != nil {
					t.Fatal(err)
				}
				link(t, dir+"/real", dir+"/linked")
				return OutputFiles{Result: dir + "/result", PkgDirs: dir + "/linked/lists", DeletedPkgDirs: dir + "/real/lists"}
			},
			"linked_file": func(t *testing.T, dir string) OutputFiles {
				return OutputFiles{Result: dir + "/result", PkgDirs: file(t, dir+"/lists"), DeletedPkgDirs: link(t, dir+"/lists", dir+"/link")}
			},
			"list_linked_to_old_result": func(t *testing.T, dir string) OutputFiles {
				return OutputFiles{Result: file(t, dir+"/result"), PkgDirs: link(t, dir+"/result", dir+"/link"), DeletedPkgDirs: dir + "/d"}
			},
			"result_as_list": func(_ *testing.T, dir string) OutputFiles {
				return OutputFiles{Result: dir + "/result", PkgDirs: dir + "/result", DeletedPkgDirs: dir + "/d"}
			},
		}
		for name, setup := range cases {
			t.Run(name, func(t *testing.T) {
				dir, err := filepath.EvalSymlinks(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				files := setup(t, dir)
				if err := WriteOutputs(files, res); !errors.Is(err, errSamePath) {
					t.Fatalf("WriteOutputs = %v, want errSamePath", err)
				}
				for _, p := range []string{files.Result, files.PkgDirs, files.DeletedPkgDirs} {
					if data, err := os.ReadFile(p); err == nil && len(data) != 0 {
						t.Errorf("%s was written: %q", p, data)
					}
				}
			})
		}
	})

	t.Run("no_reason_refused", func(t *testing.T) {
		dir := t.TempDir()
		files := OutputFiles{Result: filepath.Join(dir, "result"), PkgDirs: filepath.Join(dir, "h"), DeletedPkgDirs: filepath.Join(dir, "d")}
		if err := os.WriteFile(files.Result, []byte("product=false\ndev=false\nreason=none\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := WriteOutputs(files, Result{}); !errors.Is(err, errNoReason) {
			t.Fatalf("WriteOutputs of a zero Result = %v, want errNoReason", err)
		}
		if _, err := os.Stat(files.Result); err == nil {
			t.Error("a result file is left after a zero Result")
		}
	})

	// Each case leaves an old, well-formed result file in place first, unless
	// a directory takes the result path: a failure must leave no result file
	// to be read, old or new. A path under a missing directory cannot be
	// created, and a non-empty directory can be neither renamed over nor
	// removed.
	cases := []struct {
		name string
		// result, head, and deleted are the three paths under the test's
		// directory.
		result, head, deleted string
		// dirAt is a path made a non-empty directory before the call.
		dirAt string
		// written is the list file that is complete when the failure hits.
		written string
	}{
		{name: "head_list_not_created", result: "result", head: "missing/h", deleted: "d"},
		// A missing directory is found before anything is written.
		{name: "deleted_list_dir_missing", result: "result", head: "h", deleted: "missing/d"},
		{name: "deleted_list_rename_fails", result: "result", head: "h", deleted: "d", dirAt: "d", written: "h"},
		{name: "head_list_rename_fails", result: "result", head: "h", deleted: "d", dirAt: "h"},
		{name: "old_result_not_removed", result: "result", head: "h", deleted: "d", dirAt: "result"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			files := OutputFiles{
				Result:         filepath.Join(dir, tc.result),
				PkgDirs:        filepath.Join(dir, tc.head),
				DeletedPkgDirs: filepath.Join(dir, tc.deleted),
			}
			if tc.dirAt != "" {
				if err := os.MkdirAll(filepath.Join(dir, tc.dirAt, "keep"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if tc.dirAt != tc.result {
				if err := os.WriteFile(files.Result, []byte("product=false\ndev=false\nreason=none\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := WriteOutputs(files, res); err == nil {
				t.Fatal("WriteOutputs succeeded")
			}
			if info, err := os.Stat(files.Result); err == nil && info.Mode().IsRegular() {
				t.Errorf("a result file is left at %s", files.Result)
			}
			for _, list := range []string{tc.head, tc.deleted} {
				if list == tc.dirAt {
					continue // the directory the case put there
				}
				_, err := os.Stat(filepath.Join(dir, list))
				if written := list == tc.written; written != (err == nil) {
					t.Errorf("list %s exists = %t, want %t: only the lists before the failure are written", list, err == nil, written)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if strings.Contains(e.Name(), ".tmp-") {
					t.Errorf("temporary file %s is left", e.Name())
				}
			}
		})
	}
}

func TestClassifyLog(t *testing.T) {
	log := func(t *testing.T, res Result) []string {
		t.Helper()
		var buf bytes.Buffer
		if err := WriteLog(&buf, res); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
		for _, line := range lines {
			if !strings.HasPrefix(line, "testsplit: ") {
				t.Errorf("log line %q does not start with \"testsplit: \"", line)
			}
		}
		return lines
	}

	t.Run("fixed_lines_and_quoting", func(t *testing.T) {
		res := Result{
			Jobs:   Jobs{Product: true, Dev: true},
			Reason: ReasonNone,
			Decisions: []Decision{
				{Path: "::error::x.md", Rule: RuleNonCode},
				{Path: "internal/w/a\nb.go", Rule: RulePackage, Dir: "internal/w/", Jobs: Jobs{Product: true}},
				{Path: ".claude/c\t.md", Rule: RuleClaude, Jobs: Jobs{Dev: true}},
			},
		}
		want := []string{
			"testsplit: product=true dev=true reason=none",
			`testsplit: product first set by "internal/w/a\nb.go" rule=R4 dir="internal/w/"`,
			`testsplit: dev first set by ".claude/c\t.md" rule=R2`,
			`testsplit: path "::error::x.md" rule=R6 product=false dev=false`,
			`testsplit: path "internal/w/a\nb.go" rule=R4 dir="internal/w/" product=true dev=false`,
			`testsplit: path ".claude/c\t.md" rule=R2 product=false dev=true`,
		}
		if got := log(t, res); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("log =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("failure_line_one_runs_both", func(t *testing.T) {
		// A failure says it runs both jobs on line 1 too, whatever its Jobs.
		got := log(t, Result{Reason: ReasonTimeout})
		if got[0] != "testsplit: product=true dev=true reason=timeout" {
			t.Errorf("line 1 = %q, want both jobs", got[0])
		}
	})

	t.Run("no_path_sets_a_job", func(t *testing.T) {
		got := log(t, Result{Reason: ReasonNone, Decisions: []Decision{{Path: "a.md", Rule: RuleNonCode}}})
		if got[1] != "testsplit: product set by no path" || got[2] != "testsplit: dev set by no path" {
			t.Errorf("lines 2 and 3 = %q, %q", got[1], got[2])
		}
	})

	t.Run("path_limit", func(t *testing.T) {
		for _, n := range []int{maxLogPaths, maxLogPaths + 1} {
			decisions := make([]Decision, n)
			for i := range decisions {
				decisions[i] = Decision{Path: fmt.Sprintf("d/%d.md", i), Rule: RuleNonCode}
			}
			got := log(t, Result{Reason: ReasonNone, Decisions: decisions})
			paths := len(got) - 3
			more := got[len(got)-1] == "testsplit: 1 more paths not shown"
			switch {
			case n == maxLogPaths && (paths != maxLogPaths || more):
				t.Errorf("%d paths: %d path lines, more line %t; want %d and none", n, paths, more, maxLogPaths)
			case n > maxLogPaths && (paths != maxLogPaths+1 || !more):
				t.Errorf("%d paths: %d lines after the fixed ones, more line %t; want %d paths and the count", n, paths, more, maxLogPaths)
			}
		}
	})

	t.Run("go_list_stderr_head", func(t *testing.T) {
		// The standard error goes through the real lister, so the log shows
		// it only if Classify keeps the command's error in the chain.
		m := newFakeModule(t)
		stderr := "\n::error::" + strings.Repeat("e", maxDetailBytes)
		lister := failingLister(m, "", &cmdrunner.ExitError{Code: 1, Stderr: []byte(stderr)})
		steps := []cmdrunnertestutil.Step{mergeBaseStep(testMergeBase+"\n", nil), diffStep("a.md\x00", nil), lsTreeStep(healthyBaseTree, nil)}
		got := log(t, testRepo(lister, fakeRoots, cmdrunnertestutil.New(t, steps...), defaultRepoLimits()).Classify(t.Context(), testBase))
		want := []string{
			"testsplit: product=true dev=true reason=go_list_failed",
			"testsplit: product set by reason go_list_failed",
			"testsplit: dev set by reason go_list_failed",
			fmt.Sprintf("testsplit: detail %q", stderr[:maxDetailBytes]),
		}
		if !slices.Equal(got, want) {
			t.Errorf("log = %.300q..., want the three fixed lines and the quoted first %d bytes of standard error", got, maxDetailBytes)
		}
	})
}
