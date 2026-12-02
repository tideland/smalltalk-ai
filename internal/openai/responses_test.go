package openai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// roundTripFunc supplies synthetic HTTP responses without opening a socket.
//
// Implements: J-09@1/AC-06.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip invokes the test transport.
//
// Implements: J-09@1/AC-06.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestResponsesRequest checks request serialization, assistant output decoding,
// size limits, and sanitized failures through the HTTP client boundary.
//
// Verifies: J-09@1/AC-02, J-09@1/AC-03, J-09@1/AC-06.
func TestResponsesRequest(t *testing.T) {
	const prompt = "private prompt"
	const key = "test-key"
	const completed = `{"status":"completed","output":[{"type":"reasoning"},{"type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"One. "},{"type":"output_text","text":"Two."}]}]}`
	for _, tc := range []struct {
		name, body, problem string
		code                int
	}{
		{"success", completed, "", 200},
		{"rejected", prompt + key, "denied access", 401},
		{"unknown-429", prompt + key, "HTTP 429", 429},
		{"quota", `{"error":{"code":"insufficient_quota","message":"` + prompt + key + `"}}`, "quota exhausted", 429},
		{"credit-balance", `{"error":{"code":"credit_balance_exhausted"}}`, "quota exhausted", 429},
		{"rate-limit", `{"error":{"code":"rate_limit_exceeded"}}`, "rate limit reached", 429},
		{"slow-down", `{"error":{"code":"slow_down"}}`, "rate limit reached", 429},
		{"incomplete", `{"status":"incomplete"}`, "did not complete", 200},
		{"partial-message", strings.Replace(completed, `"status":"completed","content"`, `"status":"incomplete","content"`, 1), "incomplete message", 200},
		{"refusal", strings.Replace(completed, `"type":"output_text"`, `"type":"refusal"`, 1), "refused", 200},
		{"empty", `{"status":"completed","output":[]}`, "no usable text", 200},
		{"malformed", prompt + key, "invalid response", 200},
		{"oversize", strings.Repeat("x", maxResponseBytes+1), "byte limit", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				defer req.Body.Close()
				if req.URL.String() != responsesURL || req.Method != "POST" || req.Header.Get("Authorization") != "Bearer "+key {
					t.Fatal("unexpected request URL, method, or authorization")
				}
				var fields map[string]any
				if err := json.NewDecoder(req.Body).Decode(&fields); err != nil {
					t.Fatal(err)
				}
				if len(fields) != 5 || fields["model"] != "example-model" || fields["input"] != prompt || fields["store"] != false || fields["stream"] != false || fields["max_output_tokens"] != float64(maxOutputTokens) {
					t.Fatalf("unexpected request fields: %v", fields)
				}
				return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			got, err := complete(context.Background(), client, key, "example-model", prompt)
			if calls != 1 {
				t.Fatalf("sent %d requests", calls)
			}
			if tc.problem == "" {
				if err != nil || got != "One. Two." {
					t.Fatalf("completion = %q, %v", got, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.problem) || strings.Contains(err.Error(), key) || strings.Contains(err.Error(), prompt) {
				t.Fatalf("unexpected diagnostic: %v", err)
			}
		})
	}
}

// TestResponsesContext checks that cancellation and deadline expiry reach the
// HTTP transport and retain their identity in the adapter's error.
//
// Verifies: J-09@1/AC-02, J-09@1/AC-03, J-09@1/AC-06.
func TestResponsesContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		cancel()
		return nil, req.Context().Err()
	})}
	if _, err := complete(ctx, client, "test-key", "example-model", "test"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	ctx, cancelDeadline := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelDeadline()
	client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	if _, err := complete(ctx, client, "test-key", "example-model", "test"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}
}
