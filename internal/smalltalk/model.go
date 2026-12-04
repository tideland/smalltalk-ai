package smalltalk

import (
	"context"
	"errors"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// MaxPromptBytes bounds the explicit prompt sent by a model execution.
const MaxPromptBytes = 16 << 10

// MaxModelTextBytes bounds the text materialized in the executing runtime.
const MaxModelTextBytes = 32 << 10

// TextCompletion completes one prompt using a trusted, cancellable host adapter.
// Errors returned by the adapter must be safe to display in execution diagnostics.
//
// Implements: J-09@1/AC-01, J-09@1/AC-02, J-09@1/AC-03.
type TextCompletion func(context.Context, string) (string, error)

// ContextInput pairs a resolved revision label with its text.
//
// Implements: J-11@6/AC-18.
type ContextInput struct{ Label, Text string }

// complete calls the run's host adapter at most once and creates an owned String.
//
// Implements: J-09@1/AC-01, J-09@1/AC-02, J-11@4/AC-16, J-11@6/AC-18.
func (f *frame) complete(argument expr, depth int, withContext bool) (*object.Object, error) {
	if f.budget.complete == nil {
		return nil, errors.New("Model complete: requires a configured model execution agent")
	}
	if f.budget.modelCalled {
		return nil, errors.New("Model complete: can only be called once per run")
	}
	value, err := f.eval(argument, depth)
	if err != nil {
		return nil, err
	}
	prompt, ok := value.Text()
	if !ok || value.Class().Name() != "String" || strings.TrimSpace(prompt) == "" {
		return nil, errors.New("Model complete: requires a nonblank String prompt")
	}
	if withContext {
		if len(f.budget.contexts) == 0 {
			return nil, errors.New("Model completeWithContext: select a Context in Run Status")
		}
		var composed strings.Builder
		composed.WriteString(prompt)
		for _, selected := range f.budget.contexts {
			header := "\n\nProject Context"
			if selected.Label != "" {
				header += " (" + selected.Label + ")"
			}
			header += ":\n"
			if composed.Len()+len(header)+len(selected.Text) > MaxPromptBytes {
				return nil, errors.New("Model complete: prompt exceeds the byte limit")
			}
			composed.WriteString(header)
			composed.WriteString(selected.Text)
		}
		prompt = composed.String()
	}
	if len(prompt) > MaxPromptBytes {
		return nil, errors.New("Model complete: prompt exceeds the byte limit")
	}
	// The argument can itself send a model message.
	if f.budget.modelCalled {
		return nil, errors.New("Model complete: can only be called once per run")
	}
	f.budget.modelCalled = true
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	text, err := f.budget.complete(f.ctx, prompt)
	if err != nil {
		return nil, err
	}
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	if len(text) > MaxModelTextBytes || strings.TrimSpace(text) == "" {
		return nil, errors.New("Model complete: expected nonblank text within the response byte limit")
	}
	return f.rt.String(text), nil
}
