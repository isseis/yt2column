//go:build test

package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/isseis/yt2column/internal/config"
	"github.com/isseis/yt2column/internal/llm"
	"github.com/isseis/yt2column/internal/llm/claude"
	"github.com/isseis/yt2column/internal/llm/claudeparam"
	"github.com/isseis/yt2column/internal/llm/deepseek"
	"github.com/isseis/yt2column/internal/llm/llmhttp/llmhttptest"
	"github.com/isseis/yt2column/internal/llm/openai"
	llmtestutil "github.com/isseis/yt2column/internal/llm/testutil"
)

const (
	// testModel is the model name loaded from the test environment.
	testModel = "deepseek-flash"
	// testClaudeModel is the model name of a claude test environment.
	testClaudeModel = "claude-opus-5-5"
	// testClaudeReviewModel is a review model distinct from testClaudeModel.
	testClaudeReviewModel = "claude-sonnet-5-5"
	// testOpenAIModel is the model name of an openai test environment.
	testOpenAIModel = "gpt-6-astra"
	// testOpenAIReviewModel is a review model distinct from testOpenAIModel.
	testOpenAIReviewModel = "gpt-6.1-sol"
	// testAPIKey is a fixed, non-secret value. No test uses a real key.
	testAPIKey = "sk-test-key-0123456789"
	// testClaudeWorkspaceID is a fixed, non-secret workspace id.
	testClaudeWorkspaceID = "wrkspc_provider_test"
	// stopFixture is the committed DeepSeek stop-response fixture, relative to
	// this package directory.
	stopFixture = "../../../testdata/deepseek_chat_completion_stop.json"
	// claudeEndTurnFixture is the committed Claude end-turn fixture, relative
	// to this package directory.
	claudeEndTurnFixture = "../../../testdata/claude_messages_end_turn.json"
	// openAICompletedBody is the smallest Responses API response the OpenAI
	// adapter accepts: one completed message whose output text is non-empty.
	// It reports no usage, which the adapter records as unknown without
	// rejecting the body.
	openAICompletedBody = `{"model":"` + testOpenAIModel + `","status":"completed","output":[{"type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"the article"}]}]}`
)

// testProxy is the proxy TestMain installed. Tests read it to confirm that the
// production endpoints are routed to the blackhole listener.
var testProxy *llmhttptest.BlackholeProxy

// TestMain routes every non-loopback request through a blackhole listener via
// the proxy environment variables, so a unit test that accidentally targets a
// production endpoint fails without reaching the network.
func TestMain(m *testing.M) {
	proxy, err := llmhttptest.InstallBlackholeProxy()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testProxy = proxy
	code := m.Run()
	proxy.Stop()
	os.Exit(code)
}

// lookupFrom returns a config.LookupFunc over env. A key absent from env
// reports unset, so the test controls the environment without touching the
// process environment.
func lookupFrom(env map[string]string) config.LookupFunc {
	return func(name string) (string, bool) {
		value, ok := env[name]
		return value, ok
	}
}

// validEnv is an environment config.Load accepts with the deepseek provider.
func validEnv() map[string]string {
	return map[string]string{
		"YT2COLUMN_LLM":       "deepseek/" + testModel,
		"DEEPSEEK_API_KEY":    testAPIKey,
		"YT2COLUMN_CACHE_DIR": "/tmp/yt2column-provider-test",
	}
}

// claudeValidEnv is an environment config.Load accepts with the claude
// provider.
func claudeValidEnv() map[string]string {
	return map[string]string{
		"YT2COLUMN_LLM":       "claude/" + testClaudeModel,
		"ANTHROPIC_API_KEY":   testAPIKey,
		"YT2COLUMN_CACHE_DIR": "/tmp/yt2column-provider-test",
	}
}

// openAIValidEnv is an environment config.Load accepts with the openai
// provider.
func openAIValidEnv() map[string]string {
	return map[string]string{
		"YT2COLUMN_LLM":       "openai/" + testOpenAIModel,
		"OPENAI_API_KEY":      testAPIKey,
		"YT2COLUMN_CACHE_DIR": "/tmp/yt2column-provider-test",
	}
}

// loadConfig loads env into a Config or fails the test.
func loadConfig(t *testing.T, env map[string]string) config.Config {
	t.Helper()
	cfg, err := config.Load(lookupFrom(env))
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	return cfg
}

// recordedRequest is one request the recording server received.
type recordedRequest struct {
	model  string
	header http.Header
}

// requestLog collects the requests a recording server received.
type requestLog struct {
	mu       sync.Mutex
	requests []recordedRequest
}

// add appends one recorded request.
func (l *requestLog) add(r recordedRequest) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.requests = append(l.requests, r)
}

// only returns the single recorded request or fails the test.
func (l *requestLog) only(t *testing.T) recordedRequest {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.requests) != 1 {
		t.Fatalf("server received %d requests, want exactly 1", len(l.requests))
	}
	return l.requests[0]
}

// newRecordingServer starts a loopback server that records each request and
// answers it with the committed stop-response fixture.
func newRecordingServer(t *testing.T) (*httptest.Server, *requestLog) {
	t.Helper()
	body, err := os.ReadFile(stopFixture) //nolint:gosec // the path names a committed testdata fixture
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	log := &requestLog{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var decoded struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(req.Body).Decode(&decoded); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		log.add(recordedRequest{model: decoded.Model, header: req.Header.Clone()})
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(body); err != nil {
			t.Errorf("write response body: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server, log
}

// TestNewDeepSeekSendsConfiguredRequest verifies that newGeneration builds the
// DeepSeek adapter with the configured API key, model, and LLMTimeout, and
// that the built client sends those values to the loopback destination.
func TestNewDeepSeekSendsConfiguredRequest(t *testing.T) {
	cfg := loadConfig(t, validEnv())
	server, log := newRecordingServer(t)

	var receivedTimeout time.Duration
	build := func(opts deepseek.Options) (llm.LLMClient, error) {
		receivedTimeout = opts.Timeout
		return deepseek.NewForLoopbackTest(t, opts, server.URL), nil
	}

	client, err := newGeneration(cfg.LLM(), builders{deepseek: build})
	if err != nil {
		t.Fatalf("newGeneration() error = %v", err)
	}
	if receivedTimeout != 15*time.Minute {
		t.Errorf("build received Timeout = %v, want 15m", receivedTimeout)
	}
	if _, err := client.Generate(context.Background(), llm.GenerateRequest{SystemPrompt: "system", UserPrompt: "user"}); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	recorded := log.only(t)
	if recorded.model != testModel {
		t.Errorf("request model = %q, want %q", recorded.model, testModel)
	}
	if got := recorded.header.Get("Authorization"); got != "Bearer "+testAPIKey {
		t.Errorf("Authorization = %q, want the Bearer test key", got)
	}
}

// TestNewUsesDeepSeekAdapter verifies that New passes the production DeepSeek
// constructor to newClient by checking the dynamic type of the built client.
func TestNewUsesDeepSeekAdapter(t *testing.T) {
	cfg := loadConfig(t, validEnv())
	client, err := New(cfg.LLM())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	typ := reflect.TypeOf(client)
	if typ == nil || typ.Kind() != reflect.Pointer {
		t.Fatalf("New() returned %v, want a pointer", typ)
	}
	const wantPkg = "github.com/isseis/yt2column/internal/llm/deepseek"
	if got := typ.Elem().PkgPath(); got != wantPkg {
		t.Errorf("New() returned a client from %q, want %q", got, wantPkg)
	}
}

// TestNewUnknownProvider verifies that a selection with no enumerated provider
// (the zero LLMSelection, the only one outside config that can be made) fails
// with errUnknownProvider and never calls any adapter constructor.
func TestNewUnknownProvider(t *testing.T) {
	deepseekCalled, claudeCalled, openAICalled := false, false, false
	build := builders{
		deepseek: func(deepseek.Options) (llm.LLMClient, error) {
			deepseekCalled = true
			return nil, errors.New("the deepseek constructor must not be called")
		},
		claude: func(claude.Options) (llm.LLMClient, error) {
			claudeCalled = true
			return nil, errors.New("the claude constructor must not be called")
		},
		openai: func(openai.Options) (llm.LLMClient, error) {
			openAICalled = true
			return nil, errors.New("the openai constructor must not be called")
		},
	}
	cfg := loadConfig(t, validEnv())
	client, err := newClient(config.LLMSelection{}, cfg.LLM(), build)
	if !errors.Is(err, errUnknownProvider) {
		t.Errorf("newClient() error = %v, want errUnknownProvider", err)
	}
	if client != nil {
		t.Errorf("newClient() = %v, want nil", client)
	}
	if deepseekCalled || claudeCalled || openAICalled {
		t.Error("newClient called an adapter constructor for an unknown provider")
	}
}

// TestNewClaudeSendsConfiguredRequest verifies that newGeneration builds the
// Claude adapter with the configured API key, model, effort (the effort part
// of YT2COLUMN_LLM), and workspace ID, and that the built client sends those
// values to the loopback destination.
func TestNewClaudeSendsConfiguredRequest(t *testing.T) {
	body, err := os.ReadFile(claudeEndTurnFixture) //nolint:gosec // the path names a committed testdata fixture
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	efforts := []string{"low", "medium", "high", "xhigh", "max"}
	for _, effort := range efforts {
		t.Run(effort, func(t *testing.T) {
			env := claudeValidEnv()
			env["YT2COLUMN_LLM"] = "claude/" + testClaudeModel + "+" + effort
			recorded := claudeRequestFor(t, env, body, newGeneration)
			if got := recorded.Header.Get("x-api-key"); got != testAPIKey {
				t.Errorf("x-api-key = %q, want the test key", got)
			}
			var decoded struct {
				Model        string `json:"model"`
				OutputConfig struct {
					Effort string `json:"effort"`
				} `json:"output_config"`
			}
			if err := json.Unmarshal(recorded.Body, &decoded); err != nil {
				t.Fatalf("decode request body: %v", err)
			}
			if decoded.Model != testClaudeModel {
				t.Errorf("request model = %q, want %q", decoded.Model, testClaudeModel)
			}
			if decoded.OutputConfig.Effort != effort {
				t.Errorf("output_config.effort = %q, want %q", decoded.OutputConfig.Effort, effort)
			}
		})
	}

	workspaces := []struct {
		name  string
		value string
	}{
		{"with workspace", testClaudeWorkspaceID},
		{"without workspace", ""},
	}
	for _, workspace := range workspaces {
		t.Run(workspace.name, func(t *testing.T) {
			env := claudeValidEnv()
			if workspace.value != "" {
				env["ANTHROPIC_WORKSPACE_ID"] = workspace.value
			}
			recorded := claudeRequestFor(t, env, body, newGeneration)
			if got := recorded.Header.Get("anthropic-workspace-id"); got != workspace.value {
				t.Errorf("anthropic-workspace-id = %q, want %q", got, workspace.value)
			}
		})
	}
}

// stageBuilder is newGeneration or newReview: it builds one stage's client
// from the stage selection, as New and NewReview do.
type stageBuilder func(config.LLMConfig, builders) (llm.LLMClient, error)

// claudeRequestFor builds the Claude adapter of the stage that stage builds
// for env against a recording loopback server that answers
// with body, sends one Generate with MaxOutputTokens 0 (so the adapter sends
// its default max_tokens), and returns the recorded request. It checks the
// LLMTimeout the constructor received, which no request field exposes.
func claudeRequestFor(t *testing.T, env map[string]string, body []byte, stage stageBuilder) llmhttptest.Recorded {
	t.Helper()
	cfg := loadConfig(t, env)
	server, recorder := llmhttptest.NewRecordingServer(t, body)
	build := func(opts claude.Options) (llm.LLMClient, error) {
		if opts.Timeout != 15*time.Minute {
			t.Errorf("build received Timeout = %v, want 15m", opts.Timeout)
		}
		return claude.NewForLoopbackTest(t, opts, server.URL), nil
	}
	client, err := stage(cfg.LLM(), builders{claude: build})
	if err != nil {
		t.Fatalf("building the stage client: %v", err)
	}
	if _, err := client.Generate(context.Background(), llm.GenerateRequest{SystemPrompt: "system", UserPrompt: "user"}); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	return recorder.Only(t)
}

// TestNewClaudeDefaultEffort verifies end to end that, with no effort part in
// the LLM variables, every claude stage's adapter sends the high effort on the
// wire. The per-environment default itself is covered by
// config's TestLoadClaudeEffortDefault; these rows check what the built
// adapters send, and the request model shows which stage's adapter was built.
func TestNewClaudeDefaultEffort(t *testing.T) {
	body, err := os.ReadFile(claudeEndTurnFixture) //nolint:gosec // the path names a committed testdata fixture
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	claudeBoth := claudeValidEnv()
	// A review model of its own shows that the review row built the review
	// stage's adapter, not a second generation adapter.
	claudeBoth["YT2COLUMN_REVIEW_LLM"] = "claude/" + testClaudeReviewModel
	reviewClaude := validEnv()
	reviewClaude["YT2COLUMN_REVIEW_LLM"] = "claude/" + testClaudeModel
	reviewClaude["ANTHROPIC_API_KEY"] = testAPIKey
	generationClaude := maps.Clone(claudeBoth)
	generationClaude["YT2COLUMN_REVIEW_LLM"] = "deepseek/" + testModel
	generationClaude["DEEPSEEK_API_KEY"] = testAPIKey
	cases := []struct {
		name  string
		env   map[string]string
		stage string
		build stageBuilder
		model string
	}{
		{"both stages claude", claudeBoth, "generation", newGeneration, testClaudeModel},
		{"both stages claude", claudeBoth, "review", newReview, testClaudeReviewModel},
		{"review claude only", reviewClaude, "review", newReview, testClaudeModel},
		{"generation claude only", generationClaude, "generation", newGeneration, testClaudeModel},
	}
	for _, tc := range cases {
		t.Run(tc.name+" "+tc.stage, func(t *testing.T) {
			recorded := claudeRequestFor(t, tc.env, body, tc.build)
			var decoded struct {
				Model        string `json:"model"`
				OutputConfig struct {
					Effort string `json:"effort"`
				} `json:"output_config"`
			}
			if err := json.Unmarshal(recorded.Body, &decoded); err != nil {
				t.Fatalf("decode request body: %v", err)
			}
			if decoded.Model != tc.model {
				t.Errorf("request model = %q, want %q", decoded.Model, tc.model)
			}
			if decoded.OutputConfig.Effort != "high" {
				t.Errorf("output_config.effort = %q, want %q", decoded.OutputConfig.Effort, "high")
			}
		})
	}
}

// Measurements the Claude adapter's default output limit is sized against:
// the largest output is in
// docs/tasks/0170_variable_body_limit/04_evaluation.md section 8, and the
// slowest rate is in
// docs/tasks/0041_claude_effort_max_tokens/02_architecture.md section 1.4.
// docs/dev/guides/claude_output_limit.md says when and how to re-measure them.
const (
	// largestObservedOutputTokens is the largest output of a successful
	// claude-opus-5-5 run at effort high.
	largestObservedOutputTokens = 23590
	// slowestRateTokens over slowestRateDuration is the slowest observed output
	// rate of a run that called the LLM once.
	slowestRateTokens   = 1364
	slowestRateDuration = 14374 * time.Millisecond
)

// TestClaudeDefaultMaxTokensFitsBudget verifies that the max_tokens the Claude
// adapter sends for MaxOutputTokens 0 is at least 1.5 times the largest observed
// output, and that producing it at the slowest observed rate takes at most half
// of LLMTimeout. The guide asks for twice the largest output, but no value
// meets both conditions any more; issue #1478 revisits the way the API is
// called.
func TestClaudeDefaultMaxTokensFitsBudget(t *testing.T) {
	body, err := os.ReadFile(claudeEndTurnFixture) //nolint:gosec // the path names a committed testdata fixture
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	recorded := claudeRequestFor(t, claudeValidEnv(), body, newGeneration)
	var decoded struct {
		MaxTokens int `json:"max_tokens"`
	}
	if err := json.Unmarshal(recorded.Body, &decoded); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	if want := largestObservedOutputTokens * 3 / 2; decoded.MaxTokens < want {
		t.Errorf("max_tokens = %d, want at least %d (1.5 times the largest observed output)", decoded.MaxTokens, want)
	}
	// Compare max_tokens * duration/tokens with LLMTimeout/2 by multiplying
	// both sides by tokens, so no division rounds the boundary.
	produce := time.Duration(decoded.MaxTokens) * slowestRateDuration
	budget := time.Duration(slowestRateTokens) * (LLMTimeout / 2)
	if produce > budget {
		t.Errorf("max_tokens = %d takes %v at the slowest observed rate, want at most half of LLMTimeout (%v)",
			decoded.MaxTokens, produce/time.Duration(slowestRateTokens), LLMTimeout/2)
	}
}

// TestNewUsesClaudeAdapter verifies that New passes the production Claude
// constructor to newClient by checking the dynamic type of the built client.
func TestNewUsesClaudeAdapter(t *testing.T) {
	cfg := loadConfig(t, claudeValidEnv())
	client, err := New(cfg.LLM())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	typ := reflect.TypeOf(client)
	if typ == nil || typ.Kind() != reflect.Pointer {
		t.Fatalf("New() returned %v, want a pointer", typ)
	}
	const wantPkg = "github.com/isseis/yt2column/internal/llm/claude"
	if got := typ.Elem().PkgPath(); got != wantPkg {
		t.Errorf("New() returned a client from %q, want %q", got, wantPkg)
	}
}

// TestNewUsesOpenAIAdapter verifies that New passes the production OpenAI
// constructor to newClient by checking the dynamic type of the built client.
func TestNewUsesOpenAIAdapter(t *testing.T) {
	cfg := loadConfig(t, openAIValidEnv())
	client, err := New(cfg.LLM())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	typ := reflect.TypeOf(client)
	if typ == nil || typ.Kind() != reflect.Pointer {
		t.Fatalf("New() returned %v, want a pointer", typ)
	}
	const wantPkg = "github.com/isseis/yt2column/internal/llm/openai"
	if got := typ.Elem().PkgPath(); got != wantPkg {
		t.Errorf("New() returned a client from %q, want %q", got, wantPkg)
	}
}

// TestNewOpenAISendsConfiguredRequest verifies that newGeneration builds the
// OpenAI adapter with the configured API key, model, effort, and LLMTimeout,
// and that the built client sends those values to the loopback destination.
// The key is a value of its own, so passing another provider's key would not
// satisfy the header check.
func TestNewOpenAISendsConfiguredRequest(t *testing.T) {
	const configuredKey = "sk-openai-configured-key-0123456789"
	env := openAIValidEnv()
	env["YT2COLUMN_LLM"] = "openai/" + testOpenAIModel + "+high"
	env["OPENAI_API_KEY"] = configuredKey
	cfg := loadConfig(t, env)
	server, recorder := llmhttptest.NewRecordingServer(t, []byte(openAICompletedBody))

	var received openai.Options
	build := func(opts openai.Options) (llm.LLMClient, error) {
		received = opts
		return openai.NewForLoopbackTest(t, opts, server.URL), nil
	}
	client, err := newGeneration(cfg.LLM(), builders{openai: build})
	if err != nil {
		t.Fatalf("newGeneration() error = %v", err)
	}
	if received.Timeout != 15*time.Minute {
		t.Errorf("build received Timeout = %v, want 15m", received.Timeout)
	}
	if got, err := received.APIKey.Reveal(); err != nil || got != configuredKey {
		t.Errorf("build received APIKey = (%q, %v), want the configured key", got, err)
	}
	if _, err := client.Generate(context.Background(), llm.GenerateRequest{SystemPrompt: "system", UserPrompt: "user"}); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	recorded := recorder.Only(t)
	if got := recorded.Header.Get("Authorization"); got != "Bearer "+configuredKey {
		t.Errorf("Authorization = %q, want the configured Bearer key", got)
	}
	var decoded struct {
		Model     string `json:"model"`
		Reasoning struct {
			Effort string `json:"effort"`
		} `json:"reasoning"`
	}
	if err := json.Unmarshal(recorded.Body, &decoded); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	if decoded.Model != testOpenAIModel {
		t.Errorf("request model = %q, want %q", decoded.Model, testOpenAIModel)
	}
	if decoded.Reasoning.Effort != "high" {
		t.Errorf("reasoning.effort = %q, want %q", decoded.Reasoning.Effort, "high")
	}
}

// TestNewOpenAIRejectsConstructionError verifies that newClient returns the
// OpenAI constructor's error and no client, so a rejected key, model, effort,
// or timeout stops the build instead of yielding a usable client.
func TestNewOpenAIRejectsConstructionError(t *testing.T) {
	cfg := loadConfig(t, openAIValidEnv())
	sentinel := errors.New("refused by the test")
	called := false
	build := builders{openai: func(openai.Options) (llm.LLMClient, error) {
		called = true
		return nil, sentinel
	}}
	client, err := newClient(cfg.LLM().Generation(), cfg.LLM(), build)
	if !called {
		t.Fatal("newClient did not call the openai constructor")
	}
	if !errors.Is(err, sentinel) {
		t.Errorf("newClient() error = %v, want it to wrap the constructor's error", err)
	}
	if client != nil {
		t.Errorf("newClient() = %v, want nil", client)
	}
}

// openAIRequestFor builds the OpenAI adapter of the stage that stage builds
// for env against a recording loopback server that answers with the minimal
// completed response, sends one Generate with req, and returns the recorded
// request. It checks the LLMTimeout the constructor received, which no request
// field exposes.
func openAIRequestFor(t *testing.T, env map[string]string, req llm.GenerateRequest, stage stageBuilder) llmhttptest.Recorded {
	t.Helper()
	cfg := loadConfig(t, env)
	server, recorder := llmhttptest.NewRecordingServer(t, []byte(openAICompletedBody))
	build := func(opts openai.Options) (llm.LLMClient, error) {
		if opts.Timeout != 15*time.Minute {
			t.Errorf("build received Timeout = %v, want 15m", opts.Timeout)
		}
		return openai.NewForLoopbackTest(t, opts, server.URL), nil
	}
	client, err := stage(cfg.LLM(), builders{openai: build})
	if err != nil {
		t.Fatalf("building the stage client: %v", err)
	}
	if _, err := client.Generate(context.Background(), req); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	return recorder.Only(t)
}

// openAIMaxOutputTokens returns the max_output_tokens one OpenAI request sent.
func openAIMaxOutputTokens(t *testing.T, recorded llmhttptest.Recorded) int {
	t.Helper()
	var decoded struct {
		MaxOutputTokens int `json:"max_output_tokens"`
	}
	if err := json.Unmarshal(recorded.Body, &decoded); err != nil {
		t.Fatalf("decode request body: %v", err)
	}
	return decoded.MaxOutputTokens
}

// Measurements the OpenAI adapter's default output limit is sized against
// (docs/tasks/0077_openai_llm_client/02_architecture.md section 1.4): the
// largest output of a successful measured run, the slowest observed output
// rate (gpt-6-astra, review of the 39-minute video), and the largest output
// both candidate models accept. docs/dev/guides/openai_output_limit.md says
// when and how to re-measure them.
const (
	// openAILargestObservedOutputTokens is the largest output of a successful
	// measured run.
	openAILargestObservedOutputTokens = 3020
	// openAISlowestRateTokens over openAISlowestRateDuration is the slowest
	// observed output rate.
	openAISlowestRateTokens   = 90
	openAISlowestRateDuration = 6642151 * time.Microsecond
	// openAIModelMaxOutputTokens is the largest output both gpt-6-astra and
	// gpt-6.1-sol accept.
	openAIModelMaxOutputTokens = 128000
)

// TestOpenAIDefaultMaxTokensFitsBudget verifies that the max_output_tokens the
// OpenAI adapter sends for MaxOutputTokens 0 is at least twice the largest
// observed output, is within both candidate models' maximum, and that
// producing it at the slowest observed rate takes at most half of LLMTimeout.
// It also checks that a positive MaxOutputTokens is sent unchanged and that the
// generation and review stages share the default.
func TestOpenAIDefaultMaxTokensFitsBudget(t *testing.T) {
	env := openAIValidEnv()
	generation := openAIMaxOutputTokens(t, openAIRequestFor(t, env,
		llm.GenerateRequest{SystemPrompt: "system", UserPrompt: "user"}, newGeneration))
	if want := 2 * openAILargestObservedOutputTokens; generation < want {
		t.Errorf("max_output_tokens = %d, want at least %d (twice the largest observed output)", generation, want)
	}
	if generation > openAIModelMaxOutputTokens {
		t.Errorf("max_output_tokens = %d, want at most %d (both models' maximum)", generation, openAIModelMaxOutputTokens)
	}
	// Compare max_output_tokens * duration/tokens with LLMTimeout/2 by
	// multiplying both sides by tokens, so no division rounds the boundary.
	produce := time.Duration(generation) * openAISlowestRateDuration
	budget := time.Duration(openAISlowestRateTokens) * (LLMTimeout / 2)
	if produce > budget {
		t.Errorf("max_output_tokens = %d takes %v at the slowest observed rate, want at most half of LLMTimeout (%v)",
			generation, produce/time.Duration(openAISlowestRateTokens), LLMTimeout/2)
	}

	t.Run("a positive limit is sent unchanged", func(t *testing.T) {
		const positive = 1234
		got := openAIMaxOutputTokens(t, openAIRequestFor(t, env,
			llm.GenerateRequest{SystemPrompt: "system", UserPrompt: "user", MaxOutputTokens: positive}, newGeneration))
		if got != positive {
			t.Errorf("max_output_tokens = %d, want the requested %d", got, positive)
		}
	})

	t.Run("the review stage shares the default", func(t *testing.T) {
		reviewEnv := maps.Clone(env)
		reviewEnv["YT2COLUMN_REVIEW_LLM"] = "openai/" + testOpenAIReviewModel
		review := openAIMaxOutputTokens(t, openAIRequestFor(t, reviewEnv,
			llm.GenerateRequest{SystemPrompt: "system", UserPrompt: "user"}, newReview))
		// The shorten step calls the generation client, so only generation and
		// review build an adapter; both apply the same default.
		if review != generation {
			t.Errorf("review max_output_tokens = %d, want the generation default %d", review, generation)
		}
	})
}

// TestNewDeepSeekIgnoresClaudeVars verifies that the claude provider variables
// do not change the deepseek.Options newGeneration builds for the deepseek
// provider.
func TestNewDeepSeekIgnoresClaudeVars(t *testing.T) {
	modified := maps.Clone(validEnv())
	modified["ANTHROPIC_API_KEY"] = "sk-ant-key"
	modified["ANTHROPIC_WORKSPACE_ID"] = "wrkspc_x"

	baseline := deepseekOptionsFor(t, validEnv())
	got := deepseekOptionsFor(t, modified)
	if got.Model != baseline.Model {
		t.Errorf("Model = %q, want %q", got.Model, baseline.Model)
	}
	if got.Timeout != baseline.Timeout {
		t.Errorf("Timeout = %v, want %v", got.Timeout, baseline.Timeout)
	}
	gotKey, err := got.APIKey.Reveal()
	if err != nil {
		t.Fatalf("APIKey.Reveal() error = %v", err)
	}
	wantKey, err := baseline.APIKey.Reveal()
	if err != nil {
		t.Fatalf("APIKey.Reveal() error = %v", err)
	}
	if gotKey != wantKey {
		t.Errorf("APIKey = %q, want %q", gotKey, wantKey)
	}
}

// deepseekOptionsFor builds the deepseek generation adapter for env through
// newGeneration and returns the Options the constructor received.
func deepseekOptionsFor(t *testing.T, env map[string]string) deepseek.Options {
	t.Helper()
	cfg := loadConfig(t, env)
	var received deepseek.Options
	build := func(opts deepseek.Options) (llm.LLMClient, error) {
		received = opts
		return &llmtestutil.FakeLLMClient{}, nil
	}
	if _, err := newGeneration(cfg.LLM(), builders{deepseek: build}); err != nil {
		t.Fatalf("newGeneration() error = %v", err)
	}
	return received
}

// TestUnitTestsCannotReachProductionEndpoint verifies that a client New builds
// with the production Claude endpoint cannot reach it: the proxy environment
// routes the request to the blackhole listener.
func TestUnitTestsCannotReachProductionEndpoint(t *testing.T) {
	productionURL := &url.URL{Scheme: "https", Host: "api.anthropic.com", Path: "/v1/messages"}
	proxyURL, err := http.ProxyFromEnvironment(&http.Request{URL: productionURL})
	if err != nil {
		t.Fatalf("ProxyFromEnvironment error = %v", err)
	}
	if proxyURL == nil || proxyURL.String() != testProxy.URL() {
		t.Fatalf("proxy for %s = %v, want %s", productionURL, proxyURL, testProxy.URL())
	}

	client, err := New(loadConfig(t, claudeValidEnv()).LLM())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	before := testProxy.Accepted()
	if _, err := client.Generate(context.Background(), llm.GenerateRequest{SystemPrompt: "system", UserPrompt: "user"}); err == nil {
		t.Error("Generate() error = nil, want a failure")
	}
	if testProxy.Accepted() <= before {
		t.Error("the blackhole listener accepted no connection; the request did not use the test proxy")
	}
}

// TestNewPaddedModel verifies that New reports the adapter's padded-model
// rejection so a caller can tell it apart with errors.Is, also when the white
// space sits before the "+" of an effort part, which keeps it in the model ID.
func TestNewPaddedModel(t *testing.T) {
	for _, value := range []string{"deepseek/ deepseek-flash", "deepseek/deepseek-flash +high"} {
		t.Run(value, func(t *testing.T) {
			env := validEnv()
			env["YT2COLUMN_LLM"] = value
			cfg := loadConfig(t, env)
			client, err := New(cfg.LLM())
			if !errors.Is(err, deepseek.ErrPaddedModel) {
				t.Errorf("New() error = %v, want it to wrap deepseek.ErrPaddedModel", err)
			}
			if client != nil {
				t.Errorf("New() = %v, want nil", client)
			}
		})
	}
}

// TestNewClaudePaddedModelSendsNothing verifies that a claude value whose
// model ID ends in white space before the "+" reaches the real claude.New with
// that model ID and the effort part, and that the build fails before anything
// is sent. The claude rejection's sentinel is unexported, so the constructor's
// input and the empty loopback server show where the run stopped, and a
// control row without the space shows that the same environment and
// constructor build a client, so the space alone is what is rejected.
func TestNewClaudePaddedModelSendsNothing(t *testing.T) {
	body, err := os.ReadFile(claudeEndTurnFixture) //nolint:gosec // the path names a committed testdata fixture
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	control := claudeValidEnv()
	control["YT2COLUMN_LLM"] = "claude/" + testClaudeModel + "+high"
	if _, err := newGeneration(loadConfig(t, control).LLM(), builders{claude: claude.New}); err != nil {
		t.Fatalf("control: newGeneration() without the space error = %v, want nil", err)
	}

	env := claudeValidEnv()
	env["YT2COLUMN_LLM"] = "claude/" + testClaudeModel + " +high"
	cfg := loadConfig(t, env)
	server, recorder := llmhttptest.NewRecordingServer(t, body)
	var received claude.Options
	build := func(opts claude.Options) (llm.LLMClient, error) {
		received = opts
		if _, err := claude.New(opts); err != nil {
			return nil, err
		}
		// Reached only if claude.New accepted the model: the client then
		// sends to the loopback server, which the check below would see.
		return claude.NewForLoopbackTest(t, opts, server.URL), nil
	}
	client, err := newGeneration(cfg.LLM(), builders{claude: build})
	if err == nil {
		t.Error("newGeneration() error = nil, want the padded model rejected")
	}
	if client != nil {
		if _, genErr := client.Generate(context.Background(), llm.GenerateRequest{SystemPrompt: "system", UserPrompt: "user"}); genErr != nil {
			t.Logf("Generate() error = %v", genErr)
		}
		t.Errorf("newGeneration() = %v, want nil", client)
	}
	if received.Model != testClaudeModel+" " || received.Effort != claudeparam.EffortHigh {
		t.Errorf("claude.New received model %q effort %v, want %q and %v",
			received.Model, received.Effort, testClaudeModel+" ", claudeparam.EffortHigh)
	}
	if got := recorder.Count(); got != 0 {
		t.Errorf("the loopback server received %d requests, want none", got)
	}
}

// TestNewReviewUsesReviewModel verifies that NewReview builds the review client
// from the review provider and model, while New keeps using the generation
// provider and model.
func TestNewReviewUsesReviewModel(t *testing.T) {
	t.Run("review model of its own", func(t *testing.T) {
		env := validEnv()
		env["YT2COLUMN_REVIEW_LLM"] = "deepseek/ " + testModel
		cfg := loadConfig(t, env)
		client, err := NewReview(cfg.LLM())
		if !errors.Is(err, deepseek.ErrPaddedModel) {
			t.Errorf("NewReview() error = %v, want it to wrap deepseek.ErrPaddedModel", err)
		}
		if client != nil {
			t.Errorf("NewReview() = %v, want nil", client)
		}
		if _, err := New(cfg.LLM()); err != nil {
			t.Errorf("New() error = %v, want nil", err)
		}
	})

	t.Run("generation model inherited", func(t *testing.T) {
		env := validEnv()
		env["YT2COLUMN_LLM"] = "deepseek/ " + testModel
		cfg := loadConfig(t, env)
		client, err := NewReview(cfg.LLM())
		if !errors.Is(err, deepseek.ErrPaddedModel) {
			t.Errorf("NewReview() error = %v, want it to wrap deepseek.ErrPaddedModel", err)
		}
		if client != nil {
			t.Errorf("NewReview() = %v, want nil", client)
		}
	})

	t.Run("review provider selects the adapter", func(t *testing.T) {
		env := validEnv()
		env["YT2COLUMN_REVIEW_LLM"] = "claude/" + testClaudeModel
		env["ANTHROPIC_API_KEY"] = testAPIKey
		cfg := loadConfig(t, env)

		reviewClient, err := NewReview(cfg.LLM())
		if err != nil {
			t.Fatalf("NewReview() error = %v", err)
		}
		reviewType := reflect.TypeOf(reviewClient)
		const wantReviewPkg = "github.com/isseis/yt2column/internal/llm/claude"
		if reviewType == nil || reviewType.Kind() != reflect.Pointer || reviewType.Elem().PkgPath() != wantReviewPkg {
			t.Errorf("NewReview() returned %v, want a client from %q", reviewType, wantReviewPkg)
		}

		genClient, err := New(cfg.LLM())
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		genType := reflect.TypeOf(genClient)
		const wantGenPkg = "github.com/isseis/yt2column/internal/llm/deepseek"
		if genType == nil || genType.Kind() != reflect.Pointer || genType.Elem().PkgPath() != wantGenPkg {
			t.Errorf("New() returned %v, want a client from %q", genType, wantGenPkg)
		}
	})
}

// sentEffort is what one stage's client sent: the provider whose loopback
// server received the request, the request's model, and its effort member
// (output_config.effort for claude, reasoning_effort for deepseek,
// reasoning.effort for openai), which may be absent.
type sentEffort struct {
	provider config.Provider
	model    string
	effort   string
	present  bool
}

// sentByStage builds one stage's client from cfg with stage, against a
// loopback server per provider, sends one Generate, and returns what the one
// server that received a request saw.
func sentByStage(t *testing.T, cfg config.LLMConfig, stage stageBuilder) sentEffort {
	t.Helper()
	deepseekBody, err := os.ReadFile(stopFixture) //nolint:gosec // the path names a committed testdata fixture
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	claudeBody, err := os.ReadFile(claudeEndTurnFixture) //nolint:gosec // the path names a committed testdata fixture
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	deepseekServer, deepseekRecorder := llmhttptest.NewRecordingServer(t, deepseekBody)
	claudeServer, claudeRecorder := llmhttptest.NewRecordingServer(t, claudeBody)
	openAIServer, openAIRecorder := llmhttptest.NewRecordingServer(t, []byte(openAICompletedBody))
	client, err := stage(cfg, builders{
		deepseek: func(opts deepseek.Options) (llm.LLMClient, error) {
			return deepseek.NewForLoopbackTest(t, opts, deepseekServer.URL), nil
		},
		claude: func(opts claude.Options) (llm.LLMClient, error) {
			return claude.NewForLoopbackTest(t, opts, claudeServer.URL), nil
		},
		openai: func(opts openai.Options) (llm.LLMClient, error) {
			return openai.NewForLoopbackTest(t, opts, openAIServer.URL), nil
		},
	})
	if err != nil {
		t.Fatalf("building the stage client: %v", err)
	}
	if _, err := client.Generate(context.Background(), llm.GenerateRequest{SystemPrompt: "system", UserPrompt: "user"}); err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	var members map[string]json.RawMessage
	var got sentEffort
	switch {
	case deepseekRecorder.Count() == 1 && claudeRecorder.Count() == 0 && openAIRecorder.Count() == 0:
		got.provider = config.ProviderDeepSeek
		if err := json.Unmarshal(deepseekRecorder.Only(t).Body, &members); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if raw, ok := members["reasoning_effort"]; ok {
			got.present = true
			if err := json.Unmarshal(raw, &got.effort); err != nil {
				t.Fatalf("decode reasoning_effort: %v", err)
			}
		}
	case claudeRecorder.Count() == 1 && deepseekRecorder.Count() == 0 && openAIRecorder.Count() == 0:
		got.provider = config.ProviderClaude
		if err := json.Unmarshal(claudeRecorder.Only(t).Body, &members); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		var outputConfig struct {
			Effort *string `json:"effort"`
		}
		if raw, ok := members["output_config"]; ok {
			if err := json.Unmarshal(raw, &outputConfig); err != nil {
				t.Fatalf("decode output_config: %v", err)
			}
		}
		if outputConfig.Effort != nil {
			got.present, got.effort = true, *outputConfig.Effort
		}
	case openAIRecorder.Count() == 1 && deepseekRecorder.Count() == 0 && claudeRecorder.Count() == 0:
		got.provider = config.ProviderOpenAI
		if err := json.Unmarshal(openAIRecorder.Only(t).Body, &members); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		var reasoning struct {
			Effort *string `json:"effort"`
		}
		if raw, ok := members["reasoning"]; ok {
			if err := json.Unmarshal(raw, &reasoning); err != nil {
				t.Fatalf("decode reasoning: %v", err)
			}
		}
		if reasoning.Effort != nil {
			got.present, got.effort = true, *reasoning.Effort
		}
	default:
		t.Fatalf("deepseek server received %d requests, claude server %d, and openai server %d, want exactly one in total",
			deepseekRecorder.Count(), claudeRecorder.Count(), openAIRecorder.Count())
	}
	if err := json.Unmarshal(members["model"], &got.model); err != nil {
		t.Fatalf("decode model: %v", err)
	}
	return got
}

// TestNewSendsStageEffort verifies, from the configuration strings to the
// request bodies, that each stage's client sends its own stage's effort: the
// values are loaded with config.Load and the clients built through
// newGeneration and newReview, the stage selection New and NewReview use, so
// a mix-up between the two stages' selections is caught. A dropped deepseek
// effort is not caught by any constructor, because no effort is a valid
// value, so the rows cover each deepseek value and both orders of providers.
// The model sent never carries the effort part.
func TestNewSendsStageEffort(t *testing.T) {
	type stage = sentEffort
	type testCase struct {
		name                       string
		llm, reviewLLM             string // reviewLLM "" leaves YT2COLUMN_REVIEW_LLM unset
		wantGeneration, wantReview stage
	}
	claudeAt := func(model, effort string) stage { return stage{config.ProviderClaude, model, effort, true} }
	deepseekAt := func(effort string) stage { return stage{config.ProviderDeepSeek, testModel, effort, true} }
	openAIAt := func(model, effort string) stage { return stage{config.ProviderOpenAI, model, effort, true} }
	deepseekNone := stage{config.ProviderDeepSeek, testModel, "", false}
	cases := []testCase{
		{
			"claude stages with different efforts",
			"claude/" + testClaudeModel + "+low", "claude/" + testClaudeReviewModel + "+xhigh",
			claudeAt(testClaudeModel, "low"), claudeAt(testClaudeReviewModel, "xhigh"),
		},
		{
			"deepseek generation, claude review",
			"deepseek/" + testModel + "+low", "claude/" + testClaudeModel + "+xhigh",
			deepseekAt("low"), claudeAt(testClaudeModel, "xhigh"),
		},
		{
			"claude generation, deepseek review",
			"claude/" + testClaudeModel + "+low", "deepseek/" + testModel + "+none",
			claudeAt(testClaudeModel, "low"), deepseekAt("none"),
		},
		{
			"openai generation, claude review",
			"openai/" + testOpenAIModel + "+high", "claude/" + testClaudeModel + "+xhigh",
			openAIAt(testOpenAIModel, "high"), claudeAt(testClaudeModel, "xhigh"),
		},
		{
			"claude generation, openai review",
			"claude/" + testClaudeModel + "+low", "openai/" + testOpenAIReviewModel + "+minimal",
			claudeAt(testClaudeModel, "low"), openAIAt(testOpenAIReviewModel, "minimal"),
		},
		{
			"openai generation, deepseek review",
			"openai/" + testOpenAIModel + "+none", "deepseek/" + testModel + "+high",
			openAIAt(testOpenAIModel, "none"), deepseekAt("high"),
		},
		{
			"deepseek generation, openai review",
			"deepseek/" + testModel + "+low", "openai/" + testOpenAIReviewModel + "+max",
			deepseekAt("low"), openAIAt(testOpenAIReviewModel, "max"),
		},
		{
			"openai without an effort, inherited",
			"openai/" + testOpenAIModel, "",
			openAIAt(testOpenAIModel, "medium"), openAIAt(testOpenAIModel, "medium"),
		},
		{
			"deepseek effort and no effort",
			"deepseek/" + testModel + "+high", "deepseek/" + testModel,
			deepseekAt("high"), deepseekNone,
		},
		{
			"deepseek without an effort, inherited",
			"deepseek/" + testModel, "",
			deepseekNone, deepseekNone,
		},
		{
			"claude without an effort, inherited",
			"claude/" + testClaudeModel, "",
			claudeAt(testClaudeModel, "high"), claudeAt(testClaudeModel, "high"),
		},
	}
	// Each deepseek value, inherited by the review stage.
	for _, effort := range []string{"none", "low", "high", "max"} {
		cases = append(cases, testCase{"deepseek " + effort + ", inherited", "deepseek/" + testModel + "+" + effort, "", deepseekAt(effort), deepseekAt(effort)})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{
				"YT2COLUMN_LLM":       tc.llm,
				"ANTHROPIC_API_KEY":   testAPIKey,
				"DEEPSEEK_API_KEY":    testAPIKey,
				"OPENAI_API_KEY":      testAPIKey,
				"YT2COLUMN_CACHE_DIR": "/tmp/yt2column-provider-test",
			}
			if tc.reviewLLM != "" {
				env["YT2COLUMN_REVIEW_LLM"] = tc.reviewLLM
			}
			cfg := loadConfig(t, env)
			if got := sentByStage(t, cfg.LLM(), newGeneration); got != tc.wantGeneration {
				t.Errorf("generation sent %+v, want %+v", got, tc.wantGeneration)
			}
			if got := sentByStage(t, cfg.LLM(), newReview); got != tc.wantReview {
				t.Errorf("review sent %+v, want %+v", got, tc.wantReview)
			}
		})
	}
}
