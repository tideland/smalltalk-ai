package object

import (
	"fmt"
	"math"
	"math/big"
)

// installNumber attaches the shared protocol after allocating the historical kernel identities.
//
// Implements: J-16@12/AC-42, J-16@12/AC-43.
func (r *Runtime) installNumber(root *Class) {
	c := r.newClass("Number", root, true)
	c.abstract = true
	for _, name := range []string{"Integer", "Decimal", "Float"} {
		r.classes[name].superclass = c
	}
	r.addNative(c, "squared", 0, func(a *Activation) (*Object, error) {
		return r.SendContext(a.Context(), a.receiver, "*", a.receiver)
	})
	r.addNative(c, "raisedToInteger:", 1, r.numberPower)
	r.addNative(c, "sqrt", 0, func(a *Activation) (*Object, error) {
		if d, ok := a.receiver.payload.(decimal); ok {
			return r.decimalRoot(d)
		}
		if n, ok := a.receiver.ExactInteger(); ok && n.Sign() >= 0 {
			// Taking the root first avoids overflowing binary64 when the root still fits.
			x, _ := new(big.Float).SetPrec(53).Sqrt(new(big.Float).SetInt(n)).Float64()
			return r.Float(x), nil
		}
		return r.Float(math.Sqrt(numberFloat(a.receiver))), nil
	})
	r.addNative(c, "asFloat", 0, func(a *Activation) (*Object, error) { return r.Float(numberFloat(a.receiver)), nil })
	for sel, fn := range map[string]func(float64) float64{
		"sin": math.Sin, "cos": math.Cos, "tan": math.Tan,
		"arcSin": math.Asin, "arcCos": math.Acos, "arcTan": math.Atan,
		"sinh": math.Sinh, "cosh": math.Cosh, "tanh": math.Tanh,
		"ln": math.Log, "log": math.Log10, "log2": math.Log2, "exp": math.Exp,
		"degreesToRadians": func(x float64) float64 { return x * math.Pi / 180 },
		"radiansToDegrees": func(x float64) float64 { return x * 180 / math.Pi },
	} {
		r.addNative(c, sel, 0, func(a *Activation) (*Object, error) { return r.Float(fn(numberFloat(a.receiver))), nil })
	}
	for _, sel := range []string{"abs", "negated", "isZero", "isNegative", "isPositive"} {
		r.addNative(c, sel, 0, func(a *Activation) (*Object, error) {
			if x, ok := a.receiver.payload.(float64); ok {
				switch sel {
				case "abs":
					return r.Float(math.Abs(x)), nil
				case "negated":
					return r.Float(-x), nil
				case "isZero":
					return r.Boolean(x == 0), nil
				case "isNegative":
					return r.Boolean(x < 0), nil
				default:
					return r.Boolean(x > 0), nil
				}
			}
			d, _ := asDecimal(a.receiver)
			n := d.coefficient
			switch sel {
			case "isZero":
				return r.Boolean(n.Sign() == 0), nil
			case "isNegative":
				return r.Boolean(n.Sign() < 0), nil
			case "isPositive":
				return r.Boolean(n.Sign() > 0), nil
			case "abs":
				n = new(big.Int).Abs(n)
			case "negated":
				n = new(big.Int).Neg(n)
			}
			if _, ok := a.receiver.payload.(decimal); ok {
				return r.newDecimal(n, d.scale)
			}
			return r.ExactInteger(n)
		})
	}
}

// numberFloat converts a numeric receiver for explicitly floating operations only.
//
// Implements: J-16@12/AC-43.
func numberFloat(o *Object) float64 {
	if d, ok := o.payload.(decimal); ok {
		x, _ := new(big.Rat).SetFrac(d.coefficient, scaled(big.NewInt(1), d.scale)).Float64()
		return x
	}
	x, _ := floating(o)
	return x
}

// numberPower uses bounded exponentiation by squaring for exact receivers.
//
// Implements: J-16@12/AC-43, J-16@14/AC-48.
func (r *Runtime) numberPower(a *Activation) (*Object, error) {
	n, ok := a.args[0].ExactInteger()
	if !ok {
		return nil, fmt.Errorf("%w: raisedToInteger: requires an Integer exponent", ErrType)
	}
	base := a.receiver
	if x, ok := base.payload.(float64); ok {
		exponent, _ := n.Float64()
		value := math.Pow(math.Abs(x), exponent)
		if math.Signbit(x) && n.Bit(0) == 1 {
			value = -value
		}
		return r.Float(value), nil
	}
	if n.Sign() < 0 {
		return nil, fmt.Errorf("negative powers require a Float receiver")
	}
	if n.Sign() == 0 || n.Cmp(big.NewInt(maxNumericBits)) > 0 {
		if n.Sign() != 0 {
			// Only zero and units at scale zero can fit at this exponent.
			d, valid := asDecimal(base)
			if !valid || d.scale != 0 || d.coefficient.BitLen() > 1 {
				return nil, fmt.Errorf("power exceeds the numeric size or scale limit")
			}
			if d.coefficient.Sign() == 0 || n.Bit(0) == 1 {
				return base, nil
			}
		}
		if _, ok := base.payload.(decimal); ok {
			return r.newDecimal(big.NewInt(1), 0)
		}
		return r.Integer(1), nil
	}
	result := base
	for i := n.BitLen() - 2; i >= 0; i-- {
		var err error
		result, err = r.SendContext(a.Context(), result, "*", result)
		if err != nil {
			return nil, err
		}
		if n.Bit(i) == 1 {
			result, err = r.SendContext(a.Context(), result, "*", base)
			if err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

// decimalRoot computes a scaled integer square root without passing through Float.
//
// Implements: J-16@12/AC-43.
func (r *Runtime) decimalRoot(d decimal) (*Object, error) {
	if d.coefficient.Sign() < 0 {
		return nil, fmt.Errorf("negative Decimal has no real square root")
	}
	scale := max(16, d.scale)
	radicand := scaled(d.coefficient, 2*scale-d.scale)
	root := new(big.Int).Sqrt(radicand)
	remainder := new(big.Int).Sub(radicand, new(big.Int).Mul(root, root))
	if remainder.Sign() == 0 {
		return r.newDecimal(root.Quo(root, scaled(big.NewInt(1), scale-d.scale)), d.scale)
	}
	// The midpoint squared is root² + root + 1/4. An integer radicand cannot tie.
	if remainder.Cmp(root) > 0 {
		root.Add(root, big.NewInt(1))
	}
	return r.newDecimal(root, scale)
}
