//go:build test

package testsplit

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/cmdrunner"
)

// stubLister returns a Lister over root whose go list answers with out and
// err, under limits.
func stubLister(root string, out string, err error, limits listLimits) *Lister {
	runner := fakeRunnerFunc(func(context.Context, string, ...string) ([]byte, error) {
		if err != nil {
			return nil, err
		}
		return []byte(out), nil
	})
	return &Lister{root: root, runner: func(platform) cmdrunner.Runner { return runner }, limits: limits}
}

func TestListDirs(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"a", "b/c"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	other, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// A sibling whose name starts with the root's name is still outside.
	if err := os.MkdirAll(root+"-x", 0o750); err != nil {
		t.Fatal(err)
	}
	// A link inside the root that leads outside it.
	if err := os.Symlink(other, filepath.Join(root, "link-out")); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(root, "a")
	bc := filepath.Join(root, "b", "c")
	cfg := buildConfig{platform: platform{GOOS: "linux", GOARCH: "amd64"}, tags: testTag}

	t.Run("accepts_and_deduplicates", func(t *testing.T) {
		// A repeated directory is a test variant of the same package. go list
		// prints no empty line, but one is skipped all the same.
		l := stubLister(root, "\n"+bc+"\n"+a+"\n\n"+a+"\n", nil, defaultListLimits())
		got, err := l.listDirs(t.Context(), cfg, nil, []string{"./..."})
		if err != nil {
			t.Fatalf("listDirs: %v", err)
		}
		if want := []string{"a/", "b/c/"}; !slices.Equal(got, want) {
			t.Errorf("listDirs = %q, want %q", got, want)
		}
	})

	small := listLimits{maxOutput: len(a + "\n" + bc + "\n"), maxLines: 2, commandTimeout: time.Minute}
	t.Run("at_limits", func(t *testing.T) {
		l := stubLister(root, a+"\n"+bc+"\n", nil, small)
		if _, err := l.listDirs(t.Context(), cfg, nil, nil); err != nil {
			t.Errorf("an output exactly at both limits: %v, want nil", err)
		}
	})

	cases := []struct {
		name   string
		out    string
		err    error
		limits listLimits
		want   error
	}{
		{name: "command_failed", err: errors.New("exit status 1"), limits: defaultListLimits(), want: ErrGoListFailed},
		{name: "runner_output_too_large", err: cmdrunner.ErrOutputTooLarge, limits: defaultListLimits(), want: ErrGoListTooLarge},
		// Three lines stay under the line limit, so only the size limit acts.
		{name: "one_byte_over_size", out: a + "\n" + bc + "\n\n", limits: listLimits{maxOutput: len(a + "\n" + bc + "\n"), maxLines: 3, commandTimeout: time.Minute}, want: ErrGoListTooLarge},
		{name: "one_line_over_count", out: a + "\n\n" + a + "\n", limits: listLimits{maxOutput: 1 << 20, maxLines: 2, commandTimeout: time.Minute}, want: ErrGoListTooLarge},
		{name: "no_directory", out: "\n\n", limits: defaultListLimits(), want: ErrGoListFailed},
		{name: "empty_output", out: "", limits: defaultListLimits(), want: ErrGoListFailed},
		{name: "relative_directory", out: "a\n", limits: defaultListLimits(), want: ErrGoListFailed},
		{name: "missing_directory", out: filepath.Join(root, "missing") + "\n", limits: defaultListLimits(), want: ErrGoListFailed},
		{name: "the_root_itself", out: root + "\n", limits: defaultListLimits(), want: ErrGoListFailed},
		{name: "outside_the_root", out: other + "\n", limits: defaultListLimits(), want: ErrGoListOutside},
		{name: "sibling_with_root_prefix", out: root + "-x\n", limits: defaultListLimits(), want: ErrGoListOutside},
		{name: "link_leading_outside", out: filepath.Join(root, "link-out") + "\n", limits: defaultListLimits(), want: ErrGoListOutside},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := stubLister(root, tc.out, tc.err, tc.limits)
			_, err := l.listDirs(t.Context(), cfg, nil, nil)
			if !errors.Is(err, tc.want) {
				t.Errorf("listDirs = %v, want %v", err, tc.want)
			}
		})
	}

	t.Run("timeout", func(t *testing.T) {
		runner := fakeRunnerFunc(func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})
		l := &Lister{
			root:   root,
			runner: func(platform) cmdrunner.Runner { return runner },
			limits: listLimits{maxOutput: 1 << 20, maxLines: 10, commandTimeout: time.Millisecond},
		}
		if _, err := l.listDirs(t.Context(), cfg, nil, nil); !errors.Is(err, ErrTimeout) {
			t.Errorf("listDirs = %v, want ErrTimeout", err)
		}
	})
}

func TestComputeListsStopsOnFailure(t *testing.T) {
	m := newFakeModule(t)
	l := m.lister()
	healthy := l.runner
	l.runner = func(p platform) cmdrunner.Runner {
		if p.GOOS == "js" {
			return fakeRunnerFunc(func(context.Context, string, ...string) ([]byte, error) {
				return nil, errors.New("exit status 1")
			})
		}
		return healthy(p)
	}
	if _, err := ComputeLists(t.Context(), l, fakeRoots); !errors.Is(err, ErrGoListFailed) {
		t.Errorf("ComputeLists = %v, want ErrGoListFailed", err)
	}
}

func TestNewLister(t *testing.T) {
	target, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(target, "a"), 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "repo")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	l, err := NewLister(link, nil)
	if err != nil {
		t.Fatalf("NewLister: %v", err)
	}
	// go list may print the directory through the link or resolved; both
	// are under the root once resolved.
	for _, printed := range []string{filepath.Join(link, "a"), filepath.Join(target, "a")} {
		got, err := l.relDir(printed)
		if err != nil || got != "a/" {
			t.Errorf("relDir(%q) = %q, %v, want \"a/\", nil", printed, got, err)
		}
	}

	if _, err := NewLister(filepath.Join(target, "missing"), nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("NewLister of a missing root = %v, want fs.ErrNotExist", err)
	}
}

func TestChildEnv(t *testing.T) {
	environ := []string{"HOME=/h", "GOOS=windows", "GOFLAGS=-mod=mod", "GOTOOLCHAIN=auto", "GOWORKX=keep", "PATH=/bin"}
	before := slices.Clone(environ)
	got := map[string][]string{}
	for _, kv := range childEnv(environ, platform{GOOS: "js", GOARCH: "wasm"}) {
		name, value, _ := strings.Cut(kv, "=")
		got[name] = append(got[name], value)
	}
	want := map[string][]string{
		"HOME": {"/h"}, "GOWORKX": {"keep"}, "PATH": {"/bin"},
		"GOTOOLCHAIN": {"local"}, "GOENV": {"off"}, "GOFLAGS": {""}, "GOPROXY": {"off"}, "GOWORK": {"off"},
		"GOOS": {"js"}, "GOARCH": {"wasm"},
	}
	if !maps.EqualFunc(got, want, slices.Equal) {
		t.Errorf("childEnv = %q, want each name once as %q", got, want)
	}
	if !slices.Equal(environ, before) {
		t.Errorf("childEnv changed its input: %q", environ)
	}
}
