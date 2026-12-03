package smalltalk

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// decodeJSON evaluates the argument and decodes one complete JSON document.
//
// Implements: J-10@5/AC-16.
func (f *frame) decodeJSON(argument expr, depth int) (*object.Object, error) {
	value, err := f.eval(argument, depth)
	if err != nil {
		return nil, err
	}
	text, ok := value.Text()
	if !ok || !utf8.ValidString(text) || len(text) > MaxSource {
		return nil, fmt.Errorf("JSON decode: requires a UTF-8 String of at most %d bytes", MaxSource)
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	result, err := f.jsonValue(decoder, "$", 0)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("JSON decode: expected exactly one JSON document")
	}
	return f.rt.NewJSONDocument(result), nil
}

// jsonValue decodes a JSON value within the run's step, depth, and cancellation limits.
//
// Implements: J-10@5/AC-16.
func (f *frame) jsonValue(decoder *json.Decoder, path string, depth int) (*object.Object, error) {
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	if depth >= MaxDepth || f.budget.steps <= 0 {
		return nil, fmt.Errorf("JSON decode: %s exceeds the depth or execution step limit", path)
	}
	f.budget.steps--
	token, err := decoder.Token()
	if err == io.EOF {
		return nil, fmt.Errorf("JSON decode: unexpected end of document at %s", path)
	}
	if err != nil {
		return nil, fmt.Errorf("JSON decode: invalid value at %s (byte %d)", path, decoder.InputOffset()+1)
	}
	switch value := token.(type) {
	case nil:
		return f.rt.Nil(), nil
	case bool:
		return f.rt.Boolean(value), nil
	case string:
		return f.rt.String(value), nil
	case json.Number:
		number, ok := jsonInteger(string(value))
		if !ok {
			return nil, fmt.Errorf("JSON decode: %s requires a whole number in the signed 64-bit range", path)
		}
		return f.rt.Integer(number), nil
	case json.Delim:
		return f.jsonCollection(decoder, path, depth, value)
	default:
		return nil, fmt.Errorf("JSON decode: invalid value at %s", path)
	}
}

// jsonCollection converts objects and arrays to dictionaries and ordered collections.
//
// Implements: J-10@5/AC-16.
func (f *frame) jsonCollection(decoder *json.Decoder, path string, depth int, open json.Delim) (*object.Object, error) {
	var result *object.Object
	var close json.Delim
	switch open {
	case '{':
		result, close = f.rt.Dictionary(), '}'
	case '[':
		result, close = f.rt.OrderedCollection(), ']'
	default:
		return nil, fmt.Errorf("JSON decode: invalid collection at %s", path)
	}
	keys := map[string]bool{}
	for index := 1; decoder.More(); index++ {
		childPath := fmt.Sprintf("%s[%d]", path, index)
		var key string
		if open == '{' {
			token, err := decoder.Token()
			var ok bool
			key, ok = token.(string)
			if err != nil || !ok {
				return nil, fmt.Errorf("JSON decode: invalid object key at %s", path)
			}
			childPath = path + "[" + strconv.Quote(key) + "]"
			if keys[key] {
				return nil, fmt.Errorf("JSON decode: duplicate object key at %s", childPath)
			}
			keys[key] = true
		}
		child, err := f.jsonValue(decoder, childPath, depth+1)
		if err != nil {
			return nil, err
		}
		if open == '{' {
			_, err = f.rt.SendContext(f.ctx, result, "at:put:", f.rt.String(key), child)
		} else {
			_, err = f.rt.SendContext(f.ctx, result, "add:", child)
		}
		if err != nil {
			return nil, err
		}
	}
	if end, err := decoder.Token(); err != nil || end != close {
		return nil, fmt.Errorf("JSON decode: invalid collection ending at %s", path)
	}
	return result, nil
}

// jsonInteger normalizes a valid JSON number without floating-point rounding.
//
// Implements: J-10@5/AC-16.
func jsonInteger(text string) (int64, bool) {
	unsigned, negative := strings.CutPrefix(text, "-")
	mantissa, exponent, hasExponent := strings.Cut(strings.ToLower(unsigned), "e")
	whole, fraction, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return 0, true
	}
	var shift int64
	if hasExponent {
		var err error
		shift, err = strconv.ParseInt(exponent, 10, 32)
		if err != nil {
			return 0, false
		}
	}
	shift -= int64(len(fraction))
	trimmed := strings.TrimRight(digits, "0")
	shift += int64(len(digits) - len(trimmed))
	if shift < 0 || int64(len(trimmed))+shift > 19 {
		return 0, false
	}
	decimal := trimmed + strings.Repeat("0", int(shift))
	if negative {
		decimal = "-" + decimal
	}
	value, err := strconv.ParseInt(decimal, 10, 64)
	return value, err == nil
}
