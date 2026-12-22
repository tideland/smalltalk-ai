package smalltalk

import (
	"github.com/tideland/smalltalk-ai/internal/classlib"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// decodeJSON charges library parsing to the source run.
//
// Implements: J-10@5/AC-16, J-11@5/AC-17, J-16@1/AC-06, J-19@1/AC-03.
func (f *frame) decodeJSON(value *object.Object) (*object.Object, error) {
	return classlib.DecodeJSON(f.ctx, f.rt, value, MaxSource, MaxDepth, func() bool {
		if f.budget.steps <= 0 {
			return false
		}
		f.budget.steps--
		return true
	})
}
