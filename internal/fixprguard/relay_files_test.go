//go:build test

package fixprguard

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// buildEntries lists the names in the work tree's build/, failing the test
// when it cannot be read.
func buildEntries(t *testing.T, work string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(work, relayBuildDir))
	if err != nil {
		t.Fatalf("read build/: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func readTestFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name) //nolint:gosec // a file of the test's temporary directory
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func TestOpenBuildDir(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		setup  func(t *testing.T, work string)
		create bool
		want   error
	}{
		{"missing_created", func(*testing.T, string) {}, true, nil},
		{"missing_not_created", func(*testing.T, string) {}, false, ErrMissingFile},
		{"link_to_directory", func(t *testing.T, work string) {
			symlink(t, t.TempDir(), filepath.Join(work, relayBuildDir))
		}, true, ErrNotRegular},
		{"dangling_link", func(t *testing.T, work string) {
			symlink(t, filepath.Join(t.TempDir(), "absent"), filepath.Join(work, relayBuildDir))
		}, true, ErrNotRegular},
		{"regular_file", func(t *testing.T, work string) {
			writeFile(t, filepath.Join(work, relayBuildDir), "x\n")
		}, true, ErrNotRegular},
		{"directory", func(t *testing.T, work string) { mkdir(t, filepath.Join(work, relayBuildDir)) }, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			work := t.TempDir()
			tc.setup(t, work)
			root, err := openBuildDir(mustWorktreeDir(t, work), tc.create)
			if !errors.Is(err, tc.want) {
				t.Fatalf("openBuildDir = %v, want %v", err, tc.want)
			}
			if err != nil {
				return
			}
			_ = root.Close()
			info, err := os.Lstat(filepath.Join(work, relayBuildDir))
			if err != nil || !info.IsDir() {
				t.Errorf("build/ is not a directory after openBuildDir: %v", err)
			}
		})
	}
}

func TestWriteBuildFile(t *testing.T) {
	t.Parallel()
	const name = "relayreview-1-relay-0123456789abcdef-prompt.md"
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, build string)
		want  error
		// kept is the content name must still hold after a refused write.
		kept string
	}{
		{"written", func(*testing.T, string) {}, nil, ""},
		{"regular_file_at_name", func(t *testing.T, build string) {
			writeFile(t, filepath.Join(build, name), "earlier\n")
		}, ErrNotRegular, "earlier\n"},
		{"link_at_name", func(t *testing.T, build string) {
			symlink(t, filepath.Join(t.TempDir(), "target"), filepath.Join(build, name))
		}, ErrNotRegular, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			work := t.TempDir()
			build := filepath.Join(work, relayBuildDir)
			mkdir(t, build)
			tc.setup(t, build)
			before := buildEntries(t, work)
			root, err := openBuildDir(mustWorktreeDir(t, work), false)
			if err != nil {
				t.Fatalf("openBuildDir: %v", err)
			}
			t.Cleanup(func() { _ = root.Close() })
			err = writeBuildFile(root, name, []byte("prompt\n"), rand.Reader)
			if !errors.Is(err, tc.want) {
				t.Fatalf("writeBuildFile = %v, want %v", err, tc.want)
			}
			// No temporary file is left behind, written or refused.
			if after := buildEntries(t, work); len(after) != max(len(before), 1) {
				t.Errorf("build/ holds %v after the write, had %v", after, before)
			}
			switch {
			case tc.want == nil:
				if got := readTestFile(t, filepath.Join(build, name)); got != "prompt\n" {
					t.Errorf("written content = %q", got)
				}
			case tc.kept != "":
				if got := readTestFile(t, filepath.Join(build, name)); got != tc.kept {
					t.Errorf("the file at the name was replaced: %q", got)
				}
			default:
				// The link is still a link and nothing was written through it.
				if info, err := os.Lstat(filepath.Join(build, name)); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Errorf("the link at the name was replaced: %v", err)
				}
				target, err := os.Readlink(filepath.Join(build, name))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("the write went through the link: %v", err)
				}
			}
		})
	}
}

func TestReadBuildFile(t *testing.T) {
	t.Parallel()
	const name = "relayreview-1-relay-0123456789abcdef-result.md"
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, build string)
		want  error
	}{
		{"regular", func(t *testing.T, build string) { writeFile(t, filepath.Join(build, name), "result\n") }, nil},
		{"missing", func(*testing.T, string) {}, ErrMissingFile},
		{"link_to_regular", func(t *testing.T, build string) {
			target := filepath.Join(t.TempDir(), "outside")
			writeFile(t, target, "outside\n")
			symlink(t, target, filepath.Join(build, name))
		}, ErrNotRegular},
		{"directory", func(t *testing.T, build string) { mkdir(t, filepath.Join(build, name)) }, ErrNotRegular},
		{"fifo", func(t *testing.T, build string) {
			if err := syscall.Mkfifo(filepath.Join(build, name), 0o600); err != nil {
				t.Fatal(err)
			}
		}, ErrNotRegular},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			work := t.TempDir()
			build := filepath.Join(work, relayBuildDir)
			mkdir(t, build)
			tc.setup(t, build)
			root, err := openBuildDir(mustWorktreeDir(t, work), false)
			if err != nil {
				t.Fatalf("openBuildDir: %v", err)
			}
			t.Cleanup(func() { _ = root.Close() })
			data, err := readBuildFile(root, name, 4)
			if !errors.Is(err, tc.want) {
				t.Fatalf("readBuildFile = %v, want %v", err, tc.want)
			}
			// One byte past the limit is read, so the caller sees the size.
			if err == nil && string(data) != "resul" {
				t.Errorf("read %q, want the first limit+1 bytes", data)
			}
		})
	}
}

func TestCreateNewFile(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, path string)
		want  error
	}{
		{"created", func(*testing.T, string) {}, nil},
		{"file_exists", func(t *testing.T, path string) { writeFile(t, path, "earlier\n") }, ErrNotRegular},
		{"dangling_link", func(t *testing.T, path string) {
			symlink(t, filepath.Join(filepath.Dir(path), "target"), path)
		}, ErrNotRegular},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			path := filepath.Join(dir, "findings.md")
			tc.setup(t, path)
			err := createNewFile(path, []byte("findings\n"))
			if !errors.Is(err, tc.want) {
				t.Fatalf("createNewFile = %v, want %v", err, tc.want)
			}
			if err == nil {
				if got := readTestFile(t, path); got != "findings\n" {
					t.Errorf("content = %q", got)
				}
				return
			}
			if _, err := os.Lstat(filepath.Join(dir, "target")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the create went through the link: %v", err)
			}
		})
	}
}
