//go:build test

package fixprguard

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// mergeGate is a merge gate run: review-begin's baseline taken on a pushed
// commit that is not the repository's first, so a line that misses it still
// has commits to walk.
type mergeGate struct {
	r    *testRepo
	base Baseline
}

// newMergeGate builds the run on r, with n gate commits after the baseline's
// commit.
func newMergeGate(t *testing.T, r *testRepo, n int) mergeGate {
	t.Helper()
	r.Write("docs/notes/base.md", "base\n")
	r.CommitAll("base")
	r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	base, err := w.ReviewBegin(t.Context())
	if err != nil {
		t.Fatalf("ReviewBegin: %v", err)
	}
	g := mergeGate{r: r, base: base}
	g.addGateCommits(n)
	return g
}

// recordPath is the path of a record file in r's git directory.
func recordPath(r *testRepo, name string) string { return filepath.Join(r.Dir, ".git", name) }

// addGateCommits commits n times on HEAD.
func (g mergeGate) addGateCommits(n int) {
	for i := range n {
		g.r.Write("docs/notes/gate.md", fmt.Sprintf("gate %d after %s\n", i, g.r.Head()))
		g.r.CommitAll("gate")
	}
}

// mergeOnHead makes HEAD a merge commit of a side branch made at HEAD.
func (g mergeGate) mergeOnHead() {
	g.r.Git("switch", "-q", "-c", "side")
	g.r.Write("docs/notes/side.md", "side\n")
	g.r.CommitAll("side")
	g.r.Git("switch", "-q", testBranch)
	g.r.Write("docs/notes/main.md", "main\n")
	g.r.CommitAll("main")
	g.r.Git("merge", "-q", "--no-ff", "-m", "merge", "side")
}

// wantLineRule fails unless err is a head stop for rule, a rule the
// published list (which the guide is checked against) names.
func wantLineRule(t *testing.T, err error, rule lineRule) {
	t.Helper()
	wantStateParts(t, err, PartHead)
	if stateErr, ok := errors.AsType[*GitStateError](err); ok && stateErr.Rule != string(rule) {
		t.Errorf("rule = %q, want %q", stateErr.Rule, rule)
	}
	if !slices.Contains(HeadLineRules(), string(rule)) {
		t.Errorf("rule %q is not in HeadLineRules", rule)
	}
}

// wantNoRule fails unless err is a GitStateError without a rule.
func wantNoRule(t *testing.T, err error) {
	t.Helper()
	if stateErr, ok := errors.AsType[*GitStateError](err); !ok || stateErr.Rule != "" {
		t.Errorf("err = %v, want a GitStateError without a rule", err)
	}
}

// failRemotePushes makes the remote refuse every push.
func failRemotePushes(t *testing.T, r *testRepo) {
	t.Helper()
	hooks := filepath.Join(r.Remote, "hooks")
	if err := os.MkdirAll(hooks, testDirMode); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(hooks, "pre-receive"), "#!/bin/sh\nexit 1\n")
	chmod(t, filepath.Join(hooks, "pre-receive"), 0o700)
}

// wantInvalidInput fails unless err is ErrInvalidInput.
func wantInvalidInput(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("err = %v, want ErrInvalidInput", err)
	}
}

// TestGitStateErrorText: the one-line diagnostic is the output contract for a
// head stop (a fixed rule word and never a SHA), so its wording is checked.
func TestGitStateErrorText(t *testing.T) {
	t.Parallel()
	plain := &GitStateError{Parts: []string{PartConfig}}
	if got, want := plain.Error(), ErrGitStateChanged.Error()+": config"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	ruled := lineError(lineTooLong)
	if got, want := ruled.Error(), ErrGitStateChanged.Error()+": head (rule "+string(lineTooLong)+")"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	// The rules must be told apart by name alone.
	rules := HeadLineRules()
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(rules)))); distinct != len(rules) {
		t.Errorf("HeadLineRules() = %v, want distinct names", rules)
	}
}

func TestReviewBegin(t *testing.T) {
	t.Parallel()
	t.Run("pushed_head", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
		// Records of a /fixpr round must survive a merge gate run.
		writeFile(t, recordPath(r, ignoredBeginRecord), "round begin\n")
		writeFile(t, recordPath(r, ignoredStopRecord), "round stop\n")
		writeFile(t, recordPath(r, ignoredReviewStopRecord), "earlier gate\n")
		w, _ := newTestWorktree(t, r.Dir, r.Home)
		base, err := w.ReviewBegin(t.Context())
		if err != nil {
			t.Fatalf("ReviewBegin: %v", err)
		}
		if base.Commit() != r.Head() {
			t.Errorf("baseline commit = %s, want HEAD %s", base.Commit(), r.Head())
		}
		if _, err := ParseMergeGateBaseline(base.String()); err != nil {
			t.Errorf("ParseMergeGateBaseline(token) = %v", err)
		}
		if _, err := os.Lstat(recordPath(r, ignoredReviewBeginRecord)); err != nil {
			t.Errorf("review-begin record: %v", err)
		}
		if _, err := os.Lstat(recordPath(r, ignoredReviewStopRecord)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("earlier review-stop record: %v, want removed", err)
		}
		for name, want := range map[string]string{ignoredBeginRecord: "round begin\n", ignoredStopRecord: "round stop\n"} {
			if got, err := os.ReadFile(recordPath(r, name)); err != nil || string(got) != want {
				t.Errorf("%s = %q, %v, want %q kept", name, got, err, want)
			}
		}
	})

	t.Run("begin_keeps_the_merge_gate_records", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		writeFile(t, recordPath(r, ignoredReviewBeginRecord), "gate begin\n")
		writeFile(t, recordPath(r, ignoredReviewStopRecord), "gate stop\n")
		mustBaseline(t, r.Dir, r.Home)
		for name, want := range map[string]string{ignoredReviewBeginRecord: "gate begin\n", ignoredReviewStopRecord: "gate stop\n"} {
			if got, err := os.ReadFile(recordPath(r, name)); err != nil || string(got) != want {
				t.Errorf("%s = %q, %v, want %q kept", name, got, err, want)
			}
		}
	})

	t.Run("uncommitted_change", func(t *testing.T) {
		t.Parallel()
		r := newTestRepo(t)
		r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
		r.Write(testFile, "edited\n")
		w, _ := newTestWorktree(t, r.Dir, r.Home)
		if _, err := w.ReviewBegin(t.Context()); !errors.Is(err, ErrDirtyWorkTree) {
			t.Errorf("ReviewBegin = %v, want ErrDirtyWorkTree", err)
		}
	})

	for _, tc := range []struct {
		name string
		edit func(r *testRepo)
	}{
		{name: "commit_not_pushed", edit: func(r *testRepo) {
			r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
			r.Write(testFile, "not pushed\n")
			r.CommitAll("not pushed")
		}},
		{name: "branch_not_on_the_remote", edit: func(r *testRepo) {
			r.Git("push", "-q", testRemote, ":"+headsPrefix+testBranch)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			tc.edit(r)
			w, router := newTestWorktree(t, r.Dir, r.Home)
			_, err := w.ReviewBegin(t.Context())
			wantStateParts(t, err, PartRemote)
			if _, err := os.Lstat(recordPath(r, ignoredReviewBeginRecord)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("review-begin record: %v, want none written", err)
			}
			// The push target is compared before the target files are
			// listed: the push target read is the last git that runs.
			if last := router.Calls[len(router.Calls)-1]; last != gitCommand+" ls-remote" {
				t.Errorf("last git call = %q, want the push target read: %v", last, router.Calls)
			}
		})
	}
}

func TestCheckAfterBaselineLine(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		edit    func(g mergeGate)
		commits int      // the commits after the baseline's commit, when it passes
		rule    lineRule // the head rule it stops on, when it does not
	}{
		{name: "head_is_the_baseline"},
		{name: "one_commit", edit: func(g mergeGate) { g.addGateCommits(1) }, commits: 1},
		{name: "at_the_limit", edit: func(g mergeGate) { g.addGateCommits(maxReviewCommits) }, commits: maxReviewCommits},
		{name: "over_the_limit", edit: func(g mergeGate) { g.addGateCommits(maxReviewCommits + 1) }, rule: lineTooLong},
		{name: "head_is_a_merge", edit: func(g mergeGate) { g.mergeOnHead() }, rule: lineMergeCommit},
		{name: "merge_inside_the_line", edit: func(g mergeGate) {
			g.mergeOnHead()
			g.addGateCommits(1)
		}, rule: lineMergeCommit},
		{name: "head_has_no_parent", edit: func(g mergeGate) {
			orphan := strings.TrimSpace(g.r.Git("commit-tree", "HEAD^{tree}", "-m", "orphan"))
			g.r.Git("reset", "-q", "--hard", orphan)
		}, rule: lineRootCommit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := newMergeGate(t, newTestRepo(t), 0)
			if tc.edit != nil {
				tc.edit(g)
			}
			w, router := newTestWorktree(t, g.r.Dir, g.r.Home)
			got, err := w.CheckAfterBaseline(t.Context(), g.base)
			if tc.rule != "" {
				wantLineRule(t, err, tc.rule)
				return
			}
			want := ReviewState{Protocol: Protocol, Base: g.base.head, Head: g.r.Head(), Commits: tc.commits}
			if err != nil || got != want {
				t.Fatalf("CheckAfterBaseline = %+v, %v, want %+v", got, err, want)
			}
			if indexOf(router.Calls, gitCommand+" ls-remote") >= 0 {
				t.Errorf("read the push target: %v", router.Calls)
			}
		})
	}
}

// TestCheckAfterBaselineMergeBase: the baseline's commit itself is not
// checked, so a baseline taken on a merge (main taken into the branch) passes
// with no commit and with commits after it.
func TestCheckAfterBaselineMergeBase(t *testing.T) {
	t.Parallel()
	for _, n := range []int{0, 1} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			mergeGate{r: r}.mergeOnHead()
			r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
			w, _ := newTestWorktree(t, r.Dir, r.Home)
			base, err := w.ReviewBegin(t.Context())
			if err != nil {
				t.Fatalf("ReviewBegin: %v", err)
			}
			mergeGate{r: r, base: base}.addGateCommits(n)
			got, err := w.CheckAfterBaseline(t.Context(), base)
			if err != nil || got.Commits != n {
				t.Errorf("CheckAfterBaseline = %+v, %v, want %d commits", got, err, n)
			}
		})
	}
}

func TestCheckAfterBaselineStops(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		edit  func(g mergeGate)
		parts []string
		layer stopLayer
	}{
		{name: "branch_switched_onto_a_merge", edit: func(g mergeGate) {
			// HEAD would fail its line too; the branch is reported alone.
			g.mergeOnHead()
			g.r.Git("switch", "-q", "-c", "other")
		}, parts: []string{PartBranch}},
		{name: "config_changed", edit: func(g mergeGate) {
			g.r.Git("config", "remote."+testRemote+".receivepack", "evil")
		}, parts: []string{PartConfig}, layer: layerList},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := newMergeGate(t, newTestRepo(t), 1)
			tc.edit(g)
			w, router := newTestWorktree(t, g.r.Dir, g.r.Home)
			_, err := w.CheckAfterBaseline(t.Context(), g.base)
			wantStateParts(t, err, tc.parts...)
			wantNoRule(t, err)
			wantLayer(t, tc.layer, router.Calls)
		})
	}

	t.Run("target_file_writes_the_review_stop_record", func(t *testing.T) {
		t.Parallel()
		r := ignoringRepo(t, "build/")
		g := newMergeGate(t, r, 1)
		r.Write("build/x.go", "package x\n")
		w, _ := newTestWorktree(t, r.Dir, r.Home)
		_, err := w.CheckAfterBaseline(t.Context(), g.base)
		wantStateParts(t, err, PartIgnored)
		if _, err := os.Lstat(recordPath(r, ignoredReviewStopRecord)); err != nil {
			t.Errorf("review-stop record: %v", err)
		}
		if _, err := os.Lstat(recordPath(r, ignoredStopRecord)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("round stop record: %v, want none", err)
		}
	})

	t.Run("below_the_top", func(t *testing.T) {
		t.Parallel()
		g := newMergeGate(t, newTestRepo(t), 1)
		w, router := newTestWorktree(t, filepath.Join(g.r.Dir, "docs"), g.r.Home)
		_, err := w.CheckAfterBaseline(t.Context(), g.base)
		wantInvalidInput(t, err)
		wantLayer(t, layerFiles, router.Calls)
	})

	t.Run("git_file_malformed", func(t *testing.T) {
		t.Parallel()
		// A .git in another shape is a changed state, not a usage error.
		g := newMergeGate(t, newTestRepo(t), 1)
		dir := t.TempDir()
		writeFile(t, filepath.Join(dir, ".git"), "not a gitdir line\n")
		w, router := newTestWorktree(t, dir, g.r.Home)
		_, err := w.CheckAfterBaseline(t.Context(), g.base)
		wantStateParts(t, err, PartConfig)
		wantLayer(t, layerFiles, router.Calls)
	})
}

func TestPushAfterBaseline(t *testing.T) {
	t.Parallel()
	t.Run("pushes_the_checked_head", func(t *testing.T) {
		t.Parallel()
		g := newMergeGate(t, newTestRepo(t), 2)
		w, _ := newTestWorktree(t, g.r.Dir, g.r.Home)
		got, err := w.PushAfterBaseline(t.Context(), g.base)
		want := PushResult{Protocol: Protocol, Pushed: true, Commit: g.r.Head()}
		if err != nil || got != want {
			t.Fatalf("PushAfterBaseline = %+v, %v, want %+v", got, err, want)
		}
		if remote := g.r.RemoteHead(); remote != want.Commit {
			t.Errorf("remote branch = %s, want %s", remote, want.Commit)
		}
	})

	t.Run("head_moved_after_the_check", func(t *testing.T) {
		t.Parallel()
		// HEAD moves after the push target is read; the push still sends the
		// OID that was checked.
		g := newMergeGate(t, newTestRepo(t), 1)
		checked := g.r.Head()
		w, router := newTestWorktree(t, g.r.Dir, g.r.Home)
		router.Before = map[string]func(){gitCommand + " push": func() { g.addGateCommits(1) }}
		got, err := w.PushAfterBaseline(t.Context(), g.base)
		if err != nil || got.Commit != checked {
			t.Fatalf("PushAfterBaseline = %+v, %v, want the checked commit %s", got, err, checked)
		}
		if g.r.Head() == checked {
			t.Fatal("HEAD did not move before the push")
		}
		if remote := g.r.RemoteHead(); remote != checked {
			t.Errorf("remote branch = %s, want the checked %s", remote, checked)
		}
	})

	t.Run("explicit_refspec", func(t *testing.T) {
		t.Parallel()
		// A configured push refspec would send the branch elsewhere, and
		// followTags would send a tag of the gate commit along.
		r := newTestRepo(t)
		r.Git("config", "remote."+testRemote+".push", headsPrefix+"*:"+headsPrefix+"other/*")
		r.Git("config", "push.followTags", "true")
		g := newMergeGate(t, r, 1)
		r.Git("tag", "-a", "-m", "agent tag", "agent-tag", r.Head())
		w, _ := newTestWorktree(t, r.Dir, r.Home)
		if _, err := w.PushAfterBaseline(t.Context(), g.base); err != nil {
			t.Fatalf("PushAfterBaseline = %v", err)
		}
		if got := r.RemoteHead(); got != r.Head() {
			t.Errorf("remote branch = %s, want %s", got, r.Head())
		}
		if refs := r.gitIn(r.Remote, "for-each-ref", "--format=%(refname)", headsPrefix+"other/", "refs/tags/"); refs != "" {
			t.Errorf("pushed more than the branch: %q", refs)
		}
	})

	// A failed push and a failed push target read are both git failures; the
	// rule word in the diagnostic, the output contract the runpr document
	// reports by, tells them apart.
	t.Run("push_failure", func(t *testing.T) {
		t.Parallel()
		g := newMergeGate(t, newTestRepo(t), 1)
		failRemotePushes(t, g.r)
		w, _ := newTestWorktree(t, g.r.Dir, g.r.Home)
		_, err := w.PushAfterBaseline(t.Context(), g.base)
		if !errors.Is(err, ErrGitFailed) || !strings.Contains(err.Error(), "push failed") {
			t.Errorf("PushAfterBaseline = %v, want a git failure of push", err)
		}
	})

	t.Run("ls_remote_failure", func(t *testing.T) {
		t.Parallel()
		g := newMergeGate(t, newTestRepo(t), 1)
		w, router := newTestWorktree(t, g.r.Dir, g.r.Home)
		router.Before = map[string]func(){gitCommand + " ls-remote": func() {
			if err := os.Rename(g.r.Remote, g.r.Remote+".gone"); err != nil {
				t.Fatal(err)
			}
		}}
		_, err := w.PushAfterBaseline(t.Context(), g.base)
		if !errors.Is(err, ErrGitFailed) || !strings.Contains(err.Error(), "ls-remote failed") || strings.Contains(err.Error(), "push") {
			t.Errorf("PushAfterBaseline = %v, want a git failure of ls-remote, not of push", err)
		}
	})
}

func TestPushAfterBaselineStops(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		commits int
		edit    func(g mergeGate)
		below   bool      // run from a directory below the top
		layer   stopLayer // the git calls the stop allows
		check   func(t *testing.T, err error)
	}{
		{name: "nothing_to_send", check: func(t *testing.T, err error) { t.Helper(); wantInvalidInput(t, err) }},
		{name: "nothing_to_send_and_branch_switched", edit: func(g mergeGate) {
			// The refusal comes after the comparison, so a changed state is
			// reported as such even with nothing to send.
			g.r.Git("switch", "-q", "-c", "other")
		}, check: func(t *testing.T, err error) { t.Helper(); wantStateParts(t, err, PartBranch) }},
		{
			name: "below_the_top", commits: 1, below: true, layer: layerFiles,
			check: func(t *testing.T, err error) { t.Helper(); wantInvalidInput(t, err) },
		},
		{name: "remote_moved_on", commits: 1, edit: func(g mergeGate) {
			g.r.Git("push", "-q", testRemote, g.r.Head()+":"+headsPrefix+testBranch)
			g.addGateCommits(1)
		}, check: func(t *testing.T, err error) { t.Helper(); wantStateParts(t, err, PartRemote) }},
		{name: "config_changed", commits: 1, edit: func(g mergeGate) {
			g.r.Git("config", "remote."+testRemote+".receivepack", "evil")
		}, layer: layerList, check: func(t *testing.T, err error) { t.Helper(); wantStateParts(t, err, PartConfig) }},
		{name: "head_rule", commits: 1, edit: func(g mergeGate) { g.mergeOnHead() }, check: func(t *testing.T, err error) {
			t.Helper()
			wantLineRule(t, err, lineMergeCommit)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := newMergeGate(t, newTestRepo(t), tc.commits)
			if tc.edit != nil {
				tc.edit(g)
			}
			remote := g.r.RemoteHead()
			dir := g.r.Dir
			if tc.below {
				dir = filepath.Join(g.r.Dir, "docs")
			}
			w, router := newTestWorktree(t, dir, g.r.Home)
			_, err := w.PushAfterBaseline(t.Context(), g.base)
			tc.check(t, err)
			wantLayer(t, tc.layer, router.Calls)
			if indexOf(router.Calls, gitCommand+" push") >= 0 {
				t.Errorf("pushed: %v", router.Calls)
			}
			if got := g.r.RemoteHead(); got != remote {
				t.Errorf("remote moved to %s", got)
			}
		})
	}
}

// TestBaselineKindRefused: each subcommand family refuses the other's
// baseline, both as a token and as a value, before any git runs.
func TestBaselineKindRefused(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t)
	r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
	round := mustBaseline(t, r.Dir, r.Home)
	w, _ := newTestWorktree(t, r.Dir, r.Home)
	gate, err := w.ReviewBegin(t.Context())
	if err != nil {
		t.Fatalf("ReviewBegin: %v", err)
	}

	if _, err := ParseMergeGateBaseline(round.String()); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("ParseMergeGateBaseline(begin's token) = %v, want ErrInvalidInput", err)
	}
	if _, err := ParseBaseline(gate.String()); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("ParseBaseline(review-begin's token) = %v, want ErrInvalidInput", err)
	}

	head := r.Head()
	judged := JudgedSetID(strings.Repeat("a", digestLength))
	pr, err := ParsePRNumber("1")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		call func(w *Worktree) error
	}{
		{"Inspect", func(w *Worktree) error { _, err := w.Inspect(t.Context(), gate, nil); return err }},
		{"Finish", func(w *Worktree) error {
			_, err := w.Finish(t.Context(), gate, judged, FinishRequest{PR: pr})
			return err
		}},
		{"Push", func(w *Worktree) error { _, err := w.Push(t.Context(), gate, head); return err }},
		{"CheckReviewState", func(w *Worktree) error { _, err := w.CheckReviewState(t.Context(), gate, head); return err }},
		{"PushReviewed", func(w *Worktree) error { _, err := w.PushReviewed(t.Context(), gate, head); return err }},
		{"CheckAfterBaseline", func(w *Worktree) error { _, err := w.CheckAfterBaseline(t.Context(), round); return err }},
		{"PushAfterBaseline", func(w *Worktree) error { _, err := w.PushAfterBaseline(t.Context(), round); return err }},
		{"CheckAfterBaseline/zero", func(w *Worktree) error { _, err := w.CheckAfterBaseline(t.Context(), Baseline{}); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, router := newTestWorktree(t, r.Dir, r.Home)
			wantInvalidInput(t, tc.call(w))
			wantLayer(t, layerFiles, router.Calls)
		})
	}
}
