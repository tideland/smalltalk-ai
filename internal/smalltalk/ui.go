package smalltalk

import (
	"context"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// InvokeUIBlock invokes a retained lexical block with a fresh bounded event context.
//
// Implements: J-14@1/AC-07.
func InvokeUIBlock(ctx context.Context, runtime *object.Runtime, block *object.Object, args []*object.Object,
	files TextFiles, access PromptBriefAccess, output TranscriptOutput) (*object.Object, error) {
	budget := &executionBudget{steps: MaxSteps, uiEvent: true, files: files, briefAccess: access, output: output}
	ctx = context.WithValue(ctx, budgetKey{}, budget)
	if len(args) == 1 {
		return runtime.SendContext(ctx, block, "value:", args[0])
	}
	return runtime.SendContext(ctx, block, "value")
}
