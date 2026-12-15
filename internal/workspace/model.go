package workspace

import (
	"context"

	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

const localStrategy = "smalltalk/local-executor/v1"
const modelStrategy = "smalltalk/openai-executor/v1"
const modelExample = "review-notes-model"

// NewWithModelExecution creates a source workspace with a trusted OpenAI
// completion adapter supplied by the host.
//
// Implements: J-09@1/AC-01, J-09@1/AC-02, J-09@1/AC-06.
func NewWithModelExecution(bindings object.Bindings, model string, complete smalltalk.TextCompletion) *Service {
	s := NewWithSourceExecution(bindings)
	s.model = model
	s.complete = complete
	return s
}

// StreamingCompletion sends one foreground request and reports bounded UTF-8 deltas.
//
// Implements: J-12@1/AC-09.
type StreamingCompletion func(context.Context, string, func(string)) (string, error)

// NewWithStreamingModelExecution configures model execution with foreground output.
//
// Implements: J-12@1/AC-09.
func NewWithStreamingModelExecution(bindings object.Bindings, model string, stream StreamingCompletion) *Service {
	s := NewWithModelExecution(bindings, model, func(ctx context.Context, prompt string) (string, error) {
		return stream(ctx, prompt, func(string) {})
	})
	s.stream = stream
	return s
}

const riskReviewExample = "review-notes-model-risks"
const followUpReviewExample = "review-notes-model-follow-ups"
