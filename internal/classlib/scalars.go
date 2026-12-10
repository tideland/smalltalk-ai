package classlib

import (
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// maxExpandedStringBytes bounds allocation from text operations that amplify their input.
const maxExpandedStringBytes = 1 << 20

// installIntegerProtocol registers exact arithmetic and conversion for both integer representations.
func installIntegerProtocol(r *object.Runtime) {
	for _, selector := range []string{"+", "-", "*", "//", `\\`} {
		r.InstallLibraryMethod("Integer", selector, 1, func(a *object.Activation) (*object.Object, error) {
			argument, _ := a.Argument(0)
			left, smallLeft := a.Self().Integer()
			right, smallRight := argument.Integer()
			if smallLeft && smallRight {
				if result, ok := smallIntegerOperation(selector, left, right); ok {
					return r.Integer(result), nil
				}
			}
			x, _ := a.Self().ExactInteger()
			y, ok := argument.ExactInteger()
			if !ok {
				if argument.Class().Name() == "Decimal" && (selector == "+" || selector == "-" || selector == "*") {
					decimal, err := r.DecimalFromInteger(a.Self())
					if err != nil {
						return nil, err
					}
					return r.SendContext(a.Context(), decimal, selector, argument)
				}
				return nil, fmt.Errorf("%w: %s requires an Integer", object.ErrType, selector)
			}
			result := new(big.Int)
			switch selector {
			case "+":
				result.Add(x, y)
			case "-":
				result.Sub(x, y)
			case "*":
				result.Mul(x, y)
			default:
				if y.Sign() == 0 {
					return nil, fmt.Errorf("Integer division by zero")
				}
				remainder := new(big.Int)
				result.QuoRem(x, y, remainder)
				if remainder.Sign() != 0 && remainder.Sign() != y.Sign() {
					result.Sub(result, big.NewInt(1))
					remainder.Add(remainder, y)
				}
				if selector != "//" {
					result = remainder
				}
			}
			return r.ExactInteger(result)
		})
	}
	for _, selector := range []string{"asString", "abs", "negated", "isZero", "isPositive", "isNegative"} {
		r.InstallLibraryMethod("Integer", selector, 0, func(a *object.Activation) (*object.Object, error) {
			value, _ := a.Self().ExactInteger()
			switch selector {
			case "asString":
				return r.String(value.Text(10)), nil
			case "abs":
				return r.ExactInteger(value.Abs(value))
			case "negated":
				return r.ExactInteger(value.Neg(value))
			case "isZero":
				return r.Boolean(value.Sign() == 0), nil
			case "isPositive":
				return r.Boolean(value.Sign() > 0), nil
			default:
				return r.Boolean(value.Sign() < 0), nil
			}
		})
	}
}

// smallIntegerOperation computes a result without allocating when it fits in int64.
func smallIntegerOperation(selector string, x, y int64) (int64, bool) {
	switch selector {
	case "+":
		result := x + y
		return result, (x^result)&(y^result) >= 0
	case "-":
		result := x - y
		return result, (x^y)&(x^result) >= 0
	case "*":
		result := x * y
		if x == 0 || y == 0 {
			return 0, true
		}
		return result, !(x == -1 && y == math.MinInt64) && result/x == y
	default:
		if y == 0 || x == math.MinInt64 && y == -1 {
			return 0, false
		}
		q, rem := x/y, x%y
		if rem != 0 && (rem < 0) != (y < 0) {
			q--
			rem += y
		}
		if selector == "//" {
			return q, true
		}
		return rem, true
	}
}

// installScalarOrdering registers the standard ordering messages on a scalar class.
//
// Implements: J-10@3/AC-11, J-10@3/AC-12.
func installScalarOrdering(r *object.Runtime, class string, compare func(*object.Object, *object.Object) (int, bool)) {
	for selector, matches := range map[string]func(int) bool{
		"<":  func(n int) bool { return n < 0 },
		"<=": func(n int) bool { return n <= 0 },
		">":  func(n int) bool { return n > 0 },
		">=": func(n int) bool { return n >= 0 },
	} {
		r.InstallLibraryMethod(class, selector, 1, func(a *object.Activation) (*object.Object, error) {
			argument, _ := a.Argument(0)
			order, ok := compare(a.Self(), argument)
			if !ok {
				return nil, fmt.Errorf("%w: %s requires a %s", object.ErrType, selector, class)
			}
			return r.Boolean(matches(order)), nil
		})
	}
}

// installStringProtocol registers immutable text operations and decimal parsing.
//
// Implements: J-10@3/AC-12.
func installStringProtocol(r *object.Runtime) {
	for selector, transform := range map[string]func(string) string{
		"trimBoth": strings.TrimSpace, "asUppercase": strings.ToUpper, "asLowercase": strings.ToLower,
	} {
		r.InstallLibraryMethod("String", selector, 0, func(a *object.Activation) (*object.Object, error) {
			return r.String(transform(stringValue(a.Self()))), nil
		})
	}
	r.InstallLibraryMethod("String", "asInteger", 0, func(a *object.Activation) (*object.Object, error) {
		return r.ParseInteger(stringValue(a.Self()))
	})
	r.InstallLibraryMethod("String", "size", 0, func(a *object.Activation) (*object.Object, error) {
		return r.Integer(int64(utf8.RuneCountInString(stringValue(a.Self())))), nil
	})
	r.InstallLibraryMethod("String", "at:", 1, func(a *object.Activation) (*object.Object, error) {
		characters := []rune(stringValue(a.Self()))
		argument, _ := a.Argument(0)
		position, ok := argument.Integer()
		if !ok {
			return nil, fmt.Errorf("%w: index must be an Integer", object.ErrType)
		}
		if position < 1 || position > int64(len(characters)) {
			return nil, fmt.Errorf("%w: %d for size %d", object.ErrIndex, position, len(characters))
		}
		index := int(position - 1)
		return r.String(string(characters[index])), nil
	})
	r.InstallLibraryMethod("String", "copyFrom:to:", 2, func(a *object.Activation) (*object.Object, error) {
		characters := []rune(stringValue(a.Self()))
		startArg, _ := a.Argument(0)
		stopArg, _ := a.Argument(1)
		start, startOK := startArg.Integer()
		stop, stopOK := stopArg.Integer()
		if !startOK || !stopOK {
			return nil, fmt.Errorf("%w: String slice bounds must be Integers", object.ErrType)
		}
		if start < 1 || stop < start-1 || stop > int64(len(characters)) {
			return nil, fmt.Errorf("%w: %d to %d for size %d", object.ErrIndex, start, stop, len(characters))
		}
		return r.String(string(characters[start-1 : stop])), nil
	})
	for selector, operation := range map[string]func(string, string) (*object.Object, error){
		",": func(left, right string) (*object.Object, error) {
			if len(left) > maxExpandedStringBytes-len(right) {
				return nil, fmt.Errorf("concatenated String exceeds %d bytes", maxExpandedStringBytes)
			}
			return r.String(left + right), nil
		},
		"includesSubstring:": func(text, part string) (*object.Object, error) { return r.Boolean(strings.Contains(text, part)), nil },
		"findString:": func(text, part string) (*object.Object, error) {
			index := strings.Index(text, part)
			if index < 0 {
				return r.Integer(0), nil
			}
			return r.Integer(int64(utf8.RuneCountInString(text[:index])) + 1), nil
		},
		"splitOn:": func(text, delimiter string) (*object.Object, error) {
			result := r.OrderedCollection()
			for part := range strings.SplitSeq(text, delimiter) {
				if _, err := r.Send(result, "add:", r.String(part)); err != nil {
					return nil, err
				}
			}
			return result, nil
		},
	} {
		r.InstallLibraryMethod("String", selector, 1, func(a *object.Activation) (*object.Object, error) {
			argument, _ := a.Argument(0)
			arg, ok := argument.Text()
			if !ok {
				return nil, fmt.Errorf("%w: %s requires a String", object.ErrType, selector)
			}
			return operation(stringValue(a.Self()), arg)
		})
	}
	r.InstallLibraryMethod("String", "copyReplaceAll:with:", 2, func(a *object.Activation) (*object.Object, error) {
		searchArg, _ := a.Argument(0)
		replacementArg, _ := a.Argument(1)
		search, searchOK := searchArg.Text()
		replacement, replacementOK := replacementArg.Text()
		if !searchOK || !replacementOK {
			return nil, fmt.Errorf("%w: replacement requires two Strings", object.ErrType)
		}
		text := stringValue(a.Self())
		if growth := len(replacement) - len(search); growth > 0 {
			matches := strings.Count(text, search)
			if matches > 0 && (len(text) > maxExpandedStringBytes || matches > (maxExpandedStringBytes-len(text))/growth) {
				return nil, fmt.Errorf("expanded String exceeds %d bytes", maxExpandedStringBytes)
			}
		}
		return r.String(strings.ReplaceAll(text, search, replacement)), nil
	})
}

// stringValue reads the payload of a receiver dispatched through the String protocol.
//
// Implements: J-10@3/AC-12, J-11@5/AC-17.
func stringValue(value *object.Object) string {
	text, _ := value.Text()
	return text
}
