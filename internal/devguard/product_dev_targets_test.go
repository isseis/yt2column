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
// tests: `testsplit run <side> -- <flags>`, which runs go test on the packages
// the side lists, with the flags of the local run (make test's first go test
// command) or of the CI job of the side.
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
// the targets run is checked by TestProductDevMakeTargetsRunTestsplit, which
// runs them, and the failure cases by the tests after it. The listing, the
// stops on a bad list, and the start of go test are checked in cmd/testsplit.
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

// sideTestsplit returns the path the tests give a target as TESTSPLIT, so the
// build of the substitute tool never lands in the repository's build/, where a
// script that is not an object file would make the next real `go build -o`
// refuse it.
func sideTestsplit(s recipeStub) string {
	return filepath.Join(s.tmp, "testsplit")
}

// TestProductDevMakeTargetsRunTestsplit runs each target with a fake go and a
// substitute `testsplit` that goes in place of the build: the build is of
// ./cmd/testsplit into TESTSPLIT under the coverage-compare go environment, the
// tool is run with `run <side> -- <flags>`, and make itself starts no go test
// but the second one of test-product, which is make test-parse-norace.
func TestProductDevMakeTargetsRunTestsplit(t *testing.T) {
	t.Parallel()
	for _, tc := range productDevTargets {
		t.Run(tc.target, func(t *testing.T) {
			t.Parallel()
			s := newRecipeStub(t)
			out := sideTestsplit(s)
			run := s.run(t, nil, tc.target, "TESTSPLIT="+out)
			if run.code != 0 {
				t.Fatalf("make %s exit %d, want 0 (%s)", tc.target, run.code, run)
			}
			want := append([]string{"run", tc.side, "--"}, wantGoTestFlags(t, tc.local, tc.flags)...)
			if !slices.Equal(run.toolArgs, want) {
				t.Errorf("testsplit arguments = %q, want %q", run.toolArgs, want)
			}
			if len(run.goCalls) == 0 {
				t.Fatalf("make %s ran no go command", tc.target)
			}
			build := run.goCalls[0]
			if len(build.args) == 0 || build.args[0] != "build" || build.args[len(build.args)-1] != "./cmd/testsplit" || !maps.Equal(build.env, coverageCompareGoEnv) {
				t.Errorf("first go call = %+v, want go build of ./cmd/testsplit with the coverage-compare go environment %v", build, coverageCompareGoEnv)
			}
			if i := slices.Index(build.args, "-o"); i < 0 || i+1 >= len(build.args) || build.args[i+1] != out {
				t.Errorf("go build arguments = %q, want -o %s", build.args, out)
			}
			tests := recordedGoTests(run)
			if !tc.parseNoRace {
				if len(tests) != 0 {
					t.Errorf("make %s ran go test %d times itself, want none (testsplit starts it): %+v", tc.target, len(tests), tests)
				}
				return
			}
			if len(tests) != 1 {
				t.Fatalf("make %s ran go test %d times, want 1 (make test-parse-norace): %+v", tc.target, len(tests), tests)
			}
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
			if got := tests[0].args[1:]; !slices.Equal(got, wantParse) {
				t.Errorf("go test arguments = %q, want make test-parse-norace's %q", got, wantParse)
			}
		})
	}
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

// TestProductDevMakeTargetsStopOnFailure makes the build fail, and then makes
// testsplit exit 1: each target must exit non-zero, run the tool only in the
// second case, and not go on to make test-parse-norace (no go test at all).
// When the build fails, an older testsplit is left at TESTSPLIT, as after an
// earlier successful build: a recipe that went on would run it. Without it, the
// missing file would stop the second line by itself.
func TestProductDevMakeTargetsStopOnFailure(t *testing.T) {
	t.Parallel()
	for _, tc := range productDevTargets {
		for _, failure := range []struct {
			name     string
			prepare  func(t *testing.T, s recipeStub)
			wantTool bool
		}{
			{"build_fails", func(t *testing.T, s recipeStub) {
				s.set(t, stubBuildFails, "")
				writeStubFile(t, sideTestsplit(s), readFile(t, filepath.Join(s.config, "tool")), 0o700)
			}, false},
			{"testsplit_exits_1", func(t *testing.T, s recipeStub) { s.set(t, stubToolExit, "1") }, true},
		} {
			t.Run(tc.target+"/"+failure.name, func(t *testing.T) {
				t.Parallel()
				s := newRecipeStub(t)
				failure.prepare(t, s)
				run := s.run(t, nil, tc.target, "TESTSPLIT="+sideTestsplit(s))
				if run.code == 0 {
					t.Errorf("make %s exit 0, want non-zero (%s)", tc.target, run)
				}
				if ran := run.toolArgs != nil; ran != failure.wantTool {
					t.Errorf("make %s ran testsplit = %t, want %t", tc.target, ran, failure.wantTool)
				}
				if tests := recordedGoTests(run); len(tests) != 0 {
					t.Errorf("make %s ran go test %d times, want none: %+v", tc.target, len(tests), tests)
				}
			})
		}
	}
}

// TestProductDevMakeTargetsDryRunRunsNothing runs make -n of each target with
// the fake go first on PATH: make runs a recipe line that holds $(MAKE) even
// under -n, so a recipe that put it on the build line would run the build
// here.
func TestProductDevMakeTargetsDryRunRunsNothing(t *testing.T) {
	t.Parallel()
	for _, tc := range productDevTargets {
		t.Run(tc.target, func(t *testing.T) {
			t.Parallel()
			s := newRecipeStub(t)
			run := s.run(t, nil, "-n", tc.target, "TESTSPLIT="+sideTestsplit(s))
			if run.code != 0 {
				t.Fatalf("make -n %s exit %d (%s)", tc.target, run.code, run)
			}
			if len(run.goCalls) != 0 || run.toolArgs != nil {
				t.Errorf("make -n %s ran go %d times and the tool %t, want neither", tc.target, len(run.goCalls), run.toolArgs != nil)
			}
		})
	}
}
