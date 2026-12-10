package smalltalk

import (
	"context"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// InvokeTestMethod sends a fixture or test message under a fresh interpreter budget.
func InvokeTestMethod(ctx context.Context, rt *object.Runtime, receiver *object.Object, selector string, access PromptBriefAccess) error {
	budget := &executionBudget{steps: MaxSteps, briefAccess: access}
	_, err := rt.SendContext(context.WithValue(ctx, budgetKey{}, budget), receiver, selector)
	return err
}
