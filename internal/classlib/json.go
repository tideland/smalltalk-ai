package classlib

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// jsonDecoding carries the runtime and resource limits for one JSON document.
//
// Implements: J-10@5/AC-16, J-11@5/AC-17, J-16@1/AC-06.
type jsonDecoding struct {
	ctx      context.Context
	rt       *object.Runtime
	maxDepth int
	consume  func() bool
}

// DecodeJSON parses one JSON document while charging each node to the caller.
//
// Implements: J-10@5/AC-16, J-11@5/AC-17, J-16@1/AC-06, J-16@13/AC-46.
func DecodeJSON(ctx context.Context, rt *object.Runtime, value *object.Object, maxBytes, maxDepth int, consume func() bool) (*object.Object, error) {
	return (&jsonDecoding{ctx: ctx, rt: rt, maxDepth: maxDepth, consume: consume}).decode(value, maxBytes)
}

// decode enforces document boundaries.
//
// Implements: J-16@1/AC-06.
func (d *jsonDecoding) decode(value *object.Object, maxBytes int) (*object.Object, error) {
	text, ok := value.Text()
	if !ok || !utf8.ValidString(text) || len(text) > maxBytes {
		return nil, fmt.Errorf("JSONDecoder decode: requires a UTF-8 String of at most %d bytes", maxBytes)
	}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	result, err := d.jsonValue(decoder, "$", 0)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("JSONDecoder decode: expected exactly one JSON document")
	}
	return d.rt.NewJSONDocument(result), nil
}

// jsonValue decodes a JSON value within the run's step, depth, and cancellation limits.
//
// Implements: J-10@5/AC-16, J-16@1/AC-06.
func (d *jsonDecoding) jsonValue(decoder *json.Decoder, path string, depth int) (*object.Object, error) {
	if err := d.ctx.Err(); err != nil {
		return nil, err
	}
	if depth >= d.maxDepth || !d.consume() {
		return nil, fmt.Errorf("JSONDecoder decode: %s exceeds the depth or execution step limit", path)
	}
	token, err := decoder.Token()
	if err == io.EOF {
		return nil, fmt.Errorf("JSONDecoder decode: unexpected end of document at %s", path)
	}
	if err != nil {
		return nil, fmt.Errorf("JSONDecoder decode: invalid value at %s (byte %d)", path, decoder.InputOffset()+1)
	}
	switch value := token.(type) {
	case nil:
		return d.rt.Nil(), nil
	case bool:
		return d.rt.Boolean(value), nil
	case string:
		return d.rt.String(value), nil
	case json.Number:
		number, ok := jsonInteger(string(value))
		if !ok {
			if !strings.ContainsAny(string(value), ".eE") {
				return d.rt.ParseInteger(string(value))
			}
			if n, err := value.Float64(); err == nil {
				return d.rt.Float(n), nil
			}
		}
		if !ok {
			return nil, fmt.Errorf("JSONDecoder decode: %s exceeds the numeric range", path)
		}
		return d.rt.Integer(number), nil
	case json.Delim:
		return d.jsonCollection(decoder, path, depth, value)
	default:
		return nil, fmt.Errorf("JSONDecoder decode: invalid value at %s", path)
	}
}

// jsonCollection converts objects and arrays to dictionaries and ordered collections.
//
// Implements: J-10@5/AC-16.
func (d *jsonDecoding) jsonCollection(decoder *json.Decoder, path string, depth int, open json.Delim) (*object.Object, error) {
	var result *object.Object
	var close json.Delim
	switch open {
	case '{':
		result, close = d.rt.Dictionary(), '}'
	case '[':
		result, close = d.rt.OrderedCollection(), ']'
	default:
		return nil, fmt.Errorf("JSONDecoder decode: invalid collection at %s", path)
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
				return nil, fmt.Errorf("JSONDecoder decode: invalid object key at %s", path)
			}
			childPath = path + "[" + strconv.Quote(key) + "]"
			if keys[key] {
				return nil, fmt.Errorf("JSONDecoder decode: duplicate object key at %s", childPath)
			}
			keys[key] = true
		}
		child, err := d.jsonValue(decoder, childPath, depth+1)
		if err != nil {
			return nil, err
		}
		if open == '{' {
			_, err = d.rt.SendContext(d.ctx, result, "at:put:", d.rt.String(key), child)
		} else {
			_, err = d.rt.SendContext(d.ctx, result, "add:", child)
		}
		if err != nil {
			return nil, err
		}
	}
	if end, err := decoder.Token(); err != nil || end != close {
		return nil, fmt.Errorf("JSONDecoder decode: invalid collection ending at %s", path)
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
