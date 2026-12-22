package smalltalk

import (
	"context"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// InvokeUIBlock invokes a retained lexical block with a fresh bounded event context.
//
// Implements: J-14@1/AC-07, J-18@1/AC-05, J-19@1/AC-04.
func InvokeUIBlock(ctx context.Context, runtime *object.Runtime, block *object.Object, args []*object.Object,
	files TextFiles, complete TextCompletion, access PromptBriefAccess, output TranscriptOutput) (*object.Object, error) {
	budget := &executionBudget{steps: MaxSteps, uiEvent: true, complete: complete, files: files, briefAccess: access, output: output}
	defer func() {
		for _, stream := range budget.streams {
			stream.release()
		}
	}()
	ctx = context.WithValue(ctx, budgetKey{}, budget)
	if len(args) == 2 {
		return runtime.SendContext(ctx, block, "value:value:", args...)
	}
	if len(args) == 1 {
		return runtime.SendContext(ctx, block, "value:", args[0])
	}
	return runtime.SendContext(ctx, block, "value")
}

// InUIEvent reports whether a completion belongs to a bounded panel callback.
//
// Implements: J-16@2/AC-11.
func InUIEvent(ctx context.Context) bool {
	b, _ := ctx.Value(budgetKey{}).(*executionBudget)
	return b != nil && b.uiEvent
}
