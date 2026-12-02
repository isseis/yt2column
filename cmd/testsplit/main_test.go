//go:build test

package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/testsplit"
)

// fakeRepo returns fixed answers and records what it was asked.
type fakeRepo struct {
	result   testsplit.Result
	patterns []string
	err      error

	bases []string
	sides []testsplit.Side
	gooss []string
}

func (f *fakeRepo) Classify(_ context.Context, base string) testsplit.Result {
	f.bases = append(f.bases, base)
	return f.result
}

func (f *fakeRepo) Packages(_ context.Context, side testsplit.Side, goos string) ([]string, error) {
	f.sides = append(f.sides, side)
	f.gooss = append(f.gooss, goos)
	return f.patterns, f.err
}

// noGoTest is a go test launcher for the subcommands that must not start go
// test: reaching it fails the test through the panic.
func noGoTest([]string) error { panic("go test started") }

// runTool runs the command with f as the repository.
func runTool(args []string, f *fakeRepo) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	open := func() (repo, error) { return f, nil }
	code = run(context.Background(), args, open, noGoTest, &out, &errOut)
	return code, out.String(), errOut.String()
}

// classifyArgs is a complete classify command line writing under dir.
func classifyArgs(dir string) []string {
	return []string{
		"classify",
		"--base=origin/main",
		"--result-file=" + filepath.Join(dir, "result"),
		"--pkg-dirs=" + filepath.Join(dir, "head"),
		"--deleted-pkg-dirs=" + filepath.Join(dir, "deleted"),
	}
}

func TestRunUsage(t *testing.T) {
	full := classifyArgs(t.TempDir())
	cases := map[string][]string{
		"no_arguments":       nil,
		"unknown_subcommand": {"split"},
		"classify_extra_arg": append(slices.Clone(full), "extra"),
		"classify_no_base":   slices.Delete(slices.Clone(full), 1, 2),
		"classify_no_result": slices.Delete(slices.Clone(full), 2, 3),
		"classify_no_head":   slices.Delete(slices.Clone(full), 3, 4),
		"classify_no_delete": slices.Delete(slices.Clone(full), 4, 5),
		"classify_dash_base": append([]string{"classify", "--base=-p"}, full[2:]...),
		"classify_bad_flag":  append(slices.Clone(full), "--unknown=x"),
		"packages_no_side":   {"packages"},
		"packages_bad_side":  {"packages", "Product"},
		"packages_extra_arg": {"packages", "dev", "extra"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			f := &fakeRepo{}
			code, stdout, stderr := runTool(args, f)
			if code != exitUsage || stdout != "" || stderr != usage+"\n" {
				t.Errorf("run = %d, %q, %q, want %d, no output, and the usage", code, stdout, stderr, exitUsage)
			}
			if len(f.bases)+len(f.sides) != 0 {
				t.Errorf("the repository was asked before the arguments were read")
			}
		})
	}
}

func TestRunClassify(t *testing.T) {
	t.Run("writes_outputs_and_log", func(t *testing.T) {
		dir := t.TempDir()
		f := &fakeRepo{result: testsplit.Result{Jobs: testsplit.Jobs{Dev: true}, Reason: testsplit.ReasonNone}}
		code, stdout, stderr := runTool(classifyArgs(dir), f)
		if code != exitOK || stderr != "" {
			t.Fatalf("run = %d, stderr %q, want %d and none", code, stderr, exitOK)
		}
		if !slices.Equal(f.bases, []string{"origin/main"}) {
			t.Errorf("Classify bases = %q, want [origin/main]", f.bases)
		}
		data, err := os.ReadFile(filepath.Join(dir, "result"))
		if err != nil || string(data) != "product=false\ndev=true\nreason=none\n" {
			t.Errorf("result file = %q, %v", data, err)
		}
		if want := "testsplit: product=false dev=true reason=none\n"; len(stdout) < len(want) || stdout[:len(want)] != want {
			t.Errorf("log = %q, want it to start with %q", stdout, want)
		}
	})

	t.Run("classified_failure_exits_zero", func(t *testing.T) {
		dir := t.TempDir()
		code, stdout, stderr := runTool(classifyArgs(dir), &fakeRepo{result: testsplit.Result{Reason: testsplit.ReasonTimeout}})
		data, err := os.ReadFile(filepath.Join(dir, "result"))
		if code != exitOK || stderr != "" || err != nil || string(data) != "product=true\ndev=true\nreason=timeout\n" {
			t.Errorf("run = %d, %q, result %q, %v; want 0 and both jobs", code, stderr, data, err)
		}
		if first, _, _ := strings.Cut(stdout, "\n"); first != "testsplit: product=true dev=true reason=timeout" {
			t.Errorf("log line 1 = %q, want both jobs as the result file says", first)
		}
	})

	t.Run("old_result_not_removable", func(t *testing.T) {
		// A non-empty directory at the result path cannot be removed; the
		// repository must not be asked.
		dir := t.TempDir()
		if err := os.MkdirAll(filepath.Join(dir, "result", "keep"), 0o700); err != nil {
			t.Fatal(err)
		}
		f := &fakeRepo{result: testsplit.Result{Reason: testsplit.ReasonNone}}
		code, stdout, stderr := runTool(classifyArgs(dir), f)
		if code != exitFailure || stdout != "" || stderr != "testsplit: the output files could not be written\n" || len(f.bases) != 0 {
			t.Errorf("run = %d, %q, %q, Classify calls %d; want %d, the write failure line, and no call", code, stdout, stderr, len(f.bases), exitFailure)
		}
	})

	t.Run("unwritable_output", func(t *testing.T) {
		args := classifyArgs(filepath.Join(t.TempDir(), "missing"))
		code, stdout, stderr := runTool(args, &fakeRepo{result: testsplit.Result{Reason: testsplit.ReasonNone}})
		if code != exitFailure || stdout != "" || stderr != "testsplit: the output files could not be written\n" {
			t.Errorf("run = %d, %q, %q, want %d, no log, and the write failure line", code, stdout, stderr, exitFailure)
		}
	})

	t.Run("root_unresolved", func(t *testing.T) {
		// An old result file from an earlier run must not outlive the failure.
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "result"), []byte("product=false\ndev=false\nreason=none\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		open := func() (repo, error) { return nil, errors.New("no root") }
		code := run(context.Background(), classifyArgs(dir), open, noGoTest, &out, &errOut)
		if code != exitFailure || out.String() != "" || errOut.String() != "testsplit: the repository root could not be resolved\n" {
			t.Errorf("run = %d, %q, %q", code, out.String(), errOut.String())
		}
		if _, err := os.Stat(filepath.Join(dir, "result")); err == nil {
			t.Error("the old result file is left after the failure")
		}
	})
}

func TestRunPackages(t *testing.T) {
	for _, tc := range []struct {
		arg  string
		side testsplit.Side
	}{{"product", testsplit.SideProduct}, {"dev", testsplit.SideDev}} {
		t.Run(tc.arg, func(t *testing.T) {
			f := &fakeRepo{patterns: []string{"./cmd/a", "./internal/b"}}
			code, stdout, stderr := runTool([]string{"packages", tc.arg}, f)
			if code != exitOK || stdout != "./cmd/a\n./internal/b\n" || stderr != "" {
				t.Errorf("run = %d, %q, %q", code, stdout, stderr)
			}
			if !slices.Equal(f.sides, []testsplit.Side{tc.side}) || !slices.Equal(f.gooss, []string{runtime.GOOS}) {
				t.Errorf("Packages asked for %v on %q, want %v on %q", f.sides, f.gooss, tc.side, runtime.GOOS)
			}
		})
	}

	t.Run("failure_prints_no_list", func(t *testing.T) {
		f := &fakeRepo{patterns: []string{"./partial"}, err: testsplit.ErrEmptyPackageList}
		code, stdout, stderr := runTool([]string{"packages", "dev"}, f)
		if code != exitFailure || stdout != "" || stderr != testsplit.PackagesFailureLine(testsplit.ErrEmptyPackageList)+"\n" {
			t.Errorf("run = %d, %q, %q, want %d, no output, and the failure line", code, stdout, stderr, exitFailure)
		}
	})
}

// runGoTestTool runs the run subcommand with f as the repository and a fake go
// test launcher that records its arguments in *launched and returns launchErr.
func runGoTestTool(ctx context.Context, args []string, f *fakeRepo, launched *[][]string, launchErr error) (code int, stderr string) {
	var out, errOut bytes.Buffer
	open := func() (repo, error) { return f, nil }
	goTest := func(a []string) error {
		*launched = append(*launched, slices.Clone(a))
		return launchErr
	}
	code = run(ctx, args, open, goTest, &out, &errOut)
	if out.Len() != 0 {
		panic("run wrote to standard output: " + out.String())
	}
	return code, errOut.String()
}

// TestRunGoTest checks what run hands to go test: the flags as given, then
// the side's packages, for each side.
func TestRunGoTest(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		side string
		want testsplit.Side
	}{{"product", testsplit.SideProduct}, {"dev", testsplit.SideDev}} {
		t.Run(tc.side, func(t *testing.T) {
			t.Parallel()
			f := &fakeRepo{patterns: []string{"./internal/one", "./internal/two"}}
			var launched [][]string
			code, stderr := runGoTestTool(context.Background(), []string{"run", tc.side, "--", "-tags", "test", "-race", "-count=1"}, f, &launched, nil)
			if code != exitOK || stderr != "" {
				t.Fatalf("exit %d, stderr %q, want 0 and none", code, stderr)
			}
			want := [][]string{{"-tags", "test", "-race", "-count=1", "./internal/one", "./internal/two"}}
			if !slices.EqualFunc(launched, want, slices.Equal) {
				t.Errorf("go test arguments = %q, want %q", launched, want)
			}
			if !slices.Equal(f.sides, []testsplit.Side{tc.want}) || !slices.Equal(f.gooss, []string{runtime.GOOS}) {
				t.Errorf("asked sides %v on %v, want %v on %s", f.sides, f.gooss, tc.want, runtime.GOOS)
			}
		})
	}
}

// TestRunGoTestStopsBeforeGoTest checks every way run must end without
// starting go test: go test would take an empty list for the current
// directory.
func TestRunGoTestStopsBeforeGoTest(t *testing.T) {
	t.Parallel()
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	args := []string{"run", "product", "--", "-race"}
	for _, tc := range []struct {
		name       string
		ctx        context.Context
		args       []string
		repo       *fakeRepo
		launchErr  error
		wantCode   int
		wantStderr string
	}{
		{"listing_fails", context.Background(), args, &fakeRepo{err: errors.New("boom"), patterns: []string{"./internal/one"}}, nil, exitFailure, "testsplit: "},
		{"list_empty", context.Background(), args, &fakeRepo{err: testsplit.ErrEmptyPackageList}, nil, exitFailure, "is empty"},
		{"canceled_before_start", canceled, args, &fakeRepo{patterns: []string{"./internal/one"}}, nil, exitFailure, "stopped before go test started"},
		{"go_test_cannot_start", context.Background(), args, &fakeRepo{patterns: []string{"./internal/one"}}, errors.New("no go"), exitFailure, "could not be started"},
		{"no_flags", context.Background(), []string{"run", "product", "--"}, &fakeRepo{patterns: []string{"./internal/one"}}, nil, exitUsage, "usage:"},
		{"no_separator", context.Background(), []string{"run", "product", "-race"}, &fakeRepo{patterns: []string{"./internal/one"}}, nil, exitUsage, "usage:"},
		{"unknown_side", context.Background(), []string{"run", "both", "--", "-race"}, &fakeRepo{patterns: []string{"./internal/one"}}, nil, exitUsage, "usage:"},
		{"no_side", context.Background(), []string{"run"}, &fakeRepo{patterns: []string{"./internal/one"}}, nil, exitUsage, "usage:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var launched [][]string
			code, stderr := runGoTestTool(tc.ctx, tc.args, tc.repo, &launched, tc.launchErr)
			if code != tc.wantCode {
				t.Errorf("exit %d, want %d", code, tc.wantCode)
			}
			if !strings.Contains(stderr, tc.wantStderr) {
				t.Errorf("stderr %q does not contain %q", stderr, tc.wantStderr)
			}
			// Only the launch failure reaches the launcher.
			if tc.name != "go_test_cannot_start" && len(launched) != 0 {
				t.Errorf("go test was started: %q", launched)
			}
		})
	}
}

// TestExecGoTestWithoutGo checks that execGoTest, which would replace the test
// process, reports a missing go command as an error instead.
func TestExecGoTestWithoutGo(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := execGoTest(os.Environ(), []string{"-race"}); !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("execGoTest error = %v, want %v", err, exec.ErrNotFound)
	}
}

// execHelperEnv makes the test binary run execGoTest instead of the tests.
const execHelperEnv = "TESTSPLIT_EXEC_HELPER"

// TestExecGoTestReplacesProcess runs execGoTest in a child (the test binary
// itself) with a fake go first on PATH: the fake go must be started as
// "go test" plus the arguments, and must see the caller's environment as it
// is, GIT_* and GOFLAGS included, which the other subcommands filter or replace
// for their children. The child's exit status is the fake go's.
func TestExecGoTestReplacesProcess(t *testing.T) {
	if os.Getenv(execHelperEnv) != "" {
		_ = execGoTest(os.Environ(), []string{"-race", "./internal/one"})
		os.Exit(99) // execGoTest returned: the exec failed
	}
	dir := t.TempDir()
	record := filepath.Join(dir, "record")
	script := "#!/bin/sh\n{ echo \"argv0=$0\"; for a in \"$@\"; do echo \"arg=$a\"; done; echo \"goflags=$GOFLAGS\"; echo \"gitdir=$GIT_DIR\"; } > '" + record + "'\nexit 7\n"
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o700); err != nil { //nolint:gosec // a fake command the test runs
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestExecGoTestReplacesProcess$") //nolint:gosec // the test binary itself
	cmd.Env = append(os.Environ(), execHelperEnv+"=1", "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "GOFLAGS=-mod=mod", "GIT_DIR=/nonexistent")
	err := cmd.Run()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); !ok || exitErr.ExitCode() != 7 {
		t.Fatalf("child ended with %v, want exit status 7 of the fake go", err)
	}
	data, readErr := os.ReadFile(record) //nolint:gosec // a file the test wrote
	if readErr != nil {
		t.Fatal(readErr)
	}
	for _, want := range []string{"arg=test\n", "arg=-race\n", "arg=./internal/one\n", "goflags=-mod=mod\n", "gitdir=/nonexistent\n"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the fake go recorded %q, want it to contain %q", data, want)
		}
	}
}
