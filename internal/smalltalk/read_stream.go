package smalltalk

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// tokenPatterns select the longest supported prefix without consuming separators.
var tokenPatterns = map[string]*regexp.Regexp{
	"Integer":  regexp.MustCompile(`^[+-]?[0-9]+`),
	"Decimal":  regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)`),
	"Fraction": regexp.MustCompile(`^[+-]?[0-9]+/[+-]?[0-9]+`),
	"Float":    regexp.MustCompile(`^(?:[+-]?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?|[+-]?Inf(?:inity)?|NaN)`),
	"Date":     regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}`),
	"Time":     regexp.MustCompile(`^[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?`),
	"DateTime": regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?(?:Z|[+-][0-9]{2}:[0-9]{2})`),
	"Duration": regexp.MustCompile(`^[+-]?(?:(?:(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)(?:ns|us|µs|μs|ms|s|m|h))+|0)`),
}

// tokenCursor lets the scanner look ahead without copying the entire unread buffer.
//
// Implements: J-16@14/AC-50.
type tokenCursor []rune

// ReadRune advances a temporary cursor and reports the UTF-8 width.
//
// Implements: J-16@14/AC-50.
func (c *tokenCursor) ReadRune() (rune, int, error) {
	if len(*c) == 0 {
		return 0, 0, io.EOF
	}
	ch := (*c)[0]
	*c = (*c)[1:]
	return ch, utf8.RuneLen(ch), nil
}

// readToken advances the stream only after successful conversion.
//
// Implements: J-16@14/AC-50, J-19@1/AC-04.
func (f *frame) readToken(class string, input *object.Object) (*object.Object, error) {
	stream := f.budget.streams[input]
	if stream == nil {
		if input.Class().Name() != "String" {
			return nil, fmt.Errorf("expected a String or open read stream")
		}
		text, _ := input.Text()
		return f.parseToken(class, strings.TrimSpace(text))
	}
	if stream.closed || stream.write || stream.iterating {
		return nil, fmt.Errorf("expected an open read stream")
	}
	if err := stream.load(); err != nil {
		return nil, err
	}
	start := stream.pos
	for start < len(stream.text) && unicode.IsSpace(stream.text[start]) {
		start++
	}
	cursor := tokenCursor(stream.text[start:])
	match := tokenPatterns[class].FindReaderIndex(&cursor)
	if match == nil {
		return nil, fmt.Errorf("expected %s at position %d", class, start)
	}
	end := start
	for width := 0; width < match[1]; end++ {
		width += utf8.RuneLen(stream.text[end])
	}
	if end < len(stream.text) {
		ch := stream.text[end]
		if class == "Float" && (ch == 'e' || ch == 'E') || (class == "Time" || class == "Duration") && ch >= '0' && ch <= '9' {
			return nil, fmt.Errorf("invalid %s at position %d", class, start)
		}
	}
	v, err := f.parseToken(class, string(stream.text[start:end]))
	if err == nil {
		stream.pos = end
	}
	return v, err
}

// parseToken delegates validation and range checks to the respective value constructors.
//
// Implements: J-16@14/AC-50.
func (f *frame) parseToken(class, text string) (*object.Object, error) {
	switch class {
	case "Integer":
		return f.rt.ParseInteger(text)
	case "Float":
		return f.rt.FloatClass("fromString:", f.rt.String(text))
	case "Decimal":
		return f.rt.DecimalFromString(text)
	case "Fraction":
		return f.rt.ParseFraction(text)
	default:
		return f.rt.Calendar(class, "fromString:", f.rt.String(text))
	}
}

// openTextStream provides a run-local cursor independent of filesystem permissions.
//
// Implements: J-16@14/AC-50.
func (f *frame) openTextStream(input *object.Object) (*object.Object, error) {
	if input.Class().Name() != "String" {
		return nil, fmt.Errorf("ReadStream on: requires a String")
	}
	text, _ := input.Text()
	value := f.rt.NewFileCapability("ReadStream")
	if f.budget.streams == nil {
		f.budget.streams = make(map[*object.Object]*fileStream)
	}
	f.budget.streams[value] = &fileStream{text: []rune(text), bytes: len(text)}
	return value, nil
}
