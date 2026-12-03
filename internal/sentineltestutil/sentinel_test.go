//go:build test

package sentineltestutil

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

// writeSource writes one Go source file into dir.
func writeSource(t *testing.T, dir, name, source string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// TestExportedErrNamesCountsExportedSentinels checks every counting rule: var
// and const declarations, a grouped declaration, and a file with a build
// constraint are counted; a _test.go file, a subdirectory, an unexported name,
// and an exported name that does not start with "Err" are not.
func TestExportedErrNamesCountsExportedSentinels(t *testing.T) {
	dir := t.TempDir()
	writeSource(t, dir, "base.go", `package p

var ErrBase error

const ErrConst = "x"

var (
	ErrGrouped error
	errPrivate error
)

var NotAnErr error
`)
	writeSource(t, dir, "constrained.go", "//go:build linux\n\npackage p\n\nvar ErrConstrained error\n")
	writeSource(t, dir, "skip_test.go", "package p\n\nvar ErrInTest error\n")
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatalf("create subdirectory: %v", err)
	}
	writeSource(t, sub, "child.go", "package sub\n\nvar ErrInSubdir error\n")

	got, err := exportedErrNames(dir)
	if err != nil {
		t.Fatalf("exportedErrNames(%s) error = %v", dir, err)
	}
	want := []string{"ErrBase", "ErrConst", "ErrConstrained", "ErrGrouped"}
	if !slices.Equal(got, want) {
		t.Errorf("exportedErrNames(%s) = %v, want %v", dir, got, want)
	}
}

// TestExportedErrNamesFailsOnUnreadableInput checks that a missing directory, a
// file it cannot read, and a file it cannot parse are errors, never an empty
// result that a guard would read as no sentinel.
func TestExportedErrNamesFailsOnUnreadableInput(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T) string
	}{
		{
			name: "missing_dir",
			setup: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "missing")
			},
		},
		{
			name: "dangling_symlink",
			setup: func(t *testing.T) string {
				dir := t.TempDir()
				writeSource(t, dir, "good.go", "package p\n\nvar ErrGood error\n")
				if err := os.Symlink(filepath.Join(dir, "gone.go"), filepath.Join(dir, "link.go")); err != nil {
					t.Fatalf("create symbolic link: %v", err)
				}
				return dir
			},
		},
		{
			name: "parse_error",
			setup: func(t *testing.T) string {
				dir := t.TempDir()
				writeSource(t, dir, "broken.go", "package p\n\nvar (\n")
				return dir
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := exportedErrNames(tc.setup(t))
			if err == nil {
				t.Fatalf("exportedErrNames() = %v with no error, want an error", got)
			}
			if got != nil {
				t.Errorf("exportedErrNames() = %v on an error, want no names", got)
			}
		})
	}
}

// TestExportedErrNamesFailsTheTestOnError checks that ExportedErrNames turns a
// read error into a test failure and returns no names, so a guard that expects
// an empty list cannot pass on a package it could not read.
func TestExportedErrNamesFailsTheTestOnError(t *testing.T) {
	fake := &failingTB{}
	missing := filepath.Join(t.TempDir(), "missing")
	result := make(chan []string, 1)
	var wg sync.WaitGroup
	// ExportedErrNames calls t.Fatalf, and failingTB.Fatalf ends the calling
	// goroutine, so the call runs on its own goroutine: result then stays
	// empty and the recorded failure is the only outcome.
	wg.Go(func() {
		result <- ExportedErrNames(fake, missing)
	})
	wg.Wait()
	select {
	case got := <-result:
		t.Fatalf("ExportedErrNames(%s) = %v after a read error, want no names", missing, got)
	default:
	}
	if fake.message() == "" {
		t.Errorf("ExportedErrNames(%s) did not fail the test on a read error", missing)
	}
}

// failingTB is a testing.TB whose Fatal call is recorded instead of failing the
// running test. Fatalf stops the calling goroutine the way testing.T does.
type failingTB struct {
	testing.TB
	mu       sync.Mutex
	messages []string
}

// Helper does nothing: the fake has no test to mark.
func (f *failingTB) Helper() {}

// Fatalf records the message and stops the calling goroutine.
func (f *failingTB) Fatalf(format string, args ...any) {
	f.mu.Lock()
	f.messages = append(f.messages, fmt.Sprintf(format, args...))
	f.mu.Unlock()
	runtime.Goexit()
}

// message returns the recorded failure messages, one per line.
func (f *failingTB) message() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.messages, "\n")
}
