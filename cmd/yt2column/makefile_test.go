//go:build test

package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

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
			output := doctestutil.MakeDryRun(t, repositoryRoot, target)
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
	output := doctestutil.MakeDryRun(t, repositoryRoot, "wasm-check")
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
