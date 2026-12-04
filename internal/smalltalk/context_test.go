package smalltalk

import (
	"context"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
)

// TestExplicitContextPrompt verifies that Context selection does not inject
// prompt text and that a source expression can choose an excerpt.
//
// Verifies: J-11@1/AC-03, J-11@1/AC-04, J-11@4/AC-16.
func TestExplicitContextPrompt(t *testing.T) {
	for _, example := range []struct{ source, want string }{
		{"Model complete: 'plain'", "plain"},
		{"Model completeWithContext: 'plain'", "plain\n\nProject Context:\nrule private"},
		{"Model complete: ('Use ' , (RunInput contextText copyFrom: 1 to: 4))", "Use rule"},
	} {
		var sent string
		complete := func(_ context.Context, prompt string) (string, error) { sent = prompt; return "reply", nil }
		_, _, err := ExecuteWithInputs(context.Background(), classlib.NewRuntime(), example.source, "test", complete, nil, "rule private", true, nil)
		if err != nil || sent != example.want {
			t.Fatalf("sent %q, want %q: %v", sent, example.want, err)
		}
	}
}

// TestContextCompletionRejectsInvalidInput verifies rejection before adapter calls.
//
// Verifies: J-11@4/AC-16.
func TestContextCompletionRejectsInvalidInput(t *testing.T) {
	for _, example := range []struct {
		selected   string
		hasContext bool
		diagnostic string
	}{
		{"", false, "select a Context"},
		{strings.Repeat("x", MaxPromptBytes), true, "prompt exceeds"},
	} {
		complete := func(context.Context, string) (string, error) {
			t.Fatal("invalid contextual prompt reached the model")
			return "", nil
		}
		_, _, err := ExecuteWithInputs(context.Background(), classlib.NewRuntime(), "Model completeWithContext: 'prompt'", "context", complete, nil, example.selected, example.hasContext, nil)
		if err == nil || !strings.Contains(err.Error(), example.diagnostic) {
			t.Fatalf("want %q, got %v", example.diagnostic, err)
		}
	}
}
