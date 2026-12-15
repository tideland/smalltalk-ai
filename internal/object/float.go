package object

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Float creates an immutable binary64 value.
//
// Implements: J-16@1/AC-02.
func (r *Runtime) Float(x float64) *Object { return r.newObject(r.classes["Float"], x) }

// FloatClass evaluates a Float constructor or numeric constant.
//
// Implements: J-16@1/AC-02.
func (r *Runtime) FloatClass(sel string, args ...*Object) (*Object, error) {
	if len(args) != strings.Count(sel, ":") {
		return nil, ErrArity
	}
	for _, arg := range args {
		if err := r.checkObject(arg); err != nil {
			return nil, err
		}
	}
	if x, ok := map[string]float64{"pi": math.Pi,
		"halfPi":                     math.Pi / 2,
		"twoPi":                      2 * math.Pi,
		"threePi":                    3 * math.Pi,
		"e":                          math.E,
		"zero":                       0,
		"one":                        1,
		"negativeZero":               math.Copysign(0, -1),
		"infinity":                   math.Inf(1),
		"negativeInfinity":           math.Inf(-1),
		"nan":                        math.NaN(),
		"machineEpsilon":             0x1p-52,
		"defaultComparisonPrecision": 0.0001}[sel]; ok {
		return r.Float(x), nil
	}
	if x, ok := map[string]int64{"precision": 53,
		"radix":           2,
		"emin":            -1022,
		"emax":            1023,
		"maxExactInteger": 1 << 53}[sel]; ok {
		return r.Integer(x), nil
	}
	switch sel {
	case "denormalized", "isAbstract":
		return r.Boolean(true), nil
	case "readFrom:", "fromString:":
		text, ok := args[0].Text()
		text = strings.TrimSpace(text)
		if ok {
			v, err := strconv.ParseFloat(text, 64)
			if err == nil {
				return r.Float(v), nil
			}
		}
	case "fromIEEE32Bit:", "fromIEEE64Bit:", "fromIEEE64BitWord:":
		n, ok := args[0].ExactInteger()
		if ok && n.IsUint64() {
			if sel != "fromIEEE32Bit:" {
				return r.Float(math.Float64frombits(n.Uint64())), nil
			}
			if n.BitLen() <= 32 {
				return r.Float(float64(math.Float32frombits(uint32(n.Uint64())))), nil
			}
		}
	}
	return nil, fmt.Errorf("invalid Float %s", sel)
}

// floating converts integers for mixed arithmetic.
//
// Implements: J-16@1/AC-02, J-16@14/AC-48.
func floating(o *Object) (float64, bool) {
	if _, ok := o.payload.(decimal); ok {
		return numberFloat(o), true
	}
	if q, ok := o.payload.(*big.Rat); ok {
		x, _ := q.Float64()
		return x, true
	}
	if n, ok := o.ExactInteger(); ok {
		x, _ := n.Float64()
		return x, true
	}
	x, ok := o.payload.(float64)
	return x, ok
}

// floatText preserves the distinction between integer and floating literals.
//
// Implements: J-16@1/AC-02.
func floatText(x float64) string {
	s := strconv.FormatFloat(x, 'g', -1, 64)
	if !strings.ContainsAny(s, ".e") && !math.IsInf(x, 0) && !math.IsNaN(x) {
		s += ".0"
	}
	return s
}

// installFloat binds numeric messages and conversions to the kernel.
//
// Implements: J-16@1/AC-02, J-16@12/AC-43, J-16@14/AC-49.
func (r *Runtime) installFloat(root *Class) {
	c := r.newClass("Float", root, true)
	r.addNative(c, "reciprocal", 0, func(a *Activation) (*Object, error) { return r.floatBinary(r.Float(1), "/", a.receiver) })
	for _, sel := range []string{"adaptToInteger:andSend:", "adaptToInteger:andCompare:", "adaptToFraction:andSend:", "adaptToFraction:andCompare:"} {
		r.addNative(c, sel, 2, func(a *Activation) (*Object, error) {
			return r.floatAdapter(a, strings.HasPrefix(sel, "adaptToFraction"))
		})
	}
	r.addNative(c, "printStringBase:", 1, func(a *Activation) (*Object, error) {
		base, _ := a.args[0].Integer()
		s, err := a.receiver.FloatDigits(base, 0, false)
		if err != nil {
			return nil, err
		}
		return r.String(s), nil
	})
	for _, sel := range []string{"at:put:", "basicAt:put:"} {
		r.addNative(c, sel, 2, func(a *Activation) (*Object, error) {
			index, _ := a.args[0].Integer()
			word, ok := a.args[1].Integer()
			if index < 1 || index > 2 || !ok || word < 0 || word > math.MaxUint32 {
				return nil, fmt.Errorf("expected word index 1 or 2 and a 32-bit unsigned integer")
			}
			shift := (2 - index) * 32
			bits := math.Float64bits(a.receiver.payload.(float64))
			return r.Float(math.Float64frombits(bits&^(uint64(math.MaxUint32)<<shift) | uint64(word)<<shift)), nil
		})
	}
	r.addNative(c, "veryDeepCopyWith:", 1, func(a *Activation) (*Object, error) { return a.receiver, nil })
	for sel, fn := range map[string]func(float64) float64{

		"integerPart":  math.Trunc,
		"fractionPart": func(x float64) float64 { _, f := math.Modf(x); return f },
		"successor":    func(x float64) float64 { return math.Nextafter(x, math.Inf(1)) },
		"predecessor":  func(x float64) float64 { return math.Nextafter(x, math.Inf(-1)) },
	} {
		r.addNative(c, sel, 0, func(a *Activation) (*Object, error) { return r.Float(fn(a.receiver.payload.(float64))), nil })
	}
	for _, sel := range strings.Fields("asString printString isFloat isFinite isInfinite isNaN isPowerOfTwo isLiteral isSelfEvaluating negative positive strictlyPositive sign signBit significand exponent significandAsInteger asIEEE64BitWord asIEEE32BitWord rounded truncated ceiling floor asInteger deepCopy shallowCopy copy asTrueFraction asFraction asApproximateFraction asMinimalDecimalFraction asScaledDecimal hash reciprocalLogBase2") {
		r.addNative(c, sel, 0, func(a *Activation) (*Object, error) { return r.floatUnary(a.receiver, sel) })
	}
	for _, sel := range strings.Fields("+ - * / // < <= > >= = ~= raisedTo: timesTwoPower: arcTan: log: floorLog: reciprocalFloorLog: min: max: at: basicAt: literalEqual: closeTo: printShowingDecimalPlaces: asScaledDecimal: asApproximateFractionAtOrder:") {
		r.addNative(c, sel, 1, func(a *Activation) (*Object, error) { return r.floatBinary(a.receiver, sel, a.args[0]) })
	}
}

// floatUnary computes predicates, decomposition, printing and exact conversions.
//
// Implements: J-16@1/AC-02.
func (r *Runtime) floatUnary(o *Object, sel string) (*Object, error) {
	x := o.payload.(float64)
	bits := math.Float64bits(x)
	finite := !math.IsNaN(x) && !math.IsInf(x, 0)
	exp := math.Ilogb(x)
	if x == 0 {
		exp = -1
	} else if !finite {
		exp = 1024
	}
	switch sel {
	case "asString", "printString":
		return r.String(floatText(x)), nil
	case "copy", "shallowCopy", "deepCopy":
		return o, nil
	case "isLiteral", "isFloat", "isSelfEvaluating":
		return r.Boolean(true), nil
	case "isFinite":
		return r.Boolean(finite), nil
	case "isInfinite":
		return r.Boolean(math.IsInf(x, 0)), nil
	case "isNaN":
		return r.Boolean(math.IsNaN(x)), nil
	case "isPowerOfTwo":
		return r.Boolean(false), nil
	case "negative":
		return r.Boolean(math.Signbit(x)), nil
	case "positive":
		return r.Boolean(x >= 0), nil
	case "strictlyPositive":
		return r.Boolean(x > 0), nil
	case "signBit":
		return r.Integer(int64(bits >> 63)), nil
	case "sign":
		if x == 0 {
			return r.Integer(0), nil
		}
		return r.Integer(int64(math.Copysign(1, x))), nil
	case "exponent":
		return r.Integer(int64(exp)), nil
	case "significand":
		return r.Float(math.Ldexp(x, -exp)), nil
	case "significandAsInteger":
		if !finite {
			return r.Integer(int64(bits & ((1 << 52) - 1))), nil
		}
		return r.Integer(int64(math.Ldexp(math.Abs(x), 52-max(exp, -1022)))), nil
	case "asIEEE64BitWord":
		return r.ExactInteger(new(big.Int).SetUint64(bits))
	case "asIEEE32BitWord":
		return r.Integer(int64(math.Float32bits(float32(x)))), nil
	case "hash":
		if finite && math.Trunc(x) == x {
			return r.floatUnary(o, "truncated")
		}
		return r.Integer(int64(((bits>>32)&0xffff00 + bits&0xffff00) >> 8)), nil
	case "reciprocalLogBase2":
		return r.Float(1 / math.Log2(x)), nil
	}
	if !finite {
		return nil, fmt.Errorf("%s requires a finite Float", sel)
	}
	switch sel {
	case "asScaledDecimal":
		return r.DecimalFromString(strconv.FormatFloat(x, 'f', 14, 64))
	case "asTrueFraction", "asFraction", "asMinimalDecimalFraction", "asApproximateFraction":
		return r.floatFraction(x, sel, 0)
	case "rounded":
		x = math.Round(x)
	case "ceiling":
		x = math.Ceil(x)
	case "floor":
		x = math.Floor(x)
	}
	n, _ := big.NewFloat(x).Int(nil)
	return r.ExactInteger(n)
}

// floatFraction returns numerator and denominator using exact or continued fractions.
//
// Implements: J-16@1/AC-02, J-16@14/AC-49.
func (r *Runtime) floatFraction(x float64, sel string, order int64) (*Object, error) {
	q := new(big.Rat).SetFloat64(x)
	if q == nil || order < 0 || order > 1024 {
		return nil, fmt.Errorf("invalid fraction conversion")
	}
	if sel == "asMinimalDecimalFraction" {
		q.SetString(strconv.FormatFloat(x, 'f', -1, 64))
	}
	if strings.HasPrefix(sel, "asApproximate") {
		if order == 0 {
			order = 1024
		}
		var terms []*big.Int
		prev, den := big.NewInt(0), big.NewInt(1)
		for i := int64(0); i <= order; i++ {
			n, m := new(big.Int).QuoRem(q.Num(), q.Denom(), new(big.Int))
			if i > 0 {
				next := new(big.Int).Add(prev, new(big.Int).Mul(n, den))
				if next.BitLen() > 34 || new(big.Int).Abs(next).Cmp(big.NewInt(10000000000)) > 0 {
					break
				}
				prev, den = den, next
			}
			terms = append(terms, n)
			if m.Sign() == 0 {
				break
			}
			q.SetFrac(q.Denom(), m)
		}
		q.SetInt(terms[len(terms)-1])
		for i := len(terms) - 2; i >= 0; i-- {
			q.Inv(q).Add(q, new(big.Rat).SetInt(terms[i]))
		}
	}
	return r.fraction(q)
}

// floatBinary handles mixed numeric sends without rounding integers for comparisons.
//
// Implements: J-16@1/AC-02, J-16@14/AC-49.
func (r *Runtime) floatBinary(left *Object, sel string, right *Object) (*Object, error) {
	x, _ := floating(left)
	y, ok := floating(right)
	if !ok {
		if sel == "=" || sel == "~=" || sel == "literalEqual:" {
			return r.Boolean(sel == "~="), nil
		}
		return nil, fmt.Errorf("%s requires a number", sel)
	}
	if strings.Contains(" = ~= < <= > >= ", " "+sel+" ") {
		if math.IsNaN(x) || math.IsNaN(y) {
			return r.Boolean(sel == "~="), nil
		}
		a, b := rational(left), rational(right)
		var cmp int
		switch {
		case a != nil && b != nil:
			cmp = a.Cmp(b)
		case a != nil:
			if y > 0 {
				cmp = -1
			} else {
				cmp = 1
			}
		case b != nil:
			if x > 0 {
				cmp = 1
			} else {
				cmp = -1
			}
		default:
			cmp = big.NewFloat(x).Cmp(big.NewFloat(y))
		}
		return r.Boolean(map[string]bool{"=": cmp == 0, "~=": cmp != 0, "<": cmp < 0, "<=": cmp <= 0, ">": cmp > 0, ">=": cmp >= 0}[sel]), nil
	}
	n, isInt := right.Integer()
	switch sel {
	case "+":
		return r.Float(x + y), nil
	case "-":
		return r.Float(x - y), nil
	case "*":
		return r.Float(x * y), nil
	case "/":
		if y == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		return r.Float(x / y), nil
	case "//":
		if y == 0 {
			return nil, fmt.Errorf("division by zero")
		}
		return r.floatUnary(r.Float(x/y), "floor")
	case "min:":
		return r.Float(math.Min(x, y)), nil
	case "max:":
		return r.Float(math.Max(x, y)), nil
	case "closeTo:":
		return r.Boolean(x == y || math.Abs(x-y) < 0.0001*math.Max(1, math.Max(math.Abs(x), math.Abs(y)))), nil
	case "literalEqual:":
		return r.Boolean(left.class == right.class && math.Float64bits(x) == math.Float64bits(y)), nil
	case "arcTan:":
		return r.Float(math.Atan2(x, y)), nil
	case "raisedTo:":
		return r.Float(math.Pow(x, y)), nil
	case "log:":
		return r.Float(math.Log(x) / math.Log(y)), nil
	case "floorLog:", "reciprocalFloorLog:":
		if y == 2 && x > 0 && !math.IsInf(x, 0) {
			return r.Integer(int64(math.Ilogb(x))), nil
		}
		return r.floatUnary(r.Float(math.Log(x)/math.Log(y)), "floor")
	case "timesTwoPower:":
		if isInt {
			return r.Float(math.Ldexp(x, int(max(-4096, min(4096, n))))), nil
		}
	case "at:", "basicAt:":
		if n == 1 || n == 2 {
			return r.Integer(int64(uint32(math.Float64bits(x) >> ((2 - n) * 32)))), nil
		}
	case "printShowingDecimalPlaces:":
		if isInt && n >= 0 && n <= 1000 {
			return r.String(strconv.FormatFloat(x, 'f', int(n), 64)), nil
		}
	case "asScaledDecimal:":
		if isInt && n >= 0 && n <= maxDecimalScale {
			return r.DecimalFromString(strconv.FormatFloat(x, 'f', int(n), 64))
		}
	case "asApproximateFractionAtOrder:":
		if isInt {
			return r.floatFraction(x, sel, n)
		}
	}
	return nil, fmt.Errorf("invalid Float %s argument", sel)
}

// FloatDigits produces bounded fixed-point digits for String and stream output.
//
// Implements: J-16@1/AC-02.
func (o *Object) FloatDigits(base, digits int64, absolute bool) (string, error) {
	x, ok := o.payload.(float64)
	if !ok || base < 2 || base > 36 || digits < 0 || digits > 4096 {
		return "", fmt.Errorf("expected a Float, radix 2–36 and at most 4096 digits")
	}
	if absolute {
		x = math.Abs(x)
	}
	if math.IsInf(x, 0) || math.IsNaN(x) || base == 10 && digits == 0 {
		return floatText(x), nil
	}
	if digits == 0 {
		digits = 1074
	}
	q := new(big.Rat).SetFloat64(math.Abs(x))
	whole, rem := new(big.Int).QuoRem(q.Num(), q.Denom(), new(big.Int))
	var out strings.Builder
	if math.Signbit(x) {
		out.WriteByte('-')
	}
	out.WriteString(strings.ToUpper(whole.Text(int(base))))
	out.WriteByte('.')
	for range digits {
		rem.Mul(rem, big.NewInt(base))
		whole.QuoRem(rem, q.Denom(), rem)
		out.WriteByte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"[whole.Int64()])
		if rem.Sign() == 0 {
			break
		}
	}
	return out.String(), nil
}

// floatAdapter performs a reversed operation for an Integer or a Fraction.
//
// Implements: J-16@1/AC-02, J-16@14/AC-48.
func (r *Runtime) floatAdapter(a *Activation, fraction bool) (*Object, error) {
	left := a.args[0]
	sel, ok := a.args[1].Text()
	if !ok || !strings.Contains(" + - * / // = ~= < <= > >= ", " "+sel+" ") || strings.Contains(sel, " ") {
		return nil, fmt.Errorf("expected arithmetic or comparison selector")
	}
	if fraction {
		if _, ok := left.payload.(*big.Rat); !ok {
			return nil, fmt.Errorf("expected a Fraction")
		}
	} else if _, ok := left.ExactInteger(); !ok {
		return nil, fmt.Errorf("expected integer")
	}
	return r.floatBinary(left, sel, a.receiver)
}
