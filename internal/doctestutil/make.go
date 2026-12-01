//go:build test

package doctestutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// MakeDryRun returns what `make -n target` prints, run in root (the path from
// a test's package directory to the repository root, such as "../..") with
// only PATH and HOME, so the outer make's MAKEFLAGS and variables do not
// change the expansion.
func MakeDryRun(t testing.TB, root, target string) string {
	t.Helper()
	// Read the Makefile from this process before running make: a file the test
	// process opens is part of the test's cache key, so editing the Makefile
	// alone cannot leave a cached PASS behind.
	if _, err := os.ReadFile(filepath.Join(root, "Makefile")); err != nil { //nolint:gosec // the test reads the repository's own Makefile
		t.Fatalf("read Makefile: %v", err)
	}
	makePath, err := exec.LookPath("make")
	if err != nil {
		t.Fatalf("make is not on PATH: %v", err)
	}
	cmd := exec.Command(makePath, "-n", target) //nolint:gosec // make from PATH with a fixed target
	cmd.Dir = root
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n %s error = %v, output:\n%s", target, err, output)
	}
	return string(output)
}

// FirstGoTestArguments returns the arguments of the first `go test` line of a
// make dry run and fails when the output has none.
func FirstGoTestArguments(t testing.TB, output, target string) []string {
	t.Helper()
	for line := range strings.Lines(output) {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "go" && fields[1] == "test" {
			return fields[2:]
		}
	}
	t.Fatalf("make -n %s runs no go test command; output:\n%s", target, output)
	return nil
}
