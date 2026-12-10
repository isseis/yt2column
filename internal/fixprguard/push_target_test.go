//go:build test

package fixprguard

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The remotes a push target test adds besides origin, each a bare repository
// of its own, named after the setting that picks it.
const (
	pushRemoteName   = "push-remote"
	pushDefaultName  = "push-default"
	branchRemoteName = "branch-remote"
)

// newPushTargetRepo returns a test repository with the three remotes above
// added, without the branch settings the fixture's push -u wrote, and with a
// commit on HEAD that no remote has, so ls-remote on a remote the tool should
// not have picked never reads HEAD there. It returns each remote's bare
// repository by name, origin's included.
func newPushTargetRepo(t *testing.T) (*testRepo, map[string]string) {
	t.Helper()
	r := newTestRepo(t)
	r.Git("config", "--remove-section", "branch."+testBranch)
	remotes := map[string]string{testRemote: r.Remote}
	for _, name := range []string{pushRemoteName, pushDefaultName, branchRemoteName} {
		bare := filepath.Join(r.Home, name+".git")
		r.gitIn(r.Home, "init", "-q", "--bare", "--template=", bare)
		r.Git("remote", "add", name, bare)
		remotes[name] = bare
	}
	r.Write("docs/notes/target.md", "not pushed\n")
	r.CommitAll("not pushed")
	return r, remotes
}

// remoteBranch returns the feature branch's commit in a bare repository, or ""
// when it has none.
func (r *testRepo) remoteBranch(bare string) string {
	r.t.Helper()
	return strings.TrimSpace(r.gitIn(bare, "for-each-ref", "--format=%(objectname)", headsPrefix+testBranch))
}

// TestPushTarget: the merge gate reads the push target branch with ls-remote
// and pushes to it on the remote git would pick for the branch
// (branch.<b>.pushRemote, remote.pushDefault, branch.<b>.remote, then
// origin), skipping a name with no item or an empty last value and not
// reading remote..pushdefault (an empty subsection) as remote.pushDefault.
// Only the wanted remote holds HEAD before review-begin, so review-begin
// passes only when ls-remote reads that remote; the pushed commit must then
// reach that remote alone.
func TestPushTarget(t *testing.T) {
	t.Parallel()
	const (
		pushRemote   = "[branch \"" + testBranch + "\"]\n\tpushRemote = " + pushRemoteName + "\n"
		pushDefault  = "[remote]\n\tpushDefault = " + pushDefaultName + "\n"
		branchRemote = "[branch \"" + testBranch + "\"]\n\tremote = " + branchRemoteName + "\n"
	)
	for _, tc := range []struct {
		name   string
		config string
		want   string
	}{
		{name: "push_remote_first", config: branchRemote + pushDefault + pushRemote, want: pushRemoteName},
		{name: "push_default_without_push_remote", config: branchRemote + pushDefault, want: pushDefaultName},
		{name: "branch_remote_alone", config: branchRemote, want: branchRemoteName},
		{name: "origin_without_settings", want: testRemote},
		{name: "empty_push_remote_skipped", config: "[branch \"" + testBranch + "\"]\n\tpushRemote = \"\"\n" + pushDefault, want: pushDefaultName},
		{name: "empty_push_default_skipped", config: "[remote]\n\tpushDefault =\n" + branchRemote, want: branchRemoteName},
		// git config --get reads the last value of a name.
		{name: "last_value", config: "[branch \"" + testBranch + "\"]\n\tpushRemote = " + branchRemoteName + "\n" + pushRemote, want: pushRemoteName},
		{name: "empty_last_value_skipped", config: pushRemote + "[branch \"" + testBranch + "\"]\n\tpushRemote = \"\"\n" + pushDefault, want: pushDefaultName},
		{name: "empty_subsection_not_push_default", config: "[remote \"\"]\n\tpushDefault = " + pushDefaultName + "\n" + branchRemote, want: branchRemoteName},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, remotes := newPushTargetRepo(t)
			appendFile(t, filepath.Join(r.Dir, ".git", "config"), tc.config)
			r.Git("push", "-q", tc.want, "HEAD:"+headsPrefix+testBranch)
			w, _ := newTestWorktree(t, r.Dir, r.Home)
			base, err := w.ReviewBegin(t.Context())
			if err != nil {
				t.Fatalf("ReviewBegin = %v, want nil: ls-remote did not read %s", err, tc.want)
			}
			r.Write("docs/notes/gate.md", "gate\n")
			r.CommitAll("gate")
			head := r.Head()
			result, err := w.PushAfterBaseline(t.Context(), base)
			if err != nil || result.Commit != head {
				t.Fatalf("PushAfterBaseline = %+v, %v, want %s pushed", result, err, head)
			}
			for name, bare := range remotes {
				if got := r.remoteBranch(bare); (got == head) != (name == tc.want) {
					t.Errorf("remote %s branch = %q, HEAD %s, want HEAD only on %s", name, got, head, tc.want)
				}
			}
		})
	}
}

// TestPushTargetRejectsName: a remote name of ".", one that starts with "-",
// or one holding LF stops the baseline as a git failure before any ls-remote
// or push, whichever setting gave it, rather than falling through to a
// setting of lower priority.
func TestPushTargetRejectsName(t *testing.T) {
	t.Parallel()
	const branchRemote = "[branch \"" + testBranch + "\"]\n\tremote = " + branchRemoteName + "\n"
	for _, tc := range []struct {
		name   string
		config string
	}{
		// Each name comes before a setting that would pick a remote holding
		// HEAD, branch-remote, or before origin.
		{name: "dot_push_remote", config: "[branch \"" + testBranch + "\"]\n\tpushRemote = .\n" + branchRemote},
		{name: "option_push_default", config: "[remote]\n\tpushDefault = -" + pushDefaultName + "\n" + branchRemote},
		{name: "line_feed_branch_remote", config: "[branch \"" + testBranch + "\"]\n\tremote = \"" + branchRemoteName + "\\nx\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, _ := newPushTargetRepo(t)
			appendFile(t, filepath.Join(r.Dir, ".git", "config"), tc.config)
			r.Git("push", "-q", branchRemoteName, "HEAD:"+headsPrefix+testBranch)
			r.Git("push", "-q", testRemote, "HEAD:"+headsPrefix+testBranch)
			w, router := newTestWorktree(t, r.Dir, r.Home)
			if _, err := w.Baseline(t.Context()); !errors.Is(err, ErrGitFailed) {
				t.Fatalf("Baseline = %v, want ErrGitFailed", err)
			}
			for _, call := range []string{gitCommand + " ls-remote", gitCommand + " push"} {
				if slices.Contains(router.Calls, call) {
					t.Errorf("Calls = %v, want no %q", router.Calls, call)
				}
			}
		})
	}
}
