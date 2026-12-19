//go:build test

package godepstest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const module = "github.com/isseis/yt2column"

// realRoot returns the module root with the real go command, before a test
// changes PATH.
func realRoot(t *testing.T) string {
	t.Helper()
	root, err := Root()
	if err != nil {
		t.Fatalf("Root() error = %v", err)
	}
	return root
}

// fakeGoOnPath puts a directory holding only a go script with body first on
// PATH, alone, so List runs the script instead of the go command.
func fakeGoOnPath(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte("#!/bin/sh\n"+body), 0o700); err != nil { //nolint:gosec // an executable stub inside the test's temporary directory
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestList(t *testing.T) {
	root := realRoot(t)

	t.Run("lists a package's dependencies", func(t *testing.T) {
		deps, err := List(root, "./internal/writer")
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if err := deps.Require(module+"/internal/llm", "fmt"); err != nil {
			t.Errorf("Require() error = %v, want nil", err)
		}
		if err := deps.Forbid(module+"/internal/pipeline", module+"/cmd/..."); err != nil {
			t.Errorf("Forbid() error = %v, want nil", err)
		}
	})

	failures := []struct {
		name  string
		setup func(t *testing.T)
		pkg   string
	}{
		{"a package that does not exist", func(*testing.T) {}, "./internal/doesnotexist"},
		{"no go on PATH", func(t *testing.T) { t.Setenv("PATH", t.TempDir()) }, "./internal/writer"},
		{"go prints nothing", func(t *testing.T) { fakeGoOnPath(t, "exit 0\n") }, "./internal/writer"},
		{"go prints no package list", func(t *testing.T) { fakeGoOnPath(t, "echo 'not a package list'\n") }, "./internal/writer"},
	}
	for _, tc := range failures {
		t.Run("fails when "+tc.name, func(t *testing.T) {
			tc.setup(t)
			if _, err := List(root, tc.pkg); !errors.Is(err, ErrList) {
				t.Errorf("List() error = %v, want ErrList", err)
			}
		})
	}
}

// TestListWasm checks that the js/wasm listing holds the dependencies a
// js-only file adds, which the native listing of the same package does not:
// the development article generation module imports jsmodule (and through it
// syscall/js) only in its js file.
func TestListWasm(t *testing.T) {
	root := realRoot(t)
	const pkg = "./cmd/yt2column-wasm-dev"
	jsOnly := []string{module + "/internal/extjob/jsmodule", "syscall/js"}
	wasm, err := ListWasm(root, pkg)
	if err != nil {
		t.Fatalf("ListWasm() error = %v", err)
	}
	if err := wasm.Require(jsOnly...); err != nil {
		t.Errorf("ListWasm().Require() error = %v, want nil", err)
	}
	native, err := List(root, pkg)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if err := native.Forbid(jsOnly...); err != nil {
		t.Errorf("List().Forbid(the js-only dependencies) error = %v, want nil", err)
	}
}

func TestRequireAndForbid(t *testing.T) {
	deps, err := List(realRoot(t), "./internal/writer")
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if err := (Deps{}).Require("fmt"); !errors.Is(err, ErrMissing) {
		t.Errorf("Require on a Deps listed for no platform error = %v, want ErrMissing", err)
	}
	if err := deps.Require(module + "/internal/pipeline"); !errors.Is(err, ErrMissing) {
		t.Errorf("Require(a package that is not a dependency) error = %v, want ErrMissing", err)
	}
	for _, pattern := range []string{"fmt", module + "/internal/llm", module + "/internal/...", module + "/internal/llm/..."} {
		if err := deps.Forbid(pattern); !errors.Is(err, ErrForbidden) {
			t.Errorf("Forbid(%q) error = %v, want ErrForbidden", pattern, err)
		}
	}
	// A pattern matches at a path boundary only: internal/ll is not a parent
	// of internal/llm.
	if err := deps.Forbid(module + "/internal/ll/..."); err != nil {
		t.Errorf("Forbid(a prefix that is not a path element) error = %v, want nil", err)
	}
}

func TestCheckNonStandardExact(t *testing.T) {
	deps, err := List(realRoot(t), "./internal/decide")
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	want := []string{
		module + "/internal/tasknaming",
		module + "/internal/decide",
		module + "/internal/modelpattern",
		module + "/internal/harnessmapping",
		module + "/internal/planmarker",
		module + "/internal/cmdrunner",
		module + "/internal/fixprroute",
		module + "/internal/strictjson",
		module + "/internal/gitstate",
		module + "/internal/gitmerge",
		module + "/internal/relayinputs",
	}
	// Exact set in non-sorted order must succeed.
	if err := deps.CheckNonStandardExact(want...); err != nil {
		t.Errorf("CheckNonStandardExact(exact unsorted) error = %v, want nil", err)
	}
	if err := (Deps{}).CheckNonStandardExact(want...); !errors.Is(err, ErrMissing) {
		t.Errorf("CheckNonStandardExact(zero Deps) error = %v, want ErrMissing", err)
	}
	// Extra expected package -> ErrMissing only.
	if err := deps.CheckNonStandardExact(append(want, module+"/internal/pipeline")...); !errors.Is(err, ErrMissing) || errors.Is(err, ErrUnexpected) {
		t.Errorf("CheckNonStandardExact(extra expected) error = %v, want ErrMissing only", err)
	}
	// Non-empty partial expected set -> ErrUnexpected only.
	if err := deps.CheckNonStandardExact(want[:2]...); !errors.Is(err, ErrUnexpected) || errors.Is(err, ErrMissing) {
		t.Errorf("CheckNonStandardExact(partial expected) error = %v, want ErrUnexpected only", err)
	}
	// Swapped package -> both ErrMissing and ErrUnexpected.
	swapped := append([]string{module + "/internal/pipeline"}, want[1:]...)
	if err := deps.CheckNonStandardExact(swapped...); !errors.Is(err, ErrMissing) || !errors.Is(err, ErrUnexpected) {
		t.Errorf("CheckNonStandardExact(swapped) error = %v, want both ErrMissing and ErrUnexpected", err)
	}
}

func TestRoot(t *testing.T) {
	failures := []struct {
		name  string
		setup func(t *testing.T)
	}{
		{"no go on PATH", func(t *testing.T) { t.Setenv("PATH", t.TempDir()) }},
		{"go prints nothing", func(t *testing.T) { fakeGoOnPath(t, "exit 0\n") }},
		{"go prints two lines", func(t *testing.T) { fakeGoOnPath(t, "printf '/a\\n/b\\n'\n") }},
		{"go fails", func(t *testing.T) { fakeGoOnPath(t, "exit 1\n") }},
	}
	for _, tc := range failures {
		t.Run("fails when "+tc.name, func(t *testing.T) {
			tc.setup(t)
			if _, err := Root(); !errors.Is(err, ErrList) {
				t.Errorf("Root() error = %v, want ErrList", err)
			}
		})
	}
}

func TestPackagePath(t *testing.T) {
	root := realRoot(t)

	t.Run("names a main package by its import path", func(t *testing.T) {
		got, err := PackagePath(root, "./cmd/yt2column")
		if err != nil || got != module+"/cmd/yt2column" {
			t.Errorf("PackagePath() = %q, %v, want %q", got, err, module+"/cmd/yt2column")
		}
	})

	failures := []struct {
		name  string
		setup func(t *testing.T)
		pkg   string
	}{
		{"a package that does not exist", func(*testing.T) {}, "./cmd/doesnotexist"},
		{"no go on PATH", func(t *testing.T) { t.Setenv("PATH", t.TempDir()) }, "./cmd/yt2column"},
		{"go prints nothing", func(t *testing.T) { fakeGoOnPath(t, "exit 0\n") }, "./cmd/yt2column"},
		{"go prints two lines", func(t *testing.T) { fakeGoOnPath(t, "printf 'a\\t/x\\nb\\t/y\\n'\n") }, "./cmd/yt2column"},
	}
	for _, tc := range failures {
		t.Run("fails when "+tc.name, func(t *testing.T) {
			tc.setup(t)
			if _, err := PackagePath(root, tc.pkg); !errors.Is(err, ErrList) {
				t.Errorf("PackagePath() error = %v, want ErrList", err)
			}
		})
	}
}

// TestChildEnv checks that the child go command gets the target platform and
// the fixed settings, whatever the process environment holds, and keeps the
// rest.
func TestChildEnv(t *testing.T) {
	t.Setenv("GOOS", "windows")
	t.Setenv("GOARCH", "386")
	t.Setenv("GOFLAGS", "-tags=test")
	t.Setenv("GOWORK", "/tmp/go.work")
	t.Setenv("GODEPSTEST_KEPT", "kept")
	env := childEnv(target{goos: "js", goarch: "wasm"})
	values := map[string][]string{}
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		values[name] = append(values[name], value)
	}
	want := map[string]string{
		"GOOS": "js", "GOARCH": "wasm", "GOFLAGS": "", "GOWORK": "off", "GOTOOLCHAIN": "local",
		"GOENV": "off", "GOPROXY": "off", "GODEPSTEST_KEPT": "kept",
	}
	for name, value := range want {
		if got := values[name]; len(got) != 1 || got[0] != value {
			t.Errorf("%s = %q, want exactly [%q]", name, got, value)
		}
	}
}
