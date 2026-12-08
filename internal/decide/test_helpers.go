//go:build test

package decide

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

const minimalValidContext = `### PR marker conventions

| Old value | Read as |
|---|---|
| ` + "`opus`" + ` | ` + "`high`" + ` |
| ` + "`sonnet`" + ` | ` + "`low`" + ` |

### Harness model mapping

| Harness | Role | Launch | Model | Verification pattern |
|---|---|---|---|---|
| ` + "`Claude Code`" + ` | ` + "`high`" + ` | ` + "`agent`" + ` | ` + "`opus`" + ` | ` + "`claude-opus-*`" + ` |
| ` + "`Claude Code`" + ` | ` + "`cross-check`" + ` | ` + "`agent`" + ` | ` + "`fable`" + ` | ` + "`claude-fable-*`" + ` |
| ` + "`Claude Code`" + ` | ` + "`cross-check-light`" + ` | ` + "`agent`" + ` | ` + "`opus`" + ` | ` + "`claude-opus-*`" + ` |
| ` + "`Antigravity`" + ` | ` + "`high`" + ` | ` + "`swarm`" + ` | ` + "`gemini-4-neon-high`" + ` | ` + "`gemini-4-neon-high`" + ` |
| ` + "`OpenCode`" + ` | ` + "`low`" + ` | ` + "`none`" + ` | ` + "`DeepSeek`" + ` | ` + "`-`" + ` |
`

type repoFixture struct {
	t    *testing.T
	dir  string
	home string
	tmp  string
}

const testFixtureDirMode = 0o750

func newRepoFixture(t *testing.T) *repoFixture {
	t.Helper()
	root := t.TempDir()
	f := &repoFixture{
		t:    t,
		dir:  filepath.Join(root, "repo"),
		home: filepath.Join(root, "home"),
		tmp:  filepath.Join(root, "tmp"),
	}
	for _, d := range []string{f.dir, f.home, f.tmp} {
		if err := os.MkdirAll(d, testFixtureDirMode); err != nil {
			t.Fatal(err)
		}
	}
	f.git("init", "-q", "-b", "main")
	f.git("config", "gc.auto", "0")
	f.git("config", "maintenance.auto", "false")
	return f
}

func (f *repoFixture) env() []string {
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + f.home,
		"TMPDIR=" + f.tmp,
		"GIT_CONFIG_NOSYSTEM=1",
		envNoTerminalPrompt,
		envLocaleC,
		"GIT_AUTHOR_NAME=Octo User",
		"GIT_AUTHOR_EMAIL=octo@example.invalid",
		"GIT_COMMITTER_NAME=Octo User",
		"GIT_COMMITTER_EMAIL=octo@example.invalid",
	}
}

func (f *repoFixture) git(args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // git with test fixture arguments
	cmd.Dir = f.dir
	cmd.Env = f.env()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		f.t.Fatalf("git %v: %v: %s", args, err, stderr.String())
	}
	return stdout.String()
}

func (f *repoFixture) write(rel string, data []byte) {
	f.t.Helper()
	full := filepath.Join(f.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), testFixtureDirMode); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(full, data, 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *repoFixture) commit(msg string) string {
	f.t.Helper()
	f.git("add", "-A")
	f.git("commit", "-q", "--allow-empty", "-m", msg)
	return strings.TrimSpace(f.git("rev-parse", "HEAD"))
}

func (f *repoFixture) commitBytes(msg []byte) {
	f.t.Helper()
	msgFile := filepath.Join(f.t.TempDir(), "msg.txt")
	if err := os.WriteFile(msgFile, msg, 0o600); err != nil {
		f.t.Fatal(err)
	}
	f.git("add", "-A")
	// Set a non-UTF-8 commitEncoding so git preserves raw invalid-UTF-8 bytes
	// verbatim in the commit object instead of re-encoding them.
	f.git("-c", "i18n.commitEncoding=ISO-8859-1", "commit", "-q", "--allow-empty", "--cleanup=verbatim", "-F", msgFile)
}

func (f *repoFixture) inv(originMain string, args ...string) (Invocation, *bytes.Buffer, *bytes.Buffer) {
	var stdout, stderr bytes.Buffer
	return Invocation{
		OriginMain: originMain,
		Args:       args,
		Dir:        f.dir,
		Path:       os.Getenv("PATH"),
		Home:       f.home,
		TmpDir:     f.tmp,
		Stdout:     &stdout,
		Stderr:     &stderr,
		startBatch: closeChecked(f.t, startCatFileBatch),
	}, &stdout, &stderr
}

// closeChecked wraps start so that t fails at its end unless every batch
// started through it was closed exactly once.
func closeChecked(t *testing.T, start batchStarter) batchStarter {
	t.Helper()
	var mu sync.Mutex
	var started, closed, again int
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		if closed != started || again != 0 {
			t.Errorf("object batches: %d started, %d closed, %d closed again", started, closed, again)
		}
	})
	return func(ctx context.Context, dir string, env, args []string) (objectBatch, error) {
		b, err := start(ctx, dir, env, args)
		if err != nil {
			return nil, err
		}
		mu.Lock()
		started++
		mu.Unlock()
		return &countedBatch{objectBatch: b, onClose: func(first bool) {
			mu.Lock()
			defer mu.Unlock()
			if first {
				closed++
			} else {
				again++
			}
		}}, nil
	}
}

// countedBatch reports each close of the batch it wraps.
type countedBatch struct {
	objectBatch
	closed  bool
	onClose func(first bool)
}

func (c *countedBatch) close() error {
	c.onClose(!c.closed)
	c.closed = true
	return c.objectBatch.close()
}

// batchedClient returns a client of dir as the subcommands build one, whose
// object reads go through a batch closed at the end of the test.
func batchedClient(t *testing.T, inv Invocation, dir string, overrides []string) gitClient {
	t.Helper()
	slot := newBatchSlot(context.Background(), inv)
	t.Cleanup(func() {
		var err error
		slot.closeInto(&err)
	})
	return newBatchedGitClient(slot, dir, gitEnv(inv), overrides)
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // test fixture file under testdata/
	if err != nil {
		t.Fatalf("read testdata/%s: %v", name, err)
	}
	return b
}

// gitIn runs git in dir with the fixture's environment.
func (f *repoFixture) gitIn(dir string, args ...string) string {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // git with test fixture arguments
	cmd.Dir = dir
	cmd.Env = f.env()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		f.t.Fatalf("git %v in %s: %v: %s", args, dir, err, stderr.String())
	}
	return stdout.String()
}

// path returns the absolute path of a slash path relative to the fixture's
// work tree.
func (f *repoFixture) path(rel string) string {
	return filepath.Join(f.dir, filepath.FromSlash(rel))
}

// stateResult is one run of worktree-state.
type stateResult struct {
	code   int
	err    error
	stdout string
	stderr string
}

// runState runs worktree-state with cfg from dir.
func (f *repoFixture) runState(dir string, cfg stateConfig, args ...string) stateResult {
	f.t.Helper()
	inv, stdout, stderr := f.inv("", append([]string{"worktree-state"}, args...)...)
	inv.Dir = dir
	code, err := runWorktreeStateWith(context.Background(), inv, inv.Args[1:], cfg)
	return stateResult{code: code, err: err, stdout: stdout.String(), stderr: stderr.String()}
}

// stateIn runs worktree-state from dir, fails the test unless it succeeds,
// and returns each part's hash.
func (f *repoFixture) stateIn(dir string) map[string]string {
	f.t.Helper()
	r := f.runState(dir, defaultStateConfig())
	if r.code != exitOK || r.err != nil || r.stderr != "" {
		f.t.Fatalf("worktree-state = %d, %v, stderr %q", r.code, r.err, r.stderr)
	}
	return parseStateLines(f.t, r.stdout)
}

// state is stateIn at the top of the work tree.
func (f *repoFixture) state() map[string]string {
	f.t.Helper()
	return f.stateIn(f.dir)
}

// parseStateLines checks the eleven lines' order and form and returns each
// part's hash.
func parseStateLines(t *testing.T, out string) map[string]string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if !strings.HasSuffix(out, "\n") || len(lines) != len(stateParts) {
		t.Fatalf("stdout = %q, want %d lines", out, len(stateParts))
	}
	parts := make(map[string]string, len(lines))
	for i, line := range lines {
		name, sum, ok := strings.Cut(line, " ")
		if !ok || name != stateParts[i].String() || len(sum) != sha256Hex || strings.Trim(sum, "0123456789abcdef") != "" {
			t.Fatalf("line %d = %q, want %q and 64 lowercase hex digits", i+1, line, stateParts[i])
		}
		parts[name] = sum
	}
	return parts
}

// sha256Hex is the length of a SHA-256 digest in hex.
const sha256Hex = 64

// changedParts names the parts whose hashes differ, in output order.
func changedParts(before, after map[string]string) []string {
	var changed []string
	for _, p := range stateParts {
		if before[p.String()] != after[p.String()] {
			changed = append(changed, p.String())
		}
	}
	return changed
}

// stateLeftovers lists the state check's temporary directories left in dir.
func stateLeftovers(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), stateTempPattern) {
			left = append(left, e.Name())
		}
	}
	return left
}

// requireNonRoot fails a test that needs a permission denial when it runs as
// root, which reads anything; it never skips, so such a run is not mistaken
// for a pass.
func requireNonRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Fatal("this test needs a permission denial, which root does not get; run it as another user")
	}
}

// chmodForTest changes path's mode and restores a readable mode at cleanup,
// so t.TempDir can remove it.
func chmodForTest(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o700) }) //nolint:gosec // restores access so the temporary directory can be removed
}

// mkfifo makes a FIFO at name.
func mkfifo(t *testing.T, name string) {
	t.Helper()
	if err := syscall.Mkfifo(name, 0o600); err != nil {
		t.Fatal(err)
	}
}

// symlinkForTest makes a symbolic link at link pointing at target.
func symlinkForTest(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), testFixtureDirMode); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// runnerFunc is a cmdrunner.Runner made of a function.
type runnerFunc func(ctx context.Context, name string, args ...string) ([]byte, error)

func (fn runnerFunc) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return fn(ctx, name, args...)
}

// wrapStateRunner returns a stateConfig whose git runs through wrap, which
// sees the runner's options, the command, and its arguments.
func wrapStateRunner(wrap func(opts cmdrunner.Options, inner cmdrunner.Runner, ctx context.Context, name string, args []string) ([]byte, error)) stateConfig {
	cfg := defaultStateConfig()
	cfg.newRunner = func(opts cmdrunner.Options) cmdrunner.Runner {
		inner := cmdrunner.NewOS(opts)
		return runnerFunc(func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return wrap(opts, inner, ctx, name, args)
		})
	}
	return cfg
}

// hasArgs reports whether args holds want as a contiguous run.
func hasArgs(args, want []string) bool {
	for i := 0; i+len(want) <= len(args); i++ {
		if slices.Equal(args[i:i+len(want)], want) {
			return true
		}
	}
	return false
}
