package classlib

import "github.com/tideland/smalltalk-ai/internal/object"

// installBooleanProtocol registers lazy branching over the runtime's block calls.
//
// Implements: J-07@1/AC-03, J-11@5/AC-17.
func installBooleanProtocol(r *object.Runtime) {
	r.InstallLibraryMethod("Boolean", "ifTrue:", 1, func(a *object.Activation) (*object.Object, error) {
		return conditional(r, a, true, false)
	})
	r.InstallLibraryMethod("Boolean", "ifFalse:", 1, func(a *object.Activation) (*object.Object, error) {
		return conditional(r, a, false, false)
	})
	r.InstallLibraryMethod("Boolean", "ifTrue:ifFalse:", 2, func(a *object.Activation) (*object.Object, error) {
		return conditional(r, a, true, true)
	})
}

// conditional validates both branches and evaluates only the selected block.
//
// Implements: J-07@1/AC-03, J-11@5/AC-17.
func conditional(r *object.Runtime, a *object.Activation, when, hasElse bool) (*object.Object, error) {
	branch, _ := a.Argument(0)
	if err := r.ValidateBlock(branch, 0); err != nil {
		return nil, err
	}
	alternate := r.Nil()
	if hasElse {
		alternate, _ = a.Argument(1)
		if err := r.ValidateBlock(alternate, 0); err != nil {
			return nil, err
		}
	}
	condition, _ := a.Self().Boolean()
	if condition == when {
		return r.SendContext(a.Context(), branch, "value")
	}
	if hasElse {
		return r.SendContext(a.Context(), alternate, "value")
	}
	return r.Nil(), nil
}
