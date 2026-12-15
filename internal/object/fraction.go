package object

import (
	"fmt"
	"math/big"
	"strings"
)

// rational returns a read-only exact view of a finite number.
//
// Implements: J-16@14/AC-48.
func rational(o *Object) *big.Rat {
	switch v := o.payload.(type) {
	case *big.Rat:
		return v
	case float64:
		return new(big.Rat).SetFloat64(v)
	case decimal:
		return new(big.Rat).SetFrac(v.coefficient, scaled(big.NewInt(1), v.scale))
	}
	if n, ok := o.ExactInteger(); ok {
		return new(big.Rat).SetInt(n)
	}
	return nil
}

// fraction owns a fresh reduced result and collapses whole numbers.
//
// Implements: J-16@14/AC-48.
func (r *Runtime) fraction(q *big.Rat) (*Object, error) {
	if q.IsInt() {
		return r.ExactInteger(q.Num())
	}
	if q.Num().BitLen() > maxNumericBits || q.Denom().BitLen() > maxNumericBits {
		return nil, fmt.Errorf("Fraction exceeds the numeric size limit")
	}
	return r.newObject(r.classes["Fraction"], q), nil
}

// parseRatio parses two bounded decimal integers without accepting other radices.
//
// Implements: J-16@14/AC-48, J-16@14/AC-50.
func parseRatio(text string) (*big.Rat, error) {
	a, b, ok := strings.Cut(text, "/")
	if !ok {
		return nil, fmt.Errorf("expected numerator/denominator")
	}
	n, err := parseCoefficient(a)
	if err != nil {
		return nil, err
	}
	d, err := parseCoefficient(b)
	if err != nil {
		return nil, err
	}
	if d.Sign() == 0 {
		return nil, fmt.Errorf("division by zero")
	}
	return new(big.Rat).SetFrac(n, d), nil
}

// ParseFraction constructs a normalized number from a signed ratio.
//
// Implements: J-16@14/AC-50.
func (r *Runtime) ParseFraction(text string) (*Object, error) {
	q, err := parseRatio(text)
	if err != nil {
		return nil, err
	}
	return r.fraction(q)
}

// installFraction adds exact quotients and the rational number protocol.
//
// Implements: J-16@14/AC-48, J-16@14/AC-49.
func (r *Runtime) installFraction() {
	c := r.newClass("Fraction", r.classes["Number"], true)
	for _, class := range []*Class{c, r.classes["Integer"], r.classes["Decimal"]} {
		r.addNative(class, "/", 1, func(a *Activation) (*Object, error) { return r.ratioBinary(a.receiver, "/", a.args[0]) })
		for _, sel := range []string{"numerator", "denominator", "reciprocal", "asFraction"} {
			r.addNative(class, sel, 0, func(a *Activation) (*Object, error) {
				q := rational(a.receiver)
				switch sel {
				case "numerator":
					return r.ExactInteger(q.Num())
				case "denominator":
					return r.ExactInteger(q.Denom())
				case "reciprocal":
					if q.Sign() == 0 {
						return nil, fmt.Errorf("division by zero")
					}
					return r.fraction(new(big.Rat).Inv(q))
				default:
					return r.fraction(q)
				}
			})
		}
	}
	for _, sel := range []string{"+", "-", "*", "//", "=", "~=", "<", "<=", ">", ">="} {
		r.addNative(c, sel, 1, func(a *Activation) (*Object, error) { return r.ratioBinary(a.receiver, sel, a.args[0]) })
	}
	for _, sel := range []string{"asString", "printString", "abs", "negated", "isZero", "isNegative", "isPositive", "truncated", "floor", "ceiling", "rounded"} {
		r.addNative(c, sel, 0, func(a *Activation) (*Object, error) {
			q := a.receiver.payload.(*big.Rat)
			switch sel {
			case "asString", "printString":
				return r.String(q.RatString()), nil
			case "abs":
				return r.fraction(new(big.Rat).Abs(q))
			case "negated":
				return r.fraction(new(big.Rat).Neg(q))
			case "isZero":
				return r.Boolean(false), nil
			case "isNegative":
				return r.Boolean(q.Sign() < 0), nil
			case "isPositive":
				return r.Boolean(q.Sign() > 0), nil
			}
			mode := map[string]string{"truncated": "down", "floor": "floor", "ceiling": "ceiling", "rounded": "halfUp"}[sel]
			n, err := roundedQuotient(q.Num(), q.Denom(), mode)
			if err != nil {
				return nil, err
			}
			return r.ExactInteger(n)
		})
	}
}

// ratioBinary evaluates exact arithmetic in fresh storage and promotes mixed Float operations.
//
// Implements: J-16@14/AC-48, J-16@14/AC-49.
func (r *Runtime) ratioBinary(left *Object, sel string, right *Object) (*Object, error) {
	if left.class == r.classes["Float"] || right.class == r.classes["Float"] {
		return r.floatBinary(left, sel, right)
	}
	a, b := rational(left), rational(right)
	if a == nil || b == nil {
		if sel == "=" || sel == "~=" {
			return r.Boolean(sel == "~="), nil
		}
		return nil, fmt.Errorf("%w: %s requires numbers", ErrType, sel)
	}
	q := new(big.Rat)
	switch sel {
	case "+":
		q.Add(a, b)
	case "-":
		q.Sub(a, b)
	case "*":
		q.Mul(a, b)
	case "/", "//":
		if b.Sign() == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		q.Quo(a, b)
		if sel == "//" {
			n, err := roundedQuotient(q.Num(), q.Denom(), "floor")
			if err != nil {
				return nil, err
			}
			return r.ExactInteger(n)
		}
	default:
		cmp := a.Cmp(b)
		return r.Boolean(map[string]bool{"=": cmp == 0, "~=": cmp != 0, "<": cmp < 0, "<=": cmp <= 0, ">": cmp > 0, ">=": cmp >= 0}[sel]), nil
	}
	return r.fraction(q)
}
