package smalltalk

import (
	"context"
	"strings"
	"testing"

	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// TestExplicitBriefPrompt verifies that only explicitly referenced Briefs are sent.
//
// Verifies: J-11@1/AC-03, J-11@1/AC-04, J-12@1/AC-05, J-16@1/AC-01.
func TestExplicitBriefPrompt(t *testing.T) {
	for _, example := range []struct{ source, want string }{
		{"Model complete: 'plain'", "plain"},
		{"Model complete: (Prompt new task: 'plain')", "Task: plain"},
		{
			"| p | p := Prompt new task: 'A'. p rule: 'B'. p brief: 'Policy'. p brief: 'Policy' revision: 1. Model complete: p",
			"Task: A\nRule: B\n\nProject Brief (Policy@latest):\nlatest\n\nProject Brief (Policy@1):\npinned",
		},
	} {
		var sent string
		complete := func(_ context.Context, prompt string) (string, error) { sent = prompt; return "reply", nil }
		resolve := func(ref object.PromptBrief) (BriefInput, error) {
			if ref.Version == 1 {
				return BriefInput{Label: ref.Name + "@1", Text: "pinned"}, nil
			}
			return BriefInput{Label: ref.Name + "@latest", Text: "latest"}, nil
		}
		_, _, err := ExecuteWithPromptBriefs(context.Background(), classlib.NewRuntime(), example.source, "test", complete, TranscriptOutput{}, []BriefInput{{Text: "rule private"}}, nil, TextFiles{}, PromptBriefAccess{Resolve: resolve})
		if err != nil || sent != example.want {
			t.Fatalf("sent %q, want %q: %v", sent, example.want, err)
		}
	}
}

// TestBriefCompletionRejectsInvalidInput verifies rejection before adapter calls.
//
// Verifies: J-12@1/AC-05, J-12@1/AC-08, J-16@1/AC-01.
func TestBriefCompletionRejectsInvalidInput(t *testing.T) {
	for _, example := range []struct{ text, diagnostic string }{
		{strings.Repeat("x", MaxPromptBytes), "prompt exceeds"},
		{"\xff", "valid UTF-8"},
	} {
		complete := func(context.Context, string) (string, error) {
			t.Fatal("invalid contextual prompt reached the model")
			return "", nil
		}
		resolve := func(object.PromptBrief) (BriefInput, error) {
			return BriefInput{Label: "Example@1", Text: example.text}, nil
		}
		source := "| p | p := Prompt new task: 'prompt'. p brief: 'Example'. Model complete: p"
		_, _, err := ExecuteWithPromptBriefs(context.Background(), classlib.NewRuntime(), source, "brief", complete, TranscriptOutput{}, nil, nil, TextFiles{}, PromptBriefAccess{Resolve: resolve})
		if err == nil || !strings.Contains(err.Error(), example.diagnostic) {
			t.Fatalf("want %q, got %v", example.diagnostic, err)
		}
	}
}

// TestExplicitModelSelection verifies that different handles select different adapters in one run.
//
// Verifies: J-12@1/AC-04, J-12@1/AC-05, J-16@1/AC-01.
func TestExplicitModelSelection(t *testing.T) {
	var models []object.ModelHandle
	access := PromptBriefAccess{
		SelectModel: func(handle object.ModelHandle) (TextCompletion, error) {
			return func(context.Context, string) (string, error) { return handle.Connection, nil }, nil
		},
		OnCompletion: func(handle object.ModelHandle, refs []object.PromptBrief) {
			if len(refs) != 0 {
				t.Fatal("completion unexpectedly received Briefs")
			}
			models = append(models, handle)
		},
	}
	source := "| west east | west := Models choose: 'west' model: 'shared'. east := Models choose: 'east' model: 'shared'." +
		" (west complete: 'one') , (east complete: (Prompt new task: 'two'))"
	result, _, err := ExecuteWithPromptBriefs(context.Background(), classlib.NewRuntime(), source, "models", nil, TranscriptOutput{}, nil, nil, TextFiles{}, access)
	if err != nil {
		t.Fatal(err)
	}
	text, _ := result.Text()
	if text != "westeast" || len(models) != 2 || models[0].Connection != "west" || models[1].Connection != "east" {
		t.Fatalf("result %q, models %+v", text, models)
	}
}

// TestLegacyStringUseRejectsInvalidUTF8 verifies that malformed bytes are reported on text operations.
//
// Verifies: J-12@1/AC-08.
func TestLegacyStringUseRejectsInvalidUTF8(t *testing.T) {
	runtime := classlib.NewRuntime()
	if _, err := runtime.Send(runtime.String("\xff"), "size"); err == nil || !strings.Contains(err.Error(), "invalid UTF-8") {
		t.Fatalf("malformed String size error: %v", err)
	}
	size, err := runtime.Send(runtime.String("a\u0308🙂"), "size")
	if err != nil {
		t.Fatal(err)
	}
	count, _ := size.Integer()
	if count != 3 {
		t.Fatalf("code-point count = %d, want 3", count)
	}
}
