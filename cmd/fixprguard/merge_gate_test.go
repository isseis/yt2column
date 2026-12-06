//go:build test

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	cmdrunnertestutil "github.com/isseis/yt2column/internal/cmdrunner/testutil"
	"github.com/isseis/yt2column/internal/fixprguard"
)

// reviewBeginRecord is the path of review-begin's record file in repo.
func reviewBeginRecord(repo *testRepo) string {
	return filepath.Join(repo.Dir, ".git", "fixprguard-ignored-review-begin")
}

// TestReviewBeginCommand: review-begin prints exactly protocol, baseline and
// head, with the baseline's last field the SHA-256 of its own record file;
// it stops on a fork head and on a commit not pushed, writing no record.
func TestReviewBeginCommand(t *testing.T) {
	t.Parallel()
	t.Run("prints_the_baseline", func(t *testing.T) {
		t.Parallel()
		repo := newTestRepo(t)
		r := newTestRun(t, repo.Dir, repo.Home, []cmdrunnertestutil.Step{headStep(sameRepositoryHead)})
		if code := r.Run(t, args(cmdReviewBegin, testPR)...); code != exitContinue {
			t.Fatalf("review-begin: exit %d (%s)", code, r.Stderr)
		}
		var out map[string]any
		r.Decode(t, &out)
		token, _ := out["baseline"].(string)
		if _, err := fixprguard.ParseMergeGateBaseline(token); err != nil {
			t.Fatalf("baseline %q: %v", token, err)
		}
		record, err := os.ReadFile(reviewBeginRecord(repo))
		if err != nil {
			t.Fatalf("read review-begin record: %v", err)
		}
		sum := sha256.Sum256(record)
		if fields := strings.Split(token, "."); fields[len(fields)-1] != hex.EncodeToString(sum[:]) {
			t.Errorf("baseline's last field does not match the review-begin record's SHA-256")
		}
		delete(out, "baseline")
		want := map[string]any{
			"protocol": float64(fixprguard.Protocol),
			"head":     strings.TrimSpace(repo.Git("rev-parse", "HEAD")),
		}
		if !reflect.DeepEqual(out, want) {
			t.Errorf("output = %v, want %v", out, want)
		}
	})

	for _, tc := range []struct {
		name  string
		edit  func(repo *testRepo)
		gh    []cmdrunnertestutil.Step
		stop  string
		parts []string
	}{
		{
			name: "fork_head",
			gh:   []cmdrunnertestutil.Step{headStep(`{"isCrossRepository":true,"headRepository":{"id":"R_2"}}`)},
			stop: fixprguard.StopCrossRepository,
		},
		{
			name: "commit_not_pushed",
			edit: func(repo *testRepo) {
				repo.Write(testFile, "not pushed\n")
				repo.Git("commit", "-q", "-am", "not pushed")
			},
			gh:    []cmdrunnertestutil.Step{headStep(sameRepositoryHead)},
			stop:  fixprguard.StopGitStateChanged,
			parts: []string{fixprguard.PartRemote},
		},
		{
			// The work tree is checked before gh runs: the gh fake has no step.
			name: "uncommitted_change",
			edit: func(repo *testRepo) { repo.Write(testFile, "edited\n") },
			stop: fixprguard.StopDirtyWorkTree,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := newTestRepo(t)
			if tc.edit != nil {
				tc.edit(repo)
			}
			r := newTestRun(t, repo.Dir, repo.Home, tc.gh)
			if code := r.Run(t, args(cmdReviewBegin, testPR)...); code != exitStop {
				t.Fatalf("review-begin: exit %d, want %d (%s)", code, exitStop, r.Stderr)
			}
			var stopped stopJSON
			r.Decode(t, &stopped)
			if stopped.Stop != tc.stop || !slices.Equal(stopped.Parts, tc.parts) {
				t.Errorf("stop = %+v, want %s %v", stopped, tc.stop, tc.parts)
			}
			if _, err := os.Stat(reviewBeginRecord(repo)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("review-begin record: %v, want none", err)
			}
		})
	}
}

// gateRepo is a repository with review-begin's baseline and n commits after
// it.
func gateRepo(t *testing.T, n int) (*testRepo, fixprguard.Baseline) {
	t.Helper()
	repo := newTestRepo(t)
	base := repo.ReviewBegin()
	for i := range n {
		repo.Write(testFile, strings.Repeat("gate\n", i+1))
		repo.Git("commit", "-q", "-am", "gate")
	}
	return repo, base
}

// TestReviewCheckCommand: review-check prints exactly protocol, base, head
// and commits, runs no gh (the gh fake fails any call), and a head stop
// prints exactly the rule line.
func TestReviewCheckCommand(t *testing.T) {
	t.Parallel()
	t.Run("passes", func(t *testing.T) {
		t.Parallel()
		repo, base := gateRepo(t, 2)
		r := newTestRun(t, repo.Dir, repo.Home, nil)
		if code := r.Run(t, args(cmdReviewCheck, "--baseline", base.String())...); code != exitContinue {
			t.Fatalf("review-check: exit %d (%s)", code, r.Stderr)
		}
		var out map[string]any
		r.Decode(t, &out)
		want := map[string]any{
			"protocol": float64(fixprguard.Protocol),
			"base":     base.Commit(),
			"head":     strings.TrimSpace(repo.Git("rev-parse", "HEAD")),
			"commits":  float64(2),
		}
		if !reflect.DeepEqual(out, want) {
			t.Errorf("output = %v, want %v", out, want)
		}
	})

	t.Run("head_rule", func(t *testing.T) {
		t.Parallel()
		repo, base := gateRepo(t, 0)
		orphan := strings.TrimSpace(repo.Git("commit-tree", "HEAD^{tree}", "-m", "orphan"))
		repo.Git("reset", "-q", "--hard", orphan)
		r := newTestRun(t, repo.Dir, repo.Home, nil)
		if code := r.Run(t, args(cmdReviewCheck, "--baseline", base.String())...); code != exitStop {
			t.Fatalf("exit %d, want %d", code, exitStop)
		}
		want := "fixprguard: " + fixprguard.ErrGitStateChanged.Error() + ": " + fixprguard.PartHead + " (rule root-commit)\n"
		if got := r.Stderr.String(); got != want {
			t.Errorf("stderr = %q, want %q", got, want)
		}
	})
}

// TestReviewPushCommand: review-push prints exactly protocol, pushed and
// commit, refuses with a usage exit and no push when nothing follows the
// baseline, and names the rule push when the push itself fails.
func TestReviewPushCommand(t *testing.T) {
	t.Parallel()
	t.Run("pushes", func(t *testing.T) {
		t.Parallel()
		repo, base := gateRepo(t, 1)
		r := newTestRun(t, repo.Dir, repo.Home, nil)
		if code := r.Run(t, args(cmdReviewPush, "--baseline", base.String())...); code != exitContinue {
			t.Fatalf("review-push: exit %d (%s)", code, r.Stderr)
		}
		var out map[string]any
		r.Decode(t, &out)
		want := map[string]any{
			"protocol": float64(fixprguard.Protocol),
			"pushed":   true,
			"commit":   strings.TrimSpace(repo.Git("rev-parse", "HEAD")),
		}
		if !reflect.DeepEqual(out, want) {
			t.Errorf("output = %v, want %v", out, want)
		}
	})

	t.Run("head_rule", func(t *testing.T) {
		t.Parallel()
		repo, base := gateRepo(t, 0)
		orphan := strings.TrimSpace(repo.Git("commit-tree", "HEAD^{tree}", "-m", "orphan"))
		repo.Git("reset", "-q", "--hard", orphan)
		r := newTestRun(t, repo.Dir, repo.Home, nil)
		if code := r.Run(t, args(cmdReviewPush, "--baseline", base.String())...); code != exitStop {
			t.Fatalf("exit %d, want %d", code, exitStop)
		}
		want := "fixprguard: " + fixprguard.ErrGitStateChanged.Error() + ": " + fixprguard.PartHead + " (rule root-commit)\n"
		if got := r.Stderr.String(); got != want {
			t.Errorf("stderr = %q, want %q", got, want)
		}
	})

	t.Run("nothing_to_send", func(t *testing.T) {
		t.Parallel()
		repo, base := gateRepo(t, 0)
		r := newTestRun(t, repo.Dir, repo.Home, nil)
		if code := r.Run(t, args(cmdReviewPush, "--baseline", base.String())...); code != exitUsage {
			t.Errorf("review-push: exit %d, want %d (%s)", code, exitUsage, r.Stderr)
		}
	})

	t.Run("push_failure", func(t *testing.T) {
		t.Parallel()
		repo, base := gateRepo(t, 1)
		hooks := filepath.Join(filepath.Dir(repo.Dir), "remote.git", "hooks")
		repo.Write("../remote.git/hooks/pre-receive", "#!/bin/sh\nexit 1\n")
		if err := os.Chmod(filepath.Join(hooks, "pre-receive"), 0o700); err != nil {
			t.Fatal(err)
		}
		r := newTestRun(t, repo.Dir, repo.Home, nil)
		if code := r.Run(t, args(cmdReviewPush, "--baseline", base.String())...); code != exitStop {
			t.Fatalf("review-push: exit %d, want %d", code, exitStop)
		}
		var stopped stopJSON
		r.Decode(t, &stopped)
		if stopped.Stop != fixprguard.StopGitFailed || !strings.Contains(r.Stderr.String(), "push failed") {
			t.Errorf("stop = %+v, stderr %q, want git-failed naming push", stopped, r.Stderr)
		}
	})
}

// failingGit counts the git calls and fails each one.
type failingGit struct{ calls int }

func (g *failingGit) Run(context.Context, string, ...string) ([]byte, error) {
	g.calls++
	return nil, errors.New("git is not available in this test")
}

// TestOtherKindOfBaselineRejected: each subcommand that takes a baseline
// refuses the other kind's token as a usage error before any git runs. It
// runs at the top of a real work tree, so the .git checks pass and only the
// baseline's kind can refuse; the git runner fails and counts any call. Each
// row first shows that the same command line with its own kind of token gets
// past every usage check.
func TestOtherKindOfBaselineRejected(t *testing.T) {
	t.Parallel()
	round, gate := validBaseline(t), validMergeGateBaseline(t)
	repo := newTestRepo(t)
	commit := strings.Repeat("1", 40)
	for name, tc := range map[string]struct {
		line       func(token string) []string
		own, other string
	}{
		cmdInspect: {func(b string) []string {
			return args(cmdInspect, "--reviewer", testReviewer, "--baseline", b, testPR)
		}, round, gate},
		cmdFinish: {func(b string) []string {
			return args(cmdFinish, "--baseline", b, "--judged-set", strings.Repeat("a", 64), testPR)
		}, round, gate},
		cmdPush:        {func(b string) []string { return args(cmdPush, "--baseline", b, "--commit", commit) }, round, gate},
		cmdCheck:       {func(b string) []string { return args(cmdCheck, "--baseline", b, "--commit", commit) }, round, gate},
		cmdPushReview:  {func(b string) []string { return args(cmdPushReview, "--baseline", b, "--commit", commit) }, round, gate},
		cmdReviewCheck: {func(b string) []string { return args(cmdReviewCheck, "--baseline", b) }, gate, round},
		cmdReviewPush:  {func(b string) []string { return args(cmdReviewPush, "--baseline", b) }, gate, round},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run := func(token string) (int, int) {
				r := newTestRun(t, repo.Dir, repo.Home, nil)
				git := &failingGit{}
				r.git, r.gitList = git, git
				return r.Run(t, tc.line(token)...), git.calls
			}
			// The own kind gets past every usage check and stops later,
			// on the state the made-up token does not match.
			if code, _ := run(tc.own); code != exitStop {
				t.Fatalf("own kind of baseline: exit %d, want %d past the usage checks", code, exitStop)
			}
			if code, calls := run(tc.other); code != exitUsage || calls != 0 {
				t.Errorf("other kind of baseline: exit %d after %d git calls, want %d before any", code, calls, exitUsage)
			}
		})
	}
}
