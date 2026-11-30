//go:build test

package decide

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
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
	}, &stdout, &stderr
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // test fixture file under testdata/
	if err != nil {
		t.Fatalf("read testdata/%s: %v", name, err)
	}
	return b
}
