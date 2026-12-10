package object

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// maxNumericBits bounds individual exact numeric results in the interpreter.
const maxNumericBits = 1 << 17

// maxDecimalScale bounds decimal shifts and the length of fixed-point output.
const maxDecimalScale = 4096

// decimal stores an immutable signed coefficient and its display scale.
type decimal struct {
	coefficient *big.Int
	scale       int
}

// ExactInteger returns a detached arbitrary-precision copy of an integer.
func (o *Object) ExactInteger() (*big.Int, bool) {
	switch value := o.payload.(type) {
	case int64:
		return big.NewInt(value), true
	case *big.Int:
		return new(big.Int).Set(value), true
	default:
		return nil, false
	}
}

// ExactInteger constructs an immutable integer using the narrowest representation.
func (r *Runtime) ExactInteger(value *big.Int) (*Object, error) {
	if value.IsInt64() {
		return r.Integer(value.Int64()), nil
	}
	if value.BitLen() > maxNumericBits {
		return nil, fmt.Errorf("integer exceeds the numeric size limit")
	}
	return r.newObject(r.classes["LargeInteger"], new(big.Int).Set(value)), nil
}

// ParseInteger parses a signed base-ten integer, promoting it when necessary.
func (r *Runtime) ParseInteger(text string) (*Object, error) {
	if value, err := strconv.ParseInt(text, 10, 64); err == nil {
		return r.Integer(value), nil
	}
	value, err := parseCoefficient(text)
	if err != nil {
		return nil, err
	}
	return r.ExactInteger(value)
}

// parseCoefficient parses bounded signed decimal digits.
func parseCoefficient(text string) (*big.Int, error) {
	if len(text) > maxNumericBits/3+2 {
		return nil, fmt.Errorf("integer exceeds the numeric size limit")
	}
	value, ok := new(big.Int).SetString(text, 10)
	if !ok {
		return nil, fmt.Errorf("expected a signed decimal integer")
	}
	if value.BitLen() > maxNumericBits {
		return nil, fmt.Errorf("integer exceeds the numeric size limit")
	}
	return value, nil
}

// DecimalFromString parses signed fixed-point decimal text without binary conversion.
func (r *Runtime) DecimalFromString(text string) (*Object, error) {
	negative := strings.HasPrefix(text, "-")
	if negative || strings.HasPrefix(text, "+") {
		text = text[1:]
	}
	whole, fraction, _ := strings.Cut(text, ".")
	digits := whole + fraction
	if digits == "" || strings.IndexFunc(digits, func(c rune) bool { return c < '0' || c > '9' }) >= 0 {
		return nil, fmt.Errorf("expected fixed-point decimal text")
	}
	if negative {
		digits = "-" + digits
	}
	value, err := parseCoefficient(digits)
	if err != nil {
		return nil, err
	}
	return r.newDecimal(value, len(fraction))
}

// DecimalFromInteger converts any integer exactly to a scale-zero Decimal.
func (r *Runtime) DecimalFromInteger(value *Object) (*Object, error) {
	coefficient, ok := value.ExactInteger()
	if !ok {
		return nil, fmt.Errorf("Decimal fromInteger: requires an Integer")
	}
	return r.newDecimal(coefficient, 0)
}

// newDecimal validates and owns a newly allocated decimal coefficient.
func (r *Runtime) newDecimal(coefficient *big.Int, scale int) (*Object, error) {
	if scale < 0 || scale > maxDecimalScale || coefficient.BitLen() > maxNumericBits {
		return nil, fmt.Errorf("Decimal exceeds the numeric size or scale limit")
	}
	return r.newObject(r.classes["Decimal"], decimal{coefficient, scale}), nil
}

// asDecimal views a Decimal or converts an integer to scale zero.
func asDecimal(value *Object) (decimal, bool) {
	if d, ok := value.payload.(decimal); ok {
		return d, true
	}
	integer, ok := value.ExactInteger()
	return decimal{integer, 0}, ok
}

// scaled multiplies a coefficient by a nonnegative power of ten.
func scaled(value *big.Int, places int) *big.Int {
	if places == 0 {
		return new(big.Int).Set(value)
	}
	factor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	return factor.Mul(value, factor)
}

// text formats a Decimal while preserving its scale and trailing zeros.
func (d decimal) text() string {
	digits := d.coefficient.Text(10)
	sign := ""
	if digits[0] == '-' {
		sign, digits = "-", digits[1:]
	}
	if d.scale == 0 {
		return sign + digits
	}
	if len(digits) <= d.scale {
		digits = strings.Repeat("0", d.scale+1-len(digits)) + digits
	}
	point := len(digits) - d.scale
	return sign + digits[:point] + "." + digits[point:]
}

// normalized removes trailing fractional zeros without changing the numeric value.
func (d decimal) normalized() decimal {
	digits := d.coefficient.Text(10)
	count := 0
	if d.coefficient.Sign() == 0 {
		return decimal{d.coefficient, 0}
	}
	for count < d.scale && digits[len(digits)-count-1] == '0' {
		count++
	}
	if count == 0 {
		return d
	}
	coefficient, _ := new(big.Int).SetString(digits[:len(digits)-count], 10)
	return decimal{coefficient, d.scale - count}
}

// roundedQuotient rounds a signed rational using one of the Decimal rounding modes.
func roundedQuotient(num, den *big.Int, mode string) (*big.Int, error) {
	switch mode {
	case "down", "up", "halfUp", "halfDown", "halfEven", "ceiling", "floor":
	default:
		return nil, fmt.Errorf("unknown Decimal rounding mode %q", mode)
	}
	if den.Sign() == 0 {
		return nil, fmt.Errorf("Decimal division by zero")
	}
	q, rem := new(big.Int), new(big.Int)
	q.QuoRem(num, den, rem)
	if rem.Sign() == 0 {
		return q, nil
	}
	sign := num.Sign() * den.Sign()
	twice := new(big.Int).Lsh(rem.Abs(rem), 1)
	order := twice.Cmp(new(big.Int).Abs(den))
	if mode == "up" || mode == "ceiling" && sign > 0 || mode == "floor" && sign < 0 ||
		mode == "halfUp" && order >= 0 || mode == "halfDown" && order > 0 ||
		mode == "halfEven" && (order > 0 || order == 0 && q.Bit(0) == 1) {
		q.Add(q, big.NewInt(int64(sign)))
	}
	return q, nil
}

// InstallDecimalProtocol registers exact arithmetic and explicit rounding.
func (r *Runtime) InstallDecimalProtocol() {
	for _, selector := range []string{"+", "-", "*", "<", "<=", ">", ">="} {
		r.InstallLibraryMethod("Decimal", selector, 1, func(a *Activation) (*Object, error) {
			right, ok := asDecimal(a.args[0])
			if !ok {
				return nil, fmt.Errorf("%w: %s requires a Decimal or Integer", ErrType, selector)
			}
			left, _ := asDecimal(a.receiver)
			if selector == "*" {
				return r.newDecimal(new(big.Int).Mul(left.coefficient, right.coefficient), left.scale+right.scale)
			}
			scale := max(left.scale, right.scale)
			x := scaled(left.coefficient, scale-left.scale)
			y := scaled(right.coefficient, scale-right.scale)
			order := x.Cmp(y)
			switch selector {
			case "+":
				return r.newDecimal(x.Add(x, y), scale)
			case "-":
				return r.newDecimal(x.Sub(x, y), scale)
			case "<":
				return r.Boolean(order < 0), nil
			case "<=":
				return r.Boolean(order <= 0), nil
			case ">":
				return r.Boolean(order > 0), nil
			default:
				return r.Boolean(order >= 0), nil
			}
		})
	}
	for _, selector := range []string{"asString", "scale", "precision", "normalized", "abs", "negated", "isZero", "isPositive", "isNegative", "asIntegerExact"} {
		r.InstallLibraryMethod("Decimal", selector, 0, func(a *Activation) (*Object, error) {
			d := a.receiver.payload.(decimal)
			switch selector {
			case "asString":
				return r.String(d.text()), nil
			case "scale":
				return r.Integer(int64(d.scale)), nil
			case "precision":
				return r.Integer(int64(len(strings.TrimPrefix(d.coefficient.Text(10), "-")))), nil
			case "normalized":
				return r.newObject(a.receiver.class, d.normalized()), nil
			case "abs":
				return r.newDecimal(new(big.Int).Abs(d.coefficient), d.scale)
			case "negated":
				return r.newDecimal(new(big.Int).Neg(d.coefficient), d.scale)
			case "isZero":
				return r.Boolean(d.coefficient.Sign() == 0), nil
			case "isPositive":
				return r.Boolean(d.coefficient.Sign() > 0), nil
			case "isNegative":
				return r.Boolean(d.coefficient.Sign() < 0), nil
			default:
				d = d.normalized()
				if d.scale != 0 {
					return nil, fmt.Errorf("Decimal has a fractional part")
				}
				return r.ExactInteger(d.coefficient)
			}
		})
	}
	r.InstallLibraryMethod("Decimal", "divideBy:scale:rounding:", 3, func(a *Activation) (*Object, error) {
		divisor, ok := asDecimal(a.args[0])
		if !ok {
			return nil, fmt.Errorf("Decimal division requires a Decimal or Integer")
		}
		return r.decimalDivision(a.receiver.payload.(decimal), divisor, a.args[1], a.args[2])
	})
	r.InstallLibraryMethod("Decimal", "roundToScale:rounding:", 2, func(a *Activation) (*Object, error) {
		return r.decimalDivision(a.receiver.payload.(decimal), decimal{big.NewInt(1), 0}, a.args[0], a.args[1])
	})
}

// decimalDivision applies a caller-selected scale and rounding policy.
func (r *Runtime) decimalDivision(left, right decimal, scaleArg, modeArg *Object) (*Object, error) {
	scale, ok := scaleArg.Integer()
	if !ok || scale < 0 || scale > maxDecimalScale {
		return nil, fmt.Errorf("Decimal scale must be an Integer between 0 and %d", maxDecimalScale)
	}
	mode, ok := modeArg.Text()
	if !ok || modeArg.class != r.classes["Symbol"] {
		return nil, fmt.Errorf("Decimal rounding requires a Symbol")
	}
	num, den := left.coefficient, right.coefficient
	shift := right.scale + int(scale) - left.scale
	if shift >= 0 {
		num = scaled(num, shift)
	} else {
		den = scaled(den, -shift)
	}
	q, err := roundedQuotient(num, den, mode)
	if err != nil {
		return nil, err
	}
	return r.newDecimal(q, int(scale))
}

// CompareExactNumbers orders supported numeric objects without losing precision.
func CompareExactNumbers(left, right *Object) (int, bool) {
	a, ok := asDecimal(left)
	b, valid := asDecimal(right)
	if !ok || !valid {
		return 0, false
	}
	scale := max(a.scale, b.scale)
	return scaled(a.coefficient, scale-a.scale).Cmp(scaled(b.coefficient, scale-b.scale)), true
}
