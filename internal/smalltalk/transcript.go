package smalltalk

import (
	"fmt"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// TranscriptOutput provides the append and clear operations for a run's output.
//
// Implements: J-12@1/AC-11.
type TranscriptOutput struct {
	Append func(string)
	Clear  func()
}

// transcriptMessage handles supported class-side Transcript output messages.
//
// Implements: J-10@7/AC-19, J-12@1/AC-11.
func (f *frame) transcriptMessage(message expr, depth int) (*object.Object, bool, error) {
	output := f.budget.output
	var text string
	result := f.rt.Nil()
	switch message.text {
	case "show:":
		value, err := f.eval(message.args[1], depth)
		if err != nil {
			return nil, true, err
		}
		var ok bool
		text, ok = value.Text()
		if !ok || !utf8.ValidString(text) {
			return nil, true, fmt.Errorf("Transcript show: requires a UTF-8 String")
		}
		result = value
	case "cr":
		text = "\n"
	case "tab":
		text = "\t"
	case "space":
		text = " "
	case "clear":
		if output.Clear == nil {
			return nil, true, fmt.Errorf("Transcript clear is unavailable in this execution")
		}
		output.Clear()
		return result, true, nil
	default:
		return nil, false, nil
	}
	if output.Append == nil {
		return nil, true, fmt.Errorf("Transcript %s requires an execution with a Transcript", message.text)
	}
	output.Append(text)
	return result, true, nil
}
