package object

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
)

var numericFloat = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)
var identifierText = regexp.MustCompile(`^\pL[\pL\p{Nd}_]*$`)

// installConversions extends the public scalar protocol without changing arithmetic dispatch.
//
// Implements: J-18@1/AC-01, J-18@1/AC-02, J-18@1/AC-03, J-18@1/AC-10, J-18@1/AC-11.
func (r *Runtime) installConversions(root *Class) {
	r.addNative(root, "className", 0, func(a *Activation) (*Object, error) { return r.String(a.receiver.class.name), nil })
	r.addNative(r.classes["DateTime"], "localShortString", 0, func(a *Activation) (*Object, error) {
		t, err := time.Parse(time.RFC3339Nano, string(a.receiver.payload.(temporal)))
		if err != nil {
			return nil, err
		}
		return r.String(t.Local().Format("06-01-02 15:04:05")), nil
	})
	s, n := r.classes["String"], r.classes["Number"]
	r.addNative(s, "isIdentifier", 0, func(a *Activation) (*Object, error) {
		return r.Boolean(identifierText.MatchString(a.receiver.payload.(string))), nil
	})
	r.addNative(s, "asSymbol", 0, func(a *Activation) (*Object, error) {
		text := a.receiver.payload.(string)
		if !identifierText.MatchString(text) || len(text) > 128 {
			return nil, fmt.Errorf("expected a short identifier")
		}
		return r.Symbol(text), nil
	})
	r.addNative(s, "asFloat", 0, func(a *Activation) (*Object, error) {
		text := a.receiver.payload.(string)
		if len(text) > maxNumericBits/3+2 || !numericFloat.MatchString(text) {
			return nil, fmt.Errorf("expected decimal Float text")
		}
		return r.FloatClass("fromString:", a.receiver)
	})
	r.addNative(s, "asFraction", 0, func(a *Activation) (*Object, error) {
		text := a.receiver.payload.(string)
		if strings.Contains(text, "/") {
			return r.ParseFraction(text)
		}
		d, err := r.DecimalFromString(text)
		if err != nil {
			return nil, err
		}
		return r.fraction(rational(d))
	})
	for _, c := range []*Class{s, n} {
		r.addNative(c, "asDecimal", 0, r.convertDecimal)
		r.addNative(c, "asDecimal:rounding:", 2, r.convertDecimal)
	}
	for _, sel := range []string{"asInteger", "truncated", "rounded", "floor", "ceiling"} {
		r.addNative(n, sel, 0, func(a *Activation) (*Object, error) {
			q := rational(a.receiver)
			if q == nil {
				return nil, fmt.Errorf("expected a finite number")
			}
			mode := sel
			switch sel {
			case "asInteger", "truncated":
				mode = "down"
			case "rounded":
				mode = "halfUp"
			}
			v, err := roundedQuotient(q.Num(), q.Denom(), mode)
			if err != nil {
				return nil, err
			}
			return r.ExactInteger(v)
		})
	}
}

// convertDecimal uses the reduced denominator to determine whether a bounded exact scale exists.
//
// Implements: J-18@1/AC-03.
func (r *Runtime) convertDecimal(a *Activation) (*Object, error) {
	value := a.receiver
	if text, ok := value.Text(); ok {
		var err error
		if strings.Contains(text, "/") {
			value, err = r.ParseFraction(text)
		} else {
			value, err = r.DecimalFromString(text)
		}
		if err != nil {
			return nil, err
		}
	}
	if len(a.args) == 0 {
		if _, ok := value.payload.(decimal); ok {
			return value, nil
		}
		if _, ok := value.ExactInteger(); ok {
			return r.DecimalFromInteger(value)
		}
	}
	q := rational(value)
	if q == nil {
		return nil, fmt.Errorf("Decimal requires a finite number")
	}
	if len(a.args) > 0 {
		return r.decimalDivision(decimal{q.Num(), 0}, decimal{q.Denom(), 0}, a.args[0], a.args[1])
	}
	// A reduced ratio terminates precisely when its denominator divides a power of ten.
	// For a product of twos and fives neither exponent exceeds floor(log2(denominator)).
	scale := min(maxDecimalScale, q.Denom().BitLen()-1)
	factor, rem := new(big.Int).QuoRem(scaled(big.NewInt(1), scale), q.Denom(), new(big.Int))
	if rem.Sign() != 0 {
		return nil, fmt.Errorf("no exact Decimal within scale limit, use asDecimal:rounding:")
	}
	d := decimal{factor, scale}.normalized()
	return r.newDecimal(new(big.Int).Mul(q.Num(), d.coefficient), d.scale)
}
