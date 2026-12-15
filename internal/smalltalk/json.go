package smalltalk

import (
	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// decodeJSON evaluates the argument and charges library parsing to the source run.
//
// Implements: J-10@5/AC-16, J-11@5/AC-17, J-16@1/AC-06.
func (f *frame) decodeJSON(argument expr, depth int) (*object.Object, error) {
	value, err := f.eval(argument, depth)
	if err != nil {
		return nil, err
	}
	return classlib.DecodeJSON(f.ctx, f.rt, value, MaxSource, MaxDepth, func() bool {
		if f.budget.steps <= 0 {
			return false
		}
		f.budget.steps--
		return true
	})
}
