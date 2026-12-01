//go:build test

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/doctestutil"
	claudetestutil "github.com/isseis/yt2column/internal/llm/claude/testutil"
	deepseektestutil "github.com/isseis/yt2column/internal/llm/deepseek/testutil"
	openaitestutil "github.com/isseis/yt2column/internal/llm/openai/testutil"
	"github.com/isseis/yt2column/internal/llm/provider"
)

const (
	// repositoryRoot is where the Makefile lives, relative to this package.
	repositoryRoot = "../.."

	// deepSeekIntegrationTarget is the make target that runs the DeepSeek
	// adapter's charged integration test.
	deepSeekIntegrationTarget = "test-integration-deepseek"

	// claudeIntegrationTarget is the make target that runs the Claude
	// adapter's charged integration test.
	claudeIntegrationTarget = "test-integration-claude"

	// openAIIntegrationTarget is the make target that runs the OpenAI
	// adapter's charged integration test.
	openAIIntegrationTarget = "test-integration-openai"

	// transcriptIntegrationTarget is the make target that runs the
	// transcript integration test, which has no opt-in.
	transcriptIntegrationTarget = "test-integration"
)

// TestMakeTestIntegrationCLI checks the target that runs the CLI integration
// test. It makes one Generate call, so the -timeout value must exceed
// provider.LLMTimeout.
// Serial: maketestutil writes a stub executable and make starts it at once.
func TestMakeTestIntegrationCLI(t *testing.T) {
	requireSerial(t)
	deepseektestutil.CheckChargedTarget(t, deepseektestutil.ChargedTarget{
		Root:       repositoryRoot,
		Target:     cliIntegrationOptions.MakeTarget,
		OptInEnv:   cliIntegrationOptions.OptInEnv,
		Package:    "./cmd/yt2column",
		MinTimeout: provider.LLMTimeout,
	})
}

// TestMakeOptInsAreTargetSpecific pins that each integration target exports
// no opt-in but its own, so running one never arms another's test. That the
// own opt-in is exported is checked by each target's own test.
// Serial: maketestutil writes a stub executable and make starts it at once.
func TestMakeOptInsAreTargetSpecific(t *testing.T) {
	requireSerial(t)
	optIns := []string{
		deepseektestutil.DeepSeekOptInEnv,
		deepseektestutil.CLIOptInEnv,
		claudetestutil.OptInEnv,
		openaitestutil.OptInEnv,
	}
	for _, tc := range []struct {
		target string
		own    string // empty for a target with no opt-in
	}{
		{target: transcriptIntegrationTarget},
		{target: deepSeekIntegrationTarget, own: deepseektestutil.DeepSeekOptInEnv},
		{target: claudeIntegrationTarget, own: claudetestutil.OptInEnv},
		{target: openAIIntegrationTarget, own: openaitestutil.OptInEnv},
		{target: cliIntegrationOptions.MakeTarget, own: deepseektestutil.CLIOptInEnv},
	} {
		t.Run(tc.target, func(t *testing.T) {
			_, invocation := deepseektestutil.RunMakeTarget(t, repositoryRoot, tc.target, nil,
				claudetestutil.OptInEnv, openaitestutil.OptInEnv)
			for _, optIn := range optIns {
				if value, ok := invocation.Env[optIn]; ok && optIn != tc.own {
					t.Errorf("make %s exported %s=%q", tc.target, optIn, value)
				}
			}
		})
	}
}

// gateRecorder is a testing.TB that records Skip and Fatal instead of ending
// the test, so a test can observe what gateCLIIntegration decided and that it
// did not go on to call the body. It embeds a nil testing.TB, so any other
// method the gate might call (Skipf, Fatalf, SkipNow, ...) panics instead of
// reaching the real test and letting a case pass unchecked.
type gateRecorder struct {
	testing.TB
	skipped []string
	failed  []string
}

// Helper is a no-op; the gate calls it first.
func (r *gateRecorder) Helper() {}

// Skip records the reason instead of skipping.
func (r *gateRecorder) Skip(args ...any) {
	r.skipped = append(r.skipped, fmt.Sprint(args...))
}

// Fatal records the reason instead of failing.
func (r *gateRecorder) Fatal(args ...any) {
	r.failed = append(r.failed, fmt.Sprint(args...))
}

// TestCLIIntegrationSettings checks the decision the CLI integration test
// makes in each environment: it runs only with its own opt-in set to exactly
// 1, fails rather than skips without the test API key even when the
// production key is set, and fails on an HTTP/2 debug setting. When it does
// not run, the body that calls run and the LLM client is never reached, and
// the reason holds neither key nor the last eight characters of either.
func TestCLIIntegrationSettings(t *testing.T) {
	t.Parallel()
	const (
		testKey       = "sk-integration-TESTKEYVALUE-0123456789-TAIL8TST"
		productionKey = testAPIKey
		model         = "deepseek-custom"
	)
	// The environment names the CLI opt-in directly, not through
	// cliIntegrationOptions, so a wrong opt-in in the options is caught.
	complete := map[string]string{
		deepseektestutil.CLIOptInEnv: deepseektestutil.OptInValue,
		deepseektestutil.APIKeyEnv:   testKey,
		deepseektestutil.ModelEnv:    model,
		"DEEPSEEK_API_KEY":           productionKey,
	}
	keys := []string{testKey, testKey[len(testKey)-8:], productionKey, productionKey[len(productionKey)-8:]}

	// outcomes counts what the gate did: called the body, skipped, failed.
	type outcomes struct{ ran, skipped, failed int }
	var (
		ran     = outcomes{ran: 1}
		skipped = outcomes{skipped: 1}
		failed  = outcomes{failed: 1}
	)
	for _, tc := range []struct {
		name   string
		change map[string]string
		want   outcomes
	}{
		{name: "opt_in_unset", change: map[string]string{deepseektestutil.CLIOptInEnv: ""}, want: skipped},
		{name: "opt_in_zero", change: map[string]string{deepseektestutil.CLIOptInEnv: "0"}, want: skipped},
		{name: "opt_in_true", change: map[string]string{deepseektestutil.CLIOptInEnv: "true"}, want: skipped},
		{name: "opt_in_padded", change: map[string]string{deepseektestutil.CLIOptInEnv: " 1"}, want: skipped},
		{name: "deepseek_opt_in_only", change: map[string]string{deepseektestutil.CLIOptInEnv: "", deepseektestutil.DeepSeekOptInEnv: deepseektestutil.OptInValue}, want: skipped},
		{name: "test_key_missing_with_production_key_set", change: map[string]string{deepseektestutil.APIKeyEnv: ""}, want: failed},
		{name: "godebug_http2debug_1", change: map[string]string{deepseektestutil.GODEBUGEnv: "http2debug=1"}, want: failed},
		{name: "godebug_http2debug_2_among_others", change: map[string]string{deepseektestutil.GODEBUGEnv: "gctrace=1,http2debug=2"}, want: failed},
		{name: "complete", want: ran},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := maps.Clone(complete)
			maps.Copy(env, tc.change)
			recorder := &gateRecorder{}
			var bodySettings []deepseektestutil.IntegrationSettings
			gateCLIIntegration(recorder, func(name string) string { return env[name] }, func(s deepseektestutil.IntegrationSettings) {
				bodySettings = append(bodySettings, s)
			})

			got := outcomes{ran: len(bodySettings), skipped: len(recorder.skipped), failed: len(recorder.failed)}
			if got != tc.want {
				t.Fatalf("gate outcomes = %+v, want %+v", got, tc.want)
			}
			for _, reason := range recorder.skipped {
				// A skip must point at the CLI's own opt-in and target, never
				// at the other charged target.
				for _, want := range []string{deepseektestutil.CLIOptInEnv, "make test-integration-cli`"} {
					if !strings.Contains(reason, want) {
						t.Errorf("skip reason %q does not mention %q", reason, want)
					}
				}
			}
			for _, reason := range slices.Concat(recorder.skipped, recorder.failed) {
				for _, key := range keys {
					if strings.Contains(reason, key) {
						t.Error("the reason holds an API key or its last eight characters")
					}
				}
			}
			if tc.want != ran {
				return
			}
			if bodySettings[0].Model != model {
				t.Errorf("Model = %q, want %q", bodySettings[0].Model, model)
			}
			if key, err := bodySettings[0].APIKey.Reveal(); err != nil || key != testKey {
				t.Errorf("APIKey is not the value of %s (Reveal error = %v)", deepseektestutil.APIKeyEnv, err)
			}
		})
	}
}

// TestCLIIntegrationTestBuildTag pins the build tag that keeps the CLI
// integration test, which calls the real DeepSeek API, out of `make test`
// while `make lint` still compiles it through `go vet -tags integration`.
func TestCLIIntegrationTestBuildTag(t *testing.T) {
	t.Parallel()
	if err := deepseektestutil.FirstLineIs("integration_test.go", "//go:build integration"); err != nil {
		t.Errorf("integration_test.go must start with %q: %v", "//go:build integration", err)
	}
}

// makeDryRun returns what `make -n target` prints, run in the repository root
// with only PATH and HOME, so the outer make's MAKEFLAGS and variables do not
// change the expansion.
func makeDryRun(t *testing.T, target string) string {
	t.Helper()
	// Read the Makefile from this process before running make: a file the test
	// process opens is part of the test's cache key, so editing the Makefile
	// alone cannot leave a cached PASS behind.
	if _, err := os.ReadFile(filepath.Join(repositoryRoot, "Makefile")); err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	makePath, err := exec.LookPath("make")
	if err != nil {
		t.Fatalf("make is not on PATH: %v", err)
	}
	cmd := exec.Command(makePath, "-n", target) //nolint:gosec // make from PATH with a fixed target
	cmd.Dir = repositoryRoot
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n %s error = %v, output:\n%s", target, err, output)
	}
	return string(output)
}

// builtPackages returns the packages and output files of the `go build` lines
// of a dry run: package to the -o value of its line.
func builtPackages(output string) map[string]string {
	built := map[string]string{}
	for line := range strings.Lines(output) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[1] != "build" {
			continue
		}
		out := ""
		for i, field := range fields[:len(fields)-1] {
			if field == "-o" {
				out = fields[i+1]
			}
		}
		built[fields[len(fields)-1]] = out
	}
	return built
}

// TestMakeBuildBuildsOnlyTheCLI checks the recipes `make -n` expands for the
// build and all targets: each builds exactly the CLI. The recipes are read
// after expansion, since the Makefile names the package through a variable.
func TestMakeBuildBuildsOnlyTheCLI(t *testing.T) {
	t.Parallel()
	want := []string{"./cmd/yt2column"}
	for _, target := range []string{"build", "all"} {
		t.Run(target, func(t *testing.T) {
			output := makeDryRun(t, target)
			got := slices.Sorted(maps.Keys(builtPackages(output)))
			if !slices.Equal(got, want) {
				t.Errorf("make -n %s builds %v, want exactly %v; output:\n%s", target, got, want, output)
			}
		})
	}
}

// TestMakeWasmCheck checks the recipe `make -n wasm-check` expands: every go
// command it runs is for js/wasm, it builds exactly the two article
// generation modules (which builds every package they depend on), and it vets
// exactly the packages with a file only a js build compiles, along with
// writer and transcript.
func TestMakeWasmCheck(t *testing.T) {
	t.Parallel()
	output := makeDryRun(t, "wasm-check")
	got := map[string][]string{}
	for line := range strings.Lines(output) {
		fields := strings.Fields(line)
		env := map[string]string{}
		for len(fields) > 0 && strings.Contains(fields[0], "=") {
			name, value, _ := strings.Cut(fields[0], "=")
			env[name] = value
			fields = fields[1:]
		}
		if len(fields) < 2 {
			continue
		}
		if env["GOOS"] != "js" || env["GOARCH"] != "wasm" {
			t.Errorf("make -n wasm-check runs a command not for js/wasm: %q", strings.TrimSpace(line))
		}
		got[fields[1]] = append(got[fields[1]], fields[2:]...)
	}
	want := map[string][]string{
		"build": {"./cmd/yt2column-wasm", "./cmd/yt2column-wasm-dev"},
		"vet": {
			"./cmd/yt2column-wasm", "./cmd/yt2column-wasm-dev", "./internal/extjob/jsmodule",
			"./internal/llm/claude", "./internal/llm/llmhttp", "./internal/transcript", "./internal/writer",
		},
	}
	for _, packages := range got {
		slices.Sort(packages)
	}
	if !maps.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Errorf("make -n wasm-check runs %v, want %v; output:\n%s", got, want, output)
	}
}

// preCommitGoTest is the id of the pre-commit hook that runs the Go tests when
// a commit changes a Go file.
const preCommitGoTest = "go-test"

// preCommitPathWrapper is the script the go-test hook runs its go test through.
// It takes away the exec-path git puts at the front of PATH for a hook, so the
// tests that read PATH see the value make test saw and the hook can reuse
// make test's cached results.
const preCommitPathWrapper = "tools/without-git-exec-path.sh"

// firstGoTestArguments returns the arguments of the first `go test` line of a
// make dry run and fails when the output has none.
func firstGoTestArguments(t *testing.T, output, target string) []string {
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

// goTestHookFields is the field set the go-test hook may have. pre-commit
// builds the command from entry plus args and, when pass_filenames is true, the
// staged file names, so an added field could widen what runs (-count=1, the
// file names) or narrow when it runs (files, exclude, stages). A field outside
// this set is a failure, so it cannot be added without the guard's author
// deciding what it means for the command, and the fields that decide where and
// how the entry runs (language, types, pass_filenames) are also checked by
// value.
var goTestHookFields = []string{"id", "name", "entry", "language", "types", "pass_filenames"}

// hookEntry returns the entry of the go-test hook of the file's `local`
// repository, and fails when that repository or the hook is missing, the hook
// appears more than once, repeats a field, has no entry, or has a field
// goTestHookFields does not list or a value of language, types or
// pass_filenames that changes how the hook runs. The hook's fields end at the
// next list item at the hook's own indentation, so a multi-line value is read
// as a field, and fails as one, instead of ending the hook.
func hookEntry(t *testing.T, name, content, id string) string {
	t.Helper()
	lines := strings.Split(content, "\n")
	local := -1
	for i, line := range lines {
		// A repository is one list item of the file's top-level list:
		// "-   repo: local".
		if item := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-")); item == "repo: local" {
			if local >= 0 {
				t.Fatalf("%s: more than one local repository", name)
			}
			local = i
		}
	}
	if local < 0 {
		t.Fatalf("%s: no local repository", name)
	}
	// The local repository ends where the next top-level list item begins; its
	// hooks are indented under it.
	end := len(lines)
	for i := local + 1; i < len(lines); i++ {
		if line := lines[i]; !strings.HasPrefix(line, " ") && strings.HasPrefix(strings.TrimSpace(line), "-") {
			end = i
			break
		}
	}
	idLine := -1
	for i := local + 1; i < end; i++ {
		// The id is the first key of the hook's list item: "-   id: <id>".
		if strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), "-")) != "id: "+id {
			continue
		}
		if idLine >= 0 {
			t.Fatalf("%s: more than one hook with id %s", name, id)
		}
		idLine = i
	}
	if idLine < 0 {
		t.Fatalf("%s: the local repository has no hook with id %s", name, id)
	}
	// A hook's fields are indented under its "-" item, so the next item at the
	// item's own indentation ends the hook. Testing for "- " in the trimmed
	// line instead would end it inside a multi-line value whose line starts
	// with "- ", and the fields after it would never be checked.
	itemIndent := len(lines[idLine]) - len(strings.TrimLeft(lines[idLine], " "))
	fields := map[string]string{}
	for _, line := range lines[idLine+1 : end] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if len(line)-len(strings.TrimLeft(line, " ")) <= itemIndent {
			break // the next hook
		}
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok {
			t.Fatalf("%s: hook %s: cannot read the field %q", name, id, trimmed)
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if _, repeated := fields[key]; repeated {
			t.Fatalf("%s: hook %s has the field %s twice", name, id, key)
		}
		fields[key] = value
	}
	for key := range fields {
		if !slices.Contains(goTestHookFields, key) {
			t.Errorf("%s: hook %s has the field %q, want one of %v", name, id, key, goTestHookFields)
		}
	}
	for key, want := range map[string]string{"language": "system", "types": "[go]", "pass_filenames": "false"} {
		if got := fields[key]; got != want {
			t.Errorf("%s: hook %s %s = %q, want %q", name, id, key, got, want)
		}
	}
	entry, ok := fields["entry"]
	if !ok {
		t.Fatalf("%s: hook %s has no entry", name, id)
	}
	return entry
}

// TestPreCommitGoTestMatchesMakeTest checks that the pre-commit go-test hook
// runs make test's first go test command. Go keys its build and test result
// caches on the flags, so a flag that differs between the two splits the
// caches and, without -race, drops the data race check from the commit; the
// hook runs it through preCommitPathWrapper, whose behavior
// TestWithoutGitExecPath checks; a
// flag that differs in make test-ci changes what CI runs. The hook is checked
// as a whole and only in the local repository: a field that appends to the
// command (args), adds the staged file names (pass_filenames), or narrows when
// it runs (files, exclude, stages) fails, as does a language, types, or
// pass_filenames value that changes how it runs, because the entry alone no
// longer says what runs. The hook is read
// from `.pre-commit-config.yaml` in this process, so editing that file alone
// cannot leave a cached pass behind.
func TestPreCommitGoTestMatchesMakeTest(t *testing.T) {
	t.Parallel()
	const wantTest = "go test -tags test -race -v ./..."
	if got := "go test " + strings.Join(firstGoTestArguments(t, makeDryRun(t, "test"), "test"), " "); got != wantTest {
		t.Errorf("make test first go test command = %q, want %q", got, wantTest)
	}

	path := filepath.Join(repositoryRoot, ".pre-commit-config.yaml")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read .pre-commit-config.yaml: %v", err)
	}
	if got, want := hookEntry(t, ".pre-commit-config.yaml", string(content), preCommitGoTest), preCommitPathWrapper+" "+wantTest; got != want {
		t.Errorf(".pre-commit-config.yaml hook %s entry = %q, want %q", preCommitGoTest, got, want)
	}

	args := firstGoTestArguments(t, makeDryRun(t, "test-ci"), "test-ci")
	for _, want := range []string{"-race", "-count=1", "./..."} {
		if !slices.Contains(args, want) {
			t.Errorf("make test-ci go test arguments %q do not have %s", args, want)
		}
	}
	if i := slices.Index(args, "-tags"); i < 0 || i+1 >= len(args) || args[i+1] != "test" {
		t.Errorf("make test-ci go test arguments %q do not have -tags test", args)
	}
}

// goTestCall is one `go test` command of a make dry run.
type goTestCall struct {
	args []string
	// redirected is true when a shell symbol ended the arguments, so the
	// recipe pipes or redirects go test's output instead of passing it on.
	redirected bool
}

// goTestCalls returns every `go test` command of a make dry run, in order.
// The doc-guard recipe captures go test's output, so its `go test` starts
// inside a command substitution rather than at the beginning of the line; the
// arguments run from the two words to the first word that carries a shell
// symbol. The test looks for the symbols anywhere in the word, so a redirection
// written with a file descriptor before it, such as 2>&1, also ends the
// command.
func goTestCalls(t *testing.T, output, target string) []goTestCall {
	t.Helper()
	var calls []goTestCall
	for line := range strings.Lines(output) {
		fields := strings.Fields(line)
		for i := 0; i+1 < len(fields); i++ {
			if fields[i] != "go" || fields[i+1] != "test" {
				continue
			}
			call := goTestCall{}
			for _, field := range fields[i+2:] {
				if strings.ContainsAny(field, ">;|&") {
					call.redirected = true
					break
				}
				call.args = append(call.args, field)
			}
			calls = append(calls, call)
		}
	}
	if len(calls) == 0 {
		t.Fatalf("make -n %s runs no go test command; output:\n%s", target, output)
	}
	return calls
}

// splitGoTestArgs separates the arguments of a go test command: a package
// starts with "./", and any other argument is a flag.
func splitGoTestArgs(args []string) (flags, packages []string) {
	for _, arg := range args {
		if strings.HasPrefix(arg, "./") {
			packages = append(packages, arg)
			continue
		}
		flags = append(flags, arg)
	}
	return flags, packages
}

// TestMakeDocGuardTargets checks the two documentation-guard targets: each
// runs go test once, doc-guard uses make test's first go test command's flags
// so a preceding make test shares Go's caches, doc-guard-ci passes its output
// through unchanged, and both use the same package list.
func TestMakeDocGuardTargets(t *testing.T) {
	t.Parallel()
	calls := map[string]goTestCall{}
	for _, target := range []string{"doc-guard", "doc-guard-ci"} {
		got := goTestCalls(t, makeDryRun(t, target), target)
		if len(got) != 1 {
			t.Fatalf("make -n %s runs %d go test commands, want one", target, len(got))
		}
		calls[target] = got[0]
	}
	docGuardFlags, docGuardPackages := splitGoTestArgs(calls["doc-guard"].args)
	ciFlags, ciPackages := splitGoTestArgs(calls["doc-guard-ci"].args)

	testFlags, _ := splitGoTestArgs(firstGoTestArguments(t, makeDryRun(t, "test"), "test"))
	if !slices.Equal(docGuardFlags, testFlags) {
		t.Errorf("make doc-guard go test flags = %q, want make test's first go test flags %q", docGuardFlags, testFlags)
	}
	if i := slices.Index(ciFlags, "-tags"); i < 0 || i+1 >= len(ciFlags) || ciFlags[i+1] != "test" {
		t.Errorf("make doc-guard-ci go test flags %q do not have -tags test", ciFlags)
	}
	if !slices.Contains(ciFlags, "-count=1") {
		t.Errorf("make doc-guard-ci go test flags %q do not have -count=1", ciFlags)
	}
	if slices.Contains(ciFlags, "-race") {
		t.Errorf("make doc-guard-ci go test flags %q have -race", ciFlags)
	}
	if len(docGuardPackages) == 0 {
		t.Error("make doc-guard runs go test with no package")
	}
	if !slices.Equal(docGuardPackages, ciPackages) {
		t.Errorf("make doc-guard go test packages = %q, want doc-guard-ci's %q", docGuardPackages, ciPackages)
	}
	if !slices.Contains(docGuardPackages, "./cmd/yt2column") {
		t.Errorf("make doc-guard go test packages %q do not include ./cmd/yt2column", docGuardPackages)
	}
	if calls["doc-guard-ci"].redirected {
		t.Error("make doc-guard-ci redirects or pipes go test's output, want it passed through unchanged")
	}
}

// docGuardStub is a fake go for the doc-guard output test: its go test prints
// a fixed -v-shaped output and exits 0, or prints a failing output and exits 1
// when the fail switch file exists. The failing output is split between the
// two streams, as go writes build errors and race reports to standard error.
type docGuardStub struct {
	bin    string // holds the fake go, first on PATH
	config string // holds the switch file
}

const (
	docGuardFailSwitch = "fail"

	docGuardPassLine   = "ok  stub/pkg 0.001s\n"
	docGuardFailOutput = "=== RUN   TestStub\n--- FAIL: TestStub (0.00s)\nFAIL\nFAIL stub/pkg 0.001s\n"
)

// newDocGuardStub writes the fake go. The script embeds its config directory
// in single quotes, so a directory holding one is refused.
func newDocGuardStub(t *testing.T) docGuardStub {
	t.Helper()
	s := docGuardStub{bin: t.TempDir(), config: t.TempDir()}
	for _, dir := range []string{s.bin, s.config} {
		if strings.Contains(dir, "'") {
			t.Fatalf("temporary directory %q holds a single quote", dir)
		}
	}
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" != test ]; then
	exit 1
fi
if [ -e '%s/%s' ]; then
	printf '%%s\n' '=== RUN   TestStub' '--- FAIL: TestStub (0.00s)'
	printf '%%s\n' 'FAIL' 'FAIL stub/pkg 0.001s' >&2
	exit 1
fi
printf '%%s\n' '=== RUN   TestStub' '--- PASS: TestStub (0.00s)' 'ok  stub/pkg 0.001s'
`, s.config, docGuardFailSwitch)
	writeStubFile(t, filepath.Join(s.bin, "go"), script, 0o700)
	return s
}

// set turns the fake go's failure on.
func (s docGuardStub) set(t *testing.T) {
	t.Helper()
	writeStubFile(t, filepath.Join(s.config, docGuardFailSwitch), "", 0o600)
}

// run runs make doc-guard with the fake go first on PATH and returns its
// standard output, standard error, and exit code.
func (s docGuardStub) run(t *testing.T) (string, string, int) {
	t.Helper()
	// Read the Makefile from this process before running make: a file the test
	// process opens is part of the test's cache key, so editing the Makefile
	// alone cannot leave a cached PASS behind.
	if _, err := os.ReadFile(filepath.Join(repositoryRoot, "Makefile")); err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	makePath, err := exec.LookPath("make")
	if err != nil {
		t.Fatalf("make is not on PATH: %v", err)
	}
	cmd := exec.Command(makePath, "doc-guard") //nolint:gosec // make from PATH with a fixed target
	cmd.Dir = repositoryRoot
	cmd.Env = []string{
		"PATH=" + s.bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	code := 0
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("make doc-guard: %v", err)
	}
	return stdout.String(), stderr.String(), code
}

// TestMakeDocGuardOutput checks the doc-guard recipe's output, error output,
// and exit code with a fake go: a success prints only the package result lines,
// writes nothing to standard error, and exits 0, and a failure prints the
// whole output and exits non-zero.
func TestMakeDocGuardOutput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		fail        bool
		wantNonZero bool
		wantOut     string
	}{
		{"pass", false, false, docGuardPassLine},
		{"fail", true, true, docGuardFailOutput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := newDocGuardStub(t)
			if tc.fail {
				s.set(t)
			}
			stdout, stderr, code := s.run(t)
			if (code != 0) != tc.wantNonZero {
				t.Errorf("make doc-guard exit code = %d, want non-zero = %t; output:\n%s", code, tc.wantNonZero, stdout)
			}
			if stdout != tc.wantOut {
				t.Errorf("make doc-guard output = %q, want %q", stdout, tc.wantOut)
			}
			if !tc.wantNonZero && stderr != "" {
				t.Errorf("make doc-guard wrote to standard error on success: %q", stderr)
			}
		})
	}
}

// coverageCompareGoEnv is the go environment the coverage-compare recipes
// must give go list and go build, so the user's go configuration cannot
// change the build and nothing is fetched.
var coverageCompareGoEnv = map[string]string{
	"GOTOOLCHAIN": "local",
	"GOENV":       "off",
	"GOFLAGS":     "",
	"GOPROXY":     "off",
	"GOWORK":      "off",
}

// The coverage-compare targets share one recipe, the coverage_compare define,
// and differ only in the word they pass to the tool. The recipe is checked
// through recipeTarget; the other target is checked for its word alone.
const (
	recipeTarget = "coverage-compare"
	recipeWord   = "go"
)

// recipeStub is a fake go for the coverage-compare recipes, first on make's
// PATH. Its shell scripts record into record, a directory outside make's
// TMPDIR, so the test can check that TMPDIR is left empty.
type recipeStub struct {
	bin    string // holds the fake go, first on PATH
	config string // the switches the fake go and the substitute tool read
	record string // what they record
	tmp    string // make's TMPDIR
}

// The switch files a test creates in recipeStub.config.
const (
	stubListFails  = "list-fails"  // go list -m exits 1
	stubBuildFails = "build-fails" // go build exits 1
	stubToolExit   = "tool-exit"   // the substitute tool's exit code
	stubToolWaits  = "tool-waits"  // the substitute tool waits for SIGTERM
)

// substituteFinalLine is what the substitute tool writes before it exits, in
// place of the real tool's final line.
const substituteFinalLine = "substitute tool final line"

// newRecipeStub writes the fake go and the substitute tool that its go build
// copies to the -o path. The scripts embed their directories in single
// quotes, so a directory holding one is refused.
func newRecipeStub(t *testing.T) recipeStub {
	t.Helper()
	s := recipeStub{bin: t.TempDir(), config: t.TempDir(), record: t.TempDir(), tmp: t.TempDir()}
	for _, dir := range []string{s.bin, s.config, s.record} {
		if strings.Contains(dir, "'") {
			t.Fatalf("temporary directory %q holds a single quote", dir)
		}
	}
	var goScript strings.Builder
	fmt.Fprintf(&goScript, "#!/bin/sh\nconfig='%s'\nrecord='%s'\n", s.config, s.record)
	goScript.WriteString("{\n\tprintf 'call\\n'\n\tfor arg in \"$@\"; do printf 'arg %s\\n' \"$arg\"; done\n")
	for _, name := range slices.Sorted(maps.Keys(coverageCompareGoEnv)) {
		fmt.Fprintf(&goScript, "\tif [ \"${%[1]s+set}\" = set ]; then printf 'env %[1]s=%%s\\n' \"$%[1]s\"; fi\n", name)
	}
	goScript.WriteString("} >> \"$record/go\"\n")
	goScript.WriteString(`case "$1" in
list)
	[ -e "$config/` + stubListFails + `" ] && exit 1
	echo example.com/stub
	exit 0 ;;
build)
	[ -e "$config/` + stubBuildFails + `" ] && exit 1
	out=
	while [ $# -gt 0 ]; do
		[ "$1" = -o ] && out=$2
		shift
	done
	cp "$config/tool" "$out" && chmod +x "$out"
	exit ;;
esac
exit 1
`)
	tool := fmt.Sprintf(`#!/bin/sh
config='%s'
record='%s'
for arg in "$@"; do printf 'arg %%s\n' "$arg"; done > "$record/tool"
if [ -e "$config/%s" ]; then
	trap 'echo term > "$record/tool-term"; sleep 0.3; echo %q; echo exited > "$record/tool-exited"; exit 3' TERM
	echo $$ > "$record/tool-ready"
	while :; do sleep 0.05; done
fi
echo %q
exit "$(cat "$config/%s" 2>/dev/null || echo 0)"
`, s.config, s.record, stubToolWaits, substituteFinalLine, substituteFinalLine, stubToolExit)
	writeStubFile(t, filepath.Join(s.bin, "go"), goScript.String(), 0o700)
	writeStubFile(t, filepath.Join(s.config, "tool"), tool, 0o700)
	return s
}

// writeStubFile writes one of the stub's files.
func writeStubFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	// The write holds syscall.ForkLock for reading, so no other test's fork can
	// copy the open file descriptor into a child process before the file is
	// closed; such a copy makes the later exec of the file fail with ETXTBSY on
	// Linux. os/exec holds the lock for writing while it forks.
	syscall.ForkLock.RLock()
	err := os.WriteFile(path, []byte(content), mode) //nolint:gosec // a stub file inside the test's temporary directory
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
}

// set creates the switch file name holding content.
func (s recipeStub) set(t *testing.T, name, content string) {
	t.Helper()
	writeStubFile(t, filepath.Join(s.config, name), content, 0o600)
}

// command is make with the given arguments in the repository root, with an
// environment of PATH (the fake go first), HOME, and TMPDIR only, plus extra.
func (s recipeStub) command(t *testing.T, extra []string, args ...string) *exec.Cmd {
	t.Helper()
	// Read the Makefile from this process before running make: a file the test
	// process opens is part of the test's cache key, so editing the Makefile
	// alone cannot leave a cached PASS behind.
	if _, err := os.ReadFile(filepath.Join(repositoryRoot, "Makefile")); err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	makePath, err := exec.LookPath("make")
	if err != nil {
		t.Fatalf("make is not on PATH: %v", err)
	}
	cmd := exec.Command(makePath, args...) //nolint:gosec // make from PATH with test-chosen arguments
	cmd.Dir = repositoryRoot
	cmd.Env = append([]string{
		"PATH=" + s.bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"TMPDIR=" + s.tmp,
	}, extra...)
	return cmd
}

// recipeRun is what one make run of a coverage-compare target left.
type recipeRun struct {
	code     int
	stdout   string
	stderr   string
	goCalls  []recipeGoCall
	toolArgs []string // nil when the substitute tool did not run
}

// String gives make's output for a failure message.
func (r recipeRun) String() string {
	return fmt.Sprintf("stdout %q, stderr %q", r.stdout, r.stderr)
}

// recipeGoCall is one call of the fake go: its arguments and the recorded
// variables that were set.
type recipeGoCall struct {
	args []string
	env  map[string]string
}

// run runs make with args and returns what it and the stubs left.
func (s recipeStub) run(t *testing.T, extra []string, args ...string) recipeRun {
	t.Helper()
	cmd := s.command(t, extra, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	run := recipeRun{stdout: stdout.String(), stderr: stderr.String()}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		run.code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("make %v: %v", args, err)
	}
	run.goCalls = s.goCalls(t)
	run.toolArgs = s.recordedArgs(t, "tool")
	return run
}

// goCalls reads the fake go's record.
func (s recipeStub) goCalls(t *testing.T) []recipeGoCall {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.record, "go")) //nolint:gosec // a path inside the test's temporary directory
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var calls []recipeGoCall
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSuffix(line, "\n")
		if line == "call" {
			calls = append(calls, recipeGoCall{env: map[string]string{}})
			continue
		}
		if len(calls) == 0 {
			t.Fatalf("fake go record starts with %q", line)
		}
		last := &calls[len(calls)-1]
		if arg, ok := strings.CutPrefix(line, "arg "); ok {
			last.args = append(last.args, arg)
		} else if entry, ok := strings.CutPrefix(line, "env "); ok {
			name, value, _ := strings.Cut(entry, "=")
			last.env[name] = value
		} else {
			t.Fatalf("unexpected fake go record line %q", line)
		}
	}
	return calls
}

// recordedArgs reads an argument record, nil when the file is missing.
func (s recipeStub) recordedArgs(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.record, name)) //nolint:gosec // a path inside the test's temporary directory
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	args := []string{}
	for line := range strings.Lines(string(data)) {
		arg, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "arg ")
		if !ok {
			t.Fatalf("unexpected argument record line %q", line)
		}
		args = append(args, arg)
	}
	return args
}

// checkTmpEmpty fails the test when make's TMPDIR holds anything: the
// recipe's temporary directory must be gone.
func (s recipeStub) checkTmpEmpty(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(s.tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("TMPDIR holds %d entries after make returned, want none (first %q)", len(entries), entries[0].Name())
	}
}

// finalLine is the last line of out.
func finalLine(out string) string {
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	return lines[len(lines)-1]
}

// TestCoverageCompareRecipes runs the coverage-compare recipe with a fake go
// first on PATH, whose go build writes a substitute tool. It checks HEAD's
// go.mod check, the go environment of go list and go build, that BASE
// reaches the tool as one argument only from make's command line and never
// as shell syntax, the build failure, the reading of the tool's exit codes,
// and that every ending leaves TMPDIR empty; and that ext-coverage-compare,
// which runs the same recipe, passes the tool the word ext.
func TestCoverageCompareRecipes(t *testing.T) {
	t.Parallel()
	for _, stop := range []struct {
		name    string
		prepare func(t *testing.T, s *recipeStub)
		final   string
		goCalls int // go list, then go build
	}{
		{"go_list_fails", func(t *testing.T, s *recipeStub) { s.set(t, stubListFails, "") }, "coverage-compare: STOP toolchain", 1},
		{"build_fails", func(t *testing.T, s *recipeStub) { s.set(t, stubBuildFails, "") }, "coverage-compare: STOP internal", 2},
	} {
		t.Run(stop.name, func(t *testing.T) {
			t.Parallel()
			s := newRecipeStub(t)
			stop.prepare(t, &s)
			run := s.run(t, nil, recipeTarget, "BASE=HEAD~1")
			if run.code == 0 || finalLine(run.stdout) != stop.final {
				t.Errorf("exit %d, %s; want a non-zero exit and the final line %q", run.code, run, stop.final)
			}
			if len(run.goCalls) != stop.goCalls || run.toolArgs != nil {
				t.Errorf("go ran %d times and the tool ran %t; want %d go calls and no tool", len(run.goCalls), run.toolArgs != nil, stop.goCalls)
			}
			// Only the build failure gets as far as creating the
			// temporary directory.
			if stop.goCalls == 2 {
				s.checkTmpEmpty(t)
			}
		})
	}
	t.Run("base_from_command_line", func(t *testing.T) {
		t.Parallel()
		s := newRecipeStub(t)
		marker := filepath.Join(s.record, "injected")
		base := `x" ; touch ` + marker + ` ; echo "` + "`touch " + marker + "`" + ` ' ; touch ` + marker + ` ; echo ' y`
		run := s.run(t, nil, recipeTarget, "BASE="+base)
		if run.code != 0 || finalLine(run.stdout) != substituteFinalLine {
			t.Errorf("exit %d, %s; want exit 0 and the tool's final line", run.code, run)
		}
		if want := []string{recipeWord, "--base", base}; !slices.Equal(run.toolArgs, want) {
			t.Errorf("tool arguments = %q, want %q", run.toolArgs, want)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Error("a command inside BASE ran")
		}
		if len(run.goCalls) != 2 || run.goCalls[0].args[0] != "list" || run.goCalls[1].args[0] != "build" {
			t.Fatalf("go calls = %+v, want go list then go build", run.goCalls)
		}
		for _, call := range run.goCalls {
			if !maps.Equal(call.env, coverageCompareGoEnv) {
				t.Errorf("go %s environment = %v, want %v", call.args[0], call.env, coverageCompareGoEnv)
			}
		}
		s.checkTmpEmpty(t)

		dry := s.command(t, nil, "-n", recipeTarget, "BASE="+base)
		output, err := dry.CombinedOutput()
		if err != nil {
			t.Fatalf("make -n: %v\n%s", err, output)
		}
		if strings.Contains(string(output), base) {
			t.Errorf("make -n output holds BASE as recipe text:\n%s", output)
		}
	})
	// Neither a BASE from the environment nor a command-line
	// COVERAGE_COMPARE_BASE without BASE reaches the tool.
	for _, other := range []struct {
		name string
		env  []string
		args []string
	}{
		{"base_from_environment_only", []string{"BASE=HEAD~1"}, nil},
		{"variable_on_command_line", nil, []string{"COVERAGE_COMPARE_BASE=HEAD~1"}},
	} {
		t.Run(other.name, func(t *testing.T) {
			t.Parallel()
			s := newRecipeStub(t)
			run := s.run(t, other.env, append([]string{recipeTarget}, other.args...)...)
			if want := []string{recipeWord, "--base", ""}; !slices.Equal(run.toolArgs, want) {
				t.Errorf("tool arguments = %q, want %q", run.toolArgs, want)
			}
			s.checkTmpEmpty(t)
		})
	}
	for _, exit := range []struct {
		code     string
		zero     bool
		internal bool
	}{{"0", true, false}, {"1", false, false}, {"3", false, false}, {"2", false, true}} {
		t.Run("tool_exits_"+exit.code, func(t *testing.T) {
			t.Parallel()
			s := newRecipeStub(t)
			s.set(t, stubToolExit, exit.code)
			run := s.run(t, nil, recipeTarget, "BASE=HEAD~1")
			if (run.code == 0) != exit.zero {
				t.Errorf("make exit %d, want zero %t (%s)", run.code, exit.zero, run)
			}
			want := substituteFinalLine
			if exit.internal {
				want = "coverage-compare: STOP internal"
			}
			if got := finalLine(run.stdout); got != want {
				t.Errorf("final line = %q, want %q (%s)", got, want, run)
			}
			s.checkTmpEmpty(t)
		})
	}
	t.Run("ext_target_word", func(t *testing.T) {
		t.Parallel()
		s := newRecipeStub(t)
		run := s.run(t, nil, "ext-coverage-compare", "BASE=HEAD~1")
		if want := []string{"ext", "--base", "HEAD~1"}; run.code != 0 || !slices.Equal(run.toolArgs, want) {
			t.Errorf("exit %d, tool arguments %q (%s); want exit 0 and %q", run.code, run.toolArgs, run, want)
		}
	})
}

// TestCoverageCompareRecipeForwardsSignal starts the recipe with a
// substitute tool that waits, and sends SIGTERM to the make process alone:
// the recipe's shell forwards it to the tool and waits until the tool, which
// takes a moment to exit, has written its final line and exited. So when
// make returns, the tool has exited, its final line is the last line, and the
// recipe's temporary directory is gone.
// Serial: it writes stub executables with newRecipeStub and has make start them at once.
func TestCoverageCompareRecipeForwardsSignal(t *testing.T) {
	requireSerial(t)
	s := newRecipeStub(t)
	s.set(t, stubToolWaits, "")
	cmd := s.command(t, nil, recipeTarget, "BASE=HEAD~1")
	// Files, not pipes: Wait would wait for a pipe to close, which the
	// tool holds open, so it would wait for the tool even when make
	// had returned before it.
	stdoutPath, stderrPath := filepath.Join(s.record, "make-stdout"), filepath.Join(s.record, "make-stderr")
	cmd.Stdout, cmd.Stderr = createFile(t, stdoutPath), createFile(t, stderrPath)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	ready := filepath.Join(s.record, "tool-ready")
	if !waitForPath(ready) {
		t.Fatal("the substitute tool did not start")
	}
	// A recipe that does not forward the signal leaves the waiting
	// tool running; stop it once the test is over.
	if data, err := os.ReadFile(ready); err == nil { //nolint:gosec // a path inside the test's temporary directory
		if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
		}
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var err error
	select {
	case err = <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("make did not exit after SIGTERM")
	}
	// Checked before reading anything else, so a tool still running
	// has no time to finish.
	_, exitedErr := os.Stat(filepath.Join(s.record, "tool-exited"))
	stdout, stderr := readFile(t, stdoutPath), readFile(t, stderrPath)
	if exitedErr != nil {
		t.Error("make returned before the substitute tool exited")
	}
	if _, ok := errors.AsType[*exec.ExitError](err); !ok {
		t.Errorf("make ended with %v, want a non-zero exit (stderr %q)", err, stderr)
	}
	if _, statErr := os.Stat(filepath.Join(s.record, "tool-term")); statErr != nil {
		t.Error("the substitute tool did not receive SIGTERM")
	}
	if got := finalLine(stdout); got != substituteFinalLine {
		t.Errorf("final line = %q, want %q (stdout %q, stderr %q)", got, substituteFinalLine, stdout, stderr)
	}
	s.checkTmpEmpty(t)
}

// createFile creates path for writing and closes it when the test ends.
func createFile(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Create(path) //nolint:gosec // a path inside the test's temporary directory
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// readFile returns path's content, failing the test when it cannot be read.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // a path inside the test's temporary directory
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// waitForPath reports whether path exists within 30 seconds, which covers
// make's start, go list, and the build on a loaded machine.
func waitForPath(path string) bool {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// TestCoverageCompareDocumented checks that CLAUDE.md lists each
// coverage-compare target in its own commands section, with the BASE
// argument. That the Makefile defines the targets is shown by
// TestCoverageCompareRecipes, which runs them, and by
// TestExtensionDocumentation for the ext- target; its claudeExtTargetRE reads
// the whole of CLAUDE.md, so only this test places the ext- target in
// "Extension Commands".
func TestCoverageCompareDocumented(t *testing.T) {
	t.Parallel()
	claude := doctestutil.ReadDoc(t, claudePath)
	for _, tc := range []struct {
		target  string
		heading string
	}{
		{"coverage-compare", "### Test Commands"},
		{"ext-coverage-compare", "### Extension Commands"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			section := doctestutil.SectionByHeading(claude, tc.heading)
			if section == "" {
				t.Fatalf("CLAUDE.md has no %q section", tc.heading)
			}
			bullet := "- `make " + tc.target + " BASE=<commit>`"
			if !slices.ContainsFunc(strings.Split(section, "\n"), func(line string) bool { return strings.HasPrefix(line, bullet) }) {
				t.Errorf("CLAUDE.md %q does not list %s", tc.heading, bullet)
			}
		})
	}
}
