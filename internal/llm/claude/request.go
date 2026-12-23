package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/isseis/yt2column/internal/llm"
	"github.com/isseis/yt2column/internal/llm/claudeparam"
	"github.com/isseis/yt2column/internal/secret"
)

// Fixed request values of the Messages API.
const (
	// endpoint is the fixed production destination. It is not configurable:
	// only the test helper (built with the test tag) replaces it, and only
	// with a loopback URL.
	endpoint = "https://api.anthropic.com/v1/messages"
	// anthropicVersion is the fixed value of the anthropic-version header.
	anthropicVersion = "2023-06-01"
	// defaultMaxOutputTokens is sent as max_tokens when the request leaves the
	// output limit to the provider (MaxOutputTokens 0). The Messages API
	// requires max_tokens, so a value must always be sent. Producing the value at
	// the slowest observed output rate takes at most half of provider.LLMTimeout,
	// and the value is at least 1.5 times the largest observed output; a test in
	// internal/llm/provider pins both. The guide asks for twice the largest
	// output, which no value can meet together with the time limit until
	// issue #1478 revisits the call.
	// docs/dev/guides/claude_output_limit.md describes how to re-measure
	// them.
	defaultMaxOutputTokens = 40000
)

// Request header names. The adapter sets exactly these; it never sets
// Authorization or anthropic-beta.
const (
	headerAPIKey    = "x-api-key"
	headerVersion   = "anthropic-version"
	headerWorkspace = "anthropic-workspace-id"
)

// contentTypeJSON is the value of the Content-Type header.
const contentTypeJSON = "application/json"

// messageRoleUser is the only role the adapter sends.
const messageRoleUser = "user"

// messagesRequest is the request body sent to the Messages API. It has no
// fields for parameters outside the requirements (thinking, stream,
// temperature, ...), so none of them can be sent.
type messagesRequest struct {
	Model        string               `json:"model"`
	System       string               `json:"system"`
	Messages     []messagesRequestMsg `json:"messages"`
	MaxTokens    int                  `json:"max_tokens"`
	OutputConfig outputConfig         `json:"output_config"`
}

// messagesRequestMsg is one message of the request. Content is the prompt
// string itself, never an array of blocks, so no extra block can be sent.
type messagesRequestMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// outputConfig carries the one output parameter the adapter sends.
type outputConfig struct {
	Effort string `json:"effort"`
}

// effectiveMaxTokens returns the max_tokens a request sends: the request's
// positive MaxOutputTokens, or the adapter default when the request leaves the
// output limit to the provider. The response error messages name the same
// value, so both callers share this rule.
func effectiveMaxTokens(req llm.GenerateRequest) int {
	if req.MaxOutputTokens > 0 {
		return req.MaxOutputTokens
	}
	return defaultMaxOutputTokens
}

// newRequestBody builds the JSON request body. It never assembles the prompts
// by string concatenation and never includes the API key or the workspace ID.
func newRequestBody(model string, effort claudeparam.Effort, req llm.GenerateRequest) ([]byte, error) {
	body := messagesRequest{
		Model:  model,
		System: req.SystemPrompt,
		Messages: []messagesRequestMsg{
			{Role: messageRoleUser, Content: req.UserPrompt},
		},
		MaxTokens:    effectiveMaxTokens(req),
		OutputConfig: outputConfig{Effort: effort.String()},
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode request body: %w", err)
	}
	return data, nil
}

// newRequest builds the POST request with the JSON body and the required
// headers: Content-Type here, and the rest through setRequestHeaders, which
// every request to the API shares. A header failure returns without sending
// the request.
func (c *client) newRequest(ctx context.Context, body []byte) (*http.Request, error) {
	//nolint:gosec // the endpoint is the fixed production URL or a loopback URL checked by the test helper
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	request.Header.Set("Content-Type", contentTypeJSON)
	if err := setRequestHeaders(request, c.apiKey, c.workspaceID); err != nil {
		return nil, err
	}
	return request, nil
}

// setRequestHeaders sets the headers every request to the API carries: the API
// version, the API key, the workspace ID when one was specified, and the
// header a browser build needs (setBrowserAccess). Generate and CheckKey both
// build their requests through it, so none of them can leave one out. It is
// the package's only Reveal call site; the revealed string is used for the
// header and discarded.
func setRequestHeaders(request *http.Request, apiKey secret.Secret, workspaceID claudeparam.WorkspaceID) error {
	request.Header.Set(headerVersion, anthropicVersion)
	revealed, err := apiKey.Reveal()
	if err != nil {
		return errRevealAPIKey
	}
	request.Header.Set(headerAPIKey, revealed)
	if id, ok := workspaceID.Value(); ok {
		request.Header.Set(headerWorkspace, id)
	}
	setBrowserAccess(request)
	return nil
}
