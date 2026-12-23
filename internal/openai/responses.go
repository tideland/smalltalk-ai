// Package openai adapts the OpenAI Responses API to run-scoped text completion.
//
// Implements: J-09@1/AC-02, J-09@1/AC-03.
package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// DefaultBase is the standard OpenAI API root.
const DefaultBase = "https://api.openai.com/v1"
const responsesURL = DefaultBase + "/responses"
const maxResponseBytes = 256 << 10
const maxOutputTokens = 1024

// NewCompletion creates a host adapter with fixed credentials and requested model.
//
// Implements: J-09@1/AC-02.
func NewCompletion(key, model string) smalltalk.TextCompletion {
	client := completionClient()
	return func(ctx context.Context, prompt string) (string, error) {
		return complete(ctx, client, key, model, prompt)
	}
}

// completionClient bounds the request duration and prevents credential-bearing redirects.
//
// Implements: J-09@1/AC-02, J-12@1/AC-09.
func completionClient() *http.Client {
	return &http.Client{
		Timeout: 45 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// complete sends one bounded request and translates failures into safe diagnostics.
//
// Implements: J-09@1/AC-02, J-09@1/AC-03.
func complete(ctx context.Context, client *http.Client, key, model, prompt string) (string, error) {
	return requestCompletion(ctx, client, key, model, prompt, nil)
}

// requestCompletion sends a buffered or streaming request through the same provider boundary.
//
// Implements: J-09@1/AC-02, J-09@1/AC-03, J-12@1/AC-08, J-12@1/AC-09, J-16@5/AC-20.
func requestCompletion(ctx context.Context, client *http.Client, key, model, prompt string, delta func(string)) (string, error) {
	return requestAt(ctx, client, DefaultBase, key, model, prompt, delta)
}

// At supplies buffered and streaming calls for a validated Responses API base.
//
// Implements: J-16@6/AC-25.
func At(base, key, model string) func(context.Context, string, func(string)) (string, error) {
	client := completionClient()
	return func(ctx context.Context, prompt string, delta func(string)) (string, error) {
		return requestAt(ctx, client, base, key, model, prompt, delta)
	}
}

// requestAt sends a bounded completion only to the selected provider.
//
// Implements: J-16@6/AC-25, J-20@1/AC-14.
func requestAt(ctx context.Context, client *http.Client, base, key, model, prompt string, delta func(string)) (string, error) {
	diagnostics.Secret(ctx, key)
	if strings.TrimSpace(key) == "" || strings.TrimSpace(model) == "" {
		return "", errors.New("configure OPENAI_API_KEY and OPENAI_MODEL before running with OpenAI")
	}
	if strings.TrimSpace(prompt) == "" || len(prompt) > smalltalk.MaxPromptBytes || !utf8.ValidString(prompt) {
		return "", errors.New("OpenAI requires a nonblank prompt within the byte limit")
	}
	body, err := json.Marshal(struct {
		Model           string `json:"model"`
		Input           string `json:"input"`
		Store           bool   `json:"store"`
		Stream          bool   `json:"stream"`
		MaxOutputTokens int    `json:"max_output_tokens"`
	}{Model: model, Input: prompt, Stream: delta != nil, MaxOutputTokens: outputBudget(ctx)})
	if err != nil {
		return "", errors.New("could not encode the OpenAI request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/responses", bytes.NewReader(body))
	if err != nil {
		return "", errors.New("could not construct the OpenAI request")
	}
	// Prevent replay of the request body by the HTTP transport.
	req.GetBody = nil
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	// Long statement extractions may use the remaining bounded panel deadline.
	if smalltalk.InUIEvent(ctx) && len(prompt) > 8192 && client.Timeout == 45*time.Second {
		longer := *client
		longer.Timeout = 85 * time.Second
		client = &longer
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", requestError(ctx, err, "could not reach OpenAI; check host connectivity")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return "", errors.New("OpenAI denied access; check the host API key and model permissions")
		case http.StatusTooManyRequests:
			return "", rateLimitError(ctx, resp.Body)
		default:
			return "", fmt.Errorf("OpenAI rejected the request (HTTP %d); check model configuration or service availability", resp.StatusCode)
		}
	}
	if delta != nil {
		return streamOutput(ctx, resp.Body, delta)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return "", requestError(ctx, err, "could not read the OpenAI response; check connectivity and rerun")
	}
	if len(raw) > maxResponseBytes {
		return "", errors.New("OpenAI response exceeded the byte limit")
	}
	return outputText(ctx, raw)
}

// rateLimitError classifies bounded provider error codes without exposing the response body.
//
// Implements: J-09@1/AC-03.
func rateLimitError(ctx context.Context, body io.Reader) error {
	const limit = 8 << 10
	var response struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	const fallback = "OpenAI returned HTTP 429; check API billing and usage limits before retrying"
	raw, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return requestError(ctx, err, fallback)
	}
	if len(raw) > limit || json.Unmarshal(raw, &response) != nil {
		return errors.New(fallback)
	}
	switch response.Error.Code {
	case "insufficient_quota", "credit_balance_exhausted":
		return errors.New("OpenAI API quota exhausted; check billing and the credit balance for the API organization")
	case "rate_limit_exceeded", "slow_down":
		return errors.New("OpenAI API rate limit reached; wait before retrying and check the project's request and token limits")
	default:
		return errors.New(fallback)
	}
}

// requestError preserves cancellation without exposing transport details.
//
// Implements: J-09@1/AC-03.
func requestError(ctx context.Context, err error, message string) error {
	if cause := ctx.Err(); cause != nil {
		return cause
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return errors.New(message)
}

// outputText extracts completed assistant text and rejects refusal or partial output.
//
// Implements: J-09@1/AC-02, J-09@1/AC-03, J-12@1/AC-08, J-20@1/AC-11.
func outputText(ctx context.Context, raw []byte) (string, error) {
	var response struct {
		Usage  json.RawMessage `json:"usage"`
		Status string          `json:"status"`
		Output []struct {
			Type    string `json:"type"`
			Role    string `json:"role"`
			Status  string `json:"status"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if !utf8.Valid(raw) || json.Unmarshal(raw, &response) != nil {
		return "", errors.New("OpenAI returned an invalid response; try again")
	}
	if len(response.Usage) > 0 {
		var tokens struct {
			Input  *int `json:"input_tokens"`
			Output *int `json:"output_tokens"`
			Total  *int `json:"total_tokens"`
		}
		if json.Unmarshal(response.Usage, &tokens) == nil {
			smalltalk.ReportUsage(ctx, tokens.Input, tokens.Output, tokens.Total)
		}
	}
	if response.Status != "completed" {
		return "", errors.New("OpenAI did not complete the response; shorten the prompt or check model availability")
	}
	var text strings.Builder
	for _, item := range response.Output {
		if item.Type != "message" || item.Role != "assistant" {
			continue
		}
		if item.Status != "completed" {
			return "", errors.New("OpenAI returned an incomplete message; shorten the prompt and retry")
		}
		for _, part := range item.Content {
			switch part.Type {
			case "refusal":
				return "", errors.New("OpenAI refused the prompt; revise it and rerun")
			case "output_text":
				text.WriteString(part.Text)
			}
		}
	}
	if text.Len() > smalltalk.MaxModelTextBytes || strings.TrimSpace(text.String()) == "" {
		return "", errors.New("OpenAI returned no usable text within the output limit; revise the prompt and rerun")
	}
	return text.String(), nil
}

// outputBudget allows longer structured replies in interactive model calls.
//
// Implements: J-16@2/AC-11.
func outputBudget(ctx context.Context) int {
	if smalltalk.InUIEvent(ctx) {
		return 8192
	}
	return maxOutputTokens
}
