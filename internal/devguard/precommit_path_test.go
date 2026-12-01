//go:build test

package devguard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestWithoutGitExecPath runs the go-test hook's wrapper with a fake git
// whose exec-path is a temporary directory, and checks the PATH the wrapped
// command sees: the wrapper removes that directory only when it is the first
// entry, as git puts it there for a hook, and only that one entry.
func TestWithoutGitExecPath(t *testing.T) {
	t.Parallel()
	script, err := filepath.Abs(filepath.Join(repositoryRoot, preCommitPathWrapper))
	if err != nil {
		t.Fatal(err)
	}
	// Read the script from this process before running sh: a file the test
	// process opens is part of the test's cache key, so editing the script
	// alone cannot leave a cached PASS behind.
	if _, err := os.ReadFile(script); err != nil { //nolint:gosec // the test reads the repository's own hook wrapper
		t.Fatalf("read %s: %v", preCommitPathWrapper, err)
	}
	shell, err := exec.LookPath("sh")
	if err != nil {
		t.Fatalf("look up sh: %v", err)
	}
	// The wrapped command and the wrapper's own tools come from the
	// directory of sh, which holds no git, so the fake is the only git.
	shellDir := filepath.Dir(shell)
	if _, err := os.Stat(filepath.Join(shellDir, "git")); err == nil {
		t.Skipf("%s holds a git, which could shadow the fake", shellDir)
	}
	execPath := t.TempDir()
	fakeGit := "#!/bin/sh\nprintf '%s\\n' '" + execPath + "'\n"
	if err := os.WriteFile(filepath.Join(execPath, "git"), []byte(fakeGit), 0o700); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "git"), []byte(fakeGit), 0o700); err != nil {
		t.Fatal(err)
	}

	join := func(entries ...string) string { return strings.Join(entries, string(os.PathListSeparator)) }
	for _, tc := range []struct {
		name, path, want string
	}{
		{"first entry removed", join(execPath, shellDir), shellDir},
		{"only the first of two removed", join(execPath, shellDir, execPath), join(shellDir, execPath)},
		{"later entry kept", join(other, shellDir, execPath), join(other, shellDir, execPath)},
		{"prefix of another entry kept", join(execPath+"x", execPath, shellDir), join(execPath+"x", execPath, shellDir)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(shell, script, "sh", "-c", `printf '%s' "$PATH"`)
			cmd.Env = append(os.Environ(), "PATH="+tc.path)
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("%s: %v", preCommitPathWrapper, err)
			}
			if got := string(out); got != tc.want {
				t.Errorf("PATH = %q, want %q", got, tc.want)
			}
		})
	}
}
