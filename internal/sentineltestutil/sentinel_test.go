//go:build test

package sentineltestutil

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
// and const declarations, a multi-name declaration, a grouped declaration, and a
// file with a build constraint are counted; a _test.go file, a subdirectory, an
// unexported name, an exported name that does not start with "Err", and an
// exported type are not.
func TestExportedErrNamesCountsExportedSentinels(t *testing.T) {
	dir := t.TempDir()
	writeSource(t, dir, "base.go", `package p

var ErrBase error

var ErrPairA, ErrPairB error

const ErrConst = "x"

type ErrType struct{}

var (
	ErrGrouped error
	errPrivate error
)

var NotAnErr error
`)
	writeSource(t, dir, "constrained.go", "//go:build js\n\npackage p\n\nvar ErrConstrained error\n")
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
	want := []string{"ErrBase", "ErrConst", "ErrConstrained", "ErrGrouped", "ErrPairA", "ErrPairB"}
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
	done := make(chan struct{})
	// ExportedErrNames must fail the test, and failingTB ends the calling
	// goroutine the way testing.T does, so run the call on its own goroutine
	// and wait for it there.
	go func() {
		defer close(done)
		ExportedErrNames(fake, missing)
	}()
	<-done
	if !fake.failed() {
		t.Errorf("ExportedErrNames(%s) did not fail the test on a read error", missing)
	}
}

// failingTB is a testing.TB whose failure is recorded instead of failing the
// running test. Fatal and Fatalf stop the calling goroutine the way testing.T
// does.
type failingTB struct {
	testing.TB
	messages []string
}

// Helper does nothing: the fake has no test to mark.
func (f *failingTB) Helper() {}

// Fatal records the failure and stops the calling goroutine.
func (f *failingTB) Fatal(args ...any) {
	f.messages = append(f.messages, fmt.Sprint(args...))
	runtime.Goexit()
}

// Fatalf records the failure and stops the calling goroutine.
func (f *failingTB) Fatalf(format string, args ...any) {
	f.messages = append(f.messages, fmt.Sprintf(format, args...))
	runtime.Goexit()
}

// failed reports whether a failure was recorded.
func (f *failingTB) failed() bool {
	return len(f.messages) > 0
}
