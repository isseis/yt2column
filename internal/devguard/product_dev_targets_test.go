//go:build test

package devguard

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isseis/yt2column/internal/doctestutil"
)

// productDevTargets are the four make targets that run one side of the Go
// tests: the packages `testsplit packages <side>` lists, with the flags of the
// local run (make test's first go test command) or of the CI job of the side.
var productDevTargets = []struct {
	target string
	side   string
	local  bool
	// flags are the go test flags of a CI target; a local target takes make
	// test's first go test flags instead.
	flags []string
	// parseNoRace is true when the target goes on to run make
	// test-parse-norace.
	parseNoRace bool
}{
	{target: "test-product", side: "product", local: true, parseNoRace: true},
	{target: "test-dev", side: "dev", local: true},
	{target: "test-product-ci", side: "product", flags: []string{"-tags", "test", "-race", "-count=1"}},
	{target: "test-dev-ci", side: "dev", flags: []string{"-tags", "test", "-race", "-count=1"}},
}

// packagesVariable is how the recipes pass the list to go test: the shell
// variable that holds the list, never a command substitution inside the go
// test line, whose failure would leave go test with no package.
const packagesVariable = "$packages"

// wantGoTestFlags returns the flags target's side-test go test command must
// have.
func wantGoTestFlags(t *testing.T, local bool, flags []string) []string {
	t.Helper()
	if !local {
		return flags
	}
	got, _ := splitGoTestArgs(doctestutil.FirstGoTestArguments(t, makeDryRun(t, "test"), "test"))
	return got
}

// TestProductDevMakeTargets checks the four product and development make
// targets from `make -n`: each runs go test with the flags of its use, on the
// list `testsplit packages <side>` prints and the recipe holds in a shell
// variable, and CLAUDE.md lists each in its "Test Commands" section. The local
// targets use make test's first go test flags so they share Go's caches with
// it. Only the product local target goes on to make test-parse-norace.
func TestProductDevMakeTargets(t *testing.T) {
	t.Parallel()
	claude := doctestutil.ReadDoc(t, claudePath)
	section := doctestutil.SectionByHeading(claude, "### Test Commands")
	if section == "" {
		t.Fatal(`CLAUDE.md has no "### Test Commands" section`)
	}
	for _, tc := range productDevTargets {
		t.Run(tc.target, func(t *testing.T) {
			t.Parallel()
			output := makeDryRun(t, tc.target)
			calls := goTestCalls(t, output, tc.target)
			wantCalls := 1
			if tc.parseNoRace {
				wantCalls = 2
			}
			if len(calls) != wantCalls {
				t.Fatalf("make -n %s runs %d go test commands, want %d; output:\n%s", tc.target, len(calls), wantCalls, output)
			}
			args := calls[0].args
			if len(args) == 0 || args[len(args)-1] != packagesVariable {
				t.Fatalf("make -n %s go test arguments %q do not end with %s", tc.target, args, packagesVariable)
			}
			if got, want := args[:len(args)-1], wantGoTestFlags(t, tc.local, tc.flags); !slices.Equal(got, want) {
				t.Errorf("make -n %s go test flags = %q, want %q", tc.target, got, want)
			}
			if calls[0].redirected {
				t.Errorf("make -n %s redirects or pipes go test's output, want it passed through unchanged", tc.target)
			}
			if want := `testsplit" packages ` + tc.side + ")"; !strings.Contains(output, want) {
				t.Errorf("make -n %s does not read the packages with %q; output:\n%s", tc.target, want, output)
			}
			if tc.parseNoRace && !slices.Contains(calls[1].args, "-p") {
				t.Errorf("make -n %s second go test arguments %q are not make test-parse-norace's", tc.target, calls[1].args)
			}

			bullet := "- `make " + tc.target + "`"
			if !slices.ContainsFunc(strings.Split(section, "\n"), func(line string) bool { return strings.HasPrefix(line, bullet) }) {
				t.Errorf(`CLAUDE.md "### Test Commands" does not list %s`, bullet)
			}
		})
	}
}

// The switches TestProductDevMakeTargetsStopOnFailure sets on the stub.
var productDevFailures = []struct {
	name    string
	prepare func(t *testing.T, s recipeStub)
}{
	{"build_fails", func(t *testing.T, s recipeStub) { s.set(t, stubBuildFails, "") }},
	{"packages_exits_1", func(t *testing.T, s recipeStub) {
		// The substitute tool still prints a line, so a recipe that ignored the
		// exit status would pass go test a list.
		s.set(t, stubToolExit, "1")
		s.set(t, stubToolOutput, "./internal/stub\n")
	}},
	{"packages_empty", func(t *testing.T, s recipeStub) { s.set(t, stubToolOutput, "") }},
}

// goTestRuns returns the calls of the fake go that are go test.
func goTestRuns(run recipeRun) []recipeGoCall {
	var tests []recipeGoCall
	for _, call := range run.goCalls {
		if len(call.args) > 0 && call.args[0] == "test" {
			tests = append(tests, call)
		}
	}
	return tests
}

// TestProductDevMakeTargetsStopOnFailure runs each of the four targets with a
// fake go whose build fails, whose `testsplit packages` exits 1 after printing
// a line, or whose `testsplit packages` prints nothing and exits 0. In each
// case the target must run no go test, which would otherwise test the current
// directory or an empty list, must exit with a non-zero status, and must leave
// TMPDIR empty.
func TestProductDevMakeTargetsStopOnFailure(t *testing.T) {
	t.Parallel()
	for _, tc := range productDevTargets {
		for _, failure := range productDevFailures {
			t.Run(tc.target+"/"+failure.name, func(t *testing.T) {
				t.Parallel()
				s := newRecipeStub(t)
				failure.prepare(t, s)
				run := s.run(t, nil, tc.target)
				if run.code == 0 {
					t.Errorf("make %s exit 0, want non-zero (%s)", tc.target, run)
				}
				if tests := goTestRuns(run); len(tests) != 0 {
					t.Errorf("make %s ran go test %d times, want none: %+v", tc.target, len(tests), tests)
				}
				s.checkTmpEmpty(t)
			})
		}
	}
}

// TestProductDevMakeTargetsRunListedPackages runs each target with a fake go
// and a substitute `testsplit` that prints two packages: go test gets the
// target's flags and exactly those packages, the tool is asked for the
// target's side, and TMPDIR is left empty. The product local target then runs
// make test-parse-norace; no other target runs a second go test.
func TestProductDevMakeTargetsRunListedPackages(t *testing.T) {
	t.Parallel()
	const list = "./internal/one\n./internal/two\n"
	for _, tc := range productDevTargets {
		t.Run(tc.target, func(t *testing.T) {
			t.Parallel()
			s := newRecipeStub(t)
			s.set(t, stubToolOutput, list)
			run := s.run(t, nil, tc.target)
			if run.code != 0 {
				t.Fatalf("make %s exit %d, want 0 (%s)", tc.target, run.code, run)
			}
			if want := []string{"packages", tc.side}; !slices.Equal(run.toolArgs, want) {
				t.Errorf("testsplit arguments = %q, want %q", run.toolArgs, want)
			}
			tests := goTestRuns(run)
			wantTests := 1
			if tc.parseNoRace {
				wantTests = 2
			}
			if len(tests) != wantTests {
				t.Fatalf("make %s ran go test %d times, want %d: %+v", tc.target, len(tests), wantTests, tests)
			}
			want := append(slices.Clone(wantGoTestFlags(t, tc.local, tc.flags)), "./internal/one", "./internal/two")
			if got := tests[0].args[1:]; !slices.Equal(got, want) {
				t.Errorf("go test arguments = %q, want %q", got, want)
			}
			s.checkTmpEmpty(t)
		})
	}
}

// TestProductDevMakeTargetsMktempFailure points TMPDIR at a directory that
// does not exist, so the recipe cannot create its temporary directory: it must
// exit non-zero and run no go build and no go test.
func TestProductDevMakeTargetsMktempFailure(t *testing.T) {
	t.Parallel()
	for _, tc := range productDevTargets {
		t.Run(tc.target, func(t *testing.T) {
			t.Parallel()
			s := newRecipeStub(t)
			missing := filepath.Join(s.tmp, "missing")
			run := s.run(t, []string{"TMPDIR=" + missing}, tc.target)
			if run.code == 0 {
				t.Errorf("make %s exit 0, want non-zero (%s)", tc.target, run)
			}
			if len(run.goCalls) != 0 {
				t.Errorf("make %s ran go %d times, want none: %+v", tc.target, len(run.goCalls), run.goCalls)
			}
		})
	}
}

// TestProductDevMakeTargetsDryRunRunsNothing runs make -n of each target with
// the fake go first on PATH: make runs a recipe line that holds $(MAKE) even
// under -n, so a recipe that put it on the build and go test line would run
// them here.
func TestProductDevMakeTargetsDryRunRunsNothing(t *testing.T) {
	t.Parallel()
	for _, tc := range productDevTargets {
		t.Run(tc.target, func(t *testing.T) {
			t.Parallel()
			s := newRecipeStub(t)
			run := s.run(t, nil, "-n", tc.target)
			if run.code != 0 {
				t.Fatalf("make -n %s exit %d (%s)", tc.target, run.code, run)
			}
			if len(run.goCalls) != 0 || run.toolArgs != nil {
				t.Errorf("make -n %s ran go %d times and the tool %t, want neither", tc.target, len(run.goCalls), run.toolArgs != nil)
			}
		})
	}
}
