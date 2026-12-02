//go:build test

package devguard

import (
	"maps"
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

// TestProductDevMakeTargets checks that CLAUDE.md lists each of the four
// product and development make targets in its "Test Commands" section. What
// the targets run is checked by TestProductDevMakeTargetsRunListedPackages,
// which runs them, and the failure cases by the tests after it.
func TestProductDevMakeTargets(t *testing.T) {
	t.Parallel()
	claude := doctestutil.ReadDoc(t, claudePath)
	section := doctestutil.SectionByHeading(claude, "### Test Commands")
	if section == "" {
		t.Fatal(`CLAUDE.md has no "### Test Commands" section`)
	}
	for _, tc := range productDevTargets {
		bullet := "- `make " + tc.target + "`"
		if !slices.ContainsFunc(strings.Split(section, "\n"), func(line string) bool { return strings.HasPrefix(line, bullet) }) {
			t.Errorf(`CLAUDE.md "### Test Commands" does not list %s`, bullet)
		}
	}
}

// The switches TestProductDevMakeTargetsStopOnFailure sets on the stub.
var productDevFailures = []struct {
	name    string
	prepare func(t *testing.T, s recipeStub)
	// wantStderr, when set, is the recipe's own message that tells the guard
	// apart from the later ones: without the build guard, the missing tool
	// would still make the listing fail and stop the recipe.
	wantStderr string
}{
	{"build_fails", func(t *testing.T, s recipeStub) { s.set(t, stubBuildFails, "") }, "building the tool failed"},
	{"packages_exits_1", func(t *testing.T, s recipeStub) {
		// The substitute tool still prints a line, so a recipe that ignored the
		// exit status would pass go test a list.
		s.set(t, stubToolExit, "1")
		s.set(t, stubToolOutput, "./internal/stub\n")
	}, ""},
	{"packages_empty", func(t *testing.T, s recipeStub) { s.set(t, stubToolOutput, "") }, ""},
}

// recordedGoTests returns the calls of the fake go that are go test.
func recordedGoTests(run recipeRun) []recipeGoCall {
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
				if failure.wantStderr != "" && !strings.Contains(run.stderr, failure.wantStderr) {
					t.Errorf("make %s standard error = %q, want it to contain %q", tc.target, run.stderr, failure.wantStderr)
				}
				if tests := recordedGoTests(run); len(tests) != 0 {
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
			if len(run.goCalls) == 0 || run.goCalls[0].args[0] != "build" || !maps.Equal(run.goCalls[0].env, coverageCompareGoEnv) {
				t.Errorf("first go call = %+v, want go build with the coverage-compare go environment %v", run.goCalls[0], coverageCompareGoEnv)
			}
			tests := recordedGoTests(run)
			wantTests := 1
			if tc.parseNoRace {
				wantTests = 2
			}
			if len(tests) != wantTests {
				t.Fatalf("make %s ran go test %d times, want %d: %+v", tc.target, len(tests), wantTests, tests)
			}
			if tc.parseNoRace {
				// The dry run prints the quotes the shell strips before go sees
				// the arguments.
				// goTestCalls would stop at the | of the -run pattern, so read
				// the fields after "go test" directly.
				var wantParse []string
				for line := range strings.Lines(makeDryRun(t, "test-parse-norace")) {
					if _, after, ok := strings.Cut(line, " go test "); ok {
						for arg := range strings.FieldsSeq(after) {
							wantParse = append(wantParse, strings.Trim(arg, "'"))
						}
					}
				}
				if got := tests[1].args[1:]; !slices.Equal(got, wantParse) {
					t.Errorf("second go test arguments = %q, want make test-parse-norace's %q", got, wantParse)
				}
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
