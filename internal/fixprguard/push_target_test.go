//go:build test

package fixprguard

import (
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
	"github.com/isseis/yt2column/internal/fixprguard/fixprguardtest"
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
// or one holding LF stops the baseline as a git failure before its ls-remote,
// whichever setting gave it, rather than falling through to a setting of
// lower priority. The baseline never pushes, so ls-remote is the only network
// command it could have run.
func TestPushTargetRejectsName(t *testing.T) {
	t.Parallel()
	const branchRemote = "[branch \"" + testBranch + "\"]\n\tremote = " + branchRemoteName + "\n"
	for _, tc := range []struct {
		name   string
		config string
	}{
		// Each name comes before a setting that would give a valid remote,
		// branch-remote, or before origin, so falling through would let the
		// baseline pass.
		{name: "dot_push_remote", config: "[branch \"" + testBranch + "\"]\n\tpushRemote = .\n" + branchRemote},
		{name: "option_push_default", config: "[remote]\n\tpushDefault = -" + pushDefaultName + "\n" + branchRemote},
		{name: "line_feed_branch_remote", config: "[branch \"" + testBranch + "\"]\n\tremote = \"" + branchRemoteName + "\\nx\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, _ := newPushTargetRepo(t)
			appendFile(t, filepath.Join(r.Dir, ".git", "config"), tc.config)
			w, router := newTestWorktree(t, r.Dir, r.Home)
			if _, err := w.Baseline(t.Context()); !errors.Is(err, ErrGitFailed) {
				t.Fatalf("Baseline = %v, want ErrGitFailed", err)
			}
			if slices.Contains(router.Calls, gitCommand+" ls-remote") {
				t.Errorf("Calls = %v, want no ls-remote", router.Calls)
			}
		})
	}
}

// gitConfigGetTarget is the push target as the tool read it before reading
// the settings from the listing: git config --get of each setting in turn,
// behind cmdrunner.GitHardening, taking the first answer that is not empty,
// origin without one, and the same rejected names. ok is false for a
// rejected name. Only the value of each setting comes from git; the order,
// the default, and the rejection are the earlier tool's logic, copied as the
// reference, which each row's wanted remote checks on its own.
func gitConfigGetTarget(t *testing.T, r *testRepo, branch string) (remote string, ok bool) {
	t.Helper()
	for _, key := range []string{"branch." + branch + ".pushRemote", "remote.pushDefault", "branch." + branch + ".remote"} {
		cmd := exec.Command(gitCommand, append(cmdrunner.GitHardening(), "config", "--get", key)...) //nolint:gosec // test oracle runs git with fixed arguments
		cmd.Dir = r.Dir
		cmd.Env = fixprguardtest.Env(r.Home, r.Dir)
		out, err := cmd.Output()
		if exitErr, isExit := errors.AsType[*exec.ExitError](err); isExit && exitErr.ExitCode() == 1 {
			continue
		}
		if err != nil {
			t.Fatalf("git config --get %s: %v", key, err)
		}
		if value := strings.TrimSuffix(string(out), "\n"); value != "" {
			remote = value
			break
		}
	}
	if remote == "" {
		remote = defaultRemote
	}
	if remote == "." || strings.HasPrefix(remote, "-") || strings.ContainsAny(remote, "\n\x00") {
		return "", false
	}
	return remote, true
}

// TestResolvePushTargetMatchesGitConfigGet: for the settings a configuration
// can spell in more than one way, resolvePushTarget on the listing the tool
// compares gives the target git config --get gives, and each row's wanted
// remote pins that the case reaches the reading it names.
func TestResolvePushTargetMatchesGitConfigGet(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		branch   string // switched to first when not testBranch
		config   string // appended to the repository's config
		included string // the file include.path names, when not empty
		want     string // "" for a rejected name
	}{
		{name: "repeated_name", config: "[remote]\n\tpushDefault = a\n\tpushDefault = b\n", want: "b"},
		{name: "letter_case", config: "[Remote]\n\tPUSHDEFAULT = a\n[branch \"Feature\"]\n\tpushRemote = c\n", want: "a"},
		{name: "no_value", config: "[branch \"" + testBranch + "\"]\n\tpushRemote\n[remote]\n\tpushDefault = a\n", want: "a"},
		{name: "empty_value", config: "[remote]\n\tpushDefault =\n[branch \"" + testBranch + "\"]\n\tremote = a\n", want: "a"},
		{name: "include", config: "[include]\n\tpath = ../../included\n", included: "[remote]\n\tpushDefault = a\n", want: "a"},
		{name: "include_on_branch", config: "[includeIf \"onbranch:" + testBranch + "\"]\n\tpath = ../../included\n", included: "[branch \"" + testBranch + "\"]\n\tpushRemote = a\n", want: "a"},
		{name: "empty_subsection", config: "[remote \"\"]\n\tpushDefault = a\n", want: testRemote},
		{name: "old_subsection_syntax", config: "[branch.Feature]\n\tpushRemote = a\n", want: "a"},
		{name: "branch_name_with_dot", branch: testBranch + ".a", config: "[branch \"" + testBranch + ".a\"]\n\tremote = a\n[branch \"" + testBranch + "\"]\n\tpushRemote = b\n", want: "a"},
		{name: "rejected_name", config: "[remote]\n\tpushDefault = -a\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t)
			branch := testBranch
			if tc.branch != "" {
				branch = tc.branch
				r.Git("switch", "-q", "-c", branch)
			}
			if tc.included != "" {
				writeFile(t, filepath.Join(filepath.Dir(r.Dir), "included"), tc.included)
			}
			appendFile(t, filepath.Join(r.Dir, ".git", "config"), tc.config)
			gitRemote, gitOK := gitConfigGetTarget(t, r, branch)
			_, items, err := configListDigest([]byte(r.ConfigList()), digestString(branch))
			if err != nil {
				t.Fatalf("configListDigest = %v", err)
			}
			target, err := resolvePushTarget(items, branch)
			if gitOK != (err == nil) || target.remote != gitRemote {
				t.Errorf("resolvePushTarget = %+v, %v; git config --get gives %q, ok %v", target, err, gitRemote, gitOK)
			}
			if target.remote != tc.want || (tc.want == "") != errors.Is(err, ErrGitFailed) {
				t.Errorf("resolvePushTarget = %+v, %v; want remote %q", target, err, tc.want)
			}
		})
	}
}
