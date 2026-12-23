package openai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TestCompletionDiagnostics checks both provider response formats and preserves
// the exact Brief inputs and usage when the caller fails to parse a good reply.
//
// Verifies: J-20@1/AC-10, J-20@1/AC-11, J-20@1/AC-14, J-20@1/AC-17.
func TestCompletionDiagnostics(t *testing.T) {
	const key = "SENTINEL-key-789"
	const source = `| p | p := Prompt new task: 'Report'. p input: 'City' text: 'Bremen'. p rule: 'Short'. p output: 'JSON'. p brief: 'A'. p brief: 'B'. JSONDecoder decode: (Model complete: p)`
	for _, mode := range []string{"buffered", "stream", "failure", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			parent, cancel := context.WithCancel(t.Context())
			defer cancel()
			ctx, rec := diagnostics.New(parent, "Workspace")
			calls := 0
			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				defer r.Body.Close()
				switch mode {
				case "cancelled":
					cancel()
					return nil, r.Context().Err()
				case "failure":
					return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader(key))}, nil
				}
				raw := `{"status":"completed","usage":{"input_tokens":11,"output_tokens":4,"total_tokens":15,"metadata":"ignore-me"},"output":[{"type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"malformed ` + key + `"}]}]}`
				if mode == "stream" {
					raw = `data: {"type":"response.completed","response":` + raw + "}\n\n"
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
			})}
			var delta func(string)
			if mode == "stream" {
				delta = func(string) {}
			}
			var submitted string
			complete := func(ctx context.Context, prompt string) (string, error) {
				submitted = prompt
				return requestCompletion(ctx, client, key, "fixture", prompt, delta)
			}
			text := "historical"
			access := smalltalk.PromptBriefAccess{
				Resolve: func(ref object.PromptBrief) (smalltalk.BriefInput, error) {
					ref.Version = 2
					return smalltalk.BriefInput{Label: ref.Name + "@2", Text: text + ref.Name, Reference: ref}, nil
				},
				ModelIdentity: func(object.ModelHandle) object.ModelHandle {
					return object.ModelHandle{Provider: "OpenAI", Model: "fixture", Connection: "local"}
				},
			}
			_, _, err := smalltalk.ExecuteWithPromptBriefs(ctx, classlib.NewRuntime(), source, "test@3", complete, smalltalk.TranscriptOutput{}, nil, nil, smalltalk.TextFiles{}, access)
			text = "changed"
			record := rec.Finish(err)
			if err == nil || calls != 1 || len(record.Interactions) != 1 {
				t.Fatalf("calls=%d interactions=%d err=%v", calls, len(record.Interactions), err)
			}
			event := record.Interactions[0]
			if event.Kind != "Model" || event.Details["submitted"] != submitted || event.Details["connection"] != "local" || event.Details["model"] != "fixture" || event.Details["provider"] != "OpenAI" {
				t.Fatal("missing model identity or submitted prompt")
			}
			b, err := json.Marshal(record)
			if err != nil || strings.Contains(string(b), key) || strings.Contains(string(b), "ignore-me") {
				t.Fatal("unsafe provider response")
			}
			if mode == "failure" || mode == "cancelled" {
				if event.Outcome != mode {
					t.Errorf("outcome %s", event.Outcome)
				}
				return
			}
			if record.Outcome != "failure" || event.Outcome != "success" || event.Details["response"] != "malformed [redacted]" {
				t.Fatal("lost original reply or attributed failure to adapter")
			}
			b, _ = json.Marshal(event.Details["briefs"])
			if !strings.Contains(string(b), "A@2") || !strings.Contains(string(b), "historicalA") || strings.Index(string(b), "historicalA") >= strings.Index(string(b), "historicalB") {
				t.Error("wrong Brief order or revision")
			}
			b, _ = json.Marshal(event.Details["prompt"])
			if !strings.Contains(string(b), "Bremen") || !strings.Contains(string(b), "Short") {
				t.Error("missing Prompt fields")
			}
			b, _ = json.Marshal(event.Details["usage"])
			if string(b) != `{"input_tokens":11,"output_tokens":4,"total_tokens":15}` {
				t.Error("missing usage")
			}
		})
	}
}
