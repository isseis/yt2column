//go:build test

package devguard

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// xcrunGitStub is macOS's /usr/bin/git: a stub that runs xcrun to find the
// developer directory's git on every call. It works, but costs about three
// times a direct call, and the tests start tens of thousands of git
// processes. The path is protected by System Integrity Protection, so on
// macOS it is always the stub.
const xcrunGitStub = "/usr/bin/git"

// gitOnPath returns the git the tests' fixtures and scripts run (the first
// git on PATH) and the file it resolves to, failing t when there is none.
func gitOnPath(t *testing.T) (onPath, resolved string) {
	t.Helper()
	onPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatalf("git is not on PATH: %v", err)
	}
	resolved, err = filepath.EvalSymlinks(onPath)
	if err != nil {
		t.Fatalf("resolve %s: %v", onPath, err)
	}
	return onPath, resolved
}

// TestGitIsNotXcrunStub fails on macOS when the first git on PATH is the xcrun
// stub, so a slow local setup is reported instead of only slowing every run.
func TestGitIsNotXcrunStub(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" {
		t.Skip("the xcrun stub exists only on macOS")
	}
	onPath, resolved := gitOnPath(t)
	if resolved == xcrunGitStub {
		t.Fatalf("the first git on PATH (%s) is the xcrun stub %s, which makes the tests about 30%% slower; "+
			"put the developer directory's bin first, before /usr/bin: "+
			`export PATH="$(xcode-select -p)/usr/bin:$PATH" (see CLAUDE.md, "Development Notes")`,
			onPath, xcrunGitStub)
	}
}

// TestGitExecPathExists fails when the first git on PATH reports an exec-path
// that is not a directory. Apple's git started through a symbolic or hard link
// to its binary derives the exec-path and the templates from the link's
// location, or falls back to a built-in default, where neither exists, so git
// init skips the template directories and helper commands such as
// git-remote-https are not found.
func TestGitExecPathExists(t *testing.T) {
	t.Parallel()
	onPath, _ := gitOnPath(t)
	cmd := exec.Command(onPath, "--exec-path") //nolint:gosec // the git resolved from PATH
	// The same PATH the fixtures pass, and no GIT_EXEC_PATH from the caller.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s --exec-path: %v", onPath, err)
	}
	dir, ok := strings.CutSuffix(string(out), "\n")
	if !ok || dir == "" || strings.Contains(dir, "\n") {
		t.Fatalf("%s --exec-path printed %q, want one line", onPath, string(out))
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Fatalf("the exec-path of the first git on PATH (%s) is %s, which is not a directory (stat: %v); "+
			"a symbolic or hard link to the git binary makes git look for its helpers away from the real binary. "+
			"Put the directory that holds the real binary on PATH instead (see CLAUDE.md, \"Development Notes\")",
			onPath, dir, err)
	}
}
