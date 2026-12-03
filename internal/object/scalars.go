package object

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"
)

// maxExpandedStringBytes bounds allocation from text operations that amplify their input.
const maxExpandedStringBytes = 1 << 20

// installIntegerProtocol registers checked arithmetic, ordering and conversion.
//
// Implements: J-10@3/AC-11.
func (r *Runtime) installIntegerProtocol() {
	integer := r.classes["Integer"]
	for selector, operation := range map[string]func(*big.Int, *big.Int, *big.Int) *big.Int{
		"+": (*big.Int).Add, "-": (*big.Int).Sub, "*": (*big.Int).Mul,
	} {
		r.addNative(integer, selector, 1, func(a *Activation) (*Object, error) {
			right, ok := a.args[0].Integer()
			if !ok {
				return nil, fmt.Errorf("%w: %s requires an Integer", ErrType, selector)
			}
			left, _ := a.receiver.Integer()
			result := operation(new(big.Int), big.NewInt(left), big.NewInt(right))
			if !result.IsInt64() {
				return nil, fmt.Errorf("Integer overflow in %s", selector)
			}
			return r.Integer(result.Int64()), nil
		})
	}
	for _, selector := range []string{"//", `\\`} {
		r.addNative(integer, selector, 1, func(a *Activation) (*Object, error) {
			left, _ := a.receiver.Integer()
			right, ok := a.args[0].Integer()
			if !ok {
				return nil, fmt.Errorf("%w: %s requires an Integer", ErrType, selector)
			}
			if right == 0 {
				return nil, fmt.Errorf("Integer division by zero")
			}
			if left == math.MinInt64 && right == -1 && selector == "//" {
				return nil, fmt.Errorf("Integer overflow in //")
			}
			quotient, remainder := left/right, left%right
			if remainder != 0 && (remainder < 0) != (right < 0) {
				quotient--
				remainder += right
			}
			if selector == "//" {
				return r.Integer(quotient), nil
			}
			return r.Integer(remainder), nil
		})
	}
	r.addNative(integer, "asString", 0, func(a *Activation) (*Object, error) {
		value, _ := a.receiver.Integer()
		return r.String(strconv.FormatInt(value, 10)), nil
	})
}

// installScalarOrdering registers the standard ordering messages on a scalar class.
//
// Implements: J-10@3/AC-11, J-10@3/AC-12.
func (r *Runtime) installScalarOrdering(class string, compare func(*Object, *Object) (int, bool)) {
	for selector, matches := range map[string]func(int) bool{
		"<":  func(n int) bool { return n < 0 },
		"<=": func(n int) bool { return n <= 0 },
		">":  func(n int) bool { return n > 0 },
		">=": func(n int) bool { return n >= 0 },
	} {
		r.addNative(r.classes[class], selector, 1, func(a *Activation) (*Object, error) {
			order, ok := compare(a.receiver, a.args[0])
			if !ok {
				return nil, fmt.Errorf("%w: %s requires a %s", ErrType, selector, class)
			}
			return r.Boolean(matches(order)), nil
		})
	}
}

// installStringProtocol registers immutable text operations and decimal parsing.
//
// Implements: J-10@3/AC-12.
func (r *Runtime) installStringProtocol() {
	class := r.classes["String"]
	for selector, transform := range map[string]func(string) string{
		"trimBoth": strings.TrimSpace, "asUppercase": strings.ToUpper, "asLowercase": strings.ToLower,
	} {
		r.addNative(class, selector, 0, func(a *Activation) (*Object, error) {
			return r.String(transform(a.receiver.payload.(string))), nil
		})
	}
	r.addNative(class, "asInteger", 0, func(a *Activation) (*Object, error) {
		value, err := strconv.ParseInt(a.receiver.payload.(string), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("String asInteger requires a signed decimal Integer in the 64-bit range")
		}
		return r.Integer(value), nil
	})
	r.addNative(class, "size", 0, func(a *Activation) (*Object, error) {
		return r.Integer(int64(utf8.RuneCountInString(a.receiver.payload.(string)))), nil
	})
	r.addNative(class, "at:", 1, func(a *Activation) (*Object, error) {
		characters := []rune(a.receiver.payload.(string))
		index, err := collectionIndex(a.args[0], len(characters))
		if err != nil {
			return nil, err
		}
		return r.String(string(characters[index])), nil
	})
	r.addNative(class, "copyFrom:to:", 2, func(a *Activation) (*Object, error) {
		characters := []rune(a.receiver.payload.(string))
		start, startOK := a.args[0].Integer()
		stop, stopOK := a.args[1].Integer()
		if !startOK || !stopOK {
			return nil, fmt.Errorf("%w: String slice bounds must be Integers", ErrType)
		}
		if start < 1 || stop < start-1 || stop > int64(len(characters)) {
			return nil, fmt.Errorf("%w: %d to %d for size %d", ErrIndex, start, stop, len(characters))
		}
		return r.String(string(characters[start-1 : stop])), nil
	})
	for selector, operation := range map[string]func(string, string) (*Object, error){
		",": func(left, right string) (*Object, error) {
			if len(left) > maxExpandedStringBytes-len(right) {
				return nil, fmt.Errorf("concatenated String exceeds %d bytes", maxExpandedStringBytes)
			}
			return r.String(left + right), nil
		},
		"includesSubstring:": func(text, part string) (*Object, error) { return r.Boolean(strings.Contains(text, part)), nil },
		"findString:": func(text, part string) (*Object, error) {
			index := strings.Index(text, part)
			if index < 0 {
				return r.Integer(0), nil
			}
			return r.Integer(int64(utf8.RuneCountInString(text[:index])) + 1), nil
		},
		"splitOn:": func(text, delimiter string) (*Object, error) {
			result := r.OrderedCollection()
			sequence := result.payload.(*orderedCollection)
			for part := range strings.SplitSeq(text, delimiter) {
				sequence.elements = append(sequence.elements, r.String(part))
			}
			return result, nil
		},
	} {
		r.addNative(class, selector, 1, func(a *Activation) (*Object, error) {
			arg, ok := a.args[0].Text()
			if !ok {
				return nil, fmt.Errorf("%w: %s requires a String", ErrType, selector)
			}
			return operation(a.receiver.payload.(string), arg)
		})
	}
	r.addNative(class, "copyReplaceAll:with:", 2, func(a *Activation) (*Object, error) {
		search, searchOK := a.args[0].Text()
		replacement, replacementOK := a.args[1].Text()
		if !searchOK || !replacementOK {
			return nil, fmt.Errorf("%w: replacement requires two Strings", ErrType)
		}
		text := a.receiver.payload.(string)
		if growth := len(replacement) - len(search); growth > 0 {
			matches := strings.Count(text, search)
			if matches > 0 && (len(text) > maxExpandedStringBytes || matches > (maxExpandedStringBytes-len(text))/growth) {
				return nil, fmt.Errorf("expanded String exceeds %d bytes", maxExpandedStringBytes)
			}
		}
		return r.String(strings.ReplaceAll(text, search, replacement)), nil
	})
}
