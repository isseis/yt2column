//go:build test

package gitmerge

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

const testDirMode = 0o750

// testRepo is an isolated temporary git repository whose git commands ignore
// user and system configuration so tests can run in parallel.
type testRepo struct {
	t    *testing.T
	Dir  string
	Home string
	Env  []string
}

func newTestRepo(t *testing.T) *testRepo {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "repo")
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatalf("mkdir home: %v", err)
	}
	env := slices.DeleteFunc(cmdrunner.GitEnv(os.Environ()), func(entry string) bool {
		return strings.HasPrefix(entry, "HOME=") || strings.HasPrefix(entry, "XDG_CONFIG_HOME=")
	})
	env = append(env,
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_ATTR_NOSYSTEM=1",
	)
	r := &testRepo{t: t, Dir: dir, Home: home, Env: env}
	r.gitIn(root, "init", "-q", "--template=", "-b", "main", dir)
	r.Git("config", "user.name", "Test")
	r.Git("config", "user.email", "test@example.com")
	r.Git("config", "commit.gpgSign", "false")
	r.Git("config", "core.ignorecase", "false")
	r.Git("config", "gc.auto", "0")
	r.Git("config", "maintenance.auto", "false")
	return r
}

func (r *testRepo) Git(args ...string) string {
	r.t.Helper()
	return r.gitIn(r.Dir, args...)
}

func (r *testRepo) gitIn(dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...) //nolint:gosec // test setup runs git with fixed arguments
	cmd.Dir = dir
	cmd.Env = r.Env
	out, err := cmd.Output()
	if err != nil {
		stderr := ""
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			stderr = string(exitErr.Stderr)
		}
		r.t.Fatalf("git %v: %v: %s", args, err, stderr)
	}
	return strings.TrimSuffix(string(out), "\n")
}

// GitFunc returns a GitFunc running hardened git in dir (r.Dir when empty).
func (r *testRepo) GitFunc(dir string) GitFunc {
	if dir == "" {
		dir = r.Dir
	}
	runner := cmdrunner.NewOS(cmdrunner.Options{Dir: dir, Env: r.Env})
	return func(ctx context.Context, args ...string) ([]byte, error) {
		return runner.Run(ctx, "git", append(cmdrunner.GitHardening(), args...)...)
	}
}

// WriteFile writes content to rel (relative to r.Dir), creating parent dirs.
func (r *testRepo) WriteFile(rel, content string) {
	r.t.Helper()
	p := filepath.Join(r.Dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), testDirMode); err != nil {
		r.t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil { //nolint:gosec // path inside t.TempDir()
		r.t.Fatalf("write %s: %v", rel, err)
	}
}

// Commit creates a commit whose tree holds exactly files, with optional
// parents, and returns its commit OID. It moves no branch.
func (r *testRepo) Commit(subject string, files map[string]string, parents ...string) string {
	r.t.Helper()
	entries, err := os.ReadDir(r.Dir)
	if err != nil {
		r.t.Fatalf("readdir %s: %v", r.Dir, err)
	}
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		if err := os.RemoveAll(filepath.Join(r.Dir, e.Name())); err != nil {
			r.t.Fatalf("clear work tree %s: %v", e.Name(), err)
		}
	}
	for name, content := range files {
		r.WriteFile(name, content)
	}
	r.Git("add", "-A")
	tree := r.Git("write-tree")
	args := []string{"commit-tree", tree, "-m", subject}
	for _, p := range parents {
		args = append(args, "-p", p)
	}
	return r.Git(args...)
}
