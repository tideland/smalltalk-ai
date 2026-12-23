package openai

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// NewStreamingCompletion creates a host adapter that supplies foreground text deltas.
//
// Implements: J-12@1/AC-09.
func NewStreamingCompletion(key, model string) func(context.Context, string, func(string)) (string, error) {
	client := completionClient()
	return func(ctx context.Context, prompt string, delta func(string)) (string, error) {
		return requestCompletion(ctx, client, key, model, prompt, delta)
	}
}

// streamOutput decodes bounded SSE frames and returns text only on a completed response.
//
// Implements: J-12@1/AC-08, J-12@1/AC-09, J-20@1/AC-11.
func streamOutput(ctx context.Context, body io.Reader, publish func(string)) (string, error) {
	const maxStreamBytes = 2 << 20
	limited := &io.LimitedReader{R: body, N: maxStreamBytes + 1}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 4096), maxResponseBytes)
	var frame, partial strings.Builder
	var bytesRead int
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		line := scanner.Text()
		bytesRead += len(line) + 1
		if bytesRead > maxStreamBytes {
			return "", errors.New("OpenAI stream exceeded the byte limit")
		}
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			if frame.Len()+len(data)+1 > maxResponseBytes {
				return "", errors.New("OpenAI stream event exceeded the byte limit")
			}
			frame.WriteString(strings.TrimPrefix(data, " "))
			frame.WriteByte('\n')
		}
		if line != "" || frame.Len() == 0 {
			continue
		}
		raw := frame.String()
		frame.Reset()
		var event struct {
			Type     string          `json:"type"`
			Delta    string          `json:"delta"`
			Response json.RawMessage `json:"response"`
		}
		if !utf8.ValidString(raw) || json.Unmarshal([]byte(raw), &event) != nil {
			return "", errors.New("OpenAI returned an invalid streaming event")
		}
		switch event.Type {
		case "response.output_text.delta":
			if len(event.Delta) > smalltalk.MaxModelTextBytes-partial.Len() {
				return "", errors.New("OpenAI streamed text exceeded the byte limit")
			}
			partial.WriteString(event.Delta)
			publish(event.Delta)
		case "response.completed":
			return outputText(ctx, event.Response)
		case "error", "response.failed", "response.incomplete", "response.refusal.delta", "response.refusal.done":
			return "", errors.New("OpenAI did not complete the streamed response")
		}
	}
	if err := scanner.Err(); err != nil {
		return "", requestError(ctx, err, "could not read the OpenAI stream within the byte limit")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return "", errors.New("OpenAI stream ended before completion")
}
