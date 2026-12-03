package smalltalk

import (
	"errors"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// showTranscript appends one line through the execution's output capability.
//
// Implements: J-10@7/AC-19.
func (f *frame) showTranscript(argument expr, depth int) (*object.Object, error) {
	value, err := f.eval(argument, depth)
	if err != nil {
		return nil, err
	}
	text, ok := value.Text()
	if !ok {
		return nil, errors.New("Transcript show: requires a String")
	}
	if f.budget.output == nil {
		return nil, errors.New("Transcript show: requires an execution with a Transcript")
	}
	f.budget.output(text)
	return value, nil
}
